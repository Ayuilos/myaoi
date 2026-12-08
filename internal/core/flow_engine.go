package core

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// FlowEngine executes stage-branch pipelines. Stages are serial; the steps
// inside one stage are concurrent, with deterministic result ordering.
type FlowEngine struct {
	store    *Store
	engine   *engine
	registry *BlockRegistry
}

func newFlowEngine(store *Store, engine *engine, registry *BlockRegistry) *FlowEngine {
	return &FlowEngine{store: store, engine: engine, registry: registry}
}

type flowEventEmitter struct {
	mu sync.Mutex
	fn func(FlowEvent)
}

func (e *flowEventEmitter) emit(ev FlowEvent) {
	if e == nil || e.fn == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fn(ev)
}

func inputMediaKind(text string, image []byte) MediaKind {
	if len(image) > 0 {
		if strings.TrimSpace(text) == "" {
			return MediaImage
		}
		return MediaAny
	}
	return MediaText
}

func textLen(text string) int { return utf8.RuneCountInString(text) }

func conditionMatches(cond *Condition, kind MediaKind, text string, image []byte, source SourceContext) bool {
	if cond == nil {
		return true
	}
	if cond.InputKind != "" && cond.InputKind != kind {
		return false
	}
	if cond.AppID != "" && !strings.EqualFold(cond.AppID, source.AppID) {
		return false
	}
	if cond.AppName != "" && !strings.EqualFold(cond.AppName, source.AppName) {
		return false
	}
	n := textLen(text)
	if cond.MinLen > 0 && n < cond.MinLen {
		return false
	}
	if cond.MaxLen > 0 && n > cond.MaxLen {
		return false
	}
	if cond.Matches != "" {
		re, err := regexp.Compile(cond.Matches)
		if err != nil || !re.MatchString(text) {
			return false
		}
	}
	if cond.NotMatches != "" {
		re, err := regexp.Compile(cond.NotMatches)
		if err != nil || re.MatchString(text) {
			return false
		}
	}
	if cond.NonEmpty {
		// At an image input stage the image itself is non-empty input; once the
		// pipeline has become text, the condition applies to that text.
		if kind == MediaImage {
			if len(image) == 0 {
				return false
			}
		} else if strings.TrimSpace(text) == "" {
			return false
		}
	}
	return true
}

func stepDisplayName(step FlowStep) string {
	if step.Name != "" {
		return step.Name
	}
	return step.ID
}

func skippedStepResult(stageIndex int, step FlowStep, providerID string) StepResult {
	return StepResult{StageIndex: stageIndex, StepID: step.ID, StepName: stepDisplayName(step), Block: step.Block, ProviderID: providerID, Skipped: true}
}

func copyStepOutputs(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func flowStepProvider(cfg Config, step FlowStep) (Provider, bool) {
	if step.Block == "transform" || step.Block == "http" || step.Block == "command" {
		return Provider{}, false
	}
	if step.Provider != "" {
		return cfg.ProviderExact(step.Provider)
	}
	if step.Block == "ocr" {
		return cfg.SceneProvider("ocr")
	}
	return cfg.SceneProvider("text")
}

func (fe *FlowEngine) blockInput(input FlowInput, currentText string, target string, defaultOCREngine string, outputs map[string]string, step FlowStep, prov Provider, hasProv bool, streaming bool, emitter *flowEventEmitter, stageIndex int) BlockInput {
	var emitDelta func(string)
	if streaming {
		emitDelta = func(delta string) {
			emitter.emit(FlowEvent{Kind: EventStepDelta, StageIndex: stageIndex, StepID: step.ID, StepName: stepDisplayName(step), Block: step.Block, Delta: delta})
		}
	}
	return BlockInput{
		Text:               currentText,
		Image:              input.Image,
		InputText:          input.Text,
		TargetLang:         target,
		RewriteStyle:       input.RewriteStyle,
		RewriteInstruction: input.RewriteInstruction,
		DefaultOCREngine:   defaultOCREngine,
		Source:           input.Source,
		StepOutputs:      copyStepOutputs(outputs),
		Params:           copyStepConfig(step.Config),
		EmitDelta:        emitDelta,
		RunLLM: func(ctx context.Context, system, user string, image []byte, onDelta func(string)) (RunResult, error) {
			if !hasProv {
				return RunResult{Label: "流水线 · " + stepDisplayName(step), ProviderID: prov.ID}, ErrNoProvider
			}
			return fe.engine.runWithProvider(ctx, prov, "", system, user, image, "流水线 · "+stepDisplayName(step), onDelta)
		},
		SystemOCR:  fe.engine.systemOCR,
		HTTPClient: fe.engine.client,
	}
}

// run validates and executes f. It is package-internal; Core.RunFlow always
// passes allowElevated=false, while Core.RunFlowAdmin passes true and still
// requires the user's explicit opt-in config switches.
func (fe *FlowEngine) run(ctx context.Context, f Flow, input FlowInput, allowElevated bool, onEvent func(FlowEvent)) (result FlowResult, err error) {
	start := time.Now()
	emitter := &flowEventEmitter{fn: onEvent}
	emitDone := false
	defer func() {
		result.Elapsed = time.Since(start)
		if emitDone {
			emitter.emit(FlowEvent{Kind: EventFlowDone, Elapsed: result.Elapsed, Err: err})
		}
	}()

	f = copyFlow(f)
	if f.Input == "" {
		f.Input = MediaText
	}
	cfg := fe.store.Snapshot().Config
	if err := validateFlowWithTargets(fe.registry, f, allowElevated, cfg.ValidTargetLang); err != nil {
		return result, err
	}
	needsExt, needsSys := FlowTrustNeeds(fe.registry, f)
	if needsExt && (!allowElevated || !cfg.AllowExternalBlocks) {
		return result, errors.New("外部 HTTP 模块未开启，请在「设置 › 高级 › Danger Zone」中手动启用")
	}
	if needsSys && (!allowElevated || !cfg.AllowSystemBlocks) {
		return result, errors.New("本机命令模块未开启，请在「设置 › 高级 › Danger Zone」中手动启用")
	}
	if f.Input == MediaImage && len(input.Image) == 0 {
		return result, errors.New("图像流水线需要截图输入")
	}
	target := targetOrDefault(cfg.TargetLang, input.TargetLang)
	if !cfg.ValidTargetLang(target) {
		return result, errInvalidTargetLang
	}

	result.FlowID, result.FlowName = f.ID, f.Name
	emitDone = true
	currentText := input.Text
	currentKind := inputMediaKind(input.Text, input.Image)
	finalText := input.Text
	stepOutputs := map[string]string{}

	finish := func(runErr error) (FlowResult, error) {
		err = runErr
		return result, runErr
	}

	for stageIndex, stage := range f.Stages {
		if err := ctx.Err(); err != nil {
			return finish(err)
		}
		stepProvs := make([]Provider, len(stage.Steps))
		stepHasProv := make([]bool, len(stage.Steps))
		for i, step := range stage.Steps {
			stepProvs[i], stepHasProv[i] = flowStepProvider(cfg, step)
		}
		if !conditionMatches(stage.When, currentKind, currentText, input.Image, input.Source) {
			for i, step := range stage.Steps {
				res := skippedStepResult(stageIndex, step, stepProvs[i].ID)
				result.Steps = append(result.Steps, res)
				emitter.emit(FlowEvent{Kind: EventStepSkip, StageIndex: stageIndex, StepID: step.ID, StepName: stepDisplayName(step), Block: step.Block})
			}
			continue
		}

		emitter.emit(FlowEvent{Kind: EventStageStart, StageIndex: stageIndex})
		results := make([]StepResult, len(stage.Steps))
		var wg sync.WaitGroup
		for i, step := range stage.Steps {
			i, step := i, step
			if !conditionMatches(step.When, currentKind, currentText, input.Image, input.Source) {
				results[i] = skippedStepResult(stageIndex, step, stepProvs[i].ID)
				emitter.emit(FlowEvent{Kind: EventStepSkip, StageIndex: stageIndex, StepID: step.ID, StepName: stepDisplayName(step), Block: step.Block})
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				res := StepResult{StageIndex: stageIndex, StepID: step.ID, StepName: stepDisplayName(step), Block: step.Block, ProviderID: stepProvs[i].ID}
				if step.Provider != "" && !stepHasProv[i] {
					res.Err = errors.New("步骤指定的服务商不存在")
					results[i] = res
					emitter.emit(FlowEvent{Kind: EventStepError, StageIndex: stageIndex, StepID: step.ID, StepName: res.StepName, Block: step.Block, Err: res.Err})
					return
				}
				handler, spec, ok := fe.registry.handler(step.Block)
				if !ok {
					res.Err = fmt.Errorf("模块 %q 未注册", step.Block)
				} else if handler == nil {
					res.Err = fmt.Errorf("模块 %q 在 Milestone A1 尚不可执行", step.Block)
				} else {
					emitter.emit(FlowEvent{Kind: EventStepStart, StageIndex: stageIndex, StepID: step.ID, StepName: res.StepName, Block: step.Block})
					stepStart := time.Now()
					in := fe.blockInput(input, currentText, target, cfg.OCREngine, stepOutputs, step, stepProvs[i], stepHasProv[i], spec.Streaming, emitter, stageIndex)
					output, runErr := handler(ctx, in)
					res.Elapsed = time.Since(stepStart)
					res.Output = output
					res.Err = runErr
				}
				results[i] = res
				if res.Err != nil {
					emitter.emit(FlowEvent{Kind: EventStepError, StageIndex: stageIndex, StepID: step.ID, StepName: res.StepName, Block: step.Block, Elapsed: res.Elapsed, Err: res.Err})
				} else {
					emitter.emit(FlowEvent{Kind: EventStepDone, StageIndex: stageIndex, StepID: step.ID, StepName: res.StepName, Block: step.Block, Output: res.Output, Elapsed: res.Elapsed})
				}
			}()
		}
		wg.Wait()
		result.Steps = append(result.Steps, results...)

		if err := ctx.Err(); err != nil {
			return finish(err)
		}
		runnable := 0
		successful := 0
		mainOutput := ""
		var firstErr error
		for i, res := range results {
			if res.Skipped {
				continue
			}
			runnable++
			if res.Err == nil {
				successful++
				if successful == 1 {
					mainOutput = res.Output
				}
				stepOutputs[stage.Steps[i].ID] = res.Output
			} else if firstErr == nil {
				firstErr = res.Err
			}
		}
		if runnable == 0 {
			// A wholly gated stage is a no-op rather than a failure.
			continue
		}
		result.Branches = copyStepResults(results)
		if successful == 0 {
			if firstErr == nil {
				firstErr = errors.New("阶段内所有分支均未执行")
			}
			return finish(fmt.Errorf("流水线第 %d 阶段全部失败：%w", stageIndex+1, firstErr))
		}
		currentText = mainOutput
		currentKind = MediaText
		finalText = mainOutput
	}
	result.FinalText = finalText
	return finish(nil)
}
