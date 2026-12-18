package core

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

// ChatRequest is one streamed chat completion of an OpenAI-compatible API.
type ChatRequest struct {
	BaseURL string
	APIKey  string
	Kind    string
	Model   string
	System  string
	User    string
	// Headers are the provider's own, as WorkBuddy's client headers.
	Headers map[string]string
	// Image is a PNG sent with User, for a model that reads images.
	Image []byte
	// Temperature, when non-nil, is included in the chat completion payload.
	Temperature *float64
}

type apiError struct {
	Message string `json:"message"`
}

type chatChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
	Error *apiError `json:"error"`
}

func endpoint(baseURL, path string) string {
	return strings.TrimRight(strings.TrimSpace(baseURL), "/") + path
}

const (
	// DefaultUserAgent identifies Myaoi to local gateways (such as Magpie) and
	// upstream APIs cleanly.
	DefaultUserAgent = "Myaoi"
	// MagpieDefaultKey names Myaoi in Magpie's Usage, Requests log, and
	// per-agent routing rules (see yetone/magpie docs/integrating.md).
	MagpieDefaultKey = "magpie-myaoi"
)

func authorize(req *http.Request, kind, key string) {
	req.Header.Set("User-Agent", DefaultUserAgent)
	if kind == KindMagpie && strings.TrimSpace(key) == "" {
		key = MagpieDefaultKey
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if kind == KindAnthropic && key != "" {
		req.Header.Set("x-api-key", key)
		req.Header.Set("anthropic-version", "2023-06-01")
	}
}

// httpError reads the error of a response that is not 200 OK.
func httpError(resp *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var e struct {
		Error *apiError `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil && e.Error != nil && e.Error.Message != "" {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, e.Error.Message)
	}
	return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
}

// StreamChat posts r to the chat completions endpoint of r.BaseURL and calls
// onDelta with each piece of the reply as it arrives.
func StreamChat(ctx context.Context, client *http.Client, r ChatRequest, onDelta func(string)) error {
	if r.Kind == KindChatGPT {
		return streamChatGPTResponses(ctx, client, r, onDelta)
	}
	var messages []map[string]any
	if r.System != "" {
		messages = append(messages, map[string]any{"role": "system", "content": r.System})
	}
	var content any = r.User
	if r.Image != nil {
		content = []map[string]any{
			{"type": "text", "text": r.User},
			{"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(r.Image)}},
		}
	}
	messages = append(messages, map[string]any{"role": "user", "content": content})
	payload := map[string]any{"model": r.Model, "stream": true, "messages": messages}
	if r.Temperature != nil {
		payload["temperature"] = *r.Temperature
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint(r.BaseURL, "/chat/completions"), bytes.NewReader(body))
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
	// Peek the first non-whitespace byte so we handle both:
	//   - SSE streams served behind proxies with Content-Type: application/json
	//   - Single-object non-SSE JSON completions served with any Content-Type
	br := bufio.NewReaderSize(resp.Body, 64*1024)
	isJSONObject := false
	for {
		b, err := br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return ctx.Err()
			}
			return err
		}
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
			continue
		}
		_ = br.UnreadByte()
		isJSONObject = b == '{'
		break
	}
	if isJSONObject {
		var full struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Error   json.RawMessage `json:"error"`
			Message string          `json:"message"`
			Msg     string          `json:"msg"`
		}
		if err := json.NewDecoder(io.LimitReader(br, 16<<20)).Decode(&full); err != nil {
			return fmt.Errorf("bad completion response: %w", err)
		}
		if m := extractJSONErrorMessage(full.Error); m != "" {
			return errors.New(m)
		}
		if len(full.Choices) == 0 {
			if m := strings.TrimSpace(full.Message); m != "" {
				return errors.New(m)
			}
			if m := strings.TrimSpace(full.Msg); m != "" {
				return errors.New(m)
			}
		}
		for _, ch := range full.Choices {
			text := ch.Message.Content
			if text == "" {
				text = ch.Delta.Content
			}
			if text != "" && onDelta != nil {
				onDelta(text)
			}
		}
		return ctx.Err()
	}
	sc := bufio.NewScanner(br)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			return nil
		}
		var c chatChunk
		if err := json.Unmarshal([]byte(data), &c); err != nil {
			return fmt.Errorf("bad stream chunk: %w", err)
		}
		if c.Error != nil {
			return errors.New(c.Error.Message)
		}
		for _, ch := range c.Choices {
			if ch.Delta.Content != "" {
				onDelta(ch.Delta.Content)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return ctx.Err()
}

// ModelOption is one model a provider offers, for the pickers of the
// onboarding and the settings.
type ModelOption struct {
	ID     string
	Label  string
	Free   bool
	Images bool
	OCR    bool
}

// ListModels returns the models of an OpenAI-compatible API. OpenRouter's
// answer names each model and says its price, which the free models are
// read from; the free ones come first.
func ListModels(ctx context.Context, client *http.Client, baseURL, kind, key string) ([]ModelOption, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint(baseURL, "/models"), nil)
	if err != nil {
		return nil, err
	}
	authorize(req, kind, key)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, httpError(resp)
	}
	var list struct {
		Data []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			DisplayName string `json:"display_name"`
			Modalities  struct {
				Input []string `json:"input"`
			} `json:"modalities"`
			Pricing struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&list); err != nil {
		return nil, err
	}
	var out []ModelOption
	for _, m := range list.Data {
		id := strings.TrimPrefix(m.ID, "models/")
		if id == "" {
			continue
		}
		isOCR := IsDedicatedOCRModel(id)
		o := ModelOption{
			ID:     id,
			Label:  id,
			Images: slices.Contains(m.Modalities.Input, "image") || isOCR,
			OCR:    isOCR,
		}
		if m.DisplayName != "" && kind == KindMagpie {
			o.Label = m.DisplayName
		} else if m.Name != "" && kind == KindOpenRouter {
			o.Label = m.Name
		}
		if kind == KindOpenRouter {
			o.Free = strings.HasSuffix(id, ":free") || (m.Pricing.Prompt == "0" && m.Pricing.Completion == "0")
		}
		out = append(out, o)
	}
	slices.SortFunc(out, func(x, y ModelOption) int {
		if x.Free != y.Free {
			if x.Free {
				return -1
			}
			return 1
		}
		return strings.Compare(x.ID, y.ID)
	})
	return slices.CompactFunc(out, func(x, y ModelOption) bool { return x.ID == y.ID }), nil
}
