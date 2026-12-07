package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func settingsHarness(t *testing.T, cfg config, secrets *memSecrets) (*harness, *ui.Tester) {
	h := newHarness(t, cfg, secrets)
	h.a.configPath = t.TempDir() + "/config.json"
	return h, ui.NewTester(h.a.settingsView, settingsWidth, 1800)
}

func TestSettingsProviders(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	a := h.a
	if err := tt.Click("服务商与模型"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("未填写密钥") || !tt.HasText("模型：test-model") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("配置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.a.settings.pKey.Set("sk-secret-1234")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if k, _ := h.secrets.Get("provider.openai"); string(k) != "sk-secret-1234" {
		t.Fatalf("key %q", k)
	}
	if !tt.HasText("已保存密钥 sk-••••1234") {
		t.Errorf("texts %q", tt.Texts())
	}
	if b, _ := readFile(a.configPath); strings.Contains(b, "sk-secret") {
		t.Error("API key written to the config file")
	}

	// A second provider, of the next kind, to use for screenshots.
	if err := tt.Click("+ 添加服务商"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.cfg.Providers) != 2 || a.cfg.Providers[1].Kind != kindWorkbuddy || a.cfg.Providers[1].BaseURL != wbAPI {
		t.Fatalf("providers %+v", a.cfg.Providers)
	}
	a.settings.pModel.Set("deepseek-v4.1-flash")
	a.settings.pKey.Set("sk-wb")
	a.saveProvider(a.settings)
	a.settings.sceneOCR.Set("WorkBuddy")
	tt.Frame()
	if a.cfg.OCRProvider != "workbuddy" || a.cfg.TextProvider != "openai" {
		t.Errorf("scenes %q %q", a.cfg.TextProvider, a.cfg.OCRProvider)
	}
	// Deleting it gives its scenes back to the first.
	a.deleteProvider(a.settings)
	tt.Frame()
	if len(a.cfg.Providers) != 1 || a.cfg.OCRProvider != "openai" {
		t.Errorf("after delete %+v", a.cfg)
	}
	if _, err := h.secrets.Get("provider.workbuddy"); err == nil {
		t.Error("deleted provider's key kept")
	}
}

func TestSettingsFetchModelsAndTest(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	a.models = func(_ context.Context, p provider) ([]modelOption, error) {
		if p.Kind != kindOpenAI {
			t.Errorf("models %q", p.Kind)
		}
		return []modelOption{{ID: "m-1"}, {ID: "m-2"}}, nil
	}
	h.reply = "OK"
	a.settings.tab.Set(tabProviders)
	a.settings.editProvider(a, "openai")
	tt.Frame()
	if err := tt.Click("获取模型列表"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool { tt.Frame(); return a.settings.pStatus.Peek() == "找到 2 个模型" })
	if err := tt.Click("测试连接"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool { tt.Frame(); return strings.HasPrefix(a.settings.pStatus.Peek(), "连接成功") })
	if r := h.requests()[0]; r.APIKey != "sk" || r.Model != "test-model" {
		t.Errorf("test request %+v", r)
	}
}

// The AI writes a template draft, which runs and saves, and the panel
// lists it.
func TestSettingsTemplateEditor(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	a.settings.open(a, tabTemplates, newTemplateID)
	tt.Frame()
	if !tt.HasText("新建模板") {
		t.Fatalf("texts %q", tt.Texts())
	}
	h.reply = `{"name":"代码注释翻译","description":"只翻译注释","prompt":"Translate only the comments into {{target_lang}}.\n\n{{text}}"}`
	if err := tt.Focus("描述你的需求"); err != nil {
		t.Fatal(err)
	}
	tt.Type("翻译代码里的注释")
	tt.Key(0, ui.KeyEnter)
	h.settle(func() bool { tt.Frame(); return a.settings.tName.Peek() == "代码注释翻译" })
	if r := h.requests()[0]; r.System != templateDraftPrompt || r.User != "翻译代码里的注释" {
		t.Errorf("draft request %+v", r)
	}
	h.reply = "// 你好"
	a.settings.tryInput.Set("// hello")
	if err := tt.Click("试运行"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool { tt.Frame(); return a.settings.tStatus.Peek() == "试运行完成" })
	if r := h.requests()[1]; !strings.Contains(r.User, "// hello") || !strings.Contains(r.User, "简体中文") {
		t.Errorf("try request %+v", r)
	}
	if !tt.HasText("// 你好") {
		t.Errorf("texts %q", tt.Texts())
	}
	if err := tt.Click("✓ 保存模板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.cfg.Templates) != 1 || a.cfg.Templates[0].Name != "代码注释翻译" || !strings.HasPrefix(a.cfg.Templates[0].ID, "custom.") {
		t.Fatalf("templates %+v", a.cfg.Templates)
	}
	if !slices.ContainsFunc(a.panel.templates.Peek(), func(x template) bool { return x.Name == "代码注释翻译" }) {
		t.Error("panel does not list the template")
	}
	if err := tt.Click("删除模板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.cfg.Templates) != 0 || !tt.HasText("学术润色翻译") {
		t.Errorf("after delete %+v, %q", a.cfg.Templates, tt.Texts())
	}
}

func TestSettingsBuiltinTemplateIsReadOnly(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	a := h.a
	a.settings.open(a, tabTemplates, "builtin.email")
	tt.Frame()
	if !tt.HasText("复制为自定义") || tt.HasText("✓ 保存模板") {
		t.Fatalf("texts %q", tt.Texts())
	}
	tt.Click("复制为自定义")
	tt.Frame()
	if err := tt.Click("✓ 保存模板"); err != nil {
		t.Fatal(err)
	}
	if len(a.cfg.Templates) != 1 || a.cfg.Templates[0].Name != "中英邮件改写（副本）" || !strings.Contains(a.cfg.Templates[0].Prompt, "business email") {
		t.Errorf("templates %+v", a.cfg.Templates)
	}
}

func TestSettingsGeneral(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	a := h.a
	registered := 0
	a.registerKeys = func() []string { registered++; return nil }
	if err := tt.Focus("添加应用"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Terminal")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !slices.Equal(a.cfg.Blocklist, []string{"Terminal"}) || !tt.HasText("Terminal") {
		t.Fatalf("blocklist %q", a.cfg.Blocklist)
	}
	if err := tt.Click("移除 Terminal"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.cfg.Blocklist) != 0 {
		t.Errorf("blocklist %q", a.cfg.Blocklist)
	}
	a.settings.panelKeys.Set(ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyT})
	tt.Frame()
	if !strings.EqualFold(a.cfg.PanelShortcut, "Alt+T") || registered != 1 || !tt.HasText("快捷键已更新") {
		t.Errorf("shortcut %q, registered %d", a.cfg.PanelShortcut, registered)
	}
	a.settings.clip.Set(false)
	a.settings.trigger.Set(true)
	tt.Frame()
	if a.cfg.ClipboardFallback || (!a.cfg.SelectionTrigger && tt.HasText("目前仅支持 macOS") == false) {
		t.Errorf("switches %+v", a.cfg)
	}
	a.settings.tab.Set(tabAppearance)
	tt.Frame()
	a.settings.theme.Set(1)
	a.settings.fontSz.Set(2)
	tt.Frame()
	if a.cfg.Theme != 1 || a.cfg.FontSize != 2 || a.panel.fontSize.Peek() != 2 {
		t.Errorf("appearance %d %d", a.cfg.Theme, a.cfg.FontSize)
	}
}

func TestOnboardingSavesProvider(t *testing.T) {
	cfg := defaultConfig()
	h := newHarness(t, cfg, newSecrets())
	a := h.a
	o := newOnboarding(a)
	tt := ui.NewTester(func() { a.onboardingView(o) }, onboardWidth, onboardHeight)
	o.step.Set(1)
	tt.Frame()
	if err := tt.Click("海外"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Gemini"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Focus("API Key")
	tt.Type("g-key")
	tt.Focus("模型")
	tt.Type("gemini-flash")
	if err := tt.Click("继续"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if o.step.Peek() != 2 {
		t.Fatalf("step %d, status %q", o.step.Peek(), o.status.Peek())
	}
	p, _ := a.cfg.provider(a.cfg.TextProvider)
	if p.Kind != kindGemini || p.Model != "gemini-flash" || p.BaseURL != kindBaseURL(kindGemini) || a.cfg.OCRProvider != p.ID {
		t.Errorf("provider %+v", p)
	}
	if k, _ := h.secrets.Get(p.secretKey()); string(k) != "g-key" {
		t.Errorf("key %q", k)
	}
	o.step.Set(3)
	tt.Frame()
	if !tt.HasText("一切就绪") {
		t.Errorf("texts %q", tt.Texts())
	}
}

// Every view reads its signals in bindings, and every Watch follows one.
func TestViewsTrackSignals(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	for i := range tabLabels() {
		h.a.settings.tab.Set(i)
		tt.Frame()
	}
	h.a.settings.editTemplate(h.a, "builtin.email")
	h.a.settings.editProvider(h.a, "openai")
	tt.Frame()
	o := newOnboarding(h.a)
	ot := ui.NewTester(func() { h.a.onboardingView(o) }, onboardWidth, onboardHeight)
	for i := range onboardSteps {
		o.step.Set(i)
		ot.Frame()
	}
	h.a.panel.input.Set("x")
	h.a.run()
	h.idle()
	for m := range modeLabels {
		if m != modeOCR {
			h.a.selectMode(m)
			h.idle()
		}
	}
	for name, x := range map[string]*ui.Tester{"settings": tt, "onboarding": ot, "panel": h.tt} {
		if u := x.Untracked(); len(u) > 0 {
			t.Errorf("%s reads signals once: %q", name, u)
		}
		if e := x.StaticEffects(); len(e) > 0 {
			t.Errorf("%s has static effects: %q", name, e)
		}
	}
}
