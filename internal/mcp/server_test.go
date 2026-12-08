package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/internal/ipc"
)

type memSecrets struct{ m map[string][]byte }

func (s *memSecrets) Get(k string) ([]byte, error) {
	v, ok := s.m[k]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), v...), nil
}

func (s *memSecrets) Set(k string, v []byte) error {
	if v == nil {
		delete(s.m, k)
	} else {
		s.m[k] = append([]byte(nil), v...)
	}
	return nil
}

func startIPC(t *testing.T, stream core.StreamFunc) *ipc.Client {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "myaoi-mcp-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	cfg := core.DefaultConfig()
	cfg.Providers = []core.Provider{{ID: "openai", Kind: core.KindOpenAI, Name: "OpenAI", BaseURL: "https://api.openai.com/v1", Model: "test-model"}}
	cfg.TextProvider, cfg.OCRProvider, cfg.TemplateProvider = "openai", "openai", "openai"
	cfg.ExternalAPIEnabled = true
	cfg.ExternalProviders = []string{"openai"}

	if stream == nil {
		stream = func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
			if strings.Contains(r.System, "Available safe blocks:") {
				onDelta(`{"id":"custom.mcp_draft","name":"MCP草稿","description":"desc","input":"text","enabled":true,"stages":[{"id":"s1","steps":[{"id":"t","name":"去空白","block":"transform","config":{"op":"trim"}}]}]}`)
				return nil
			}
			onDelta("mcp-out:" + strings.TrimSpace(r.User))
			return nil
		}
	}
	k, err := core.NewWithConfig(cfg, core.Options{
		Secrets: &memSecrets{m: map[string][]byte{"provider.openai": []byte("sk-mcp-test")}},
		SystemOCR: func(context.Context, []byte) (string, error) {
			return "mcp ocr text", nil
		},
		Stream: stream,
	})
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "myaoi.sock")
	srv := ipc.NewServer(k, sock)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return ipc.NewClient(sock)
}

func TestMCPProtocolResourcesPromptsToolsAndProgress(t *testing.T) {
	client := startIPC(t, nil)
	srv := NewServer(client, "0.1.0")

	reqs := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"myaoi://status"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"prompts/list"}`,
		`{"jsonrpc":"2.0","id":5,"method":"prompts/get","params":{"name":"builtin.academic","arguments":{"text":"Hello"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"myaoi_translate","arguments":{"text":"world"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"myaoi_run_flow","arguments":{"flow_id":"builtin.parallel_summary","text":"long"},"_meta":{"progressToken":"tok-1"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"myaoi_save_flow","arguments":{"flow":{"id":"custom.bad","name":"bad","input":"text","stages":[{"steps":[{"id":"c","block":"command","config":{"program":"id"}}]}]}}}}`,
	}

	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(strings.Join(reqs, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}

	byID := map[string]map[string]any{}
	progressCount := 0
	sc := bufio.NewScanner(&out)
	for sc.Scan() {
		var msg map[string]any
		if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
			t.Fatalf("invalid json line %q: %v", sc.Text(), err)
		}
		if method, ok := msg["method"].(string); ok && method == "notifications/progress" {
			progressCount++
			continue
		}
		if id, ok := msg["id"]; ok {
			b, _ := json.Marshal(id)
			byID[string(b)] = msg
		}
	}

	if res, ok := byID["1"]["result"].(map[string]any); !ok || res["protocolVersion"] != "2025-03-26" {
		t.Fatalf("initialize bad: %+v", byID["1"])
	}
	if res, ok := byID["6"]["result"].(map[string]any); !ok || len(res["tools"].([]any)) != 5 {
		t.Fatalf("tools/list must expose exactly 5 tools: %+v", byID["6"])
	}
	if rawStatus, _ := json.Marshal(byID["3"]); strings.Contains(string(rawStatus), "sk-mcp-test") {
		t.Fatalf("status resource leaked secret: %s", rawStatus)
	}
	if rawPrompt, _ := json.Marshal(byID["5"]); !strings.Contains(string(rawPrompt), "Hello") {
		t.Fatalf("prompts/get did not render text: %s", rawPrompt)
	}
	if rawTr, _ := json.Marshal(byID["7"]); !strings.Contains(string(rawTr), "mcp-out:world") {
		t.Fatalf("myaoi_translate failed: %s", rawTr)
	}
	if progressCount == 0 {
		t.Error("expected notifications/progress during myaoi_run_flow")
	}
	if rawSave, _ := json.Marshal(byID["9"]); !strings.Contains(string(rawSave), `"isError":true`) {
		t.Fatalf("myaoi_save_flow must reject command block: %s", rawSave)
	}
}

func TestMCPCancelNotificationStopsInFlightTool(t *testing.T) {
	started := make(chan struct{})
	client := startIPC(t, func(ctx context.Context, _ core.ChatRequest, _ func(string)) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	srv := NewServer(client, "0.1.0")

	pr, pw := io.Pipe()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- srv.Serve(context.Background(), pr, &out)
	}()

	_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","id":42,"method":"tools/call","params":{"name":"myaoi_translate","arguments":{"text":"slow"}}}`+"\n")
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("tool did not start")
	}
	_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":42}}`+"\n")
	_ = pw.Close()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not finish after cancel")
	}
	if !strings.Contains(out.String(), `"id":42`) || !strings.Contains(out.String(), `"error"`) {
		t.Errorf("expected canceled error response for id 42, got %q", out.String())
	}
}
