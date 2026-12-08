package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	followPanel      = "跟随面板"
	customStyleLabel = "自定义指令"
)

var (
	flowInputLabels  = []string{"文本", "截图", "通用"}
	ocrEngineOptions = []string{"auto", "system", "ai"}
	transformOpOpts  = []string{"trim", "unwrap_lines", "regex_replace", "regex_extract", "join", "glossary_lookup"}
	httpMethodOpts   = []string{"POST", "GET", "PUT", "PATCH"}
	composerBox        = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Radius(10), s.Background(s.Palette.Accent.Alpha(0.08)), s.BorderColor(s.Palette.Accent.Alpha(0.28)), s.BorderWidth(1), s.Gap(8))
	builtinBanner      = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Width(s.Fill), s.Padding(10, 14), s.Radius(10), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1))
	stageGroupParallel = s.Of(group, s.BorderColor(s.Palette.Accent.Alpha(0.32)), s.BorderWidth(1))
	stepCardStyle      = s.Of(s.Padding(10, 12), s.Radius(10), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Gap(6))
	stepCardFull       = s.Of(stepCardStyle, s.Width(s.Fill))
	stepCardSplit      = s.Of(stepCardStyle, s.Grow(1), s.Width(0))
	stepCardScroll     = s.Of(stepCardStyle, s.Width(236), s.NoShrink(true))
	stepMiniPill       = s.Of(s.FontSize(11), s.Padding(2, 7), s.Radius(6), s.Background(s.Palette.Surface), s.TextColor(s.Palette.TextMuted))
	stepMiniGroup      = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.Padding(2, 4), s.Radius(8), s.Background(s.Palette.Accent.Alpha(0.08)), s.BorderColor(s.Palette.Accent.Alpha(0.28)), s.BorderWidth(1))
	stepMiniBranch     = s.Of(s.FontSize(11), s.Padding(1, 6), s.Radius(5), s.Background(s.Palette.Background), s.TextColor(s.Palette.Text))
	stepMiniSep        = s.Of(s.Width(1), s.Height(12), s.Background(s.Palette.Accent.Alpha(0.28)))
)

// stepDraft holds per-field signals for one step inside the structured flow
// editor so typing in any input updates only that control without rebuilding
// surrounding ui.For rows.
type stepDraft struct {
	key         string
	id          *ui.Signal[string]
	name        *ui.Signal[string]
	block       *ui.Signal[string]
	provider    *ui.Signal[string]
	ocrEngine   *ui.Signal[string]
	ocrPrompt   *ui.Signal[string]
	targetLang  *ui.Signal[string]
	glossary    *ui.Signal[string]
	styleChoice *ui.Signal[string]
	instruction *ui.Signal[string]
	system      *ui.Signal[string]
	prompt      *ui.Signal[string]
	includeImg  *ui.Signal[bool]
	transformOp *ui.Signal[string]
	pattern     *ui.Signal[string]
	replacement *ui.Signal[string]
	joinTpl     *ui.Signal[string]
	httpURL     *ui.Signal[string]
	httpMethod  *ui.Signal[string]
	httpBody    *ui.Signal[string]
	httpTimeout *ui.Signal[string]
	cmdProgram  *ui.Signal[string]
	cmdArgs     *ui.Signal[string]
	cmdTimeout  *ui.Signal[string]
	promptEl    *ui.TextAreaElement
	whenOpen    *ui.Signal[bool]
	whenAppID   *ui.Signal[string]
	whenMinLen  *ui.Signal[string]
	whenMaxLen  *ui.Signal[string]
	whenMatches *ui.Signal[string]
}

type stageDraft struct {
	key   string
	id    *ui.Signal[string]
	steps *ui.Signal[[]*stepDraft]
}

func (st *settingsState) nextDraftKey(prefix string) string {
	st.fNextKey++
	return fmt.Sprintf("%s_%d", prefix, st.fNextKey)
}

func flowInputToIndex(kind core.MediaKind) int {
	switch kind {
	case core.MediaImage:
		return 1
	case core.MediaAny:
		return 2
	default:
		return 0
	}
}

func indexToFlowInput(i int) core.MediaKind {
	switch i {
	case 1:
		return core.MediaImage
	case 2:
		return core.MediaAny
	default:
		return core.MediaText
	}
}

func blockOptionLabel(kind string) string {
	switch kind {
	case "ocr":
		return "视觉 OCR (ocr)"
	case "translate":
		return "翻译 (translate)"
	case "rewrite":
		return "重排 (rewrite)"
	case "prompt":
		return "通用 Prompt (prompt)"
	case "transform":
		return "本机文本加工 (transform)"
	case "http":
		return "外部 HTTP (http)"
	case "command":
		return "本机命令 (command)"
	default:
		return kind
	}
}

func blockKindFromOption(label string) string {
	if i, j := strings.LastIndex(label, "("), strings.LastIndex(label, ")"); i >= 0 && j > i {
		return strings.TrimSpace(label[i+1 : j])
	}
	return strings.TrimSpace(label)
}

func editorBlockOptions(blocks []core.BlockSpec, allowExternal, allowSystem bool, currentOption string) []string {
	var out []string
	for _, b := range blocks {
		switch b.Trust {
		case core.TrustSafe:
			out = append(out, blockOptionLabel(b.Kind))
		case core.TrustExternal:
			if allowExternal {
				out = append(out, blockOptionLabel(b.Kind))
			}
		case core.TrustSystem:
			if allowSystem {
				out = append(out, blockOptionLabel(b.Kind))
			}
		}
	}
	if len(out) == 0 {
		for _, k := range []string{"ocr", "translate", "rewrite", "prompt", "transform"} {
			out = append(out, blockOptionLabel(k))
		}
	}
	if currentOption != "" && !slices.Contains(out, currentOption) {
		out = append(out, currentOption)
	}
	return out
}

func configStringSlice(cfg map[string]any, k string) []string {
	if cfg == nil {
		return nil
	}
	switch x := cfg[k].(type) {
	case []string:
		return append([]string(nil), x...)
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func configString(cfg map[string]any, k string) string {
	if cfg == nil {
		return ""
	}
	v, _ := cfg[k].(string)
	return v
}

func configBool(cfg map[string]any, k string) bool {
	if cfg == nil {
		return false
	}
	v, _ := cfg[k].(bool)
	return v
}

func configInt(cfg map[string]any, k string) (int, bool) {
	if cfg == nil {
		return 0, false
	}
	switch x := cfg[k].(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	}
	return 0, false
}

func (st *settingsState) newStepDraft(a *app, step core.FlowStep, sharedPrompt *ui.Signal[string]) *stepDraft {
	block := step.Block
	if block == "" {
		block = "prompt"
	}
	provName := followDefault
	if step.Provider != "" {
		if p, ok := a.config().ProviderExact(step.Provider); ok {
			provName = p.Name
		}
	}
	ocrEng := configString(step.Config, "engine")
	if ocrEng == "" {
		ocrEng = "auto"
	}
	target := configString(step.Config, "target_lang")
	if target == "" {
		target = followPanel
	}
	styleChoice := customStyleLabel
	if idx, ok := configInt(step.Config, "style_index"); ok && idx >= 0 && idx < len(rewriteStyles) {
		styleChoice = rewriteStyles[idx].Name
	}
	op := configString(step.Config, "op")
	if op == "" {
		op = "unwrap_lines"
	}
	promptSig := sharedPrompt
	if promptSig == nil {
		promptSig = ui.NewSignal(configString(step.Config, "prompt"))
	} else {
		promptSig.Set(configString(step.Config, "prompt"))
	}
	whenOpen := step.When != nil && (step.When.AppID != "" || step.When.MinLen > 0 || step.When.MaxLen > 0 || step.When.Matches != "")
	whenAppID, whenMin, whenMax, whenMatches := "", "", "", ""
	if step.When != nil {
		whenAppID = step.When.AppID
		if step.When.MinLen > 0 {
			whenMin = strconv.Itoa(step.When.MinLen)
		}
		if step.When.MaxLen > 0 {
			whenMax = strconv.Itoa(step.When.MaxLen)
		}
		whenMatches = step.When.Matches
	}
	id := step.ID
	if id == "" {
		id = st.nextDraftKey("step")
	}
	httpMethod := strings.ToUpper(configString(step.Config, "method"))
	if httpMethod == "" {
		httpMethod = "POST"
	}
	httpTimeout, cmdTimeout := "", ""
	if n, ok := configInt(step.Config, "timeout_sec"); ok && n > 0 {
		if block == "http" {
			httpTimeout = strconv.Itoa(n)
		} else if block == "command" {
			cmdTimeout = strconv.Itoa(n)
		}
	}
	return &stepDraft{
		key:         st.nextDraftKey("sd"),
		id:          ui.NewSignal(id),
		name:        ui.NewSignal(step.Name),
		block:       ui.NewSignal(blockOptionLabel(block)),
		provider:    ui.NewSignal(provName),
		ocrEngine:   ui.NewSignal(ocrEng),
		ocrPrompt:   ui.NewSignal(configString(step.Config, "prompt")),
		targetLang:  ui.NewSignal(target),
		glossary:    ui.NewSignal(configString(step.Config, "glossary")),
		styleChoice: ui.NewSignal(styleChoice),
		instruction: ui.NewSignal(configString(step.Config, "instruction")),
		system:      ui.NewSignal(configString(step.Config, "system")),
		prompt:      promptSig,
		includeImg:  ui.NewSignal(configBool(step.Config, "include_image")),
		transformOp: ui.NewSignal(op),
		pattern:     ui.NewSignal(configString(step.Config, "pattern")),
		replacement: ui.NewSignal(configString(step.Config, "replacement")),
		joinTpl:     ui.NewSignal(configString(step.Config, "template")),
		httpURL:     ui.NewSignal(configString(step.Config, "url")),
		httpMethod:  ui.NewSignal(httpMethod),
		httpBody:    ui.NewSignal(configString(step.Config, "body")),
		httpTimeout: ui.NewSignal(httpTimeout),
		cmdProgram:  ui.NewSignal(configString(step.Config, "program")),
		cmdArgs:     ui.NewSignal(strings.Join(configStringSlice(step.Config, "args"), "\n")),
		cmdTimeout:  ui.NewSignal(cmdTimeout),
		whenOpen:    ui.NewSignal(whenOpen),
		whenAppID:   ui.NewSignal(whenAppID),
		whenMinLen:  ui.NewSignal(whenMin),
		whenMaxLen:  ui.NewSignal(whenMax),
		whenMatches: ui.NewSignal(whenMatches),
	}
}

func (st *settingsState) loadFlowIntoDraft(a *app, f core.Flow) {
	st.tName.Set(f.Name)
	st.tDesc.Set(f.Description)
	st.fInput.Set(flowInputToIndex(f.Input))
	if f.Trigger != nil && (len(f.Trigger.AppIDs) > 0 || len(f.Trigger.AppNames) > 0) {
		st.fTriggerOpen.Set(true)
		st.fTriggerAppIDs.Set(strings.Join(f.Trigger.AppIDs, ", "))
		st.fTriggerAppNames.Set(strings.Join(f.Trigger.AppNames, ", "))
	} else {
		st.fTriggerOpen.Set(false)
		st.fTriggerAppIDs.Set("")
		st.fTriggerAppNames.Set("")
	}
	if len(f.Stages) == 0 {
		f.Stages = []core.FlowStage{{ID: "stage_1", Steps: []core.FlowStep{{ID: "step_1", Name: "处理", Block: "prompt", Config: map[string]any{"prompt": ""}}}}}
	}
	singlePrompt := len(f.Stages) == 1 && len(f.Stages[0].Steps) == 1 && f.Stages[0].Steps[0].Block == "prompt"
	stages := make([]*stageDraft, len(f.Stages))
	for si, sg := range f.Stages {
		steps := make([]*stepDraft, len(sg.Steps))
		for pi, step := range sg.Steps {
			var shared *ui.Signal[string]
			if singlePrompt && si == 0 && pi == 0 {
				shared = st.tPrompt
			}
			steps[pi] = st.newStepDraft(a, step, shared)
		}
		sid := sg.ID
		if sid == "" {
			sid = fmt.Sprintf("stage_%d", si+1)
		}
		stages[si] = &stageDraft{
			key:   st.nextDraftKey("sg"),
			id:    ui.NewSignal(sid),
			steps: ui.NewSignalFunc(steps, nil),
		}
	}
	if !singlePrompt {
		st.tPrompt.Set("")
	}
	st.fStages.Set(stages)
}

func (a *app) templatesTab(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Text("流水线与模板").Style(pageTitle, s.Grow(1))
		ui.Show(func() bool { return st.tplEditing.Get() == "" }, func() {
			ui.PrimaryButton("✦ 用 AI 组合流水线").Style(smallButton).OnClick(func() {
				st.editTemplate(a, newTemplateID)
				st.tStatus.Set("描述你想要的处理流程，AI 会自动挑选安全模块并编排处理步骤")
			})
			ui.Button("+ 新建").Style(smallButton).OnClick(func() { st.editTemplate(a, newTemplateID) })
		})
	})
	ui.Show(func() bool { return st.tplEditing.Get() != "" }, func() { a.templateEditor(st) }, func() { a.templateList(st) })
}

func (a *app) templateList(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.TextInput(st.tplQuery).Placeholder("搜索流水线或模板").Search().Label("搜索流水线或模板").Style(s.Grow(1))
		ui.Segmented(st.tplFilter, "全部", "内置", "自定义", "截图").Label("筛选")
	})
	shown := ui.NewMemoFunc(func() []core.Flow {
		fs := filterFlows(st.flows.Get(), st.tplQuery.Get())
		switch st.tplFilter.Get() {
		case 1:
			fs = slices.DeleteFunc(fs, func(f core.Flow) bool { return !f.Builtin })
		case 2:
			fs = slices.DeleteFunc(fs, func(f core.Flow) bool { return f.Builtin })
		case 3:
			fs = slices.DeleteFunc(fs, func(f core.Flow) bool { return f.Input != core.MediaImage && f.Input != core.MediaAny })
		}
		return fs
	}, flowsEqual)
	ui.For(shown, func(f core.Flow) string { return f.ID }, func(f core.Flow) {
		totalSteps := 0
		for _, sg := range f.Stages {
			totalSteps += len(sg.Steps)
		}
		ui.Column().Style(cardStyle).Children(func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Column().Style(rowLabel).Children(func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Text(f.Name).Style(s.FontWeight(s.Bold))
						kind := "自定义"
						if f.Builtin {
							kind = "内置"
						}
						ui.Text(kind).Style(badge)
						if f.Input == core.MediaImage {
							ui.Text("截图").Style(badge)
						} else if f.Input == core.MediaAny {
							ui.Text("通用").Style(badge)
						}
						ui.Show(func() bool { return st.ocrFlowID.Get() == f.ID }, func() {
							ui.Text("默认截图流").Style(badgeAccent)
						})
					})
					if f.Description != "" {
						ui.Text(f.Description).Style(caption, s.SingleLine(true))
					}
					if totalSteps > 1 {
						flowMiniPreview(f)
					}
				})
				if f.Builtin {
					ui.Button("复制").Label("复制 " + f.Name).Style(smallButton).OnClick(func() {
						st.editTemplate(a, f.ID)
						a.copyTemplate(st)
					})
					ui.Button("查看").Label("编辑 " + f.Name).Style(smallButton).OnClick(func() { st.editTemplate(a, f.ID) })
				} else {
					ui.Button("编辑").Label("编辑 " + f.Name).Style(smallButton).OnClick(func() { st.editTemplate(a, f.ID) })
				}
			})
		})
	})
	ui.Show(func() bool { return len(shown.Get()) == 0 }, func() { ui.Text("没有找到流水线或模板").Style(caption) })
}

// templatesSig is the user's legacy templates as a signal of the window, kept
// in line with core snapshots.
func (a *app) templatesSig(st *settingsState) *ui.Signal[[]template] {
	return st.custom
}

// editTemplate opens the unified flow composer/editor on id, or a new blank draft.
func (st *settingsState) editTemplate(a *app, id string) {
	st.tab.Set(tabTemplates)
	st.tStatus.Set("")
	st.tryOutput.Set("")
	st.trySteps.Set(nil)
	st.aiAsk.Set("")
	st.draftID = ""
	var f core.Flow
	if id != newTemplateID {
		fs := a.kernel.Snapshot().Flows
		if found, ok := flowByID(fs, id); ok {
			f = found
		} else {
			id = newTemplateID
		}
	}
	if id == newTemplateID {
		f = core.Flow{
			Input:   core.MediaText,
			Enabled: true,
			Stages: []core.FlowStage{{ID: "stage_1", Steps: []core.FlowStep{{
				ID: "step_1", Name: "处理", Block: "prompt", Config: map[string]any{"prompt": ""},
			}}}},
		}
	}
	st.tplEditing.Set(id)
	st.tBuiltin.Set(f.Builtin)
	st.loadFlowIntoDraft(a, f)
}

func (a *app) templateEditor(st *settingsState) {
	provNames := func() []string {
		ns := []string{followDefault}
		for _, ps := range st.providers.Get() {
			ns = append(ns, ps.Provider.Name)
		}
		return ns
	}
	blockOptsFor := func(sd *stepDraft) func() []string {
		return func() []string {
			return editorBlockOptions(st.blocks.Get(), st.allowExternal.Get(), st.allowSystem.Get(), sd.block.Get())
		}
	}
	targetOpts := append([]string{followPanel}, targetLanguages...)
	styleOpts := make([]string, 0, len(rewriteStyles)+1)
	styleOpts = append(styleOpts, customStyleLabel)
	for _, rw := range rewriteStyles {
		styleOpts = append(styleOpts, rw.Name)
	}
	st.tryStepIDs = ui.NewMemoFunc(func() []string {
		steps := st.trySteps.Get()
		ids := make([]string, len(steps))
		for i, sv := range steps {
			ids[i] = sv.id
		}
		return ids
	}, slices.Equal)

	ui.Row().Style(settingRow).Children(func() {
		ui.Button("← 返回列表").Style(linkButton).OnClick(func() { st.tplEditing.Set("") })
		ui.Text(func() string {
			switch {
			case st.tplEditing.Get() == newTemplateID:
				return "新建流水线"
			case st.tBuiltin.Get():
				return "内置流水线 · " + st.tName.Get()
			}
			return "编辑流水线 · " + st.tName.Get()
		}).Style(caption, s.Grow(1))
		ui.Text(func() string {
			sgs := st.fStages.Get()
			stepCount := 0
			for _, sg := range sgs {
				stepCount += len(sg.steps.Get())
			}
			return fmt.Sprintf("共 %d 个步骤", stepCount)
		}).Style(badge)
	})

	// Prominent top banner for read-only built-in flows so "复制为自定义" is
	// immediately reachable above the fold instead of buried at the bottom.
	ui.Show(st.tBuiltin, func() {
		ui.Row().Style(builtinBanner).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Text("内置流水线为只读").Style(s.FontSize(13), s.FontWeight(s.Bold))
				ui.Text("复制为自定义后即可自由修改步骤，或直接在下方用 AI 微调").Style(caption)
			})
			ui.PrimaryButton("复制为自定义").Style(smallButton).OnClick(func() { a.copyTemplate(st) })
		})
	})

	// AI Flow Composer bar
	ui.Column().Style(composerBox).Children(func() {
		ui.Text("✦ 用 AI 组合或微调流水线").Style(sectionTitle)
		ui.Text("用自然语言描述需求，AI 会自动编排处理步骤，支持多轮继续微调。").Style(caption)
		ui.Row().Style(settingRow).Children(func() {
			ui.TextInput(st.aiAsk).Placeholder("例如：先去掉 PDF 断行，再同时输出中文译文和 3 条核心要点").
				OnSubmit(func() { a.draftFlow(st) }).Label("描述你的需求").Style(s.Grow(1))
			ui.PrimaryButton(func() string {
				if st.aiBusy.Get() {
					return "生成中…"
				}
				if a.hasNonBlankDraft(st) {
					return "更新流水线"
				}
				return "生成流水线"
			}).Style(smallButton).Disabled(st.aiBusy).OnClick(func() { a.draftFlow(st) })
		})
	})

	// Basic metadata
	ui.Column().Style(group).Children(func() {
		labeled("流水线名称", func() {
			ui.TextInput(st.tName).Placeholder("例如：论文截图精读").Label("流水线名称").ReadOnly(st.tBuiltin).Style(fieldStyle)
		})
		labeled("说明", func() {
			ui.TextInput(st.tDesc).Placeholder("一句话说明这条流水线的用途").Label("说明").ReadOnly(st.tBuiltin).Style(fieldStyle)
		})
		settingRowView("输入类型", "截图入口的流水线可设为「默认截图流水线」", func() {
			ui.Segmented(st.fInput, flowInputLabels...).Label("输入类型").Disabled(st.tBuiltin)
		})
	})

	// Visual Stage-Branch editor: vertical flow connectors show sequential
	// progression; side-by-side cards inside one stage show simultaneous branches.
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		ui.For(st.fStages, func(sg *stageDraft) string { return sg.key }, func(sg *stageDraft) {
			ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
				ui.Show(func() bool {
					sgs := st.fStages.Get()
					return slices.Index(sgs, sg) > 0
				}, func() {
					stageConnectorView(st, sg)
				})
				ui.Column().Style(s.Dynamic(func() s.Attr {
					if len(sg.steps.Get()) > 1 {
						return stageGroupParallel
					}
					return group
				})).Children(func() {
					ui.Row().Style(settingRow).Children(func() {
						ui.Text(func() string {
							sgs := st.fStages.Get()
							idx := slices.Index(sgs, sg)
							return fmt.Sprintf("第 %d 步", idx+1)
						}).Style(s.FontWeight(s.Bold), s.Grow(1))
						ui.Show(func() bool { return !st.tBuiltin.Get() }, func() {
							ui.Button("+ 添加分支").Style(linkButton).OnClick(func() { a.addBranchToStage(st, sg) })
							ui.Button("↑").Label("上移阶段").Style(linkButton).OnClick(func() { a.moveStage(st, sg, -1) })
							ui.Button("↓").Label("下移阶段").Style(linkButton).OnClick(func() { a.moveStage(st, sg, 1) })
							ui.Show(func() bool { return len(st.fStages.Get()) > 1 }, func() {
								ui.Button("删除阶段").Style(linkButton).OnClick(func() { a.removeStage(st, sg) })
							})
						})
					})
					ui.Row().Style(s.Dynamic(func() s.Attr {
						if len(sg.steps.Get()) > 2 {
							return s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Width(s.Fill), s.Overflow(s.Scroll))
						}
						return s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Width(s.Fill))
					})).Children(func() {
						ui.For(sg.steps, func(sd *stepDraft) string { return sd.key }, func(sd *stepDraft) {
							a.stepCardView(st, sg, sd, blockOptsFor(sd), provNames, targetOpts, styleOpts)
						})
					})
				})
			})
		})
	})
	ui.Show(func() bool { return !st.tBuiltin.Get() }, func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Justify(s.Center), s.Width(s.Fill)).Children(func() {
			ui.Button("+ 添加下一步").Style(smallButton).OnClick(func() { a.addStage(st) })
		})
	})

	// Collapsible trigger configuration (app-context recommendations)
	ui.Column().Style(group).Children(func() {
		ui.Row().Style(settingRow).Children(func() {
			ui.Button(func() string {
				if st.fTriggerOpen.Get() {
					return "▾ 触发条件（按前台应用推荐）"
				}
				return "▸ 触发条件（按前台应用推荐）"
			}).Style(linkButton).OnClick(func() { st.fTriggerOpen.Set(!st.fTriggerOpen.Peek()) })
			ui.Spacer()
			ui.Text("唤出面板时在匹配应用顶部展示推荐快捷芯片").Style(caption)
		})
		ui.Show(st.fTriggerOpen, func() {
			labeled("前台应用 Bundle ID（逗号分隔，支持尾部 * 前缀）", func() {
				ui.TextInput(st.fTriggerAppIDs).Placeholder("例如：com.microsoft.VSCode, com.apple.Preview*").Label("触发 App ID").ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			labeled("前台应用名称（逗号分隔）", func() {
				ui.TextInput(st.fTriggerAppNames).Placeholder("例如：Code, Preview, Safari").Label("触发应用名").ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
		})
	})

	// Step-by-step dry run preview
	ui.Column().Style(group).Children(func() {
		ui.Text("逐步骤试运行").Style(sectionTitle)
		ui.TextArea(st.tryInput).Lines(2, 5).Placeholder("输入测试文本（图像流水线填写文本时会自动跳过首步识图并试跑后续阶段）").Label("测试输入").Style(fieldStyle)
		ui.Row().Style(settingRow).Children(func() {
			ui.Text(st.tStatus).Style(statusText, s.Grow(1))
			ui.Button(func() string {
				if st.tryBusy.Get() {
					return "运行中…"
				}
				return "试运行"
			}).Style(smallButton).Disabled(st.tryBusy).OnClick(func() { a.tryFlow(st) })
		})
		ui.Show(func() bool { return len(st.tryStepIDs.Get()) > 0 }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.For(st.tryStepIDs, func(id string) string { return id }, func(stepID string) {
					ui.Text(func() string {
						for i, sv := range st.trySteps.Get() {
							if sv.id == stepID {
								base := stepNumberBadge(i) + " " + sv.name + stepStatusMark(sv.status)
								if sv.status == "done" {
									return fmt.Sprintf("%s %dms", base, sv.elapsed.Milliseconds())
								}
								return base
							}
						}
						return stepID
					}).Style(badge)
				})
			})
		})
		ui.Show(func() bool { return st.tryOutput.Get() != "" }, func() {
			ui.Text(st.tryOutput).Selectable().Style(s.Padding(8), s.Radius(8), s.Background(s.Palette.Background), s.Width(s.Fill))
		})
	})

	// Bottom save/delete bar (custom flows only; built-in copy lives in the top banner)
	ui.Show(func() bool { return !st.tBuiltin.Get() }, func() {
		ui.Row().Style(settingRow).Children(func() {
			ui.Show(func() bool { return st.tplEditing.Get() != newTemplateID }, func() {
				ui.Button("删除流水线").Style(dangerBtnText).OnClick(func() { a.deleteFlow(st) })
			})
			ui.Spacer()
			ui.PrimaryButton("✓ 保存流水线").OnClick(func() { a.saveFlow(st) })
		})
	})
}

// flowMiniPreview renders a compact visual flow diagram on list cards:
// sequential stages connect with → arrows, while simultaneous steps share a
// grouped horizontal pill cluster.
func flowMiniPreview(f core.Flow) {
	ui.Row().Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.Wrap(true), s.Margin(2, 0, 0, 0)).Children(func() {
		for si, sg := range f.Stages {
			if si > 0 {
				ui.Text("→").Style(caption)
			}
			if len(sg.Steps) == 1 {
				name := strings.TrimSpace(sg.Steps[0].Name)
				if name == "" {
					name = blockShortTitle(sg.Steps[0].Block)
				}
				ui.Text(name).Style(stepMiniPill)
				continue
			}
			ui.Row().Style(stepMiniGroup).Children(func() {
				for pi, step := range sg.Steps {
					if pi > 0 {
						ui.Box().Style(stepMiniSep)
					}
					name := strings.TrimSpace(step.Name)
					if name == "" {
						name = blockShortTitle(step.Block)
					}
					ui.Text(name).Style(stepMiniBranch)
				}
			})
		}
	})
}

// stageConnectorView draws a vector flow connector between the previous stage
// and sg: a single downward arrow for 1→1, a fork rail for 1→N, or a merge/fork
// rail for N→M, letting the visual geometry explain serial vs parallel flow.
func stageConnectorView(st *settingsState, sg *stageDraft) {
	conn := ui.Box().Style(s.Width(s.Fill), s.Height(22))
	conn.Draw(func(p *ui.Painter, r ui.Rect) {
		sgs := st.fStages.Peek()
		idx := slices.Index(sgs, sg)
		if idx <= 0 || r.W <= 0 || r.H <= 0 {
			return
		}
		prevN := max(len(sgs[idx-1].steps.Peek()), 1)
		curN := max(len(sg.steps.Peek()), 1)
		laneXs := func(n int) []float32 {
			if n == 1 {
				return []float32{r.X + r.W/2}
			}
			capped := min(n, 3)
			xs := make([]float32, capped)
			for i := range capped {
				xs[i] = r.X + r.W*(float32(i)+0.5)/float32(capped)
			}
			return xs
		}
		topXs := laneXs(prevN)
		botXs := laneXs(curN)
		col := p.Theme().Resolve(s.Palette.BorderStrong)
		midY := r.Y + r.H*0.48
		endY := r.Y + r.H - 2
		var path ui.Path
		for _, x := range topXs {
			path.MoveTo(x, r.Y).LineTo(x, midY)
		}
		if len(topXs) > 1 || len(botXs) > 1 {
			minX, maxX := topXs[0], topXs[len(topXs)-1]
			if botXs[0] < minX {
				minX = botXs[0]
			}
			if botXs[len(botXs)-1] > maxX {
				maxX = botXs[len(botXs)-1]
			}
			path.MoveTo(minX, midY).LineTo(maxX, midY)
		}
		for _, x := range botXs {
			path.MoveTo(x, midY).LineTo(x, endY)
			path.MoveTo(x-3.5, endY-4).LineTo(x, endY).LineTo(x+3.5, endY-4)
		}
		p.StrokePath(&path, 1.5, col)
	})
	ui.Effect(func() {
		sgs := st.fStages.Get()
		idx := slices.Index(sgs, sg)
		if idx > 0 {
			_ = len(sgs[idx-1].steps.Get())
		}
		_ = len(sg.steps.Get())
		conn.Repaint()
	})
}

func (a *app) stepCardView(st *settingsState, sg *stageDraft, sd *stepDraft, blockOpts, provNames func() []string, targetOpts, styleOpts []string) {
	ui.Column().Style(s.Dynamic(func() s.Attr {
		n := len(sg.steps.Get())
		switch {
		case n <= 1:
			return stepCardFull
		case n == 2:
			return stepCardSplit
		default:
			return stepCardScroll
		}
	})).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			ui.TextInput(sd.name).Placeholder("步骤名").Label("步骤名").ReadOnly(st.tBuiltin).Style(s.Grow(1), s.FontSize(12))
			ui.Select(sd.block, blockOpts).Label("模块").Disabled(st.tBuiltin).Style(s.FontSize(12))
			ui.Show(func() bool { return !st.tBuiltin.Get() && len(sg.steps.Get()) > 1 }, func() {
				ui.Button("×").Label("删除分支").Style(linkButton).OnClick(func() { a.removeBranchFromStage(sg, sd) })
			})
		})
		ui.Show(func() bool {
			k := blockKindFromOption(sd.block.Get())
			return k != "transform" && k != "http" && k != "command"
		}, func() {
			settingRowView("服务商", "", func() {
				ui.Select(sd.provider, provNames).Label("步骤服务商").Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
		})

		// Block-specific parameter editor
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "ocr" }, func() {
			settingRowView("识别引擎", "", func() {
				ui.Select(sd.ocrEngine, ocrEngineOptions).Label("OCR 引擎").Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			labeled("AI 识图指令（可选）", func() {
				ui.TextInput(sd.ocrPrompt).Placeholder("留空使用默认识图提示词").Label("OCR 指令").ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "translate" }, func() {
			settingRowView("目标语言", "", func() {
				ui.Select(sd.targetLang, targetOpts).Label("步骤目标语言").Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			labeled("术语表提示（可选，支持 {{steps.<id>}}）", func() {
				ui.TextInput(sd.glossary).Placeholder("例如：{{steps.terms}} 或 Attention => 注意力机制").Label("翻译术语表").ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "rewrite" }, func() {
			settingRowView("改写风格", "", func() {
				ui.Select(sd.styleChoice, styleOpts).Label("改写风格").Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			ui.Show(func() bool { return sd.styleChoice.Get() == customStyleLabel }, func() {
				labeled("自定义改写指令", func() {
					ui.TextInput(sd.instruction).Placeholder("例如：改写为简洁的条目摘要").Label("改写指令").ReadOnly(st.tBuiltin).Style(fieldStyle)
				})
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "prompt" }, func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Text("提示词模板").Style(caption, s.Grow(1))
				for _, v := range []string{"{{prev}}", "{{input}}", "{{target_lang}}"} {
					v := v
					ui.Button("+ " + v).Style(linkButton).Disabled(st.tBuiltin).OnClick(func() { insertIntoStepPrompt(sd, v) })
				}
			})
			sd.promptEl = ui.TextArea(sd.prompt).Lines(3, 8).ReadOnly(st.tBuiltin).
				Placeholder("例如：请将以下内容翻译为 {{target_lang}}：\n\n{{prev}}")
			sd.promptEl.Label("提示词正文").Style(fieldStyle, s.FontSize(12))
			labeled("系统提示词（可选）", func() {
				ui.TextInput(sd.system).Placeholder("可选 system 角色指令").Label("系统提示词").ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			ui.Show(func() bool { return st.fInput.Get() != 0 }, func() {
				settingRowView("附带原始截图", "将截图与文本一起发送给多模态模型", func() {
					ui.Switch(sd.includeImg, "").Label("附带原始截图").Disabled(st.tBuiltin)
				})
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "transform" }, func() {
			settingRowView("本机操作（0ms）", "", func() {
				ui.Select(sd.transformOp, transformOpOpts).Label("本机操作").Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			ui.Show(func() bool { op := sd.transformOp.Get(); return op == "regex_replace" || op == "regex_extract" }, func() {
				labeled("正则表达式（RE2）", func() {
					ui.TextInput(sd.pattern).Placeholder("例如：\\b\\w+@example\\.com\\b").Label("正则表达式").ReadOnly(st.tBuiltin).Style(fieldStyle)
				})
			})
			ui.Show(func() bool { return sd.transformOp.Get() == "regex_replace" }, func() {
				labeled("替换为", func() {
					ui.TextInput(sd.replacement).Placeholder("替换文本").Label("替换文本").ReadOnly(st.tBuiltin).Style(fieldStyle)
				})
			})
			ui.Show(func() bool { return sd.transformOp.Get() == "join" }, func() {
				labeled("拼接模板", func() {
					ui.TextArea(sd.joinTpl).Lines(2, 5).Placeholder("例如：## 译文\\n{{steps.zh}}\\n\\n## 要点\\n{{steps.points}}").Label("拼接模板").ReadOnly(st.tBuiltin).Style(fieldStyle)
				})
			})
			ui.Show(func() bool { return sd.transformOp.Get() == "glossary_lookup" }, func() {
				labeled("词表（每行一条：原词 => 译词）", func() {
					ui.TextArea(sd.glossary).Lines(2, 5).Placeholder("Attention => 注意力机制").Label("词表").ReadOnly(st.tBuiltin).Style(fieldStyle)
				})
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "http" }, func() {
			settingRowView("请求方法", "", func() {
				ui.Select(sd.httpMethod, httpMethodOpts).Label("HTTP 方法").Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			labeled("目标 URL（仅支持 http/https）", func() {
				ui.TextInput(sd.httpURL).Placeholder("https://example.com/webhook").Label("HTTP URL").ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			labeled("请求正文模板（留空发送上一步文本）", func() {
				ui.TextArea(sd.httpBody).Lines(2, 4).Placeholder(`{"text":"{{prev}}"}`).Label("HTTP 正文").ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			labeled("超时秒数（1–60，留空默认 15）", func() {
				ui.TextInput(sd.httpTimeout).Placeholder("15").Label("HTTP 超时").ReadOnly(st.tBuiltin).Style(s.Width(100), s.FontSize(12))
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "command" }, func() {
			labeled("可执行程序（不经 shell，stdin 进、stdout 出）", func() {
				ui.TextInput(sd.cmdProgram).Placeholder("例如：/usr/bin/tr 或 jq").Label("命令程序").ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			labeled("参数列表（每行一个参数）", func() {
				ui.TextArea(sd.cmdArgs).Lines(2, 4).Placeholder("-r\n.text").Label("命令参数").ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			labeled("超时秒数（1–60，留空默认 15）", func() {
				ui.TextInput(sd.cmdTimeout).Placeholder("15").Label("命令超时").ReadOnly(st.tBuiltin).Style(s.Width(100), s.FontSize(12))
			})
		})

		// Optional deterministic condition gate
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center)).Children(func() {
			ui.Button(func() string {
				if sd.whenOpen.Get() {
					return "▾ 隐藏条件门控"
				}
				return "▸ 条件门控（可选）"
			}).Style(linkButton).OnClick(func() { sd.whenOpen.Set(!sd.whenOpen.Peek()) })
		})
		ui.Show(sd.whenOpen, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Width(s.Fill)).Children(func() {
				ui.TextInput(sd.whenAppID).Placeholder("前台 App ID").Label("App ID").ReadOnly(st.tBuiltin).Style(s.MinWidth(120), s.Grow(1), s.FontSize(12))
				ui.TextInput(sd.whenMinLen).Placeholder("最小字数").Label("最小字数").ReadOnly(st.tBuiltin).Style(s.Width(80), s.FontSize(12))
				ui.TextInput(sd.whenMaxLen).Placeholder("最大字数").Label("最大字数").ReadOnly(st.tBuiltin).Style(s.Width(80), s.FontSize(12))
				ui.TextInput(sd.whenMatches).Placeholder("匹配正则").Label("匹配正则").ReadOnly(st.tBuiltin).Style(s.MinWidth(120), s.Grow(1), s.FontSize(12))
			})
		})
	})
}

func insertIntoStepPrompt(sd *stepDraft, v string) {
	if sd.promptEl == nil {
		sd.prompt.Update(func(p string) string { return p + v })
		return
	}
	start, end := sd.promptEl.TextSelection()
	sd.promptEl.ReplaceText(start, end, v)
}

func (a *app) addStage(st *settingsState) {
	sgs := append([]*stageDraft(nil), st.fStages.Peek()...)
	idx := len(sgs) + 1
	step := st.newStepDraft(a, core.FlowStep{
		ID: fmt.Sprintf("step_%d_1", idx), Name: "新步骤", Block: "prompt", Config: map[string]any{"prompt": "{{prev}}"},
	}, nil)
	sgs = append(sgs, &stageDraft{
		key:   st.nextDraftKey("sg"),
		id:    ui.NewSignal(fmt.Sprintf("stage_%d", idx)),
		steps: ui.NewSignalFunc([]*stepDraft{step}, nil),
	})
	st.fStages.Set(sgs)
}

func (a *app) removeStage(st *settingsState, target *stageDraft) {
	sgs := st.fStages.Peek()
	if len(sgs) <= 1 {
		return
	}
	next := make([]*stageDraft, 0, len(sgs)-1)
	for _, sg := range sgs {
		if sg != target {
			next = append(next, sg)
		}
	}
	st.fStages.Set(next)
}

func (a *app) moveStage(st *settingsState, target *stageDraft, delta int) {
	sgs := append([]*stageDraft(nil), st.fStages.Peek()...)
	i := slices.Index(sgs, target)
	j := i + delta
	if i < 0 || j < 0 || j >= len(sgs) {
		return
	}
	sgs[i], sgs[j] = sgs[j], sgs[i]
	st.fStages.Set(sgs)
}

func (a *app) addBranchToStage(st *settingsState, sg *stageDraft) {
	steps := append([]*stepDraft(nil), sg.steps.Peek()...)
	n := len(steps) + 1
	sd := st.newStepDraft(a, core.FlowStep{
		ID: st.nextDraftKey("branch"), Name: fmt.Sprintf("分支 %d", n), Block: "prompt", Config: map[string]any{"prompt": "{{prev}}"},
	}, nil)
	steps = append(steps, sd)
	sg.steps.Set(steps)
}

func (a *app) removeBranchFromStage(sg *stageDraft, target *stepDraft) {
	steps := sg.steps.Peek()
	if len(steps) <= 1 {
		return
	}
	next := make([]*stepDraft, 0, len(steps)-1)
	for _, sd := range steps {
		if sd != target {
			next = append(next, sd)
		}
	}
	sg.steps.Set(next)
}

func (a *app) hasNonBlankDraft(st *settingsState) bool {
	if st.tplEditing.Get() != newTemplateID {
		return true
	}
	if strings.TrimSpace(st.tName.Get()) != "" {
		return true
	}
	sgs := st.fStages.Get()
	if len(sgs) > 1 {
		return true
	}
	if len(sgs) == 1 {
		steps := sgs[0].steps.Get()
		if len(steps) > 1 {
			return true
		}
		if len(steps) == 1 && strings.TrimSpace(steps[0].prompt.Get()) != "" {
			return true
		}
	}
	return false
}

func (a *app) hasNonBlankDraftPeek(st *settingsState) bool {
	if st.tplEditing.Peek() != newTemplateID {
		return true
	}
	if strings.TrimSpace(st.tName.Peek()) != "" {
		return true
	}
	sgs := st.fStages.Peek()
	if len(sgs) > 1 {
		return true
	}
	if len(sgs) == 1 {
		steps := sgs[0].steps.Peek()
		if len(steps) > 1 {
			return true
		}
		if len(steps) == 1 && strings.TrimSpace(steps[0].prompt.Peek()) != "" {
			return true
		}
	}
	return false
}

func sanitizeEditorStepID(raw, fallback string, used map[string]bool) string {
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	id := strings.Trim(b.String(), "_")
	if id == "" {
		id = fallback
	}
	base := id
	for n := 2; used[id]; n++ {
		id = fmt.Sprintf("%s_%d", base, n)
	}
	used[id] = true
	return id
}

func (a *app) formFlow(st *settingsState) (core.Flow, error) {
	id := st.tplEditing.Peek()
	if id == newTemplateID {
		id = st.draftID
	}
	f := core.Flow{
		ID:          id,
		Name:        strings.TrimSpace(st.tName.Peek()),
		Description: strings.TrimSpace(st.tDesc.Peek()),
		Input:       indexToFlowInput(st.fInput.Peek()),
		Enabled:     true,
		Builtin:     st.tBuiltin.Peek(),
	}
	splitCSV := func(raw string) []string {
		var out []string
		for _, part := range strings.Split(raw, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
		return out
	}
	if appIDs, appNames := splitCSV(st.fTriggerAppIDs.Peek()), splitCSV(st.fTriggerAppNames.Peek()); len(appIDs) > 0 || len(appNames) > 0 {
		f.Trigger = &core.FlowTrigger{AppIDs: appIDs, AppNames: appNames}
	}
	sgs := st.fStages.Peek()
	f.Stages = make([]core.FlowStage, len(sgs))
	usedIDs := map[string]bool{}
	provs := a.config().Providers
	for si, sg := range sgs {
		steps := sg.steps.Peek()
		outSteps := make([]core.FlowStep, len(steps))
		for pi, sd := range steps {
			kind := blockKindFromOption(sd.block.Peek())
			stepID := sanitizeEditorStepID(sd.id.Peek(), fmt.Sprintf("step_%d_%d", si+1, pi+1), usedIDs)
			provID := ""
			if pname := sd.provider.Peek(); pname != "" && pname != followDefault {
				if idx := slices.IndexFunc(provs, func(p provider) bool { return p.Name == pname }); idx >= 0 {
					provID = provs[idx].ID
				}
			}
			cfg := map[string]any{}
			switch kind {
			case "ocr":
				if eng := strings.TrimSpace(sd.ocrEngine.Peek()); eng != "" {
					cfg["engine"] = eng
				}
				if pr := strings.TrimSpace(sd.ocrPrompt.Peek()); pr != "" {
					cfg["prompt"] = pr
				}
			case "translate":
				if tl := strings.TrimSpace(sd.targetLang.Peek()); tl != "" && tl != followPanel {
					cfg["target_lang"] = tl
				}
				if gl := strings.TrimSpace(sd.glossary.Peek()); gl != "" {
					cfg["glossary"] = gl
				}
			case "rewrite":
				choice := sd.styleChoice.Peek()
				if idx := slices.IndexFunc(rewriteStyles, func(rw core.RewriteStyle) bool { return rw.Name == choice }); idx >= 0 {
					cfg["style_index"] = idx
				} else if ins := strings.TrimSpace(sd.instruction.Peek()); ins != "" {
					cfg["instruction"] = ins
				}
			case "prompt":
				cfg["prompt"] = strings.TrimSpace(sd.prompt.Peek())
				if sys := strings.TrimSpace(sd.system.Peek()); sys != "" {
					cfg["system"] = sys
				}
				if sd.includeImg.Peek() {
					cfg["include_image"] = true
				}
			case "transform":
				op := strings.TrimSpace(sd.transformOp.Peek())
				cfg["op"] = op
				switch op {
				case "regex_replace":
					cfg["pattern"] = sd.pattern.Peek()
					cfg["replacement"] = sd.replacement.Peek()
				case "regex_extract":
					cfg["pattern"] = sd.pattern.Peek()
				case "join":
					cfg["template"] = sd.joinTpl.Peek()
				case "glossary_lookup":
					cfg["glossary"] = sd.glossary.Peek()
				}
			case "http":
				cfg["url"] = strings.TrimSpace(sd.httpURL.Peek())
				if m := strings.TrimSpace(sd.httpMethod.Peek()); m != "" {
					cfg["method"] = m
				}
				if b := sd.httpBody.Peek(); strings.TrimSpace(b) != "" {
					cfg["body"] = b
				}
				if ts := strings.TrimSpace(sd.httpTimeout.Peek()); ts != "" {
					n, err := strconv.Atoi(ts)
					if err != nil {
						return core.Flow{}, fmt.Errorf("步骤 %q 的 HTTP 超时必须是整数", sd.name.Peek())
					}
					cfg["timeout_sec"] = n
				}
			case "command":
				cfg["program"] = strings.TrimSpace(sd.cmdProgram.Peek())
				var args []string
				for _, line := range strings.Split(sd.cmdArgs.Peek(), "\n") {
					if line = strings.TrimSpace(line); line != "" {
						args = append(args, line)
					}
				}
				if len(args) > 0 {
					cfg["args"] = args
				}
				if ts := strings.TrimSpace(sd.cmdTimeout.Peek()); ts != "" {
					n, err := strconv.Atoi(ts)
					if err != nil {
						return core.Flow{}, fmt.Errorf("步骤 %q 的命令超时必须是整数", sd.name.Peek())
					}
					cfg["timeout_sec"] = n
				}
			}
			var when *core.Condition
			appID := strings.TrimSpace(sd.whenAppID.Peek())
			minStr := strings.TrimSpace(sd.whenMinLen.Peek())
			maxStr := strings.TrimSpace(sd.whenMaxLen.Peek())
			matches := strings.TrimSpace(sd.whenMatches.Peek())
			if appID != "" || minStr != "" || maxStr != "" || matches != "" {
				c := &core.Condition{AppID: appID, Matches: matches}
				if minStr != "" {
					n, err := strconv.Atoi(minStr)
					if err != nil || n < 0 {
						return core.Flow{}, fmt.Errorf("步骤 %q 的最小字数必须是非负整数", sd.name.Peek())
					}
					c.MinLen = n
				}
				if maxStr != "" {
					n, err := strconv.Atoi(maxStr)
					if err != nil || n < 0 {
						return core.Flow{}, fmt.Errorf("步骤 %q 的最大字数必须是非负整数", sd.name.Peek())
					}
					c.MaxLen = n
				}
				when = c
			}
			outSteps[pi] = core.FlowStep{
				ID:       stepID,
				Name:     strings.TrimSpace(sd.name.Peek()),
				Block:    kind,
				Provider: provID,
				When:     when,
				Config:   cfg,
			}
		}
		f.Stages[si] = core.FlowStage{ID: strings.TrimSpace(sg.id.Peek()), Steps: outSteps}
	}
	return f, nil
}

func (a *app) saveFlow(st *settingsState) {
	f, err := a.formFlow(st)
	if err != nil {
		st.tStatus.Set(err.Error())
		return
	}
	f.Builtin = false
	elevated := flowHasElevated(f)
	if elevated {
		if err := a.kernel.ValidateFlowAdmin(f); err != nil {
			st.tStatus.Set(err.Error())
			return
		}
	} else if err := a.workspace().ValidateFlow(f); err != nil {
		st.tStatus.Set(err.Error())
		return
	}
	oldID := st.tplEditing.Peek()
	var saved core.Flow
	if elevated {
		saved, err = a.kernel.SaveFlowAdmin(f)
	} else {
		saved, err = a.workspace().SaveFlow(f)
	}
	if err != nil {
		st.tStatus.Set(err.Error())
		return
	}
	// If this promoted an existing legacy custom template, remove the legacy duplicate.
	if oldID != newTemplateID && oldID == saved.ID {
		if slices.ContainsFunc(a.config().Templates, func(t template) bool { return t.ID == oldID }) {
			_ = a.workspace().DeleteTemplate(oldID)
		}
	}
	st.draftID = ""
	st.tplEditing.Set(saved.ID)
	st.tBuiltin.Set(false)
	st.tStatus.Set("已保存，面板里按 ⌘4 使用")
}

func (a *app) deleteFlow(st *settingsState) {
	id := st.tplEditing.Peek()
	if err := a.workspace().DeleteFlow(id); err != nil {
		if err2 := a.workspace().DeleteTemplate(id); err2 != nil {
			st.tStatus.Set(err.Error())
			return
		}
	}
	st.tplEditing.Set("")
}

func (a *app) copyTemplate(st *settingsState) {
	name := st.tName.Peek()
	st.draftID = ""
	st.tplEditing.Set(newTemplateID)
	st.tBuiltin.Set(false)
	st.tName.Set(name + "（副本）")
	st.tStatus.Set("修改后保存为你的流水线")
}

// draftFlow asks the AI flow composer to create or incrementally refine the
// flow currently shown in the editor.
func (a *app) draftFlow(st *settingsState) {
	ask := strings.TrimSpace(st.aiAsk.Peek())
	if ask == "" || st.aiBusy.Peek() {
		st.tStatus.Set("先描述一下流水线要做什么")
		return
	}
	var current *core.Flow
	if a.hasNonBlankDraftPeek(st) {
		if f, err := a.formFlow(st); err == nil {
			current = &f
		}
	}
	if st.draftCancel != nil {
		st.draftCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	st.draftCancel = cancel
	st.aiBusy.Set(true)
	st.tStatus.Set("AI 正在编排流水线…")
	post := st.post
	go func() {
		defer cancel()
		draft, err := a.workspace().DraftFlow(ctx, ask, current)
		post(func() {
			st.aiBusy.Set(false)
			if err != nil {
				st.tStatus.Set(err.Error())
				return
			}
			if st.tBuiltin.Peek() {
				st.tplEditing.Set(newTemplateID)
				st.tBuiltin.Set(false)
			}
			if st.tplEditing.Peek() == newTemplateID {
				st.draftID = draft.ID
			}
			st.loadFlowIntoDraft(a, draft)
			st.tStatus.Set("草稿已填入，可以先试运行、继续微调或保存")
		})
	}()
}

// tryFlow runs the unsaved flow draft on st.tryInput with live per-step timing
// trace and output preview.
func (a *app) tryFlow(st *settingsState) {
	f, err := a.formFlow(st)
	if err != nil {
		st.tStatus.Set(err.Error())
		return
	}
	f.Builtin = false
	if f.Name == "" {
		f.Name = "试运行草稿"
	}
	elevated := flowHasElevated(f)
	if elevated {
		if err := a.kernel.ValidateFlowAdmin(f); err != nil {
			st.tStatus.Set(err.Error())
			return
		}
	} else if err := a.workspace().ValidateFlow(f); err != nil {
		st.tStatus.Set(err.Error())
		return
	}
	in := strings.TrimSpace(st.tryInput.Peek())
	if in == "" {
		st.tStatus.Set("请填写测试输入")
		return
	}
	runFlow := f
	if f.Input == core.MediaImage {
		cont, ok := flowAfterLeadingOCR(f)
		if !ok {
			st.tStatus.Set("纯识图流水线需要真实截图，保存后可在面板中按截图快捷键测试")
			return
		}
		runFlow = cont
	}
	if st.tryCancel != nil {
		st.tryCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	st.tryCancel = cancel
	initSteps, _ := initialFlowSteps(runFlow)
	st.trySteps.Set(initSteps)
	st.tryBusy.Set(true)
	st.tryOutput.Set("")
	st.tStatus.Set("运行中…")
	post := st.post
	go func() {
		defer cancel()
		runFn := a.workspace().RunFlow
		if elevated {
			runFn = a.kernel.RunFlowAdmin
		}
		res, err := runFn(ctx, core.FlowRequest{Inline: &runFlow, Input: core.FlowInput{Text: in}}, func(ev core.FlowEvent) {
			post(func() {
				st.trySteps.Update(func(cur []stepView) []stepView {
					next := append([]stepView(nil), cur...)
					for i := range next {
						if next[i].id != ev.StepID {
							continue
						}
						switch ev.Kind {
						case core.EventStepStart:
							next[i].status = "running"
						case core.EventStepDelta:
							next[i].text += ev.Delta
						case core.EventStepDone:
							next[i].status = "done"
							next[i].text = ev.Output
							next[i].elapsed = ev.Elapsed
						case core.EventStepSkip:
							next[i].status = "skipped"
						case core.EventStepError:
							next[i].status = "error"
							if ev.Err != nil {
								next[i].errText = ev.Err.Error()
							}
							next[i].elapsed = ev.Elapsed
						}
					}
					return next
				})
				if ev.Kind == core.EventStepDelta && len(runFlow.Stages[len(runFlow.Stages)-1].Steps) == 1 {
					st.tryOutput.Update(func(o string) string { return o + ev.Delta })
				}
			})
		})
		post(func() {
			st.tryBusy.Set(false)
			if err != nil {
				st.tStatus.Set(err.Error())
				return
			}
			st.trySteps.Set(stepViewsFromResults(res.Steps))
			if len(res.Branches) > 1 {
				var parts []string
				for _, b := range res.Branches {
					body := b.Output
					if b.Err != nil {
						body = "错误：" + b.Err.Error()
					} else if b.Skipped {
						body = "（已跳过）"
					}
					parts = append(parts, fmt.Sprintf("【%s】\n%s", b.StepName, body))
				}
				st.tryOutput.Set(strings.Join(parts, "\n\n"))
			} else {
				st.tryOutput.Set(res.FinalText)
			}
			st.tStatus.Set("试运行完成")
		})
	}()
}
