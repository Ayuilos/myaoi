package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestORSignInFlow drives the PKCE flow against a fake exchange endpoint,
// playing the browser itself: it takes the callback address out of the
// auth URL and redirects to it as OpenRouter would.
func TestORSignInFlow(t *testing.T) {
	var gotVerifier, gotMethod, gotCode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Code            string `json:"code"`
			Verifier        string `json:"code_verifier"`
			ChallengeMethod string `json:"code_challenge_method"`
		}
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		gotCode, gotVerifier, gotMethod = body.Code, body.Verifier, body.ChallengeMethod
		fmt.Fprint(w, `{"key":"sk-or-test-key","user_id":"u1"}`)
	}))
	defer srv.Close()
	old := orKeysEndpoint
	orKeysEndpoint = srv.URL
	defer func() { orKeysEndpoint = old }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	si, err := orBeginSignIn()
	if err != nil {
		t.Fatal(err)
	}
	// The auth URL carries the PKCE challenge and the loopback callback.
	u, err := url.Parse(si.AuthURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		t.Errorf("challenge params %q", si.AuthURL)
	}
	callback := q.Get("callback_url")
	if !strings.HasPrefix(callback, "http://127.0.0.1:") {
		t.Errorf("callback %q", callback)
	}
	// The user authorizes; OpenRouter redirects back with the code.
	go func() {
		time.Sleep(100 * time.Millisecond)
		http.Get(callback + "?code=code-1")
	}()
	key, err := si.waitSignIn(ctx, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if key != "sk-or-test-key" {
		t.Errorf("key %q", key)
	}
	if gotCode != "code-1" || gotMethod != "S256" || gotVerifier != si.verifier {
		t.Errorf("exchange body code=%q method=%q verifier match=%v", gotCode, gotMethod, gotVerifier == si.verifier)
	}
}
