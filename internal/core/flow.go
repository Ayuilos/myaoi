package core

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// TrustLevel is the capability boundary of a block. Workspace-facing flow
// authoring accepts TrustSafe blocks only.
type TrustLevel string

const (
	TrustSafe     TrustLevel = "safe"
	TrustExternal TrustLevel = "external"
	TrustSystem   TrustLevel = "system"
)

// MediaKind is the kind of data a flow or block accepts or produces.
type MediaKind string

const (
	MediaText  MediaKind = "text"
	MediaImage MediaKind = "image"
	MediaAny   MediaKind = "any"
)

// FlowTrigger is the future app-aware automatic trigger of a flow.
type FlowTrigger struct {
	AppIDs   []string `json:"appIDs,omitempty"`
	AppNames []string `json:"appNames,omitempty"`
}

// Condition is a deterministic local gate evaluated before a stage or step.
type Condition struct {
	InputKind  MediaKind `json:"inputKind,omitempty"`
	AppID      string    `json:"appID,omitempty"`
	AppName    string    `json:"appName,omitempty"`
	MinLen     int       `json:"minLen,omitempty"`
	MaxLen     int       `json:"maxLen,omitempty"`
	Matches    string    `json:"matches,omitempty"`
	NotMatches string    `json:"notMatches,omitempty"`
	NonEmpty   bool      `json:"nonEmpty,omitempty"`
}

// FlowStep is one block invocation inside a stage.
type FlowStep struct {
	ID       string         `json:"id"`
	Name     string         `json:"name,omitempty"`
	Block    string         `json:"block"`
	Provider string         `json:"provider,omitempty"`
	When     *Condition     `json:"when,omitempty"`
	Config   map[string]any `json:"config,omitempty"`
}

// FlowStage is a serial pipeline stage. Its steps run concurrently.
type FlowStage struct {
	ID    string     `json:"id,omitempty"`
	When  *Condition `json:"when,omitempty"`
	Steps []FlowStep `json:"steps"`
}

// Flow is a stage-branch pipeline. Builtin is trust metadata and is never
// accepted from JSON.
type Flow struct {
	ID                   string       `json:"id"`
	Name                 string       `json:"name"`
	Description          string       `json:"description"`
	Input                MediaKind    `json:"input"`
	Stages               []FlowStage  `json:"stages"`
	Trigger              *FlowTrigger `json:"trigger,omitempty"`
	Enabled              bool         `json:"enabled"`
	AllowExternalTrigger bool         `json:"allowExternalTrigger,omitempty"`
	Builtin              bool         `json:"-"`
}

// FlowInput is the runtime input of one flow execution.
type FlowInput struct {
	Text               string
	Image              []byte
	TargetLang         string
	RewriteStyle       *int
	RewriteInstruction string
	Source             SourceContext
}

// FlowRequest selects a saved/builtin flow or carries an unsaved inline draft.
type FlowRequest struct {
	FlowID string
	Inline *Flow
	Input  FlowInput
}

// FlowEventKind is the kind of execution progress event.
type FlowEventKind string

const (
	EventStageStart FlowEventKind = "stage_start"
	EventStepStart  FlowEventKind = "step_start"
	EventStepDelta  FlowEventKind = "step_delta"
	EventStepDone   FlowEventKind = "step_done"
	EventStepSkip   FlowEventKind = "step_skip"
	EventStepError  FlowEventKind = "step_error"
	EventFlowDone   FlowEventKind = "flow_done"
)

// FlowEvent is one serialized progress callback of a flow execution.
type FlowEvent struct {
	Kind             FlowEventKind
	StageIndex       int
	StepID           string
	StepName         string
	Block            string
	Delta            string
	Output           string
	Elapsed          time.Duration
	MaskedCount      int
	MaskedItems      []PrivacyMaskItem `json:"-"`
	MaskedInput      string            `json:"-"`
	SentImageToAI    bool              `json:"-"`
	Codes            []Barcode         `json:"codes,omitempty"`
	QRShortCircuited bool              `json:"qrShortCircuited,omitempty"`
	Err              error
}

// StepResult is the deterministic result record of one step.
type StepResult struct {
	StageIndex       int
	StepID           string
	StepName         string
	Block            string
	ProviderID       string
	Output           string
	Skipped          bool
	Elapsed          time.Duration
	MaskedCount      int
	MaskedItems      []PrivacyMaskItem `json:"-"`
	MaskedInput      string            `json:"-"`
	SentImageToAI    bool              `json:"-"`
	Codes            []Barcode         `json:"codes,omitempty"`
	QRShortCircuited bool              `json:"qrShortCircuited,omitempty"`
	Err              error
}

// FlowResult is the complete deterministic execution trace of a flow.
type FlowResult struct {
	FlowID           string
	FlowName         string
	FinalText        string
	Branches         []StepResult
	Steps            []StepResult
	Elapsed          time.Duration
	MaskedCount      int
	MaskedItems      []PrivacyMaskItem `json:"-"`
	MaskedInput      string            `json:"-"`
	SentImageToAI    bool              `json:"-"`
	Codes            []Barcode         `json:"codes,omitempty"`
	QRShortCircuited bool              `json:"qrShortCircuited,omitempty"`
}

// TemplateToFlow maps a legacy single-step template onto the unified flow
// model. Templates whose prompt has no {{text}} keep their old system+user
// shape by putting the instructions in the prompt block's system parameter.
func TemplateToFlow(t Template) Flow {
	cfg := map[string]any{"prompt": t.Prompt}
	if !strings.Contains(t.Prompt, "{{text}}") {
		cfg["system"] = t.Prompt
		cfg["prompt"] = "{{prev}}"
	}
	return Flow{
		ID:          t.ID,
		Name:        t.Name,
		Description: t.Description,
		Input:       MediaText,
		Enabled:     true,
		Builtin:     t.Builtin,
		Stages: []FlowStage{{ID: "main", Steps: []FlowStep{{
			ID:       "prompt",
			Name:     t.Name,
			Block:    "prompt",
			Provider: t.Provider,
			Config:   cfg,
		}}}},
	}
}

var (
	stepIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	anyRefPattern = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}`)
)

var errBuiltinFlow = errors.New("内置流水线不能修改或删除")

func validMediaKind(kind MediaKind) bool {
	return kind == MediaText || kind == MediaImage || kind == MediaAny
}

func validateCondition(c *Condition, where string) error {
	if c == nil {
		return nil
	}
	if c.InputKind != "" && !validMediaKind(c.InputKind) {
		return fmt.Errorf("%s 的 inputKind 无效", where)
	}
	if c.MinLen < 0 || c.MaxLen < 0 {
		return fmt.Errorf("%s 的长度条件不能为负数", where)
	}
	if c.MinLen > 0 && c.MaxLen > 0 && c.MinLen > c.MaxLen {
		return fmt.Errorf("%s 的 minLen 不能大于 maxLen", where)
	}
	for _, x := range []struct{ name, pattern string }{
		{"matches", c.Matches}, {"notMatches", c.NotMatches},
	} {
		if x.pattern != "" {
			if _, err := regexp.Compile(x.pattern); err != nil {
				return fmt.Errorf("%s 的 %s 正则无效：%w", where, x.name, err)
			}
		}
	}
	return nil
}

func walkStrings(v any, fn func(string)) {
	switch x := v.(type) {
	case string:
		fn(x)
	case map[string]any:
		for _, value := range x {
			walkStrings(value, fn)
		}
	case []any:
		for _, value := range x {
			walkStrings(value, fn)
		}
	case []string:
		for _, value := range x {
			fn(value)
		}
	}
}

// validateStepReferences enforces the acyclic stage-branch data-flow rule:
// a step may reference only step IDs defined in strictly earlier stages.
func validateStepReferences(f Flow) error {
	stageOf := map[string]int{}
	for si, stage := range f.Stages {
		for _, step := range stage.Steps {
			stageOf[step.ID] = si
		}
	}
	for si, stage := range f.Stages {
		for _, step := range stage.Steps {
			var validationErr error
			walkStrings(step.Config, func(text string) {
				if validationErr != nil {
					return
				}
				for _, m := range anyRefPattern.FindAllStringSubmatch(text, -1) {
					key := m[1]
					if key != "steps" && !strings.HasPrefix(key, "steps.") {
						continue
					}
					refID := strings.TrimPrefix(key, "steps.")
					if refID == key || refID == "" || !stepIDPattern.MatchString(refID) {
						validationErr = fmt.Errorf("步骤 %q 的 steps 引用格式无效", step.ID)
						return
					}
					refStage, ok := stageOf[refID]
					if !ok {
						validationErr = fmt.Errorf("步骤 %q 引用了不存在的步骤 %q", step.ID, refID)
						return
					}
					if refStage >= si {
						validationErr = fmt.Errorf("步骤 %q 只能引用前序阶段的步骤 %q", step.ID, refID)
						return
					}
				}
			})
			if validationErr != nil {
				return validationErr
			}
		}
	}
	return nil
}

// ValidateFlow statically validates f against reg. When allowElevated is
// false every block must be TrustSafe; Workspace-facing authoring always
// passes false.
func ValidateFlow(reg *BlockRegistry, f Flow, allowElevated bool) error {
	return validateFlowWithTargets(reg, f, allowElevated, ValidTargetLang)
}

func validateFlowWithTargets(reg *BlockRegistry, f Flow, allowElevated bool, validTarget func(string) bool) error {
	if reg == nil {
		reg = DefaultBlockRegistry()
	}
	if strings.TrimSpace(f.Name) == "" {
		return errors.New("流水线名称不能为空")
	}
	if !validMediaKind(f.Input) {
		return errors.New("流水线输入类型必须是 text、image 或 any")
	}
	if len(f.Stages) == 0 {
		return errors.New("流水线至少需要一个阶段")
	}
	seenSteps := map[string]bool{}
	for si, stage := range f.Stages {
		if err := validateCondition(stage.When, fmt.Sprintf("阶段 %d", si+1)); err != nil {
			return err
		}
		if len(stage.Steps) == 0 {
			return fmt.Errorf("阶段 %d 至少需要一个步骤", si+1)
		}
		for _, step := range stage.Steps {
			if step.ID == "" || !stepIDPattern.MatchString(step.ID) {
				return fmt.Errorf("步骤 ID %q 不能为空且只能包含字母、数字、下划线和连字符", step.ID)
			}
			if seenSteps[step.ID] {
				return fmt.Errorf("步骤 ID %q 重复", step.ID)
			}
			seenSteps[step.ID] = true
			if err := validateCondition(step.When, "步骤 "+step.ID); err != nil {
				return err
			}
			spec, ok := reg.Spec(step.Block)
			if !ok {
				return fmt.Errorf("步骤 %q 使用了未注册的模块 %q", step.ID, step.Block)
			}
			if !allowElevated && spec.Trust != TrustSafe {
				return fmt.Errorf("模块 %q 的信任级别 %s 不允许在 Workspace 中使用", step.Block, spec.Trust)
			}
			if spec.Input == MediaImage && f.Input != MediaImage && f.Input != MediaAny {
				return fmt.Errorf("模块 %q 需要图像输入，不能用于纯文本流水线", step.Block)
			}
			if step.Block == "translate" && validTarget != nil {
				if target := stringParam(step.Config, "target_lang"); target != "" && !validTarget(target) {
					return fmt.Errorf("步骤 %q 参数无效：%w", step.ID, errInvalidTargetLang)
				}
			} else if err := reg.ValidateConfig(step.Block, step.Config); err != nil {
				return fmt.Errorf("步骤 %q 参数无效：%w", step.ID, err)
			}
		}
	}
	return validateStepReferences(f)
}

func copyJSONValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, value := range x {
			out[k] = copyJSONValue(value)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, value := range x {
			out[i] = copyJSONValue(value)
		}
		return out
	case []string:
		return append([]string(nil), x...)
	default:
		return v
	}
}

func copyStepConfig(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = copyJSONValue(v)
	}
	return out
}

func copyCondition(in *Condition) *Condition {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}

func copyFlow(f Flow) Flow {
	out := f
	if f.Trigger != nil {
		trigger := *f.Trigger
		trigger.AppIDs = append([]string(nil), f.Trigger.AppIDs...)
		trigger.AppNames = append([]string(nil), f.Trigger.AppNames...)
		out.Trigger = &trigger
	}
	out.Stages = make([]FlowStage, len(f.Stages))
	for i, stage := range f.Stages {
		out.Stages[i] = FlowStage{ID: stage.ID, When: copyCondition(stage.When), Steps: make([]FlowStep, len(stage.Steps))}
		for j, step := range stage.Steps {
			out.Stages[i].Steps[j] = FlowStep{
				ID: step.ID, Name: step.Name, Block: step.Block, Provider: step.Provider,
				When: copyCondition(step.When), Config: copyStepConfig(step.Config),
			}
		}
	}
	return out
}

func copyFlows(in []Flow) []Flow {
	if in == nil {
		return nil
	}
	out := make([]Flow, len(in))
	for i, f := range in {
		out[i] = copyFlow(f)
	}
	return out
}

func copyBarcodes(in []Barcode) []Barcode {
	if in == nil {
		return nil
	}
	return append([]Barcode(nil), in...)
}

func copyStepResults(in []StepResult) []StepResult {
	if in == nil {
		return nil
	}
	out := make([]StepResult, len(in))
	for i, r := range in {
		out[i] = r
		out[i].Codes = copyBarcodes(r.Codes)
		if len(r.MaskedItems) > 0 {
			out[i].MaskedItems = append([]PrivacyMaskItem(nil), r.MaskedItems...)
		}
	}
	return out
}
