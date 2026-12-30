package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	for _, s := range []string{"cli", "mcp", "status", "translate", "tts", "flow"} {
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

	// ocr --json returns structured OCRResp (including codes when present)
	code, out, errOut = run("", "cli", "ocr", "--socket", sock, "--json", imgFile)
	if code != 0 {
		t.Fatalf("ocr --json (%d): out=%q err=%q", code, out, errOut)
	}
	var ocrResp ipc.OCRResp
	if err := json.Unmarshal([]byte(out), &ocrResp); err != nil || ocrResp.Text != "recognized png text" {
		t.Fatalf("ocr --json parse failed: out=%q err=%v", out, err)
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

type fakeCLIDesktop struct{}

func (fakeCLIDesktop) OpenPanel(_ context.Context, req ipc.DesktopOpenReq) (ipc.DesktopOpenResp, error) {
	return ipc.DesktopOpenResp{Opened: true, ActiveSlotID: "slot.translate", FlowID: req.FlowID}, nil
}

func (fakeCLIDesktop) CaptureRegion(_ context.Context, preferredFlowID string) ([]byte, string, bool, error) {
	return []byte("png"), preferredFlowID, false, nil
}

func (fakeCLIDesktop) Speak(_ context.Context, req ipc.TTSReq) (ipc.TTSResp, error) {
	return ipc.TTSResp{Spoken: true, Engine: req.Engine}, nil
}

func (fakeCLIDesktop) StopSpeech(context.Context) error {
	return nil
}

func TestCLIHistoryLayoutAndDesktopCommands(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "myaoi-cli-optin-*")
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
		DataDir: dir,
		Secrets: &memSecrets{m: map[string][]byte{"provider.openai": []byte("sk-cli")}},
		SystemOCR: func(context.Context, []byte) (string, error) {
			return "cli desktop ocr", nil
		},
		Stream: func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
			onDelta("译:" + strings.TrimSpace(r.User))
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Translate(context.Background(), core.TranslateRequest{Text: "cli history item", TargetLang: "简体中文"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := k.SetExternalPermissions(core.ExternalPermissions{
		HistoryMode: core.ExternalHistoryAll,
		AllowLayout: true,
		AllowDesktop: true,
	}); err != nil {
		t.Fatal(err)
	}

	sock := filepath.Join(dir, "myaoi.sock")
	srv := ipc.NewServerWithDesktop(k, sock, fakeCLIDesktop{})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	run := func(stdin string, args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := Run(context.Background(), args, strings.NewReader(stdin), &out, &errBuf, "0.1.0")
		return code, out.String(), errBuf.String()
	}

	// history --markdown
	code, out, errOut := run("", "cli", "history", "--socket", sock, "--markdown")
	if code != 0 || !strings.Contains(out, "cli history item") {
		t.Fatalf("cli history (%d): out=%q err=%q", code, out, errOut)
	}
	// layout set --pin-flow --target-lang + layout show
	code, out, errOut = run("", "cli", "layout", "set", "--socket", sock, "--pin-flow", "builtin.parallel_summary", "--target-lang", "English", "--json")
	if code != 0 || !strings.Contains(out, `"English"`) || !strings.Contains(out, `"builtin.parallel_summary"`) {
		t.Fatalf("cli layout set (%d): out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = run("", "cli", "layout", "show", "--socket", sock)
	if code != 0 || !strings.Contains(out, "English") {
		t.Fatalf("cli layout show (%d): out=%q err=%q", code, out, errOut)
	}
	// desktop open (no stdin hang!) & desktop capture
	code, out, errOut = run("", "cli", "desktop", "open", "--socket", sock, "--flow", "builtin.translate", "preview text")
	if code != 0 || !strings.Contains(out, "已唤起喵译主面板") {
		t.Fatalf("cli desktop open (%d): out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = run("", "cli", "desktop", "capture", "--socket", sock)
	if code != 0 || strings.TrimSpace(out) != "cli desktop ocr" {
		t.Fatalf("cli desktop capture (%d): out=%q err=%q", code, out, errOut)
	}
	// tts speak & stop
	code, out, errOut = run("", "cli", "tts", "--socket", sock, "hello speech")
	if code != 0 || !strings.Contains(out, "开始朗读") {
		t.Fatalf("cli tts speak (%d): out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = run("", "cli", "tts", "--socket", sock, "--stop")
	if code != 0 || !strings.Contains(out, "已停止朗读") {
		t.Fatalf("cli tts stop (%d): out=%q err=%q", code, out, errOut)
	}
}

func TestCLITTSSynthesizeOutFile(t *testing.T) {
	fakeMP3 := []byte("ID3-cli-out-mp3")
	aiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/audio/speech") {
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(fakeMP3)
			return
		}
		http.NotFound(w, r)
	}))
	defer aiSrv.Close()

	dir, err := os.MkdirTemp("/tmp", "myaoi-cli-tts-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	cfg := core.DefaultConfig()
	cfg.Providers = []core.Provider{{ID: "openai", Kind: core.KindOpenAI, Name: "OpenAI", BaseURL: aiSrv.URL + "/v1", Model: "gpt-4o-mini"}}
	cfg.TextProvider, cfg.TTSProvider = "openai", "openai"
	cfg.ExternalAPIEnabled = true
	cfg.ExternalProviders = []string{"openai"}

	k, err := core.NewWithConfig(cfg, core.Options{
		Secrets: &memSecrets{m: map[string][]byte{"provider.openai": []byte("sk-cli-tts")}},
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

	outMP3 := filepath.Join(dir, "out.mp3")
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"cli", "tts", "--socket", sock, "--engine", "ai", "--out", outMP3, "--json", "hello export"}, strings.NewReader(""), &out, &errBuf, "0.1.0")
	if code != 0 {
		t.Fatalf("cli tts --out failed (%d): out=%q err=%q", code, out.String(), errBuf.String())
	}
	raw, err := os.ReadFile(outMP3)
	if err != nil || string(raw) != string(fakeMP3) {
		t.Fatalf("exported mp3 mismatch: got=%q err=%v", raw, err)
	}
}
