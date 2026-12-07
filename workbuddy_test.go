package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// wbFake is WorkBuddy's plugin API, faked: the sign-in answers its token
// once the page would have finished.
type wbFake struct {
	srv       *httptest.Server
	tokenHits int32
	headers   chan map[string]string
}

func (f *wbFake) headersChan() chan map[string]string { return f.headers }

func newWbFake(t *testing.T) *wbFake {
	f := &wbFake{headers: make(chan map[string]string, 8)}
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/plugin/auth/state", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("platform") != "workbuddy" {
			t.Errorf("platform %q", r.URL.Query())
		}
		fmt.Fprint(w, `{"code":0,"msg":"OK","data":{"state":"st-1","authUrl":"https://www.workbuddy.cn/login?platform=workbuddy&state=st-1"}}`)
	})
	mux.HandleFunc("/v2/plugin/auth/token", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != "st-1" {
			t.Errorf("state %q", r.URL.Query())
		}
		if atomic.AddInt32(&f.tokenHits, 1) < 2 {
			fmt.Fprint(w, `{"code":11217,"msg":"not yet"}`)
			return
		}
		fmt.Fprint(w, `{"code":0,"data":{"accessToken":"acc-1","refreshToken":"ref-1","expiresIn":3600,"refreshExpiresIn":86400,"domain":"copilot.tencent.com"}}`)
	})
	mux.HandleFunc("/v2/plugin/login/account", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer acc-1" {
			t.Errorf("account auth %q", r.Header.Get("Authorization"))
		}
		fmt.Fprint(w, `{"code":0,"data":{"uid":"u-1","nickname":"小米","enterpriseId":""}}`)
	})
	mux.HandleFunc("/v2/plugin/auth/token/refresh", func(w http.ResponseWriter, r *http.Request) {
		f.headers <- map[string]string{
			"refresh": r.Header.Get("X-Refresh-Token"),
			"domain":  r.Header.Get("X-Domain"),
		}
		fmt.Fprint(w, `{"code":0,"data":{"accessToken":"acc-2","refreshToken":"ref-2","expiresIn":3600,"refreshExpiresIn":86400}}`)
	})
	mux.HandleFunc("/v3/config", func(w http.ResponseWriter, r *http.Request) {
		f.headers <- map[string]string{
			"auth":    r.Header.Get("Authorization"),
			"ua":      r.Header.Get("User-Agent"),
			"user":    r.Header.Get("X-User-Id"),
			"apikey":  r.Header.Get("X-API-Key"),
			"product": r.Header.Get("X-Product"),
		}
		fmt.Fprint(w, `{"code":0,"data":{"agents":[{"name":"cli","models":["deepseek-v4.1-flash","kimi-k3-1"]}],"models":[{"id":"deepseek-v4.1-flash","name":"Deepseek-V4.1-Flash","supportsImages":true},{"id":"kimi-k3-1","name":"Kimi-K3","supportsImages":false}]}}`)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

// withEndpoint points the WorkBuddy API at the fake for the test.
func withEndpoint(t *testing.T, f *wbFake) {
	t.Helper()
	old := wbEndpoint
	wbEndpoint = f.srv.URL
	t.Cleanup(func() { wbEndpoint = old })
}

func TestWbSignInFlow(t *testing.T) {
	f := newWbFake(t)
	withEndpoint(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	si, err := wbBeginSignIn(ctx, f.srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(si.AuthURL, "https://www.workbuddy.cn/login?") || !strings.Contains(si.AuthURL, "version=") {
		t.Errorf("auth url %q", si.AuthURL)
	}
	sess, err := si.waitSignIn(ctx, f.srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if sess.AccessToken != "acc-1" || sess.RefreshToken != "ref-1" || sess.UID != "u-1" || sess.Nickname != "小米" {
		t.Errorf("session %+v", sess)
	}
	if sess.Expires < time.Now().UnixMilli() {
		t.Errorf("expires %d in the past", sess.Expires)
	}
}

func TestWbRefresh(t *testing.T) {
	f := newWbFake(t)
	withEndpoint(t, f)
	s := &wbSession{AccessToken: "acc-1", RefreshToken: "ref-1", Domain: "copilot.tencent.com"}
	if err := wbRefresh(context.Background(), f.srv.Client(), s); err != nil {
		t.Fatal(err)
	}
	if s.AccessToken != "acc-2" || s.RefreshToken != "ref-2" {
		t.Errorf("session %+v", s)
	}
	select {
	case h := <-f.headersChan():
		if h["refresh"] != "ref-1" {
			t.Errorf("refresh header %q", h["refresh"])
		}
	default:
		t.Error("no refresh request")
	}
}

func TestWbModels(t *testing.T) {
	f := newWbFake(t)
	withEndpoint(t, f)
	s := &wbSession{AccessToken: "acc-1", UID: "u-1", Domain: "copilot.tencent.com"}
	models, err := wbModels(context.Background(), f.srv.Client(), s, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[0].ID != "deepseek-v4.1-flash" || models[0].Name != "Deepseek-V4.1-Flash" || !models[0].Images {
		t.Errorf("models %+v", models)
	}
	select {
	case h := <-f.headersChan():
		if h["ua"] != wbUserAgent() || h["user"] != "u-1" || h["auth"] != "Bearer acc-1" {
			t.Errorf("headers %+v", h)
		}
	default:
		t.Error("no config request")
	}
}

func TestWbHeadersKey(t *testing.T) {
	h := wbHeaders(nil, "ck-abcdef123456")
	if h["X-API-Key"] != "ck-abcdef123456" || h["X-User-Id"] != "anonymous_ef123456" {
		t.Errorf("key headers %+v", h)
	}
	if _, ok := h["X-Domain"]; ok {
		t.Error("a key's headers carry no domain")
	}
}

func TestWbSessionStates(t *testing.T) {
	now := time.Now().UnixMilli()
	s := &wbSession{AccessToken: "a", RefreshToken: "r", Expires: now + 30*1000}
	if !s.expired() {
		t.Error("a token 30s from its end is expired")
	}
	s.Expires = now + 3600*1000
	if s.expired() {
		t.Error("a token an hour from its end isn't expired")
	}
	// A token whose claims say it was issued two days ago is aged.
	payload := `{"iat":` + fmt.Sprint((now/1000)-2*86400) + `,"exp":` + fmt.Sprint((now/1000)+86400) + `}`
	s.AccessToken = "x." + b64url(payload) + ".y"
	if !s.aged() {
		t.Error("a two-day-old token is aged")
	}
	s.RefreshExpiresAt = now - 1000
	if s.refreshable() {
		t.Error("a refresh token past its end isn't refreshable")
	}
}

func b64url(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

func TestPrepareRequestWorkbuddy(t *testing.T) {
	f := newWbFake(t)
	withEndpoint(t, f)
	cfg := defaultConfig()
	cfg.Providers = []provider{{ID: "workbuddy", Kind: kindWorkbuddy, Name: "WorkBuddy", BaseURL: wbAPI, Model: "kimi-k3-1"}}
	sess := &wbSession{AccessToken: "acc-old", RefreshToken: "ref-1", Domain: "copilot.tencent.com", UID: "u-1",
		Expires: time.Now().UnixMilli() + 3600*1000, RefreshExpiresAt: time.Now().UnixMilli() + 86400*1000}
	// The token is a day old: the request renews it first.
	payload := `{"iat":` + fmt.Sprint(time.Now().Unix()-2*86400) + `}`
	sess.AccessToken = "x." + b64url(payload) + ".y"
	secrets := newSecrets()
	a := newApp(cfg, secrets, &fakeDesktop{}, &fakeClipboard{})
	a.configPath = t.TempDir() + "/config.json"
	if err := a.saveSession(cfg.Providers[0], sess); err != nil {
		t.Fatal(err)
	}
	req, err := a.prepareRequest(context.Background(), cfg.Providers[0])
	if err != nil {
		t.Fatal(err)
	}
	if req.APIKey != "acc-2" {
		t.Errorf("the aged token was not renewed: %q", req.APIKey)
	}
	if req.Headers["X-User-Id"] != "u-1" || req.Headers["User-Agent"] != wbUserAgent() {
		t.Errorf("headers %+v", req.Headers)
	}
	// The renewed session is saved.
	if saved := a.loadSession(cfg.Providers[0]); saved == nil || saved.AccessToken != "acc-2" {
		t.Errorf("saved session %+v", saved)
	}
}

func TestPrepareRequestWorkbuddyKey(t *testing.T) {
	cfg := defaultConfig()
	cfg.Providers = []provider{{ID: "workbuddy", Kind: kindWorkbuddy, Name: "WorkBuddy", BaseURL: wbAPI, Model: "kimi-k3-1"}}
	a := newApp(cfg, newSecrets("provider.workbuddy", "ck-test1234"), &fakeDesktop{}, &fakeClipboard{})
	req, err := a.prepareRequest(context.Background(), cfg.Providers[0])
	if err != nil {
		t.Fatal(err)
	}
	if req.APIKey != "ck-test1234" || req.Headers["X-API-Key"] != "ck-test1234" {
		t.Errorf("key request %+v", req)
	}
}

func TestAppNameLanguages(t *testing.T) {
	for _, tc := range []struct {
		langs []string
		want  string
	}{
		{[]string{"zh-Hans-CN"}, nameHans},
		{[]string{"zh-CN"}, nameHans},
		{[]string{"zh-Hant-TW"}, nameHant},
		{[]string{"zh-TW"}, nameHant},
		{[]string{"zh-HK"}, nameHant},
		{[]string{"zh-MO"}, nameHant},
		{[]string{"en-US"}, nameEn},
		{[]string{"ja-JP"}, nameEn},
		{[]string{"en-US", "zh-Hans-CN"}, nameEn},
		{[]string{"zh-Hans-CN", "en-US"}, nameHans},
		{nil, nameEn},
	} {
		if got := nameForLanguages(tc.langs); got != tc.want {
			t.Errorf("%v: %q, want %q", tc.langs, got, tc.want)
		}
	}
}

func TestOpenRouterFreeFirst(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[
			{"id":"openai/gpt-x","name":"GPT-X","pricing":{"prompt":"0.00001","completion":"0.00002"}},
			{"id":"google/gemini-free:free","name":"Gemini Free","pricing":{"prompt":"0","completion":"0"}},
			{"id":"meta/llama-free:free","name":"Llama Free","pricing":{"prompt":"0","completion":"0"}}
		]}`)
	}))
	defer srv.Close()
	list, err := listModels(context.Background(), srv.Client(), srv.URL, kindOpenRouter, "k")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || !list[0].Free || !list[1].Free || list[2].Free {
		t.Errorf("free models not first: %+v", list)
	}
	if list[0].Label != "Gemini Free" && list[1].Label != "Gemini Free" {
		t.Errorf("openrouter labels %+v", list)
	}
}

func TestOnboardingWorkbuddySignIn(t *testing.T) {
	f := newWbFake(t)
	withEndpoint(t, f)
	cfg := defaultConfig()
	h := newHarness(t, cfg, newSecrets())
	h.a.configPath = t.TempDir() + "/config.json"
	a := h.a
	o := newOnboarding(a)
	tt := ui.NewTester(func() { a.onboardingView(o) }, onboardWidth, onboardHeight)
	// step onto the model step; WorkBuddy is the default in the CN region.
	o.step.Set(1)
	tt.Frame()
	if err := tt.Click("中国大陆"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("登录 WorkBuddy") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("登录 WorkBuddy"); err != nil {
		t.Fatal(err)
	}
	// The browser flow runs in the background; wait for it to finish.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if o.account.Peek() != "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if o.account.Peek() == "" {
		t.Fatalf("no account after sign-in; status %q", o.status.Peek())
	}
	tt.Frame()
	if !tt.HasText("已登录 · 小米") {
		t.Errorf("texts %q", tt.Texts())
	}
	// The session is in the sealed file, readable back.
	if saved := a.loadSession(provider{ID: "workbuddy", Kind: kindWorkbuddy}); saved == nil || saved.AccessToken != "acc-1" {
		t.Errorf("saved session %+v", saved)
	}
}
