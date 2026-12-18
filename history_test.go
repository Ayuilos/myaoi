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

func TestPanelPrivacyMaskBadgeAndSettingsControls(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk-test"))
	// Echo back req.User from the fake LLM so we can verify both masking upstream
	// and real-time restoration in the panel.
	var seenUpstream string
	h.stream = func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
		seenUpstream = r.User
		onDelta("译文：" + r.User)
		return nil
	}

	tt := h.tt
	if err := tt.Focus("原文"); err != nil {
		t.Fatal(err)
	}
	raw := "Contact alice@corp.com with sk-proj-abc1234567890XYZ"
	tt.Type(raw)
	tt.Key(0, ui.KeyEnter)
	h.idle()

	if strings.Contains(seenUpstream, "alice@corp.com") || strings.Contains(seenUpstream, "sk-proj-abc1234567890XYZ") {
		t.Fatalf("upstream LLM received unmasked input: %q", seenUpstream)
	}
	wantResult := "译文：" + raw
	if got := h.a.panel.result.Peek(); got != wantResult {
		t.Fatalf("panel result = %q, want %q", got, wantResult)
	}
	if got := h.a.panel.maskedCount.Peek(); got != 2 {
		t.Fatalf("panel maskedCount = %d, want 2", got)
	}
	// Round 12 (24d): calm collapsed header pill, drawer closed by default,
	// and restored values highlighted inline inside ui.RichText.
	if !tt.HasText("已脱敏 2 项") {
		t.Fatalf("expected calm collapsed privacy chip in panel header, texts=%q", tt.Texts())
	}
	if !tt.HasText("alice@corp.com") || !tt.HasText("sk-proj-abc1234567890XYZ") {
		t.Fatalf("expected inline restored privacy highlights in panel reading area, texts=%q", tt.Texts())
	}
	if h.a.panel.privacyDrawerOpen.Peek() {
		t.Fatal("expected privacy drawer to be collapsed by default")
	}
	// Expanding the drawer (24e) reveals placeholders and View masked text toggle.
	h.a.panel.privacyDrawerOpen.Set(true)
	tt.Frame()
	if !tt.HasText("{{EMAIL_1}}") || !tt.HasText("{{API_KEY_1}}") {
		t.Fatalf("expected placeholders in expanded privacy drawer, texts=%q", tt.Texts())
	}
	h.a.panel.privacyShowMasked.Set(true)
	tt.Frame()
	if !tt.HasText("邮箱 #1") {
		t.Fatalf("expected inline redacted pill in View masked text mode, texts=%q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("panel privacy UI has untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("panel privacy UI has static effects: %v", se)
	}

	// Verify History Workbench (24b/24c) renders redacted badges, summary banner, inline pills, and trace audit box.
	hst := newHistoryState(h.a)
	htt := ui.NewTester(func() { h.a.historyView(hst) }, historyWidth, historyHeight)
	defer htt.Close()
	htt.Frame()
	if !htt.HasText("Masked 2") && !htt.HasText("脱敏 2") {
		t.Fatalf("expected History Workbench list masked badge, texts=%q", htt.Texts())
	}
	if !htt.HasText("Show raw placeholders") && !htt.HasText("查看占位符源码") {
		t.Fatalf("expected History Workbench raw-placeholder toggle in privacy banner, texts=%q", htt.Texts())
	}
	hst.detailTab.Set(1)
	htt.Frame()
	if !htt.HasText("Redacted Request Sent to AI") && !htt.HasText("实际发往 AI 的脱敏请求") {
		t.Fatalf("expected Execution Trace Sent-to-AI redacted audit box, texts=%q", htt.Texts())
	}

	// Verify Settings › Advanced privacy toggles, offline preview sandbox, and M3 explicit save for word lists.
	st := newSettingsState(h.a)
	h.a.settings = st
	st.tab.Set(tabAdvanced)
	stt := ui.NewTester(h.a.settingsView, settingsWidth, settingsHeight*3)
	defer stt.Close()
	stt.Frame()

	// M3 + M-2: Typing into privMaskWords must NOT persist on keystrokes, must NOT be
	// clobbered by background sync(), and toggling a switch must NOT flush unsaved drafts.
	st.privMaskWords.Set("SecretProjectX")
	stt.Frame()
	if len(h.a.config().PrivacyMaskSettings().Words) != 0 {
		t.Fatalf("M3: expected word list NOT to persist on every keystroke, got %v", h.a.config().PrivacyMaskSettings().Words)
	}
	st.sync(h.a, h.a.kernel.Snapshot())
	stt.Frame()
	if got := st.privMaskWords.Peek(); got != "SecretProjectX" {
		t.Fatalf("M-2: background sync() clobbered unsaved word draft: got %q", got)
	}
	st.privMaskSecrets.Set(false)
	stt.Frame()
	if len(h.a.config().PrivacyMaskSettings().Words) != 0 {
		t.Fatalf("M-2: toggling switch should not flush unsaved word draft, got %v", h.a.config().PrivacyMaskSettings().Words)
	}
	st.privMaskSecrets.Set(true)
	stt.Frame()
	saveBtn := "Save lists"
	if stt.HasText("保存词表") {
		saveBtn = "保存词表"
	}
	if err := stt.Click(saveBtn); err != nil {
		t.Fatalf("M3: click %q: %v", saveBtn, err)
	}
	stt.Frame()
	if got := h.a.config().PrivacyMaskSettings().Words; len(got) != 1 || got[0] != "SecretProjectX" {
		t.Fatalf("M3: expected Save lists button to persist word list, got %v", got)
	}

	st.privPreviewOpen.Set(true)
	st.privPreviewInput.Set("Call 13800138000")
	stt.Frame()
	if !stt.HasText("{{PHONE_1}}") {
		t.Fatalf("expected offline preview to show {{PHONE_1}}, texts=%q", stt.Texts())
	}
	st.privMaskEnabled.Set(false)
	stt.Frame()
	if h.a.config().PrivacyMaskSettings().Enabled {
		t.Fatal("expected PrivacyMaskSettings().Enabled to be false after toggle")
	}
}

func TestSplitRestoredPrivacySpans(t *testing.T) {
	items := []core.PrivacyMaskItem{
		{Kind: "EMAIL", Placeholder: "{{EMAIL_1}}", Original: "alice@corp.com"},
		{Kind: "WORD", Placeholder: "{{WORD_1}}", Original: "alice"},
		{Kind: "API_KEY", Placeholder: "{{API_KEY_1}}", Original: "sk-proj-abc1234567890XYZ"},
	}
	text := "请发送至 alice@corp.com，密钥为 sk-proj-abc1234567890XYZ，再次抄送 alice@corp.com。"
	spans, matched := splitRestoredPrivacySpans(text, items)
	if !matched {
		t.Fatal("expected matched=true")
	}
	var reconstructed strings.Builder
	matchedTexts := []string{}
	for _, sp := range spans {
		reconstructed.WriteString(sp.Text)
		if sp.Matched {
			matchedTexts = append(matchedTexts, sp.Text)
		}
	}
	if reconstructed.String() != text {
		t.Fatalf("reconstructed = %q, want %q", reconstructed.String(), text)
	}
	want := []string{"alice@corp.com", "sk-proj-abc1234567890XYZ", "alice@corp.com"}
	if len(matchedTexts) != len(want) {
		t.Fatalf("matchedTexts = %v, want %v", matchedTexts, want)
	}
	for i := range want {
		if matchedTexts[i] != want[i] {
			t.Fatalf("matchedTexts[%d] = %q, want %q", i, matchedTexts[i], want[i])
		}
	}
	if _, ok := splitRestoredPrivacySpans("no secrets here", items); ok {
		t.Fatal("expected matched=false when no original value appears in output")
	}
}

func TestHistoryWorkbenchAndQuickHistoryTTSReplay(t *testing.T) {
	// Verify speakableHistoryText keeps unredacted text byte-for-byte identical
	// (preserving exact SHA-256 TTS cache hits) and cleans redacted placeholders.
	if got := speakableHistoryText("Hello world"); got != "Hello world" {
		t.Fatalf("unredacted speakableHistoryText = %q", got)
	}
	if got := speakableHistoryText("Mail {{EMAIL_1}}"); strings.Contains(got, "{{EMAIL_1}}") {
		t.Fatalf("redacted placeholder not cleaned for speech: %q", got)
	}

	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	seedHistoryEntries(t, h)

	ft := &fakePlatformTTS{
		voices:    []systemVoiceInfo{{ID: "com.apple.voice.zh", Name: "Tingting", Language: "zh-CN"}},
		startedCh: make(chan struct{}, 8),
		blockCh:   make(chan struct{}),
	}
	h.a.tts = newTTSController(h.a, ft)
	defer close(ft.blockCh)

	// Part A: Standalone History & Logs Workbench (historyView)
	st := newHistoryState(h.a)
	h.a.history = st
	htt := ui.NewTester(func() { h.a.historyView(st) }, historyWidth, historyHeight)
	defer htt.Close()
	htt.Frame()

	sel, ok := st.selectedEntryPeek()
	if !ok {
		t.Fatal("expected an initial selected history entry")
	}

	// Speak output via ⌘S handler
	h.a.toggleHistoryWinSpeakOutput(st)
	<-ft.startedCh
	htt.Frame()
	wantOutTarget := "hist-win:out:" + sel.ID
	if got := st.speakingTarget.Peek(); got != wantOutTarget {
		t.Fatalf("workbench speakingTarget = %q, want %q", got, wantOutTarget)
	}
	ft.mu.Lock()
	lastSpoken := ft.spoken[len(ft.spoken)-1]
	ft.mu.Unlock()
	if lastSpoken != sel.OutputText {
		t.Fatalf("workbench spoken output = %q, want %q", lastSpoken, sel.OutputText)
	}

	// Second toggle stops playback cleanly
	h.a.toggleHistoryWinSpeakOutput(st)
	htt.Frame()
	if h.a.tts.isSpeaking() || st.speakingTarget.Peek() != "" {
		t.Fatalf("expected workbench speech stopped, speaking=%v target=%q", h.a.tts.isSpeaking(), st.speakingTarget.Peek())
	}

	// Speak source via ⌘⇧S handler
	h.a.toggleHistoryWinSpeakSource(st)
	<-ft.startedCh
	htt.Frame()
	if got := st.speakingTarget.Peek(); got != "hist-win:src:"+sel.ID {
		t.Fatalf("workbench source speakingTarget = %q", got)
	}
	ft.mu.Lock()
	lastSpoken = ft.spoken[len(ft.spoken)-1]
	ft.mu.Unlock()
	if lastSpoken != sel.InputText {
		t.Fatalf("workbench spoken source = %q, want %q", lastSpoken, sel.InputText)
	}
	h.a.stopTTS()
	htt.Frame()

	// Switch to Trace & Steps tab and speak selected step output
	st.detailTab.Set(1)
	htt.Frame()
	h.a.toggleHistoryWinSpeakOutput(st)
	<-ft.startedCh
	htt.Frame()
	if !strings.HasPrefix(st.speakingTarget.Peek(), "hist-win:step:"+sel.ID+":") {
		t.Fatalf("expected trace step target, got %q", st.speakingTarget.Peek())
	}
	h.a.stopTTS()
	htt.Frame()

	if u := htt.Untracked(); len(u) > 0 {
		t.Errorf("historyView untracked reads: %q", u)
	}
	if e := htt.StaticEffects(); len(e) > 0 {
		t.Errorf("historyView static effects: %q", e)
	}
	if w := htt.OwnedWrites(); len(w) > 0 {
		t.Errorf("historyView owned writes: %q", w)
	}

	// Part B: Inline Quick History inside main panelView
	// Activate the Pipelines library slot (listShown == true) and set unrelated
	// panel result text to verify Quick History shortcuts take precedence.
	for _, sl := range h.a.panel.slots.Peek() {
		if sl.Kind == core.SlotKindLibrary {
			h.a.panel.activateSlotState(sl.ID, false)
			break
		}
	}
	h.a.panel.result.Set("unrelated hidden panel result")
	h.a.toggleQuickHistory()
	h.tt.Frame()

	qsel, ok := h.a.selectedQuickHistoryPeek()
	if !ok {
		t.Fatal("expected selected quick history item")
	}

	h.a.toggleSpeakResult()
	<-ft.startedCh
	h.tt.Frame()
	if got := h.a.panel.speakingTarget.Peek(); got != "qhist:out:"+qsel.ID {
		t.Fatalf("quick history speakingTarget = %q, want %q", got, "qhist:out:"+qsel.ID)
	}
	ft.mu.Lock()
	lastSpoken = ft.spoken[len(ft.spoken)-1]
	ft.mu.Unlock()
	if lastSpoken != qsel.OutputText {
		t.Fatalf("quick history spoken = %q, want %q", lastSpoken, qsel.OutputText)
	}

	// 1st Esc stops TTS while keeping Quick History open
	h.a.escape()
	h.tt.Frame()
	if h.a.tts.isSpeaking() || h.a.panel.speakingTarget.Peek() != "" {
		t.Fatalf("1st Esc in Quick History should stop TTS, speaking=%v target=%q", h.a.tts.isSpeaking(), h.a.panel.speakingTarget.Peek())
	}
	if !h.a.panel.historyOpen.Peek() {
		t.Fatal("1st Esc while speaking should keep Quick History open")
	}

	// Speak source in Quick History
	h.a.toggleSpeakSource()
	<-ft.startedCh
	h.tt.Frame()
	if got := h.a.panel.speakingTarget.Peek(); got != "qhist:src:"+qsel.ID {
		t.Fatalf("quick history source speakingTarget = %q", got)
	}
	h.a.stopTTS()
	h.tt.Frame()

	if u := h.tt.Untracked(); len(u) > 0 {
		t.Errorf("panelView (quick history) untracked reads: %q", u)
	}
	if e := h.tt.StaticEffects(); len(e) > 0 {
		t.Errorf("panelView (quick history) static effects: %q", e)
	}
	if w := h.tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("panelView (quick history) owned writes: %q", w)
	}

	// 2nd Esc closes Quick History cleanly
	h.a.escape()
	h.tt.Frame()
	if h.a.panel.historyOpen.Peek() {
		t.Fatal("2nd Esc should close Quick History")
	}
}
