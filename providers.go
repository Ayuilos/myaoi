package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// The provider kinds that sign in with an API key, and those that sign in
// to an account. kindCustom needs neither.
func kindUsesKey(kind string) bool {
	switch kind {
	case kindCustom, kindWorkbuddy:
		return false
	}
	return true
}

// sessionKey is the credential store key of a WorkBuddy provider's
// sign-in.
func (p provider) sessionKey() string { return p.secretKey() + ".session" }

// Sessions are too big for the credential store (a pair of JWTs is over
// its 2560 bytes): the JSON is sealed with AES-GCM into a file of the
// user data directory, whose random key the store keeps.

// sessionFile is where the provider's sealed sign-in is kept.
func (a *app) sessionFile(p provider) (string, error) {
	dir := ""
	if a.configPath != "" {
		dir = filepath.Dir(a.configPath)
	} else if d, err := mygo.App.Path(mygo.PathUserData); err == nil {
		dir = d
	}
	if dir == "" {
		return "", errors.New("没有用户数据目录")
	}
	return filepath.Join(dir, "session-"+p.ID+".enc"), nil
}

// sessionKey32 is the provider's sealing key, made on first use.
func (a *app) sessionKey32(p provider) ([]byte, error) {
	name := p.sessionKey() + ".key"
	if k, err := a.secrets.Get(name); err == nil && len(k) == 32 {
		return k, nil
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	if err := a.secrets.Set(name, k); err != nil {
		return nil, err
	}
	return k, nil
}

// seal encrypts data with AES-256-GCM, the nonce prepended.
func seal(key, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, data, nil), nil
}

// open reverses seal.
func open(key, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(data) < gcm.NonceSize() {
		return nil, errors.New("sealed data too short")
	}
	return gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
}

// loadSession reads the provider's WorkBuddy sign-in, nil when there is
// none or it is unreadable.
func (a *app) loadSession(p provider) *wbSession {
	if p.Kind != kindWorkbuddy {
		return nil
	}
	file, err := a.sessionFile(p)
	if err != nil {
		return nil
	}
	sealed, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	key, err := a.secrets.Get(p.sessionKey() + ".key")
	if err != nil || len(key) != 32 {
		return nil
	}
	data, err := open(key, sealed)
	if err != nil {
		return nil
	}
	var s wbSession
	if json.Unmarshal(data, &s) != nil || s.AccessToken == "" {
		return nil
	}
	return &s
}

// saveSession keeps the provider's WorkBuddy sign-in.
func (a *app) saveSession(p provider, s *wbSession) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	key, err := a.sessionKey32(p)
	if err != nil {
		return err
	}
	sealed, err := seal(key, data)
	if err != nil {
		return err
	}
	file, err := a.sessionFile(p)
	if err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// dropSession removes the provider's WorkBuddy sign-in.
func (a *app) dropSession(p provider) {
	if file, err := a.sessionFile(p); err == nil {
		os.Remove(file)
	}
	a.secrets.Set(p.sessionKey()+".key", nil)
}

// authState says how a provider is authenticated: "key" an API key is
// saved, "session" a WorkBuddy sign-in, "none" neither, "keyless" the kind
// needs none.
func (a *app) authState(p provider) string {
	if p.Kind == kindCustom {
		return "keyless"
	}
	if p.Kind == kindWorkbuddy {
		if s := a.loadSession(p); s != nil {
			return "session"
		}
	}
	if k, err := a.secrets.Get(p.secretKey()); err == nil && len(k) > 0 {
		return "key"
	}
	return "none"
}

// usable reports whether the provider can answer a request: authenticated
// and named a model.
func (a *app) usable(p provider) bool {
	if strings.TrimSpace(p.Model) == "" {
		return false
	}
	return a.authState(p) != "none"
}

// prepareRequest readies a request to the provider: its key, and for
// WorkBuddy the client headers, renewing the sign-in when it is aged. It
// runs off the main thread, as its renewal is a network call.
func (a *app) prepareRequest(ctx context.Context, p provider) (chatRequest, error) {
	req := chatRequest{BaseURL: p.BaseURL, Kind: p.Kind, Model: strings.TrimSpace(p.Model)}
	key, err := a.secrets.Get(p.secretKey())
	if err != nil && len(key) == 0 {
		key = nil
	}
	if p.Kind != kindWorkbuddy {
		req.APIKey = string(key)
		if req.APIKey == "" && p.Kind != kindCustom {
			return req, errNoAPIKey
		}
		return req, nil
	}
	// WorkBuddy answers a sign-in's session and an API key alike; a saved
	// sign-in goes first.
	if s := a.loadSession(p); s != nil {
		if s.expired() || s.aged() {
			if !s.refreshable() {
				if s.expired() {
					return req, errors.New("WorkBuddy 登录已过期，请在设置里重新登录")
				}
			} else {
				rctx, cancel := context.WithTimeout(ctx, 20*time.Second)
				err := wbRefresh(rctx, a.httpClient(), s)
				cancel()
				if err != nil && s.expired() {
					return req, fmt.Errorf("WorkBuddy 登录续期失败：%w", err)
				}
				if err == nil {
					a.saveSession(p, s)
				}
			}
		}
		req.APIKey = s.AccessToken
		req.Headers = wbHeaders(s, "")
		return req, nil
	}
	if len(key) > 0 {
		req.APIKey = string(key)
		req.Headers = wbHeaders(nil, req.APIKey)
		return req, nil
	}
	return req, errors.New("WorkBuddy 未登录：请在设置里登录或填写 API Key")
}

// httpClient is the client provider requests go through.
func (a *app) httpClient() *http.Client {
	if a.client != nil {
		return a.client
	}
	return http.DefaultClient
}

// signInWorkbuddy runs WorkBuddy's browser sign-in: the page opens in the
// browser through post and openURL of the window it is signed in from, and
// the wait ends as the page finishes or ctx ends.
func (a *app) signInWorkbuddy(ctx context.Context, post func(func()), openURL func(string)) (*wbSession, error) {
	si, err := wbBeginSignIn(ctx, a.httpClient())
	if err != nil {
		return nil, err
	}
	post(func() { openURL(si.AuthURL) })
	return si.waitSignIn(ctx, a.httpClient())
}

// fetchProviderModels lists the models of a provider: WorkBuddy's from its
// product config, the others' from their OpenAI-compatible endpoint.
func fetchProviderModels(ctx context.Context, client *http.Client, a *app, p provider) ([]modelOption, error) {
	if p.Kind == kindWorkbuddy {
		key := ""
		if k, err := a.secrets.Get(p.secretKey()); err == nil {
			key = string(k)
		}
		s := a.loadSession(p)
		if s == nil && key == "" {
			return nil, errors.New("WorkBuddy 未登录")
		}
		models, err := wbModels(ctx, client, s, key)
		if err != nil {
			return nil, err
		}
		out := make([]modelOption, 0, len(models))
		for _, m := range models {
			label := m.Name
			if label != m.ID {
				label = m.Name + " · " + m.ID
			}
			out = append(out, modelOption{ID: m.ID, Label: label, Images: m.Images})
		}
		return out, nil
	}
	key := ""
	if k, err := a.secrets.Get(p.secretKey()); err == nil {
		key = string(k)
	}
	return listModels(ctx, client, p.BaseURL, p.Kind, key)
}
