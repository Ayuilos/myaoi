package main

import (
	"context"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestUpdaterTargetLangResolution(t *testing.T) {
	cfg := core.DefaultConfig()
	cfg.TargetLang = "简体中文"

	cases := []struct {
		locale     string
		targetLang string
		want       string
	}{
		{"zh-Hans", "English", "简体中文"},
		{"zh-CN", "English", "简体中文"},
		{"zh-Hant", "English", "繁體中文"},
		{"zh-TW", "English", "繁體中文"},
		{"ja", "简体中文", "日本語"},
		{"ko", "简体中文", "한국어"},
		{"fr", "简体中文", "Français"},
		{"en", "日本語", "日本語"},
		{"en-US", "English", "简体中文"},
		{"", "한국어", "한국어"},
	}
	for _, tc := range cases {
		c := cfg
		c.TargetLang = tc.targetLang
		if got := resolveUpdaterTargetLang(tc.locale, c); got != tc.want {
			t.Errorf("resolveUpdaterTargetLang(%q, target=%q) = %q, want %q", tc.locale, tc.targetLang, got, tc.want)
		}
	}

	opts := updaterTargetLanguageOptions("Português", cfg)
	if len(opts) == 0 || opts[0] != "Português" {
		t.Fatalf("expected custom resolved lang first, got %v", opts)
	}
	// Built-in default is not duplicated.
	opts2 := updaterTargetLanguageOptions("简体中文", cfg)
	count := 0
	for _, x := range opts2 {
		if x == "简体中文" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected 简体中文 once, got %d in %v", count, opts2)
	}
}

func TestUpdaterStatePersistenceAndInstallLifecycle(t *testing.T) {
	dir := t.TempDir()
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.a.dataDir = dir

	var relaunched atomic.Bool
	var installed atomic.Bool
	rel := &updaterRelease{
		Version: "0.3.6",
		Notes:   "### Added\n\n- Native AI update window",
		Install: func(_ context.Context, progress func(downloaded, total int64)) error {
			progress(5*1024*1024, 10*1024*1024)
			progress(10*1024*1024, 10*1024*1024)
			installed.Store(true)
			return nil
		},
	}

	u := newAppUpdater(h.a)
	u.enabledFn = func() bool { return true }
	u.isDevFn = func() bool { return false }
	u.versionFn = func() string { return "0.3.5" }
	u.localeFn = func() string { return "zh-Hans" }
	u.stateDirFn = func() string { return dir }
	u.testPost = func(fn func()) { fn() }
	u.openWindowFn = func() {}
	u.relaunchFn = func() { relaunched.Store(true) }
	u.checkFn = func(context.Context) (*updaterRelease, error) { return rel, nil }

	// Persist preferences in updater.json matching mygo/plugins/updater schema.
	u.SetAutomaticChecks(false)
	u.SetAutomaticDownloads(true)

	raw, err := os.ReadFile(filepath.Join(dir, updaterStateFile))
	if err != nil {
		t.Fatalf("read updater.json: %v", err)
	}
	var disk map[string]any
	if err := json.Unmarshal(raw, &disk); err != nil {
		t.Fatalf("parse updater.json: %v", err)
	}
	if disk["automaticChecks"] != false || disk["automaticDownloads"] != true {
		t.Fatalf("unexpected updater.json: %v", disk)
	}

	// Reload into a fresh appUpdater instance and verify persistence.
	u2 := newAppUpdater(h.a)
	u2.stateDirFn = func() string { return dir }
	if u2.AutomaticChecks() {
		t.Fatal("AutomaticChecks did not persist false")
	}
	if !u2.AutomaticDownloads() {
		t.Fatal("AutomaticDownloads did not persist true")
	}

	// Reset AutomaticDownloads=false and run manual check -> offer -> skip -> recheck -> install -> relaunch.
	u.SetAutomaticDownloads(false)
	u.runCheck(true)
	if u.AvailableVersion() != "0.3.6" || u.phaseSig.Peek() != updaterPhaseAvailable {
		t.Fatalf("after manual check: avail=%q phase=%v", u.AvailableVersion(), u.phaseSig.Peek())
	}

	u.skipCurrentVersion()
	if u.AvailableVersion() != "" {
		t.Fatalf("AvailableVersion should clear on skip, got %q", u.AvailableVersion())
	}
	// Background check ignores skipped version.
	u.runCheck(false)
	if u.AvailableVersion() != "" {
		t.Fatalf("background check should stay quiet for skipped version, got %q", u.AvailableVersion())
	}
	// Manual check still offers skipped version.
	u.runCheck(true)
	if u.AvailableVersion() != "0.3.6" || u.phaseSig.Peek() != updaterPhaseAvailable {
		t.Fatalf("manual check should offer skipped version: avail=%q phase=%v", u.AvailableVersion(), u.phaseSig.Peek())
	}

	// Run install -> Ready -> Relaunch.
	u.runInstall(rel, true)
	if !installed.Load() || u.phaseSig.Peek() != updaterPhaseReady {
		t.Fatalf("after install: installed=%v phase=%v", installed.Load(), u.phaseSig.Peek())
	}
	u.relaunchNow()
	if !relaunched.Load() {
		t.Fatal("relaunchNow did not call relaunchFn")
	}
}

func TestUpdaterBackgroundCheckRoutesToDynamicIslandOrWindow(t *testing.T) {
	dir := t.TempDir()
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.a.dataDir = dir

	di := newDynamicIsland(h.a)
	di.supported = true
	di.mode = core.DynamicIslandModeFloating
	h.a.island = di

	winOpens := 0
	rel := &updaterRelease{
		Version: "0.3.6",
		Notes:   "### Added\n\n- **Native AI Update Window**: Translate and summarize release notes in place.",
	}
	u := newAppUpdater(h.a)
	u.enabledFn = func() bool { return true }
	u.versionFn = func() string { return "0.3.5" }
	u.localeFn = func() string { return "zh-Hans" }
	u.stateDirFn = func() string { return dir }
	u.testPost = func(fn func()) { fn() }
	u.openWindowFn = func() { winOpens++ }
	u.checkFn = func(context.Context) (*updaterRelease, error) { return rel, nil }
	h.a.updater = u
	h.a.availableUpdate = u.AvailableVersion
	h.a.openUpdater = u.OpenOfferOrCheck

	// 1. Dynamic Island enabled -> background check shows 6s island card, does NOT pop window.
	u.runCheck(false)
	if winOpens != 0 {
		t.Fatalf("expected 0 window opens when Dynamic Island handles alert, got %d", winOpens)
	}
	if di.phase != islandUpdate || di.updateVersion != "0.3.6" {
		t.Fatalf("expected islandUpdate for 0.3.6, got phase=%v ver=%q", di.phase, di.updateVersion)
	}
	if u.AvailableVersion() != "0.3.6" {
		t.Fatalf("AvailableVersion = %q, want 0.3.6", u.AvailableVersion())
	}

	// Clicking View Update opens the Update Window with cached offer and clears the island card.
	di.openUpdate()
	if winOpens != 1 || di.phase != islandHidden {
		t.Fatalf("after di.openUpdate: winOpens=%d phase=%v", winOpens, di.phase)
	}

	// 2. Dynamic Island Off -> background check falls back to opening the Update Window directly.
	di.mode = core.DynamicIslandModeOff
	u.runCheck(false)
	if winOpens != 2 {
		t.Fatalf("expected fallback window open when Dynamic Island is Off, got winOpens=%d", winOpens)
	}
}

func TestUpdaterAITranslateSummaryCacheAndFallback(t *testing.T) {
	dir := t.TempDir()
	var llmCalls atomic.Int32

	cfg := testConfig()
	secrets := newSecrets(key, "sk-test")
	kernel, err := core.NewWithConfig(cfg, core.Options{
		DataDir: dir,
		Secrets: secrets,
		Stream: func(_ context.Context, req core.ChatRequest, onDelta func(string)) error {
			n := llmCalls.Add(1)
			switch {
			case strings.Contains(req.System, "Summarize"):
				onDelta("- **更新弹窗全面升级**：支持原生主题与 AI 省流摘要")
			case strings.Contains(req.System, "日本語"):
				onDelta("### 新機能\n\n- ネイティブ AI アップデートウィンドウ")
			default:
				onDelta("### 新增功能\n\n- 原生 AI 更新窗口（调用 #" + string(rune('0'+n)) + "）")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(kernel, &fakeDesktop{}, &fakeClipboard{})
	a.dataDir = dir

	var openedSettingsTab = -1
	a.openSettings = func(tab int, _ string) { openedSettingsTab = tab }

	u := newAppUpdater(a)
	u.enabledFn = func() bool { return true }
	u.versionFn = func() string { return "0.3.5" }
	u.localeFn = func() string { return "zh-Hans" }
	u.stateDirFn = func() string { return dir }
	u.openWindowFn = func() {}
	a.updater = u

	rel := &updaterRelease{
		Version: "0.3.6",
		Notes:   "### Added\n\n- Native AI update window with streaming translation.",
	}

	tt := ui.NewTester(u.view, updaterReleaseWidth, updaterReleaseHeight)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	u.presentOffer(rel, false, "")
	tt.Frame()

	// Opening Update Window must NEVER call the LLM automatically.
	if llmCalls.Load() != 0 {
		t.Fatalf("expected 0 LLM calls on open, got %d", llmCalls.Load())
	}
	if !tt.HasText("Native AI update window with streaming translation.") {
		t.Fatalf("missing original notes: %q", tt.Texts())
	}

	waitForIdle := func(wantBusy bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if u.notesBusySig.Peek() == wantBusy && u.notesStreamDoneSig.Peek() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for AI translation idle (busy=%v)", u.notesBusySig.Peek())
	}

	// 1. Click Translate -> streams translation and caches locally.
	if err := tt.Click("译文"); err != nil {
		t.Fatalf("click Translate: %v; texts=%q", err, tt.Texts())
	}
	waitForIdle(false)
	tt.Frame()
	if llmCalls.Load() != 1 {
		t.Fatalf("expected 1 LLM call after Translate, got %d", llmCalls.Load())
	}
	if !tt.HasText("原生 AI 更新窗口（调用 #1）") {
		t.Fatalf("missing translated notes: %q", tt.Texts())
	}
	// Must NOT record into daily translation history.
	if stats := kernel.HistoryStats(); stats.TotalAll != 0 {
		t.Fatalf("expected 0 history entries, got %d", stats.TotalAll)
	}

	// 2. Switch back to Original, then Translate again -> instant cache hit, 0 extra LLM calls!
	if err := tt.Click("原文"); err != nil {
		t.Fatalf("click Original: %v", err)
	}
	tt.Frame()
	if err := tt.Click("译文"); err != nil {
		t.Fatalf("click Translate again: %v", err)
	}
	tt.Frame()
	if llmCalls.Load() != 1 {
		t.Fatalf("expected cache hit (still 1 LLM call), got %d", llmCalls.Load())
	}
	if !u.notesCachedSig.Peek() || !tt.HasText("原生 AI 更新窗口（调用 #1）") {
		t.Fatalf("expected silent local cache hit; cached=%v texts=%q", u.notesCachedSig.Peek(), tt.Texts())
	}

	// 3. Click Summary -> streams bullet summary (2nd LLM call).
	if err := tt.Click("摘要"); err != nil {
		t.Fatalf("click Summary: %v", err)
	}
	waitForIdle(false)
	tt.Frame()
	if llmCalls.Load() != 2 || !tt.HasText("更新弹窗全面升级") {
		t.Fatalf("summary failed: calls=%d texts=%q", llmCalls.Load(), tt.Texts())
	}

	// 4. Switch target language to 日本語 while in Translate mode -> runs Japanese translation (3rd call).
	u.selectNotesMode(updaterNotesModeTranslate, false)
	tt.Frame()
	u.targetLangSig.Set("日本語")
	tt.Frame()
	waitForIdle(false)
	tt.Frame()
	if llmCalls.Load() != 3 || !tt.HasText("ネイティブ AI アップデートウィンドウ") {
		t.Fatalf("Japanese re-translation failed: calls=%d texts=%q", llmCalls.Load(), tt.Texts())
	}

	if unt := tt.Untracked(); len(unt) > 0 {
		t.Errorf("updater view untracked reads: %v", unt)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("updater view static effects: %v", se)
	}

	// 5. Unconfigured provider graceful fallback: inline banner with Configure Provider + Retry,
	// original notes remain visible and Install button stays enabled.
	noKeyKernel, err := core.NewWithConfig(testConfig(), core.Options{
		DataDir: t.TempDir(),
		Secrets: newSecrets(),
	})
	if err != nil {
		t.Fatal(err)
	}
	a2 := newApp(noKeyKernel, &fakeDesktop{}, &fakeClipboard{})
	a2.openSettings = func(tab int, _ string) { openedSettingsTab = tab }
	u2 := newAppUpdater(a2)
	u2.stateDirFn = func() string { return t.TempDir() }
	u2.localeFn = func() string { return "zh-Hans" }
	tt2 := ui.NewTester(u2.view, updaterReleaseWidth, updaterReleaseHeight)
	tt2.SetLocale("zh-Hans")
	u2.presentOffer(rel, false, "")
	tt2.Frame()

	if err := tt2.Click("译文"); err != nil {
		t.Fatalf("click translate without key: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt2.Frame()
		if !u2.notesBusySig.Peek() && u2.notesErrSig.Peek() != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt2.Frame()
	if !u2.notesNeedProviderSig.Peek() || !tt2.HasText("前往配置服务商") || !tt2.HasText("重试") {
		t.Fatalf("expected inline provider fallback banner; err=%q texts=%q", u2.notesErrSig.Peek(), tt2.Texts())
	}
	if !tt2.HasText("Native AI update window with streaming translation.") {
		t.Fatalf("original notes should remain visible on error: %q", tt2.Texts())
	}
	if err := tt2.Click("前往配置服务商"); err != nil {
		t.Fatalf("click Configure Provider: %v", err)
	}
	if openedSettingsTab != tabProviders {
		t.Fatalf("openedSettingsTab = %d, want tabProviders (%d)", openedSettingsTab, tabProviders)
	}
	if unt := tt2.Untracked(); len(unt) > 0 {
		t.Errorf("fallback view untracked reads: %v", unt)
	}
	if se := tt2.StaticEffects(); len(se) > 0 {
		t.Errorf("fallback view static effects: %v", se)
	}
}

func TestUpdaterCrossParagraphSelectionTriggerAndSummonHandoff(t *testing.T) {
	cfg := testConfig()
	cfg.SelectionTrigger = true
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.a.desk = &fakeDesktop{app: appInfo{ID: "me.ayuilos.myaoi", Name: "Myaoi"}}

	// Pre-populate panel with an older translation result to verify smartCopy
	// prefers the focused Update Window over a stale Main Panel result.
	h.a.panel.result.Set("Stale main panel result")
	h.tt.Frame()

	var trigMu sync.Mutex
	var trigText string
	var trigCount int
	h.a.trigger = newTrigger(h.a)
	h.a.trigger.showHook = func(text string, _ bool, _ mygo.Point) {
		trigMu.Lock()
		trigText = text
		trigCount++
		trigMu.Unlock()
	}

	u := newAppUpdater(h.a)
	u.stateDirFn = func() string { return t.TempDir() }
	u.localeFn = func() string { return "zh-Hans" }
	u.testFocused = true
	h.a.updater = u

	rel := &updaterRelease{
		Version: "0.3.6",
		Notes:   "### Highlights\n\n- First changelog bullet item.\n- Second changelog bullet item.\n\n```\nmyaoi cli status\n```",
	}

	tt := ui.NewTester(u.view, updaterReleaseWidth, updaterReleaseHeight)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	u.presentOffer(rel, false, "")
	tt.Frame()

	// 1. Cross-paragraph drag selection across two bullet items triggers floating badge on release.
	r1, ok1 := tt.Find("First changelog bullet item.")
	r2, ok2 := tt.Find("Second changelog bullet item.")
	if !ok1 || !ok2 {
		t.Fatalf("could not locate release notes bullets: texts=%q", tt.Texts())
	}
	from := ui.Point{X: r1.X, Y: r1.Y + r1.H/2}
	to := ui.Point{X: r2.X + r2.W, Y: r2.Y + r2.H/2}
	tt.Press(from, 0)
	tt.MoveTo(to)
	tt.Release(to)
	tt.Frame()

	trigMu.Lock()
	gotTrigText, gotTrigCount := trigText, trigCount
	trigMu.Unlock()
	if gotTrigCount == 0 || !strings.Contains(gotTrigText, "First changelog") || !strings.Contains(gotTrigText, "Second changelog") {
		t.Fatalf("cross-paragraph drag selection did not trigger badge: count=%d text=%q", gotTrigCount, gotTrigText)
	}
	// HIGH-1: toolbar buttons must reactively switch to selection-specific labels.
	if !tt.HasText("翻译所选") || !tt.HasText("复制所选") {
		t.Fatalf("expected toolbar buttons to switch to selection labels; texts=%q", tt.Texts())
	}

	// 2. smartCopy() while Update Window is focused copies the Update Window's selection,
	// NOT the stale Main Panel result!
	h.a.smartCopy()
	if got := h.clip.ReadText(); !strings.Contains(got, "First changelog") || !strings.Contains(got, "Second changelog") {
		t.Fatalf("smartCopy copied %q, want Update Window cross-paragraph selection", got)
	}

	// 3. Pressing ⌥M (summon) while Update Window is focused sends selected changelog text
	// into the Main Panel with fromSelection=false (no ⌘↵ replace) and runs translation.
	h.a.summon()
	h.idle()
	if !strings.Contains(h.a.panel.input.Peek(), "First changelog") || !strings.Contains(h.a.panel.input.Peek(), "Second changelog") {
		t.Fatalf("summon did not load updater selection into panel: input=%q", h.a.panel.input.Peek())
	}
	if h.a.panel.fromSelection.Peek() {
		t.Fatal("fromSelection should be false for read-only Update Window selections")
	}

	// 4. Select All (⌘A / Edit -> Select All) selects across heading, bullets, AND code block!
	tt.ClickAt(from)
	if !tt.Command("selectAll") {
		t.Fatal("selectAll command was not accepted by release notes")
	}
	if !tt.Command("copy") {
		t.Fatal("copy command was not accepted by release notes")
	}
	copiedAll := tt.Clipboard()
	for _, want := range []string{"Highlights", "First changelog bullet item.", "Second changelog bullet item.", "myaoi cli status"} {
		if !strings.Contains(copiedAll, want) {
			t.Errorf("Select All + Copy missing %q; got %q", want, copiedAll)
		}
	}

	// MEDIUM-3 & MEDIUM-4: transitioning to a status phase clears liveSelectedText,
	// and smartCopy while focused on a no-notes status screen must NOT copy stale panel result.
	_ = h.clip.Write(transfer.TextData("unchanged-clip"))
	u.presentStatus(updaterPhaseUpToDate, "", "", "")
	tt.Frame()
	if _, ok := u.activeSelectedText(); ok {
		t.Fatal("stale liveSelectedText survived transition to status phase")
	}
	h.a.smartCopy()
	if got := h.clip.ReadText(); got != "unchanged-clip" {
		t.Fatalf("smartCopy on status screen leaked stale panel result: got %q", got)
	}

	if unt := tt.Untracked(); len(unt) > 0 {
		t.Errorf("selection test untracked reads: %v", unt)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("selection test static effects: %v", se)
	}
}

func TestUpdaterAuditRegressions(t *testing.T) {
	dir := t.TempDir()
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.a.dataDir = dir

	installCount := 0
	rel := &updaterRelease{
		Version: "0.3.6",
		Notes:   "### Highlights\n\n- Audit regression coverage",
		Install: func(context.Context, func(int64, int64)) error {
			installCount++
			return nil
		},
	}

	u := newAppUpdater(h.a)
	u.enabledFn = func() bool { return true }
	u.versionFn = func() string { return "0.3.5" }
	u.localeFn = func() string { return "en" }
	u.stateDirFn = func() string { return dir }
	u.openWindowFn = func() {}

	// HIGH-2: programmatic syncTargetLangChoices during batched view update must
	// NOT mark userOverrodeLang=true.
	tt := ui.NewTester(u.view, updaterReleaseWidth, updaterReleaseHeight)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("en")
	u.presentOffer(rel, false, "")
	tt.Frame()
	cfg := h.a.config()
	cfg.TargetLang = "日本語"
	u.syncTargetLangChoices(cfg)
	tt.Frame()
	if u.userOverrodeLang {
		t.Fatal("programmatic syncTargetLangChoices falsely set userOverrodeLang=true")
	}
	if got := u.targetLangSig.Peek(); got != "日本語" {
		t.Fatalf("targetLangSig = %q, want 日本語", got)
	}

	// MEDIUM-2: offline check error preserves an existing unskipped offer's AvailableVersion,
	// and startInstallFromUI does not double-install an already-installed release.
	u.testPost = func(fn func()) { fn() }
	u.checkFn = func(context.Context) (*updaterRelease, error) { return rel, nil }
	u.runCheck(true)
	if u.AvailableVersion() != "0.3.6" {
		t.Fatalf("AvailableVersion = %q, want 0.3.6", u.AvailableVersion())
	}
	u.checkFn = func(context.Context) (*updaterRelease, error) { return nil, context.DeadlineExceeded }
	u.runCheck(false)
	if u.AvailableVersion() != "0.3.6" {
		t.Fatalf("offline background check cleared cached AvailableVersion: got %q", u.AvailableVersion())
	}
	u.runInstall(rel, false)
	if installCount != 1 {
		t.Fatalf("installCount = %d, want 1", installCount)
	}
	u.startInstallFromUI()
	if installCount != 1 || u.phaseSig.Peek() != updaterPhaseReady {
		t.Fatalf("startInstallFromUI re-installed already-installed update: count=%d phase=%v", installCount, u.phaseSig.Peek())
	}
}

func TestUpdaterPromotesInFlightBackgroundCheck(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	entered := make(chan struct{})
	release := make(chan struct{})
	var winOpens atomic.Int32

	u := newAppUpdater(h.a)
	u.enabledFn = func() bool { return true }
	u.versionFn = func() string { return "0.3.5" }
	u.stateDirFn = func() string { return t.TempDir() }
	u.testPost = func(fn func()) { fn() }
	u.openWindowFn = func() { winOpens.Add(1) }
	u.checkFn = func(context.Context) (*updaterRelease, error) {
		close(entered)
		<-release
		return nil, nil
	}

	bgDone := make(chan struct{})
	go func() {
		u.runCheck(false)
		close(bgDone)
	}()
	<-entered

	// User clicks Check for Updates while background check is still in flight.
	u.runCheck(true)
	if u.phaseSig.Peek() != updaterPhaseChecking || winOpens.Load() != 1 {
		t.Fatalf("expected promoted checking state: phase=%v opens=%d", u.phaseSig.Peek(), winOpens.Load())
	}
	close(release)
	<-bgDone
	if u.phaseSig.Peek() != updaterPhaseUpToDate {
		t.Fatalf("expected promoted background check to end in UpToDate, got phase=%v", u.phaseSig.Peek())
	}
}

func TestUpdaterAppleSetupAssistantLayoutAndZeroJumpProgress(t *testing.T) {
	cfg := testConfig()
	cfg.ThemePreset = "matcha"
	cfg.Theme = 0 // Light
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.a.dataDir = t.TempDir()

	u := newAppUpdater(h.a)
	u.enabledFn = func() bool { return true }
	u.versionFn = func() string { return "0.3.6" }
	u.localeFn = func() string { return "zh-Hans" }
	u.stateDirFn = func() string { return t.TempDir() }
	u.openWindowFn = func() {}

	dumpPNG := func(name string, tt *ui.Tester) {
		if os.Getenv("MYAOI_DUMP_UPDATER_PNG") == "" {
			return
		}
		f, err := os.Create(filepath.Join("/tmp", name))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatalf("encode %s: %v", name, err)
		}
	}

	// 1. Compact centered Apple alert ("已是最新版本") with macOS traffic-light reservation.
	tt := ui.NewTester(u.view, updaterCompactWidth, updaterCompactHeight)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 76})
	u.presentStatus(updaterPhaseUpToDate, "", "", "")
	tt.Frame()

	titleRect, ok := tt.Find("已是最新版本")
	if !ok {
		t.Fatalf("missing compact title: %q", tt.Texts())
	}
	subRect, ok := tt.Find("喵译 v0.3.6 已是目前可用的最新版本。")
	if !ok {
		t.Fatalf("missing compact subtitle: %q", tt.Texts())
	}
	okRect, ok := tt.Find("好")
	if !ok {
		t.Fatalf("missing compact OK button: %q", tt.Texts())
	}
	if titleRect.Y < 38 {
		t.Errorf("compact title collided with 38pt macOS traffic-light band: Y=%.1f", titleRect.Y)
	}
	compactCenterX := float64(updaterCompactWidth) / 2
	if math.Abs(float64(titleRect.X+titleRect.W/2)-compactCenterX) > 14 {
		t.Errorf("compact title not centered: rect=%+v center=%.1f", titleRect, compactCenterX)
	}
	if math.Abs(float64(okRect.X+okRect.W/2)-compactCenterX) > 14 {
		t.Errorf("compact OK pill not centered: rect=%+v center=%.1f", okRect, compactCenterX)
	}
	if gap := okRect.Y - (subRect.Y + subRect.H); gap > 44 || gap < 10 {
		t.Errorf("compact vertical gap between subtitle and OK pill out of balanced range: gap=%.1f", gap)
	}
	dumpPNG("myaoi-native-upd-compact.png", tt)

	// 2. Release Update Sheet (580 × 564) aligned with Onboarding + zero-jump download progress.
	tt.Resize(updaterReleaseWidth, updaterReleaseHeight)
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 76})
	rel := &updaterRelease{
		Version: "0.3.7",
		Notes:   "### 优化与修复\n\n- **苹果风格更新窗口**：沿用喵译引导页居中视觉与柔和渐变画布。\n- **日志内置翻译与摘要**：在窗口内一键切换原文、译文与摘要。\n- **跨段落选中与联动**：支持 `⌘A` 全选与 `⌥M` 送入主面板。",
	}
	u.presentOffer(rel, false, "")
	tt.Frame()

	skipRect, ok := tt.Find("跳过此版本")
	if !ok {
		t.Fatalf("missing top-right Skip button: %q", tt.Texts())
	}
	if skipRect.Y > 44 || skipRect.X < 400 {
		t.Errorf("Skip button should sit in top-right bar, got rect=%+v", skipRect)
	}
	relTitleRect, ok := tt.Find("发现新版本 v0.3.7")
	if !ok {
		t.Fatalf("missing release title: %q", tt.Texts())
	}
	releaseCenterX := float64(updaterReleaseWidth) / 2
	if math.Abs(float64(relTitleRect.X+relTitleRect.W/2)-releaseCenterX) > 16 {
		t.Errorf("release title not centered: rect=%+v center=%.1f", relTitleRect, releaseCenterX)
	}
	for _, banned := range []string{"送入面板", "已缓存", "今后自动下载并安装更新"} {
		if tt.HasText(banned) {
			t.Errorf("idle update sheet should not show decluttered chrome %q", banned)
		}
	}

	notesRectBefore, ok := tt.Find("优化与修复")
	if !ok {
		t.Fatalf("missing release notes body: %q", tt.Texts())
	}
	dumpPNG("myaoi-native-upd-release-matcha.png", tt)

	// Transition to Downloading: footer shows inline progress, reading sheet Y must NOT jump!
	u.phaseSig.Set(updaterPhaseDownloading)
	u.progressSig.Set(0.64)
	u.progressTextSig.Set("4.2 MB / 6.8 MB")
	tt.Frame()

	notesRectDuring, ok := tt.Find("优化与修复")
	if !ok {
		t.Fatalf("release notes disappeared during download: %q", tt.Texts())
	}
	if math.Abs(float64(notesRectDuring.Y-notesRectBefore.Y)) > 1.0 {
		t.Errorf("release notes jumped vertically during download: before=%.1f during=%.1f", notesRectBefore.Y, notesRectDuring.Y)
	}
	if !tt.HasText("4.2 MB / 6.8 MB") || !tt.HasText("取消") {
		t.Fatalf("missing inline footer progress or Cancel button: %q", tt.Texts())
	}

	// Render dark Kaki downloading snapshot when dumping PNGs.
	darkCfg := testConfig()
	darkCfg.ThemePreset = "kaki"
	darkCfg.Theme = 1
	u.activeThemeSig.Set(core.ResolveActiveTheme(darkCfg))
	tt.SetDark(true)
	tt.Frame()
	dumpPNG("myaoi-native-upd-downloading-dark.png", tt)

	if unt := tt.Untracked(); len(unt) > 0 {
		t.Errorf("updater layout test untracked reads: %v", unt)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("updater layout test static effects: %v", se)
	}
}

func TestUpdaterV037AuditFixes(t *testing.T) {
	cfg := testConfig()
	cfg.ThemePreset = "matcha"
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.a.dataDir = t.TempDir()

	var installCount atomic.Int32
	var relaunchCount atomic.Int32
	u := newAppUpdater(h.a)
	u.enabledFn = func() bool { return true }
	u.versionFn = func() string { return "0.3.6" }
	u.localeFn = func() string { return "zh-Hans" }
	u.stateDirFn = func() string { return t.TempDir() }
	u.openWindowFn = func() {}
	u.relaunchFn = func() { relaunchCount.Add(1) }

	// Build a 45-line Markdown release notes body to verify ScrollView Height(0)
	// prevents pushing the footer off the 564pt window.
	var longNotes strings.Builder
	longNotes.WriteString("### Highlights\n\n")
	for i := 1; i <= 45; i++ {
		longNotes.WriteString("- Long release note item keeping the reading card scrollable.\n")
	}
	relA := &updaterRelease{
		Version: "0.3.7",
		Notes:   longNotes.String(),
		Install: func(context.Context, func(int64, int64)) error {
			installCount.Add(1)
			return nil
		},
	}

	tt := ui.NewTester(u.view, updaterReleaseWidth, updaterReleaseHeight)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	// Test zero-titlebar (Windows/Linux native chrome) as well.
	tt.SetTitleBar(ui.TitleBar{})
	u.presentOffer(relA, false, "")
	tt.Frame()

	// (b) 45-line notes must keep footer CTAs strictly inside Y+H <= 564.
	installRect, ok := tt.Find("立即更新")
	if !ok {
		t.Fatalf("missing Install button on long notes: %q", tt.Texts())
	}
	if installRect.Y+installRect.H > float32(updaterReleaseHeight) {
		t.Errorf("long release notes pushed Install button outside 564pt window: rect=%+v", installRect)
	}

	// (d) Pressing Enter while focused on a non-primary capsule button ("原文")
	// must NOT fire startInstallFromUI().
	if err := tt.Focus("原文"); err != nil {
		t.Fatalf("focus Original capsule: %v", err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if installCount.Load() != 0 {
		t.Fatalf("KeyEnter while focused on Original tab triggered install: count=%d", installCount.Load())
	}

	// (c) Zero-titlebar Available -> Downloading zero-jump check.
	notesBefore, ok := tt.Find("Highlights")
	if !ok {
		t.Fatalf("missing Highlights heading: %q", tt.Texts())
	}
	u.phaseSig.Set(updaterPhaseDownloading)
	u.progressSig.Set(0.5)
	u.progressTextSig.Set("3.0 MB / 6.0 MB")
	tt.Frame()
	notesDuring, ok := tt.Find("Highlights")
	if !ok {
		t.Fatalf("missing Highlights during download: %q", tt.Texts())
	}
	if math.Abs(float64(notesDuring.Y-notesBefore.Y)) > 1.0 {
		t.Errorf("zero-titlebar download caused vertical jump: before=%.1f during=%.1f", notesBefore.Y, notesDuring.Y)
	}

	// (e) Version A offer -> silent Version B presentReady replaces stale notes,
	// AND (a) Ready footer right-aligns "重启并更新" via ui.Spacer().
	relB := &updaterRelease{
		Version: "0.3.8",
		Notes:   "### Version 0.3.8\n\n- Fresh release notes for silent background install.",
	}
	u.presentReady(relB, "")
	tt.Frame()
	if !tt.HasText("Fresh release notes for silent background install.") {
		t.Fatalf("presentReady retained stale version A notes: %q", tt.Texts())
	}
	relaunchRect, ok := tt.Find("重启并更新")
	if !ok {
		t.Fatalf("missing Relaunch button: %q", tt.Texts())
	}
	laterRect, ok := tt.Find("稍后")
	if !ok {
		t.Fatalf("missing Later button: %q", tt.Texts())
	}
	if relaunchRect.X < 360 || relaunchRect.X-laterRect.X < 260 {
		t.Errorf("Ready primary CTA not right-aligned: later=%+v relaunch=%+v", laterRect, relaunchRect)
	}
	if relaunchRect.Y+relaunchRect.H > float32(updaterReleaseHeight) {
		t.Errorf("Ready footer overflowed window: rect=%+v", relaunchRect)
	}
	// Focus "原文" in Ready state and press Enter -> must NOT relaunch!
	if err := tt.Focus("原文"); err != nil {
		t.Fatalf("focus Original in Ready: %v", err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if relaunchCount.Load() != 0 {
		t.Fatalf("KeyEnter while focused on Original tab in Ready triggered relaunch")
	}

	if unt := tt.Untracked(); len(unt) > 0 {
		t.Errorf("audit regression test untracked reads: %v", unt)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("audit regression test static effects: %v", se)
	}
}
