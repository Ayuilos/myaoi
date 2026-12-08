package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const (
	elevatedDefaultTimeoutSec = 15
	elevatedMaxTimeoutSec     = 60
	elevatedMaxOutputBytes    = 2 << 20 // 2 MiB
)

var httpMethods = []string{"GET", "POST", "PUT", "PATCH"}

// FlowMaxTrust returns the highest TrustLevel referenced by any step in f.
func FlowMaxTrust(reg *BlockRegistry, f Flow) TrustLevel {
	if reg == nil {
		reg = DefaultBlockRegistry()
	}
	maxTrust := TrustSafe
	for _, st := range f.Stages {
		for _, step := range st.Steps {
			spec, ok := reg.Spec(step.Block)
			if !ok {
				continue
			}
			switch spec.Trust {
			case TrustSystem:
				return TrustSystem
			case TrustExternal:
				maxTrust = TrustExternal
			}
		}
	}
	return maxTrust
}

// FlowTrustNeeds reports whether f references any TrustExternal or TrustSystem blocks.
func FlowTrustNeeds(reg *BlockRegistry, f Flow) (needsExternal, needsSystem bool) {
	if reg == nil {
		reg = DefaultBlockRegistry()
	}
	for _, st := range f.Stages {
		for _, step := range st.Steps {
			spec, ok := reg.Spec(step.Block)
			if !ok {
				continue
			}
			if spec.Trust == TrustExternal {
				needsExternal = true
			} else if spec.Trust == TrustSystem {
				needsSystem = true
			}
		}
	}
	return needsExternal, needsSystem
}

func validateTimeoutParam(cfg map[string]any, prefix string) error {
	if n, ok := intParam(cfg, "timeout_sec"); ok {
		if n < 1 || n > elevatedMaxTimeoutSec {
			return fmt.Errorf("%s.timeout_sec 必须在 1 到 %d 秒之间", prefix, elevatedMaxTimeoutSec)
		}
	}
	return nil
}

func effectiveTimeout(cfg map[string]any) time.Duration {
	sec := elevatedDefaultTimeoutSec
	if n, ok := intParam(cfg, "timeout_sec"); ok && n >= 1 && n <= elevatedMaxTimeoutSec {
		sec = n
	}
	return time.Duration(sec) * time.Second
}

func validateHTTPParams(cfg map[string]any) error {
	rawURL := strings.TrimSpace(stringParam(cfg, "url"))
	if rawURL == "" {
		return errors.New("http.url 不能为空")
	}
	if err := ValidateBaseURL(rawURL); err != nil {
		return err
	}
	method := strings.ToUpper(strings.TrimSpace(stringParam(cfg, "method")))
	if method != "" && !slices.Contains(httpMethods, method) {
		return errors.New("http.method 必须是 GET / POST / PUT / PATCH 之一")
	}
	if hdrs, ok := cfg["headers"]; ok && hdrs != nil {
		m, ok := hdrs.(map[string]any)
		if !ok {
			return errors.New("http.headers 必须是字符串键值对")
		}
		for k, v := range m {
			if strings.TrimSpace(k) == "" {
				return errors.New("http.headers 键名不能为空")
			}
			if _, ok := v.(string); !ok {
				return fmt.Errorf("http.headers[%q] 必须是字符串", k)
			}
		}
	}
	return validateTimeoutParam(cfg, "http")
}

func validateCommandParams(cfg map[string]any) error {
	if strings.TrimSpace(stringParam(cfg, "program")) == "" {
		return errors.New("command.program 不能为空")
	}
	return validateTimeoutParam(cfg, "command")
}

func stringSliceParam(cfg map[string]any, name string) []string {
	v, ok := cfg[name]
	if !ok || v == nil {
		return nil
	}
	switch x := v.(type) {
	case []string:
		return append([]string(nil), x...)
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// limitedBuffer caps memory captured from external HTTP or command output.
type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.limit <= 0 {
		return len(p), nil
	}
	remain := l.limit - l.buf.Len()
	if remain <= 0 {
		l.truncated = true
		return len(p), nil
	}
	if len(p) > remain {
		l.buf.Write(p[:remain])
		l.truncated = true
		return len(p), nil
	}
	l.buf.Write(p)
	return len(p), nil
}

func handleHTTPBlock(ctx context.Context, in BlockInput) (string, error) {
	rawURL := strings.TrimSpace(stringParam(in.Params, "url"))
	if err := ValidateBaseURL(rawURL); err != nil {
		return "", err
	}
	method := strings.ToUpper(strings.TrimSpace(stringParam(in.Params, "method")))
	if method == "" {
		method = http.MethodPost
	}
	tctx, cancel := context.WithTimeout(ctx, effectiveTimeout(in.Params))
	defer cancel()

	var bodyReader io.Reader
	bodyText := ""
	if method != http.MethodGet {
		if tpl := stringParam(in.Params, "body"); tpl != "" {
			bodyText = interpolateFlowText(tpl, in)
		} else {
			bodyText = in.Text
		}
		bodyReader = strings.NewReader(bodyText)
	}

	req, err := http.NewRequestWithContext(tctx, method, rawURL, bodyReader)
	if err != nil {
		return "", err
	}
	if method != http.MethodGet {
		ct := strings.TrimSpace(stringParam(in.Params, "content_type"))
		if ct == "" {
			trimmed := strings.TrimSpace(bodyText)
			if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
				ct = "application/json; charset=utf-8"
			} else {
				ct = "text/plain; charset=utf-8"
			}
		}
		req.Header.Set("Content-Type", ct)
	}
	if hdrs, ok := in.Params["headers"].(map[string]any); ok {
		for k, v := range hdrs {
			if s, ok := v.(string); ok {
				req.Header.Set(k, interpolateFlowText(s, in))
			}
		}
	}

	client := in.HTTPClient
	if client == nil {
		client = &http.Client{}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("HTTP 请求失败：%w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, elevatedMaxOutputBytes))
	if err != nil {
		return "", fmt.Errorf("读取 HTTP 响应失败：%w", err)
	}
	if resp.StatusCode >= 400 {
		snippet := strings.TrimSpace(string(data))
		if len(snippet) > 200 {
			snippet = snippet[:200] + "…"
		}
		if snippet != "" {
			return "", fmt.Errorf("HTTP %d：%s", resp.StatusCode, snippet)
		}
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return strings.TrimRight(string(data), "\r\n"), nil
}

func handleCommandBlock(ctx context.Context, in BlockInput) (string, error) {
	program := strings.TrimSpace(stringParam(in.Params, "program"))
	if program == "" {
		return "", errors.New("command.program 不能为空")
	}
	args := stringSliceParam(in.Params, "args")
	stdinText := in.Text
	if tpl := stringParam(in.Params, "stdin"); tpl != "" {
		stdinText = interpolateFlowText(tpl, in)
	}

	tctx, cancel := context.WithTimeout(ctx, effectiveTimeout(in.Params))
	defer cancel()

	// Execute program directly without a shell so untrusted text can never
	// trigger shell expansion or command injection.
	cmd := exec.CommandContext(tctx, program, args...)
	cmd.Stdin = strings.NewReader(stdinText)
	stdout := &limitedBuffer{limit: elevatedMaxOutputBytes}
	stderr := &limitedBuffer{limit: 64 << 10}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		if tctx.Err() != nil {
			return "", fmt.Errorf("命令执行超时或已取消：%w", tctx.Err())
		}
		errMsg := strings.TrimSpace(stderr.buf.String())
		if errMsg != "" {
			if len(errMsg) > 240 {
				errMsg = errMsg[:240] + "…"
			}
			return "", fmt.Errorf("命令执行失败：%s", errMsg)
		}
		return "", fmt.Errorf("命令执行失败：%w", err)
	}
	return strings.TrimRight(stdout.buf.String(), "\r\n"), nil
}
