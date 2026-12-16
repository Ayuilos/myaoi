package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
)

type memSecretStore struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (s *memSecretStore) Get(key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), v...), nil
}

func (s *memSecretStore) Set(key string, val []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if val == nil {
		delete(s.m, key)
	} else {
		s.m[key] = append([]byte(nil), val...)
	}
	return nil
}

func newTestIPC(t *testing.T, stream core.StreamFunc, allowedProviders []string) (*core.Core, *Server, *Client) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "myaoi-ipc-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	cfg := core.DefaultConfig()
	cfg.Providers = []core.Provider{
		{ID: "openai", Kind: core.KindOpenAI, Name: "OpenAI", BaseURL: "https://api.openai.com/v1", Model: "test-model"},
		{ID: "workbuddy", Kind: core.KindWorkbuddy, Name: "WorkBuddy", BaseURL: core.WorkBuddyAPI, Model: "wb-model"},
	}
	cfg.TextProvider = "openai"
	cfg.OCRProvider = "openai"
	cfg.TemplateProvider = "openai"
	cfg.ExternalAPIEnabled = true
	cfg.ExternalProviders = allowedProviders

	secrets := &memSecretStore{m: map[string][]byte{
		"provider.openai":    []byte("sk-super-secret-value-9999"),
		"provider.workbuddy": []byte("sk-wb-secret-8888"),
	}}
	if stream == nil {
		stream = func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
			onDelta("out:" + strings.TrimSpace(r.User))
			return nil
		}
	}
	k, err := core.NewWithConfig(cfg, core.Options{
		Secrets: secrets,
		Stream:  stream,
		SystemOCR: func(context.Context, []byte) (string, error) {
			return "offline vision text", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	sock := filepath.Join(dir, "myaoi.sock")
	srv := NewServer(k, sock)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return k, srv, NewClient(sock)
}

func TestIPCSocketPermissionsRedactionAndSafeFiltering(t *testing.T) {
	k, srv, cli := newTestIPC(t, nil, []string{"openai"})
	if runtime.GOOS != "windows" {
		st, err := os.Stat(srv.SocketPath())
		if err != nil {
			t.Fatal(err)
		}
		if perm := st.Mode().Perm(); perm != 0o600 {
			t.Errorf("socket perm = %o, want 0600", perm)
		}
	}

	// Admin saves an elevated http flow; IPC MUST NOT list or run it.
	if err := k.SetElevatedBlocks(true, true); err != nil {
		t.Fatal(err)
	}
	elevated := core.Flow{
		ID: "custom.secret_hook", Name: "高阶钩子", Input: core.MediaText, Enabled: true,
		Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "h", Block: "http", Config: map[string]any{"url": "https://example.com"}}}}},
	}
	if _, err := k.SaveFlowAdmin(elevated); err != nil {
		t.Fatal(err)
	}

	status, err := cli.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(status)
	if strings.Contains(string(raw), "sk-super-secret") || strings.Contains(string(raw), "sk-wb-secret") {
		t.Fatalf("status leaked secret: %s", raw)
	}

	blocks, err := cli.Blocks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range blocks {
		if b.Trust != core.TrustSafe {
			t.Errorf("IPC exposed non-safe block %q (%s)", b.Kind, b.Trust)
		}
	}

	flows, err := cli.Flows(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(flows, func(f core.Flow) bool { return f.ID == "custom.secret_hook" }) {
		t.Errorf("IPC exposed elevated flow in /v1/flows")
	}
	if _, err := cli.RunFlow(context.Background(), RunFlowReq{FlowID: "custom.secret_hook", Text: "x"}, nil); err == nil {
		t.Error("IPC executed elevated flow by ID")
	}
	if _, err := cli.SaveFlow(context.Background(), elevated); err == nil {
		t.Error("IPC saved elevated flow")
	}
}

func TestIPCProviderAllowlistOfflineBypassAndStreaming(t *testing.T) {
	// Only openai is authorized; workbuddy is NOT authorized.
	_, _, cli := newTestIPC(t, nil, []string{"openai"})

	// Authorized provider succeeds + streams.
	var deltas []string
	res, err := cli.Translate(context.Background(), TranslateReq{Text: "hello", TargetLang: "简体中文"}, func(d string) {
		deltas = append(deltas, d)
	})
	if err != nil {
		t.Fatalf("authorized translate failed: %v", err)
	}
	if res.Text != "out:hello" || strings.Join(deltas, "") != "out:hello" {
		t.Errorf("res=%+v deltas=%v", res, deltas)
	}

	// Unauthorized WorkBuddy provider is rejected.
	if _, err := cli.Translate(context.Background(), TranslateReq{Text: "hello", ProviderID: "workbuddy"}, nil); err == nil || !strings.Contains(err.Error(), "未授权") {
		t.Errorf("expected allowlist denial for workbuddy, got %v", err)
	}

	// Pure offline transform flow & offline Vision OCR work even with ZERO authorized providers!
	_, _, offlineCli := newTestIPC(t, nil, nil)
	if _, err := offlineCli.Translate(context.Background(), TranslateReq{Text: "hello"}, nil); err == nil {
		t.Error("translate should fail when ExternalProviders is empty")
	}
	text, err := offlineCli.RecognizeImage(context.Background(), []byte("png"))
	if err != nil || text != "offline vision text" {
		t.Errorf("offline OCR = %q, err = %v", text, err)
	}
	trimFlow := core.Flow{
		ID: "custom.trim", Name: "去空白", Input: core.MediaText, Enabled: true,
		Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "t", Block: "transform", Config: map[string]any{"op": "trim"}}}}},
	}
	var events []core.FlowEventKind
	fres, err := offlineCli.RunFlow(context.Background(), RunFlowReq{Inline: &trimFlow, Text: "  hi  "}, func(ev FlowEventJSON) {
		events = append(events, ev.Kind)
	})
	if err != nil || fres.FinalText != "hi" || !slices.Contains(events, core.EventFlowDone) {
		t.Errorf("offline transform flow = %+v events=%v err=%v", fres, events, err)
	}
}

func TestIPCConcurrencyThrottle(t *testing.T) {
	var inFlight atomic.Int32
	var maxSeen atomic.Int32
	stream := func(ctx context.Context, r core.ChatRequest, onDelta func(string)) error {
		cur := inFlight.Add(1)
		for {
			prev := maxSeen.Load()
			if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer inFlight.Add(-1)
		time.Sleep(60 * time.Millisecond)
		onDelta("ok")
		return nil
	}
	_, _, cli := newTestIPC(t, stream, []string{"openai"})

	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range 6 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = cli.Translate(context.Background(), TranslateReq{Text: "hi"}, nil)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("req %d failed: %v", i, err)
		}
	}
	if peak := maxSeen.Load(); peak > defaultMaxConcurrentLLM {
		t.Errorf("peak concurrent LLM calls = %d, want <= %d", peak, defaultMaxConcurrentLLM)
	}

	// Unreachable socket yields ErrNotRunning with updated Settings › Advanced hint.
	dead := NewClient("/tmp/myaoi-nonexistent-test-999.sock")
	if _, err := dead.Status(context.Background()); !errors.Is(err, ErrNotRunning) || !strings.Contains(err.Error(), "设置 › 高级 › 外部 CLI / Agent 集成") {
		t.Errorf("dead socket err = %v, want ErrNotRunning mentioning 设置 › 高级 › 外部 CLI / Agent 集成", err)
	}
}

func TestIPCOCRAndDraftFlowRecordExternalHistory(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "myaoi-ipc-hist-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	cfg := core.DefaultConfig()
	cfg.Providers = []core.Provider{
		{ID: "openai", Kind: core.KindOpenAI, Name: "OpenAI", BaseURL: "https://api.openai.com/v1", Model: "test-model"},
	}
	cfg.TextProvider = "openai"
	cfg.OCRProvider = "openai"
	cfg.TemplateProvider = "openai"
	cfg.OCREngine = core.OCRAI
	cfg.ExternalAPIEnabled = true
	cfg.ExternalProviders = []string{"openai"}

	secrets := &memSecretStore{m: map[string][]byte{
		"provider.openai": []byte("sk-super-secret-value-9999"),
	}}
	k, err := core.NewWithConfig(cfg, core.Options{
		DataDir: dir,
		Secrets: secrets,
		Stream: func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
			if strings.Contains(r.System, "Available safe blocks:") {
				onDelta(`{"id":"custom.ext_draft","name":"外部草稿","description":"desc","input":"text","enabled":true,"stages":[{"id":"s1","steps":[{"id":"t","name":"去空白","block":"transform","config":{"op":"trim"}}]}]}`)
				return nil
			}
			onDelta("ai-ocr-text")
			return nil
		},
		SystemOCR: func(context.Context, []byte) (string, error) {
			return "sys-ocr-text", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "myaoi.sock")
	srv := NewServer(k, sock)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	cli := NewClient(sock)

	// 1. AI OCR via IPC must record HistoryKindExternal + OriginExternal.
	if text, err := cli.RecognizeImage(context.Background(), []byte("png")); err != nil || text != "ai-ocr-text" {
		t.Fatalf("AI RecognizeImage = (%q, %v)", text, err)
	}
	// 2. System OCR via IPC (authorized OCRProvider path) must also record HistoryKindExternal.
	if err := k.SetOCREngine(core.OCRSystem); err != nil {
		t.Fatal(err)
	}
	if text, err := cli.RecognizeImage(context.Background(), []byte("png")); err != nil || text != "sys-ocr-text" {
		t.Fatalf("System RecognizeImage = (%q, %v)", text, err)
	}
	// 3. DraftFlow via IPC must record HistoryKindExternal + OriginExternal.
	if draft, err := cli.DraftFlow(context.Background(), "去空白", nil); err != nil || draft.ID != "custom.ext_draft" {
		t.Fatalf("DraftFlow = (%+v, %v)", draft, err)
	}

	entries := k.ListHistory(core.HistoryQuery{})
	if len(entries) != 3 {
		t.Fatalf("history len = %d, want 3: %+v", len(entries), entries)
	}
	for _, e := range entries {
		if e.Kind != core.HistoryKindExternal || e.Source.Origin != core.OriginExternal {
			t.Errorf("history entry %q (%s): Kind=%q Origin=%q, want external/external", e.Title, e.ID, e.Kind, e.Source.Origin)
		}
	}
}

func TestIPCRunFlowOCRProviderAuthorizationAndStatus(t *testing.T) {
	ocrOnlyFlow := core.Flow{
		ID: "custom.ocr_only", Name: "仅识图", Input: core.MediaImage, Enabled: true,
		Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "ocr", Block: "ocr", Config: map[string]any{"engine": "auto"}}}}},
	}

	// Case 1: TextProvider (openai) is allowed, OCRProvider (workbuddy) is NOT allowed, OCREngine=ai.
	k, _, cli := newTestIPC(t, nil, []string{"openai"})
	if err := k.SetOCREngine(core.OCRAI); err != nil {
		t.Fatal(err)
	}
	if err := k.SetSceneAssignments(
		core.SceneTarget{ProviderID: "openai"},
		core.SceneTarget{ProviderID: "workbuddy", Model: "wb-ocr"},
		core.SceneTarget{ProviderID: "openai"},
	); err != nil {
		t.Fatal(err)
	}
	st, err := cli.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.OCREngine != core.OCRAI || st.OCRProvider != "workbuddy" || st.OCRModel != "wb-ocr" {
		t.Fatalf("status OCR fields = (%q, %q, %q), want (ai, workbuddy, wb-ocr)", st.OCREngine, st.OCRProvider, st.OCRModel)
	}
	raw, _ := json.Marshal(st)
	if strings.Contains(string(raw), "sk-super-secret") || strings.Contains(string(raw), "sk-wb-secret") {
		t.Fatalf("status leaked secret: %s", raw)
	}
	if _, err := cli.RunFlow(context.Background(), RunFlowReq{Inline: &ocrOnlyFlow, ImageBase64: "cG5n"}, nil); err == nil || !strings.Contains(err.Error(), "未授权") {
		t.Fatalf("expected OCRProvider authorization denial for workbuddy, got %v", err)
	}

	// Case 2: TextProvider (openai) is NOT allowed, OCRProvider (workbuddy) IS allowed, OCREngine=ai.
	k2, _, cli2 := newTestIPC(t, func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
		onDelta("ocr-from:" + r.Model)
		return nil
	}, []string{"workbuddy"})
	if err := k2.SetOCREngine(core.OCRAI); err != nil {
		t.Fatal(err)
	}
	if err := k2.SetSceneAssignments(
		core.SceneTarget{ProviderID: "openai"},
		core.SceneTarget{ProviderID: "workbuddy", Model: "wb-ocr"},
		core.SceneTarget{ProviderID: "openai"},
	); err != nil {
		t.Fatal(err)
	}
	res, err := cli2.RunFlow(context.Background(), RunFlowReq{Inline: &ocrOnlyFlow, ImageBase64: "cG5n"}, nil)
	if err != nil {
		t.Fatalf("authorized OCRProvider flow failed: %v", err)
	}
	if res.FinalText != "ocr-from:wb-ocr" {
		t.Fatalf("FinalText = %q, want ocr-from:wb-ocr", res.FinalText)
	}
}

func TestIPCSystemOCRFallbackRespectsExternalAllowlist(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "myaoi-ipc-ocr-fallback-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	var llmCalls atomic.Int32
	cfg := core.DefaultConfig()
	cfg.Providers = []core.Provider{
		{ID: "openai", Kind: core.KindOpenAI, Name: "OpenAI", BaseURL: "https://api.openai.com/v1", Model: "test-model"},
		{ID: "workbuddy", Kind: core.KindWorkbuddy, Name: "WorkBuddy", BaseURL: core.WorkBuddyAPI, Model: "wb-model"},
	}
	cfg.TextProvider = "openai"
	cfg.OCRProvider = "workbuddy"
	cfg.TemplateProvider = "openai"
	cfg.OCREngine = core.OCRSystem
	cfg.ExternalAPIEnabled = true
	cfg.ExternalProviders = nil // zero authorized external providers

	secrets := &memSecretStore{m: map[string][]byte{
		"provider.openai":    []byte("sk-super-secret-value-9999"),
		"provider.workbuddy": []byte("sk-wb-secret-8888"),
	}}
	k, err := core.NewWithConfig(cfg, core.Options{
		Secrets: secrets,
		Stream: func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
			llmCalls.Add(1)
			onDelta("unauthorized-ai-ocr")
			return nil
		},
		SystemOCR: func(context.Context, []byte) (string, error) {
			return "", errors.ErrUnsupported
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "myaoi.sock")
	srv := NewServer(k, sock)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	cli := NewClient(sock)

	// 1. POST /v1/ocr must NOT fall through to unauthorized OCRProvider when SystemOCR returns ErrUnsupported.
	if _, err := cli.RecognizeImage(context.Background(), []byte("png")); err == nil || !strings.Contains(err.Error(), "未授权") {
		t.Fatalf("expected unauthorized error from /v1/ocr fallback, got %v", err)
	}
	// 2. POST /v1/flows/run with auto OCR step (even targeting explicit workbuddy) must pin to system and NOT call AI.
	autoFlow := core.Flow{
		ID: "custom.auto_ocr", Name: "自动识图", Input: core.MediaImage, Enabled: true,
		Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "ocr", Block: "ocr", Provider: "workbuddy", Config: map[string]any{"engine": "auto"}}}}},
	}
	if _, err := cli.RunFlow(context.Background(), RunFlowReq{Inline: &autoFlow, ImageBase64: "cG5n"}, nil); err == nil {
		t.Fatalf("expected system-pinned auto OCR flow to fail when SystemOCR is unsupported")
	}
	if llmCalls.Load() != 0 {
		t.Fatalf("unauthorized LLM was called %d times on system OCR fallback", llmCalls.Load())
	}

	// 3. When SystemOCR succeeds, both /v1/ocr and /v1/flows/run work offline with zero authorized providers.
	_, _, cliOffline := newTestIPC(t, func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		t.Errorf("unexpected LLM call during offline system OCR")
		onDelta("bad")
		return nil
	}, nil)
	ocrText, err := cliOffline.RecognizeImage(context.Background(), []byte("png"))
	if err != nil || ocrText != "offline vision text" {
		t.Fatalf("offline /v1/ocr = (%q, %v), want offline vision text", ocrText, err)
	}
	flowRes, err := cliOffline.RunFlow(context.Background(), RunFlowReq{Inline: &autoFlow, ImageBase64: "cG5n"}, nil)
	if err != nil || flowRes.FinalText != "offline vision text" {
		t.Fatalf("offline auto OCR flow = (%+v, %v), want offline vision text", flowRes, err)
	}
}
