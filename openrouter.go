package main

import (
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
	"time"
)

// orAuthEndpoint is where OpenRouter asks the user to authorize, and
// orKeysEndpoint where the code is exchanged, both variables so tests put
// fakes in their place.
var (
	orAuthEndpoint = "https://openrouter.ai/auth"
	orKeysEndpoint = "https://openrouter.ai/api/v1/auth/keys"
)

// orSignIn is an OpenRouter OAuth PKCE flow in flight.
type orSignIn struct {
	AuthURL  string
	verifier string
	listener net.Listener
	code     chan string
}

// orBeginSignIn readies a sign-in: a loopback server on a random port
// awaits the redirect, and AuthURL is where the user authorizes.
func orBeginSignIn() (*orSignIn, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	verifier := base64.RawURLEncoding.EncodeToString(random)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("本地回调服务启动失败: %w", err)
	}
	si := &orSignIn{verifier: verifier, listener: lis, code: make(chan string, 1)}
	callback := "http://127.0.0.1:" + fmt.Sprint(lis.Addr().(*net.TCPAddr).Port) + "/"
	q := url.Values{
		"callback_url":          {callback},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	si.AuthURL = orAuthEndpoint + "?" + q.Encode()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "missing code", http.StatusBadRequest)
			return
		}
		select {
		case si.code <- code:
		default:
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><title>喵译</title>
<div style="font-family:sans-serif;text-align:center;margin-top:20vh">
<h2>已连接 OpenRouter</h2><p>回到喵译继续，这个标签页可以关闭了。</p></div>`)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(lis)
	return si, nil
}

// waitSignIn waits for the user to finish in the browser, then exchanges
// the redirect's code for an API key.
func (si *orSignIn) waitSignIn(ctx context.Context, client *http.Client) (key string, err error) {
	defer si.listener.Close()
	var code string
	select {
	case code = <-si.code:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	body, _ := json.Marshal(map[string]string{
		"code":                  code,
		"code_verifier":         si.verifier,
		"code_challenge_method": "S256",
	})
	req, err := http.NewRequestWithContext(ctx, "POST", orKeysEndpoint, strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("换取密钥失败（%d）", resp.StatusCode)
	}
	var out struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(data, &out); err != nil || out.Key == "" {
		return "", errors.New("OpenRouter 的回应中没有密钥")
	}
	return out.Key, nil
}

// runOpenRouterSignIn drives the flow of the guide and the settings: open
// the browser, wait, keep the key it yields.
func (a *app) runOpenRouterSignIn(ctx context.Context, post func(func()), openURL func(string)) (string, error) {
	si, err := orBeginSignIn()
	if err != nil {
		return "", err
	}
	post(func() { openURL(si.AuthURL) })
	return si.waitSignIn(ctx, a.httpClient())
}
