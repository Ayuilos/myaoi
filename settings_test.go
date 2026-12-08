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
	if !tt.HasText("未填写密钥") || !tt.HasText("默认模型：test-model") {
		t.Fatalf("texts %q", tt.Texts())
	}
	// Open existing provider: with no changes, Save is disabled and Close/Cancel returns cleanly.
	if err := tt.Click("配置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("关闭") {
		t.Fatalf("expected 关闭 button when clean: %q", tt.Texts())
	}
	// Accidental edit can be discarded via 取消 without persisting.
	a.settings.pName.Set("误改名称")
	tt.Frame()
	if !tt.HasText("有未保存的修改") || !tt.HasText("取消") {
		t.Fatalf("dirty state cues missing: %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.config().Providers[0].Name != "OpenAI" || a.settings.editing.Peek() != "" {
		t.Fatalf("cancel did not discard/close: name=%q editing=%q", a.config().Providers[0].Name, a.settings.editing.Peek())
	}

	// Edit and save API key: closes editor cleanly and updates badge.
	if err := tt.Click("配置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.settings.pKey.Set("sk-secret-1234")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ps, ok := providerStatusOf(a.kernel.Snapshot(), "openai"); !ok || !ps.HasKey {
		t.Fatalf("provider status %+v", ps)
	}
	if a.settings.editing.Peek() != "" {
		t.Errorf("save did not collapse editor: editing=%q", a.settings.editing.Peek())
	}
	if !tt.HasText("已保存密钥 sk-••••1234") {
		t.Errorf("texts %q", tt.Texts())
	}

	// "+ 添加服务商" creates an unsaved draft; clicking 取消 leaves config untouched.
	if err := tt.Click("+ 添加服务商"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().Providers) != 1 || !a.settings.editingNew.Peek() {
		t.Fatalf("draft should not persist before Save: providers=%+v editingNew=%v", a.config().Providers, a.settings.editingNew.Peek())
	}
	if err := tt.Click("取消新建服务商"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().Providers) != 1 || a.settings.editingNew.Peek() {
		t.Fatalf("canceling new provider draft polluted config: %+v", a.config().Providers)
	}

	// Adding and saving a second provider, plus per-scene model overrides under the same provider.
	if err := tt.Click("+ 添加服务商"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.settings.pModel.Set("deepseek-v4.1-flash")
	a.settings.pKey.Set("sk-wb")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().Providers) != 2 || a.config().Providers[1].Kind != kindWorkbuddy || a.config().Providers[1].BaseURL != wbAPI {
		t.Fatalf("providers %+v", a.config().Providers)
	}
	// Assign WorkBuddy to OCR and give Text/OCR distinct models.
	a.settings.sceneOCR.Set("WorkBuddy")
	tt.Frame()
	a.settings.sceneTextModel.Set("gpt-4.1-mini")
	a.settings.sceneOCRModel.Set("kimi-k3.1-pro")
	a.saveSceneAssignments(a.settings)
	tt.Frame()
	h.tt.Frame()
	if a.config().OCRProvider != "workbuddy" || a.config().OCRModel != "kimi-k3.1-pro" ||
		a.config().TextProvider != "openai" || a.config().TextModel != "gpt-4.1-mini" {
		t.Errorf("scenes %+v", a.config())
	}
	if got := a.panel.providerLabel.Peek(); got != "OpenAI · gpt-4.1-mini" {
		t.Errorf("panel providerLabel = %q, want OpenAI · gpt-4.1-mini", got)
	}

	// 2-step delete removes WorkBuddy and resets OCR scene back to OpenAI with cleared model override.
	a.settings.editProvider(a, "workbuddy")
	tt.Frame()
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().Providers) != 2 {
		t.Fatalf("first delete click should ask confirmation, not delete immediately")
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().Providers) != 1 || a.config().OCRProvider != "openai" || a.config().OCRModel != "" {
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
	// General tab should no longer contain blocklist, external integration, or Danger Zone.
	if tt.HasText("应用黑名单") || tt.HasText("Danger Zone") || tt.HasText("外部 CLI / Agent 集成") {
		t.Fatalf("advanced items still in general tab: %q", tt.Texts())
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

func TestSettingsAdvancedTabAndDangerZone(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	a := h.a
	if err := tt.Click("高级"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"应用黑名单", "外部 CLI / Agent 集成", "中风险 · 本机接口", "Danger Zone · 危险区域", "高风险 · 谨慎开启", "高危 · 本机执行"} {
		if !tt.HasText(want) {
			t.Fatalf("advanced tab missing %q in %q", want, tt.Texts())
		}
	}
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
	a.settings.allowSystem.Set(true)
	tt.Frame()
	if !a.config().AllowSystemBlocks || !tt.HasText("已开启") {
		t.Errorf("danger zone switch not persisted: %+v", a.config())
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
	tt.Frame()
	h.a.settings.tab.Set(tabProviders)
	h.a.settings.editProvider(h.a, "openai")
	tt.Frame()
	h.a.startNewProvider(h.a.settings)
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
