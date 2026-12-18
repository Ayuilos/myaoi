package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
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
	speakEngine *ui.Signal[string]
	speakVoice  *ui.Signal[string]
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
		return locales.BlockOptOCR()
	case "translate":
		return locales.BlockOptTranslate()
	case "rewrite":
		return locales.BlockOptRewrite()
	case "prompt":
		return locales.BlockOptPrompt()
	case "transform":
		return locales.BlockOptTransform()
	case "http":
		return locales.BlockOptHTTP()
	case "command":
		return locales.BlockOptCommand()
	case "speak":
		return locales.BuiltinBlockSpeakTitle() + " (speak)"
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
	provName := locales.ProvidersFollowDefault()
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
		target = locales.FlowsFollowPanel()
	}
	styleChoice := locales.FlowsFollowPanel()
	if idx, ok := configInt(step.Config, "style_index"); ok && idx >= 0 && idx < len(rewriteStyles) {
		styleChoice = localizedRewriteStyleName(idx)
	} else if strings.TrimSpace(configString(step.Config, "instruction")) != "" {
		styleChoice = locales.FlowsCustomStyle()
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
	speakEng := configString(step.Config, "engine")
	if speakEng == "" {
		speakEng = "auto"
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
		speakEngine: ui.NewSignal(speakEng),
		speakVoice:  ui.NewSignal(configString(step.Config, "voice")),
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
	if st.fAllowExtTrigger != nil {
		st.fAllowExtTrigger.Set(f.AllowExternalTrigger && flowHasElevated(f))
	}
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
		f.Stages = []core.FlowStage{{ID: "stage_1", Steps: []core.FlowStep{{ID: "step_1", Name: locales.FlowsDefaultStepName(), Block: "prompt", Config: map[string]any{"prompt": ""}}}}}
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
	c := ui.Current()
	ui.Row().Style(settingRow).Children(func() {
		ui.Text(locales.FlowsTitle).Style(pageTitle, s.Grow(1))
		ui.Show(func() bool { return st.tplEditing.Get() == "" }, func() {
			ui.PrimaryButton("").Label(locales.FlowsComposeAI).Style(smallButton, s.Gap(5)).Children(func() {
				btnIcon(iconSparkles)
				ui.Text(func() string { return strings.TrimPrefix(locales.FlowsComposeAI(), "✦ ") }).Style(s.NoWrap(true), s.MaxLines(1))
			}).OnClick(func() { st.startAICompose(a) })
			ui.Button("").Label(locales.FlowsNewBtn).Style(smallButton, s.Gap(5)).Children(func() {
				btnIcon(iconPlus)
				ui.Text(func() string { return strings.TrimPrefix(locales.FlowsNewBtn(), "+ ") }).Style(s.NoWrap(true), s.MaxLines(1))
				ui.Show(func() bool { return cmdHeld(c) }, func() {
					ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyN)).Style(kbdBadge)
				})
			}).OnClick(func() { st.editTemplate(a, newTemplateID) })
		})
	})
	ui.Show(func() bool { return st.tplEditing.Get() != "" }, func() {
		ui.Show(st.aiComposeMode, func() {
			a.aiComposeView(st)
		}, func() {
			a.templateEditor(st)
		})
	}, func() {
		a.templateList(st)
	})
}

func (a *app) templateList(st *settingsState) {
	c := ui.Current()
	ui.Row().Style(settingRow).Children(func() {
		ui.TextInput(st.tplQuery).Placeholder(locales.PanelSearchFlows).Search().Label(locales.PanelSearchFlows).Style(s.Grow(1))
		ui.Dynamic(func() {
			_ = c.Locale()
			ui.Segmented(st.tplFilter, locales.FlowsFilterAll(), locales.FlowsFilterBuiltin(), locales.FlowsFilterCustom(), locales.FlowsFilterImage()).Label(locales.FlowsFilterLabel)
		})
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
	shownCustom := ui.NewMemoFunc(func() []core.Flow {
		var out []core.Flow
		for _, f := range shown.Get() {
			if !f.Builtin {
				out = append(out, f)
			}
		}
		return out
	}, flowsEqual)
	shownBuiltin := ui.NewMemoFunc(func() []core.Flow {
		var out []core.Flow
		for _, f := range shown.Get() {
			if f.Builtin {
				out = append(out, f)
			}
		}
		return out
	}, flowsEqual)
	customPos := func(id string, all []core.Flow) (idx, total int) {
		idx = -1
		for _, x := range all {
			if x.Builtin {
				continue
			}
			if x.ID == id {
				idx = total
			}
			total++
		}
		return idx, total
	}
	renderCard := func(f core.Flow) {
		totalSteps := 0
		for _, sg := range f.Stages {
			totalSteps += len(sg.Steps)
		}
		ui.Column().Style(cardStyle).Children(func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Column().Style(rowLabel).Children(func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Text(func() string { return localizeFlow(f).Name }).Style(s.FontWeight(s.Bold))
						if f.Builtin {
							ui.Text(locales.PanelBadgeBuiltin).Style(badge)
						} else {
							ui.Text(locales.PanelBadgeCustom).Style(badge)
						}
						if f.Input == core.MediaImage {
							ui.Text(locales.PanelBadgeImage).Style(badge)
						} else if f.Input == core.MediaAny {
							ui.Text(locales.FlowsInputAny).Style(badge)
						}
						ui.Show(func() bool { return st.ocrFlowID.Get() == f.ID }, func() {
							ui.Text(locales.FlowsDefaultOCRBadge).Style(badgeAccent)
						})
						if f.AllowExternalTrigger && flowHasElevated(f) {
							ui.Text(locales.FlowsExtTriggerBadge).Style(badgeWarning)
						}
					})
					if f.Description != "" {
						ui.Text(func() string { return localizeFlow(f).Description }).Style(caption, s.SingleLine(true))
					}
					if totalSteps > 1 {
						flowMiniPreview(f)
					}
				})
				if !f.Builtin {
					ui.Show(func() bool {
						_, total := customPos(f.ID, st.flows.Get())
						return total > 1 && strings.TrimSpace(st.tplQuery.Get()) == "" && st.tplFilter.Get() != 3
					}, func() {
						ui.Button("").Label(func() string {
							return locales.FlowsMoveUpLabel(localizeFlow(f).Name)
						}).Style(slotMoveBtn).Disabled(func() bool {
							idx, _ := customPos(f.ID, st.flows.Get())
							return idx <= 0
						}).Children(func() {
							btnIcon(iconArrowUp)
						}).OnClick(func() {
							_ = a.workspace().MoveFlow(f.ID, -1)
						})
						ui.Button("").Label(func() string {
							return locales.FlowsMoveDownLabel(localizeFlow(f).Name)
						}).Style(slotMoveBtn).Disabled(func() bool {
							idx, total := customPos(f.ID, st.flows.Get())
							return idx < 0 || idx >= total-1
						}).Children(func() {
							btnIcon(iconArrowDown)
						}).OnClick(func() {
							_ = a.workspace().MoveFlow(f.ID, 1)
						})
					})
				}
				ui.Show(func() bool {
					return slices.ContainsFunc(st.panelSlots.Get(), func(sl core.PanelSlot) bool {
						return sl.Kind == core.SlotKindFlow && sl.FlowID == f.ID
					})
				}, func() {
					ui.Text(locales.SlotsPinnedBadge).Style(badgeAccent)
				}, func() {
					ui.Button("").Label(func() string {
						return locales.SlotsPinBtn() + " " + localizeFlow(f).Name
					}).Style(smallButton, s.Gap(4)).Disabled(func() bool {
						return len(st.panelSlots.Get()) >= core.MaxPanelSlotsCap
					}).Children(func() {
						btnIcon(iconPin)
						ui.Text(locales.SlotsPinBtn).Style(s.NoWrap(true), s.MaxLines(1))
					}).OnClick(func() { a.pinFlowToPanel(st, f) })
				})
				if f.Builtin {
					ui.Button(locales.FlowsCopyBtn).Label(func() string { return locales.FlowsCopyLabel(localizeFlow(f).Name) }).Style(smallButton).OnClick(func() {
						st.editTemplate(a, f.ID)
						a.copyTemplate(st)
					})
					ui.Button(locales.FlowsViewBtn).Label(func() string { return locales.FlowsEditLabel(localizeFlow(f).Name) }).Style(smallButton).OnClick(func() { st.editTemplate(a, f.ID) })
				} else {
					ui.Button(locales.FlowsEditBtn).Label(func() string { return locales.FlowsEditLabel(localizeFlow(f).Name) }).Style(smallButton).OnClick(func() { st.editTemplate(a, f.ID) })
				}
			})
		})
	}
	ui.Show(func() bool { return len(shownCustom.Get()) > 0 && len(shownBuiltin.Get()) > 0 }, func() {
		ui.Text(locales.FlowsSectionCustom).Style(caption, s.FontWeight(s.Semibold))
	})
	ui.For(shownCustom, func(f core.Flow) string { return f.ID }, renderCard)
	ui.Show(func() bool { return len(shownCustom.Get()) > 0 && len(shownBuiltin.Get()) > 0 }, func() {
		ui.Text(locales.FlowsSectionBuiltin).Style(caption, s.FontWeight(s.Semibold), s.Margin(6, 0, 0, 0))
	})
	ui.For(shownBuiltin, func(f core.Flow) string { return f.ID }, renderCard)
	ui.Show(func() bool { return len(shown.Get()) == 0 }, func() { ui.Text(locales.PanelNoFlowsFound).Style(caption) })
}

// templatesSig is the user's legacy templates as a signal of the window, kept
// in line with core snapshots.
func (a *app) templatesSig(st *settingsState) *ui.Signal[[]template] {
	return st.custom
}

func (st *settingsState) closeTemplateEditor() {
	if st.draftCancel != nil {
		st.draftCancel()
		st.draftCancel = nil
	}
	if st.tryCancel != nil {
		st.tryCancel()
		st.tryCancel = nil
	}
	st.tryBusy.Set(false)
	st.draftGen++
	st.aiBusy.Set(false)
	st.aiStatus.Set("")
	st.aiStatusErr.Set(false)
	st.aiComposeMode.Set(false)
	st.aiPanelOpen.Set(false)
	st.tplEditing.Set("")
}

func (st *settingsState) startAICompose(a *app) {
	st.editTemplate(a, newTemplateID)
	st.aiComposeMode.Set(true)
	st.aiPanelOpen.Set(true)
}

// editTemplate opens the unified flow composer/editor on id, or a new blank draft.
func (st *settingsState) editTemplate(a *app, id string) {
	if st.draftCancel != nil {
		st.draftCancel()
		st.draftCancel = nil
	}
	st.draftGen++
	st.tab.Set(tabTemplates)
	st.tStatus.Set("")
	st.tryOutput.Set("")
	st.trySteps.Set(nil)
	st.aiAsk.Set("")
	st.aiBusy.Set(false)
	st.aiStatus.Set("")
	st.aiStatusErr.Set(false)
	st.aiComposeMode.Set(false)
	st.aiPanelOpen.Set(false)
	st.draftID = ""
	var f core.Flow
	if id != newTemplateID {
		fs := a.kernel.Snapshot().Flows
		if found, ok := flowByID(fs, id); ok {
			f = localizeFlow(found)
		} else {
			id = newTemplateID
		}
	}
	if id == newTemplateID {
		f = core.Flow{
			Input:   core.MediaText,
			Enabled: true,
			Stages: []core.FlowStage{{ID: "stage_1", Steps: []core.FlowStep{{
				ID: "step_1", Name: locales.FlowsDefaultStepName(), Block: "prompt", Config: map[string]any{"prompt": ""},
			}}}},
		}
	}
	st.tplEditing.Set(id)
	st.tBuiltin.Set(f.Builtin)
	st.loadFlowIntoDraft(a, f)
}

func (a *app) aiComposeView(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Button(locales.FlowsBackToList).Style(linkButton).OnClick(func() { st.closeTemplateEditor() })
		ui.Text(locales.FlowsEditorAICompose).Style(caption, s.Grow(1))
		ui.Button(locales.FlowsSwitchToManual).Style(linkButton).OnClick(func() {
			st.aiComposeMode.Set(false)
			st.aiPanelOpen.Set(false)
		})
	})

	ui.Column().Style(s.Of(composerBox, s.Padding(16, 18), s.Gap(10))).Children(func() {
		ui.Text(locales.FlowsComposePageTitle).Style(s.FontSize(15), s.FontWeight(s.Bold))
		ui.Text(locales.FlowsComposeHint).Style(caption)
		ui.Row().Style(settingRow).Children(func() {
			ui.TextInput(st.aiAsk).Placeholder(locales.FlowsComposerPlaceholder).
				OnSubmit(func() { a.draftFlow(st) }).Label(locales.FlowsComposerInputLabel).AutoFocus().Style(s.Grow(1))
			ui.PrimaryButton(func() string {
				if st.aiBusy.Get() {
					return locales.PanelStatusGenerating()
				}
				return locales.FlowsComposerGenerate()
			}).Style(smallButton).Disabled(st.aiBusy).OnClick(func() { a.draftFlow(st) })
		})
		ui.Show(func() bool { return st.aiStatus.Get() != "" }, func() {
			ui.Text(st.aiStatus).Style(s.Dynamic(func() s.Attr {
				if st.aiStatusErr.Get() {
					return s.Of(statusText, s.TextColor(s.Palette.Danger))
				}
				return statusText
			}))
		})
	})

	ui.Column().Style(group).Children(func() {
		ui.Text(locales.FlowsComposeExamplesLabel).Style(sectionTitle)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Wrap(true), s.Width(s.Fill)).Children(func() {
			for _, ex := range []func() string{locales.FlowsExample1, locales.FlowsExample2, locales.FlowsExample3} {
				ex := ex
				ui.Button(ex).Style(smallButton).Disabled(st.aiBusy).OnClick(func() {
					st.aiAsk.Set(ex())
					st.aiStatus.Set("")
					st.aiStatusErr.Set(false)
				})
			}
		})
	})
}

func (a *app) templateEditor(st *settingsState) {
	c := ui.Current()
	provNames := func() []string {
		ns := []string{locales.ProvidersFollowDefault()}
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
	targetOpts := func() []string {
		return append([]string{locales.FlowsFollowPanel()}, st.allTargetLangs()...)
	}
	styleOpts := func() []string {
		out := make([]string, 0, len(rewriteStyles)+2)
		out = append(out, locales.FlowsFollowPanel(), locales.FlowsCustomStyle())
		for i := range rewriteStyles {
			out = append(out, localizedRewriteStyleName(i))
		}
		return out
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
		ui.Button(locales.FlowsBackToList).Style(linkButton).OnClick(func() { st.closeTemplateEditor() })
		ui.Text(func() string {
			switch {
			case st.tplEditing.Get() == newTemplateID:
				return locales.FlowsEditorNew()
			case st.tBuiltin.Get():
				return locales.FlowsEditorBuiltin(st.tName.Get())
			}
			return locales.FlowsEditorEdit(st.tName.Get())
		}).Style(caption, s.Grow(1))
		ui.Text(func() string {
			sgs := st.fStages.Get()
			stepCount := 0
			for _, sg := range sgs {
				stepCount += len(sg.steps.Get())
			}
			return locales.FlowsStepCount(stepCount)
		}).Style(badge)
		ui.Show(func() bool { return !st.tBuiltin.Get() }, func() {
			ui.Button(func() string {
				if st.aiPanelOpen.Get() {
					return locales.FlowsAIToggleClose()
				}
				return locales.FlowsAIToggleOpen()
			}).Style(smallButton).OnClick(func() {
				st.aiPanelOpen.Set(!st.aiPanelOpen.Peek())
			})
		})
	})

	// Prominent top banner for read-only built-in flows so "复制为自定义" is
	// immediately reachable above the fold instead of buried at the bottom.
	ui.Show(st.tBuiltin, func() {
		ui.Row().Style(builtinBanner).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Text(locales.FlowsBuiltinReadonlyTitle).Style(s.FontSize(13), s.FontWeight(s.Bold))
				ui.Text(locales.FlowsBuiltinReadonlyNote).Style(caption)
			})
			ui.PrimaryButton(locales.FlowsCopyAsCustom).Style(smallButton).OnClick(func() { a.copyTemplate(st) })
		})
	})

	// Collapsible AI Flow Composer bar (custom/new flows only; never shown on read-only built-in flows)
	ui.Show(func() bool { return !st.tBuiltin.Get() && st.aiPanelOpen.Get() }, func() {
		ui.Column().Style(composerBox).Children(func() {
			ui.Text(locales.FlowsComposerTitle).Style(sectionTitle)
			ui.Text(locales.FlowsComposerNote).Style(caption)
			ui.Row().Style(settingRow).Children(func() {
				ui.TextInput(st.aiAsk).Placeholder(locales.FlowsComposerPlaceholder).
					OnSubmit(func() { a.draftFlow(st) }).Label(locales.FlowsComposerInputLabel).Style(s.Grow(1))
				ui.PrimaryButton(func() string {
					if st.aiBusy.Get() {
						return locales.PanelStatusGenerating()
					}
					if a.hasNonBlankDraft(st) {
						return locales.FlowsComposerUpdate()
					}
					return locales.FlowsComposerGenerate()
				}).Style(smallButton).Disabled(st.aiBusy).OnClick(func() { a.draftFlow(st) })
			})
			ui.Show(func() bool { return st.aiStatus.Get() != "" }, func() {
				ui.Text(st.aiStatus).Style(s.Dynamic(func() s.Attr {
					if st.aiStatusErr.Get() {
						return s.Of(statusText, s.TextColor(s.Palette.Danger))
					}
					return statusText
				}))
			})
		})
	})

	// Basic metadata
	ui.Column().Style(group).Children(func() {
		labeled(locales.FlowsNameLabel, func() {
			ui.TextInput(st.tName).Placeholder(locales.FlowsNamePlaceholder).Label(locales.FlowsNameLabel).ReadOnly(st.tBuiltin).Style(fieldStyle)
		})
		labeled(locales.FlowsDescLabel, func() {
			ui.TextInput(st.tDesc).Placeholder(locales.FlowsDescPlaceholder).Label(locales.FlowsDescLabel).ReadOnly(st.tBuiltin).Style(fieldStyle)
		})
		settingRowView(locales.FlowsInputTypeLabel, locales.FlowsInputTypeNote, func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.fInput, localizedFlowInputLabels()...).Label(locales.FlowsInputTypeLabel).Disabled(st.tBuiltin)
			})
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
							return locales.FlowsStageTitle(idx + 1)
						}).Style(s.FontWeight(s.Bold), s.Grow(1))
						ui.Show(func() bool { return !st.tBuiltin.Get() }, func() {
							ui.Button(locales.FlowsAddBranch).Style(linkButton).OnClick(func() { a.addBranchToStage(st, sg) })
							ui.Button("↑").Label(locales.FlowsMoveStageUp).Style(linkButton).OnClick(func() { a.moveStage(st, sg, -1) })
							ui.Button("↓").Label(locales.FlowsMoveStageDown).Style(linkButton).OnClick(func() { a.moveStage(st, sg, 1) })
							ui.Show(func() bool { return len(st.fStages.Get()) > 1 }, func() {
								ui.Button(locales.FlowsRemoveStage).Style(linkButton).OnClick(func() { a.removeStage(st, sg) })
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
			ui.Button(locales.FlowsAddNextStage).Style(smallButton).OnClick(func() { a.addStage(st) })
		})
	})

	// Per-flow external trigger opt-in (only shown for custom flows with elevated http/command steps)
	ui.Show(func() bool { return !st.tBuiltin.Get() && draftHasElevatedReactive(st) }, func() {
		ui.Column().Style(cautionGroup).Children(func() {
			settingRowView(locales.FlowsExtTriggerLabel, locales.FlowsExtTriggerNote, func() {
				ui.Switch(st.fAllowExtTrigger, "").Label(locales.FlowsExtTriggerLabel)
			})
		})
	})

	// Collapsible trigger configuration (app-context recommendations)
	ui.Column().Style(group).Children(func() {
		ui.Row().Style(settingRow).Children(func() {
			ui.Button(func() string {
				if st.fTriggerOpen.Get() {
					return locales.FlowsTriggerOpen()
				}
				return locales.FlowsTriggerClosed()
			}).Style(linkButton).OnClick(func() { st.fTriggerOpen.Set(!st.fTriggerOpen.Peek()) })
			ui.Spacer()
			ui.Text(locales.FlowsTriggerHint).Style(caption)
		})
		ui.Show(st.fTriggerOpen, func() {
			labeled(locales.FlowsTriggerAppIDsLabel, func() {
				ui.TextInput(st.fTriggerAppIDs).Placeholder(locales.FlowsTriggerAppIDsPlaceholder).Label(locales.FlowsTriggerAppIDsAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			labeled(locales.FlowsTriggerAppNamesLabel, func() {
				ui.TextInput(st.fTriggerAppNames).Placeholder(locales.FlowsTriggerAppNamesPlaceholder).Label(locales.FlowsTriggerAppNamesAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
		})
	})

	// Step-by-step dry run preview
	ui.Column().Style(group).Children(func() {
		ui.Text(locales.FlowsDryRunTitle).Style(sectionTitle)
		ui.TextArea(st.tryInput).Lines(2, 5).Placeholder(locales.FlowsDryRunPlaceholder).Label(locales.FlowsDryRunInputLabel).Style(fieldStyle)
		ui.Row().Style(settingRow).Children(func() {
			ui.Text(st.tStatus).Style(statusText, s.Grow(1))
			ui.Button(func() string {
				if st.tryBusy.Get() {
					return locales.FlowsDryRunRunning()
				}
				return locales.FlowsDryRunBtn()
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
				ui.Button(locales.FlowsDeleteBtn).Style(dangerBtnText).OnClick(func() { a.deleteFlow(st) })
			})
			ui.Spacer()
			ui.PrimaryButton("").Label(locales.FlowsSaveBtn).Style(s.Gap(4)).Children(func() {
				ui.Text(locales.FlowsSaveBtn).Style(s.NoWrap(true), s.MaxLines(1))
				ui.Show(func() bool { return cmdHeld(c) }, func() {
					ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyS)).Style(kbdBadgeOnAccent)
				})
			}).OnClick(func() { a.saveFlow(st) })
		})
	})
}

// flowMiniPreview renders a compact visual flow diagram on list cards:
// sequential stages connect with → arrows, while simultaneous steps share a
// grouped horizontal pill cluster.
func flowMiniPreview(f core.Flow) {
	c := ui.Current()
	ui.Dynamic(func() {
		_ = c.Locale()
		lf := localizeFlow(f)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.Wrap(true), s.Margin(2, 0, 0, 0)).Children(func() {
			for si, sg := range lf.Stages {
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

func (a *app) stepCardView(st *settingsState, sg *stageDraft, sd *stepDraft, blockOpts, provNames, targetOpts, styleOpts func() []string) {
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
			ui.TextInput(sd.name).Placeholder(locales.FlowsStepNamePlaceholder).Label(locales.FlowsStepNamePlaceholder).ReadOnly(st.tBuiltin).Style(s.Grow(1), s.FontSize(12))
			ui.Select(sd.block, blockOpts).Label(locales.FlowsStepBlockLabel).Disabled(st.tBuiltin).Style(s.FontSize(12))
			ui.Show(func() bool { return !st.tBuiltin.Get() && len(sg.steps.Get()) > 1 }, func() {
				ui.Button("×").Label(locales.FlowsRemoveBranchLabel).Style(linkButton).OnClick(func() { a.removeBranchFromStage(sg, sd) })
			})
		})
		ui.Show(func() bool {
			k := blockKindFromOption(sd.block.Get())
			if k == "speak" {
				return sd.speakEngine.Get() == "ai"
			}
			return k != "transform" && k != "http" && k != "command"
		}, func() {
			settingRowView(locales.FlowsStepProvider, "", func() {
				ui.Select(sd.provider, provNames).Label(locales.FlowsStepProviderLabel).Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
		})

		// Block-specific parameter editor
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "ocr" }, func() {
			settingRowView(locales.GeneralOCREngine, "", func() {
				ui.Select(sd.ocrEngine, ocrEngineOptions).Label(locales.FlowsOCREngineLabel).Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			labeled(locales.FlowsOCRPromptLabel, func() {
				ui.TextInput(sd.ocrPrompt).Placeholder(locales.FlowsOCRPromptPlaceholder).Label(locales.FlowsOCRPromptAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "translate" }, func() {
			settingRowView(locales.PanelTargetLang, "", func() {
				ui.Select(sd.targetLang, targetOpts).Label(locales.FlowsStepTargetLabel).Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			labeled(locales.FlowsGlossaryLabel, func() {
				ui.TextInput(sd.glossary).Placeholder(locales.FlowsGlossaryPlaceholder).Label(locales.FlowsGlossaryAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "rewrite" }, func() {
			settingRowView(locales.FlowsRewriteStyleLabel, "", func() {
				ui.Select(sd.styleChoice, styleOpts).Label(locales.FlowsRewriteStyleLabel).Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			ui.Show(func() bool { return sd.styleChoice.Get() == locales.FlowsCustomStyle() }, func() {
				labeled(locales.FlowsCustomRewriteLabel, func() {
					ui.TextInput(sd.instruction).Placeholder(locales.FlowsCustomRewritePlaceholder).Label(locales.FlowsCustomRewriteAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
				})
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "prompt" }, func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Text(locales.FlowsPromptTemplate).Style(caption, s.Grow(1))
				for _, v := range []string{"{{prev}}", "{{input}}", "{{target_lang}}"} {
					v := v
					ui.Button("+ " + v).Style(linkButton).Disabled(st.tBuiltin).OnClick(func() { insertIntoStepPrompt(sd, v) })
				}
			})
			sd.promptEl = ui.TextArea(sd.prompt).Lines(3, 8).ReadOnly(st.tBuiltin).
				Placeholder(locales.FlowsPromptPlaceholder)
			sd.promptEl.Label(locales.FlowsPromptBodyLabel).Style(fieldStyle, s.FontSize(12))
			labeled(locales.FlowsSystemPromptLabel, func() {
				ui.TextInput(sd.system).Placeholder(locales.FlowsSystemPromptPlaceholder).Label(locales.FlowsSystemPromptAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			ui.Show(func() bool { return st.fInput.Get() != 0 }, func() {
				settingRowView(locales.FlowsIncludeImage, locales.FlowsIncludeImageNote, func() {
					ui.Switch(sd.includeImg, "").Label(locales.FlowsIncludeImage).Disabled(st.tBuiltin)
				})
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "transform" }, func() {
			settingRowView(locales.FlowsTransformOp, "", func() {
				ui.Select(sd.transformOp, transformOpOpts).Label(locales.FlowsTransformOpLabel).Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			ui.Show(func() bool { op := sd.transformOp.Get(); return op == "regex_replace" || op == "regex_extract" }, func() {
				labeled(locales.FlowsRegexLabel, func() {
					ui.TextInput(sd.pattern).Placeholder(locales.FlowsRegexPlaceholder).Label(locales.FlowsRegexAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
				})
			})
			ui.Show(func() bool { return sd.transformOp.Get() == "regex_replace" }, func() {
				labeled(locales.FlowsReplaceWithLabel, func() {
					ui.TextInput(sd.replacement).Placeholder(locales.FlowsReplaceWithPlaceholder).Label(locales.FlowsReplaceWithPlaceholder).ReadOnly(st.tBuiltin).Style(fieldStyle)
				})
			})
			ui.Show(func() bool { return sd.transformOp.Get() == "join" }, func() {
				labeled(locales.FlowsJoinTplLabel, func() {
					ui.TextArea(sd.joinTpl).Lines(2, 5).Placeholder(locales.FlowsJoinTplPlaceholder).Label(locales.FlowsJoinTplLabel).ReadOnly(st.tBuiltin).Style(fieldStyle)
				})
			})
			ui.Show(func() bool { return sd.transformOp.Get() == "glossary_lookup" }, func() {
				labeled(locales.FlowsGlossaryTableLabel, func() {
					ui.TextArea(sd.glossary).Lines(2, 5).Placeholder(locales.FlowsGlossaryTablePlaceholder).Label(locales.FlowsGlossaryTableAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
				})
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "http" }, func() {
			settingRowView(locales.FlowsHTTPMethod, "", func() {
				ui.Select(sd.httpMethod, httpMethodOpts).Label(locales.FlowsHTTPMethod).Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			labeled(locales.FlowsHTTPURLLabel, func() {
				ui.TextInput(sd.httpURL).Placeholder("https://example.com/webhook").Label("HTTP URL").ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			labeled(locales.FlowsHTTPBodyLabel, func() {
				ui.TextArea(sd.httpBody).Lines(2, 4).Placeholder(`{"text":"{{prev}}"}`).Label(locales.FlowsHTTPBodyAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			labeled(locales.FlowsTimeoutLabel, func() {
				ui.TextInput(sd.httpTimeout).Placeholder("15").Label(locales.FlowsHTTPTimeoutAccessible).ReadOnly(st.tBuiltin).Style(s.Width(100), s.FontSize(12))
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "command" }, func() {
			labeled(locales.FlowsCmdProgramLabel, func() {
				ui.TextInput(sd.cmdProgram).Placeholder(locales.FlowsCmdProgramPlaceholder).Label(locales.FlowsCmdProgramAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			labeled(locales.FlowsCmdArgsLabel, func() {
				ui.TextArea(sd.cmdArgs).Lines(2, 4).Placeholder("-r\n.text").Label(locales.FlowsCmdArgsAccessible).ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
			labeled(locales.FlowsTimeoutLabel, func() {
				ui.TextInput(sd.cmdTimeout).Placeholder("15").Label(locales.FlowsCmdTimeoutAccessible).ReadOnly(st.tBuiltin).Style(s.Width(100), s.FontSize(12))
			})
		})
		ui.Show(func() bool { return blockKindFromOption(sd.block.Get()) == "speak" }, func() {
			settingRowView(locales.ProvidersSceneTTS, "", func() {
				ui.Select(sd.speakEngine, ocrEngineOptions).Label(locales.ProvidersSceneTTS).Disabled(st.tBuiltin).Style(s.FontSize(12))
			})
			labeled(locales.TtsVoiceLabel, func() {
				ui.TextInput(sd.speakVoice).Placeholder(locales.TtsSystemVoiceAuto).Label(locales.TtsVoiceLabel).ReadOnly(st.tBuiltin).Style(fieldStyle)
			})
		})

		// Optional deterministic condition gate
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center)).Children(func() {
			ui.Button(func() string {
				if sd.whenOpen.Get() {
					return locales.FlowsWhenHide()
				}
				return locales.FlowsWhenShow()
			}).Style(linkButton).OnClick(func() { sd.whenOpen.Set(!sd.whenOpen.Peek()) })
		})
		ui.Show(sd.whenOpen, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Width(s.Fill)).Children(func() {
				ui.TextInput(sd.whenAppID).Placeholder(locales.FlowsWhenAppID).Label("App ID").ReadOnly(st.tBuiltin).Style(s.MinWidth(120), s.Grow(1), s.FontSize(12))
				ui.TextInput(sd.whenMinLen).Placeholder(locales.FlowsWhenMinLen).Label(locales.FlowsWhenMinLen).ReadOnly(st.tBuiltin).Style(s.Width(80), s.FontSize(12))
				ui.TextInput(sd.whenMaxLen).Placeholder(locales.FlowsWhenMaxLen).Label(locales.FlowsWhenMaxLen).ReadOnly(st.tBuiltin).Style(s.Width(80), s.FontSize(12))
				ui.TextInput(sd.whenMatches).Placeholder(locales.FlowsWhenMatches).Label(locales.FlowsWhenMatches).ReadOnly(st.tBuiltin).Style(s.MinWidth(120), s.Grow(1), s.FontSize(12))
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
		ID: fmt.Sprintf("step_%d_1", idx), Name: locales.FlowsNewStepName(), Block: "prompt", Config: map[string]any{"prompt": "{{prev}}"},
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
		ID: st.nextDraftKey("branch"), Name: locales.FlowsBranchDefaultName(n), Block: "prompt", Config: map[string]any{"prompt": "{{prev}}"},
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
	cfg := a.config()
	provs := cfg.Providers
	for si, sg := range sgs {
		steps := sg.steps.Peek()
		outSteps := make([]core.FlowStep, len(steps))
		for pi, sd := range steps {
			kind := blockKindFromOption(sd.block.Peek())
			stepID := sanitizeEditorStepID(sd.id.Peek(), fmt.Sprintf("step_%d_%d", si+1, pi+1), usedIDs)
			provID := ""
			if pname := sd.provider.Peek(); pname != "" {
				if idx := slices.IndexFunc(provs, func(p provider) bool { return p.Name == pname }); idx >= 0 {
					provID = provs[idx].ID
				}
			}
			stepCfg := map[string]any{}
			switch kind {
			case "ocr":
				if eng := strings.TrimSpace(sd.ocrEngine.Peek()); eng != "" {
					stepCfg["engine"] = eng
				}
				if pr := strings.TrimSpace(sd.ocrPrompt.Peek()); pr != "" {
					stepCfg["prompt"] = pr
				}
			case "translate":
				if tl := strings.TrimSpace(sd.targetLang.Peek()); tl != "" && cfg.ValidTargetLang(tl) {
					stepCfg["target_lang"] = tl
				}
				if gl := strings.TrimSpace(sd.glossary.Peek()); gl != "" {
					stepCfg["glossary"] = gl
				}
			case "rewrite":
				choice := sd.styleChoice.Peek()
				if idx := rewriteStyleIndexFromLabel(choice); idx >= 0 {
					stepCfg["style_index"] = idx
				} else if choice == locales.FlowsCustomStyle() {
					if ins := strings.TrimSpace(sd.instruction.Peek()); ins != "" {
						stepCfg["instruction"] = ins
					}
				}
			case "prompt":
				stepCfg["prompt"] = strings.TrimSpace(sd.prompt.Peek())
				if sys := strings.TrimSpace(sd.system.Peek()); sys != "" {
					stepCfg["system"] = sys
				}
				if sd.includeImg.Peek() {
					stepCfg["include_image"] = true
				}
			case "transform":
				op := strings.TrimSpace(sd.transformOp.Peek())
				stepCfg["op"] = op
				switch op {
				case "regex_replace":
					stepCfg["pattern"] = sd.pattern.Peek()
					stepCfg["replacement"] = sd.replacement.Peek()
				case "regex_extract":
					stepCfg["pattern"] = sd.pattern.Peek()
				case "join":
					stepCfg["template"] = sd.joinTpl.Peek()
				case "glossary_lookup":
					stepCfg["glossary"] = sd.glossary.Peek()
				}
			case "http":
				stepCfg["url"] = strings.TrimSpace(sd.httpURL.Peek())
				if m := strings.TrimSpace(sd.httpMethod.Peek()); m != "" {
					stepCfg["method"] = m
				}
				if b := sd.httpBody.Peek(); strings.TrimSpace(b) != "" {
					stepCfg["body"] = b
				}
				if ts := strings.TrimSpace(sd.httpTimeout.Peek()); ts != "" {
					n, err := strconv.Atoi(ts)
					if err != nil {
						return core.Flow{}, fmt.Errorf("%s", locales.FlowsErrHTTPTimeout(sd.name.Peek()))
					}
					stepCfg["timeout_sec"] = n
				}
			case "command":
				stepCfg["program"] = strings.TrimSpace(sd.cmdProgram.Peek())
				var args []string
				for _, line := range strings.Split(sd.cmdArgs.Peek(), "\n") {
					if line = strings.TrimSpace(line); line != "" {
						args = append(args, line)
					}
				}
				if len(args) > 0 {
					stepCfg["args"] = args
				}
				if ts := strings.TrimSpace(sd.cmdTimeout.Peek()); ts != "" {
					n, err := strconv.Atoi(ts)
					if err != nil {
						return core.Flow{}, fmt.Errorf("%s", locales.FlowsErrCmdTimeout(sd.name.Peek()))
					}
					stepCfg["timeout_sec"] = n
				}
			case "speak":
				if eng := strings.TrimSpace(sd.speakEngine.Peek()); eng != "" && eng != "auto" {
					stepCfg["engine"] = eng
				}
				if v := strings.TrimSpace(sd.speakVoice.Peek()); v != "" {
					stepCfg["voice"] = v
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
						return core.Flow{}, fmt.Errorf("%s", locales.FlowsErrMinLen(sd.name.Peek()))
					}
					c.MinLen = n
				}
				if maxStr != "" {
					n, err := strconv.Atoi(maxStr)
					if err != nil || n < 0 {
						return core.Flow{}, fmt.Errorf("%s", locales.FlowsErrMaxLen(sd.name.Peek()))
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
				Config:   stepCfg,
			}
		}
		f.Stages[si] = core.FlowStage{ID: strings.TrimSpace(sg.id.Peek()), Steps: outSteps}
	}
	if !f.Builtin && flowHasElevated(f) && st.fAllowExtTrigger != nil {
		f.AllowExternalTrigger = st.fAllowExtTrigger.Peek()
	} else {
		f.AllowExternalTrigger = false
	}
	return f, nil
}

func draftHasElevatedReactive(st *settingsState) bool {
	for _, sg := range st.fStages.Get() {
		for _, sd := range sg.steps.Get() {
			k := blockKindFromOption(sd.block.Get())
			if k == "http" || k == "command" {
				return true
			}
		}
	}
	return false
}

func (a *app) saveFlow(st *settingsState) {
	f, err := a.formFlow(st)
	if err != nil {
		st.tStatus.Set(localizeCoreError(err))
		return
	}
	f.Builtin = false
	elevated := flowHasElevated(f)
	if elevated {
		if err := a.kernel.ValidateFlowAdmin(f); err != nil {
			st.tStatus.Set(localizeCoreError(err))
			return
		}
	} else if err := a.workspace().ValidateFlow(f); err != nil {
		st.tStatus.Set(localizeCoreError(err))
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
		st.tStatus.Set(localizeCoreError(err))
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
	if idx := slices.IndexFunc(a.config().PanelSlots, func(sl core.PanelSlot) bool { return sl.Kind == core.SlotKindLibrary }); idx >= 0 && idx < core.MaxPanelSlotsCap {
		st.tStatus.Set(locales.FlowsSavedNotice(ui.ShortcutText(ui.Cmd, ui.Key1+ui.Key(idx))))
	} else {
		st.tStatus.Set(locales.FlowsSavedNoticeUnpinned())
	}
}

func (a *app) deleteFlow(st *settingsState) {
	id := st.tplEditing.Peek()
	if err := a.workspace().DeleteFlow(id); err != nil {
		if err2 := a.workspace().DeleteTemplate(id); err2 != nil {
			st.tStatus.Set(localizeCoreError(err))
			return
		}
	}
	st.closeTemplateEditor()
}

func (a *app) copyTemplate(st *settingsState) {
	name := st.tName.Peek()
	st.draftID = ""
	st.tplEditing.Set(newTemplateID)
	st.tBuiltin.Set(false)
	st.aiComposeMode.Set(false)
	st.aiPanelOpen.Set(false)
	st.aiStatus.Set("")
	st.aiStatusErr.Set(false)
	st.tName.Set(locales.FlowsCopySuffix(name))
	if st.fAllowExtTrigger != nil {
		st.fAllowExtTrigger.Set(false)
	}
	st.tStatus.Set(locales.FlowsCopyNotice())
}

// draftFlow asks the AI flow composer to create or incrementally refine the
// custom flow currently shown in the editor.
func (a *app) draftFlow(st *settingsState) {
	if st.tBuiltin.Peek() || st.aiBusy.Peek() {
		return
	}
	ask := strings.TrimSpace(st.aiAsk.Peek())
	if ask == "" {
		st.aiStatus.Set(locales.FlowsAskEmpty())
		st.aiStatusErr.Set(true)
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
	st.draftGen++
	gen := st.draftGen
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	st.draftCancel = cancel
	st.aiBusy.Set(true)
	st.aiStatus.Set(locales.FlowsDraftingStatus())
	st.aiStatusErr.Set(false)
	post := st.post
	go func() {
		defer cancel()
		draft, err := a.workspace().DraftFlow(ctx, ask, current)
		post(func() {
			if st.draftGen != gen || st.tplEditing.Peek() == "" || st.tBuiltin.Peek() {
				return
			}
			st.aiBusy.Set(false)
			if err != nil {
				st.aiStatus.Set(localizeCoreError(err))
				st.aiStatusErr.Set(true)
				return
			}
			if st.tplEditing.Peek() == newTemplateID {
				st.draftID = draft.ID
			}
			st.loadFlowIntoDraft(a, draft)
			st.aiAsk.Set("")
			st.aiComposeMode.Set(false)
			st.aiPanelOpen.Set(true)
			st.aiStatus.Set(locales.FlowsDraftReady())
			st.aiStatusErr.Set(false)
		})
	}()
}

// tryFlow runs the unsaved flow draft on st.tryInput with live per-step timing
// trace and output preview.
func (a *app) tryFlow(st *settingsState) {
	f, err := a.formFlow(st)
	if err != nil {
		st.tStatus.Set(localizeCoreError(err))
		return
	}
	f.Builtin = false
	if f.Name == "" {
		f.Name = locales.FlowsDryRunDraftName()
	}
	elevated := flowHasElevated(f)
	if elevated {
		if err := a.kernel.ValidateFlowAdmin(f); err != nil {
			st.tStatus.Set(localizeCoreError(err))
			return
		}
	} else if err := a.workspace().ValidateFlow(f); err != nil {
		st.tStatus.Set(localizeCoreError(err))
		return
	}
	in := strings.TrimSpace(st.tryInput.Peek())
	if in == "" {
		st.tStatus.Set(locales.FlowsDryRunNeedInput())
		return
	}
	runFlow := f
	if f.Input == core.MediaImage {
		cont, ok := flowAfterLeadingOCR(f)
		if !ok {
			st.tStatus.Set(locales.FlowsDryRunImageOnly())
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
	st.tStatus.Set(locales.FlowsDryRunRunning())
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
								next[i].errText = localizeCoreError(ev.Err)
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
				st.tStatus.Set(localizeCoreError(err))
				return
			}
			st.trySteps.Set(stepViewsFromResults(res.Steps))
			if len(res.Branches) > 1 {
				var parts []string
				for _, b := range res.Branches {
					body := b.Output
					if b.Err != nil {
						body = locales.PanelErrorPrefix(localizeCoreError(b.Err))
					} else if b.Skipped {
						body = locales.PanelStepSkippedShort()
					}
					parts = append(parts, fmt.Sprintf("【%s】\n%s", b.StepName, body))
				}
				st.tryOutput.Set(strings.Join(parts, "\n\n"))
			} else {
				st.tryOutput.Set(res.FinalText)
			}
			st.tStatus.Set(locales.FlowsDryRunDone())
		})
	}()
}
