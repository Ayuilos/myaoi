package core

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ChatGPT subscription OAuth 2.0 PKCE & Codex Responses API backend endpoints.
// Package variables allow unit tests to inject local httptest fakes without
// hitting the network.
var (
	cgAuthEndpoint  = "https://auth.openai.com/oauth/authorize"
	cgTokenEndpoint = "https://auth.openai.com/oauth/token"
	cgClientID      = "app_EMoamEEZ73f0CkXaXp7hrann"
	cgCallbackHost  = "127.0.0.1:1455"
	cgCallbackHost6 = "[::1]:1455"
	cgRedirectURI   = "http://localhost:1455/auth/callback"
	cgClientVersion = "0.116.0"
)

const (
	ChatGPTBackendAPI = "https://chatgpt.com/backend-api/codex"
)

var (
	ErrChatGPTExpired     = errors.New("ChatGPT 登录已过期，请在设置里重新登录")
	ErrChatGPTNotSignedIn = errors.New("ChatGPT 未登录：请在设置里使用 ChatGPT 账号登录")
)

// ChatGPTRefreshError wraps a ChatGPT OAuth session refresh failure.
type ChatGPTRefreshError struct{ Err error }

func (e *ChatGPTRefreshError) Error() string {
	return fmt.Sprintf("ChatGPT 登录续期失败：%v", e.Err)
}
func (e *ChatGPTRefreshError) Unwrap() error { return e.Err }

// DefaultChatGPTModels lists curated subscription models shown as fallback when
// the live catalog endpoint is unavailable.
var DefaultChatGPTModels = []ModelOption{
	{ID: "gpt-5.3-codex", Label: "gpt-5.3-codex"},
	{ID: "gpt-5.4", Label: "gpt-5.4"},
	{ID: "gpt-5.2", Label: "gpt-5.2"},
	{ID: "gpt-5-codex-mini", Label: "gpt-5-codex-mini"},
}

// ChatGPTSignInOptions configures browser OAuth sign-in for a ChatGPT
// subscription provider, including an optional manual callback URL channel for
// when local port 1455 is already occupied.
type ChatGPTSignInOptions struct {
	OpenURL        func(authURL string)
	OnPortBusy     func()
	ManualCallback <-chan string
}

// cgSession is a ChatGPT subscription OAuth session sealed inside Myaoi's own
// vault (never shared with ~/.codex/auth.json so single-use refresh tokens
// never conflict).
type cgSession struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	IDToken      string `json:"idToken,omitempty"`
	Expires      int64  `json:"expires"` // Unix ms
	AccountID    string `json:"accountId,omitempty"`
	Email        string `json:"email,omitempty"`
	PlanType     string `json:"planType,omitempty"`
}

func (s *cgSession) copy() *cgSession {
	if s == nil {
		return nil
	}
	c := *s
	return &c
}

func (s *cgSession) expired() bool {
	return s.Expires > 0 && time.Now().UnixMilli() >= s.Expires-30_000
}

func (s *cgSession) aged() bool {
	return s.Expires > 0 && time.Now().UnixMilli() >= s.Expires-5*60*1000
}

func (s *cgSession) refreshable() bool {
	return strings.TrimSpace(s.RefreshToken) != ""
}

func (s *cgSession) displayName() string {
	if s == nil {
		return ""
	}
	plan := formatChatGPTPlan(s.PlanType)
	email := strings.TrimSpace(s.Email)
	switch {
	case email != "" && plan != "":
		return email + " · " + plan
	case email != "":
		return email
	case plan != "":
		return "ChatGPT " + plan
	default:
		return "ChatGPT"
	}
}

func formatChatGPTPlan(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "plus":
		return "Plus"
	case "pro":
		return "Pro"
	case "team":
		return "Team"
	case "enterprise":
		return "Enterprise"
	case "edu":
		return "Edu"
	case "free":
		return "Free"
	case "":
		return ""
	default:
		r := strings.TrimSpace(raw)
		return strings.ToUpper(r[:1]) + r[1:]
	}
}

func (s *cgSession) applyTokenResponse(tok cgTokenResp) {
	now := time.Now().UnixMilli()
	if tok.AccessToken != "" {
		s.AccessToken = tok.AccessToken
	}
	if tok.RefreshToken != "" {
		s.RefreshToken = tok.RefreshToken
	}
	if tok.IDToken != "" {
		s.IDToken = tok.IDToken
	}
	if tok.ExpiresIn > 0 {
		s.Expires = now + tok.ExpiresIn*1000
	}
	// Enrich metadata & exact exp from JWT claims (id_token first, then access_token).
	for _, rawJWT := range []string{s.IDToken, s.AccessToken} {
		claims := jwtClaims(rawJWT)
		if claims == nil {
			continue
		}
		if s.Email == "" {
			if em, ok := claims["email"].(string); ok && strings.TrimSpace(em) != "" {
				s.Email = strings.TrimSpace(em)
			} else if prof, ok := claims["https://api.openai.com/profile"].(map[string]any); ok {
				if em, ok := prof["email"].(string); ok && strings.TrimSpace(em) != "" {
					s.Email = strings.TrimSpace(em)
				}
			}
		}
		if authMap, ok := claims["https://api.openai.com/auth"].(map[string]any); ok {
			if id, ok := authMap["chatgpt_account_id"].(string); ok && strings.TrimSpace(id) != "" && s.AccountID == "" {
				s.AccountID = strings.TrimSpace(id)
			}
			if pt, ok := authMap["chatgpt_plan_type"].(string); ok && strings.TrimSpace(pt) != "" && s.PlanType == "" {
				s.PlanType = strings.TrimSpace(pt)
			}
		}
		if s.AccountID == "" {
			if id, ok := claims["chatgpt_account_id"].(string); ok && strings.TrimSpace(id) != "" {
				s.AccountID = strings.TrimSpace(id)
			}
		}
	}
	if claims := jwtClaims(s.AccessToken); claims != nil {
		if exp, ok := claims["exp"].(float64); ok && exp > 0 {
			s.Expires = int64(exp) * 1000
		}
	}
}

type cgTokenResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

type cgSignIn struct {
	AuthURL   string
	verifier  string
	state     string
	portBusy  bool
	listeners []net.Listener
	codeCh    chan string
	errCh     chan error
}

func (si *cgSignIn) closeListeners() {
	for _, ln := range si.listeners {
		_ = ln.Close()
	}
	si.listeners = nil
}

func cgBeginSignIn() (*cgSignIn, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	verifier := base64.RawURLEncoding.EncodeToString(random)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state, err := randomHex(16)
	if err != nil {
		return nil, err
	}

	q := url.Values{
		"response_type":              {"code"},
		"client_id":                  {cgClientID},
		"redirect_uri":               {cgRedirectURI},
		"scope":                      {"openid profile email offline_access"},
		"code_challenge":             {challenge},
		"code_challenge_method":      {"S256"},
		"id_token_add_organizations": {"true"},
		"codex_cli_simplified_flow":  {"true"},
		"originator":                 {"codex_cli_rs"},
		"state":                      {state},
	}

	si := &cgSignIn{
		AuthURL:  cgAuthEndpoint + "?" + q.Encode(),
		verifier: verifier,
		state:    state,
		codeCh:   make(chan string, 1),
		errCh:    make(chan error, 1),
	}

	var once sync.Once
	deliver := func(code string) {
		once.Do(func() {
			select {
			case si.codeCh <- code:
			default:
			}
		})
	}
	deliverErr := func(err error) {
		once.Do(func() {
			select {
			case si.errCh <- err:
			default:
			}
		})
	}

	mux := http.NewServeMux()
	handleCB := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if errCode := strings.TrimSpace(q.Get("error")); errCode != "" {
			msg := strings.TrimSpace(q.Get("error_description"))
			if msg == "" {
				msg = errCode
			}
			deliverErr(fmt.Errorf("授权失败：%s", msg))
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><title>喵译</title>
<div style="font-family:-apple-system,BlinkMacSystemFont,sans-serif;text-align:center;margin-top:20vh">
<h2>授权未完成</h2><p>请回到喵译重试，这个标签页可以关闭了。</p></div>`)
			return
		}
		gotState := strings.TrimSpace(q.Get("state"))
		if gotState == "" || gotState != si.state {
			http.Error(w, "state mismatch", http.StatusBadRequest)
			return
		}
		code := strings.TrimSpace(q.Get("code"))
		if code == "" {
			http.Error(w, "missing code", http.StatusBadRequest)
			return
		}
		deliver(code)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><title>喵译</title>
<div style="font-family:-apple-system,BlinkMacSystemFont,sans-serif;text-align:center;margin-top:20vh">
<h2>已连接 ChatGPT</h2><p>请回到喵译继续，这个标签页可以关闭了。</p></div>`)
	}
	mux.HandleFunc("/auth/callback", handleCB)
	mux.HandleFunc("/", handleCB)

	ln4, err4 := net.Listen("tcp", cgCallbackHost)
	if err4 == nil {
		si.listeners = append(si.listeners, ln4)
		srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		go func() { _ = srv.Serve(ln4) }()
		// Best-effort IPv6 loopback on macOS where localhost resolves to ::1 and 127.0.0.1.
		if cgCallbackHost == "127.0.0.1:1455" && cgCallbackHost6 != "" {
			if ln6, err6 := net.Listen("tcp", cgCallbackHost6); err6 == nil {
				si.listeners = append(si.listeners, ln6)
				srv6 := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
				go func() { _ = srv6.Serve(ln6) }()
			}
		}
	} else {
		si.portBusy = true
	}
	return si, nil
}

// parseChatGPTCallbackInput extracts the OAuth authorization code from either a
// pasted callback URL (verifying state when present) or a raw authorization code.
func parseChatGPTCallbackInput(raw, expectedState string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("请粘贴浏览器回调链接或授权码")
	}
	if strings.Contains(s, "://") || strings.Contains(s, "code=") {
		if !strings.Contains(s, "://") {
			s = "http://localhost/?" + strings.TrimPrefix(s, "?")
		}
		u, err := url.Parse(s)
		if err != nil {
			return "", errors.New("回调链接格式无效")
		}
		q := u.Query()
		if errMsg := strings.TrimSpace(q.Get("error_description")); errMsg != "" {
			return "", errors.New(errMsg)
		}
		if errCode := strings.TrimSpace(q.Get("error")); errCode != "" {
			return "", fmt.Errorf("授权失败：%s", errCode)
		}
		gotState := strings.TrimSpace(q.Get("state"))
		if expectedState != "" && gotState != expectedState {
			return "", errors.New("授权 state 校验不匹配，请重新发起登录")
		}
		code := strings.TrimSpace(q.Get("code"))
		if code == "" {
			return "", errors.New("回调链接中缺少 code 参数")
		}
		return code, nil
	}
	return s, nil
}

func cgPostToken(ctx context.Context, client *http.Client, form url.Values) (cgTokenResp, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cgTokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return cgTokenResp{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", DefaultUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return cgTokenResp{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return cgTokenResp{}, err
	}
	var out cgTokenResp
	_ = json.Unmarshal(data, &out)
	if resp.StatusCode != http.StatusOK || out.AccessToken == "" {
		msg := strings.TrimSpace(out.ErrorDesc)
		if msg == "" {
			msg = strings.TrimSpace(out.Error)
		}
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return cgTokenResp{}, fmt.Errorf("ChatGPT 令牌换取失败：%s", msg)
	}
	return out, nil
}

func cgRefresh(ctx context.Context, client *http.Client, sess *cgSession) error {
	if sess == nil || strings.TrimSpace(sess.RefreshToken) == "" {
		return ErrChatGPTExpired
	}
	tok, err := cgPostToken(ctx, client, url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {cgClientID},
		"refresh_token": {sess.RefreshToken},
	})
	if err != nil {
		return err
	}
	sess.applyTokenResponse(tok)
	return nil
}

func cgHeaders(sess *cgSession) map[string]string {
	h := map[string]string{
		"OpenAI-Beta": "responses=experimental",
		"originator":  "codex_cli_rs",
	}
	if sess != nil && strings.TrimSpace(sess.AccountID) != "" {
		h["ChatGPT-Account-Id"] = strings.TrimSpace(sess.AccountID)
	}
	return h
}

func (e *engine) signInChatGPT(ctx context.Context, p Provider, opts ChatGPTSignInOptions) (string, error) {
	si, err := cgBeginSignIn()
	if err != nil {
		return "", err
	}
	defer si.closeListeners()

	if si.portBusy && opts.OnPortBusy != nil {
		opts.OnPortBusy()
	}
	if opts.OpenURL != nil {
		opts.OpenURL(si.AuthURL)
	}

	var code string
	for code == "" {
		select {
		case c := <-si.codeCh:
			code = c
		case cbErr := <-si.errCh:
			return "", cbErr
		case raw, ok := <-opts.ManualCallback:
			if !ok {
				opts.ManualCallback = nil
				if si.portBusy {
					return "", errors.New("已取消登录")
				}
				continue
			}
			parsed, parseErr := parseChatGPTCallbackInput(raw, si.state)
			if parseErr != nil {
				return "", parseErr
			}
			code = parsed
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}

	tok, err := cgPostToken(ctx, e.client, url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {cgClientID},
		"code":          {code},
		"redirect_uri":  {cgRedirectURI},
		"code_verifier": {si.verifier},
	})
	if err != nil {
		return "", err
	}
	sess := &cgSession{}
	sess.applyTokenResponse(tok)
	if err := e.store.saveCGSession(p, sess); err != nil {
		return "", fmt.Errorf("保存 ChatGPT 登录状态失败：%w", err)
	}
	_ = e.store.touch()
	return sess.displayName(), nil
}

func listChatGPTModels(ctx context.Context, client *http.Client, baseURL string, sess *cgSession) ([]ModelOption, error) {
	if sess == nil {
		return nil, ErrChatGPTNotSignedIn
	}
	base := strings.TrimSpace(baseURL)
	if base == "" {
		base = ChatGPTBackendAPI
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint(base, "/models?client_version="+cgClientVersion), nil)
	if err != nil {
		return append([]ModelOption(nil), DefaultChatGPTModels...), nil
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+sess.AccessToken)
	req.Header.Set("User-Agent", DefaultUserAgent)
	for k, v := range cgHeaders(sess) {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return append([]ModelOption(nil), DefaultChatGPTModels...), nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return append([]ModelOption(nil), DefaultChatGPTModels...), nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return append([]ModelOption(nil), DefaultChatGPTModels...), nil
	}
	var body struct {
		Models []struct {
			Slug        string `json:"slug"`
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
		} `json:"models"`
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &body) != nil {
		return append([]ModelOption(nil), DefaultChatGPTModels...), nil
	}
	var out []ModelOption
	seen := map[string]bool{}
	add := func(id, label string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		label = strings.TrimSpace(label)
		if label == "" || label == id {
			label = id
		} else {
			label = label + " · " + id
		}
		out = append(out, ModelOption{ID: id, Label: label})
	}
	for _, m := range body.Models {
		id := m.Slug
		if id == "" {
			id = m.ID
		}
		add(id, m.DisplayName)
	}
	for _, m := range body.Data {
		add(m.ID, m.ID)
	}
	if len(out) == 0 {
		return append([]ModelOption(nil), DefaultChatGPTModels...), nil
	}
	return out, nil
}

// streamChatGPTResponses calls ChatGPT's subscription Codex Responses API
// endpoint (POST <baseURL>/responses) and streams incremental output_text
// deltas to onDelta.
func streamChatGPTResponses(ctx context.Context, client *http.Client, r ChatRequest, onDelta func(string)) error {
	base := strings.TrimSpace(r.BaseURL)
	if base == "" {
		base = ChatGPTBackendAPI
	}
	instructions := strings.TrimSpace(r.System)
	if instructions == "" {
		instructions = "You are a precise, helpful AI assistant."
	}
	content := []map[string]any{
		{"type": "input_text", "text": r.User},
	}
	if len(r.Image) > 0 {
		content = append(content, map[string]any{
			"type":      "input_image",
			"image_url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(r.Image),
		})
	}
	payload := map[string]any{
		"model":        r.Model,
		"instructions": instructions,
		"input": []map[string]any{
			{
				"type":    "message",
				"role":    "user",
				"content": content,
			},
		},
		"store":  false,
		"stream": true,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint(base, "/responses"), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	authorize(req, r.Kind, r.APIKey)
	for k, v := range r.Headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return httpError(resp)
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 2*1024*1024)
	emittedAny := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			return nil
		}
		var ev struct {
			Type     string    `json:"type"`
			Delta    string    `json:"delta"`
			Text     string    `json:"text"`
			Message  string    `json:"message"`
			Error    *apiError `json:"error"`
			Response *struct {
				Error  *apiError `json:"error"`
				Output []struct {
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"output"`
			} `json:"response"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "response.output_text.delta":
			if ev.Delta != "" {
				emittedAny = true
				if onDelta != nil {
					onDelta(ev.Delta)
				}
			}
		case "response.output_text.done":
			if !emittedAny && ev.Text != "" {
				emittedAny = true
				if onDelta != nil {
					onDelta(ev.Text)
				}
			}
		case "response.completed":
			if !emittedAny && ev.Response != nil {
				for _, outItem := range ev.Response.Output {
					for _, part := range outItem.Content {
						if part.Text != "" {
							emittedAny = true
							if onDelta != nil {
								onDelta(part.Text)
							}
						}
					}
				}
			}
			return nil
		case "response.failed", "error":
			if ev.Error != nil && ev.Error.Message != "" {
				return errors.New(ev.Error.Message)
			}
			if ev.Message != "" {
				return errors.New(ev.Message)
			}
			if ev.Response != nil && ev.Response.Error != nil && ev.Response.Error.Message != "" {
				return errors.New(ev.Response.Error.Message)
			}
			return errors.New("ChatGPT 响应失败")
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return ctx.Err()
}
