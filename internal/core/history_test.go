package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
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

func TestHistoryLargeLineAndCorruptLinePreserveData(t *testing.T) {
	dir := t.TempDir()
	histDir := filepath.Join(dir, "history")
	if err := os.MkdirAll(histDir, 0o700); err != nil {
		t.Fatal(err)
	}
	ts1 := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	ts2 := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	bigEntry := HistoryEntry{
		ID:        "big-line-1",
		CreatedAt: ts1,
		Kind:      HistoryKindTranslate,
		Status:    HistoryStatusOK,
		Title:     "Big Line",
		InputText: strings.Repeat("A", 5*1024*1024), // > 4 MB
	}
	afterEntry := HistoryEntry{
		ID:         "after-big-2",
		CreatedAt:  ts2,
		Kind:       HistoryKindTranslate,
		Status:     HistoryStatusOK,
		Title:      "After Big",
		InputText:  "still visible after 5MB line",
		OutputText: "ok",
	}
	b1, _ := json.Marshal(bigEntry)
	b2, _ := json.Marshal(afterEntry)
	monthFile := filepath.Join(histDir, "2026-12.jsonl")
	raw := string(b1) + "\n{corrupt-json-line\n" + string(b2) + "\n"
	if err := os.WriteFile(monthFile, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	hs := newHistoryStore(dir)
	items := hs.Query(HistoryQuery{})
	if len(items) != 2 {
		t.Fatalf("expected both entries (>4MB and subsequent), got %d", len(items))
	}
	// Starring one entry rewrites the month file AFTER backing up the corrupt original.
	if err := hs.SetStarred("after-big-2", true); err != nil {
		t.Fatalf("SetStarred: %v", err)
	}
	bakData, err := os.ReadFile(monthFile + ".bak")
	if err != nil {
		t.Fatalf("expected backup file for corrupt month: %v", err)
	}
	if !strings.Contains(string(bakData), "{corrupt-json-line") {
		t.Fatalf("backup file missing original corrupt line")
	}
	// Reopen: both valid entries must still be present (neither silently lost).
	hs2 := newHistoryStore(dir)
	if got := hs2.Query(HistoryQuery{}); len(got) != 2 {
		t.Fatalf("reopened entries = %d, want 2", len(got))
	}
}

func TestHistoryRedactsLeakedSecrets(t *testing.T) {
	dir := t.TempDir()
	secrets := historyMemSecrets{}
	_ = secrets.Set("provider.p1", []byte("sk-super-secret-token-12345"))
	cfg := DefaultConfig()
	cfg.Providers = []Provider{{ID: "p1", Kind: KindOpenAI, Name: "OpenAI", BaseURL: "https://api.example.com/v1", Model: "gpt-mini"}}
	cfg.TextProvider = "p1"
	c, err := NewWithConfig(cfg, Options{
		DataDir:          dir,
		Secrets:          secrets,
		DisableDiscovery: true,
		DisableCatalog:   true,
		Stream: func(_ context.Context, _ ChatRequest, _ func(string)) error {
			return errors.New("HTTP 401: Authorization: Bearer sk-super-secret-token-12345 and sk-ant-api03-abcdef1234567890")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Translate(context.Background(), TranslateRequest{Text: "hello", TargetLang: "简体中文"}, nil)

	items := c.ListHistory(HistoryQuery{})
	if len(items) != 1 {
		t.Fatalf("expected 1 error entry, got %d", len(items))
	}
	if strings.Contains(items[0].ErrText, "sk-super-secret-token-12345") || strings.Contains(items[0].ErrText, "sk-ant-api03-abcdef1234567890") {
		t.Fatalf("secret leaked in in-memory ErrText: %q", items[0].ErrText)
	}
	if !strings.Contains(items[0].ErrText, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] marker in ErrText, got %q", items[0].ErrText)
	}
	histDir := filepath.Join(dir, "history")
	files, _ := os.ReadDir(histDir)
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".jsonl") {
			raw, _ := os.ReadFile(filepath.Join(histDir, f.Name()))
			if strings.Contains(string(raw), "sk-super-secret-token-12345") || strings.Contains(string(raw), "sk-ant-api03-abcdef1234567890") {
				t.Fatalf("secret leaked into on-disk JSONL %s", f.Name())
			}
		}
	}
}

func TestHistoryStarredExemptFromRetentionAndExternalQuota(t *testing.T) {
	hs := newHistoryStore("")
	cfg := DefaultConfig()
	cfg.HistoryRetentionDays = 7
	cfg.HistoryMaxEntries = 500 // valid sanitized cap; maxExternal = max(100, 500/4) = 125

	now := time.Now().UTC()
	// Add an old starred entry (>7 days old) and 505 newer local entries.
	oldStar := hs.Append(HistoryEntry{
		ID:        "old-star",
		CreatedAt: now.AddDate(0, 0, -30),
		Kind:      HistoryKindTranslate,
		Status:    HistoryStatusOK,
		Title:     "Important Paper",
		Starred:   true,
	}, nil, cfg)
	if !oldStar.Starred {
		t.Fatal("expected starred entry")
	}
	for i := range 505 {
		hs.Append(HistoryEntry{
			ID:        fmt.Sprintf("local-%d", i),
			CreatedAt: now.Add(-time.Duration(i) * time.Second),
			Kind:      HistoryKindTranslate,
			Status:    HistoryStatusOK,
			Title:     fmt.Sprintf("Local %d", i),
		}, nil, cfg)
	}
	// Flood with 150 external entries -> local entries must NOT be evicted!
	for i := range 150 {
		hs.Append(HistoryEntry{
			ID:        fmt.Sprintf("ext-%d", i),
			CreatedAt: now.Add(time.Duration(i+1) * time.Second),
			Kind:      HistoryKindExternal,
			Status:    HistoryStatusOK,
			Title:     fmt.Sprintf("Ext %d", i),
		}, nil, cfg)
	}
	if _, ok := hs.Get("old-star"); !ok {
		t.Fatal("starred entry must survive retention days and max entries pruning")
	}
	localCount := 0
	extCount := 0
	for _, e := range hs.Query(HistoryQuery{}) {
		switch e.Kind {
		case HistoryKindTranslate:
			if !e.Starred {
				localCount++
			}
		case HistoryKindExternal:
			extCount++
		}
	}
	if localCount != 500 {
		t.Fatalf("expected 500 unstarred local entries preserved despite external burst, got %d", localCount)
	}
	if extCount != 125 {
		t.Fatalf("expected external entries capped at 125, got %d", extCount)
	}
}

func TestHistoryUTCMonthDedupAndUnknownClearFilter(t *testing.T) {
	dir := t.TempDir()
	histDir := filepath.Join(dir, "history")
	if err := os.MkdirAll(histDir, 0o700); err != nil {
		t.Fatal(err)
	}
	ts := time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC)
	e := HistoryEntry{ID: "tz-dup-1", CreatedAt: ts, Kind: HistoryKindTranslate, Status: HistoryStatusOK, Title: "TZ Entry"}
	line, _ := json.Marshal(e)
	// Write the same ID into two month files (simulating timezone shift).
	_ = os.WriteFile(filepath.Join(histDir, "2026-11.jsonl"), append(line, '\n'), 0o600)
	_ = os.WriteFile(filepath.Join(histDir, "2026-12.jsonl"), append(line, '\n'), 0o600)

	hs := newHistoryStore(dir)
	if got := hs.Query(HistoryQuery{}); len(got) != 1 {
		t.Fatalf("expected deduplicated count 1, got %d", len(got))
	}
	// Unknown filter must error and delete nothing.
	if err := hs.Clear("unknown_filter_xyz"); err == nil {
		t.Fatal("expected error for unknown Clear filter")
	}
	if got := hs.Query(HistoryQuery{}); len(got) != 1 {
		t.Fatalf("unknown filter should not delete entries, got %d", len(got))
	}
	// Deleting the entry must remove it from BOTH month files so it never resurrects.
	if err := hs.Delete("tz-dup-1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	hs2 := newHistoryStore(dir)
	if got := hs2.Query(HistoryQuery{}); len(got) != 0 {
		t.Fatalf("deleted entry resurrected on reload: %+v", got)
	}
}

func TestHistoryConcurrentAppendAndQuery(t *testing.T) {
	hs := newHistoryStore(t.TempDir())
	cfg := DefaultConfig()
	var wg sync.WaitGroup
	for g := range 4 {
		g := g
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 20 {
				hs.Append(HistoryEntry{
					Kind:       HistoryKindTranslate,
					Status:     HistoryStatusOK,
					Title:      fmt.Sprintf("g%d-%d", g, i),
					InputText:  "hello",
					OutputText: "你好",
				}, nil, cfg)
				_ = hs.Query(HistoryQuery{Text: "hello", Limit: 10})
				_ = hs.Stats(time.Now())
			}
		}()
	}
	wg.Wait()
	if got := len(hs.Query(HistoryQuery{})); got != 80 {
		t.Fatalf("expected 80 entries after concurrent appends, got %d", got)
	}
}

func TestHistoryResolvesLiveProviderNameAndFallsBackWhenDeleted(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.Providers = []Provider{
		{ID: "custom", Kind: KindCustom, Name: "Old Gateway", BaseURL: "http://100.64.0.3:3425/v1", Model: "deepseek-v4.1-flash"},
		{ID: "backup", Kind: KindCustom, Name: "Backup", BaseURL: "http://127.0.0.1:11434/v1", Model: "qwen3"},
	}
	cfg.TextProvider = "custom"
	c, err := NewWithConfig(cfg, Options{
		DataDir:          dir,
		DisableDiscovery: true,
		DisableCatalog:   true,
		Stream: func(_ context.Context, _ ChatRequest, onDelta func(string)) error {
			onDelta("译文")
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Translate(context.Background(), TranslateRequest{Text: "hello", TargetLang: "简体中文"}, nil); err != nil {
		t.Fatalf("Translate: %v", err)
	}

	// Rename provider "custom" -> "Magpie LAN".
	if _, err := c.SaveProvider(Provider{
		ID: "custom", Kind: KindCustom, Name: "Magpie LAN", BaseURL: "http://100.64.0.3:3425/v1", Model: "deepseek-v4.1-flash",
	}, ""); err != nil {
		t.Fatalf("SaveProvider rename: %v", err)
	}

	// ListHistory & search by the new name should resolve live name.
	list := c.ListHistory(HistoryQuery{Text: "Magpie LAN"})
	if len(list) != 1 || list[0].ProviderName != "Magpie LAN" {
		t.Fatalf("ListHistory after rename = %+v, want ProviderName=Magpie LAN", list)
	}
	if len(list[0].Steps) == 0 || list[0].Steps[0].ProviderName != "Magpie LAN" {
		t.Fatalf("step ProviderName after rename = %+v, want Magpie LAN", list[0].Steps)
	}

	// GetHistory should also resolve live name.
	got, ok := c.GetHistory(list[0].ID)
	if !ok || got.ProviderName != "Magpie LAN" || got.Steps[0].ProviderName != "Magpie LAN" {
		t.Fatalf("GetHistory after rename = (%+v, %v), want Magpie LAN", got, ok)
	}

	// HistoryStats should aggregate under the renamed provider name.
	stats := c.HistoryStats()
	if len(stats.Models) == 0 || stats.Models[0].ProviderName != "Magpie LAN" {
		t.Fatalf("HistoryStats models after rename = %+v, want Magpie LAN", stats.Models)
	}

	// ExportHistoryMarkdown should also use the live provider name even if passed raw entries.
	raw := c.history.Query(HistoryQuery{})
	if md := c.ExportHistoryMarkdown(raw); !strings.Contains(md, "Magpie LAN") {
		t.Fatalf("ExportHistoryMarkdown missing renamed provider: %s", md)
	}

	// Deleting the provider must gracefully fall back to the recorded snapshot name ("Old Gateway").
	if err := c.DeleteProvider("custom"); err != nil {
		t.Fatalf("DeleteProvider: %v", err)
	}
	afterDel := c.ListHistory(HistoryQuery{})
	if len(afterDel) != 1 || afterDel[0].ProviderName != "Old Gateway" {
		t.Fatalf("ListHistory after delete = %+v, want fallback Old Gateway", afterDel)
	}
}

func TestHistoryRecognizeImageAttributesActualFallbackProvider(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.OCREngine = OCRSystem
	cfg.Providers = []Provider{
		{ID: "vision-p", Kind: KindCustom, Name: "Vision Gateway", BaseURL: "http://127.0.0.1:3425/v1", Model: "gpt-vision"},
	}
	cfg.TextProvider = "vision-p"
	cfg.OCRProvider = "vision-p"

	c, err := NewWithConfig(cfg, Options{
		DataDir:          dir,
		DisableDiscovery: true,
		DisableCatalog:   true,
		SystemOCR: func(context.Context, []byte) (string, error) {
			return "", errors.ErrUnsupported
		},
		Stream: func(_ context.Context, _ ChatRequest, onDelta func(string)) error {
			onDelta("recognized via AI")
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.RecognizeImage(context.Background(), []byte("\x89PNG\r\n\x1a\n"))
	if err != nil || got != "recognized via AI" {
		t.Fatalf("RecognizeImage = (%q, %v), want recognized via AI", got, err)
	}
	items := c.ListHistory(HistoryQuery{})
	if len(items) != 1 {
		t.Fatalf("expected 1 OCR history entry, got %d", len(items))
	}
	if items[0].ProviderID != "vision-p" || items[0].ProviderName != "Vision Gateway" || items[0].Model != "gpt-vision" {
		t.Fatalf("OCR fallback misattributed: %+v", items[0])
	}
}

func TestHistoryFlowSystemOCRUsesPlatformName(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.OCREngine = OCRSystem
	cfg.Providers = []Provider{
		{ID: "text-p", Kind: KindCustom, Name: "Local Gateway", BaseURL: "http://127.0.0.1:3425/v1", Model: "mini"},
	}
	cfg.TextProvider = "text-p"
	cfg.OCRProvider = "text-p"

	c, err := NewWithConfig(cfg, Options{
		DataDir:          dir,
		DisableDiscovery: true,
		DisableCatalog:   true,
		SystemOCR: func(context.Context, []byte) (string, error) {
			return "hello from local ocr", nil
		},
		Stream: func(_ context.Context, _ ChatRequest, onDelta func(string)) error {
			onDelta("translated text")
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.RunFlow(context.Background(), FlowRequest{
		FlowID: "builtin.ocr_translate",
		Input:  FlowInput{Image: []byte("\x89PNG\r\n\x1a\n"), TargetLang: "简体中文"},
	}, nil)
	if err != nil {
		t.Fatalf("RunFlow: %v", err)
	}
	if res.FinalText != "translated text" {
		t.Fatalf("FinalText = %q, want translated text", res.FinalText)
	}
	items := c.ListHistory(HistoryQuery{})
	if len(items) != 1 || len(items[0].Steps) < 1 {
		t.Fatalf("expected 1 flow history entry with steps, got %+v", items)
	}
	ocrStep := items[0].Steps[0]
	if ocrStep.ProviderID != "" || ocrStep.ProviderName != systemOCRName() || ocrStep.Model != "system-ocr" {
		t.Fatalf("OCR step attribution = (%q, %q, %q), want (%q, %q, %q)",
			ocrStep.ProviderID, ocrStep.ProviderName, ocrStep.Model, "", systemOCRName(), "system-ocr")
	}
}
