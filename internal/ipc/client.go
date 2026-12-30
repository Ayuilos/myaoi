package ipc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	core "github.com/ayuilos/myaoi/internal/core"
)

// Client calls a running Myaoi instance over its local Unix domain socket.
type Client struct {
	sockPath string
	http     *http.Client
}

// NewClient constructs a UDS IPC client targeting sockPath.
func NewClient(sockPath string) *Client {
	dialer := &net.Dialer{}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", sockPath)
		},
	}
	return &Client{
		sockPath: sockPath,
		http:     &http.Client{Transport: tr},
	}
}

func (c *Client) wrapConnErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%w（%s）。请先启动喵译，并在「设置 › 高级 › 外部 CLI / Agent 集成」中开启「允许本机 CLI / Agent 调用」：%w", ErrNotRunning, c.sockPath, err)
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody, respBody any) error {
	var body io.Reader
	if reqBody != nil {
		data, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://myaoi.local"+path, body)
	if err != nil {
		return err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return c.wrapConnErr(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		var er ErrorResponse
		if json.Unmarshal(data, &er) == nil && er.Error != "" {
			return errors.New(er.Error)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if respBody != nil && len(data) > 0 {
		return json.Unmarshal(data, respBody)
	}
	return nil
}

func (c *Client) Status(ctx context.Context) (StatusResponse, error) {
	var out StatusResponse
	err := c.doJSON(ctx, http.MethodGet, "/v1/status", nil, &out)
	return out, err
}

func (c *Client) Blocks(ctx context.Context) ([]core.BlockSpec, error) {
	var out []core.BlockSpec
	err := c.doJSON(ctx, http.MethodGet, "/v1/blocks", nil, &out)
	return out, err
}

func (c *Client) Flows(ctx context.Context) ([]core.Flow, error) {
	var out []core.Flow
	err := c.doJSON(ctx, http.MethodGet, "/v1/flows", nil, &out)
	return out, err
}

func (c *Client) SaveFlow(ctx context.Context, f core.Flow) (core.Flow, error) {
	var out core.Flow
	err := c.doJSON(ctx, http.MethodPost, "/v1/flows", f, &out)
	return out, err
}

func (c *Client) DeleteFlow(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/v1/flows/"+url.PathEscape(id), nil, nil)
}

func (c *Client) ValidateFlow(ctx context.Context, f core.Flow) error {
	return c.doJSON(ctx, http.MethodPost, "/v1/flows/validate", f, nil)
}

func (c *Client) DraftFlow(ctx context.Context, ask string, current *core.Flow) (core.Flow, error) {
	var out core.Flow
	err := c.doJSON(ctx, http.MethodPost, "/v1/flows/draft", DraftFlowReq{Ask: ask, Current: current}, &out)
	return out, err
}

func (c *Client) Translate(ctx context.Context, req TranslateReq, onDelta func(string)) (core.RunResult, error) {
	if onDelta == nil {
		var out core.RunResult
		err := c.doJSON(ctx, http.MethodPost, "/v1/translate", req, &out)
		return out, err
	}
	var out core.RunResult
	err := c.doStream(ctx, "/v1/translate?stream=1", req, func(ev StreamEvent) error {
		switch ev.Type {
		case "delta":
			onDelta(ev.Delta)
		case "result":
			if ev.RunResult != nil {
				out = *ev.RunResult
			}
		case "error":
			return errors.New(ev.Error)
		}
		return nil
	})
	return out, err
}

func (c *Client) Rewrite(ctx context.Context, req RewriteReq) (core.RunResult, error) {
	var out core.RunResult
	err := c.doJSON(ctx, http.MethodPost, "/v1/rewrite", req, &out)
	return out, err
}

func (c *Client) RecognizeImageDetail(ctx context.Context, png []byte) (OCRResp, error) {
	var out OCRResp
	err := c.doJSON(ctx, http.MethodPost, "/v1/ocr", OCRReq{
		ImageBase64: base64.StdEncoding.EncodeToString(png),
	}, &out)
	return out, err
}

func (c *Client) RecognizeImage(ctx context.Context, png []byte) (string, error) {
	out, err := c.RecognizeImageDetail(ctx, png)
	return out.Text, err
}

func (c *Client) RunFlow(ctx context.Context, req RunFlowReq, onEvent func(FlowEventJSON)) (FlowResultJSON, error) {
	if onEvent == nil {
		var out FlowResultJSON
		err := c.doJSON(ctx, http.MethodPost, "/v1/flows/run", req, &out)
		return out, err
	}
	var out FlowResultJSON
	err := c.doStream(ctx, "/v1/flows/run?stream=1", req, func(ev StreamEvent) error {
		switch ev.Type {
		case "event":
			if ev.Event != nil {
				onEvent(*ev.Event)
			}
		case "result":
			if ev.FlowResult != nil {
				out = *ev.FlowResult
			}
		case "error":
			return errors.New(ev.Error)
		}
		return nil
	})
	return out, err
}

func (c *Client) History(ctx context.Context, q core.HistoryQuery, markdown bool) (HistoryListResp, error) {
	vals := url.Values{}
	if q.Text != "" {
		vals.Set("q", q.Text)
	}
	if q.Filter != "" {
		vals.Set("filter", q.Filter)
	}
	if q.AppName != "" {
		vals.Set("appName", q.AppName)
	}
	if q.AppID != "" {
		vals.Set("appID", q.AppID)
	}
	if q.Limit > 0 {
		vals.Set("limit", strconv.Itoa(q.Limit))
	}
	if markdown {
		vals.Set("format", "markdown")
	}
	path := "/v1/history"
	if enc := vals.Encode(); enc != "" {
		path += "?" + enc
	}
	var out HistoryListResp
	err := c.doJSON(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) GetLayout(ctx context.Context) (core.ExternalLayout, error) {
	var out core.ExternalLayout
	err := c.doJSON(ctx, http.MethodGet, "/v1/layout", nil, &out)
	return out, err
}

func (c *Client) UpdateLayout(ctx context.Context, req core.ExternalLayoutUpdate) (core.ExternalLayout, error) {
	var out core.ExternalLayout
	err := c.doJSON(ctx, http.MethodPost, "/v1/layout", req, &out)
	return out, err
}

func (c *Client) GetTheme(ctx context.Context) (core.ExternalThemeState, error) {
	var out core.ExternalThemeState
	err := c.doJSON(ctx, http.MethodGet, "/v1/theme", nil, &out)
	return out, err
}

func (c *Client) MutateTheme(ctx context.Context, req ThemeMutateReq) (core.ExternalThemeState, error) {
	var out core.ExternalThemeState
	err := c.doJSON(ctx, http.MethodPost, "/v1/theme", req, &out)
	return out, err
}

func (c *Client) DraftTheme(ctx context.Context, req DraftThemeReq) (DraftThemeResp, error) {
	var out DraftThemeResp
	err := c.doJSON(ctx, http.MethodPost, "/v1/theme/draft", req, &out)
	return out, err
}

func (c *Client) DesktopOpen(ctx context.Context, req DesktopOpenReq) (DesktopOpenResp, error) {
	var out DesktopOpenResp
	err := c.doJSON(ctx, http.MethodPost, "/v1/desktop/open", req, &out)
	return out, err
}

func (c *Client) DesktopCapture(ctx context.Context, req DesktopCaptureReq) (DesktopCaptureResp, error) {
	var out DesktopCaptureResp
	err := c.doJSON(ctx, http.MethodPost, "/v1/desktop/capture", req, &out)
	return out, err
}

func (c *Client) TTS(ctx context.Context, req TTSReq) (TTSResp, error) {
	var out TTSResp
	err := c.doJSON(ctx, http.MethodPost, "/v1/tts", req, &out)
	return out, err
}

func (c *Client) doStream(ctx context.Context, path string, reqBody any, handle func(StreamEvent) error) error {
	data, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://myaoi.local"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return c.wrapConnErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		var er ErrorResponse
		if json.Unmarshal(body, &er) == nil && er.Error != "" {
			return errors.New(er.Error)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev StreamEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			return err
		}
		if err := handle(ev); err != nil {
			return err
		}
	}
	return sc.Err()
}
