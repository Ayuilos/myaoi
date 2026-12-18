package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type cgMemSecrets struct{ m map[string][]byte }

func (s *cgMemSecrets) Get(k string) ([]byte, error) {
	v, ok := s.m[k]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), v...), nil
}

func (s *cgMemSecrets) Set(k string, v []byte) error {
	if v == nil {
		delete(s.m, k)
	} else {
		s.m[k] = append([]byte(nil), v...)
	}
	return nil
}

func makeFakeJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	raw, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return hdr + "." + payload + ".fakesig"
}

func TestParseChatGPTCallbackInput(t *testing.T) {
	cases := []struct {
		raw       string
		wantState string
		wantCode  string
		wantErr   bool
	}{
		{"http://localhost:1455/auth/callback?code=abc123&state=st456", "st456", "abc123", false},
		{"code=xyz&state=s1", "s1", "xyz", false},
		{"?code=xyz2&state=s2", "s2", "xyz2", false},
		{"rawcodeonly", "any", "rawcodeonly", false},
		{"http://localhost:1455/auth/callback?code=abc123&state=wrong", "st456", "", true},
	}
	for _, tc := range cases {
		code, err := parseChatGPTCallbackInput(tc.raw, tc.wantState)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseChatGPTCallbackInput(%q, %q) expected error", tc.raw, tc.wantState)
			}
			continue
		}
		if err != nil || code != tc.wantCode {
			t.Errorf("parseChatGPTCallbackInput(%q, %q) = (%q, %v), want (%q, nil)", tc.raw, tc.wantState, code, err, tc.wantCode)
		}
	}
}

func TestChatGPTSignInManualFallbackRedactionAndStream(t *testing.T) {
	idTok := makeFakeJWT(t, map[string]any{
		"email": "alice@example.com",
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acct_12345",
			"chatgpt_plan_type":  "plus",
		},
	})
	const secretAccess = "cg-access-secret-token-999"
	const secretRefresh = "cg-refresh-secret-token-888"
	const refreshedAccess = "cg-refreshed-access-token-777"

	var refreshCalls atomic.Int32
	var gotInstructions atomic.Value
	var gotAccountHdr atomic.Value

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/oauth/token":
			_ = r.ParseForm()
			grant := r.FormValue("grant_type")
			w.Header().Set("Content-Type", "application/json")
			if grant == "refresh_token" {
				refreshCalls.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token":  refreshedAccess,
					"refresh_token": secretRefresh,
					"id_token":      idTok,
					"expires_in":    3600,
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  secretAccess,
				"refresh_token": secretRefresh,
				"id_token":      idTok,
				"expires_in":    3600,
			})
		case strings.HasSuffix(r.URL.Path, "/responses"):
			gotAccountHdr.Store(r.Header.Get("ChatGPT-Account-Id"))
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if ins, ok := body["instructions"].(string); ok {
				gotInstructions.Store(ins)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fl, _ := w.(http.Flusher)
			fmt.Fprintln(w, `data: {"type":"response.output_text.delta","delta":"你好"}`)
			fmt.Fprintln(w, `data: {"type":"response.output_text.delta","delta":"世界"}`)
			fmt.Fprintln(w, `data: {"type":"response.completed"}`)
			if fl != nil {
				fl.Flush()
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	busyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busyLn.Close()

	oldAuth, oldTok, oldHost, oldHost6 := cgAuthEndpoint, cgTokenEndpoint, cgCallbackHost, cgCallbackHost6
	cgAuthEndpoint = srv.URL + "/oauth/authorize"
	cgTokenEndpoint = srv.URL + "/oauth/token"
	cgCallbackHost = busyLn.Addr().String()
	cgCallbackHost6 = ""
	defer func() {
		cgAuthEndpoint, cgTokenEndpoint, cgCallbackHost, cgCallbackHost6 = oldAuth, oldTok, oldHost, oldHost6
	}()

	cfg := DefaultConfig()
	cgProv := Provider{
		ID:      "chatgpt-1",
		Kind:    KindChatGPT,
		Name:    "ChatGPT",
		BaseURL: srv.URL,
		Model:   "gpt-5.3-codex",
	}
	cfg.Providers = append(cfg.Providers, cgProv)
	cfg.TextProvider = cgProv.ID

	secrets := &cgMemSecrets{m: map[string][]byte{}}
	k, err := NewWithConfig(cfg, Options{Secrets: secrets})
	if err != nil {
		t.Fatal(err)
	}

	// KindChatGPT must be recognized as a subscription session kind (excluded from default external allowlist).
	if !IsSubscriptionSessionKind(KindChatGPT) {
		t.Fatal("KindChatGPT must be a subscription session kind")
	}
	if slices.Contains(k.Snapshot().Config.ExternalProviders, cgProv.ID) {
		t.Fatal("KindChatGPT must not be pre-authorized in ExternalProviders")
	}

	var portBusyCalled atomic.Bool
	manualCh := make(chan string, 1)
	account, err := k.SignInChatGPT(context.Background(), cgProv, ChatGPTSignInOptions{
		OpenURL: func(authURL string) {
			u, _ := url.Parse(authURL)
			st := u.Query().Get("state")
			manualCh <- fmt.Sprintf("http://localhost:1455/auth/callback?code=test-auth-code&state=%s", st)
		},
		OnPortBusy: func() {
			portBusyCalled.Store(true)
		},
		ManualCallback: manualCh,
	})
	if err != nil {
		t.Fatalf("SignInChatGPT: %v", err)
	}
	if !portBusyCalled.Load() {
		t.Fatal("expected OnPortBusy callback when local port is occupied")
	}
	if !strings.Contains(account, "alice@example.com") {
		t.Fatalf("account = %q, want email claim", account)
	}

	// Snapshot must never leak access/refresh tokens.
	snap := k.Snapshot()
	rawSnap, _ := json.Marshal(snap)
	if strings.Contains(string(rawSnap), secretAccess) || strings.Contains(string(rawSnap), secretRefresh) {
		t.Fatalf("Snapshot leaked ChatGPT OAuth token: %s", rawSnap)
	}

	// Streaming call with empty System must inject non-empty fallback instructions.
	var got strings.Builder
	err = streamChatGPTResponses(context.Background(), srv.Client(), ChatRequest{
		Kind:    KindChatGPT,
		BaseURL: srv.URL,
		APIKey:  secretAccess,
		Headers: map[string]string{"ChatGPT-Account-Id": "acct_12345"},
		Model:   "gpt-5.3-codex",
		User:    "hello",
	}, func(d string) { got.WriteString(d) })
	if err != nil {
		t.Fatalf("streamChatGPTResponses: %v", err)
	}
	if got.String() != "你好世界" {
		t.Fatalf("stream output = %q, want 你好世界", got.String())
	}
	if ins, _ := gotInstructions.Load().(string); strings.TrimSpace(ins) == "" {
		t.Fatal("expected non-empty fallback instructions for ChatGPT Responses API")
	}
	if acct, _ := gotAccountHdr.Load().(string); acct != "acct_12345" {
		t.Fatalf("ChatGPT-Account-Id = %q, want acct_12345", acct)
	}

	// Force session expiry to verify serialized refresh during Translate.
	expired := &cgSession{
		AccessToken:  secretAccess,
		RefreshToken: secretRefresh,
		Expires:      time.Now().Add(-time.Minute).UnixMilli(),
		AccountID:    "acct_12345",
		Email:        "alice@example.com",
	}
	k.store.sessMu.Lock()
	k.store.cgSessions[cgProv.ID] = expired
	k.store.sessMu.Unlock()
	res, err := k.Translate(context.Background(), TranslateRequest{
		Text:       "hello",
		TargetLang: "简体中文",
		ProviderID: cgProv.ID,
	}, nil)
	if err != nil {
		t.Fatalf("Translate after expiry refresh: %v", err)
	}
	if res.Text != "你好世界" {
		t.Fatalf("Translate text = %q, want 你好世界", res.Text)
	}
	if refreshCalls.Load() != 1 {
		t.Fatalf("refreshCalls = %d, want 1", refreshCalls.Load())
	}
}
