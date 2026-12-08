package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	core "github.com/ayuilos/myaoi/internal/core"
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
	if err := tt.Click("复制 ⌘C"); err != nil {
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
	// Alt+3 runs the third flow (builtin.parallel_summary, 2 parallel branches) from anywhere.
	tt.Key(ui.Alt, ui.Key3)
	h.idle()
	if reqs := h.requests(); len(reqs) != 3 {
		t.Errorf("Alt+3 requests = %d, want 3 (1 legacy + 2 parallel): %+v", len(reqs), reqs)
	}
	// Cmd+E edits the chosen flow, Cmd+N opens the AI flow composer for a new one.
	h.a.selectMode(modeTemplates)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Key(ui.Cmd, ui.KeyN)
	if len(h.opened) != 2 || h.opened[0] != "流水线与模板:builtin.ocr_translate" || h.opened[1] != "流水线与模板:new" {
		t.Errorf("opened %q", h.opened)
	}
}

func TestMissingSettings(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets())
	h.a.panel.input.Set("hi")
	h.a.run()
	h.idle()
	if !h.tt.HasText(errNoAPIKey.Error()) || len(h.requests()) != 0 {
		t.Errorf("texts %q", h.tt.Texts())
	}
	cfg := testConfig()
	cfg.Providers[0].Model = ""
	h = newHarness(t, cfg, newSecrets(key, "sk"))
	h.a.panel.input.Set("hi")
	h.a.run()
	h.idle()
	if !h.tt.HasText(errNoModel.Error()) {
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
	if !h.tt.HasText("原文 · 来自选区") || !h.tt.HasText("替换原文 ⌘↵") {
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
	if !tt.HasText("复制 ⌘C") {
		t.Fatalf("copy button missing: %q", tt.Texts())
	}
	if err := tt.Click("复制 ⌘C"); err != nil {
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
