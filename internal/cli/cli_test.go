package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func startTestServer(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "myaoi-cli-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	cfg := core.DefaultConfig()
	cfg.Providers = []core.Provider{{ID: "openai", Kind: core.KindOpenAI, Name: "OpenAI", BaseURL: "https://api.openai.com/v1", Model: "test-model"}}
	cfg.TextProvider, cfg.OCRProvider, cfg.TemplateProvider = "openai", "openai", "openai"
	cfg.ExternalAPIEnabled = true
	cfg.ExternalProviders = []string{"openai"}

	k, err := core.NewWithConfig(cfg, core.Options{
		Secrets: &memSecrets{m: map[string][]byte{"provider.openai": []byte("sk-test")}},
		SystemOCR: func(context.Context, []byte) (string, error) {
			return "recognized png text", nil
		},
		Stream: func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
			if strings.Contains(r.System, "Available safe blocks:") {
				onDelta(`{"id":"custom.drafted","name":"草稿流","description":"测试草稿","input":"text","enabled":true,"stages":[{"id":"s1","steps":[{"id":"t","name":"去空白","block":"transform","config":{"op":"trim"}}]}]}`)
				return nil
			}
			if strings.Contains(r.User, "bullet points") {
				onDelta("要点A")
				return nil
			}
			onDelta("译文:" + strings.TrimSpace(r.User))
			return nil
		},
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
	return sock
}

func TestIsSubcommandIgnoresMacPSN(t *testing.T) {
	if IsSubcommand("-psn_0_12345") {
		t.Error("must not intercept macOS -psn launch arg")
	}
	for _, s := range []string{"cli", "mcp", "status", "translate", "flow"} {
		if !IsSubcommand(s) {
			t.Errorf("%q should be recognized", s)
		}
	}
}

func TestCLIEndToEndCommands(t *testing.T) {
	sock := startTestServer(t)
	run := func(stdin string, args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := Run(context.Background(), args, strings.NewReader(stdin), &out, &errBuf, "0.1.0")
		return code, out.String(), errBuf.String()
	}

	// status --json & plain status
	code, out, errOut := run("", "cli", "status", "--socket", sock, "--json")
	if code != 0 || !strings.Contains(out, `"targetLang"`) || !strings.Contains(out, `"ocrEngine"`) || !strings.Contains(out, `"ocrProvider"`) {
		t.Fatalf("status failed (%d): out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = run("", "cli", "status", "--socket", sock)
	if code != 0 || !strings.Contains(out, "识别引擎:") {
		t.Fatalf("plain status failed (%d): out=%q err=%q", code, out, errOut)
	}

	// blocks --json (must not include http or command)
	code, out, errOut = run("", "blocks", "--socket", sock, "--json")
	if code != 0 || strings.Contains(out, `"http"`) || strings.Contains(out, `"command"`) {
		t.Fatalf("blocks failed (%d): out=%q err=%q", code, out, errOut)
	}

	// translate from stdin with streaming
	code, out, errOut = run("hello pipe", "cli", "translate", "--socket", sock, "--stream")
	if code != 0 || strings.TrimSpace(out) != "译文:hello pipe" {
		t.Fatalf("translate stream (%d): out=%q err=%q", code, out, errOut)
	}

	// ocr from PNG file
	imgFile := filepath.Join(t.TempDir(), "sample.png")
	if err := os.WriteFile(imgFile, []byte("fake-png"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = run("", "cli", "ocr", "--socket", sock, imgFile)
	if code != 0 || strings.TrimSpace(out) != "recognized png text" {
		t.Fatalf("ocr (%d): out=%q err=%q", code, out, errOut)
	}

	// flow run builtin.parallel_summary --json
	code, out, errOut = run("article", "cli", "flow", "run", "--socket", sock, "--json", "builtin.parallel_summary")
	if code != 0 {
		t.Fatalf("flow run (%d): out=%q err=%q", code, out, errOut)
	}
	var fres ipc.FlowResultJSON
	if err := json.Unmarshal([]byte(out), &fres); err != nil || len(fres.Branches) != 2 {
		t.Fatalf("flow run json=%q err=%v", out, err)
	}

	// flow draft --save -> flow list -> flow delete
	code, out, errOut = run("", "cli", "flow", "draft", "--socket", sock, "--save", "--json", "帮我做一个去空白流水线")
	if code != 0 || !strings.Contains(out, `"custom.drafted"`) {
		t.Fatalf("flow draft --save (%d): out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = run("", "cli", "flow", "list", "--socket", sock)
	if code != 0 || !strings.Contains(out, "custom.drafted") {
		t.Fatalf("flow list (%d): out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = run("", "cli", "flow", "delete", "--socket", sock, "custom.drafted")
	if code != 0 || !strings.Contains(out, "已删除") {
		t.Fatalf("flow delete (%d): out=%q err=%q", code, out, errOut)
	}

	// flow run --file <draft.json> dry-run from stdin without saving
	draftFile := filepath.Join(t.TempDir(), "draft.json")
	draftJSON := `{"id":"custom.inline_trim","name":"试跑去空白","description":"inline","input":"text","enabled":true,"stages":[{"id":"s1","steps":[{"id":"t","name":"去空白","block":"transform","config":{"op":"trim"}}]}]}`
	if err := os.WriteFile(draftFile, []byte(draftJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = run("  inline hello  ", "cli", "flow", "run", "--socket", sock, "--file", draftFile, "--json")
	if code != 0 {
		t.Fatalf("flow run --file (%d): out=%q err=%q", code, out, errOut)
	}
	var inlineRes ipc.FlowResultJSON
	if err := json.Unmarshal([]byte(out), &inlineRes); err != nil || inlineRes.FinalText != "inline hello" {
		t.Fatalf("inline flow run json=%q err=%v", out, err)
	}
	// Dry-run must not persist into flow list.
	code, out, errOut = run("", "cli", "flow", "list", "--socket", sock)
	if code != 0 || strings.Contains(out, "custom.inline_trim") {
		t.Fatalf("inline dry-run should not save flow: out=%q err=%q", out, errOut)
	}
	// Inline flow with elevated command block must be rejected.
	badFile := filepath.Join(t.TempDir(), "bad.json")
	badJSON := `{"id":"custom.bad_cmd","name":"bad","input":"text","enabled":true,"stages":[{"id":"s1","steps":[{"id":"c","block":"command","config":{"program":"id"}}]}]}`
	if err := os.WriteFile(badFile, []byte(badJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = run("hi", "cli", "flow", "run", "--socket", sock, "--file", badFile)
	if code != 1 || errOut == "" {
		t.Fatalf("expected elevated inline flow to fail with exit 1, got code=%d err=%q", code, errOut)
	}

	// Unreachable socket returns friendly error with exit code 1 and Settings › Advanced hint.
	code, _, errOut = run("", "cli", "status", "--socket", "/tmp/myaoi-missing-cli.sock")
	if code != 1 || !strings.Contains(errOut, "无法连接到运行中的喵译") || !strings.Contains(errOut, "设置 › 高级 › 外部 CLI / Agent 集成") {
		t.Errorf("offline error (%d): %q", code, errOut)
	}
}
