package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/ui"
)

func settingsHarness(t *testing.T, cfg config, secrets *memSecrets) (*harness, *ui.Tester) {
	h := newHarness(t, cfg, secrets)
	tt := ui.NewTester(h.a.settingsView, settingsWidth, 1800)
	t.Cleanup(func() { tt.SetLocale("") })
	h.mu.Lock()
	h.settingsTT = tt
	h.mu.Unlock()
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()
	h.a.settings.sync(h.a, h.a.kernel.Snapshot())
	tt.Frame()
	return h, tt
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

// OpenAI compatible offers the models.dev catalog in the provider editor, as
// the guide does, and keeps what was picked from it.
func TestSettingsCustomProviderCatalogPicker(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	a := h.a
	a.settings.tab.Set(tabProviders)
	tt.Frame()
	if err := tt.Click("+ 添加服务商"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("▸ 更多服务商（来自 models.dev，300+）") {
		t.Fatalf("catalog offered before OpenAI compatible is chosen: %q", tt.Texts())
	}
	a.settings.pKind.Set(localizedKindName(kindCustom))
	tt.Frame()
	tt.Frame()
	a.settings.pCatalogStarted = true // no background refresh to overwrite the hits seeded below
	if err := tt.Click("▸ 更多服务商（来自 models.dev，300+）"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	a.settings.pCatalogHits.Set([]catalogProvider{{ID: "groq", Name: "Groq", API: "https://api.groq.com/openai/v1"}})
	tt.Frame()
	if err := tt.Click("Groq"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	st := a.settings
	if st.pCatalogID.Peek() != "groq" || st.pName.Peek() != "Groq" || st.pBase.Peek() != "https://api.groq.com/openai/v1" || st.pModel.Peek() != "" || st.pCatalogOpen.Peek() {
		t.Fatalf("catalog pick: id=%q name=%q base=%q model=%q open=%v", st.pCatalogID.Peek(), st.pName.Peek(), st.pBase.Peek(), st.pModel.Peek(), st.pCatalogOpen.Peek())
	}
	st.pModel.Set("llama-3.3-70b-versatile")
	st.pKey.Set("sk-groq")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	var saved provider
	for _, p := range a.config().Providers {
		if p.CatalogID == "groq" {
			saved = p
		}
	}
	if saved.Kind != kindCustom || saved.BaseURL != "https://api.groq.com/openai/v1" || saved.Model != "llama-3.3-70b-versatile" {
		t.Fatalf("saved %+v", saved)
	}

	// Another kind forgets the catalog service.
	if err := tt.Click("+ 添加服务商"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st.pKind.Set(localizedKindName(kindCustom))
	tt.Frame()
	st.pCatalogID.Set("groq")
	st.pKind.Set(localizedKindName(kindOpenAI))
	tt.Frame()
	tt.Frame()
	if st.pCatalogID.Peek() != "" || tt.HasText("▸ 更多服务商（来自 models.dev，300+）") {
		t.Errorf("catalog kept after another kind: id=%q texts %q", st.pCatalogID.Peek(), tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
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
	if !tt.HasText("新建流水线") || !tt.HasText("✦ 用 AI 辅助") || tt.HasText("描述你的需求") {
		t.Fatalf("manual new editor should keep AI composer collapsed by default: %q", tt.Texts())
	}
	if err := tt.Click("✦ 用 AI 辅助"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("收起 AI 辅助") {
		t.Fatalf("AI toggle did not expand composer: %q", tt.Texts())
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
	// Read-only built-in flows must not show or allow AI refinement.
	for _, forbidden := range []string{"✦ 用 AI 辅助", "✦ 用 AI 组合或微调流水线", "描述你的需求", "更新流水线"} {
		if tt.HasText(forbidden) {
			t.Fatalf("built-in flow should not display AI refine UI (%q): %q", forbidden, tt.Texts())
		}
	}
	a.settings.aiAsk.Set("把语气改得更活泼")
	a.draftFlow(a.settings)
	tt.Frame()
	if !a.settings.tBuiltin.Peek() || len(h.requests()) != 0 {
		t.Fatalf("draftFlow should be a no-op on built-in flow: builtin=%v reqs=%d", a.settings.tBuiltin.Peek(), len(h.requests()))
	}
	if err := tt.Click("复制为自定义"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("✦ 用 AI 辅助") {
		t.Fatalf("duplicated custom flow should expose AI assist toggle: %q", tt.Texts())
	}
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
	// General tab should no longer contain shortcuts, blocklist, external integration, or Danger Zone.
	if tt.HasText("全局快捷键") || tt.HasText("应用黑名单") || tt.HasText("Danger Zone") || tt.HasText("外部 CLI / Agent 集成") {
		t.Fatalf("unexpected sections in general tab: %q", tt.Texts())
	}
	a.settings.clip.Set(false)
	a.settings.trigger.Set(true)
	tt.Frame()
	if a.config().ClipboardFallback || (!a.config().SelectionTrigger && tt.HasText("目前仅支持 macOS") == false) {
		t.Errorf("switches %+v", a.config())
	}
	a.settings.tab.Set(tabAppearance)
	tt.Frame()
	if tt.HasText("快捷键参考") || tt.HasText("面板内快捷键") {
		t.Fatalf("shortcuts reference should live in dedicated Shortcuts tab, not Appearance: %q", tt.Texts())
	}
	a.settings.theme.Set(1)
	a.settings.fontSz.Set(2)
	tt.Frame()
	h.tt.Frame()
	if a.config().Theme != 1 || a.config().FontSize != 2 || a.panel.fontSize.Peek() != 2 {
		t.Errorf("appearance %d %d", a.config().Theme, a.config().FontSize)
	}
}

func TestSettingsShortcutsTabAndLiveHints(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings
	registered := 0
	a.registerKeys = func() []string { registered++; return nil }

	// Without modifier held, sidebar tab keycaps (e.g. ⌘6, ⌘8) and close-window hint are hidden.
	cmd1 := ui.ShortcutText(ui.Cmd, ui.Key1)
	cmd6 := ui.ShortcutText(ui.Cmd, ui.Key6)
	cmd8 := ui.ShortcutText(ui.Cmd, ui.Key8)
	cmdW := ui.ShortcutText(ui.Cmd, ui.KeyW)
	if tt.HasText(cmd6) || tt.HasText(cmd8) || tt.HasText(cmdW+" 关闭窗口") {
		t.Fatalf("modifier hints should not appear before Cmd is held: %q", tt.Texts())
	}

	// Holding Cmd reveals tab keycaps (⌘1..⌘8) and close-window hint.
	tt.HoldModifiers(ui.Cmd)
	for _, want := range []string{cmd1, cmd6, cmd8, cmdW + " 关闭窗口"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q while Cmd held in settings: %q", want, tt.Texts())
		}
	}
	tt.HoldModifiers(0)
	if tt.HasText(cmd6) || tt.HasText(cmd8) || tt.HasText(cmdW+" 关闭窗口") {
		t.Fatalf("modifier hints did not clear after releasing Cmd: %q", tt.Texts())
	}

	// Switch to Shortcuts tab via Cmd+6 and verify all shortcut sections and recorder work.
	tt.Key(ui.Cmd, ui.Key6)
	tt.HoldModifiers(0)
	if st.tab.Peek() != tabShortcuts {
		t.Fatalf("Cmd+6 tab = %d, want %d", st.tab.Peek(), tabShortcuts)
	}
	for _, want := range []string{"全局快捷键", "面板内快捷键", "流水线列表快捷键", "设置窗口快捷键"} {
		if !tt.HasText(want) {
			t.Fatalf("shortcuts tab missing %q in %q", want, tt.Texts())
		}
	}
	st.panelKeys.Set(ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyT})
	tt.Frame()
	if !strings.EqualFold(a.config().PanelShortcut, "Alt+T") || registered != 1 || !tt.HasText("快捷键已更新") {
		t.Errorf("shortcut %q, registered %d", a.config().PanelShortcut, registered)
	}
	// Changing Shortcut 2's target flow persists OCRShortcutFlowID.
	_, byLabel := shortcutTargetChoices(st.flows.Peek(), st.panelSlots.Peek(), true)
	var academicLbl string
	for lbl, id := range byLabel {
		if id == "builtin.ocr_academic" {
			academicLbl = lbl
			break
		}
	}
	if academicLbl == "" {
		t.Fatalf("missing builtin.ocr_academic choice in %v", byLabel)
	}
	st.ocrTargetLabel.Set(academicLbl)
	tt.Frame()
	if got := a.config().OCRShortcutFlowID; got != "builtin.ocr_academic" {
		t.Errorf("OCRShortcutFlowID = %q, want builtin.ocr_academic", got)
	}

	// Cmd+2 switches to Panel Tabs; Cmd+3 switches to Providers; Cmd+4 switches to Flows; Cmd+N creates a new flow; Cmd+S saves it.
	tt.Key(ui.Cmd, ui.Key2)
	if st.tab.Peek() != tabPanelSlots {
		t.Fatalf("Cmd+2 tab = %d, want %d", st.tab.Peek(), tabPanelSlots)
	}
	tt.Key(ui.Cmd, ui.Key3)
	if st.tab.Peek() != tabProviders {
		t.Fatalf("Cmd+3 tab = %d, want %d", st.tab.Peek(), tabProviders)
	}
	tt.Key(ui.Cmd, ui.Key4)
	if st.tab.Peek() != tabTemplates {
		t.Fatalf("Cmd+4 tab = %d, want %d", st.tab.Peek(), tabTemplates)
	}
	tt.HoldModifiers(ui.Cmd)
	if !tt.HasText(ui.ShortcutText(ui.Cmd, ui.KeyN)) {
		t.Fatalf("flows list missing Cmd+N badge while Cmd held: %q", tt.Texts())
	}
	tt.HoldModifiers(0)
	tt.Key(ui.Cmd, ui.KeyN)
	if st.tplEditing.Peek() != newTemplateID || st.aiComposeMode.Peek() {
		t.Fatalf("Cmd+N did not open manual new flow editor: editing=%q compose=%v", st.tplEditing.Peek(), st.aiComposeMode.Peek())
	}
	st.tName.Set("快捷保存测试流")
	st.tPrompt.Set("请处理：\n{{prev}}")
	tt.HoldModifiers(ui.Cmd)
	if !tt.HasText(ui.ShortcutText(ui.Cmd, ui.KeyS)) {
		t.Fatalf("flow editor missing Cmd+S badge while Cmd held: %q", tt.Texts())
	}
	tt.HoldModifiers(0)
	tt.Key(ui.Cmd, ui.KeyS)
	tt.HoldModifiers(0)
	if len(a.config().Flows) != 1 || a.config().Flows[0].Name != "快捷保存测试流" {
		t.Fatalf("Cmd+S did not save custom flow: status=%q flows=%+v", st.tStatus.Peek(), a.config().Flows)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("settings untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("settings static effects: %q", e)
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
	origLangs := onboardPreferredLanguages
	onboardPreferredLanguages = func() []string { return []string{"zh-Hans-CN", "en-US"} }
	t.Cleanup(func() { onboardPreferredLanguages = origLangs })
	cfg := defaultConfig()
	h := newHarness(t, cfg, newSecrets())
	h.reply = "好的工具会在你进入心流时悄然隐退。"
	a := h.a
	o := newOnboarding(a)
	tt := ui.NewTester(func() { a.onboardingView(o) }, onboardWidth, onboardHeight)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()

	// Step 0: calm welcome with AI localization hint and live theme switch.
	for _, capLbl := range []string{"你好，喵译", "选中、截图、重排", "用 AI 一键翻译界面"} {
		if !tt.HasText(capLbl) {
			t.Fatalf("welcome step missing %q in %q", capLbl, tt.Texts())
		}
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.config().Theme != 1 {
		t.Fatalf("live theme switch did not persist: theme=%d", a.config().Theme)
	}
	if err := tt.Click("开始"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// Jump to the intelligence step: verify provider switch clears stale model, recommended chip fills, and TestProvider works.
	o.step.Set(obStepProvider)
	tt.Frame()
	// The region switch sits beside the provider cards, no advanced option.
	if err := tt.Click("海外"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("OpenRouter"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// OpenRouter (aggregator) offers fast models across major labs.
	if err := tt.Click("openai/gpt-6-luna"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := o.model.Peek(); got != "openai/gpt-6-luna" {
		t.Fatalf("aggregator model chip did not update o.model: %q", got)
	}
	// Single-vendor Gemini recommends only its fast model and clears previous OpenRouter model.
	if err := tt.Click("Gemini"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := o.model.Peek(); got != "gemini-3.8-flash" {
		t.Fatalf("expected recommended Gemini fast model, got %q", got)
	}
	o.key.Set("g-key")
	tt.Frame()
	if err := tt.Click("测试连接"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool { tt.Frame(); return !o.testing.Peek() })
	if !o.testOK.Peek() || !strings.HasPrefix(o.status.Peek(), "连接成功") {
		t.Fatalf("expected 连接成功 after test, got ok=%v status=%q key=%q", o.testOK.Peek(), o.status.Peek(), o.key.Peek())
	}
	if err := tt.Click("保存并继续"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if o.step.Peek() != obStepShortcuts {
		t.Fatalf("step %d, status %q", o.step.Peek(), o.status.Peek())
	}
	p, _ := a.config().Provider(a.config().TextProvider)
	if p.Kind != kindGemini || p.Model != "gemini-3.8-flash" || p.BaseURL != kindBaseURL(kindGemini) || a.config().OCRProvider != p.ID {
		t.Errorf("provider %+v", p)
	}
	if k, _ := h.secrets.Get(p.SecretKey()); string(k) != "g-key" {
		t.Errorf("key %q", k)
	}

	// Shortcuts & Preferences: changing target language persists.
	o.targetLang.Set("English")
	tt.Frame()
	if a.config().TargetLang != "English" {
		t.Fatalf("target lang = %q, want English", a.config().TargetLang)
	}
	if err := tt.Click("继续"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// Live Sandbox & Ready: switch preset, stream translation, copy result.
	if o.step.Peek() != obStepReady || !tt.HasText("一切就绪") {
		t.Fatalf("ready step texts: %q", tt.Texts())
	}
	if err := tt.Click("商务邮件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(o.sampleInput.Peek(), "release timeline") {
		t.Fatalf("preset switch failed: %q", o.sampleInput.Peek())
	}
	if err := tt.Click("✦ 立即试译"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool { tt.Frame(); return !o.sampleBusy.Peek() && o.sampleOutput.Peek() != "" })
	if o.sampleOutput.Peek() != h.reply {
		t.Fatalf("sandbox output = %q, want %q", o.sampleOutput.Peek(), h.reply)
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.clip.text != h.reply {
		t.Fatalf("clipboard = %q, want %q", h.clip.text, h.reply)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("onboarding untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("onboarding static effects: %q", e)
	}
}

func TestOnboardingRegionalProvidersAndAILocaleHint(t *testing.T) {
	cases := []struct {
		langs []string
		want  bool
	}{
		{[]string{"zh-Hans-CN", "en-US"}, true},
		{[]string{"zh-CN"}, true},
		{[]string{"zh-SG"}, true},
		{[]string{"zh-Hant-TW", "en-US"}, false},
		{[]string{"zh-HK", "en-US"}, false},
		{[]string{"en-US"}, false},
		{[]string{"ja-JP", "en-US"}, false},
	}
	for _, tc := range cases {
		if got := isSimplifiedChineseSystem(tc.langs); got != tc.want {
			t.Errorf("isSimplifiedChineseSystem(%v) = %v, want %v", tc.langs, got, tc.want)
		}
	}

	origLangs := onboardPreferredLanguages
	onboardPreferredLanguages = func() []string { return []string{"ja-JP", "en-US"} }
	t.Cleanup(func() { onboardPreferredLanguages = origLangs })

	cfg := testConfig()
	h := newHarness(t, cfg, newSecrets("provider.openai", "sk"))
	a := h.a
	o := newOnboarding(a)
	tt := ui.NewTester(func() { a.onboardingView(o) }, onboardWidth, onboardHeight)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()

	// Step 1 shows AI localization guidance.
	if !tt.HasText("想用 日本語？配好 AI 后引导会直接询问是否用 AI 一键翻译全部界面。") {
		t.Fatalf("expected the hint naming the system language on the welcome step: %q", tt.Texts())
	}

	// Step 3 hides Mainland China region and defaults to Global providers.
	o.step.Set(obStepProvider)
	tt.Frame()
	if slices.Contains(o.regionGroups, groupCN) {
		t.Fatalf("expected groupCN hidden for ja-JP system, got %v", o.regionGroups)
	}
	for _, forbidden := range []string{"中国大陆", "WorkBuddy", "通义千问"} {
		if tt.HasText(forbidden) {
			t.Fatalf("non-Simplified-Chinese system should not show %q: %q", forbidden, tt.Texts())
		}
	}
	if !tt.HasText("OpenRouter") || !tt.HasText("Gemini") {
		t.Fatalf("expected global providers visible: %q", tt.Texts())
	}
	if !tt.HasText("海外") || !tt.HasText("本地 / 自定义") {
		t.Fatalf("expected the region switch beside the providers: %q", tt.Texts())
	}

	// Step 5 shows 1-click AI UI localization shortcut when system language is non-built-in and AI is configured.
	o.step.Set(obStepReady)
	tt.Frame()
	if !tt.HasText("用 AI 本地化界面") {
		t.Fatalf("expected 1-click AI UI localization button on ready step for ja-JP: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("onboarding untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("onboarding static effects: %q", e)
	}
}

// On a built-in system language the welcome step names no language, and says
// the guide as well as Settings can translate the interface.
func TestOnboardingWelcomeGeneralAILocaleHint(t *testing.T) {
	orig := onboardPreferredLanguages
	onboardPreferredLanguages = func() []string { return []string{"zh-Hans-CN", "en-US"} }
	t.Cleanup(func() { onboardPreferredLanguages = orig })
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	o := newOnboarding(h.a)
	tt := ui.NewTester(func() { h.a.onboardingView(o) }, onboardWidth, onboardHeight)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()
	want := "没找到想要的界面语言？配好 AI 后可直接在引导中或「设置 › 外观与语言」用 AI 一键翻译界面。"
	if !tt.HasText(want) {
		t.Fatalf("general hint missing: %q", tt.Texts())
	}
	if tt.HasText("想用 ") {
		t.Errorf("language-specific hint on a built-in system language: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

// Every view reads its signals in bindings, and every Watch follows one.
func TestViewsTrackSignals(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	for i := range tabLabels() {
		h.a.settings.tab.Set(i)
		tt.Frame()
	}
	h.a.settings.tab.Set(tabAdvanced)
	h.a.settings.extEnabled.Set(true)
	tt.Frame()
	h.a.settings.extEnabled.Set(false)
	tt.Frame()
	h.a.settings.tab.Set(tabTemplates)
	h.a.settings.editTemplate(h.a, "builtin.ocr_academic")
	tt.Frame()
	h.a.settings.startAICompose(h.a)
	tt.Frame()
	h.a.settings.editTemplate(h.a, newTemplateID)
	h.a.settings.aiPanelOpen.Set(true)
	tt.Frame()
	h.a.settings.tab.Set(tabPanelSlots)
	tt.Frame()
	if sls := h.a.settings.panelSlots.Peek(); len(sls) > 1 {
		h.a.settings.selectSlot(sls[1].ID)
		tt.Frame()
		h.a.settings.selectSlot(sls[0].ID)
		tt.Frame()
	}
	h.a.settings.tab.Set(tabProviders)
	h.a.settings.editProvider(h.a, "openai")
	tt.Frame()
	h.a.startNewProvider(h.a.settings)
	tt.Frame()
	o := newOnboarding(h.a)
	ot := ui.NewTester(func() { h.a.onboardingView(o) }, onboardWidth, onboardHeight)
	t.Cleanup(func() { ot.SetLocale("") })
	ot.SetLocale("")
	ot.SetLocale("zh-Hans")
	ot.Frame()
	for _, stepID := range visibleOnboardSteps() {
		o.step.Set(stepID)
		ot.Frame()
	}
	h.a.panel.input.Set("x")
	h.a.run()
	h.idle()
	for m := range modeCount {
		if m != modeOCR {
			h.a.selectMode(m)
			h.idle()
		}
	}
	tt.HoldModifiers(ui.Cmd)
	tt.HoldModifiers(0)
	h.tt.HoldModifiers(ui.Cmd)
	h.tt.HoldModifiers(ui.Alt)
	h.tt.HoldModifiers(0)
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

func TestSettingsGeneralPermissions(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only permission section")
	}
	h := newHarness(t, testConfig(), newSecrets())
	h.desk.setUntrusted(true)
	h.setScreenOK(false)
	tt := ui.NewTester(h.a.settingsView, settingsWidth, 1800)
	t.Cleanup(func() { tt.SetLocale("") })
	h.mu.Lock()
	h.settingsTT = tt
	h.mu.Unlock()
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()
	h.a.settings.sync(h.a, h.a.kernel.Snapshot())
	tt.Frame()
	for _, want := range []string{"系统权限", "辅助功能权限", "屏幕录制权限", "未授权", "点「-」移除后重新添加"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("授予辅助功能权限"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("授予屏幕录制权限"); err != nil {
		t.Fatal(err)
	}
	got := h.guidedPermissions()
	if len(got) != 2 || got[0] != permissionflow.Accessibility || got[1] != permissionflow.ScreenRecording {
		t.Fatalf("guided = %v", got)
	}
}

func TestSettingsCustomTargetLanguages(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	a := h.a
	if !tt.HasText("翻译目标语言") {
		t.Fatalf("general tab missing target languages section: %q", tt.Texts())
	}
	// Add a custom target language.
	if err := tt.Focus("添加目标语言"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Tiếng Việt")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	h.tt.Frame()
	if !slices.Contains(a.config().CustomTargetLanguages, "Tiếng Việt") {
		t.Fatalf("custom target lang not persisted: %q", a.config().CustomTargetLanguages)
	}
	if !slices.Contains(a.panel.targetLangs.Peek(), "Tiếng Việt") {
		t.Fatalf("panel targetLangs missing custom language: %q", a.panel.targetLangs.Peek())
	}
	if !tt.HasText("Tiếng Việt") {
		t.Fatalf("custom target chip not shown: %q", tt.Texts())
	}

	// Reject prompt-injection / invalid input.
	a.settings.customTargetEntry.Set("bad\nprompt")
	a.addCustomTargetLang(a.settings)
	tt.Frame()
	if a.settings.customTargetErr.Peek() == "" {
		t.Fatalf("expected error for invalid target language")
	}
	if len(a.config().CustomTargetLanguages) != 1 {
		t.Fatalf("invalid language persisted: %q", a.config().CustomTargetLanguages)
	}

	// Remove the custom target language.
	if err := tt.Click("移除 Tiếng Việt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.tt.Frame()
	if len(a.config().CustomTargetLanguages) != 0 {
		t.Fatalf("custom target lang not removed: %q", a.config().CustomTargetLanguages)
	}
	if slices.Contains(a.panel.targetLangs.Peek(), "Tiếng Việt") {
		t.Fatalf("panel targetLangs still contains removed language: %q", a.panel.targetLangs.Peek())
	}
}

func TestSettingsLocaleSwitchAndAIGenerate(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets(key, "sk-test"))
	a := h.a
	if err := tt.Click("外观与语言"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(locales.AppearanceSubTabLang()); err != nil {
		t.Fatalf("switch to Interface Language sub-tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("界面语言") || !tt.HasText("用 AI 生成新界面语言") {
		t.Fatalf("appearance tab missing language sections: %q", tt.Texts())
	}

	// Live switch to English and verify both settings and panel update in place.
	if err := tt.Click("切换 en"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.tt.Frame()
	if !tt.HasText("Appearance & Language") || !tt.HasText("Interface Language") {
		t.Fatalf("settings did not switch to English: %q", tt.Texts())
	}
	if !h.tt.HasText("Settings") || !h.tt.HasText("Translate") {
		t.Fatalf("panel did not switch to English: %q", h.tt.Texts())
	}

	// Switch back to Simplified Chinese.
	if err := tt.Click("Use zh-Hans"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.tt.Frame()
	if !tt.HasText("外观与语言") || !h.tt.HasText("设置") {
		t.Fatalf("did not switch back to zh-Hans: settings=%q panel=%q", tt.Texts(), h.tt.Texts())
	}

	// Mock AI stream to translate every batch cleanly while preserving placeholders.
	h.stream = func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
		var batch []struct {
			Key    string `json:"key"`
			Source string `json:"source"`
		}
		if err := json.Unmarshal([]byte(r.User), &batch); err != nil {
			return err
		}
		out := make(map[string]string, len(batch))
		for _, item := range batch {
			out[item.Key] = "[FR] " + item.Source
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		onDelta(string(raw))
		return nil
	}

	// Generate brand-new AI locale pack "fr": should save, hot-load, and switch immediately.
	a.settings.aiLocaleInput.Set("fr")
	a.startGenerateLocaleFromInput(a.settings)
	h.settle(func() bool { tt.Frame(); return !a.settings.aiLocaleBusy.Peek() })
	tt.Frame()
	h.tt.Frame()

	frPath := filepath.Join(a.dataDir, "locales", "fr.json")
	if _, err := os.Stat(frPath); err != nil {
		t.Fatalf("expected %s to exist: %v", frPath, err)
	}
	if !slices.Contains(locales.Catalog.Languages(), "fr") {
		t.Fatalf("fr not hot-loaded into locales.Catalog: %v", locales.Catalog.Languages())
	}
	if got := a.settings.uiChosenLocale.Peek(); got != "fr" {
		t.Fatalf("uiChosenLocale = %q, want fr", got)
	}
	if !tt.HasText("[FR] Appearance & Language") || !h.tt.HasText("[FR] Settings") {
		t.Fatalf("UI did not hot-switch to generated fr pack: settings=%q panel=%q", tt.Texts(), h.tt.Texts())
	}

	// Re-translating an already-loaded dynamic pack saves to disk and marks restart required.
	a.startGenerateLocalePack(a.settings, "fr", false)
	h.settle(func() bool { tt.Frame(); return !a.settings.aiLocaleBusy.Peek() })
	tt.Frame()
	if !a.snapshotPendingLocaleRestart()["fr"] {
		t.Fatalf("expected fr to be marked pending restart")
	}
	if !tt.HasText("[FR] Restart to apply") {
		t.Fatalf("expected restart badge after retranslate: %q", tt.Texts())
	}

	// Deleting the pack removes the file and resets chosen locale back to system.
	a.deleteLocalePack(a.settings, "fr")
	tt.Frame()
	h.tt.Frame()
	if _, err := os.Stat(frPath); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be deleted, stat err=%v", frPath, err)
	}
	if got := a.settings.uiChosenLocale.Peek(); got != "" {
		t.Fatalf("expected chosen locale reset to system after delete, got %q", got)
	}
}

func TestSettingsLocaleGenSurvivesCloseAndReopen(t *testing.T) {
	cfg := testConfig()
	h := newHarness(t, cfg, newSecrets("provider.openai", "sk"))
	a := h.a

	tt1 := ui.NewTester(a.settingsView, settingsWidth, 1800)
	h.mu.Lock()
	h.settingsTT = tt1
	h.mu.Unlock()
	tt1.SetLocale("zh-Hans")
	tt1.Frame()
	a.settings.sync(a, a.kernel.Snapshot())
	tt1.Frame()

	batchStarted := make(chan int, 64)
	batchRelease := make(chan struct{}, 64)
	var batchNum int
	var batchMu sync.Mutex

	h.stream = func(ctx context.Context, r core.ChatRequest, onDelta func(string)) error {
		batchMu.Lock()
		batchNum++
		n := batchNum
		batchMu.Unlock()
		batchStarted <- n
		select {
		case <-batchRelease:
		case <-ctx.Done():
			return ctx.Err()
		}
		var batch []struct {
			Key    string `json:"key"`
			Source string `json:"source"`
		}
		if err := json.Unmarshal([]byte(r.User), &batch); err != nil {
			return err
		}
		out := make(map[string]string, len(batch))
		for _, item := range batch {
			out[item.Key] = "[DE] " + item.Source
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		onDelta(string(raw))
		return nil
	}

	// Open Appearance tab in Settings #1 and start generating "de".
	a.settings.tab.Set(4)
	tt1.Frame()
	a.settings.aiLocaleInput.Set("de")
	a.startGenerateLocaleFromInput(a.settings)

	// 2-way bounded concurrency: two batches start concurrently right away.
	<-batchStarted
	<-batchStarted

	// Let 1 batch finish while Settings #1 is open; worker picks up batch 3.
	batchRelease <- struct{}{}
	<-batchStarted
	tt1.Frame()

	dePath := filepath.Join(a.dataDir, "locales", "de.json")
	dePartialPath := dePath + ".partial"
	if _, err := os.Stat(dePartialPath); err != nil {
		t.Fatalf("expected incremental checkpoint %s after first completed batch: %v", dePartialPath, err)
	}
	if _, err := os.Stat(dePath); !os.IsNotExist(err) {
		t.Fatalf("incomplete pack must not write final %s before completion, stat err=%v", dePath, err)
	}
	if slices.Contains(locales.Catalog.Languages(), "de") {
		t.Fatalf("incomplete pack 'de' should not be prematurely registered in locales.Catalog")
	}

	// Close Settings #1 cleanly (simulating settingsWin.OnClosed).
	h.mu.Lock()
	h.settingsTT = nil
	h.mu.Unlock()
	tt1.Close()
	a.settings = nil

	// Let another batch finish while Settings is CLOSED: job must keep running!
	batchRelease <- struct{}{}
	<-batchStarted
	job := a.snapshotLocaleJob()
	if !job.Busy || job.Batch < 2 {
		t.Fatalf("expected background job busy at batch >= 2, got %+v", job)
	}

	// Reopen Settings #2 and verify live progress is immediately attached.
	a.settings = newSettingsState(a)
	a.settings.tab.Set(4)
	tt2 := ui.NewTester(a.settingsView, settingsWidth, 1800)
	h.mu.Lock()
	h.settingsTT = tt2
	h.mu.Unlock()
	t.Cleanup(func() {
		h.mu.Lock()
		h.settingsTT = nil
		h.mu.Unlock()
		tt2.SetLocale("")
		tt2.Close()
	})
	tt2.SetLocale("zh-Hans")
	tt2.Frame()
	if !a.settings.aiLocaleBusy.Peek() {
		t.Fatalf("reopened settings should show aiLocaleBusy=true")
	}
	if got := a.settings.aiLocaleStatus.Peek(); !strings.Contains(got, "2/") {
		t.Fatalf("reopened settings should display live batch 2 progress, got %q", got)
	}

	// Release all remaining batches and confirm completion + hot-load.
	close(batchRelease)
	h.settle(func() bool { tt2.Frame(); return !a.settings.aiLocaleBusy.Peek() })
	tt2.Frame()
	if !slices.Contains(locales.Catalog.Languages(), "de") {
		t.Fatalf("completed 'de' pack not hot-loaded into locales.Catalog: %v", locales.Catalog.Languages())
	}
	if got := a.settings.uiChosenLocale.Peek(); got != "de" {
		t.Fatalf("expected reopened settings to switch to 'de', got %q", got)
	}
	if _, err := os.Stat(dePartialPath); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be cleaned up after completion, stat err=%v", dePartialPath, err)
	}
}

func TestSettingsLocaleCancelResumeAndRestartBanner(t *testing.T) {
	cfg := testConfig()
	h, tt := settingsHarness(t, cfg, newSecrets("provider.openai", "sk"))
	a := h.a
	a.settings.tab.Set(tabAppearance)
	tt.Frame()

	batchStarted := make(chan struct{}, 64)
	batchRelease := make(chan struct{}, 64)
	var totalCalls int
	var callMu sync.Mutex

	h.stream = func(ctx context.Context, r core.ChatRequest, onDelta func(string)) error {
		callMu.Lock()
		totalCalls++
		callMu.Unlock()
		select {
		case batchStarted <- struct{}{}:
		default:
		}
		select {
		case <-batchRelease:
		case <-ctx.Done():
			return ctx.Err()
		}
		var batch []struct {
			Key    string `json:"key"`
			Source string `json:"source"`
		}
		if err := json.Unmarshal([]byte(r.User), &batch); err != nil {
			return err
		}
		out := make(map[string]string, len(batch))
		for _, item := range batch {
			out[item.Key] = "[ES] " + item.Source
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		onDelta(string(raw))
		return nil
	}

	// Start generating "es", complete 1 batch, then cancel.
	a.settings.aiLocaleInput.Set("es")
	a.startGenerateLocaleFromInput(a.settings)
	<-batchStarted
	<-batchStarted
	batchRelease <- struct{}{}
	<-batchStarted
	a.cancelLocaleJob()
	h.settle(func() bool { tt.Frame(); return !a.settings.aiLocaleBusy.Peek() })
	tt.Frame()

	esPartial := filepath.Join(a.dataDir, "locales", "es.json.partial")
	if _, err := os.Stat(esPartial); err != nil {
		t.Fatalf("expected partial checkpoint %s after cancel: %v", esPartial, err)
	}
	if slices.Contains(locales.Catalog.Languages(), "es") {
		t.Fatalf("canceled 'es' must not be registered in locales.Catalog")
	}

	// Resume with onlyMissing=true: skips already-translated keys and hot-loads cleanly.
	callMu.Lock()
	callsBeforeResume := totalCalls
	callMu.Unlock()
	close(batchRelease)
	a.startGenerateLocalePack(a.settings, "es", true)
	h.settle(func() bool { tt.Frame(); return !a.settings.aiLocaleBusy.Peek() })
	tt.Frame()
	if !slices.Contains(locales.Catalog.Languages(), "es") {
		t.Fatalf("resumed 'es' should hot-load cleanly into locales.Catalog")
	}
	callMu.Lock()
	resumeCalls := totalCalls - callsBeforeResume
	callMu.Unlock()
	fullBatches := (len(locales.SourceEntries()) + 34) / 35
	if resumeCalls >= fullBatches {
		t.Fatalf("resume made %d batch calls, expected fewer than full %d (should reuse partial checkpoint)", resumeCalls, fullBatches)
	}

	// Re-translating an already-loaded pack marks NeedsRestart and shows Restart Now / Later banner.
	a.startGenerateLocalePack(a.settings, "es", false)
	h.settle(func() bool { tt.Frame(); return !a.settings.aiLocaleBusy.Peek() })
	tt.Frame()
	if !tt.HasText(locales.AppearanceRestartNowBtn()) || !tt.HasText(locales.AppearanceRestartLaterBtn()) {
		t.Fatalf("expected Restart Now / Later buttons in appearance tab: %q", tt.Texts())
	}
	if err := tt.Click(locales.AppearanceRestartNowBtn()); err != nil {
		t.Fatalf("click Restart Now: %v", err)
	}
	h.mu.Lock()
	relaunched := h.relaunched
	h.mu.Unlock()
	if relaunched != 1 {
		t.Fatalf("relaunched = %d, want 1", relaunched)
	}
	if err := tt.Click(locales.AppearanceRestartLaterBtn()); err != nil {
		t.Fatalf("click Later: %v", err)
	}
	tt.Frame()
	if tt.HasText(locales.AppearanceRestartLaterBtn()) {
		t.Fatalf("expected restart banner to hide after clicking Later")
	}
}

func TestSettingsBackgroundTaskSidebarAndDeferredLocaleSwitch(t *testing.T) {
	cfg := testConfig()
	h := newHarness(t, cfg, newSecrets("provider.openai", "sk"))
	a := h.a

	tt1 := ui.NewTester(a.settingsView, settingsWidth, 1800)
	h.mu.Lock()
	h.settingsTT = tt1
	h.mu.Unlock()
	tt1.SetLocale("zh-Hans")
	tt1.Frame()
	a.settings.sync(a, a.kernel.Snapshot())
	tt1.Frame()

	batchStarted := make(chan struct{}, 64)
	batchRelease := make(chan struct{}, 64)
	h.stream = func(ctx context.Context, r core.ChatRequest, onDelta func(string)) error {
		batchStarted <- struct{}{}
		select {
		case <-batchRelease:
		case <-ctx.Done():
			return ctx.Err()
		}
		var batch []struct {
			Key    string `json:"key"`
			Source string `json:"source"`
		}
		if err := json.Unmarshal([]byte(r.User), &batch); err != nil {
			return err
		}
		out := make(map[string]string, len(batch))
		for _, item := range batch {
			out[item.Key] = "[IT] " + item.Source
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		onDelta(string(raw))
		return nil
	}

	// Start generating "it" on Appearance tab, complete 1 batch, then switch to General tab (Tab 0).
	a.settings.tab.Set(tabAppearance)
	tt1.Frame()
	a.settings.aiLocaleInput.Set("it")
	a.startGenerateLocaleFromInput(a.settings)
	<-batchStarted
	<-batchStarted
	batchRelease <- struct{}{}
	<-batchStarted
	tt1.Frame()

	a.settings.tab.Set(tabGeneral)
	tt1.Frame()
	expectedTitle := locales.SettingsBgTaskLocale("italiano")
	if !tt1.HasText(expectedTitle) {
		t.Fatalf("expected sidebar background task card %q while on General tab, texts=%q", expectedTitle, tt1.Texts())
	}
	if err := tt1.Click(expectedTitle); err != nil {
		t.Fatalf("click sidebar background task card: %v", err)
	}
	tt1.Frame()
	if got := a.settings.tab.Peek(); got != tabAppearance {
		t.Fatalf("clicking sidebar task card switched to tab %d, want %d", got, tabAppearance)
	}

	// Close Settings #1 and let generation finish in the background while Settings is CLOSED.
	h.mu.Lock()
	h.settingsTT = nil
	h.mu.Unlock()
	tt1.Close()
	a.settings = nil
	close(batchRelease)

	h.settle(func() bool { return !a.snapshotLocaleJob().Busy })
	if !slices.Contains(locales.Catalog.Languages(), "it") {
		t.Fatalf("expected 'it' to be hot-loaded into locales.Catalog")
	}
	// UI language must NOT have switched abruptly while Settings was closed!
	if got := a.chosenLocale(); got != "" {
		t.Fatalf("expected deferred locale switch while Settings closed, but chosenLocale = %q", got)
	}

	// Reopen Settings #2 (landing on default tabGeneral): should smoothly apply queued 'it'.
	a.settings = newSettingsState(a)
	tt2 := ui.NewTester(a.settingsView, settingsWidth, 1800)
	h.mu.Lock()
	h.settingsTT = tt2
	h.mu.Unlock()
	t.Cleanup(func() {
		h.mu.Lock()
		h.settingsTT = nil
		h.mu.Unlock()
		tt2.SetLocale("")
		tt2.Close()
	})
	tt2.SetLocale("zh-Hans")
	tt2.Frame()
	if got := a.chosenLocale(); got != "it" {
		t.Fatalf("expected reopening Settings to apply queued locale 'it', got %q", got)
	}
}

func TestSettingsInteractiveBlocklistPicker(t *testing.T) {
	cfg := testConfig()
	h, tt := settingsHarness(t, cfg, newSecrets("provider.openai", "sk"))
	a := h.a
	h.desk.mu.Lock()
	h.desk.apps = []desktopApp{
		{ID: "com.apple.Safari", Name: "Safari 浏览器", Path: "/Applications/Safari.app", Running: true},
		{ID: "com.microsoft.VSCode", Name: "Visual Studio Code", Path: "/Applications/Visual Studio Code.app", Running: true},
		{ID: "com.apple.Terminal", Name: "终端", Path: "/System/Applications/Utilities/Terminal.app", Running: true},
		{ID: "com.1password.1password", Name: "1Password", Path: "/Applications/1Password.app", Running: false},
		{ID: "com.bitwarden.desktop", Name: "Bitwarden", Path: "/Applications/Bitwarden.app", Running: false},
		{ID: "com.tencent.xinWeChat", Name: "微信", Path: "/Applications/WeChat.app", Running: false},
	}
	h.desk.bundles = map[string]desktopApp{
		"/Applications/CustomTool.app": {ID: "dev.example.custom", Name: "CustomTool", Path: "/Applications/CustomTool.app"},
	}
	h.desk.mu.Unlock()
	h.mu.Lock()
	h.pickedPaths = []string{"/Applications/CustomTool.app"}
	h.mu.Unlock()

	if err := tt.Click("高级"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool { tt.Frame(); return len(a.settings.discoveredApps.Peek()) == 6 })
	tt.Frame()

	// Privacy quick-suggestions should surface installed password managers & Terminal.
	if !tt.HasText("+ 1Password") || !tt.HasText("+ Bitwarden") {
		t.Fatalf("expected privacy suggestions, got %q", tt.Texts())
	}
	if err := tt.Click("+ 1Password"); err != nil {
		t.Fatalf("click + 1Password: %v", err)
	}
	tt.Frame()
	if !slices.Contains(a.config().Blocklist, "com.1password.1password") {
		t.Fatalf("expected com.1password.1password in blocklist, got %q", a.config().Blocklist)
	}
	if !tt.HasText("1Password") {
		t.Fatalf("expected friendly name 1Password in blocklist rows: %q", tt.Texts())
	}

	// Open interactive picker, search for "Code", add VS Code, then toggle it off.
	if err := tt.Click("+ 添加应用"); err != nil {
		t.Fatalf("click + 添加应用: %v", err)
	}
	tt.Frame()
	if !tt.HasText("正在运行 (3)") || !tt.HasText("已安装应用") {
		t.Fatalf("expected Running and Installed groups in picker: %q", tt.Texts())
	}
	a.settings.blockSearch.Set("Code")
	tt.Frame()
	if !tt.HasText("Visual Studio Code") || tt.HasText("Safari 浏览器") {
		t.Fatalf("search filter did not narrow to Visual Studio Code: %q", tt.Texts())
	}
	if err := tt.Click("Visual Studio Code"); err != nil {
		t.Fatalf("click Visual Studio Code in picker: %v", err)
	}
	tt.Frame()
	if !slices.Contains(a.config().Blocklist, "com.microsoft.VSCode") {
		t.Fatalf("expected com.microsoft.VSCode in blocklist, got %q", a.config().Blocklist)
	}
	// Clicking again toggles removal.
	if err := tt.Click("Visual Studio Code"); err != nil {
		t.Fatalf("toggle off Visual Studio Code: %v", err)
	}
	tt.Frame()
	if slices.Contains(a.config().Blocklist, "com.microsoft.VSCode") {
		t.Fatalf("expected com.microsoft.VSCode removed after toggle, got %q", a.config().Blocklist)
	}

	// App picker dialog adds the inspected app bundle/executable ID.
	pickLabel := "选择应用…"
	if runtime.GOOS == "darwin" {
		pickLabel = "从访达选择…"
	}
	if err := tt.Click(pickLabel); err != nil {
		t.Fatalf("click %s: %v", pickLabel, err)
	}
	h.settle(func() bool { tt.Frame(); return slices.Contains(a.config().Blocklist, "dev.example.custom") })
	if !tt.HasText("CustomTool") {
		t.Fatalf("expected Finder-picked CustomTool in blocklist: %q", tt.Texts())
	}
}

func TestSettingsPanelSlots(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings

	// General tab no longer embeds the slot editor; open the dedicated「面板功能区」tab.
	if tt.HasText("面板顶栏预览") {
		t.Fatalf("General tab should not embed panel slots editor: %q", tt.Texts())
	}
	if err := tt.Click("面板功能区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.tab.Peek() != tabPanelSlots || !tt.HasText("4 / 9") || !tt.HasText("面板顶栏预览") || len(a.config().PanelSlots) != 4 {
		t.Fatalf("panel slots tab missing defaults: tab=%d len=%d texts=%q", st.tab.Peek(), len(a.config().PanelSlots), tt.Texts())
	}
	if slices.Contains(tt.Texts(), "恢复默认") {
		t.Fatalf("reset defaults button should be hidden when already at defaults: %q", tt.Texts())
	}
	if tt.HasText("数量上限") {
		t.Fatalf("max-slots cap picker should be removed: %q", tt.Texts())
	}

	// Add a 5th slot via the preview bar '+' button; it auto-selects for instant editing.
	if err := tt.Click("+ 添加功能区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.tt.Frame()
	if len(a.config().PanelSlots) != 5 || len(a.panel.slots.Peek()) != 5 || !tt.HasText("5 / 9") {
		t.Fatalf("adding 5th slot failed: cfg=%d panel=%d texts=%q", len(a.config().PanelSlots), len(a.panel.slots.Peek()), tt.Texts())
	}
	fifth := a.config().PanelSlots[4]
	if st.slotSelected.Peek() != fifth.ID {
		t.Fatalf("newly added slot not selected: got=%q want=%q", st.slotSelected.Peek(), fifth.ID)
	}

	// Instant-save rename via slotName signal + instant-save cross-tab chaining chip.
	st.slotName.Set("译文精修")
	tt.Frame()
	h.tt.Frame()
	if err := tt.Click("接着处理结果"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.tt.Frame()
	gotFifth := a.config().PanelSlots[4]
	if gotFifth.Name != "译文精修" || gotFifth.InputSource.Kind != core.InputSlotOutput || gotFifth.InputSource.FromSlotID != "slot.translate" {
		t.Fatalf("instant-saved 5th slot = %+v", gotFifth)
	}
	if !h.tt.HasText("译文精修") {
		t.Fatalf("panel header did not sync renamed slot: %q", h.tt.Texts())
	}
	if !tt.HasText("自动拿「翻译」最新生成的结果继续加工") {
		t.Fatalf("missing dynamic chaining description: %q", tt.Texts())
	}

	// Reorder left via ← button.
	if err := tt.Click("向左移动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.config().PanelSlots[3].ID != fifth.ID {
		t.Fatalf("move left failed: slot[3]=%+v", a.config().PanelSlots[3])
	}

	// Pin a flow from 「流水线与模板」 tab directly to the top bar.
	if err := tt.Click("流水线与模板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("钉到顶栏 论文截图精读"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().PanelSlots) != 6 || a.config().PanelSlots[4].FlowID != "builtin.ocr_academic" || a.config().PanelSlots[4].InputSource.Kind != core.InputScreenshot || a.config().PanelSlots[5].Kind != core.SlotKindLibrary {
		t.Fatalf("pinned image flow slot = %+v", a.config().PanelSlots)
	}

	// Switch back to「面板功能区」, fill up to fixed cap 9, verify 10th is blocked, trim to 1 (min-1 guard), then Reset Defaults.
	if err := tt.Click("面板功能区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for len(a.config().PanelSlots) < core.MaxPanelSlotsCap {
		a.addPanelSlot(st)
	}
	tt.Frame()
	if len(a.config().PanelSlots) != core.MaxPanelSlotsCap || !tt.HasText("9 / 9") {
		t.Fatalf("expected 9 slots at cap: len=%d", len(a.config().PanelSlots))
	}
	a.addPanelSlot(st)
	if len(a.config().PanelSlots) != core.MaxPanelSlotsCap {
		t.Fatalf("exceeded fixed cap 9: len=%d", len(a.config().PanelSlots))
	}
	for len(a.config().PanelSlots) > 1 {
		lastID := a.config().PanelSlots[len(a.config().PanelSlots)-1].ID
		a.deletePanelSlot(st, lastID)
	}
	tt.Frame()
	a.deletePanelSlot(st, a.config().PanelSlots[0].ID)
	if len(a.config().PanelSlots) != 1 {
		t.Fatalf("min-1 guard failed: len=%d", len(a.config().PanelSlots))
	}
	// First click on Reset Defaults asks for inline confirmation without resetting.
	if err := tt.Click("恢复默认"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().PanelSlots) != 1 || !tt.HasText("确认恢复") {
		t.Fatalf("first reset click should ask confirmation without resetting: len=%d texts=%q", len(a.config().PanelSlots), tt.Texts())
	}
	// Cancel keeps the existing 1 slot untouched.
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().PanelSlots) != 1 || tt.HasText("确认恢复") {
		t.Fatalf("cancel reset should keep slots untouched: len=%d", len(a.config().PanelSlots))
	}
	// Confirm resets to default 4 slots, hides Reset Defaults, and reveals 1-click Undo banner.
	if err := tt.Click("恢复默认"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认恢复"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().PanelSlots) != 4 || !tt.HasText("4 / 9") || !tt.HasText("撤销恢复") || slices.Contains(tt.Texts(), "恢复默认") {
		t.Fatalf("reset defaults failed: len=%d texts=%q", len(a.config().PanelSlots), tt.Texts())
	}
	// Clicking Undo restores the previous 1-slot configuration, hides Undo, and shows Reset Defaults again.
	if err := tt.Click("撤销恢复"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().PanelSlots) != 1 || tt.HasText("撤销恢复") || !slices.Contains(tt.Texts(), "恢复默认") {
		t.Fatalf("undo reset failed: len=%d texts=%q", len(a.config().PanelSlots), tt.Texts())
	}
	// Confirming reset again restores defaults cleanly and hides Reset Defaults.
	if err := tt.Click("恢复默认"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认恢复"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().PanelSlots) != 4 || !tt.HasText("4 / 9") || slices.Contains(tt.Texts(), "恢复默认") {
		t.Fatalf("second reset defaults failed: len=%d texts=%q", len(a.config().PanelSlots), tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("settings untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("settings static effects: %q", e)
	}
}

func TestSettingsPanelSlotRepurposeClearsOCRSwap(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings

	if err := tt.Click("面板功能区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// Repurpose the 3rd default slot (slot.ocr) to built-in translate via the flow picker.
	st.selectSlot("slot.ocr")
	tt.Frame()
	if !st.slotOCRSwap.Peek() {
		t.Fatalf("expected slot.ocr to start with AllowOCRSwap=true")
	}
	st.slotFlow.Set("快捷翻译")
	tt.Frame()
	h.tt.Frame()

	repurposed := a.config().PanelSlots[2]
	if repurposed.ID != "slot.ocr" || repurposed.FlowID != "builtin.translate" || repurposed.InputSource.Kind != core.InputShared || repurposed.AllowOCRSwap {
		t.Fatalf("repurposed slot.ocr = %+v, want builtin.translate + shared + allowOCRSwap=false", repurposed)
	}
	if st.slotOCRSwap.Peek() {
		t.Fatalf("st.slotOCRSwap should be false after repurposing to text flow")
	}
	if got := slotDisplayName(repurposed, st.flows.Peek()); got != "翻译" {
		t.Fatalf("slotDisplayName(repurposed slot.ocr) = %q, want 翻译", got)
	}
	if tt.HasText("允许切换图像流水线") {
		t.Fatalf("AllowOCRSwap switch should be hidden for repurposed text slot: %q", tt.Texts())
	}

	// Turning on AllowOCRSwap via InputScreenshot and switching back to InputShared must clear AllowOCRSwap.
	st.selectSlot("slot.translate")
	tt.Frame()
	if err := tt.Click("框选截图"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st.slotOCRSwap.Set(true)
	tt.Frame()
	if !a.config().PanelSlots[0].AllowOCRSwap {
		t.Fatalf("expected AllowOCRSwap=true on screenshot input source")
	}
	if err := tt.Click("跟随主原文"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.config().PanelSlots[0].AllowOCRSwap || st.slotOCRSwap.Peek() {
		t.Fatalf("switching back to InputShared left AllowOCRSwap stale: cfg=%v signal=%v", a.config().PanelSlots[0].AllowOCRSwap, st.slotOCRSwap.Peek())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("settings untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("settings static effects: %q", e)
	}
}

func TestVersionMatchesManifestAndLLMsTxt(t *testing.T) {
	if version == "" || !strings.Contains(string(mygoManifestJSON), `"version": "`+version+`"`) {
		t.Fatalf("version %q does not match mygo.json", version)
	}
	if !strings.Contains(llmsTxt, "ayuilos/myaoi") || !strings.Contains(llmsTxt, "PolyForm Noncommercial 1.0.0") {
		t.Fatalf("embedded llms.txt missing expected metadata")
	}
}

func TestSettingsAboutUpdatesAndAIManual(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings

	checked := 0
	autoChk := true
	autoDl := false
	prerelease := false
	a.checkUpdates = func() { checked++ }
	a.autoChecks = func() bool { return autoChk }
	a.setAutoChecks = func(on bool) { autoChk = on }
	a.autoDownloads = func() bool { return autoDl }
	a.setAutoDownloads = func(on bool) { autoDl = on }
	a.availableUpdate = func() string { return "0.3.0" }
	a.setPrereleases = func(on bool) { prerelease = on }
	st.availableUpdate.Set("0.3.0")

	if err := tt.Click("关于喵译"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.tab.Peek() != tabAbout || !tt.HasText("当前版本 v"+version) || !tt.HasText("发现新版本：v0.3.0") {
		t.Fatalf("about tab missing version/update info: tab=%d texts=%q", st.tab.Peek(), tt.Texts())
	}

	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	if checked != 1 {
		t.Fatalf("checkUpdates calls = %d, want 1", checked)
	}

	st.betaUpdates.Set(true)
	tt.Frame()
	if !a.config().BetaUpdates || !prerelease {
		t.Fatalf("betaUpdates not persisted/applied: cfg=%v hook=%v", a.config().BetaUpdates, prerelease)
	}

	if err := tt.Click("复制给 AI"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.clip.text != llmsTxt || !tt.HasText("已复制 ✓") {
		t.Fatalf("copy AI manual failed: clipLen=%d want=%d texts=%q", len(h.clip.text), len(llmsTxt), tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("settings untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("settings static effects: %q", e)
	}
}

func TestSettingsPanelSlotsDragReorder(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings

	st.tab.Set(tabPanelSlots)
	tt.Frame()

	// Initial order: [slot.translate, slot.rewrite, slot.ocr, slot.flow]
	if got := a.config().PanelSlots; len(got) < 3 || got[0].ID != "slot.translate" || got[2].ID != "slot.ocr" {
		t.Fatalf("unexpected initial slots: %+v", got)
	}

	r0, ok := tt.Find("配置功能区 翻译")
	if !ok {
		t.Fatalf("could not find pill 翻译: %q", tt.Texts())
	}
	r2, ok := tt.Find("配置功能区 截图识别")
	if !ok {
		t.Fatalf("could not find pill 截图识别: %q", tt.Texts())
	}

	from := ui.Point{X: r0.X + r0.W/2, Y: r0.Y + r0.H/2}
	to := ui.Point{X: r2.X + r2.W/2, Y: r2.Y + r2.H/2}
	tt.Drag(from, to)
	tt.Advance(400 * time.Millisecond)

	got := a.config().PanelSlots
	if got[0].ID == "slot.translate" {
		t.Fatalf("expected slot.translate to move right after drag, still at index 0: %+v", got)
	}
	if st.slotDragID.Peek() != "" {
		t.Errorf("slotDragID not cleared after drag: %q", st.slotDragID.Peek())
	}
	if st.slotDragDX.Peek() != 0 {
		t.Errorf("slotDragDX not cleared after drag: %v", st.slotDragDX.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("settings untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("settings static effects: %q", e)
	}
}

func TestSettingsFlowSavedNoticeUsesDynamicFlowListSlot(t *testing.T) {
	cfg := testConfig()
	// Put the flow-list slot at index 0 (⌘1) instead of index 3 (⌘4).
	cfg.PanelSlots = []core.PanelSlot{
		{ID: "slot.flows", Name: "流水线", Kind: core.SlotKindLibrary, InputSource: core.SlotInputSource{Kind: core.InputShared}},
		{ID: "slot.translate", Name: "翻译", Kind: core.SlotKindFlow, FlowID: "builtin.translate", InputSource: core.SlotInputSource{Kind: core.InputShared}},
	}
	h, tt := settingsHarness(t, cfg, newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings

	a.settings.open(a, tabTemplates, newTemplateID)
	tt.Frame()
	st.tName.Set("动态提示测试")
	st.fStages.Peek()[0].steps.Peek()[0].prompt.Set("Translate:\n{{prev}}")
	a.saveFlow(st)
	tt.Frame()
	wantKey := ui.ShortcutText(ui.Cmd, ui.Key1)
	if got := st.tStatus.Peek(); got != locales.FlowsSavedNotice(wantKey) {
		t.Fatalf("tStatus = %q, want %q", got, locales.FlowsSavedNotice(wantKey))
	}

	// Remove the flow-list slot from the top bar: saving shows the unpinned notice.
	if err := a.kernel.SetPanelSlots([]core.PanelSlot{
		{ID: "slot.translate", Name: "翻译", Kind: core.SlotKindFlow, FlowID: "builtin.translate", InputSource: core.SlotInputSource{Kind: core.InputShared}},
	}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.saveFlow(st)
	tt.Frame()
	if got := st.tStatus.Peek(); got != locales.FlowsSavedNoticeUnpinned() {
		t.Fatalf("tStatus unpinned = %q, want %q", got, locales.FlowsSavedNoticeUnpinned())
	}
}

// Holding Cmd shows a keycap in every sidebar item: it must not change the
// height of the item, nor move anything under it.
func TestSettingsSidebarNoHeightJitterOnCmd(t *testing.T) {
	_, tt := settingsHarness(t, testConfig(), newSecrets())
	tt.Frame()
	names := append(append([]string(nil), tabLabels()...), "v"+version+" · "+platformName())
	type box struct{ y, h float32 }
	measure := func() map[string]box {
		out := map[string]box{}
		for _, n := range names {
			r, ok := tt.Find(n)
			if !ok {
				t.Fatalf("no %q in %q", n, tt.Texts())
			}
			out[n] = box{r.Y, r.H}
		}
		return out
	}
	before := measure()
	tt.HoldModifiers(ui.Cmd)
	tt.Frame()
	held := measure()
	for _, n := range names {
		if held[n] != before[n] {
			t.Errorf("%q moved with Cmd held: %+v -> %+v", n, before[n], held[n])
		}
	}
	badge, ok := tt.Find(ui.ShortcutText(ui.Cmd, ui.Key1))
	if !ok {
		t.Fatalf("no keycap while Cmd held: %q", tt.Texts())
	}
	first := before[tabLabels()[0]]
	if badge.Y < first.y-8 || badge.Y+badge.H > first.y+first.h+8 {
		t.Errorf("keycap %+v outside the first item %+v", badge, first)
	}
	tt.HoldModifiers(0)
	tt.Frame()
	after := measure()
	for _, n := range names {
		if after[n] != before[n] {
			t.Errorf("%q did not return after Cmd released: %+v -> %+v", n, before[n], after[n])
		}
	}
}

func TestSettingsProviderKindSwitchClearsCatalogURLAndName(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	a := h.a
	st := a.settings
	st.open(a, tabProviders, "")
	tt.Frame()

	a.startNewProvider(st)
	tt.Frame()
	st.pKind.Set(localizedKindName(kindCustom))
	tt.Frame()
	a.applySettingsCatalogProvider(st, catalogProvider{
		ID:   "groq",
		Name: "Groq",
		API:  "https://api.groq.com/openai/v1",
	})
	tt.Frame()

	// Switching pKind away from a catalog-filled kindCustom must reset URL & Name.
	st.pKind.Set(localizedKindName(kindDeepseek))
	tt.Frame()
	if got := st.pBase.Peek(); got != kindBaseURL(kindDeepseek) {
		t.Fatalf("pBase = %q, want %q", got, kindBaseURL(kindDeepseek))
	}
	if strings.Contains(st.pName.Peek(), "Groq") {
		t.Fatalf("stale catalog name remained: %q", st.pName.Peek())
	}

	// Re-applying a same-kind gateway while editing must not leave pLoadingEditor armed.
	a.startNewProviderFromGateway(st, localGateway{
		Kind:    kindOllama,
		Name:    "Ollama",
		BaseURL: core.OllamaDefaultBaseURL,
	})
	tt.Frame()
	a.startNewProviderFromGateway(st, localGateway{
		Kind:    kindOllama,
		Name:    "Ollama",
		BaseURL: core.OllamaDefaultBaseURL,
	})
	tt.Frame()
	if st.pLoadingEditor {
		t.Fatal("pLoadingEditor remained armed after same-kind gateway apply")
	}
}

func TestSettingsDynamicIslandAppearanceTab(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets())
	a := h.a
	st := a.settings
	st.open(a, tabAppearance, "")
	st.appearanceSubTab.Set(1)
	tt.Frame()

	if err := a.kernel.SetDynamicIsland(core.DynamicIslandModeFloating, true); err != nil {
		t.Fatalf("SetDynamicIsland: %v", err)
	}
	tt.Frame()
	if got := st.diMode.Peek(); got != 1 {
		t.Fatalf("diMode = %d, want 1 (floating)", got)
	}
	if !st.diAlwaysShow.Peek() {
		t.Fatal("diAlwaysShow should sync to true")
	}
	if !st.diEnabled.Peek() {
		t.Fatal("diEnabled should be true while mode is not off")
	}
	if err := a.kernel.SetDynamicIsland(core.DynamicIslandModeOff, true); err != nil {
		t.Fatalf("SetDynamicIsland off: %v", err)
	}
	tt.Frame()
	if st.diEnabled.Peek() {
		t.Fatal("diEnabled should flip to false when mode is off")
	}
	if err := a.kernel.SetDynamicIsland(core.DynamicIslandModeAuto, true); err != nil {
		t.Fatalf("SetDynamicIsland auto: %v", err)
	}
	tt.Frame()
	if !st.diEnabled.Peek() {
		t.Fatal("diEnabled should flip back to true when mode is auto")
	}
	// Exercise all 3 Appearance sub-tabs and verify zero untracked reads or static effects.
	for _, sub := range []int{0, 1, 2} {
		st.appearanceSubTab.Set(sub)
		tt.Frame()
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("appearance tab untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("appearance tab static effects: %v", se)
	}
}

func TestSettingsAppearanceStudioThemesGlassAndAI(t *testing.T) {
	cfg := testConfig()
	h, tt := settingsHarness(t, cfg, newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings
	st.open(a, tabAppearance, "")
	tt.Frame()

	// Default landing sub-tab is 0 (Theme & Glass).
	if got := st.appearanceSubTab.Peek(); got != 0 {
		t.Fatalf("default appearanceSubTab = %d, want 0", got)
	}

	// Click Cerulean preset card.
	if err := tt.Click(locales.AppearancePresetCeruleanName()); err != nil {
		t.Fatalf("click Cerulean preset: %v", err)
	}
	tt.Frame()
	if got := a.config().ThemePreset; got != core.ThemePresetCerulean {
		t.Fatalf("ThemePreset = %q, want cerulean", got)
	}

	// Apply custom accent hex and save as custom theme.
	st.customAccentHex.Set("#2B8A6E")
	if err := tt.Click(locales.AppearanceApplyAccentBtn()); err != nil {
		t.Fatalf("click apply accent: %v", err)
	}
	tt.Frame()
	if got := a.config().ThemePreset; got != core.ThemePresetCustom {
		t.Fatalf("ThemePreset after custom accent = %q, want custom", got)
	}
	if got := a.config().CustomAccent; got != "#2B8A6E" {
		t.Fatalf("CustomAccent = %q, want #2B8A6E", got)
	}
	st.customThemeName.Set("Forest Studio")
	if err := tt.Click(locales.AppearanceSaveThemeBtn()); err != nil {
		t.Fatalf("click save theme: %v", err)
	}
	tt.Frame()
	if len(a.config().CustomThemes) != 1 || a.config().CustomThemes[0].Name != "Forest Studio" {
		t.Fatalf("expected saved custom theme, got %+v", a.config().CustomThemes)
	}
	savedID := a.config().CustomThemes[0].ID

	// AI Theme Composer: draft -> auto-preview -> revert -> re-draft -> save.
	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		onDelta(`{"name":"深夜松烟","sub":"护眼","accent":"#3B7A57","mode":"dark","glassMaterial":"clear","glassFrost":"dense","cornerRadius":12,"fontFamily":"serif","motionStyle":"minimal"}`)
		return nil
	}
	st.aiThemePrompt.Set("深夜松烟护眼")
	a.startDraftTheme(st)
	h.settle(func() bool { tt.Frame(); return !st.aiThemeBusy.Peek() })
	tt.Frame()
	if a.config().Theme != 1 || a.config().GlassMaterial != core.GlassMaterialClear || a.config().CornerRadius != 12 || a.config().FontFamily != core.FontFamilySerif || a.config().MotionStyle != core.MotionStyleMinimal {
		t.Fatalf("AI theme preview did not apply expected config: %+v", a.config())
	}

	// Revert restores pre-AI snapshot (savedID).
	a.revertAIThemeDraft(st)
	tt.Frame()
	if a.config().ThemePreset != savedID {
		t.Fatalf("after revert ThemePreset = %q, want %q", a.config().ThemePreset, savedID)
	}

	// Switch to Sub-tab 1 (Typography & Motion) and mutate controls.
	st.appearanceSubTab.Set(1)
	tt.Frame()
	st.radiusIdx.Set(0)
	st.densityIdx.Set(2)
	st.panelWidthIdx.Set(2)
	st.motionIdx.Set(2)
	tt.Frame()
	if a.config().CornerRadius != 4 || a.config().UIDensity != core.UIDensityRoomy || a.config().PanelWidthMode != core.PanelWidthWide || a.config().MotionStyle != core.MotionStyleOff {
		t.Fatalf("typography/motion watchers did not persist: r=%d d=%s w=%s m=%s",
			a.config().CornerRadius, a.config().UIDensity, a.config().PanelWidthMode, a.config().MotionStyle)
	}

	// Verify colored tray icon renderer produces a valid PNG for non-Kaki themes.
	pngBytes := renderColoredTrayPNG(trayTemplatePNG, core.BuiltinThemes()[1].Light.Grad)
	if len(pngBytes) < 100 {
		t.Fatalf("renderColoredTrayPNG returned unexpectedly short PNG: %d bytes", len(pngBytes))
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("appearance studio untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("appearance studio static effects: %v", se)
	}
}

func TestSettingsAppearanceGlassMountGuardAndAIDraftCancelRace(t *testing.T) {
	// Mounting Settings > Appearance when GlassMaterial is a cross-platform value ("mica")
	// must NOT silently mutate config.json on mount.
	cfg := testConfig()
	cfg.GlassMaterial = core.GlassMaterialMica
	h, tt := settingsHarness(t, cfg, newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings
	st.open(a, tabAppearance, "")
	tt.Frame()
	if got := a.config().GlassMaterial; got != core.GlassMaterialMica {
		t.Fatalf("opening Settings > Appearance mutated GlassMaterial from mica to %q", got)
	}

	// AI Theme Studio cancellation & generation race: canceling request #1 must prevent it
	// from applying after cancel or clobbering request #2's busy state.
	req1Ready := make(chan struct{})
	req1Finish := make(chan struct{})
	req2Release := make(chan struct{})
	callNum := 0
	h.stream = func(ctx context.Context, _ core.ChatRequest, onDelta func(string)) error {
		callNum++
		if callNum == 1 {
			close(req1Ready)
			<-req1Finish
			// Simulate finishing with err == nil right after cancellation.
			onDelta(`{"name":"Stale","accent":"#AA1111","mode":"dark","light":{"background":"#F5EFEA","surface":"#FFFBF8"},"dark":{"background":"#181210","surface":"#241A16"}}`)
			return nil
		}
		<-req2Release
		onDelta(`{"name":"Fresh","accent":"#2B7A56","mode":"light","light":{"background":"#EFF5F0","surface":"#F9FCF9"},"dark":{"background":"#0F1814","surface":"#17241D"}}`)
		return nil
	}

	st.aiThemePrompt.Set("req1")
	a.startDraftTheme(st)
	<-req1Ready
	a.cancelDraftTheme(st)
	st.aiThemePrompt.Set("req2")
	a.startDraftTheme(st)
	close(req1Finish)
	tt.Frame()
	if !st.aiThemeBusy.Peek() {
		t.Fatal("stale canceled request #1 clobbered active request #2 busy state")
	}

	close(req2Release)
	h.settle(func() bool { tt.Frame(); return !st.aiThemeBusy.Peek() })
	tt.Frame()

	// Live preview must preserve the full AI Light & Dark palettes (not generic #FFFFFF surface).
	active := core.ResolveActiveTheme(a.config())
	if active.Name != "Fresh" || active.Light.Background != "#EFF5F0" || active.Light.Surface != "#F9FCF9" {
		t.Fatalf("AI live preview did not preserve full Light palette: %+v", active)
	}
}
