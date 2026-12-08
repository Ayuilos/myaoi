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
	if ps, ok := providerStatusOf(a.kernel.Snapshot(), "openai"); !ok || !ps.HasKey {
		t.Fatalf("provider status %+v", ps)
	}
	if !tt.HasText("已保存密钥 sk-••••1234") {
		t.Errorf("texts %q", tt.Texts())
	}
	// A second provider, of the next kind, to use for screenshots.
	if err := tt.Click("+ 添加服务商"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().Providers) != 2 || a.config().Providers[1].Kind != kindWorkbuddy || a.config().Providers[1].BaseURL != wbAPI {
		t.Fatalf("providers %+v", a.config().Providers)
	}
	a.settings.pModel.Set("deepseek-v4.1-flash")
	a.settings.pKey.Set("sk-wb")
	a.saveProvider(a.settings)
	a.settings.sceneOCR.Set("WorkBuddy")
	tt.Frame()
	if a.config().OCRProvider != "workbuddy" || a.config().TextProvider != "openai" {
		t.Errorf("scenes %q %q", a.config().TextProvider, a.config().OCRProvider)
	}
	// Deleting it gives its scenes back to the first.
	a.deleteProvider(a.settings)
	if st := a.settings.pStatus.Peek(); strings.Contains(st, "不存在") || strings.Contains(st, "至少") {
		t.Fatalf("delete status %q", st)
	}
	tt.Frame()
	if len(a.config().Providers) != 1 || a.config().OCRProvider != "openai" {
		t.Errorf("after delete %+v", a.config())
	}
	if ps, ok := providerStatusOf(a.kernel.Snapshot(), "workbuddy"); ok && ps.HasKey {
		t.Error("deleted provider's key kept")
	}
}

func TestSettingsFetchModelsAndTest(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	h.models = func(_ context.Context, p provider, _ string) ([]modelOption, error) {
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

// The AI composes a flow draft, which dry-runs and saves, and the panel
// lists it.
func TestSettingsTemplateEditor(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	a.settings.open(a, tabTemplates, newTemplateID)
	tt.Frame()
	if !tt.HasText("新建流水线") {
		t.Fatalf("texts %q", tt.Texts())
	}
	h.reply = `{"id":"custom.comment_tr","name":"代码注释翻译","description":"只翻译注释","input":"text","enabled":true,"stages":[{"id":"main","steps":[{"id":"tr","name":"翻译注释","block":"prompt","config":{"prompt":"Translate only the comments into {{target_lang}}.\n\n{{prev}}"}}]}]}`
	if err := tt.Focus("描述你的需求"); err != nil {
		t.Fatal(err)
	}
	tt.Type("翻译代码里的注释")
	tt.Key(0, ui.KeyEnter)
	h.settle(func() bool { tt.Frame(); return a.settings.tName.Peek() == "代码注释翻译" })
	if r := h.requests()[0]; !strings.Contains(r.System, "Available safe blocks:") || r.User != "翻译代码里的注释" {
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
	if err := tt.Click("✓ 保存流水线"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.tt.Frame()
	if len(a.config().Flows) != 1 || a.config().Flows[0].Name != "代码注释翻译" || !strings.HasPrefix(a.config().Flows[0].ID, "custom.") {
		t.Fatalf("flows %+v", a.config().Flows)
	}
	if !slices.ContainsFunc(a.panel.flows.Peek(), func(x flow) bool { return x.Name == "代码注释翻译" }) {
		t.Error("panel does not list the flow")
	}
	if err := tt.Click("删除流水线"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().Flows) != 0 || !tt.HasText("论文截图精读") {
		t.Errorf("after delete %+v, %q", a.config().Flows, tt.Texts())
	}
}

func TestSettingsBuiltinTemplateIsReadOnly(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	a := h.a
	a.settings.open(a, tabTemplates, "builtin.email")
	tt.Frame()
	if !tt.HasText("复制为自定义") || tt.HasText("✓ 保存流水线") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("复制为自定义"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("✓ 保存流水线"); err != nil {
		t.Fatal(err)
	}
	if len(a.config().Flows) != 1 || a.config().Flows[0].Name != "中英邮件改写（副本）" || !strings.Contains(configString(a.config().Flows[0].Stages[0].Steps[0].Config, "prompt"), "business email") {
		t.Errorf("flows %+v", a.config().Flows)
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
	if !slices.Equal(a.config().Blocklist, []string{"Terminal"}) || !tt.HasText("Terminal") {
		t.Fatalf("blocklist %q", a.config().Blocklist)
	}
	if err := tt.Click("移除 Terminal"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().Blocklist) != 0 {
		t.Errorf("blocklist %q", a.config().Blocklist)
	}
	a.settings.panelKeys.Set(ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyT})
	tt.Frame()
	if !strings.EqualFold(a.config().PanelShortcut, "Alt+T") || registered != 1 || !tt.HasText("快捷键已更新") {
		t.Errorf("shortcut %q, registered %d", a.config().PanelShortcut, registered)
	}
	a.settings.clip.Set(false)
	a.settings.trigger.Set(true)
	tt.Frame()
	if a.config().ClipboardFallback || (!a.config().SelectionTrigger && tt.HasText("目前仅支持 macOS") == false) {
		t.Errorf("switches %+v", a.config())
	}
	a.settings.tab.Set(tabAppearance)
	tt.Frame()
	a.settings.theme.Set(1)
	a.settings.fontSz.Set(2)
	tt.Frame()
	h.tt.Frame()
	if a.config().Theme != 1 || a.config().FontSize != 2 || a.panel.fontSize.Peek() != 2 {
		t.Errorf("appearance %d %d", a.config().Theme, a.config().FontSize)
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
	p, _ := a.config().Provider(a.config().TextProvider)
	if p.Kind != kindGemini || p.Model != "gemini-flash" || p.BaseURL != kindBaseURL(kindGemini) || a.config().OCRProvider != p.ID {
		t.Errorf("provider %+v", p)
	}
	if k, _ := h.secrets.Get(p.SecretKey()); string(k) != "g-key" {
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
	h.a.settings.editTemplate(h.a, "builtin.ocr_academic")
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

// A core change made outside an open settings window refreshes the list and
// ordinary configuration mirrors, but never overwrites the unsaved template
// draft the user is editing.
func TestSettingsSyncPreservesUnsavedDraft(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	a := h.a
	st := a.settings
	st.open(a, tabTemplates, newTemplateID)
	tt.Frame()
	st.tName.Set("未保存草稿")
	st.tDesc.Set("草稿说明")
	st.tPrompt.Set("草稿提示词 {{text}}")

	if _, err := a.kernel.SaveTemplate(template{Name: "外部模板", Prompt: "External {{text}}"}); err != nil {
		t.Fatal(err)
	}
	if err := a.kernel.SetAppearance(1, 2); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if !slices.ContainsFunc(st.custom.Peek(), func(x template) bool { return x.Name == "外部模板" }) {
		t.Errorf("external template not synced: %+v", st.custom.Peek())
	}
	if st.theme.Peek() != 1 || st.fontSz.Peek() != 2 {
		t.Errorf("appearance not synced: %d %d", st.theme.Peek(), st.fontSz.Peek())
	}
	if st.tplEditing.Peek() != newTemplateID || st.tName.Peek() != "未保存草稿" || st.tDesc.Peek() != "草稿说明" || st.tPrompt.Peek() != "草稿提示词 {{text}}" {
		t.Errorf("draft overwritten: editing=%q name=%q desc=%q prompt=%q", st.tplEditing.Peek(), st.tName.Peek(), st.tDesc.Peek(), st.tPrompt.Peek())
	}
}
