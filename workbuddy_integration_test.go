package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo/ui"
)

type wbUITestServer struct {
	srv       *httptest.Server
	tokenHits int32
}

func newWbUITestServer(t *testing.T) *wbUITestServer {
	f := &wbUITestServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/plugin/auth/state", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"code":0,"msg":"OK","data":{"state":"st-1","authUrl":"https://www.workbuddy.cn/login?platform=workbuddy&state=st-1"}}`)
	})
	mux.HandleFunc("/v2/plugin/auth/token", func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&f.tokenHits, 1) < 2 {
			fmt.Fprint(w, `{"code":11217,"msg":"not yet"}`)
			return
		}
		fmt.Fprint(w, `{"code":0,"data":{"accessToken":"acc-1","refreshToken":"ref-1","expiresIn":3600,"refreshExpiresIn":86400,"domain":"copilot.tencent.com"}}`)
	})
	mux.HandleFunc("/v2/plugin/login/account", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"code":0,"data":{"uid":"u-1","nickname":"小米","enterpriseId":""}}`)
	})
	mux.HandleFunc("/v3/config", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"code":0,"data":{"agents":[{"name":"cli","models":["deepseek-v4.1-flash"]}],"models":[{"id":"deepseek-v4.1-flash","name":"Deepseek-V4.1-Flash","supportsImages":true}]}}`)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func TestOnboardingWorkbuddySignIn(t *testing.T) {
	origLangs := onboardPreferredLanguages
	onboardPreferredLanguages = func() []string { return []string{"zh-Hans-CN"} }
	t.Cleanup(func() { onboardPreferredLanguages = origLangs })
	f := newWbUITestServer(t)
	h := newHarness(t, defaultConfig(), newSecrets(), f.srv.URL)
	h.models = func(context.Context, core.Provider, string) ([]core.ModelOption, error) {
		return []core.ModelOption{{ID: "deepseek-v4.1-flash", Images: true}}, nil
	}
	a := h.a
	o := newOnboarding(a)
	tt := ui.NewTester(func() { a.onboardingView(o) }, onboardWidth, onboardHeight)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()
	o.step.Set(obStepProvider)
	tt.Frame()
	if err := tt.Click("中国大陆"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("登录 WorkBuddy") {
		t.Fatalf("texts %q", tt.Texts())
	}
	// Before signing in there is a calm note, not a bare model input or fake cards.
	if !tt.HasText("登录后可调整具体模型") {
		t.Fatalf("missing sign-in note: %q", tt.Texts())
	}
	if tt.HasExactText("获取模型列表") {
		t.Fatalf("bare model input before sign-in: %q", tt.Texts())
	}
	if err := tt.Click("登录 WorkBuddy"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if o.account.Peek() != "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if o.account.Peek() != "小米" {
		t.Fatalf("account %q, status %q", o.account.Peek(), o.status.Peek())
	}
	tt.Frame()
	if !tt.HasText("已登录 · 小米") {
		t.Errorf("texts %q", tt.Texts())
	}
	// The models arrive after sign-in and become cards.
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && len(o.models.Peek()) == 0; {
		tt.Frame()
		time.Sleep(50 * time.Millisecond)
	}
	tt.Frame()
	if len(o.models.Peek()) == 0 || o.model.Peek() != "deepseek-v4.1-flash" || !tt.HasText("DeepSeek V4.1 Flash") {
		t.Errorf("models %v model %q texts %q", o.models.Peek(), o.model.Peek(), tt.Texts())
	}
	// The sign-in draft is not a configured provider yet; even so, no raw
	// token may leak into any kernel snapshot visible to the shell.
	if text := fmt.Sprintf("%+v", a.kernel.Snapshot()); strings.Contains(text, "acc-1") || strings.Contains(text, "ref-1") {
		t.Fatalf("snapshot leaks session token: %s", text)
	}

}
