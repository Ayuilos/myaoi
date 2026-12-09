package main

import (
	"context"
	"strings"
	"testing"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo/ui"
)

func seedHistoryEntries(t *testing.T, h *harness) {
	t.Helper()
	h.reply = "我们提出了一种分层注意力框架。\n\n实验结果表明延迟降低了 38%。"
	_, err := h.a.kernel.RunFlow(context.Background(), core.FlowRequest{
		FlowID: "builtin.translate",
		Input: core.FlowInput{
			Text:       "We introduce a hierarchical attention framework.\n\nExperiments show 38% lower latency.",
			TargetLang: "简体中文",
			Source:     core.SourceContext{AppID: "com.apple.Safari", AppName: "Safari", Origin: core.OriginSelection},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h.desk.ocr = "Sparse attention paragraph one.\n\nSparse attention paragraph two."
	_, err = h.a.kernel.RunFlow(context.Background(), core.FlowRequest{
		FlowID: "builtin.ocr_academic",
		Input: core.FlowInput{
			Image:      []byte("\x89PNG\r\n\x1a\nfake"),
			TargetLang: "简体中文",
			Source:     core.SourceContext{AppID: "com.apple.Preview", AppName: "预览", Origin: core.OriginCapture},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
}

func TestPanelQuickHistoryToggleFilterCopyAndLoad(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	seedHistoryEntries(t, h)

	tt := ui.NewTester(h.a.panelView, panelWidth, panelHeight)
	defer tt.Close()

	// Open inline Quick History via ⌘H.
	h.a.toggleQuickHistory()
	tt.Frame()
	if !h.a.panel.historyOpen.Peek() {
		t.Fatal("expected panel.historyOpen to be true")
	}
	if len(h.a.panel.historyItems.Peek()) != 2 {
		t.Fatalf("expected 2 history items, got %d", len(h.a.panel.historyItems.Peek()))
	}

	// Search filters to Safari entry.
	h.a.panel.historyQuery.Set("hierarchical")
	tt.Frame()
	items := h.a.panel.historyItems.Peek()
	if len(items) != 1 || items[0].Source.AppName != "Safari" {
		t.Fatalf("filtered items = %+v", items)
	}

	// Esc exits Quick History back to normal panel without hiding panel.
	h.hidden = 0
	h.a.escape()
	tt.Frame()
	if h.a.panel.historyOpen.Peek() {
		t.Fatal("expected Esc to close Quick History")
	}
	if h.hidden != 0 {
		t.Fatal("Esc from Quick History should not hide panel")
	}

	// Load entry into panel restores its input text.
	h.a.loadHistoryEntryIntoPanel(items[0])
	tt.Frame()
	if !strings.Contains(h.a.panel.input.Peek(), "hierarchical attention") {
		t.Fatalf("panel input = %q", h.a.panel.input.Peek())
	}
}

func TestHistoryWorkbenchReadingTraceAndControls(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	seedHistoryEntries(t, h)

	st := newHistoryState(h.a)
	tt := ui.NewTester(func() { h.a.historyView(st) }, historyWidth, historyHeight)
	defer tt.Close()
	tt.Frame()

	if len(st.entries.Peek()) != 2 {
		t.Fatalf("expected 2 entries in workbench, got %d", len(st.entries.Peek()))
	}
	// Default view shows stats and result comparison.
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, locales.HistoryStatsPerfTitle()) {
		t.Fatalf("expected stats strip visible, texts: %s", texts)
	}

	// Switch to Trace & Steps tab (23b) and inspect steps.
	st.detailTab.Set(1)
	tt.Frame()
	texts = strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, locales.HistoryTraceTimeline()) {
		t.Fatalf("expected execution timeline in trace tab, texts: %s", texts)
	}
	if !strings.Contains(texts, locales.HistoryTracePromptRedacted()) {
		t.Fatalf("expected redacted prompt badge in step inspector")
	}

	// Toggle stats collapsed & toggle privacy pause.
	st.statsOpen.Set(false)
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), "\n"), locales.HistoryStatsPerfTitle()) {
		t.Fatal("stats strip should be hidden when collapsed")
	}
}

func TestSettingsAdvancedHistoryControls(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	seedHistoryEntries(t, h)

	st := newSettingsState(h.a)
	h.a.settings = st
	st.tab.Set(tabAdvanced)
	tt := ui.NewTester(h.a.settingsView, settingsWidth, settingsHeight)
	defer tt.Close()
	tt.Frame()

	// Toggle SaveScreenshots on -> persists in core Config.
	st.histSaveShot.Set(true)
	tt.Frame()
	if !h.a.config().HistorySaveScreenshots {
		t.Fatal("expected HistorySaveScreenshots to be true after toggle")
	}

	// Toggle recording off (HistoryPaused = true).
	st.histEnabled.Set(false)
	tt.Frame()
	if !h.a.config().HistoryPaused {
		t.Fatal("expected HistoryPaused to be true after disabling")
	}
}

func TestSettingsHistoryRetentionSurvivesLocaleSwitch(t *testing.T) {
	cfg := testConfig()
	cfg.HistoryRetentionDays = -1
	cfg.HistoryMaxEntries = -1
	h := newHarness(t, cfg, newSecrets("provider.openai", "sk"))

	st := newSettingsState(h.a)
	h.a.settings = st
	st.tab.Set(tabAdvanced)
	tt := ui.NewTester(h.a.settingsView, settingsWidth, settingsHeight)
	defer tt.Close()
	tt.Frame()

	// Switch UI locale without touching core Config, then toggle screenshot retention.
	// Numeric retention settings (-1 / -1) MUST remain intact rather than resetting to defaults.
	defer tt.SetLocale("")
	tt.SetLocale("en")
	tt.Frame()

	st.histSaveShot.Set(true)
	tt.Frame()

	got := h.a.config().HistorySettings()
	if got.RetentionDays != -1 || got.MaxEntries != -1 {
		t.Fatalf("retention settings reset after locale switch: %+v, want -1/-1", got)
	}
	if !got.SaveScreenshots {
		t.Fatal("expected SaveScreenshots=true to persist")
	}
}

func TestSelectActiveScreenshotSlotRecaptures(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))

	shotSlot, _, ok := h.a.panel.findScreenshotSlot()
	if !ok {
		t.Fatal("no default screenshot slot")
	}
	trSlot := h.a.panel.slots.Peek()[0]

	// 1. First capture populates the screenshot slot.
	h.desk.capture = []byte("png-1")
	h.desk.ocr = "first shot"
	h.reply = "第一张译文"
	h.a.selectSlot(shotSlot.ID)
	h.settle(func() bool { return h.a.panel.input.Peek() == "first shot" && !h.a.panel.busy.Peek() })

	// 2. Clicking the already-active screenshot tab (selectSlot) does NOT unexpectedly recapture.
	h.desk.capture = []byte("png-2")
	h.desk.ocr = "second shot"
	h.reply = "第二张译文"
	h.a.selectSlot(shotSlot.ID)
	h.tt.Frame()
	if got := h.a.panel.input.Peek(); got != "first shot" {
		t.Fatalf("clicking active screenshot tab should keep %q, got %q", "first shot", got)
	}

	// 3. Pressing ⌘<digit> (selectSlotByShortcut) on the active screenshot slot recaptures immediately.
	h.a.selectSlotByShortcut(shotSlot.ID)
	h.settle(func() bool { return h.a.panel.input.Peek() == "second shot" && !h.a.panel.busy.Peek() })

	// 4. Switching away and back once shows the existing result; pressing ⌘<digit> a second time recaptures.
	h.a.selectSlot(trSlot.ID)
	h.tt.Frame()
	h.desk.capture = []byte("png-3")
	h.desk.ocr = "third shot"
	h.reply = "第三张译文"
	h.a.selectSlotByShortcut(shotSlot.ID)
	h.tt.Frame()
	if got := h.a.panel.input.Peek(); got != "second shot" {
		t.Fatalf("first switch back should show previous shot %q, got %q", "second shot", got)
	}
	h.a.selectSlotByShortcut(shotSlot.ID)
	h.settle(func() bool { return h.a.panel.input.Peek() == "third shot" && !h.a.panel.busy.Peek() })
}
