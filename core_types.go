package main

import (
	"reflect"
	"regexp"
	"strings"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
)

// Shell-side aliases for core value types. They exist only so the desktop
// shell and its tests read naturally; all behavior is implemented in
// internal/core, never duplicated here.
type (
	config        = core.Config
	provider      = core.Provider
	template      = core.Template
	chatRequest   = core.ChatRequest
	modelOption   = core.ModelOption
	appInfo       = core.AppInfo
	flow          = core.Flow
	flowStage     = core.FlowStage
	flowStep      = core.FlowStep
	flowEvent     = core.FlowEvent
	stepResult    = core.StepResult
	blockSpec       = core.BlockSpec
	flowCondition   = core.Condition
	localGateway    = core.LocalGateway
	catalogProvider = core.CatalogProvider
)

const (
	kindWorkbuddy  = core.KindWorkbuddy
	kindDeepseek   = core.KindDeepseek
	kindQwen       = core.KindQwen
	kindChatGPT    = core.KindChatGPT
	kindOpenRouter = core.KindOpenRouter
	kindOpenAI     = core.KindOpenAI
	kindAnthropic  = core.KindAnthropic
	kindGemini     = core.KindGemini
	kindMagpie     = core.KindMagpie
	kindOllama     = core.KindOllama
	kindLMStudio   = core.KindLMStudio
	kindCustom     = core.KindCustom

	groupCN     = core.GroupCN
	groupGlobal = core.GroupGlobal
	groupCustom = core.GroupCustom

	ocrSystem = core.OCRSystem
	ocrAI     = core.OCRAI

	defaultPanelShortcut = core.DefaultPanelShortcut
	defaultOCRShortcut   = core.DefaultOCRShortcut

	wbAPI      = core.WorkBuddyAPI
	wbKeysPage = core.WBKeysPage

	ocrPrompt           = core.OCRPrompt
	templateDraftPrompt = core.TemplateDraftPrompt
)

var (
	providerKinds   = core.ProviderKinds
	targetLanguages = core.TargetLanguages
	rewriteStyles   = core.RewriteStyles
	themeLabels     = core.ThemeLabels
	fontSizeLabels  = core.FontSizeLabels
	templateVars    = core.TemplateVars

	errNoAPIKey      = core.ErrNoAPIKey
	errNoModel       = core.ErrNoModel
	errNoProvider    = core.ErrNoProvider
	errEmptyOCR      = core.ErrEmptyOCR
	errTemplateDraft = core.ErrTemplateDraft
)

func defaultConfig() config                              { return core.DefaultConfig() }
func kindName(kind string) string                        { return core.KindName(kind) }
func kindBaseURL(kind string) string                     { return core.KindBaseURL(kind) }
func validateBaseURL(raw string) error                   { return core.ValidateBaseURL(raw) }
func allTemplates(ts []template) []template              { return core.AllTemplates(ts) }
func filterTemplates(ts []template, q string) []template { return core.FilterTemplates(ts, q) }

func filterFlows(fs []core.Flow, q string) []core.Flow {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return append([]core.Flow(nil), fs...)
	}
	var out []core.Flow
	for _, f := range fs {
		if strings.Contains(strings.ToLower(f.Name), q) ||
			strings.Contains(strings.ToLower(f.Description), q) ||
			strings.Contains(strings.ToLower(f.ID), q) ||
			strings.Contains(strings.ToLower(flowStepsSummary(f)), q) {
			out = append(out, f)
		}
	}
	return out
}

func imageFlows(fs []core.Flow) []core.Flow {
	var out []core.Flow
	for _, f := range fs {
		if f.Input == core.MediaImage || f.Input == core.MediaAny {
			out = append(out, f)
		}
	}
	return out
}

func flowTopologyBadge(f core.Flow) string {
	hasParallel := false
	for _, st := range f.Stages {
		if len(st.Steps) > 1 {
			hasParallel = true
			break
		}
	}
	switch {
	case len(f.Stages) > 1 && hasParallel:
		return "串+并"
	case len(f.Stages) > 1:
		return "串联"
	case hasParallel:
		return "并联"
	default:
		return "单步"
	}
}

func blockShortTitle(kind string) string {
	switch kind {
	case "ocr":
		return locales.BlockShortOCR()
	case "translate":
		return locales.BlockShortTranslate()
	case "rewrite":
		return locales.BlockShortRewrite()
	case "prompt":
		return locales.BlockShortPrompt()
	case "transform":
		return locales.BlockShortTransform()
	case "http":
		return locales.BlockShortHTTP()
	case "command":
		return locales.BlockShortCommand()
	case "speak":
		return locales.BuiltinBlockSpeakTitle()
	default:
		return kind
	}
}

func flowHasElevated(f core.Flow) bool {
	for _, st := range f.Stages {
		for _, step := range st.Steps {
			if step.Block == "http" || step.Block == "command" {
				return true
			}
		}
	}
	return false
}

func flowStepsSummary(f core.Flow) string {
	stages := make([]string, 0, len(f.Stages))
	for _, st := range f.Stages {
		parts := make([]string, 0, len(st.Steps))
		for _, step := range st.Steps {
			name := strings.TrimSpace(step.Name)
			if name == "" {
				name = blockShortTitle(step.Block)
			}
			parts = append(parts, name)
		}
		if len(parts) > 0 {
			stages = append(stages, strings.Join(parts, " / "))
		}
	}
	return strings.Join(stages, " → ")
}

func flowHasLeadingOCR(f core.Flow) bool {
	return len(f.Stages) > 0 && len(f.Stages[0].Steps) == 1 && f.Stages[0].Steps[0].Block == "ocr"
}

func replaceStepRef(v any, re *regexp.Regexp) any {
	switch x := v.(type) {
	case string:
		return re.ReplaceAllString(x, "{{input}}")
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = replaceStepRef(val, re)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = replaceStepRef(val, re)
		}
		return out
	case []string:
		out := make([]string, len(x))
		for i, val := range x {
			out[i] = re.ReplaceAllString(val, "{{input}}")
		}
		return out
	default:
		return v
	}
}

// flowAfterLeadingOCR returns a text-input continuation of f that skips a
// leading single-step OCR stage so edited OCR text or Settings text dry-runs
// can execute the downstream stages directly.
func flowAfterLeadingOCR(f core.Flow) (core.Flow, bool) {
	if !flowHasLeadingOCR(f) || len(f.Stages) < 2 {
		return core.Flow{}, false
	}
	ocrStepID := f.Stages[0].Steps[0].ID
	re := regexp.MustCompile(`\{\{\s*steps\.` + regexp.QuoteMeta(ocrStepID) + `\s*\}\}`)
	out := f
	out.Input = core.MediaText
	out.Builtin = false
	out.Stages = make([]core.FlowStage, len(f.Stages)-1)
	for i, st := range f.Stages[1:] {
		ns := core.FlowStage{ID: st.ID, Steps: make([]core.FlowStep, len(st.Steps))}
		if st.When != nil {
			w := *st.When
			ns.When = &w
		}
		for j, step := range st.Steps {
			nstep := step
			if step.When != nil {
				w := *step.When
				nstep.When = &w
			}
			if step.Config != nil {
				nstep.Config, _ = replaceStepRef(step.Config, re).(map[string]any)
			}
			ns.Steps[j] = nstep
		}
		out.Stages[i] = ns
	}
	return out, true
}

func flowNameByID(fs []core.Flow, id string) string {
	for _, f := range fs {
		if f.ID == id {
			return f.Name
		}
	}
	return ""
}

func flowByID(fs []core.Flow, id string) (core.Flow, bool) {
	for _, f := range fs {
		if f.ID == id {
			return f, true
		}
	}
	return core.Flow{}, false
}

func flowsEqual(a, b []core.Flow) bool { return reflect.DeepEqual(a, b) }
