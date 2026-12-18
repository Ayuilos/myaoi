package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo/ui"
)

func TestPanelSerialFlowAndStepInspector(t *testing.T) {
	cfg := testConfig()
	cfg.Flows = []core.Flow{{
		ID:          "custom.serial3",
		Name:        "清理并翻译",
		Description: "去首尾空格、合并硬换行后翻译",
		Input:       core.MediaText,
		Enabled:     true,
		Stages: []core.FlowStage{
			{ID: "s1", Steps: []core.FlowStep{{ID: "trim", Name: "去空格", Block: "transform", Config: map[string]any{"op": "trim"}}}},
			{ID: "s2", Steps: []core.FlowStep{{ID: "unwrap", Name: "去断行", Block: "transform", Config: map[string]any{"op": "unwrap_lines"}}}},
			{ID: "s3", Steps: []core.FlowStep{{ID: "tr", Name: "学术译文", Block: "translate"}}},
		},
	}}
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.reply = "最终中文译文"
	h.a.panel.input.Set("  Hello hard\nwrapped world  ")
	h.a.useTemplate("custom.serial3")
	h.idle()

	tt := h.tt
	if !tt.HasText("最终中文译文") || !tt.HasText("① 去空格 ✓") || !tt.HasText("② 去断行 ✓") || !tt.HasText("③ 学术译文 ✓") {
		t.Fatalf("serial step pills or result missing: %q", tt.Texts())
	}
	if reqs := h.requests(); len(reqs) != 1 || reqs[0].User != "Hello hard wrapped world" {
		t.Fatalf("expected unwrapped input sent to translate, got %+v", reqs)
	}
	// Clicking an intermediate step opens its output preview.
	if err := tt.Click("② 去断行 ✓"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Hello hard wrapped world") || !tt.HasText("复制步骤") {
		t.Errorf("intermediate inspector missing: %q", tt.Texts())
	}
	// Cmd+C still copies the final result.
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != "最终中文译文" {
		t.Errorf("clipboard = %q, want 最终中文译文", tt.Clipboard())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestPanelHybridParallelLayout(t *testing.T) {
	cfg := testConfig()
	cfg.Flows = []core.Flow{
		{
			ID: "custom.partial_fail", Name: "部分失败测试", Description: "两路并发", Input: core.MediaText, Enabled: true,
			Stages: []core.FlowStage{{ID: "p", Steps: []core.FlowStep{
				{ID: "bad", Name: "分支甲", Block: "prompt", Config: map[string]any{"prompt": "FAIL\n{{prev}}"}},
				{ID: "good", Name: "分支乙", Block: "prompt", Config: map[string]any{"prompt": "GOOD\n{{prev}}"}},
			}}},
		},
		{
			ID: "custom.triple", Name: "三路并发", Description: "三路标签视图", Input: core.MediaText, Enabled: true,
			Stages: []core.FlowStage{{ID: "p", Steps: []core.FlowStep{
				{ID: "b1", Name: "译文", Block: "prompt", Config: map[string]any{"prompt": "B1\n{{prev}}"}},
				{ID: "b2", Name: "要点", Block: "prompt", Config: map[string]any{"prompt": "B2\n{{prev}}"}},
				{ID: "b3", Name: "术语", Block: "prompt", Config: map[string]any{"prompt": "B3\n{{prev}}"}},
			}}},
		},
	}
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.stream = func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
		switch {
		case strings.Contains(r.System, "professional translator"):
			onDelta("译文分支输出")
		case strings.Contains(r.User, "bullet points"):
			onDelta("核心要点分支输出")
		case strings.Contains(r.User, "FAIL"):
			return errors.New("分支超时")
		case strings.Contains(r.User, "GOOD"):
			onDelta("成功分支内容")
		case strings.Contains(r.User, "B1"):
			onDelta("第一路输出")
		case strings.Contains(r.User, "B2"):
			onDelta("第二路输出")
		case strings.Contains(r.User, "B3"):
			onDelta("第三路输出")
		default:
			onDelta("默认输出")
		}
		return nil
	}

	tt := h.tt
	h.a.panel.input.Set("Long article text.")
	h.a.useTemplate("builtin.parallel_summary")
	h.idle()

	// 2 branches default to 12b side-by-side split: both outputs are visible simultaneously.
	if !tt.HasText("译文分支输出") || !tt.HasText("核心要点分支输出") || !tt.HasText("2 个分支") || !tt.HasText("标签视图") {
		t.Fatalf("2-branch split layout missing elements: %q", tt.Texts())
	}
	// Individual branch copy copies branch 2 directly.
	tt.SetClipboard("")
	if err := tt.Click("复制 核心要点"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.Clipboard() != "核心要点分支输出" {
		t.Errorf("branch copy = %q, want 核心要点分支输出", tt.Clipboard())
	}
	// Arrow key switches focused branch back to 0 and Cmd+C copies focused branch.
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != "译文分支输出" {
		t.Errorf("focused branch Cmd+C = %q, want 译文分支输出", tt.Clipboard())
	}
	// Toggle 12b split -> 12a tabs -> back to 12b split.
	if err := tt.Click("标签视图"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("并排对比") || !tt.HasText("译文分支输出") || tt.HasText("核心要点分支输出") {
		t.Fatalf("tabs mode should show only focused branch: %q", tt.Texts())
	}
	tt.Key(ui.Alt, ui.KeyRight)
	tt.Frame()
	if !tt.HasText("核心要点分支输出") {
		t.Errorf("Alt+Right did not switch to branch 2 in tabs mode: %q", tt.Texts())
	}
	if err := tt.Click("并排对比"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("译文分支输出") || !tt.HasText("核心要点分支输出") {
		t.Errorf("switching back to split did not show both branches: %q", tt.Texts())
	}

	// Partial failure tolerance: failed branch shows inline error, succeeded branch stays copyable.
	h.a.useTemplate("custom.partial_fail")
	h.idle()
	if !tt.HasText("错误：分支超时") || !tt.HasText("成功分支内容") {
		t.Fatalf("partial failure view missing error or good output: %q", tt.Texts())
	}
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != "成功分支内容" {
		t.Errorf("partial failure Cmd+C = %q, want 成功分支内容", tt.Clipboard())
	}

	// 3 branches auto-use 12a tabs without split toggle.
	h.a.useTemplate("custom.triple")
	h.idle()
	if !tt.HasText("3 个分支") || tt.HasText("标签视图") || tt.HasText("并排对比") {
		t.Fatalf("3-branch flow should force tabs mode without split toggle: %q", tt.Texts())
	}
	if !tt.HasText("第一路输出") || tt.HasText("第二路输出") {
		t.Fatalf("3-branch initial tab wrong: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if !tt.HasText("第二路输出") {
		t.Errorf("3-branch KeyRight failed: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if !tt.HasText("第三路输出") {
		t.Errorf("3-branch second KeyRight failed: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestPanelOCRFlowSwitchAndEditRerun(t *testing.T) {
	cfg := testConfig()
	cfg.OCRFlowID = "builtin.ocr_academic"
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	ocrCalls := 0
	h.desk.capture = []byte("png-paper")
	h.desk.ocr = "We propose a local-\nfirst attention mechanism."
	h.stream = func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
		h.mu.Lock()
		h.reqs = append(h.reqs, r)
		h.mu.Unlock()
		if strings.Contains(r.User, "academic") {
			onDelta("学术译文：" + strings.TrimSpace(r.User[strings.LastIndex(r.User, "\n")+1:]))
		} else {
			onDelta("核心要点：" + strings.TrimSpace(r.User[strings.LastIndex(r.User, "\n")+1:]))
		}
		return nil
	}
	origOCR := h.desk.ocr
	h.a.kernel = nil
	// Re-open kernel with counting OCR callback.
	k, err := core.NewWithConfig(cfg, core.Options{
		DataDir: t.TempDir(),
		Secrets: h.secrets,
		SystemOCR: func(context.Context, []byte) (string, error) {
			ocrCalls++
			return origOCR, nil
		},
		Stream: h.stream,
	})
	if err != nil {
		t.Fatal(err)
	}
	h.a = newApp(k, h.desk, h.clip)
	h.a.hide = func() { h.hidden++; h.visible = false }
	h.a.show = func() { h.shown++; h.visible = true }
	h.a.visible = func() bool { return h.visible }
	h.tt = ui.NewTester(h.a.panelView, panelWidth, panelHeight)
	t.Cleanup(func() { h.tt.SetLocale("") })
	h.tt.SetLocale("")
	h.tt.SetLocale("zh-Hans")
	h.tt.Frame()
	h.a.panel.sync(h.a, h.a.kernel.Snapshot())
	h.tt.Frame()

	h.a.startCapture()
	h.settle(func() bool { return h.a.panel.input.Peek() != "" && !h.a.panel.busy.Peek() })

	if ocrCalls != 1 {
		t.Fatalf("ocrCalls = %d, want 1", ocrCalls)
	}
	if !h.tt.HasText("学术译文：We propose a localfirst attention mechanism.") || !h.tt.HasText("核心要点：We propose a localfirst attention mechanism.") {
		t.Fatalf("academic OCR flow outputs missing: %q", h.tt.Texts())
	}
	// Editing recognized text and pressing Enter re-runs downstream stages without re-calling SystemOCR.
	h.a.panel.input.Set("Edited abstract sentence.")
	h.a.run()
	h.idle()
	if ocrCalls != 1 {
		t.Errorf("edited OCR rerun called SystemOCR again (%d times)", ocrCalls)
	}
	if !h.tt.HasText("学术译文：Edited abstract sentence.") || !h.tt.HasText("核心要点：Edited abstract sentence.") {
		t.Errorf("edited rerun outputs missing: %q", h.tt.Texts())
	}
}

func TestSettingsFlowComposerAndDryRun(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings

	// 1. General tab default OCR flow selector persists via SetOCRFlow.
	st.ocrFlowName.Set("论文截图精读")
	tt.Frame()
	if got := a.config().OCRFlowID; got != "builtin.ocr_academic" {
		t.Fatalf("OCRFlowID = %q, want builtin.ocr_academic", got)
	}

	// 2. Switch to 「流水线与模板」 tab and test filters + visual presentation (no serial/parallel text badges).
	if err := tt.Click("流水线与模板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("论文截图精读") || !tt.HasText("长文速读（译文 ∥ 要点）") {
		t.Fatalf("built-in flows missing in settings list: %q", tt.Texts())
	}
	if tt.HasText("串+并") || tt.HasText("串联") || tt.HasText("并联") {
		t.Errorf("settings flow list should not show serial/parallel text badges: %q", tt.Texts())
	}
	// Quick copy button directly on built-in list card duplicates it into an editable custom flow.
	if err := tt.Click("复制 论文截图精读"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.tBuiltin.Peek() || st.tName.Peek() != "论文截图精读（副本）" {
		t.Fatalf("list quick-copy failed: builtin=%v name=%q", st.tBuiltin.Peek(), st.tName.Peek())
	}
	if tt.HasText("路并联") || tt.HasText("· 串联") {
		t.Errorf("stage editor should not emphasize serial/parallel in text: %q", tt.Texts())
	}
	if err := tt.Click("← 返回列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st.tplFilter.Set(3) // 截图
	tt.Frame()
	if !tt.HasText("论文截图精读") || tt.HasText("双语气改写（正式 ∥ 简洁）") {
		t.Fatalf("image filter failed: %q", tt.Texts())
	}
	st.tplFilter.Set(0)
	tt.Frame()

	// 2b. "+ 新建" opens the clean manual editor directly with AI composer collapsed.
	if err := tt.Click("+ 新建"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.aiComposeMode.Peek() || st.aiPanelOpen.Peek() || !tt.HasText("流水线名称") || !tt.HasText("✦ 用 AI 辅助") || tt.HasText("描述你的需求") {
		t.Fatalf("manual new flow should open clean editor without AI composer expanded: compose=%v panel=%v texts=%q", st.aiComposeMode.Peek(), st.aiPanelOpen.Peek(), tt.Texts())
	}
	if err := tt.Click("← 返回列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// 3. Open focused AI Flow Composer, test example chip & switch-to-manual, then run single-turn & multi-turn refinement.
	if err := tt.Click("✦ 用 AI 组合流水线"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !st.aiComposeMode.Peek() || !tt.HasText("描述你想要的处理流程") || !tt.HasText("改为手动编辑") || tt.HasText("流水线名称") || tt.HasText("✓ 保存流水线") {
		t.Fatalf("AI compose button should open focused AI creation view: compose=%v texts=%q", st.aiComposeMode.Peek(), tt.Texts())
	}
	if err := tt.Click("先去掉 PDF 断行，再同时输出中文译文和 3 条核心要点"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.aiAsk.Peek() != "先去掉 PDF 断行，再同时输出中文译文和 3 条核心要点" {
		t.Fatalf("example chip did not populate aiAsk: %q", st.aiAsk.Peek())
	}
	if err := tt.Click("改为手动编辑"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.aiComposeMode.Peek() || st.aiPanelOpen.Peek() || !tt.HasText("流水线名称") {
		t.Fatalf("switch to manual editor failed: compose=%v panel=%v texts=%q", st.aiComposeMode.Peek(), st.aiPanelOpen.Peek(), tt.Texts())
	}
	if err := tt.Click("← 返回列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("✦ 用 AI 组合流水线"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.reply = `{"id":"custom.paper_notes","name":"论文速读","description":"先去断行再翻译","input":"text","enabled":true,"stages":[{"id":"s1","steps":[{"id":"clean","name":"去断行","block":"transform","config":{"op":"unwrap_lines"}}]},{"id":"s2","steps":[{"id":"zh","name":"中文译文","block":"translate"}]}]}`
	st.aiAsk.Set("先去断行再翻译成中文")
	a.draftFlow(st)
	h.settle(func() bool { tt.Frame(); return st.tName.Peek() == "论文速读" })
	if st.aiComposeMode.Peek() || !st.aiPanelOpen.Peek() || st.aiAsk.Peek() != "" || !tt.HasText("更新流水线") || !tt.HasText("流水线名称") {
		t.Fatalf("after AI draft generation should transition into editor with AI refine open: compose=%v panel=%v ask=%q texts=%q", st.aiComposeMode.Peek(), st.aiPanelOpen.Peek(), st.aiAsk.Peek(), tt.Texts())
	}
	if len(st.fStages.Peek()) != 2 {
		t.Fatalf("expected 2 stages after turn 1, got %d", len(st.fStages.Peek()))
	}

	// Turn 2: incremental update sends current flow JSON to DraftFlow.
	h.reply = `{"id":"custom.paper_notes","name":"论文速读加强版","description":"去断行后并联译文与要点","input":"text","enabled":true,"stages":[{"id":"s1","steps":[{"id":"clean","name":"去断行","block":"transform","config":{"op":"unwrap_lines"}}]},{"id":"s2","steps":[{"id":"zh","name":"中文译文","block":"translate"},{"id":"pts","name":"核心要点","block":"prompt","config":{"prompt":"Summarize:\n{{prev}}"}}]}]}`
	st.aiAsk.Set("第 2 步并联一路提炼核心要点")
	a.draftFlow(st)
	h.settle(func() bool { tt.Frame(); return st.tName.Peek() == "论文速读加强版" })
	reqs := h.requests()
	if len(reqs) < 2 || !strings.Contains(reqs[1].User, `"论文速读"`) {
		t.Fatalf("turn 2 did not pass current flow JSON: %+v", reqs)
	}
	if len(st.fStages.Peek()[1].steps.Peek()) != 2 {
		t.Fatalf("expected 2 parallel branches in stage 2")
	}

	// 4. Dry-run the multi-stage parallel draft and verify trace & output.
	h.reply = "试跑输出内容"
	st.tryInput.Set("line one\nline two")
	if err := tt.Click("试运行"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool { tt.Frame(); return st.tStatus.Peek() == "试运行完成" })
	if !strings.Contains(st.tryOutput.Peek(), "【中文译文】") || !strings.Contains(st.tryOutput.Peek(), "【核心要点】") {
		t.Errorf("parallel dry-run output missing branch headers: %q", st.tryOutput.Peek())
	}

	// 5. Save and verify sync to panel, then delete.
	if err := tt.Click("✓ 保存流水线"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.tt.Frame()
	if !slices.ContainsFunc(a.panel.flows.Peek(), func(f core.Flow) bool { return f.Name == "论文速读加强版" }) {
		t.Errorf("saved flow not synced to panel")
	}
	if err := tt.Click("删除流水线"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().Flows) != 0 {
		t.Errorf("flow not deleted: %+v", a.config().Flows)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("settings untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("settings static effects: %q", e)
	}
}

func TestPanelAppContextSuggestion(t *testing.T) {
	cfg := testConfig()
	cfg.Flows = []core.Flow{{
		ID:          "custom.editor_helper",
		Name:        "编辑器代码解释",
		Description: "针对编辑器的快捷流水线",
		Input:       core.MediaText,
		Enabled:     true,
		Trigger:     &core.FlowTrigger{AppIDs: []string{"com.example.Editor"}},
		Stages:      []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "p", Name: "解释", Block: "prompt", Config: map[string]any{"prompt": "Explain:\n{{prev}}"}}}}},
	}}
	h := newHarness(t, cfg, newSecrets(key, "sk-test"))
	h.desk.selection = "func main() {}"
	h.reply = "这是主函数"
	h.a.summon()
	h.settle(func() bool { return h.shown == 1 && !h.a.panel.busy.Peek() })

	if !h.tt.HasText("匹配 Editor：") || !h.tt.HasText("✦ 编辑器代码解释") {
		t.Fatalf("app suggestion strip missing: %q", h.tt.Texts())
	}
	if err := h.tt.Click("✦ 编辑器代码解释"); err != nil {
		t.Fatal(err)
	}
	h.idle()
	reqs := h.requests()
	if len(reqs) < 2 || !strings.Contains(reqs[len(reqs)-1].User, "Explain:") {
		t.Errorf("clicking suggestion did not run flow: %+v", reqs)
	}
	if u := h.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := h.tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestSettingsElevatedModulesAndTriggers(t *testing.T) {
	h, tt := settingsHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings

	// Opt-in to external HTTP module in Advanced settings (Danger Zone).
	if err := tt.Click("高级"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st.allowExternal.Set(true)
	tt.Frame()
	if !a.config().AllowExternalBlocks || a.config().AllowSystemBlocks {
		t.Fatalf("elevated flags = %v %v", a.config().AllowExternalBlocks, a.config().AllowSystemBlocks)
	}

	// Open composer, configure trigger + http block, save via SaveFlowAdmin.
	st.open(a, tabTemplates, newTemplateID)
	tt.Frame()
	st.tName.Set("推送到笔记")
	st.tDesc.Set("Webhook 归档")
	st.fTriggerOpen.Set(true)
	st.fTriggerAppIDs.Set("com.apple.Safari")
	st.fTriggerAppNames.Set("Safari")
	sd := st.fStages.Peek()[0].steps.Peek()[0]
	sd.block.Set(blockOptionLabel("http"))
	sd.httpURL.Set("https://example.com/hook")
	sd.httpMethod.Set("POST")
	tt.Frame()

	if err := tt.Click("✓ 保存流水线"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.config().Flows) != 1 {
		t.Fatalf("elevated flow not saved: status=%q flows=%+v", st.tStatus.Peek(), a.config().Flows)
	}
	saved := a.config().Flows[0]
	if saved.Trigger == nil || !slices.Equal(saved.Trigger.AppIDs, []string{"com.apple.Safari"}) || saved.Stages[0].Steps[0].Block != "http" {
		t.Errorf("saved trigger/block = %+v", saved)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestSettingsExternalAPIToggleAndProviderAllowlist(t *testing.T) {
	cfg := testConfig()
	cfg.Providers = append(cfg.Providers, provider{ID: "workbuddy", Kind: kindWorkbuddy, Name: "WorkBuddy", BaseURL: wbAPI, Model: "wb-m"})
	h, tt := settingsHarness(t, cfg, newSecrets("provider.openai", "sk"))
	a := h.a
	st := a.settings

	// Enabling external API in Advanced settings auto-authorizes non-WorkBuddy providers while leaving WorkBuddy unchecked.
	if err := tt.Click("高级"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st.extEnabled.Set(true)
	tt.Frame()
	if !a.config().ExternalAPIEnabled {
		t.Fatal("ExternalAPIEnabled not persisted")
	}
	if !slices.Equal(a.config().ExternalProviders, []string{"openai"}) {
		t.Fatalf("expected only openai auto-authorized, got %v", a.config().ExternalProviders)
	}

	// Explicitly authorizing WorkBuddy adds it to ExternalProviders.
	if err := tt.Click("外部授权 WorkBuddy"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !slices.Contains(a.config().ExternalProviders, "workbuddy") {
		t.Errorf("workbuddy not added to ExternalProviders: %v", a.config().ExternalProviders)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestSettingsCustomFlowOrderingAndMoveButtons(t *testing.T) {
	cfg := testConfig()
	cfg.Flows = []core.Flow{
		{
			ID: "custom.first", Name: "翻译并朗读", Description: "先翻译再朗读", Input: core.MediaText, Enabled: true,
			Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "tr", Block: "translate"}}}},
		},
		{
			ID: "custom.second", Name: "润色摘要", Description: "提取要点并润色", Input: core.MediaText, Enabled: true,
			Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "tr", Block: "translate"}}}},
		},
	}
	h, tt := settingsHarness(t, cfg, newSecrets("provider.openai", "sk"))
	a := h.a

	// Verify panel list puts custom flows first, followed by grouped built-ins.
	h.tt.Frame()
	pFlows := a.panel.flows.Peek()
	if len(pFlows) < 4 || pFlows[0].ID != "custom.first" || pFlows[1].ID != "custom.second" || !pFlows[2].Builtin {
		t.Fatalf("unexpected initial panel flow order: %+v", pFlows[:min(len(pFlows), 4)])
	}

	if err := tt.Click("流水线与模板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("我的流水线") || !tt.HasText("内置流水线") {
		t.Fatalf("expected custom & built-in section headers in settings list: %q", tt.Texts())
	}

	// Move custom.first down so custom.second becomes #1.
	if err := tt.Click("下移 翻译并朗读"); err != nil {
		t.Fatalf("click move down failed: %v", err)
	}
	tt.Frame()
	h.tt.Frame()

	gotCfg := a.config().Flows
	if len(gotCfg) != 2 || gotCfg[0].ID != "custom.second" || gotCfg[1].ID != "custom.first" {
		t.Fatalf("config().Flows after move down = %+v", gotCfg)
	}
	pFlows = a.panel.flows.Peek()
	if pFlows[0].ID != "custom.second" || pFlows[1].ID != "custom.first" {
		t.Fatalf("panel flows did not sync after reorder: %q, %q", pFlows[0].ID, pFlows[1].ID)
	}

	// Move custom.first back up to #1.
	if err := tt.Click("上移 翻译并朗读"); err != nil {
		t.Fatalf("click move up failed: %v", err)
	}
	tt.Frame()
	h.tt.Frame()

	gotCfg = a.config().Flows
	if len(gotCfg) != 2 || gotCfg[0].ID != "custom.first" || gotCfg[1].ID != "custom.second" {
		t.Fatalf("config().Flows after move up = %+v", gotCfg)
	}

	// Pinning a custom flow inserts it right before the catch-all library slot.
	if err := tt.Click("钉到顶栏 翻译并朗读"); err != nil {
		t.Fatalf("pin custom flow failed: %v", err)
	}
	tt.Frame()
	slots := a.config().PanelSlots
	if len(slots) != 5 || slots[3].FlowID != "custom.first" || slots[4].Kind != core.SlotKindLibrary {
		t.Fatalf("pinned custom flow should sit right before library slot: %+v", slots)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}
