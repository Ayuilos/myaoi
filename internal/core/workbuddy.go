package core

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// WorkBuddy's China build (workbuddy.cn) serves an OpenAI-compatible chat
// completions API at copilot.tencent.com/v2, streamed only, gated by the
// headers of WorkBuddy's own client: a request whose User-Agent is not
// WorkBuddy/<version> is refused. Sign-in is the desktop app's own browser
// flow: the app asks for a sign-in state, the user signs in on Tencent's
// page, and the token endpoint answers the state's token once the page
// finishes.
const (
	WorkBuddyAPI  = "https://copilot.tencent.com/v2"
	wbAppVersion  = "5.9.3"
	wbCLIVersion  = "2.165.0"
	wbAppName     = "WorkBuddy"
	WBKeysPage    = "https://www.workbuddy.cn/profile/keys"
	wbDefaultHost = "https://copilot.tencent.com"
)

// wbSession is a WorkBuddy sign-in: the tokens Tencent's page gave, the
// account they belong to and when they end, times in milliseconds. It is
// kept sealed on disk; neither Snapshot nor any public result exposes it.
type wbSession struct {
	AccessToken      string `json:"accessToken"`
	RefreshToken     string `json:"refreshToken"`
	Expires          int64  `json:"expires"`
	RefreshExpiresAt int64  `json:"refreshExpiresAt"`
	UID              string `json:"uid"`
	Domain           string `json:"domain"`
	EnterpriseID     string `json:"enterpriseId,omitempty"`
	TokenType        string `json:"tokenType,omitempty"`
	Nickname         string `json:"nickname"`
}

func (s *wbSession) copy() *wbSession {
	if s == nil {
		return nil
	}
	c := *s
	return &c
}

func wbHost(endpoint string) string {
	if strings.TrimSpace(endpoint) != "" {
		return strings.TrimRight(strings.TrimSpace(endpoint), "/")
	}
	return wbDefaultHost
}

// wbError is an answer of WorkBuddy's plugin API, which wraps its data in
// {code, msg, data}; a code but 0 is an error.
type wbError struct {
	Code   int
	Status int
	Msg    string
}

func (e *wbError) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("%s (%d)", e.Msg, e.Code)
	}
	return fmt.Sprintf("%s (HTTP %d)", e.Msg, e.Status)
}

// wbCall makes a request of WorkBuddy's plugin API and returns its data.
func wbCall(ctx context.Context, client *http.Client, endpoint, method, path string, headers map[string]string, body any) (json.RawMessage, error) {
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = strings.NewReader(string(data))
	}
	req, err := http.NewRequestWithContext(ctx, method, wbHost(endpoint)+path, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "WorkBuddy/"+wbAppVersion)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var env struct {
		Code any             `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &env) != nil {
		env.Msg = strings.TrimSpace(string(data))
		if len(env.Msg) > 200 {
			env.Msg = env.Msg[:200]
		}
	}
	code := 0
	switch c := env.Code.(type) {
	case float64:
		code = int(c)
	case string:
		_, _ = fmt.Sscan(c, &code)
	}
	if resp.StatusCode != http.StatusOK || code != 0 {
		msg := env.Msg
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return nil, &wbError{Code: code, Status: resp.StatusCode, Msg: msg}
	}
	return env.Data, nil
}

// logAuthf notes a sign-in event for diagnosis.
func logAuthf(log io.Writer, format string, args ...any) {
	if log != nil {
		_, _ = fmt.Fprintf(log, time.Now().Format("15:04:05 ")+format+"\n", args...)
	}
}

// wbSignIn is a browser sign-in under way: the page the user signs in on,
// and the state its token is polled with.
type wbSignIn struct {
	AuthURL  string
	state    string
	log      io.Writer
	endpoint string
}

// wbBeginSignIn asks WorkBuddy for a sign-in state and the page to open.
func wbBeginSignIn(ctx context.Context, client *http.Client, endpoint string, log io.Writer) (*wbSignIn, error) {
	data, err := wbCall(ctx, client, endpoint, http.MethodPost, "/v2/plugin/auth/state?platform=workbuddy", map[string]string{
		"X-No-Authorization": "true", "X-No-User-Id": "true", "X-No-Enterprise-Id": "true", "X-No-Department-Info": "true",
	}, map[string]any{})
	if err != nil {
		return nil, err
	}
	var got struct {
		State   string `json:"state"`
		AuthURL string `json:"authUrl"`
	}
	if err := json.Unmarshal(data, &got); err != nil || got.State == "" || got.AuthURL == "" {
		return nil, errors.New("WorkBuddy 没有给出登录页面")
	}
	sep := "&"
	if !strings.Contains(got.AuthURL, "?") {
		sep = "?"
	}
	// version and loginSessionId are what WorkBuddy's desktop sends opening
	// the page: the page ties the sign-in to the state through them.
	sid, _ := randomHex(16)
	return &wbSignIn{AuthURL: got.AuthURL + sep + "version=" + wbAppVersion + "&loginSessionId=" + sid, state: got.State, log: log, endpoint: endpoint}, nil
}

// randomHex is n random bytes as hex.
func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// wbToken is the token of a sign-in or its renewal, times as at-ms or
// in-seconds as WorkBuddy gives them.
type wbToken struct {
	AccessToken      string `json:"accessToken"`
	RefreshToken     string `json:"refreshToken"`
	ExpiresAt        int64  `json:"expiresAt"`
	ExpiresIn        int64  `json:"expiresIn"`
	RefreshExpiresAt int64  `json:"refreshExpiresAt"`
	RefreshExpiresIn int64  `json:"refreshExpiresIn"`
	Domain           string `json:"domain"`
	TokenType        string `json:"tokenType"`
}

// mergeToken takes the token WorkBuddy gave into the session.
func (s *wbSession) mergeToken(t wbToken) {
	now := time.Now().UnixMilli()
	s.AccessToken = t.AccessToken
	if t.RefreshToken != "" {
		s.RefreshToken = t.RefreshToken
	}
	if t.Domain != "" {
		s.Domain = t.Domain
	}
	if t.TokenType != "" {
		s.TokenType = t.TokenType
	}
	if t.ExpiresAt > 0 {
		s.Expires = t.ExpiresAt
	} else if t.ExpiresIn > 0 {
		s.Expires = now + t.ExpiresIn*1000
	}
	if t.RefreshExpiresAt > 0 {
		s.RefreshExpiresAt = t.RefreshExpiresAt
	} else if t.RefreshExpiresIn > 0 {
		s.RefreshExpiresAt = now + t.RefreshExpiresIn*1000
	} else if t.RefreshToken != "" {
		if exp := jwtClaims(t.RefreshToken)["exp"]; exp != nil {
			if f, ok := exp.(float64); ok {
				s.RefreshExpiresAt = int64(f) * 1000
			}
		}
	}
}

// jwtClaims reads a JWT's claims, nil when it isn't one.
func jwtClaims(token string) map[string]any {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims map[string]any
	if json.Unmarshal(data, &claims) != nil {
		return nil
	}
	return claims
}

// wbPoll asks path until WorkBuddy answers with data, retrying the codes
// that mean the sign-in is not finished yet, until the context ends.
func wbPoll(ctx context.Context, client *http.Client, endpoint, path string, headers map[string]string, log io.Writer, retryCodes ...int) (json.RawMessage, error) {
	for {
		data, err := wbCall(ctx, client, endpoint, http.MethodGet, path, headers, nil)
		if err == nil && len(data) > 0 && string(data) != "{}" {
			logAuthf(log, "%s: 完成", path)
			return data, nil
		}
		if err != nil {
			wb, ok := err.(*wbError)
			if !ok {
				logAuthf(log, "%s: 网络错误 %v", path, err)
				return nil, err
			}
			logAuthf(log, "%s: code %d %s", path, wb.Code, wb.Msg)
			retry := wb.Status == http.StatusRequestTimeout || wb.Status == http.StatusTooManyRequests
			for _, c := range retryCodes {
				if wb.Code == c {
					retry = true
				}
			}
			if !retry {
				return nil, err
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// waitSignIn polls the sign-in's token until the page finishes, then reads
// the account it gave. The context bounds the wait.
func (s *wbSignIn) waitSignIn(ctx context.Context, client *http.Client) (*wbSession, error) {
	q := "?state=" + s.state
	data, err := wbPoll(ctx, client, s.endpoint, "/v2/plugin/auth/token"+q, nil, s.log, 11217)
	if err != nil {
		return nil, err
	}
	var token wbToken
	if json.Unmarshal(data, &token) != nil || token.AccessToken == "" {
		return nil, errors.New("WorkBuddy 没有返回登录凭证")
	}
	sess := &wbSession{}
	sess.mergeToken(token)
	who, err := wbPoll(ctx, client, s.endpoint, "/v2/plugin/login/account"+q, map[string]string{
		"Authorization": "Bearer " + sess.AccessToken,
		"X-Domain":      sess.domain(),
		"X-No-User-Id":  "true", "X-No-Enterprise-Id": "true",
	}, s.log, 12151)
	if err == nil {
		var account struct {
			UID          string `json:"uid"`
			Nickname     string `json:"nickname"`
			PhoneNumber  string `json:"phoneNumber"`
			EnterpriseID string `json:"enterpriseId"`
		}
		if json.Unmarshal(who, &account) == nil {
			sess.UID = account.UID
			sess.Nickname = account.Nickname
			if sess.Nickname == "" {
				sess.Nickname = account.PhoneNumber
			}
			sess.EnterpriseID = account.EnterpriseID
		}
	}
	return sess, nil
}

func (s *wbSession) domain() string {
	if s.Domain != "" {
		return s.Domain
	}
	return "copilot.tencent.com"
}

// expired reports whether the access token is at or near its end.
func (s *wbSession) expired() bool {
	return s.Expires > 0 && time.Now().UnixMilli() >= s.Expires-60*1000
}

// aged reports whether the sign-in should be renewed ahead of its end:
// WorkBuddy's access token lives 28 days and its refresh token 30, so a
// sign-in is renewed once it is a day old, as WorkBuddy's own app renews
// it on every start, which keeps the refresh token from ever ending.
func (s *wbSession) aged() bool {
	claims := jwtClaims(s.AccessToken)
	iat, ok := claims["iat"].(float64)
	if !ok || iat <= 0 {
		return s.expired()
	}
	return time.Now().UnixMilli()-int64(iat)*1000 >= 24*60*60*1000
}

// refreshable reports whether the refresh token can still be spent.
func (s *wbSession) refreshable() bool {
	return s.RefreshToken != "" && (s.RefreshExpiresAt == 0 || time.Now().UnixMilli() < s.RefreshExpiresAt)
}

// wbRefresh spends the session's refresh token on a new one.
func wbRefresh(ctx context.Context, client *http.Client, endpoint string, s *wbSession) error {
	headers := map[string]string{
		"X-Refresh-Token":       s.RefreshToken,
		"X-Auth-Refresh-Source": "plugin",
		"X-Domain":              s.domain(),
	}
	if s.EnterpriseID != "" {
		headers["X-Enterprise-Id"] = s.EnterpriseID
		headers["X-Tenant-Id"] = s.EnterpriseID
	}
	data, err := wbCall(ctx, client, endpoint, http.MethodPost, "/v2/plugin/auth/token/refresh", headers, map[string]any{})
	if err != nil {
		return err
	}
	var token wbToken
	if json.Unmarshal(data, &token) != nil || token.AccessToken == "" {
		return errors.New("WorkBuddy 没有返回新的凭证")
	}
	s.mergeToken(token)
	return nil
}

// wbUserAgent is what WorkBuddy's desktop CLI sends its requests with: a
// request whose User-Agent is not WorkBuddy/<version> is refused.
func wbUserAgent() string {
	return "WorkBuddy/" + wbAppVersion + " " + wbAppName + "/" + wbAppVersion + " CLI/" + wbCLIVersion
}

// wbHeaders are the headers of a chat or config request, as WorkBuddy's
// own client sends them. key is "" for a sign-in's session, which bears
// the access token instead.
func wbHeaders(s *wbSession, key string) map[string]string {
	h := map[string]string{
		"X-Product":           "SaaS",
		"X-IDE-Type":          "WorkBuddy",
		"X-IDE-Name":          "WorkBuddy",
		"X-IDE-Version":       wbAppVersion,
		"X-Requested-With":    "XMLHttpRequest",
		"X-Agent-Intent":      "craft",
		"X-Agent-Purpose":     "conversation",
		"X-Agent-Type":        "main",
		"X-Agent-Runtime":     "local-agent",
		"User-Agent":          wbUserAgent(),
		"X-Stainless-Lang":    "js",
		"X-Stainless-Arch":    "arm64",
		"X-Stainless-OS":      "MacOS",
		"X-Stainless-Runtime": "node",
	}
	if key != "" {
		h["X-API-Key"] = key
		h["X-User-Id"] = "anonymous_" + key[max(0, len(key)-8):]
	} else if s != nil {
		h["X-User-Id"] = s.UID
		h["X-Domain"] = s.domain()
		if s.EnterpriseID != "" {
			h["X-Enterprise-Id"] = s.EnterpriseID
			h["X-Tenant-Id"] = s.EnterpriseID
		}
	}
	return h
}

// wbModel is one model of the plan, from WorkBuddy's product config.
type wbModel struct {
	ID     string
	Name   string
	Images bool
}

// wbModels reads the plan's models from WorkBuddy's product config: the
// "cli" agent's list, with each model's details.
func wbModels(ctx context.Context, client *http.Client, endpoint string, s *wbSession, key string) ([]wbModel, error) {
	path := "/v3/config"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wbHost(endpoint)+path, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range wbHeaders(s, key) {
		req.Header.Set(k, v)
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	} else {
		req.Header.Set("Authorization", "Bearer "+s.AccessToken)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var env struct {
		Code any    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Agents []struct {
				Name   string   `json:"name"`
				Models []string `json:"models"`
			} `json:"agents"`
			Models []struct {
				ID             string `json:"id"`
				Name           string `json:"name"`
				SupportsImages bool   `json:"supportsImages"`
			} `json:"models"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("读取模型列表失败：%w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("读取模型列表失败：HTTP %d", resp.StatusCode)
	}
	var out []wbModel
	details := map[string]struct {
		name   string
		images bool
	}{}
	for _, m := range env.Data.Models {
		details[m.ID] = struct {
			name   string
			images bool
		}{m.Name, m.SupportsImages}
	}
	for _, agent := range env.Data.Agents {
		if agent.Name != "cli" {
			continue
		}
		for _, id := range agent.Models {
			m := wbModel{ID: id, Name: id}
			if d, ok := details[id]; ok {
				if d.name != "" {
					m.Name = d.name
				}
				m.Images = d.images
			}
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("WorkBuddy 的模型列表是空的")
	}
	return out, nil
}
