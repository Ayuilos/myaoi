package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type historyMemSecrets map[string][]byte

func (m historyMemSecrets) Get(key string) ([]byte, error) {
	v, ok := m[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), v...), nil
}

func (m historyMemSecrets) Set(key string, value []byte) error {
	if len(value) == 0 {
		delete(m, key)
		return nil
	}
	m[key] = append([]byte(nil), value...)
	return nil
}

func newHistoryTestCore(t *testing.T, dataDir string) *Core {
	t.Helper()
	secrets := historyMemSecrets{}
	_ = secrets.Set("provider.p1", []byte("sk-super-secret-token-12345"))
	cfg := DefaultConfig()
	cfg.Providers = []Provider{{ID: "p1", Kind: KindOpenAI, Name: "OpenAI", BaseURL: "https://api.example.com/v1", Model: "gpt-mini"}}
	cfg.TextProvider = "p1"
	cfg.OCRProvider = "p1"
	cfg.TemplateProvider = "p1"
	c, err := NewWithConfig(cfg, Options{
		DataDir:          dataDir,
		Secrets:          secrets,
		DisableDiscovery: true,
		DisableCatalog:   true,
		SystemOCR: func(_ context.Context, _ []byte) (string, error) {
			return "Recognized paragraph one.\n\nRecognized paragraph two.", nil
		},
		Stream: func(_ context.Context, req ChatRequest, onDelta func(string)) error {
			if strings.Contains(req.System, "localizing") {
				onDelta(`{"hello":"こんにちは"}`)
				return nil
			}
			if strings.Contains(req.System, "design JSON pipelines") {
				onDelta(`{"id":"custom.summary_test","name":"摘要","description":"摘要测试","input":"text","enabled":true,"stages":[{"id":"s1","steps":[{"id":"sum","name":"摘要","block":"prompt","config":{"prompt":"Summarize:\n{{prev}}"}}]}]}`)
				return nil
			}
			out := "TRANSLATED: " + req.User
			onDelta(out)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestHistoryPersistenceSearchStarDeleteAndRedaction(t *testing.T) {
	dir := t.TempDir()
	c := newHistoryTestCore(t, dir)

	// 1. Run a multi-stage parallel flow (OCR + unwrap + 2 parallel branches) with screenshot PNG.
	// By default HistorySaveScreenshots is false -> PNG should NOT be saved.
	pngBytes := []byte("\x89PNG\r\n\x1a\nfake-png-bytes")
	_, err := c.RunFlow(context.Background(), FlowRequest{
		FlowID: "builtin.ocr_academic",
		Input: FlowInput{
			Image:      pngBytes,
			TargetLang: "简体中文",
			Source:     SourceContext{AppID: "com.apple.Preview", AppName: "预览", Origin: OriginCapture},
		},
	}, nil)
	if err != nil {
		t.Fatalf("RunFlow ocr_academic: %v", err)
	}

	items := c.ListHistory(HistoryQuery{})
	if len(items) != 1 {
		t.Fatalf("got %d history entries, want 1", len(items))
	}
	ocrEntry := items[0]
	if ocrEntry.Kind != HistoryKindOCR || ocrEntry.Status != HistoryStatusOK {
		t.Fatalf("unexpected entry kind/status: %+v", ocrEntry)
	}
	if ocrEntry.ImageFile != "" {
		t.Fatalf("ImageFile should be empty when HistorySaveScreenshots is false, got %q", ocrEntry.ImageFile)
	}
	if len(ocrEntry.Steps) != 4 {
		t.Fatalf("expected 4 trace steps for builtin.ocr_academic, got %d", len(ocrEntry.Steps))
	}
	if !strings.Contains(ocrEntry.InputText, "Recognized paragraph one") {
		t.Fatalf("OCR output should populate searchable InputText, got %q", ocrEntry.InputText)
	}

	// 2. Enable HistorySaveScreenshots and run again -> PNG MUST be saved and readable.
	hs := c.Snapshot().Config.HistorySettings()
	hs.SaveScreenshots = true
	if err := c.SetHistorySettings(hs); err != nil {
		t.Fatal(err)
	}
	_, err = c.RunFlow(context.Background(), FlowRequest{
		FlowID: "builtin.ocr_translate",
		Input: FlowInput{
			Image:      pngBytes,
			TargetLang: "简体中文",
			Source:     SourceContext{AppID: "com.apple.Preview", AppName: "预览", Origin: OriginCapture},
		},
	}, nil)
	if err != nil {
		t.Fatalf("RunFlow ocr_translate: %v", err)
	}
	items = c.ListHistory(HistoryQuery{Filter: "ocr"})
	if len(items) != 2 {
		t.Fatalf("expected 2 OCR entries, got %d", len(items))
	}
	savedImgEntry := items[0]
	if savedImgEntry.ImageFile == "" {
		t.Fatalf("expected ImageFile when HistorySaveScreenshots is true")
	}
	gotPNG, err := c.ReadHistoryImage(savedImgEntry.ID)
	if err != nil || string(gotPNG) != string(pngBytes) {
		t.Fatalf("ReadHistoryImage = (%q, %v), want %q", gotPNG, err, pngBytes)
	}

	// 3. External translate + system locale gen + system draft flow.
	_, err = c.Translate(context.Background(), TranslateRequest{
		Text:       "Hierarchical attention mechanism",
		TargetLang: "简体中文",
		Source:     SourceContext{AppName: "CLI / MCP", Origin: OriginExternal},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GenerateLocalePack(context.Background(), LocaleGenRequest{
		TargetTag:  "ja",
		TargetName: "日本語",
		Entries:    []LocaleEntry{{Key: "hello", Source: "Hello"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.DraftFlow(context.Background(), "帮我做个摘要流水线", nil)
	if err != nil {
		t.Fatal(err)
	}

	// Verify filters & search.
	if got := c.ListHistory(HistoryQuery{Filter: "system_external"}); len(got) != 3 {
		t.Fatalf("system_external filter got %d entries, want 3", len(got))
	}
	if got := c.ListHistory(HistoryQuery{Text: "hierarchical"}); len(got) != 1 {
		t.Fatalf("search 'hierarchical' got %d entries, want 1", len(got))
	}

	// Star toggle & Markdown export.
	if err := c.SetHistoryStarred(ocrEntry.ID, true); err != nil {
		t.Fatal(err)
	}
	starred := c.ListHistory(HistoryQuery{Filter: "starred"})
	if len(starred) != 1 || starred[0].ID != ocrEntry.ID {
		t.Fatalf("starred filter = %+v", starred)
	}
	md := c.ExportHistoryMarkdown(starred)
	if !strings.Contains(md, "论文截图精读") || !strings.Contains(md, "Recognized paragraph one") {
		t.Fatalf("unexpected Markdown export:\n%s", md)
	}

	// Verify NO secret leaked to any JSONL file on disk.
	histDir := filepath.Join(dir, "history")
	files, err := os.ReadDir(histDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(histDir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "sk-super-secret-token-12345") {
			t.Fatalf("API key leaked into history JSONL file %s", f.Name())
		}
	}

	// Reopen from same DataDir and verify persistence + stats.
	c2 := newHistoryTestCore(t, dir)
	if got := c2.ListHistory(HistoryQuery{}); len(got) != 5 {
		t.Fatalf("reopened history count = %d, want 5", len(got))
	}
	stats := c2.HistoryStats()
	if stats.TotalAll != 5 || stats.Total7d != 5 || stats.StarredCount != 1 || len(stats.Daily) != 7 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	// Deleting the saved-screenshot entry removes its PNG file too.
	imgDiskPath := filepath.Join(dir, "history", "images", savedImgEntry.ImageFile)
	if _, err := os.Stat(imgDiskPath); err != nil {
		t.Fatalf("expected saved PNG at %s: %v", imgDiskPath, err)
	}
	if err := c2.DeleteHistory(savedImgEntry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(imgDiskPath); !os.IsNotExist(err) {
		t.Fatalf("expected PNG %s to be deleted with history entry", imgDiskPath)
	}
}

func TestHistoryPausedSkipsRecordingAndClearRemovesAll(t *testing.T) {
	c := newHistoryTestCore(t, "")
	hs := c.Snapshot().Config.HistorySettings()
	hs.Paused = true
	if err := c.SetHistorySettings(hs); err != nil {
		t.Fatal(err)
	}
	_, err := c.Translate(context.Background(), TranslateRequest{Text: "secret note", TargetLang: "简体中文"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.ListHistory(HistoryQuery{}); len(got) != 0 {
		t.Fatalf("expected 0 entries while paused, got %d", len(got))
	}

	hs.Paused = false
	if err := c.SetHistorySettings(hs); err != nil {
		t.Fatal(err)
	}
	_, _ = c.Translate(context.Background(), TranslateRequest{Text: "hello", TargetLang: "简体中文"}, nil)
	if got := c.ListHistory(HistoryQuery{}); len(got) != 1 {
		t.Fatalf("expected 1 entry after unpause, got %d", len(got))
	}
	if err := c.ClearHistory("all"); err != nil {
		t.Fatal(err)
	}
	if got := c.ListHistory(HistoryQuery{}); len(got) != 0 {
		t.Fatalf("expected 0 entries after ClearHistory, got %d", len(got))
	}
}

func TestSafeHistoryImageNameRejectsTraversal(t *testing.T) {
	for _, bad := range []string{"", "../secret.png", "a/b.png", `a\b.png`, "note.txt", ".."} {
		if safeHistoryImageName(bad) {
			t.Errorf("safeHistoryImageName(%q) = true, want false", bad)
		}
	}
	if !safeHistoryImageName("20261209T100000-1.png") {
		t.Errorf("valid image name rejected")
	}
}
