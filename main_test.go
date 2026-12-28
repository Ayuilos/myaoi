package main

import (
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/internal/ipc"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const key = "provider.openai"

// Enter in the field translates its text, streaming the reply in; Shift+Enter
// starts a new line instead.
func TestTranslate(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt
	if !tt.HasText("喵译就绪") {
		t.Fatalf("empty state missing: %q", tt.Texts())
	}
	if err := tt.Focus("原文"); err != nil {
		t.Fatal(err)
	}
	tt.Type("你好")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("世界")
	tt.Key(0, ui.KeyEnter)
	h.idle()
	if !tt.HasText("Hello, world") || !tt.HasText("译文 · 简体中文") || !strings.HasPrefix(h.a.panel.status.Peek(), "生成完成") {
		t.Fatalf("texts %q", tt.Texts())
	}
	reqs := h.requests()
	if len(reqs) != 1 {
		t.Fatalf("%d requests", len(reqs))
	}
	r := reqs[0]
	if r.User != "你好\n世界" || r.APIKey != "sk-test" || r.Model != "test-model" || !strings.Contains(r.System, "简体中文") {
		t.Errorf("request %+v", r)
	}
	// The input is now a card, which opens to edit.
	if !tt.HasText("编辑") {
		t.Fatalf("no source card: %q", tt.Texts())
	}
	copyBtn := "复制 " + ui.ShortcutText(ui.Cmd, ui.KeyC)
	if err := tt.Click(copyBtn); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "Hello, world" {
		t.Errorf("clipboard %q", tt.Clipboard())
	}
	if err := tt.Click("编辑"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("收起") || !tt.Focused("原文") {
		t.Errorf("source not open: %q", tt.Texts())
	}
	// Cmd+C copies the result while no text of the input is selected.
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != "Hello, world" {
		t.Errorf("Cmd+C copied %q", tt.Clipboard())
	}
}

// Outputs are kept per function on the input: the first look at a mode
// lets the input flow into it once, every later look — however often one
// switches back and forth — shows what it made, generating nothing.
func TestModeOutputsAreKept(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.a.panel.input.Set("hello")
	h.a.run()
	h.idle()
	if got := len(h.requests()); got != 1 {
		t.Fatalf("runs %d", got)
	}
	// First look at rewrite: the input flows into it, once.
	h.a.selectMode(modeRewrite)
	h.idle()
	if got := len(h.requests()); got != 2 {
		t.Fatalf("first look at rewrite: %d requests", got)
	}
	if !h.tt.HasText("重排结果 · 更正式") {
		t.Errorf("no rewrite output: %q", h.tt.Texts())
	}
	// Back to translate and forth again: both answers are simply there.
	for _, m := range []int{modeTranslate, modeRewrite, modeTranslate} {
		h.a.selectMode(m)
		h.idle()
		if got := len(h.requests()); got != 2 {
			t.Fatalf("switching to mode %d regenerated: %d requests", m, got)
		}
	}
	if !h.tt.HasText("译文 · 简体中文") {
		t.Errorf("no cached translation: %q", h.tt.Texts())
	}
	// ⌘R regenerates the view being looked at.
	h.tt.Key(ui.Cmd, ui.KeyR)
	h.idle()
	if got := len(h.requests()); got != 3 {
		t.Errorf("manual regenerate: %d requests", got)
	}
}

func TestTargetLanguageChangeRetranslates(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.a.panel.input.Set("hello")
	h.a.run()
	h.idle()
	h.a.panel.target.Set("日本語")
	h.tt.Frame()
	h.idle()
	reqs := h.requests()
	// Languages are dials: switching one generates nothing by itself,
	// the user presses ⌘R.
	if len(reqs) != 1 {
		t.Fatalf("auto-regenerated: %d requests", len(reqs))
	}
	h.tt.Key(ui.Cmd, ui.KeyR)
	h.idle()
	reqs = h.requests()
	if len(reqs) != 2 || !strings.Contains(reqs[1].System, "日本語") || h.a.config().TargetLang != "日本語" {
		t.Errorf("requests %d, cfg %q", len(reqs), h.a.config().TargetLang)
	}
	// Both answers are kept: flipping the dial back and forth shows
	// them, generating nothing.
	h.a.panel.target.Set("简体中文")
	h.tt.Frame()
	h.idle()
	if got := len(h.requests()); got != 2 {
		t.Fatalf("switching back regenerated: %d requests", got)
	}
	if !h.tt.HasText("译文 · 简体中文") {
		t.Errorf("no cached Chinese translation: %q", h.tt.Texts())
	}
	h.a.panel.target.Set("日本語")
	h.tt.Frame()
	h.idle()
	if got := len(h.requests()); got != 2 {
		t.Fatalf("switching forth regenerated: %d requests", got)
	}
	if !h.tt.HasText("译文 · 日本語") {
		t.Errorf("no cached Japanese translation: %q", h.tt.Texts())
	}
}

func TestRewrite(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt
	h.a.panel.input.Set("some text")
	if err := tt.Click("重排"); err != nil {
		t.Fatal(err)
	}
	h.idle()
	if tt.HasText("目标语言") {
		t.Error("target language shown in rewrite mode")
	}
	if err := tt.Click("更简洁"); err != nil {
		t.Fatal(err)
	}
	h.idle()
	reqs := h.requests()
	// Styles are dials: picking another generates nothing by itself,
	// pressing ⌘R does.
	if len(reqs) != 1 {
		t.Fatalf("auto-regenerated: %+v", reqs)
	}
	tt.Key(ui.Cmd, ui.KeyR)
	h.idle()
	reqs = h.requests()
	if len(reqs) != 2 || !strings.Contains(reqs[0].System, "more formal") || !strings.Contains(reqs[1].System, "shorter") {
		t.Fatalf("requests %+v", reqs)
	}
	if !tt.HasText("重排结果 · 更简洁") {
		t.Errorf("texts %q", tt.Texts())
	}
	// The first answer is kept: picking 更正式 again shows it, free.
	if err := tt.Click("更正式"); err != nil {
		t.Fatal(err)
	}
	h.idle()
	if got := len(h.requests()); got != 2 {
		t.Fatalf("picking the first style again regenerated: %d requests", got)
	}
	if !tt.HasText("重排结果 · 更正式") {
		t.Errorf("no cached formal rewrite: %q", tt.Texts())
	}
	if err := tt.Click("更简洁"); err != nil {
		t.Fatal(err)
	}
	h.idle()
	if err := tt.Click("+ 自定义指令"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("自定义指令"); err != nil {
		t.Fatal(err)
	}
	tt.Type("像诗一样")
	tt.Key(0, ui.KeyEnter)
	h.idle()
	if reqs := h.requests(); len(reqs) != 3 || !strings.Contains(reqs[2].System, "像诗一样") {
		t.Errorf("custom request %+v", reqs[len(reqs)-1])
	}
}

// The flow/template list filters as the user types, the arrows choose and Enter
// runs the item on the input; Escape goes back to the list, then out.
func TestTemplates(t *testing.T) {
	cfg := testConfig()
	cfg.Templates = []template{{ID: "custom.a", Name: "API 文档本地化", Description: "保留代码块", Prompt: "Localize for {{target_lang}}"}}
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	tt := h.tt
	h.a.panel.input.Set("Returns `id`.")
	tt.Key(ui.Cmd, ui.Key4)
	tt.Frame()
	for _, s := range []string{"内置", "自定义", "论文截图精读", "API 文档本地化"} {
		if !tt.HasText(s) {
			t.Fatalf("no %q in %q", s, tt.Texts())
		}
	}
	if !tt.Focused("搜索流水线或模板") {
		t.Error("search not focused")
	}
	tt.Type("文档")
	tt.Frame()
	if tt.HasText("论文截图精读") || !tt.HasText("API 文档本地化") {
		t.Fatalf("filter: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	h.idle()
	r := h.requests()[0]
	if r.System != "Localize for 简体中文" || r.User != "Returns `id`." {
		t.Errorf("request %+v", r)
	}
	if !tt.HasText("流水线 · API 文档本地化") {
		t.Errorf("texts %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !h.a.panel.listShown() {
		t.Fatal("escape did not go back to the list")
	}
	tt.Key(0, ui.KeyEscape)
	if h.a.panel.mode.Peek() != modeTranslate || h.hidden != 0 {
		t.Errorf("mode %d, hidden %d", h.a.panel.mode.Peek(), h.hidden)
	}
	// Alt+2 runs the second flow (builtin.parallel_summary, right after user custom.a, 2 parallel branches) from anywhere.
	tt.Key(ui.Alt, ui.Key2)
	h.idle()
	if reqs := h.requests(); len(reqs) != 3 {
		t.Errorf("Alt+2 requests = %d, want 3 (1 legacy + 2 parallel): %+v", len(reqs), reqs)
	}
	// Cmd+E edits the chosen flow (first item is now user custom.a), Cmd+N opens the AI flow composer for a new one.
	h.a.selectMode(modeTemplates)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Key(ui.Cmd, ui.KeyN)
	if len(h.opened) != 2 || h.opened[0] != "流水线与模板:custom.a" || h.opened[1] != "流水线与模板:new" {
		t.Errorf("opened %q", h.opened)
	}
}

func TestMissingSettings(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets())
	h.a.panel.input.Set("hi")
	h.a.run()
	h.idle()
	if !h.tt.HasText(localizeCoreError(errNoAPIKey)) || len(h.requests()) != 0 {
		t.Errorf("texts %q", h.tt.Texts())
	}
	cfg := testConfig()
	cfg.Providers[0].Model = ""
	h = newHarness(t, cfg, newSecrets(key, "sk"))
	h.a.panel.input.Set("hi")
	h.a.run()
	h.idle()
	if !h.tt.HasText(localizeCoreError(errNoModel)) {
		t.Errorf("texts %q", h.tt.Texts())
	}
	// A local OpenAI-compatible server needs no key.
	cfg = testConfig()
	cfg.Providers[0].Kind = kindCustom
	h = newHarness(t, cfg, newSecrets())
	h.a.panel.input.Set("hi")
	h.a.run()
	h.idle()
	if len(h.requests()) != 1 {
		t.Errorf("custom provider without key: %q", h.tt.Texts())
	}
}

// Escape stops a reply being streamed, and hides the panel otherwise.
func TestEscape(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	started := make(chan struct{})
	h.stream = func(ctx context.Context, _ chatRequest, onDelta func(string)) error {
		onDelta("partial")
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	h.a.panel.input.Set("hi")
	h.a.run()
	<-started
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEscape)
	h.idle()
	if h.hidden != 0 || h.a.panel.err.Peek() != "" || !h.tt.HasText("partial") || h.a.panel.status.Peek() != "已停止" {
		t.Fatalf("hidden %d, err %q, texts %q", h.hidden, h.a.panel.err.Peek(), h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyEscape)
	if h.hidden != 1 {
		t.Errorf("hidden %d", h.hidden)
	}
}

func TestEscapeStopRerunWithEnterAndUIHints(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	var attempt int
	started1 := make(chan struct{})
	started2 := make(chan struct{})
	h.stream = func(ctx context.Context, _ chatRequest, onDelta func(string)) error {
		attempt++
		switch attempt {
		case 1:
			// Stop BEFORE first token (TTFT): result is empty.
			close(started1)
			<-ctx.Done()
			return ctx.Err()
		case 2:
			// Stop MID-stream: partial text already arrived.
			onDelta("partial-out")
			close(started2)
			<-ctx.Done()
			return ctx.Err()
		default:
			onDelta("final-ok")
			return nil
		}
	}

	h.a.panel.input.Set("hello world")
	h.a.run()
	<-started1
	h.tt.Frame()

	// 1) Esc before first token -> clear empty-stopped guidance + Rerun ↵ button visible.
	h.tt.Key(0, ui.KeyEscape)
	h.idle()
	h.tt.Frame()
	if !h.tt.HasText(locales.PanelStoppedEmptyBody(ui.ShortcutText(ui.Cmd, ui.KeyR))) {
		t.Fatalf("missing empty-stopped guidance text: %q", h.tt.Texts())
	}
	if !h.tt.HasText(locales.PanelRerunEnterShortcut()) {
		t.Fatalf("missing Rerun ↵ button after pre-TTFT stop: %q", h.tt.Texts())
	}

	// Pressing plain Enter immediately restarts generation!
	h.tt.Key(0, ui.KeyEnter)
	<-started2
	h.tt.Frame()

	// 2) Esc mid-stream -> keeps partial text + shows rerun hint + Enter restarts to completion.
	h.tt.Key(0, ui.KeyEscape)
	h.idle()
	h.tt.Frame()
	if !h.tt.HasText("partial-out") || !h.tt.HasText(locales.PanelStoppedActionHint(ui.ShortcutText(ui.Cmd, ui.KeyR))) {
		t.Fatalf("missing partial output or stopped rerun hint: %q", h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyEnter)
	h.idle()
	h.tt.Frame()
	if !h.tt.HasText("final-ok") {
		t.Fatalf("Enter did not rerun after mid-stream stop: %q", h.tt.Texts())
	}
	if u := h.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if se := h.tt.StaticEffects(); len(se) > 0 {
		t.Errorf("static effects: %v", se)
	}
}

func TestTabCyclesModes(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk"))
	h.tt.Focus("原文")
	h.tt.Key(0, ui.KeyTab)
	if h.a.panel.mode.Peek() != modeRewrite {
		t.Fatalf("mode %d", h.a.panel.mode.Peek())
	}
	// Tab skips the screenshot, which captures.
	h.tt.Key(0, ui.KeyTab)
	if h.a.panel.mode.Peek() != modeTemplates {
		t.Fatalf("mode %d", h.a.panel.mode.Peek())
	}
	h.tt.Frame()
	h.tt.Key(ui.Shift, ui.KeyTab)
	if h.a.panel.mode.Peek() != modeRewrite {
		t.Errorf("mode %d", h.a.panel.mode.Peek())
	}
}

// The shortcut fills the panel with the selection of the app the user is
// in, translates it, and Cmd+Enter puts the result in its place.
func TestSummonAndReplace(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.desk.selection = "Good tools disappear."
	h.clip.set("what the user copied")
	h.a.summon()
	h.settle(func() bool { return h.shown == 1 && !h.a.panel.busy.Peek() })
	p := h.a.panel
	if p.input.Peek() != "Good tools disappear." || !p.fromSelection.Peek() || len(h.requests()) != 1 {
		t.Fatalf("input %q, from selection %v, requests %d", p.input.Peek(), p.fromSelection.Peek(), len(h.requests()))
	}
	if !h.tt.HasText("原文 · 来自选区") || !h.tt.HasText("替换原文 "+ui.ShortcutText(ui.Cmd, ui.KeyEnter)) {
		t.Fatalf("texts %q", h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyEnter)
	h.settle(func() bool { h.desk.mu.Lock(); defer h.desk.mu.Unlock(); return len(h.desk.pasted) == 1 })
	for i := 0; i < 100 && h.clip.ReadText() != "what the user copied"; i++ {
		sleepBrief()
	}
	if h.desk.pasted[0] != "Hello, world" || h.clip.ReadText() != "what the user copied" || h.hidden == 0 {
		t.Errorf("pasted %q, clipboard %q, hidden %d", h.desk.pasted, h.clip.ReadText(), h.hidden)
	}
	// The shortcut hides the panel while it shows.
	h.visible = true
	h.a.summon()
	if h.visible {
		t.Error("summon did not hide")
	}
}

func TestSummonCopiesWhenSelectionUnreadable(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.desk.copied = "copied text"
	h.clip.set("kept")
	h.a.summon()
	h.settle(func() bool { return h.shown == 1 })
	h.idle()
	if h.a.panel.input.Peek() != "copied text" || h.clip.ReadText() != "kept" {
		t.Errorf("input %q, clipboard %q", h.a.panel.input.Peek(), h.clip.ReadText())
	}
	// Without the fallback, nothing is pressed.
	cfg := testConfig()
	cfg.ClipboardFallback = false
	h = newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.desk.copied = "copied text"
	h.a.summon()
	h.settle(func() bool { return h.shown == 1 })
	if h.a.panel.input.Peek() != "" || len(h.desk.presses) != 0 {
		t.Errorf("input %q, presses %q", h.a.panel.input.Peek(), h.desk.presses)
	}
}

func TestSummonBlockedApp(t *testing.T) {
	cfg := testConfig()
	cfg.Blocklist = []string{"editor"}
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.desk.selection = "secret"
	h.a.summon()
	if h.shown != 1 || h.a.panel.input.Peek() != "" {
		t.Errorf("shown %d, input %q", h.shown, h.a.panel.input.Peek())
	}
}

func TestSummonShowsInactiveImmediatelyAndCancelsOnRetoggle(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.desk.selDelay = 80 * time.Millisecond
	h.desk.selection = "late"

	h.a.summon()
	h.mu.Lock()
	inactive := h.shownInactive
	h.mu.Unlock()
	if inactive != 1 || h.shown != 0 {
		t.Fatalf("immediately after summon: shownInactive=%d, shown=%d; want 1, 0", inactive, h.shown)
	}

	// Re-pressing the shortcut while still summoning hides and cancels the stale capture.
	h.a.summon()
	if h.hidden != 1 {
		t.Fatalf("re-toggle hidden=%d, want 1", h.hidden)
	}
	time.Sleep(150 * time.Millisecond)
	h.tt.Frame()
	if h.shown != 0 || h.a.panel.input.Peek() != "" {
		t.Errorf("canceled summon still completed: shown=%d, input=%q", h.shown, h.a.panel.input.Peek())
	}
}

func TestFirstLineAndKeyForHugeInput(t *testing.T) {
	cjk := firstLine(strings.Repeat("汉", 10000))
	if !utf8.ValidString(cjk) {
		t.Fatalf("firstLine produced invalid UTF-8")
	}
	if want := strings.Repeat("汉", maxPreviewRunes) + " …"; cjk != want {
		t.Fatalf("cjk firstLine runes=%d, want %d", utf8.RuneCountInString(cjk), utf8.RuneCountInString(want))
	}
	ascii := firstLine(strings.Repeat("a", 5000))
	if want := strings.Repeat("a", maxPreviewRunes) + " …"; ascii != want {
		t.Fatalf("ascii firstLine len=%d, want %d", len(ascii), len(want))
	}

	p := newPanel(testConfig())
	hugeA := strings.Repeat("x", 100_000) + "A"
	hugeB := strings.Repeat("x", 100_000) + "B"
	kA1 := p.keyFor("slot", "flow", "en", 0, "", hugeA, false)
	kA2 := p.keyFor("slot", "flow", "en", 0, "", "  "+hugeA+"\n", false)
	kB := p.keyFor("slot", "flow", "en", 0, "", hugeB, false)
	if len(kA1) >= 160 || len(kB) >= 160 {
		t.Fatalf("huge input key not hashed: len(kA1)=%d, len(kB)=%d", len(kA1), len(kB))
	}
	if kA1 != kA2 {
		t.Errorf("trimmed equal huge inputs produced different keys")
	}
	if kA1 == kB {
		t.Errorf("distinct huge inputs collided")
	}
}

func TestSummonUntrustedShowsBanner(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.desk.setUntrusted(true)
	h.desk.selection = "hello"
	h.a.summon()
	h.settle(func() bool { return h.shown == 1 })
	if h.a.panel.input.Peek() != "" {
		t.Fatalf("untrusted summon populated input %q", h.a.panel.input.Peek())
	}
	for _, want := range []string{"未获得辅助功能权限，无法自动读取选区文字", "去授权", "重新检测"} {
		if !h.tt.HasText(want) {
			t.Fatalf("missing %q in %q", want, h.tt.Texts())
		}
	}
	if err := h.tt.Click("去授权"); err != nil {
		t.Fatal(err)
	}
	if got := h.guidedPermissions(); len(got) != 1 || got[0] != permissionflow.Accessibility {
		t.Fatalf("guided = %v", got)
	}
	h.desk.setUntrusted(false)
	if err := h.tt.Click("重新检测"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if h.tt.HasText("未获得辅助功能权限，无法自动读取选区文字") {
		t.Fatalf("banner still visible after trust restored: %q", h.tt.Texts())
	}
	h.visible = false
	h.a.summon()
	h.settle(func() bool { return h.shown == 2 && !h.a.panel.busy.Peek() })
	if h.a.panel.input.Peek() != "hello" || len(h.requests()) != 1 {
		t.Errorf("input %q, requests %d", h.a.panel.input.Peek(), len(h.requests()))
	}
}

func TestCapture(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.desk.capture = []byte("png")
	h.desk.ocr = "Local-first tools"
	h.a.startCapture()
	h.settle(func() bool { return h.a.panel.input.Peek() != "" && !h.a.panel.busy.Peek() })
	p := h.a.panel
	if p.mode.Peek() != modeOCR || p.fromSelection.Peek() || !h.tt.HasText("识别文本（可编辑）") || !h.tt.HasText("重新框选") {
		t.Fatalf("mode %d, texts %q", p.mode.Peek(), h.tt.Texts())
	}
	reqs := h.requests()
	if len(reqs) != 1 || reqs[0].User != "Local-first tools" || reqs[0].Image != nil {
		t.Fatalf("requests %+v", reqs)
	}
	// Cmd+Shift+C copies the recognized text.
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if h.tt.Clipboard() != "Local-first tools" {
		t.Errorf("clipboard %q", h.tt.Clipboard())
	}
}

func TestCaptureFallsBackToOCRFlowWhenNoScreenshotSlot(t *testing.T) {
	cfg := testConfig()
	cfg.Flows = []core.Flow{
		{
			ID: "custom_summary", Name: "自定义总结", Input: core.MediaText, Enabled: true,
			Stages: []core.FlowStage{{ID: "st1", Steps: []core.FlowStep{{ID: "s1", Name: "总结", Block: "translate"}}}},
		},
		{
			ID: "custom_polish", Name: "自定义润色", Input: core.MediaText, Enabled: true,
			Stages: []core.FlowStage{{ID: "st1", Steps: []core.FlowStep{{ID: "s1", Name: "润色", Block: "rewrite"}}}},
		},
	}
	// Replace all built-in tabs (translate + screenshot) with custom text-only pipelines.
	cfg.PanelSlots = []core.PanelSlot{
		{ID: "slot_a", Name: "总结", Kind: core.SlotKindFlow, FlowID: "custom_summary", InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot_b", Name: "润色", Kind: core.SlotKindFlow, FlowID: "custom_polish", InputSource: core.SlotInputSource{Kind: core.InputShared}},
	}
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.desk.capture = []byte("png")
	h.desk.ocr = "Recognized text"

	h.a.startCapture()
	h.settle(func() bool { return h.a.panel.input.Peek() != "" && !h.a.panel.busy.Peek() })

	h.mu.Lock()
	hudShown, hudHidden, hudFlowID := h.hudShown, h.hudHidden, h.hudFlowID
	h.mu.Unlock()
	if hudShown != 1 || hudHidden != 1 {
		t.Errorf("HUD lifecycle shown=%d, hidden=%d; want 1, 1", hudShown, hudHidden)
	}
	if hudFlowID != core.DefaultConfig().OCRFlowID {
		t.Errorf("HUD flowID = %q, want %q", hudFlowID, core.DefaultConfig().OCRFlowID)
	}
	if h.a.panel.input.Peek() != "Recognized text" {
		t.Errorf("OCR text = %q, want %q", h.a.panel.input.Peek(), "Recognized text")
	}
	if h.a.panel.ephemeralFlowID.Peek() != core.DefaultConfig().OCRFlowID {
		t.Errorf("expected ephemeralFlowID=%q when no screenshot tab pinned, got %q", core.DefaultConfig().OCRFlowID, h.a.panel.ephemeralFlowID.Peek())
	}
	h.tt.Frame()
	if !h.tt.HasText("固定到顶栏") || !h.tt.HasText("未固定到顶栏") {
		t.Errorf("ephemeral strip missing in %q", h.tt.Texts())
	}
	if len(h.requests()) != 1 {
		t.Errorf("expected 1 LLM request after OCR fallback, got %d", len(h.requests()))
	}
	// Clicking "固定到顶栏" pins the OCR flow to the top bar and exits ephemeral mode.
	if err := h.tt.Click("固定到顶栏"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if h.a.panel.ephemeralFlowID.Peek() != "" {
		t.Errorf("ephemeralFlowID still %q after pinning", h.a.panel.ephemeralFlowID.Peek())
	}
	if got := len(h.a.config().PanelSlots); got != 3 {
		t.Errorf("PanelSlots len = %d after pinning, want 3", got)
	}
}

func TestShortcutTriggersUnpinnedTextFlowAndDismisses(t *testing.T) {
	cfg := testConfig()
	cfg.Flows = []core.Flow{
		{
			ID: "custom.unpinned_reader", Name: "论文精读", Input: core.MediaText, Enabled: true,
			Stages: []core.FlowStage{{ID: "st1", Steps: []core.FlowStep{{ID: "s1", Name: "精读", Block: "translate"}}}},
		},
	}
	cfg.PanelShortcutFlowID = "custom.unpinned_reader"
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.desk.selection = "Attention is all you need."

	h.a.summon()
	h.settle(func() bool { return h.shown == 1 && !h.a.panel.busy.Peek() })
	h.tt.Frame()

	if h.a.panel.ephemeralFlowID.Peek() != "custom.unpinned_reader" {
		t.Fatalf("ephemeralFlowID = %q, want custom.unpinned_reader", h.a.panel.ephemeralFlowID.Peek())
	}
	for _, want := range []string{"论文精读", "未固定到顶栏", "固定到顶栏"} {
		if !h.tt.HasText(want) {
			t.Errorf("missing %q in %q", want, h.tt.Texts())
		}
	}
	if len(h.requests()) != 1 {
		t.Errorf("expected 1 request for unpinned bound flow, got %d", len(h.requests()))
	}
	// Dismissing ephemeral mode returns cleanly to pinned tabs.
	if err := h.tt.Click("退出临时快捷态"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if h.a.panel.ephemeralFlowID.Peek() != "" {
		t.Errorf("ephemeralFlowID = %q after dismiss, want empty", h.a.panel.ephemeralFlowID.Peek())
	}
}

func TestTrayMenuFollowsShortcutTargets(t *testing.T) {
	cfg := testConfig()
	cfg.Flows = []core.Flow{
		{
			ID: "custom.tray_flow", Name: "论文精读", Input: core.MediaText, Enabled: true,
			Stages: []core.FlowStage{{ID: "st1", Steps: []core.FlowStep{{ID: "s1", Name: "精读", Block: "translate"}}}},
		},
	}
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	pLbl, _, oLbl, _ := h.a.trayShortcutItems()
	if pLbl != "打开翻译面板" || oLbl != "截图识别并翻译" {
		t.Fatalf("default tray labels = (%q, %q)", pLbl, oLbl)
	}
	if err := h.a.kernel.SetShortcutTargets("custom.tray_flow", "builtin.ocr_academic"); err != nil {
		t.Fatal(err)
	}
	pLbl, _, oLbl, _ = h.a.trayShortcutItems()
	if pLbl != "论文精读" || oLbl == "截图识别并翻译" || oLbl == "" {
		t.Fatalf("bound tray labels = (%q, %q)", pLbl, oLbl)
	}
}

func TestOCRHeaderNoOverflow(t *testing.T) {
	cfg := testConfig()
	cfg.Flows = []core.Flow{{
		ID:          "custom.long_ocr",
		Name:        "论文截图精读与专业术语对照",
		Description: "长名称截图流水线",
		Input:       core.MediaImage,
		Enabled:     true,
		Stages: []core.FlowStage{
			{ID: "s1", Steps: []core.FlowStep{{ID: "ocr", Name: "识图", Block: "ocr"}}},
			{ID: "s2", Steps: []core.FlowStep{{ID: "tr", Name: "翻译", Block: "translate"}}},
		},
	}}
	cfg.OCRFlowID = "custom.long_ocr"
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.desk.capture = []byte("png")
	h.desk.ocr = "Local-first tools"
	h.a.startCapture()
	h.settle(func() bool { return h.a.panel.input.Peek() != "" && !h.a.panel.busy.Peek() })

	for _, name := range []string{"设置", "目标语言", "截图流水线", "重新框选"} {
		r, ok := h.tt.Find(name)
		if !ok {
			t.Fatalf("missing %q in %q", name, h.tt.Texts())
		}
		if r.W <= 0 || r.X < 0 || r.X+r.W > panelWidth {
			t.Errorf("%q overflows panel width %d: rect=%+v", name, panelWidth, r)
		}
	}
	settingsRect, _ := h.tt.Find("设置")
	recapRect, _ := h.tt.Find("重新框选")
	if recapRect.Y <= settingsRect.Y {
		t.Errorf("expected 重新框选 on second bar below 设置: settings=%+v recap=%+v", settingsRect, recapRect)
	}
	if err := h.tt.Click("设置"); err != nil {
		t.Fatalf("clicking 设置 failed: %v", err)
	}
	if len(h.opened) != 1 || h.opened[0] != "通用:" {
		t.Errorf("opened = %q, want [通用:]", h.opened)
	}
	if u := h.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := h.tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

// Where the system cannot read images, the OCR provider does.
func TestCaptureWithAI(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.desk.capture = []byte("png")
	h.desk.ocrErr = errors.ErrUnsupported
	h.reply = "Text from model"
	h.a.startCapture()
	h.settle(func() bool { return len(h.requests()) == 2 && !h.a.panel.busy.Peek() })
	reqs := h.requests()
	if string(reqs[0].Image) != "png" || reqs[0].User != ocrPrompt || reqs[1].User != "Text from model" {
		t.Errorf("requests %+v", reqs)
	}
}

func TestCaptureCanceled(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.desk.capErr = errCaptureCanceled
	h.a.startCapture()
	for range 40 {
		h.tt.Frame()
		sleepBrief()
	}
	if h.shown != 0 || len(h.requests()) != 0 {
		t.Errorf("shown %d", h.shown)
	}
	h.desk.capErr = nil
	h.desk.ocr = "   "
	h.a.startCapture()
	h.settle(func() bool { return h.a.panel.err.Peek() != "" })
	if !h.tt.HasText("没有在截图里找到文字") {
		t.Errorf("texts %q", h.tt.Texts())
	}
}

// The trigger shows for a selection, not in a blocked app, and opens the
// panel with it.
func TestSelectionTrigger(t *testing.T) {
	cfg := testConfig()
	cfg.SelectionTrigger = true
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	tr := newTrigger(h.a)
	tr.text = "picked"
	tr.open()
	h.settle(func() bool { return h.shown == 1 && !h.a.panel.busy.Peek() })
	if h.a.panel.input.Peek() != "picked" || !h.a.panel.fromSelection.Peek() || len(h.requests()) != 1 {
		t.Errorf("input %q", h.a.panel.input.Peek())
	}
}

func TestTouchSelectionTriggerAnchor(t *testing.T) {
	cfg := testConfig()
	cfg.SelectionTrigger = true
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.desk.app = appInfo{ID: "com.apple.Safari", Name: "Safari"}
	h.desk.selection = "touch selected"
	h.desk.anchor = mygo.Point{X: 320, Y: 480}
	h.desk.hasAnchor = true

	tr := newTrigger(h.a)
	done := make(chan mygo.Point, 1)
	var gotText string
	tr.showHook = func(text string, _ bool, at mygo.Point) {
		gotText = text
		done <- at
	}
	tr.gesture("touch-select")
	select {
	case pt := <-done:
		if gotText != "touch selected" {
			t.Fatalf("got text %q, want %q", gotText, "touch selected")
		}
		if pt != (mygo.Point{X: 320, Y: 480}) {
			t.Fatalf("got anchor %+v, want {X:320 Y:480}", pt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for touch-select trigger")
	}

	// touch-press cancels pending touch-select and bumps gen cleanly.
	genBefore := tr.gen
	tr.gesture("touch-press")
	if tr.gen <= genBefore {
		t.Fatalf("touch-press did not bump gen (%d -> %d)", genBefore, tr.gen)
	}

	// Mid-drag touch-press followed by final touch-select updates text & anchor.
	h.desk.mu.Lock()
	h.desk.selection = "touch selected full paragraph"
	h.desk.anchor = mygo.Point{X: 640, Y: 540}
	h.desk.mu.Unlock()
	tr.gesture("touch-select")
	select {
	case pt := <-done:
		if gotText != "touch selected full paragraph" {
			t.Fatalf("got updated text %q, want %q", gotText, "touch selected full paragraph")
		}
		if pt != (mygo.Point{X: 640, Y: 540}) {
			t.Fatalf("got updated anchor %+v, want {X:640 Y:540}", pt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for updated touch-select trigger")
	}
}

func TestSelectionClipboardMatchesAX(t *testing.T) {
	if !selectionClipboardMatchesAX("First paragraph Second paragraph", "First paragraph\n\nSecond paragraph") {
		t.Error("expected paragraph-break upgrade to match AX text")
	}
	if !selectionClipboardMatchesAX("Item one Item two", "• Item one\n• Item two") {
		t.Error("expected bullet/whitespace difference to match AX text")
	}
	if selectionClipboardMatchesAX("New selected paragraph", "14.x: No reinstall required. On your computer, run fastboot boot") {
		t.Error("expected unrelated stale translation not to match AX text")
	}
	if selectionClipboardMatchesAX("Hello", "   ") {
		t.Error("expected blank clipboard text not to match AX text")
	}

	// End-to-end trigger.open() must not overwrite freshly selected AX text
	// with unrelated clipboard content from a stale/wrong Cmd+C target.
	cfg := testConfig()
	cfg.SelectionTrigger = true
	cfg.ClipboardFallback = true
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.desk.app = appInfo{ID: "com.google.Chrome", Name: "Google Chrome"}
	h.desk.copied = "14.x: No reinstall required. On your computer, run fastboot boot"

	tr := newTrigger(h.a)
	tr.text = "New selected paragraph"
	tr.preferClipboard = true
	tr.open()
	h.settle(func() bool { return h.shown == 1 && !h.a.panel.busy.Peek() })
	if got := h.a.panel.input.Peek(); got != "New selected paragraph" {
		t.Fatalf("trigger.open() input = %q, want %q (must reject unrelated clipboard text)", got, "New selected paragraph")
	}
}

func TestExternalTouchHidesUnpinnedPanelAndKeepsPinned(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))

	// Unpinned panel within 150ms post-show grace window stays visible.
	h.a.show()
	h.a.lastPanelShowAt = time.Now()
	h.a.handleExternalTouch()
	if !h.visible {
		t.Fatal("handleExternalTouch hid panel during 150ms post-show grace window")
	}

	// Unpinned panel past grace window closes on external touch.
	h.a.lastPanelShowAt = time.Now().Add(-time.Second)
	h.a.handleExternalTouch()
	if h.visible || h.hidden == 0 {
		t.Fatalf("handleExternalTouch did not hide unpinned panel (visible=%v hidden=%d)", h.visible, h.hidden)
	}

	// Pinned panel stays visible on external touch.
	h.a.show()
	h.a.setPanelPinned(true)
	h.a.lastPanelShowAt = time.Now().Add(-time.Second)
	h.a.handleExternalTouch()
	if !h.visible {
		t.Fatal("handleExternalTouch hid pinned panel")
	}
}

func TestKeysAfterTranslation(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt
	if err := tt.Focus("原文"); err != nil {
		t.Fatal(err)
	}
	tt.Type("你好")
	tt.Key(0, ui.KeyEnter)
	h.idle()
	if !tt.HasText("Hello, world") {
		t.Fatalf("no translation: %q", tt.Texts())
	}
	// The input is a card now; no text field holds the focus.
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != "Hello, world" {
		t.Errorf("⌘C copied %q, want the result", tt.Clipboard())
	}
	// ⌘R regenerates.
	n := len(h.requests())
	tt.Key(ui.Cmd, ui.KeyR)
	h.idle()
	if len(h.requests()) != n+1 {
		t.Errorf("⌘R: %d requests, want %d", len(h.requests()), n+1)
	}
	// The menu's copy item is enabled with a result, and smartCopy copies it.
	if h.a.copyItem == nil || !h.a.copyItem.IsEnabled() {
		t.Error("copy item not enabled with a result")
	}
	tt.SetClipboard("")
	h.a.smartCopy()
	if tt.Clipboard() != "Hello, world" {
		t.Errorf("smartCopy copied %q", tt.Clipboard())
	}
	// Result cleared: the item goes disabled, so ⌘C falls through to inputs.
	h.a.panel.result.Set("")
	tt.Frame()
	if h.a.copyItem.IsEnabled() {
		t.Error("copy item still enabled without a result")
	}
}

func TestCopyFeedbackOnButton(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt
	if err := tt.Focus("原文"); err != nil {
		t.Fatal(err)
	}
	tt.Type("你好")
	tt.Key(0, ui.KeyEnter)
	h.idle()
	copyBtn := "复制 " + ui.ShortcutText(ui.Cmd, ui.KeyC)
	if !tt.HasText(copyBtn) {
		t.Fatalf("copy button missing: %q", tt.Texts())
	}
	if err := tt.Click(copyBtn); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("已复制 ✓") {
		t.Errorf("button did not turn into feedback: %q", tt.Texts())
	}
	if tt.Clipboard() != "Hello, world" {
		t.Errorf("clipboard %q", tt.Clipboard())
	}
}

// A core broadcast can arrive before the panel view has ever been mounted
// (as it does in headless startup paths). Without a window there is no
// ui.Current, so reconciliation must leave theme application to real window
// updates rather than panic here.
func TestAppearanceBeforePanelViewMounted(t *testing.T) {
	clip := &fakeClipboard{}
	desk := &fakeDesktop{clip: clip}
	kernel, err := core.NewWithConfig(testConfig(), core.Options{DataDir: t.TempDir(), Secrets: newSecrets()})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(kernel, desk, clip)
	if a.unsubscribe != nil {
		defer a.unsubscribe()
	}
	if err := a.kernel.SetAppearance(1, 2); err != nil {
		t.Fatal(err)
	}
	if a.panel.fontSize.Peek() != 2 {
		t.Errorf("panel font size %d", a.panel.fontSize.Peek())
	}
}

func TestPanelModifierShortcutHints(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt

	cmd1 := ui.ShortcutText(ui.Cmd, ui.Key1)
	cmd2 := ui.ShortcutText(ui.Cmd, ui.Key2)
	cmd3 := ui.ShortcutText(ui.Cmd, ui.Key3)
	cmd4 := ui.ShortcutText(ui.Cmd, ui.Key4)
	cmdComma := ui.ShortcutText(ui.Cmd, ui.KeyComma)
	cmdShiftC := ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyC)
	cmdE := ui.ShortcutText(ui.Cmd, ui.KeyE)
	cmdN := ui.ShortcutText(ui.Cmd, ui.KeyN)
	alt1 := ui.ShortcutText(ui.Alt, ui.Key1)

	// Normal state: no modifier badges shown in header.
	if tt.HasText(cmd1) || tt.HasText(cmdComma) || tt.HasText(cmdShiftC+" 复制原文") {
		t.Fatalf("unexpected modifier hints before Cmd held: %q", tt.Texts())
	}

	// Holding Cmd shows mode keycaps (⌘1..⌘4), Settings keycap (⌘,), and footer hint strip.
	tt.HoldModifiers(ui.Cmd)
	for _, want := range []string{cmd1, cmd2, cmd3, cmd4, cmdComma} {
		if !tt.HasText(want) {
			t.Fatalf("missing header keycap %q while Cmd held: %q", want, tt.Texts())
		}
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), cmd1+"–4 切换模式") {
		t.Fatalf("footer Cmd hint strip missing: %q", tt.Texts())
	}
	// Buttons remain clickable by their base label while Cmd is held.
	if err := tt.Click("重排"); err != nil {
		t.Fatalf("mode button click failed while Cmd held: %v", err)
	}
	if h.a.panel.mode.Peek() != modeRewrite {
		t.Fatalf("mode = %d, want modeRewrite", h.a.panel.mode.Peek())
	}
	tt.HoldModifiers(0)
	if tt.HasText(cmd1) || tt.HasText(cmdComma) {
		t.Fatalf("header keycaps did not clear after releasing Cmd: %q", tt.Texts())
	}

	// With a collapsed source card, holding Cmd reveals the Copy Source hint.
	h.a.selectMode(modeTranslate)
	h.a.panel.input.Set("Hello")
	h.a.run()
	h.idle()
	tt.HoldModifiers(ui.Cmd)
	if !tt.HasText(cmdShiftC + " 复制原文") {
		t.Fatalf("collapsed source card missing Copy Source Cmd hint: %q", tt.Texts())
	}
	tt.HoldModifiers(0)

	// In flow list mode, holding Cmd shows standalone ⌘N and selected row ⌘E 编辑 keycaps; holding Alt previews ⌥1 flow in footer.
	h.a.selectMode(modeTemplates)
	tt.Frame()
	tt.HoldModifiers(ui.Cmd)
	if !slices.Contains(tt.Texts(), cmdN) || !slices.Contains(tt.Texts(), cmdE+" 编辑") {
		t.Fatalf("flow list missing Cmd+N / Cmd+E keycaps: %q", tt.Texts())
	}
	tt.HoldModifiers(ui.Alt)
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), alt1+" ") {
		t.Fatalf("footer Alt flow preview missing: %q", tt.Texts())
	}
	tt.HoldModifiers(0)
	if slices.Contains(tt.Texts(), cmdN) || slices.Contains(tt.Texts(), cmdE+" 编辑") {
		t.Fatalf("flow list Cmd keycaps did not clear: %q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestScreenshotIsolationPersistenceAndEmptyAutoCapture(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt
	p := h.a.panel

	// 1. Run a normal translation in slot.translate ("Hello world").
	h.reply = "你好世界"
	p.input.Set("Hello world")
	h.a.run()
	h.idle()
	if !tt.HasText("你好世界") {
		t.Fatalf("initial translation missing: %q", tt.Texts())
	}

	// 2. Clicking the empty screenshot slot auto-triggers capture once.
	h.desk.capture = []byte("png-1")
	h.desk.ocr = "Screenshot OCR line"
	h.reply = "截图译文结果"
	if err := tt.Click("截图识别"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool {
		return p.activeSlotID.Peek() == "slot.ocr" && p.input.Peek() == "Screenshot OCR line" && !p.busy.Peek()
	})
	if !tt.HasText("截图译文结果") {
		t.Fatalf("screenshot translation missing: %q", tt.Texts())
	}

	// 3. Switching back to 翻译 preserves "Hello world" — OCR text MUST NOT leak into 翻译!
	if err := tt.Click("翻译"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if p.input.Peek() != "Hello world" || !tt.HasText("你好世界") || tt.HasText("Screenshot OCR line") {
		t.Fatalf("OCR leaked into Translate tab: input=%q texts=%q", p.input.Peek(), tt.Texts())
	}

	// 4. Switching back to 截图识别 displays the previous screenshot result WITHOUT re-capturing!
	h.desk.capture = nil // if capture were called again, it would fail / clear!
	if err := tt.Click("截图识别"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if p.activeSlotID.Peek() != "slot.ocr" || p.input.Peek() != "Screenshot OCR line" || !tt.HasText("截图译文结果") {
		t.Fatalf("switching back to screenshot tab lost previous result or re-captured: input=%q texts=%q", p.input.Peek(), tt.Texts())
	}
}

func TestCustomPanelSlotsAndFlexibleInputSources(t *testing.T) {
	cfg := testConfig()
	cfg.Flows = []core.Flow{
		{
			ID: "custom.polish", Name: "译文精修", Input: core.MediaText, Enabled: true,
			Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "rw", Name: "精修", Block: "rewrite"}}}},
		},
		{
			ID: "custom.ocr_notes", Name: "识图笔记", Input: core.MediaText, Enabled: true,
			Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "p", Name: "笔记", Block: "prompt", Config: map[string]any{"prompt": "NOTES:\n{{prev}}"}}}}},
		},
	}
	cfg.PanelSlots = []core.PanelSlot{
		{ID: "slot.translate", Kind: core.SlotKindFlow, FlowID: "builtin.translate", InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot.isolated", Name: "私人草稿", Kind: core.SlotKindFlow, FlowID: "builtin.translate", InputSource: core.SlotInputSource{Kind: core.InputIsolated}},
		{ID: "slot.clip", Name: "剪贴板快译", Kind: core.SlotKindFlow, FlowID: "builtin.translate", InputSource: core.SlotInputSource{Kind: core.InputClipboard}},
		{ID: "slot.ocr", Kind: core.SlotKindFlow, FlowID: "builtin.ocr_translate", InputSource: core.SlotInputSource{Kind: core.InputScreenshot}, AllowOCRSwap: true},
		{ID: "slot.from_out", Name: "精修译文", Kind: core.SlotKindFlow, FlowID: "custom.polish", InputSource: core.SlotInputSource{Kind: core.InputSlotOutput, FromSlotID: "slot.translate"}},
		{ID: "slot.from_ocr", Name: "截图笔记", Kind: core.SlotKindFlow, FlowID: "custom.ocr_notes", InputSource: core.SlotInputSource{Kind: core.InputSlotInput, FromSlotID: "slot.ocr"}},
	}
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	tt := h.tt
	p := h.a.panel

	// 1. Run Translate -> produces "中文译文".
	h.reply = "中文译文"
	p.input.Set("Source sentence")
	h.a.run()
	h.idle()

	// 2. Isolated slot (⌘2) has its own independent buffer, unaffected by slot.translate.
	tt.Key(ui.Cmd, ui.Key2)
	tt.HoldModifiers(0)
	if p.activeSlotID.Peek() != "slot.isolated" || p.input.Peek() != "" {
		t.Fatalf("isolated slot leaked shared input: id=%q input=%q", p.activeSlotID.Peek(), p.input.Peek())
	}
	p.input.Set("Private note")
	tt.Key(ui.Cmd, ui.Key1)
	tt.HoldModifiers(0)
	if p.input.Peek() != "Source sentence" {
		t.Fatalf("isolated edit polluted shared input: %q", p.input.Peek())
	}

	// 3. Clipboard slot (⌘3) reads system clipboard on activate.
	tt.SetClipboard("Clipboard text")
	h.reply = "剪贴板译文"
	tt.Key(ui.Cmd, ui.Key3)
	tt.HoldModifiers(0)
	h.idle()
	if p.activeSlotID.Peek() != "slot.clip" || p.input.Peek() != "Clipboard text" || !tt.HasText("剪贴板译文") {
		t.Fatalf("clipboard slot failed: id=%q input=%q texts=%q", p.activeSlotID.Peek(), p.input.Peek(), tt.Texts())
	}

	// 4. slot_output slot (⌘5) pulls slot.translate's output ("中文译文") and automatically renders rewrite style bar!
	h.reply = "精修后的中文译文"
	tt.Key(ui.Cmd, ui.Key5)
	tt.HoldModifiers(0)
	h.idle()
	if p.activeSlotID.Peek() != "slot.from_out" || p.input.Peek() != "中文译文" || !tt.HasText("更正式") || !tt.HasText("精修后的中文译文") {
		t.Fatalf("slot_output / unpinned rewrite slot failed: id=%q input=%q texts=%q", p.activeSlotID.Peek(), p.input.Peek(), tt.Texts())
	}

	// 5. Screenshot slot (⌘4) -> then slot_input slot (⌘6) follows slot.ocr's recognized text!
	h.desk.capture = []byte("png-paper")
	h.desk.ocr = "Recognized paper text"
	h.reply = "论文译文"
	tt.Key(ui.Cmd, ui.Key4)
	tt.HoldModifiers(0)
	h.settle(func() bool {
		return p.activeSlotID.Peek() == "slot.ocr" && p.input.Peek() == "Recognized paper text" && !p.busy.Peek()
	})

	h.reply = "提炼笔记"
	tt.Key(ui.Cmd, ui.Key6)
	tt.HoldModifiers(0)
	h.idle()
	if p.activeSlotID.Peek() != "slot.from_ocr" || p.input.Peek() != "Recognized paper text" || !tt.HasText("提炼笔记") {
		t.Fatalf("slot_input from OCR failed: id=%q input=%q texts=%q", p.activeSlotID.Peek(), p.input.Peek(), tt.Texts())
	}

	// Shared slot.translate is STILL untouched ("Source sentence").
	tt.Key(ui.Cmd, ui.Key1)
	tt.HoldModifiers(0)
	if p.input.Peek() != "Source sentence" {
		t.Fatalf("shared slot was polluted: %q", p.input.Peek())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestPanelThirdSlotTranslateNoOCRControlsOnSelection(t *testing.T) {
	cfg := testConfig()
	cfg.Flows = []core.Flow{
		{
			ID: "custom.translate_then_speak", Name: "翻译并朗读", Input: core.MediaAny, Enabled: true,
			Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "tr", Name: "翻译文本", Block: "translate"}}}},
		},
	}
	cfg.PanelSlots = []core.PanelSlot{
		{ID: "slot.custom_3", Kind: core.SlotKindFlow, FlowID: "custom.translate_then_speak", InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot.rewrite", Kind: core.SlotKindFlow, FlowID: "builtin.rewrite", InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot.translate", Kind: core.SlotKindFlow, FlowID: "builtin.translate", InputSource: core.SlotInputSource{Kind: core.InputShared}, AllowOCRSwap: true},
		{ID: "slot.custom_1", Kind: core.SlotKindFlow, FlowID: "builtin.ocr_translate", InputSource: core.SlotInputSource{Kind: core.InputScreenshot}, AllowOCRSwap: true},
		{ID: "slot.custom_2", Kind: core.SlotKindLibrary, InputSource: core.SlotInputSource{Kind: core.InputShared}},
	}
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	tt := h.tt
	p := h.a.panel

	// Core sanitization already cleared the stale AllowOCRSwap flag.
	if h.a.config().PanelSlots[2].AllowOCRSwap {
		t.Fatalf("expected core sanitization to clear stale AllowOCRSwap on 3rd slot")
	}

	// Defense-in-depth: even if stale AllowOCRSwap: true exists in panel memory,
	// activating the 3rd slot and summoning selection translation must run builtin.translate
	// without showing OCR controls.
	injected := append([]core.PanelSlot(nil), p.slots.Peek()...)
	injected[2].AllowOCRSwap = true
	p.slots.Set(injected)
	tt.Frame()

	h.a.activateSlot("slot.translate", false, false)
	tt.Frame()
	h.desk.selection = "Hello world"
	h.reply = "你好世界"
	h.a.summon()
	h.settle(func() bool {
		return h.shown > 0 && !p.busy.Peek() && p.result.Peek() == "你好世界"
	})

	if p.activeSlotID.Peek() != "slot.translate" {
		t.Fatalf("activeSlotID = %q, want slot.translate", p.activeSlotID.Peek())
	}
	if tt.HasText("截图流水线") || tt.HasText("重新框选") || tt.HasText("识别文本（可编辑）") {
		t.Fatalf("text translate slot in 3rd position showed OCR controls: %q", tt.Texts())
	}
	if !tt.HasText("你好世界") || !tt.HasText("原文 · 来自选区") || !tt.HasText("译文 · 简体中文") {
		t.Fatalf("expected selection translation result and source label: %q", tt.Texts())
	}

	// The actual screenshot slot at index 3 still shows OCR controls.
	h.a.activateSlot("slot.custom_1", false, false)
	tt.Frame()
	if !tt.HasText("截图流水线") || !tt.HasText("重新框选") {
		t.Fatalf("screenshot slot at index 3 missing OCR controls: %q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestPanelSpotlightDynamicHeight(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	var heights []int
	h.a.setPanelHeight = func(px int) { heights = append(heights, px) }
	tt := h.tt
	a := h.a
	p := a.panel

	t.Logf("idle measure=%+v height=%d", *p.measure, a.lastPanelHeight)
	idleH := a.lastPanelHeight
	if idleH < panelHeightCompact || idleH > 190 {
		t.Fatalf("initial idle height = %d, want compact [%d, 190]", idleH, panelHeightCompact)
	}
	for _, want := range []string{"喵译就绪", "Tab", "↵", "Esc"} {
		if !tt.HasText(want) {
			t.Fatalf("compact idle footer missing %q in %q", want, tt.Texts())
		}
	}

	// Switching to empty Rewrite adds only the style-chips bar height, staying compact.
	tt.Key(ui.Cmd, ui.Key2)
	tt.HoldModifiers(0)
	tt.Frame()
	t.Logf("rewrite idle measure=%+v height=%d", *p.measure, a.lastPanelHeight)
	if a.lastPanelHeight <= idleH || a.lastPanelHeight >= 240 {
		t.Fatalf("empty rewrite height = %d, want > %d and < 240", a.lastPanelHeight, idleH)
	}

	// Switching to Pipeline Library expands to full panelHeight (500).
	tt.Key(ui.Cmd, ui.Key4)
	tt.HoldModifiers(0)
	tt.Frame()
	if a.lastPanelHeight != panelHeight {
		t.Fatalf("flow library height = %d, want %d", a.lastPanelHeight, panelHeight)
	}

	// Switching back to empty Translate shrinks back to compact idle height.
	tt.Key(ui.Cmd, ui.Key1)
	tt.HoldModifiers(0)
	tt.Frame()
	if a.lastPanelHeight != idleH {
		t.Fatalf("back to empty translate height = %d, want %d", a.lastPanelHeight, idleH)
	}

	// Running a short 1-line translation hugs its content instead of jumping straight to 500px.
	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		onDelta("你好世界")
		return nil
	}
	p.input.Set("Hello world")
	a.run()
	h.idle()
	t.Logf("short result measure=%+v height=%d", *p.measure, a.lastPanelHeight)
	if !tt.HasText("你好世界") {
		t.Fatalf("missing translated text in %q", tt.Texts())
	}
	if a.lastPanelHeight <= idleH || a.lastPanelHeight >= 310 {
		t.Fatalf("short working result height = %d, want > %d and < 310 (not jumping to %d)", a.lastPanelHeight, idleH, panelHeight)
	}

	// Clearing input back to empty (no cached output for empty key) shrinks back to compact idle height.
	p.input.Set("")
	tt.Frame()
	if a.lastPanelHeight != idleH {
		t.Fatalf("cleared input height = %d, want %d (transitions=%v)", a.lastPanelHeight, idleH, heights)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes: %q", w)
	}
}

func TestPanelProgressiveHeightStreaming(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	tt := h.tt
	a := h.a
	p := a.panel

	stepCh := make(chan string)
	ackCh := make(chan struct{})
	doneCh := make(chan struct{})
	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		defer close(doneCh)
		for chunk := range stepCh {
			onDelta(chunk)
			ackCh <- struct{}{}
		}
		return nil
	}
	sendChunk := func(s string) int {
		stepCh <- s
		<-ackCh
		tt.Frame()
		tt.Frame()
		return a.lastPanelHeight
	}

	p.input.Set("Long paragraph source text")
	a.run()
	tt.Frame()
	tt.Frame()
	hStart := a.lastPanelHeight
	if hStart >= 300 {
		t.Fatalf("initial streaming height = %d, expected compact (< 300)", hStart)
	}

	// 1 line
	h1 := sendChunk("第一行译文。")
	// 4 lines
	h4 := sendChunk("\n第二行译文内容。\n第三行译文内容。\n第四行译文内容。")
	// 10 lines
	h10 := sendChunk("\n第5行\n第6行\n第7行\n第8行\n第9行\n第10行")
	// 30 lines -> must cap at panelHeight (500)
	_ = sendChunk(strings.Repeat("\n补充长译文段落内容以触发滚动区域上限。", 20))
	close(stepCh)
	<-doneCh
	h.idle()
	hLong := a.lastPanelHeight

	t.Logf("streaming heights: start=%d h1=%d h4=%d h10=%d hLong=%d", hStart, h1, h4, h10, hLong)
	if hStart > h1 {
		t.Fatalf("TTFT height shrank on first token: hStart=%d > h1=%d", hStart, h1)
	}
	if !(h1 < h4 && h4 < h10 && h10 <= panelHeight) {
		t.Fatalf("expected monotonic progressive growth: h1=%d h4=%d h10=%d (max=%d)", h1, h4, h10, panelHeight)
	}
	if hLong != panelHeight {
		t.Fatalf("long streaming result height = %d, want capped %d", hLong, panelHeight)
	}

	// Holding Cmd/Alt at uncapped heights (< 500) must not jitter panel height.
	p.input.Set("short uncapped")
	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		onDelta("简短单行结果")
		return nil
	}
	a.run()
	h.idle()
	uncappedH := a.lastPanelHeight
	if uncappedH >= panelHeight {
		t.Fatalf("expected uncapped short result height < %d, got %d", panelHeight, uncappedH)
	}
	for _, mod := range []ui.Modifiers{ui.Cmd, ui.Alt} {
		tt.HoldModifiers(mod)
		tt.Frame()
		if a.lastPanelHeight != uncappedH {
			t.Fatalf("holding mod %v at uncapped height changed panel height: %d -> %d", mod, uncappedH, a.lastPanelHeight)
		}
		tt.HoldModifiers(0)
		tt.Frame()
		if a.lastPanelHeight != uncappedH {
			t.Fatalf("releasing mod %v at uncapped height changed panel height: %d -> %d", mod, uncappedH, a.lastPanelHeight)
		}
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes: %q", w)
	}
}

func TestPanelProgressiveHeightParallelBranches(t *testing.T) {
	cfg := testConfig()
	parallelFlow := core.Flow{
		ID:    "custom.parallel_height_test",
		Name:  "双路对比",
		Input: core.MediaText,
		Stages: []core.FlowStage{{
			Steps: []core.FlowStep{
				{ID: "b1", Name: "译文A", Block: "translate", Config: map[string]any{"target_lang": "简体中文"}},
				{ID: "b2", Name: "译文B", Block: "translate", Config: map[string]any{"target_lang": "English"}},
			},
		}},
	}
	triFlow := core.Flow{
		ID:    "custom.tri_height_test",
		Name:  "三路对比",
		Input: core.MediaText,
		Stages: []core.FlowStage{{
			Steps: []core.FlowStep{
				{ID: "t1", Name: "非常长的分支名称一号", Block: "translate", Config: map[string]any{"target_lang": "简体中文"}},
				{ID: "t2", Name: "非常长的分支名称二号", Block: "translate", Config: map[string]any{"target_lang": "English"}},
				{ID: "t3", Name: "非常长的分支名称三号", Block: "translate", Config: map[string]any{"target_lang": "日本語"}},
			},
		}},
	}
	cfg.Flows = append(cfg.Flows, parallelFlow, triFlow)
	h := newHarness(t, cfg, newSecrets("provider.openai", "sk"))
	tt := h.tt
	a := h.a
	p := a.panel

	// Short 1-line parallel branch outputs stay well below panelHeight (500).
	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		onDelta("简短结果")
		return nil
	}
	p.input.Set("short")
	a.useTemplate(parallelFlow.ID)
	h.idle()
	hShort := a.lastPanelHeight
	t.Logf("parallel short height=%d measure=%+v", hShort, *p.measure)
	if hShort >= 360 {
		t.Fatalf("parallel short branch height = %d, want < 360", hShort)
	}

	// Holding Alt on uncapped 2-branch split must not wrap branchBar or jitter height.
	tt.HoldModifiers(ui.Alt)
	tt.Frame()
	if a.lastPanelHeight != hShort {
		t.Fatalf("holding Alt on 2-branch split changed height: %d -> %d", hShort, a.lastPanelHeight)
	}
	tt.HoldModifiers(0)
	tt.Frame()

	// Toggling 2-branch layout to tabs (parallelLayout=1) stays compact for short text.
	p.parallelLayout.Set(1)
	tt.Frame()
	tt.Frame()
	if a.lastPanelHeight >= 360 {
		t.Fatalf("2-branch tabs short height = %d, want < 360", a.lastPanelHeight)
	}
	p.parallelLayout.Set(0)
	tt.Frame()

	// 3-branch flow (auto-tabs) with long branch names must not wrap or jitter on Alt hold.
	a.useTemplate(triFlow.ID)
	h.idle()
	hTri := a.lastPanelHeight
	if hTri >= 360 {
		t.Fatalf("3-branch short height = %d, want < 360", hTri)
	}
	tt.HoldModifiers(ui.Alt)
	tt.Frame()
	if a.lastPanelHeight != hTri {
		t.Fatalf("holding Alt on 3-branch flow changed height: %d -> %d", hTri, a.lastPanelHeight)
	}
	tt.HoldModifiers(0)
	tt.Frame()

	// Long 25-line parallel branch outputs cap at panelHeight (500).
	a.useTemplate(parallelFlow.ID)
	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		onDelta(strings.Repeat("这是一段较长的并行分支输出内容。\n", 25))
		return nil
	}
	p.input.Set("long parallel input")
	a.run()
	h.idle()
	hLong := a.lastPanelHeight
	t.Logf("parallel long height=%d", hLong)
	if hLong != panelHeight {
		t.Fatalf("parallel long branch height = %d, want %d", hLong, panelHeight)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes: %q", w)
	}
}

func TestPanelHistoryCloseNoCompactBounceAndNonStarvation(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	tt := h.tt
	a := h.a
	p := a.panel

	var transitions []int
	a.setPanelHeight = func(px int) {
		transitions = append(transitions, px)
		tt.Resize(float32(panelWidth), float32(px))
	}

	// Produce a short result containing 6 masked tokens so privacy drawer can expand.
	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		onDelta("已翻译结果：包含核心译文内容。")
		return nil
	}
	p.input.Set("Line1\nLine2\nLine3\nLine4\nLine5\nLine6")
	a.run()
	h.idle()
	shortH := a.lastPanelHeight
	if shortH <= panelHeightCompact || shortH >= 320 {
		t.Fatalf("short result height = %d, want (%d, 320)", shortH, panelHeightCompact)
	}

	// Open Quick History (500) then close back to short result: must NOT bounce through 148px.
	transitions = nil
	tt.Key(ui.Cmd, ui.KeyY)
	tt.HoldModifiers(0)
	tt.Frame()
	if a.lastPanelHeight != panelHeight {
		t.Fatalf("history open height = %d, want %d", a.lastPanelHeight, panelHeight)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	for _, px := range transitions {
		if px == panelHeightCompact {
			t.Fatalf("closing quick history bounced through panelHeightCompact (%d): transitions=%v", panelHeightCompact, transitions)
		}
	}
	if a.lastPanelHeight != shortH {
		t.Fatalf("after closing quick history height = %d, want %d (transitions=%v)", a.lastPanelHeight, shortH, transitions)
	}

	// Expanding 6-line sourceOpen + 6-item privacy drawer must NOT starve resultBox to 0px.
	items := make([]core.PrivacyMaskItem, 6)
	for i := range items {
		items[i] = core.PrivacyMaskItem{
			Kind:        "email",
			Original:    "user@example.com",
			Preview:     "u***@example.com",
			Placeholder: "[EMAIL_1]",
			CanAllow:    true,
		}
	}
	p.updateOutput(p.keyPeek(), func(o output) output {
		o.maskedItems = items
		o.maskedCount = len(items)
		return o
	})
	tt.Frame()
	withBadgeH := a.lastPanelHeight
	p.sourceOpen.Set(true)
	p.privacyDrawerOpen.Set(true)
	tt.Frame()
	tt.Frame()
	if a.lastPanelHeight <= withBadgeH {
		t.Fatalf("expanding sourceOpen + privacyDrawerOpen did not grow panel: expanded=%d, withBadge=%d", a.lastPanelHeight, withBadgeH)
	}
	if !tt.HasText("已翻译结果：包含核心译文内容。") {
		t.Fatalf("result text missing when sourceOpen + privacyDrawerOpen are both open")
	}
	// Collapsing sourceOpen and privacyDrawerOpen shrinks smoothly back down.
	p.privacyDrawerOpen.Set(false)
	p.sourceOpen.Set(false)
	tt.Frame()
	tt.Frame()
	if a.lastPanelHeight != withBadgeH {
		t.Fatalf("after collapsing sourceOpen + privacyDrawer height = %d, want %d", a.lastPanelHeight, withBadgeH)
	}

	// Live vibrancy + ReduceTransparency toggling on mounted panelView stays clean.
	tt.SetVibrancy(true)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.SetPreferences(ui.Preferences{ReduceTransparency: false})
	tt.SetVibrancy(false)

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes: %q", w)
	}
}

func TestPanelGlassStyleAndThemeSource(t *testing.T) {
	if got := themeSourceFor(0); got != mygo.ThemeLight {
		t.Fatalf("themeSourceFor(0) = %q, want %q", got, mygo.ThemeLight)
	}
	if got := themeSourceFor(1); got != mygo.ThemeDark {
		t.Fatalf("themeSourceFor(1) = %q, want %q", got, mygo.ThemeDark)
	}
	if got := themeSourceFor(2); got != mygo.ThemeSystem {
		t.Fatalf("themeSourceFor(2) = %q, want %q", got, mygo.ThemeSystem)
	}

	// Non-vibrant or ReduceTransparency must return empty attr (solid theme background).
	if got := panelGlassRootStyle(false, false, false); got != (s.Attr{}) {
		t.Fatalf("non-vibrant root style = %+v, want empty", got)
	}
	if got := panelGlassRootStyle(true, true, true); got != (s.Attr{}) {
		t.Fatalf("reduceTransparency root style = %+v, want empty", got)
	}
	// Native Liquid Glass leaves root transparent so NSGlassEffectView + VibrancyTint shines through.
	if got := panelGlassRootStyle(true, false, true); got != s.Background(s.Transparent) {
		t.Fatalf("native glass root style = %+v, want transparent", got)
	}
	// Pre-macOS 26 NSVisualEffectView applies translucent wash + 16px rim;
	// Windows 11 Desktop Acrylic applies a calibrated warm wash + 8 DIP radius
	// without a duplicate inner border.
	darwinNonNative := panelGlassRootStyleForOS("darwin", true, false, false)
	winAcrylic := panelGlassRootStyleForOS("windows", true, false, false)
	if darwinNonNative == (s.Attr{}) || darwinNonNative == s.Background(s.Transparent) {
		t.Fatalf("darwin non-native vibrant root style = %+v, want translucent wash + rim", darwinNonNative)
	}
	if winAcrylic == (s.Attr{}) || winAcrylic == s.Background(s.Transparent) || winAcrylic == darwinNonNative {
		t.Fatalf("windows acrylic root style = %+v, want calibrated 8 DIP wash without duplicate rim (darwin=%+v)", winAcrylic, darwinNonNative)
	}
	if got := panelGlassSurfaceAlphaForOS("windows"); got != 0.38 {
		t.Fatalf("panelGlassSurfaceAlphaForOS(windows) = %v, want 0.38", got)
	}
	if got := panelGlassSurfaceAlphaForOS("darwin"); got != 0.48 {
		t.Fatalf("panelGlassSurfaceAlphaForOS(darwin) = %v, want 0.48", got)
	}
	if got := panelGlassBorderAlphaForOS("windows"); got != 0.58 {
		t.Fatalf("panelGlassBorderAlphaForOS(windows) = %v, want 0.58", got)
	}
	if got := panelGlassBorderAlphaForOS("darwin"); got != 0.68 {
		t.Fatalf("panelGlassBorderAlphaForOS(darwin) = %v, want 0.68", got)
	}

	// Clear Liquid Glass must apply a protective contrast veil over nativeGlass so
	// text remains WCAG AA legible even over pure #000000 black (Light Mode) or
	// pure #FFFFFF white (Dark Mode) across all 6 built-in themes.
	for _, frost := range []string{core.GlassFrostClear, core.GlassFrostBalanced, core.GlassFrostDense} {
		got := panelGlassRootStyleForMaterial("darwin", true, false, true, core.GlassMaterialClear, frost)
		if got == s.Background(s.Transparent) || got == (s.Attr{}) {
			t.Fatalf("Clear Liquid Glass (%s) must not leave root fully transparent: %+v", frost, got)
		}
		la, da := clearGlassRootVeilAlphas(frost)
		for _, bt := range core.BuiltinThemes() {
			// Worst-case floor (balanced/dense) even assuming 0% scatter from NSGlassEffectViewStyleClear,
			// and with a conservative 35% contribution from panelVibrancyTintFor on all frost levels.
			effLight := 1 - (1-0.35)*(1-float64(la))
			effDark := 1 - (1-0.35)*(1-float64(da))
			overBlack := core.MixHex("#000000", bt.Light.Background, effLight)
			if r := core.ContrastRatio(bt.Light.Text, overBlack); r < 4.5 {
				t.Errorf("Clear Liquid Glass %s/%s over #000000 contrast %.2f < 4.5 (%s on %s)", bt.ID, frost, r, bt.Light.Text, overBlack)
			}
			overWhite := core.MixHex("#FFFFFF", bt.Dark.Background, effDark)
			if r := core.ContrastRatio(bt.Dark.Text, overWhite); r < 4.5 {
				t.Errorf("Clear Liquid Glass %s/%s over #FFFFFF contrast %.2f < 4.5 (%s on %s)", bt.ID, frost, r, bt.Dark.Text, overWhite)
			}
		}
	}

	// Verify NewWithConfig repairs stale scene provider IDs (P2-1).
	staleCfg := core.DefaultConfig()
	staleCfg.Providers = []core.Provider{{ID: "custom", Kind: core.KindCustom, Name: "Unsloth", BaseURL: "http://127.0.0.1:8888/v1", Model: "ocr-1"}}
	staleCfg.TextProvider = "openai"
	staleCfg.OCRProvider = "openai"
	staleCfg.OCRModel = "stale-model"
	staleCfg.TemplateProvider = "missing"
	kStale, err := core.NewWithConfig(staleCfg, core.Options{Secrets: newSecrets(), DisableCatalog: true, DisableDiscovery: true})
	if err != nil {
		t.Fatal(err)
	}
	gotCfg := kStale.Snapshot().Config
	if gotCfg.TextProvider != "custom" || gotCfg.OCRProvider != "custom" || gotCfg.TemplateProvider != "custom" || gotCfg.OCRModel != "" {
		t.Fatalf("stale scene providers not repaired: text=%q ocr=%q(%q) tpl=%q", gotCfg.TextProvider, gotCfg.OCRProvider, gotCfg.OCRModel, gotCfg.TemplateProvider)
	}
}

func TestPanelFooterOCRShortcutReflectsBoundFlow(t *testing.T) {
	cfg := testConfig()
	cfg.OCRShortcut = "Alt+Shift+A"
	cfg.OCRShortcutFlowID = "builtin.email"
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	tt := h.tt
	tt.Frame()

	wantKey := keysText("Alt+Shift+A")
	if !tt.HasText(wantKey) || !tt.HasText("中英邮件改写") {
		t.Fatalf("expected footer to show %q + 中英邮件改写, got %q", wantKey, tt.Texts())
	}
	if slices.Contains(tt.Texts(), "截图") {
		t.Fatalf("footer should not hardcode 截图 when Shortcut 2 is bound to builtin.email: %q", tt.Texts())
	}

	// Clearing Shortcut 2 hides the keycap pair cleanly.
	if err := h.a.kernel.SetShortcuts(cfg.PanelShortcut, ""); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(wantKey) || tt.HasText("中英邮件改写") {
		t.Fatalf("cleared Shortcut 2 should not render in footer: %q", tt.Texts())
	}

	// Restore Shortcut 2 and remove pinned screenshot slot: panel-initiated
	// startCapture() must NOT falsely claim Shortcut 2 triggered ephemeral mode.
	if err := h.a.kernel.SetShortcuts(cfg.PanelShortcut, "Alt+Shift+A"); err != nil {
		t.Fatal(err)
	}
	if err := h.a.kernel.SetPanelSlots([]core.PanelSlot{
		{ID: "slot.translate", Name: "翻译", Kind: core.SlotKindFlow, FlowID: "builtin.translate", InputSource: core.SlotInputSource{Kind: core.InputShared}},
	}); err != nil {
		t.Fatal(err)
	}
	h.desk.capture = []byte("png")
	h.desk.ocr = "Captured from panel button"
	h.a.startCapture()
	h.settle(func() bool { return h.a.panel.input.Peek() != "" && !h.a.panel.busy.Peek() })
	tt.Frame()
	if h.a.panel.ephemeralKeys.Peek() != "" {
		t.Fatalf("panel-initiated capture should not carry Shortcut 2 key, got %q", h.a.panel.ephemeralKeys.Peek())
	}
	if tt.HasText("由快捷键 " + wantKey) {
		t.Fatalf("ephemeral strip falsely attributed panel capture to %q: %q", wantKey, tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestScrollOverflowStrength(t *testing.T) {
	if l, r := scrollOverflowStrength(0, 0); l != 0 || r != 0 {
		t.Fatalf("no overflow = (%v, %v), want (0, 0)", l, r)
	}
	if l, r := scrollOverflowStrength(0, 1); l != 0 || r != 0 {
		t.Fatalf("epsilon overflow = (%v, %v), want (0, 0)", l, r)
	}
	if l, r := scrollOverflowStrength(0, 4); l != 0 || r < 0.45 {
		t.Fatalf("small 4px clip = (%v, %v), want left=0 right>=0.45", l, r)
	}
	if l, r := scrollOverflowStrength(0, 80); l != 0 || r != 1 {
		t.Fatalf("start of overflow = (%v, %v), want (0, 1)", l, r)
	}
	if l, r := scrollOverflowStrength(40, 80); l <= 0 || r <= 0 {
		t.Fatalf("middle of overflow = (%v, %v), want both > 0", l, r)
	}
	if l, r := scrollOverflowStrength(80, 80); l != 1 || r != 0 {
		t.Fatalf("end of overflow = (%v, %v), want (1, 0)", l, r)
	}
}

func TestHeaderCompactControlsAndDefault4SlotsFit(t *testing.T) {
	cfg := testConfig()
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	tt := h.tt
	tt.Frame()
	tt.Frame()

	// Settings button is icon-only (<40 DIPs wide) while still accessible by label.
	settingsRect, ok := tt.Find("设置")
	if !ok {
		t.Fatalf("missing 设置 button")
	}
	if settingsRect.W >= 40 {
		t.Errorf("expected icon-only Settings button < 40 DIPs wide, got %.1f", settingsRect.W)
	}

	// Target language trigger shows compact code ("简中"), exposes full language
	// name as its accessibility Value, and opens full-name popup.
	accessValue := func(label string) string {
		if info, ok := tt.AccessNamed(label); ok {
			return info.Value
		}
		return ""
	}
	if !tt.HasText("简中") {
		t.Fatalf("expected compact target lang label 简中, got %q", tt.Texts())
	}
	if got := accessValue("目标语言"); got != "简体中文" {
		t.Errorf("initial 目标语言 accessibility value = %q, want 简体中文", got)
	}
	langRect, ok := tt.Find("目标语言")
	if !ok {
		t.Fatalf("missing 目标语言 picker")
	}
	if langRect.W >= 80 {
		t.Errorf("expected compact language picker < 80 DIPs wide, got %.1f", langRect.W)
	}
	if err := tt.Click("目标语言"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("English") || !tt.HasText("简体中文") {
		t.Fatalf("expected full language names in popup, got %q", tt.Texts())
	}
	if err := tt.Click("English"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.a.panel.target.Peek() != "English" || !tt.HasText("EN") {
		t.Fatalf("expected target=English with compact trigger EN, got target=%q texts=%q", h.a.panel.target.Peek(), tt.Texts())
	}
	if got := accessValue("目标语言"); got != "English" {
		t.Errorf("updated 目标语言 accessibility value = %q, want English", got)
	}

	// Without modifiers held, all 4 default slots fit cleanly on every OS.
	if maxX := h.a.panel.slotScroll.MaxX(); maxX > 1 {
		t.Errorf("expected 4 default slots to fit without modifiers, got maxX=%v", maxX)
	}

	// On macOS (short ⌘ badges), all 4 default slots still fit while holding Cmd.
	// On Linux/Windows (wider Ctrl+ badges), overflow is handled by edge shadows.
	tt.HoldModifiers(ui.Cmd)
	tt.Frame()
	tt.Frame()
	maxX := h.a.panel.slotScroll.MaxX()
	if ui.Cmd == ui.Super {
		if maxX > 1 {
			t.Errorf("expected 4 default slots to fit with Cmd held on macOS, got maxX=%v", maxX)
		}
	} else if maxX > 1 {
		if l, r := scrollOverflowStrength(0, maxX); l != 0 || r <= 0 {
			t.Errorf("expected right overflow shadow on non-macOS Ctrl hold (maxX=%v), got (%v, %v)", maxX, l, r)
		}
	}
	tt.HoldModifiers(0)
	tt.Frame()

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestHeaderSlotStripOverflowFeedback(t *testing.T) {
	cfg := testConfig()
	cfg.PanelSlots = []core.PanelSlot{
		{ID: "slot.1", Name: "快捷翻译", Kind: core.SlotKindFlow, FlowID: "builtin.translate", InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot.2", Name: "学术润色 Academic", Kind: core.SlotKindFlow, FlowID: "builtin.rewrite", InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot.3", Name: "截图识别 OCR", Kind: core.SlotKindFlow, FlowID: "builtin.ocr_translate", InputSource: core.SlotInputSource{Kind: core.InputScreenshot}, AllowOCRSwap: true},
		{ID: "slot.4", Name: "双语对照摘要 Summary", Kind: core.SlotKindFlow, FlowID: "builtin.parallel_summary", InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot.5", Name: "中英邮件改写 Email", Kind: core.SlotKindFlow, FlowID: "builtin.email", InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot.6", Name: "双语气改写 Dual", Kind: core.SlotKindFlow, FlowID: "builtin.dual_rewrite", InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot.7", Name: "要点提炼 Key Points", Kind: core.SlotKindFlow, FlowID: "builtin.points", InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot.8", Name: "流水线库 Library", Kind: core.SlotKindLibrary, InputSource: core.SlotInputSource{Kind: core.InputShared}},
	}
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	tt := h.tt
	tt.Frame()
	tt.Frame()

	sc := h.a.panel.slotScroll
	baseMaxX := sc.MaxX()
	if baseMaxX <= 1 {
		t.Fatalf("expected 8-slot header strip to overflow horizontally, got maxX=%v", baseMaxX)
	}
	if l, r := scrollOverflowStrength(sc.X(), baseMaxX); l != 0 || r <= 0 {
		t.Fatalf("initial overflow strength = (%v, %v), want left=0 right>0", l, r)
	}

	// Scroll to middle: both left and right shadows active.
	sc.ScrollTo(baseMaxX/2, 0)
	tt.Frame()
	tt.Frame()
	if l, r := scrollOverflowStrength(sc.X(), sc.MaxX()); l <= 0 || r <= 0 {
		t.Fatalf("mid-scroll strength (x=%v, maxX=%v) = (%v, %v), want both > 0", sc.X(), sc.MaxX(), l, r)
	}

	// Scroll to end: left shadow active, right shadow gone.
	sc.ScrollTo(baseMaxX, 0)
	tt.Frame()
	tt.Frame()
	if l, r := scrollOverflowStrength(sc.X(), sc.MaxX()); l <= 0 || r != 0 {
		t.Fatalf("end-scroll strength (x=%v, maxX=%v) = (%v, %v), want left>0 right=0", sc.X(), sc.MaxX(), l, r)
	}

	// Reset to 0 and verify vertical & diagonal wheel over the slot strip scroll horizontally.
	sc.ScrollTo(0, 0)
	tt.Frame()
	tt.Frame()
	r, ok := tt.Find("快捷翻译")
	if !ok {
		t.Fatalf("could not locate first slot capsule bounds")
	}
	pt := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.Scroll(pt, 0, 40)
	tt.Frame()
	tt.Frame()
	afterVert := sc.X()
	if afterVert <= 0 {
		t.Fatalf("expected vertical wheel over slot strip to scroll horizontally, got x=%v", afterVert)
	}
	tt.Scroll(pt, 5, 40)
	tt.Frame()
	tt.Frame()
	if sc.X() <= afterVert {
		t.Fatalf("expected vertical-dominant diagonal scroll to advance x: before=%v after=%v", afterVert, sc.X())
	}

	// Holding Cmd widens the header badges and increases maxX; releasing restores it.
	tt.HoldModifiers(ui.Cmd)
	tt.Frame()
	tt.Frame()
	cmdMaxX := sc.MaxX()
	if cmdMaxX <= baseMaxX {
		t.Fatalf("expected Cmd-held badges to increase maxX: base=%v cmd=%v", baseMaxX, cmdMaxX)
	}
	tt.HoldModifiers(0)
	tt.Frame()
	tt.Frame()
	if sc.MaxX() >= cmdMaxX {
		t.Fatalf("expected releasing Cmd to shrink maxX back: cmd=%v after=%v", cmdMaxX, sc.MaxX())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestPanelSilkRailMathAndPlacement(t *testing.T) {
	// 1. Ping-pong phase stays in [0, 1] and forward + reverse always sum to 1.0.
	samples := []time.Duration{
		0,
		350 * time.Millisecond,
		1300 * time.Millisecond,
		2600 * time.Millisecond,
		3900 * time.Millisecond,
		5200 * time.Millisecond,
		7150 * time.Millisecond,
	}
	for _, d := range samples {
		fwd := silkRailPhase(d, silkRailPeriod, false)
		rev := silkRailPhase(d, silkRailPeriod, true)
		if fwd < 0 || fwd > 1 || rev < 0 || rev > 1 {
			t.Fatalf("phase out of [0,1] at %v: fwd=%v rev=%v", d, fwd, rev)
		}
		if math.Abs(float64(fwd+rev-1)) > 1e-5 {
			t.Fatalf("opposing phases do not sum to 1 at %v: fwd=%v rev=%v", d, fwd, rev)
		}
	}

	// 2. Single-peak monotonic 5-stop gradient with exact non-squared alphas in Light and Dark modes.
	approxAlpha := func(got, want uint8) bool {
		diff := int(got) - int(want)
		return diff >= -1 && diff <= 1
	}
	for _, tc := range []struct {
		dark      bool
		scale     float32
		wantEdgeA uint8
		wantPeakA uint8
	}{
		{false, 1.0, 46, 235},
		{false, 0.72, 33, 169},
		{true, 1.0, 56, 245},
		{true, 0.72, 40, 176},
	} {
		stops := silkRailStops(tc.dark, tc.scale)
		if len(stops) != 5 {
			t.Fatalf("dark=%v stops len = %d, want 5", tc.dark, len(stops))
		}
		wantAt := []float32{0, 0.22, 0.50, 0.78, 1}
		for i, want := range wantAt {
			if stops[i].At != want {
				t.Fatalf("dark=%v stop[%d].At = %v, want %v", tc.dark, i, stops[i].At, want)
			}
		}
		if stops[0].Color.A != 0 || stops[4].Color.A != 0 {
			t.Fatalf("dark=%v end stops must be transparent: start=%d end=%d", tc.dark, stops[0].Color.A, stops[4].Color.A)
		}
		if stops[1].Color.A != stops[3].Color.A {
			t.Fatalf("dark=%v shoulders must be symmetric: %d vs %d", tc.dark, stops[1].Color.A, stops[3].Color.A)
		}
		if !approxAlpha(stops[1].Color.A, tc.wantEdgeA) || !approxAlpha(stops[2].Color.A, tc.wantPeakA) {
			t.Fatalf("dark=%v scale=%.2f alphas = (edge=%d, peak=%d), want (~%d, ~%d)",
				tc.dark, tc.scale, stops[1].Color.A, stops[2].Color.A, tc.wantEdgeA, tc.wantPeakA)
		}
	}

	// 3. Global top + localized opposing placement matrix (including background-busy slot isolation).
	cases := []struct {
		name           string
		globalBusy     bool
		localBusy      bool
		listShown      bool
		branchCount    int
		parallelLayout int
		want           panelRailPlacement
	}{
		{"idle", false, false, false, 0, 0, panelRailPlacement{}},
		{"busy_other_slot", true, false, false, 0, 0, panelRailPlacement{Top: true}},
		{"busy_other_slot_parallel", true, false, false, 2, 0, panelRailPlacement{Top: true}},
		{"busy_list", true, true, true, 0, 0, panelRailPlacement{Top: true}},
		{"single_stream_0", true, true, false, 0, 0, panelRailPlacement{Top: true, Footer: true}},
		{"single_stream_1", true, true, false, 1, 0, panelRailPlacement{Top: true, Footer: true}},
		{"parallel_2_split", true, true, false, 2, 0, panelRailPlacement{Top: true, SplitCards: true}},
		{"parallel_2_tabs", true, true, false, 2, 1, panelRailPlacement{Top: true, TabChips: true}},
		{"parallel_3_tabs", true, true, false, 3, 0, panelRailPlacement{Top: true, TabChips: true}},
	}
	for _, tc := range cases {
		got := computePanelRailPlacement(tc.globalBusy, tc.localBusy, tc.listShown, tc.branchCount, tc.parallelLayout)
		if got != tc.want {
			t.Fatalf("%s: placement = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Rect)
	copy(dst.Pix, src.Pix)
	return dst
}

func rectPixelsDiffer(a, b *image.RGBA, r image.Rectangle) bool {
	r = r.Intersect(a.Rect).Intersect(b.Rect)
	if r.Empty() {
		return false
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		offA := a.PixOffset(r.Min.X, y)
		offB := b.PixOffset(r.Min.X, y)
		rowLen := r.Dx() * 4
		for i := 0; i < rowLen; i++ {
			if a.Pix[offA+i] != b.Pix[offB+i] {
				return true
			}
		}
	}
	return false
}

// pacedAnimating advances the tester clock by 50ms and checks whether any
// paced 60fps animation frames (AnimationFrameRate(60)) painted.
func pacedAnimating(tt *ui.Tester) bool {
	before := tt.Stats().Frames
	tt.Advance(50 * time.Millisecond)
	return tt.Stats().Frames > before || tt.FrameRequested()
}

func TestPanelBreathingMotionLifecycle(t *testing.T) {
	cfg := testConfig()
	cfg.Theme = 0 // Light Mode: explicitly exercises P1-1 contrast on active split card
	parallel2 := core.Flow{
		ID:    "custom.motion_p2",
		Name:  "双路动效",
		Input: core.MediaText,
		Stages: []core.FlowStage{{
			Steps: []core.FlowStep{
				{ID: "b1", Name: "直译", Block: "translate", Config: map[string]any{"target_lang": "简体中文"}},
				{ID: "b2", Name: "意译", Block: "translate", Config: map[string]any{"target_lang": "English"}},
			},
		}},
	}
	parallel3 := core.Flow{
		ID:    "custom.motion_p3",
		Name:  "三路动效",
		Input: core.MediaText,
		Stages: []core.FlowStage{{
			Steps: []core.FlowStep{
				{ID: "t1", Name: "直译", Block: "translate", Config: map[string]any{"target_lang": "简体中文"}},
				{ID: "t2", Name: "意译", Block: "translate", Config: map[string]any{"target_lang": "English"}},
				{ID: "t3", Name: "润色", Block: "translate", Config: map[string]any{"target_lang": "日本語"}},
			},
		}},
	}
	cfg.Flows = append(cfg.Flows, parallel2, parallel3)
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	tt := h.tt
	a := h.a
	p := a.panel

	// Idle on mount: zero animation frames painted over 200ms.
	tt.Frame()
	beforeIdle := tt.Stats().Frames
	tt.Advance(200 * time.Millisecond)
	if tt.Stats().Frames != beforeIdle || tt.FrameRequested() {
		t.Fatalf("panel should not animate while idle (frames %d -> %d)", beforeIdle, tt.Stats().Frames)
	}

	// Single-stream TTFT -> streaming -> dial switch isolation -> ReduceMotion -> Quick History -> done.
	chunkCh := make(chan string)
	ackCh := make(chan struct{})
	doneCh := make(chan struct{})
	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		defer close(doneCh)
		for c := range chunkCh {
			onDelta(c)
			ackCh <- struct{}{}
		}
		return nil
	}

	p.input.Set("Calm streaming motion test")
	a.run()
	tt.Frame()
	tt.Frame()
	if !pacedAnimating(tt) {
		t.Fatalf("panel should animate during TTFT")
	}
	if !tt.HasText(locales.PanelStatusGenerating()) {
		t.Fatalf("shimmering status text should remain accessible: %q", tt.Texts())
	}

	// Stream RTL + trailing newline + long ellipsized status text to verify P2-1 & P2-3 paths.
	p.status.Set("这是一个非常非常非常长会被单行截断省略的步骤运行状态名称用于测试流光归一化…")
	chunkCh <- "مرحبا بالعالم\n"
	<-ackCh
	tt.Frame()
	tt.Frame()
	if !pacedAnimating(tt) {
		t.Fatalf("panel should animate during RTL streaming")
	}

	// P1-3: Switching TargetLang dial while busy must NOT leak local busy/skeleton/status onto unrun dial.
	p.target.Set("日本語")
	tt.Frame()
	tt.Frame()
	if p.hereBusy.Peek() {
		t.Fatalf("switching to unrun dial while busy must set hereBusy=false")
	}
	// Global top rail still animates while background key runs.
	if !pacedAnimating(tt) {
		t.Fatalf("global top rail should continue animating while another dial runs in background")
	}
	p.target.Set("简体中文")
	tt.Frame()
	tt.Frame()
	if !p.hereBusy.Peek() {
		t.Fatalf("returning to active running dial must restore hereBusy=true")
	}

	// ReduceMotion freezes all animations cleanly (0 frames over 200ms).
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	beforeRM := tt.Stats().Frames
	tt.Advance(200 * time.Millisecond)
	if tt.Stats().Frames != beforeRM || tt.FrameRequested() {
		t.Fatalf("panel must stop animating when ReduceMotion is enabled (frames %d -> %d)", beforeRM, tt.Stats().Frames)
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: false})
	tt.Frame()
	tt.Frame()
	if !pacedAnimating(tt) {
		t.Fatalf("panel should resume animating when ReduceMotion is disabled")
	}

	// Quick History (⌘Y) open while busy and finishing cleanly.
	tt.Key(ui.Cmd, ui.KeyY)
	tt.HoldModifiers(0)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	close(chunkCh)
	<-doneCh
	h.idle()
	tt.Frame()
	tt.Frame()
	beforeDone := tt.Stats().Frames
	tt.Advance(200 * time.Millisecond)
	if tt.Stats().Frames != beforeDone || tt.FrameRequested() {
		t.Fatalf("panel must stop animating once stream finishes even with Quick History open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()

	// Parallel 2-branch split (Light Mode): branch 1 finishes ("done") while branch 2 stays "running".
	// Deterministic sync + active branch = running branch (exercises P1-1 border overlap fix!).
	var mu sync.Mutex
	calls := 0
	releaseB2 := make(chan struct{})
	startedB2 := make(chan struct{})
	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			onDelta("分支一已完成内容。")
			return nil
		}
		onDelta("分支二正在流式生成")
		close(startedB2)
		<-releaseB2
		return nil
	}
	a.useTemplate(parallel2.ID)
	<-startedB2
	// Settle deterministically until one branch is "done" and the other is "running".
	var doneIdx, runningIdx = -1, -1
	h.settle(func() bool {
		o := p.outputs.Peek()[p.keyPeek()]
		if len(o.branches) != 2 {
			return false
		}
		doneIdx, runningIdx = -1, -1
		for i, b := range o.branches {
			if b.status == "done" {
				doneIdx = i
			} else if b.status == "running" {
				runningIdx = i
			}
		}
		return doneIdx >= 0 && runningIdx >= 0
	})
	// Select the running branch so it uses branchCardOn (2px opaque Accent border in Light Mode).
	p.activeBranch.Set(runningIdx)
	tt.Frame()
	tt.Frame()
	if !pacedAnimating(tt) {
		t.Fatalf("panel should animate while parallel 2-branch split has a running branch")
	}
	img1 := cloneRGBA(tt.Image())
	tt.Advance(250 * time.Millisecond)
	img2 := cloneRGBA(tt.Image())
	b := img1.Bounds()
	// 1) Top silk rail strip (y: 0..3) MUST animate.
	if !rectPixelsDiffer(img1, img2, image.Rect(b.Min.X+20, b.Min.Y, b.Max.X-20, b.Min.Y+3)) {
		t.Fatalf("expected global top silk rail pixels to animate during 2-branch split")
	}
	// 2) Active running split card bottom strip (inset inside 2px accent border) MUST animate in Light Mode.
	halfX := (b.Min.X + b.Max.X) / 2
	runCardX0, runCardX1 := b.Min.X+24, halfX-16
	doneCardX0, doneCardX1 := halfX+16, b.Max.X-24
	if runningIdx == 1 {
		runCardX0, runCardX1 = halfX+16, b.Max.X-24
		doneCardX0, doneCardX1 = b.Min.X+24, halfX-16
	}
	// Footer is 42-45px tall at bottom; split cards end ~58px above panel bottom (12px splitRow pad + 1px divider + ~44px footer).
	cardBottomBand := image.Rect(runCardX0, b.Max.Y-85, runCardX1, b.Max.Y-50)
	if !rectPixelsDiffer(img1, img2, cardBottomBand) {
		t.Fatalf("expected active running split card bottom silk rail pixels to animate in Light Mode (P1-1)")
	}
	// 3) Finished sibling card bottom & body MUST remain 100% static.
	doneCardBand := image.Rect(doneCardX0, b.Max.Y-110, doneCardX1, b.Max.Y-50)
	if rectPixelsDiffer(img1, img2, doneCardBand) {
		t.Fatalf("finished sibling split card should remain completely static")
	}
	// 4) Panel bottom footer divider strip MUST remain static in parallel mode (no footer rail).
	footerDividerBand := image.Rect(b.Min.X+20, b.Max.Y-48, b.Max.X-20, b.Max.Y-43)
	if rectPixelsDiffer(img1, img2, footerDividerBand) {
		t.Fatalf("footer divider must not animate during parallel 2-branch split")
	}

	close(releaseB2)
	h.idle()
	tt.Frame()
	tt.Frame()
	beforeP2Done := tt.Stats().Frames
	tt.Advance(200 * time.Millisecond)
	if tt.Stats().Frames != beforeP2Done || tt.FrameRequested() {
		t.Fatalf("panel must stop animating after parallel 2-branch split finishes")
	}

	// Parallel 3-branch tabs: all 3 running -> chip rails animate, footer stays static;
	// Esc cancel clears leftover "running" statuses (P1-3).
	var startWG sync.WaitGroup
	startWG.Add(3)
	releaseAll3 := make(chan struct{})
	h.stream = func(ctx context.Context, _ core.ChatRequest, onDelta func(string)) error {
		onDelta("并行分支内容")
		startWG.Done()
		select {
		case <-releaseAll3:
		case <-ctx.Done():
			return ctx.Err()
		}
		return nil
	}
	a.useTemplate(parallel3.ID)
	startWG.Wait()
	tt.Frame()
	tt.Frame()
	if !pacedAnimating(tt) {
		t.Fatalf("panel should animate while parallel 3-branch tabs are running")
	}
	img3a := cloneRGBA(tt.Image())
	tt.Advance(250 * time.Millisecond)
	img3b := cloneRGBA(tt.Image())
	b3 := img3a.Bounds()
	footerDivider3 := image.Rect(b3.Min.X+20, b3.Max.Y-48, b3.Max.X-20, b3.Max.Y-43)
	if rectPixelsDiffer(img3a, img3b, footerDivider3) {
		t.Fatalf("footer divider must not animate during parallel 3-branch tabs")
	}

	// Cancel via Esc while running and verify all leftover "running" statuses are cleared.
	tt.Key(0, ui.KeyEscape)
	h.idle()
	close(releaseAll3)
	tt.Frame()
	tt.Frame()
	for _, br := range p.outputs.Peek()[p.keyPeek()].branches {
		if br.status == "running" {
			t.Fatalf("canceled parallel branch retained stale running status: %+v", br)
		}
	}
	beforeP3Done := tt.Stats().Frames
	tt.Advance(200 * time.Millisecond)
	if tt.Stats().Frames != beforeP3Done || tt.FrameRequested() {
		t.Fatalf("panel must stop animating after parallel 3-branch cancel")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes: %q", w)
	}
}

func TestSettingsDedicatedOCRSceneAndProtocol(t *testing.T) {
	cfg := testConfig()
	cfg.Providers = append(cfg.Providers,
		provider{
			ID:        "mistral",
			Name:      "Mistral",
			Kind:      kindCustom,
			CatalogID: "mistral",
			BaseURL:   "https://api.mistral.ai/v1",
			Model:     "mistral-small-latest",
		},
		provider{
			ID:      "ollama",
			Name:    "Ollama",
			Kind:    kindOllama,
			BaseURL: "http://127.0.0.1:11434/v1",
			Model:   "qwen3:8b",
		},
	)
	cfg.OCRProvider = "ollama"
	cfg.OCRModel = "glm-ocr:latest"

	h, tt := settingsHarness(t, cfg, newSecrets("provider.openai", "sk-test", "provider.mistral", "msk-test"))
	st := h.a.settings
	st.providerModels.Update(func(m map[string][]modelOption) map[string][]modelOption {
		cp := make(map[string][]modelOption, len(m)+1)
		for k, v := range m {
			cp[k] = v
		}
		cp["ollama"] = []modelOption{
			{ID: "qwen3:8b", Label: "qwen3:8b"},
			{ID: "llava:7b", Label: "llava:7b", Images: true},
			{ID: "glm-ocr:latest", Label: "glm-ocr:latest", Images: true, OCR: true},
		}
		return cp
	})

	if err := tt.Click("服务商与模型"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()

	// 1. OCR scene model list sorts dedicated OCR models first, then vision, then general.
	// Also verifies P2-7: fetched Vision metadata is preserved even when it matches provider's default model.
	ollamaOCR := st.knownModelsForScene("ollama", "ocr", false)
	if len(ollamaOCR) < 3 || ollamaOCR[0].ID != "glm-ocr:latest" || !ollamaOCR[0].OCR {
		t.Fatalf("expected dedicated OCR model first for ollama ocr scene, got %+v", ollamaOCR)
	}
	if ollamaOCR[1].ID != "llava:7b" || !ollamaOCR[1].Images {
		t.Fatalf("expected vision model second with Images=true, got %+v", ollamaOCR)
	}
	// Mistral OCR scene includes curated mistral-ocr-latest even before fetching /models.
	mistralOCR := st.knownModelsForScene("mistral", "ocr", false)
	if !slices.ContainsFunc(mistralOCR, func(o modelOption) bool { return o.ID == "mistral-ocr-latest" && o.OCR }) {
		t.Fatalf("expected curated mistral-ocr-latest in mistral ocr scene, got %+v", mistralOCR)
	}

	// 2. Live auto-matched caption shows dedicated OCR + local offline notice for Ollama glm-ocr.
	if !tt.HasText("当前自动匹配：专用 OCR（glm-ocr）· /chat/completions · 本机离线（图片不离机）") {
		t.Fatalf("missing auto-matched local dedicated OCR caption: %q", tt.Texts())
	}

	// 3. Updating OCR protocol persists cleanly, switches caption to manual prefix (P2-8),
	// and survives live UI locale switching without clobbering cfg.OCRProtocol (P2-6).
	if err := h.a.kernel.SetOCRProtocol(string(core.OCRProtocolMistral)); err != nil {
		t.Fatal(err)
	}
	st.sync(h.a, h.a.kernel.Snapshot())
	tt.Frame()
	if got := h.a.config().OCRProtocol; got != string(core.OCRProtocolMistral) {
		t.Fatalf("OCRProtocol = %q, want mistral", got)
	}
	if !tt.HasText("手动指定协议：专用 OCR（glm-ocr）· /v1/ocr · 本机离线（图片不离机）") {
		t.Fatalf("caption did not reflect manual overridden OCR protocol: %q", tt.Texts())
	}
	tt.SetLocale("en")
	tt.Frame()
	if got := h.a.config().OCRProtocol; got != string(core.OCRProtocolMistral) {
		t.Fatalf("locale switch to en clobbered OCRProtocol: got %q, want mistral", got)
	}
	if !tt.HasText("Manual protocol: dedicated OCR (glm-ocr) · /v1/ocr · Local offline (image stays on device)") {
		t.Fatalf("english manual OCR caption missing: %q", tt.Texts())
	}
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if got := h.a.config().OCRProtocol; got != string(core.OCRProtocolMistral) {
		t.Fatalf("locale switch back to zh-Hans clobbered OCRProtocol: got %q, want mistral", got)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestSettingsLocalOCROneClickAndDeepSeekProtocol(t *testing.T) {
	cfg := testConfig()
	cfg.OCREngine = ocrSystem
	cfg.OCRProtocol = string(core.OCRProtocolDeepSeek)
	cfg.Providers = append(cfg.Providers,
		provider{
			ID:      "deepseek",
			Name:    "DeepSeek",
			Kind:    kindDeepseek,
			BaseURL: "https://api.deepseek.com/v1",
			Model:   "deepseek-chat",
		},
		provider{
			ID:      "qwen",
			Name:    "通义千问",
			Kind:    kindQwen,
			BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1",
			Model:   "qwen3.8-flash",
		},
	)
	cfg.TextProvider = "openai"
	cfg.OCRProvider = "deepseek"

	h, tt := settingsHarness(t, cfg, newSecrets(
		"provider.openai", "sk-openai",
		"provider.deepseek", "sk-ds",
		"provider.qwen", "sk-qwen",
	))
	st := h.a.settings

	if err := tt.Click("服务商与模型"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()

	// 1. DeepSeek & Qwen curated OCR models appear at top of OCR scene picker.
	dsOCR := st.knownModelsForScene("deepseek", "ocr", false)
	if len(dsOCR) == 0 || dsOCR[0].ID != "deepseek-ocr" || !dsOCR[0].OCR {
		t.Fatalf("expected deepseek-ocr first for DeepSeek OCR scene, got %+v", dsOCR)
	}
	qwenOCR := st.knownModelsForScene("qwen", "ocr", false)
	if len(qwenOCR) == 0 || qwenOCR[0].ID != "qwen3.5-ocr" || !qwenOCR[0].OCR {
		t.Fatalf("expected qwen3.5-ocr first for Qwen OCR scene, got %+v", qwenOCR)
	}

	// 2. DeepSeek OCR protocol renders /v1/tools/ocr and survives locale switching.
	if !tt.HasText("手动指定协议：通用多模态视觉模型 · /v1/tools/ocr") {
		t.Fatalf("expected /v1/tools/ocr caption, got %q", tt.Texts())
	}
	tt.SetLocale("en")
	tt.Frame()
	if got := h.a.config().OCRProtocol; got != string(core.OCRProtocolDeepSeek) {
		t.Fatalf("locale switch to en clobbered deepseek OCRProtocol: got %q", got)
	}
	if !tt.HasText("Manual protocol: multimodal vision model · /v1/tools/ocr") {
		t.Fatalf("expected english /v1/tools/ocr caption, got %q", tt.Texts())
	}
	tt.SetLocale("zh-Hans")
	tt.Frame()

	// 3. Simulated local Ollama discovery with glm-ocr:latest shows 1-click local OCR banner.
	st.localGateways.Set([]localGateway{{
		Kind:      kindOllama,
		ID:        kindOllama,
		CatalogID: "ollama",
		Name:      "Ollama",
		BaseURL:   "http://127.0.0.1:11434/v1",
		Models: []modelOption{
			{ID: "qwen3:8b", Label: "qwen3:8b"},
			{ID: "glm-ocr:latest", Label: "glm-ocr:latest", Images: true, OCR: true},
		},
	}})
	tt.Frame()
	if !tt.HasText("检测到本机 Ollama 已安装专用 OCR：glm-ocr:latest") {
		t.Fatalf("missing 1-click local OCR banner: %q", tt.Texts())
	}
	if !tt.HasText("2 个可用模型（含本地 OCR）· 免填 API Key") {
		t.Fatalf("missing local gateway OCR meta text: %q", tt.Texts())
	}

	// Clicking "设为截图识别" saves Ollama, keeps TextProvider=openai, switches OCR scene & engine, resets cloud protocol, hides banner.
	if err := tt.Click("设为截图识别"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	after := h.a.config()
	if after.TextProvider != "openai" {
		t.Fatalf("applyLocalOCR altered TextProvider = %q, want openai", after.TextProvider)
	}
	if after.OCRModel != "glm-ocr:latest" {
		t.Fatalf("OCRModel = %q, want glm-ocr:latest", after.OCRModel)
	}
	ocrProv, ok := after.ProviderExact(after.OCRProvider)
	if !ok || ocrProv.Kind != kindOllama {
		t.Fatalf("OCRProvider = %q (%+v), want saved Ollama provider", after.OCRProvider, ocrProv)
	}
	if after.OCRProtocol != string(core.OCRProtocolAuto) {
		t.Fatalf("OCRProtocol = %q, want auto after switching from cloud-only deepseek protocol", after.OCRProtocol)
	}
	if after.OCREngine != ocrAI {
		t.Fatalf("OCREngine = %q, want ai", after.OCREngine)
	}
	if tt.HasText("设为截图识别") {
		t.Fatalf("local OCR banner should hide once local dedicated OCR is active")
	}

	// Switching OCREngine back to system makes the 1-click banner reappear so 1 click re-enables AI OCR (P1-2).
	if err := h.a.kernel.SetOCREngine(ocrSystem); err != nil {
		t.Fatal(err)
	}
	st.sync(h.a, h.a.kernel.Snapshot())
	tt.Frame()
	if !tt.HasText("设为截图识别") {
		t.Fatalf("local OCR banner should reappear when OCREngine is system")
	}
	if err := h.a.kernel.SetOCREngine(ocrAI); err != nil {
		t.Fatal(err)
	}
	st.sync(h.a, h.a.kernel.Snapshot())
	tt.Frame()

	// Remote LAN Ollama must never be matched as an on-device loopback endpoint (P1-1).
	if isSameLocalEndpoint(provider{Kind: kindOllama, BaseURL: "http://192.168.1.50:11434/v1"}, "http://127.0.0.1:11434/v1") {
		t.Fatalf("LAN Ollama must not match loopback endpoint")
	}

	// 4. Switching Ollama to only chat models shows quiet install hint and copy command works.
	st.localGateways.Set(nil)
	st.cacheProviderModels(ocrProv.ID, []modelOption{{ID: "qwen3:8b", Label: "qwen3:8b"}})
	if err := h.a.kernel.SetSceneAssignments(
		core.SceneTarget{ProviderID: after.TextProvider, Model: after.TextModel},
		core.SceneTarget{ProviderID: ocrProv.ID, Model: "qwen3:8b"},
		core.SceneTarget{ProviderID: after.TemplateProvider, Model: after.TemplateModel},
	); err != nil {
		t.Fatal(err)
	}
	st.sync(h.a, h.a.kernel.Snapshot())
	tt.Frame()
	if !tt.HasText("提示：运行 ollama pull glm-ocr（约 1.8 GB）即可启用高精度本机离线 OCR。") {
		t.Fatalf("missing ollama pull hint: %q", tt.Texts())
	}
	if err := tt.Click("复制命令"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := h.clip.ReadText(); got != "ollama pull glm-ocr" {
		t.Fatalf("clipboard = %q, want ollama pull glm-ocr", got)
	}

	// 5. Onboarding prioritizes chat models ahead of embedding and dedicated OCR models, and labels OCR models with OCR (P3-1).
	o := &onboarding{
		catalogID: ui.NewSignal(""),
		models: ui.NewSignalFunc([]modelOption{
			{ID: "bge-m3:latest", Label: "bge-m3:latest"},
			{ID: "nomic-embed-text:latest", Label: "nomic-embed-text:latest"},
			{ID: "deepseek-ocr:latest", Label: "deepseek-ocr:latest", Images: true, OCR: true},
			{ID: "glm-ocr:latest", Label: "glm-ocr:latest", Images: true, OCR: true},
			{ID: "qwen3:8b", Label: "qwen3:8b"},
			{ID: "llama3.2:3b", Label: "llama3.2:3b"},
		}, nil),
	}
	choices := h.a.onboardingModelChoices(o, kindOllama)
	if len(choices) != 3 || choices[0].id != "qwen3:8b" || choices[1].id != "llama3.2:3b" {
		t.Fatalf("onboardingModelChoices = %+v, want chat models before embed/OCR", choices)
	}
	if got := onboardingModelCaption("glm-ocr:latest", modelOption{ID: "glm-ocr:latest", Images: true, OCR: true}, true); got != locales.ProvidersTagOCR() {
		t.Fatalf("dedicated OCR model caption = %q, want %q", got, locales.ProvidersTagOCR())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestSettingsOCREngineBannerAndAutoSwitch(t *testing.T) {
	cfg := testConfig()
	cfg.OCREngine = ocrSystem
	cfg.Providers = append(cfg.Providers, provider{
		ID:      "unsloth",
		Name:    "unsloth",
		Kind:    kindCustom,
		BaseURL: "http://127.0.0.1:8888/v1",
		Model:   "PaddlePaddle/PaddleOCR-VL-1.8-GGUF",
	})
	cfg.TextProvider = "openai"
	cfg.OCRProvider = "openai"

	h, tt := settingsHarness(t, cfg, newSecrets(
		"provider.openai", "sk-openai",
		"provider.unsloth", "sk-unsloth",
	))
	st := h.a.settings

	if err := tt.Click("服务商与模型"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()

	// 1. When OCREngine is system, the inline warning banner and 1-click switch button are visible.
	if !tt.HasText("当前识别引擎为「系统识别（本机）」") || !tt.HasText("切换为 AI 识图") {
		t.Fatalf("missing system OCR warning banner: %q", tt.Texts())
	}
	tt.SetLocale("en")
	tt.Frame()
	if !tt.HasText("Recognition engine is set to System OCR") || !tt.HasText("Switch to AI Vision") {
		t.Fatalf("missing english system OCR warning banner: %q", tt.Texts())
	}
	tt.SetLocale("zh-Hans")
	tt.Frame()

	// 2. Modifying only the text scene model must NOT flip OCREngine away from system.
	st.sceneTextModel.Set("gpt-4.1-mini")
	h.a.saveSceneAssignments(st)
	tt.Frame()
	if got := h.a.config().OCREngine; got != ocrSystem {
		t.Fatalf("text scene edit unexpectedly changed OCREngine = %q, want system", got)
	}

	// 3. Clicking "切换为 AI 识图" switches OCREngine to ai and hides the warning banner.
	if err := tt.Click("切换为 AI 识图"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := h.a.config().OCREngine; got != ocrAI {
		t.Fatalf("after 1-click switch OCREngine = %q, want ai", got)
	}
	if tt.HasText("当前识别引擎为「系统识别（本机）」") {
		t.Fatalf("warning banner should hide after switching to AI Vision: %q", tt.Texts())
	}

	// 4. Switching OCREngine back to system makes the banner reappear; selecting a dedicated OCR
	// provider (unsloth + PaddleOCR-VL-1.8-GGUF) auto-switches OCREngine to ai.
	if err := h.a.kernel.SetOCREngine(ocrSystem); err != nil {
		t.Fatal(err)
	}
	st.sync(h.a, h.a.kernel.Snapshot())
	tt.Frame()
	if !tt.HasText("当前识别引擎为「系统识别（本机）」") {
		t.Fatalf("warning banner should reappear when OCREngine is system: %q", tt.Texts())
	}
	st.sceneOCR.Set("unsloth")
	tt.Frame()
	tt.Frame()
	after := h.a.config()
	if after.OCRProvider != "unsloth" {
		t.Fatalf("OCRProvider = %q, want unsloth", after.OCRProvider)
	}
	if after.OCREngine != ocrAI {
		t.Fatalf("selecting dedicated OCR provider did not auto-switch OCREngine: got %q, want ai", after.OCREngine)
	}
	if tt.HasText("当前识别引擎为「系统识别（本机）」") {
		t.Fatalf("warning banner should hide after auto-switch to AI Vision: %q", tt.Texts())
	}
	if !tt.HasText(locales.ProvidersOCREngineAutoSwitchedAI()) {
		t.Fatalf("missing auto-switch confirmation text: %q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestAppDesktopBridgeOpenPanelAndCaptureRegion(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	h.desk.capture = []byte("fake-png-bytes")

	runWithFrames := func(fn func()) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			fn()
		}()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case <-done:
				return
			default:
				h.tt.Frame()
				time.Sleep(5 * time.Millisecond)
			}
		}
		t.Fatal("timed out waiting for desktop bridge call")
	}

	var (
		resp ipc.DesktopOpenResp
		err  error
	)
	runWithFrames(func() {
		resp, err = h.a.OpenPanel(context.Background(), ipc.DesktopOpenReq{
			Text:       "hello from cli",
			FlowID:     "builtin.translate",
			TargetLang: "English",
		})
	})
	if err != nil || !resp.Opened || resp.FlowID != "builtin.translate" {
		t.Fatalf("OpenPanel = (%+v, %v)", resp, err)
	}
	if got := h.a.panel.input.Peek(); got != "hello from cli" {
		t.Fatalf("panel input = %q, want hello from cli", got)
	}
	if got := h.a.panel.target.Peek(); got != "English" {
		t.Fatalf("panel target = %q, want English", got)
	}
	if h.shown == 0 {
		t.Fatal("OpenPanel did not call show()")
	}

	var (
		png      []byte
		flowID   string
		canceled bool
	)
	runWithFrames(func() {
		png, flowID, canceled, err = h.a.CaptureRegion(context.Background(), "builtin.ocr_academic")
	})
	if err != nil || canceled || string(png) != "fake-png-bytes" || flowID != "builtin.ocr_academic" {
		t.Fatalf("CaptureRegion = (%q, %q, canceled=%v, err=%v)", png, flowID, canceled, err)
	}

	h.desk.capErr = errCaptureCanceled
	runWithFrames(func() {
		_, _, canceled, err = h.a.CaptureRegion(context.Background(), "")
	})
	if err != nil || !canceled {
		t.Fatalf("CaptureRegion cancel = (canceled=%v, err=%v)", canceled, err)
	}
}

func TestFreeSoftwareAntiResaleNotices(t *testing.T) {
	// 1. Acknowledging the notice in Onboarding dismisses it in both Onboarding and the panel.
	cfg1 := testConfig()
	cfg1.FreeNoticeDismissed = false
	h1 := newHarness(t, cfg1, newSecrets("provider.openai", "sk"))
	ob1 := newOnboarding(h1.a)
	obTT1 := ui.NewTester(func() { h1.a.onboardingView(ob1) }, 700, 560)
	defer obTT1.Close()
	if !obTT1.HasText(locales.FreeNoticeBadge()) || !obTT1.HasText(locales.PanelFreeNoticeDismiss()) {
		t.Fatalf("onboarding welcome step missing dismissible free-software notice; texts=%q", obTT1.Texts())
	}
	if err := obTT1.Click(locales.PanelFreeNoticeDismiss()); err != nil {
		t.Fatalf("failed to click onboarding free-notice dismiss button: %v", err)
	}
	obTT1.Frame()
	if obTT1.HasText(locales.FreeNoticeBadge()) {
		t.Fatalf("onboarding free-software notice still visible after dismiss")
	}
	if !h1.a.config().FreeNoticeDismissed {
		t.Fatalf("expected FreeNoticeDismissed=true persisted from onboarding")
	}
	h1.tt.Frame()
	if h1.tt.HasText(locales.PanelFreeNoticeOnce()) {
		t.Fatalf("panel one-time notice should also be hidden after onboarding acknowledgement")
	}
	if u := obTT1.Untracked(); len(u) > 0 {
		t.Errorf("onboarding untracked reads: %q", u)
	}
	if e := obTT1.StaticEffects(); len(e) > 0 {
		t.Errorf("onboarding static effects: %q", e)
	}

	// 2. Acknowledging the one-time notice in the main panel hides it there and in Onboarding.
	cfg := testConfig()
	cfg.FreeNoticeDismissed = false
	h := newHarness(t, cfg, newSecrets("provider.openai", "sk"))
	tt := h.tt

	if !tt.HasText(locales.PanelFreeNoticeOnce()) {
		t.Fatalf("panel missing one-time free-software notice; texts=%q", tt.Texts())
	}
	if err := tt.Click(locales.PanelFreeNoticeDismiss()); err != nil {
		t.Fatalf("failed to click panel free-notice dismiss button: %v", err)
	}
	tt.Frame()
	if tt.HasText(locales.PanelFreeNoticeOnce()) {
		t.Fatalf("free-software notice still visible after dismiss")
	}
	if !h.a.config().FreeNoticeDismissed {
		t.Fatalf("expected FreeNoticeDismissed=true persisted in config")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("panel untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("panel static effects: %q", e)
	}

	ob := newOnboarding(h.a)
	obTT := ui.NewTester(func() { h.a.onboardingView(ob) }, 700, 560)
	defer obTT.Close()
	if obTT.HasText(locales.FreeNoticeBadge()) {
		t.Fatalf("onboarding welcome step should stay dismissed once FreeNoticeDismissed=true")
	}

	// 3. Settings › About permanently displays the anti-resale notice and by Ayuilos credit.
	st := newSettingsState(h.a)
	st.tab.Set(tabAbout)
	stTT := ui.NewTester(func() { h.a.aboutTab(st) }, 820, 620)
	defer stTT.Close()
	if !stTT.HasText(locales.FreeNoticeBadge()) {
		t.Fatalf("settings about tab missing free-software notice badge; texts=%q", stTT.Texts())
	}
	if !stTT.HasText(locales.AboutAuthorCredit()) {
		t.Fatalf("settings about tab missing %q; texts=%q", locales.AboutAuthorCredit(), stTT.Texts())
	}
	if stTT.HasText("Myaoi by Miffan") {
		t.Fatalf("settings about tab still contains legacy Myaoi by Miffan")
	}
}

func TestOnboardingThemeBackgroundSync(t *testing.T) {
	kakiCfg := testConfig()
	kakiCfg.ThemePreset = core.ThemePresetKaki
	cerCfg := testConfig()
	cerCfg.ThemePreset = core.ThemePresetCerulean

	gKaki := obPageGradientForTheme(core.ResolveActiveTheme(kakiCfg))
	gCer := obPageGradientForTheme(core.ResolveActiveTheme(cerCfg))
	if gKaki.To == gCer.To {
		t.Fatalf("expected distinct onboarding gradients for Kaki vs Cerulean, both got %+v", gCer.To)
	}

	h := newHarness(t, kakiCfg, newSecrets("provider.openai", "sk"))
	ob := newOnboarding(h.a)
	obTT := ui.NewTester(func() { h.a.onboardingView(ob) }, 720, 620)
	if got := ob.activeTheme.Peek().ID; got != core.ThemePresetKaki {
		t.Fatalf("initial onboarding activeTheme = %q, want %q", got, core.ThemePresetKaki)
	}

	cer := core.ThemePresetCerulean
	if err := h.a.kernel.UpdateAppearance(core.AppearanceUpdate{ThemePreset: &cer}); err != nil {
		t.Fatalf("UpdateAppearance: %v", err)
	}
	obTT.Frame()
	if got := ob.activeTheme.Peek().ID; got != core.ThemePresetCerulean {
		t.Fatalf("updated onboarding activeTheme = %q, want %q", got, core.ThemePresetCerulean)
	}
	if u := obTT.Untracked(); len(u) > 0 {
		t.Errorf("onboarding untracked reads: %q", u)
	}
	if e := obTT.StaticEffects(); len(e) > 0 {
		t.Errorf("onboarding static effects: %q", e)
	}
}
