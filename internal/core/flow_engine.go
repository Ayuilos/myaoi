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

// StageError reports that every runnable branch of a pipeline stage failed.
type StageError struct {
	Stage int
	Err   error
}

func (e *StageError) Error() string {
	return fmt.Sprintf("流水线第 %d 阶段全部失败：%v", e.Stage, e.Err)
}

func (e *StageError) Unwrap() error { return e.Err }

var (
	ErrNoBranchesRun        = errors.New("阶段内所有分支均未执行")
	ErrFlowNeedsImage       = errors.New("图像流水线需要截图输入")
	ErrStepProviderNotFound = errors.New("步骤指定的服务商不存在")
)

// FlowEngine executes stage-branch pipelines. Stages are serial; the steps
// inside one stage are concurrent, with deterministic result ordering.
type FlowEngine struct {
	store    *Store
	engine   *engine
	registry *BlockRegistry
	history  *historyStore
}

func newFlowEngine(store *Store, engine *engine, registry *BlockRegistry, history *historyStore) *FlowEngine {
	return &FlowEngine{store: store, engine: engine, registry: registry, history: history}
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
	if step.Block == "speak" {
		eng := strings.ToLower(strings.TrimSpace(stringParam(step.Config, "engine")))
		if eng == TTSSystem || ((eng == "" || eng == "auto") && cfg.EffectiveTTSSettings().Engine == TTSSystem) {
			return Provider{}, false
		}
		if step.Provider != "" {
			p, ok := cfg.ProviderExact(step.Provider)
			if !ok {
				return Provider{}, false
			}
			if p.ID == cfg.TTSProvider && strings.TrimSpace(cfg.TTSModel) != "" {
				p.Model = strings.TrimSpace(cfg.TTSModel)
			} else {
				p.Model = defaultAITTSModelForProvider(p)
			}
			return p, true
		}
		p, ok := cfg.SceneProvider("tts")
		if !ok {
			return Provider{}, false
		}
		if strings.TrimSpace(cfg.TTSModel) == "" {
			p.Model = defaultAITTSModelForProvider(p)
		}
		return p, true
	}
	if step.Provider != "" {
		return cfg.ProviderExact(step.Provider)
	}
	if step.Block == "ocr" {
		return cfg.SceneProvider("ocr")
	}
	return cfg.SceneProvider("text")
}

func (fe *FlowEngine) blockInput(input FlowInput, currentText string, target string, defaultOCREngine string, outputs map[string]string, step FlowStep, prov Provider, hasProv bool, streaming bool, emitter *flowEventEmitter, stageIndex int, recordPrompt func(string), recordRunMeta func(RunResult), recordBarcodes func([]Barcode, bool)) BlockInput {
	var emitDelta func(string)
	if streaming {
		emitDelta = func(delta string) {
			emitter.emit(FlowEvent{Kind: EventStepDelta, StageIndex: stageIndex, StepID: step.ID, StepName: stepDisplayName(step), Block: step.Block, Delta: delta})
		}
	}
	return BlockInput{
		StepID:             step.ID,
		Text:               currentText,
		Image:              input.Image,
		InputText:          input.Text,
		TargetLang:         target,
		RewriteStyle:       input.RewriteStyle,
		RewriteInstruction: input.RewriteInstruction,
		DefaultOCREngine:   defaultOCREngine,
		ProviderID:         step.Provider,
		Source:             input.Source,
		StepOutputs:        copyStepOutputs(outputs),
		Params:             copyStepConfig(step.Config),
		EmitDelta:          emitDelta,
		RecordPrompt:       recordPrompt,
		RunLLM: func(ctx context.Context, system, user string, image []byte, onDelta func(string)) (RunResult, error) {
			if !hasProv {
				return RunResult{Label: "流水线 · " + stepDisplayName(step), ProviderID: prov.ID}, ErrNoProvider
			}
			res, err := fe.engine.runWithProvider(ctx, prov, "", system, user, image, "流水线 · "+stepDisplayName(step), onDelta)
			if recordRunMeta != nil {
				recordRunMeta(res)
			}
			return res, err
		},
		RunOCR: func(ctx context.Context, customPrompt string, image []byte, onDelta func(string)) (RunResult, error) {
			if !hasProv {
				return RunResult{Label: "流水线 · " + stepDisplayName(step), ProviderID: prov.ID}, ErrNoProvider
			}
			override := OCRProtocolAuto
			if stepProto := stringParam(step.Config, "protocol"); stepProto != "" && ValidOCRProtocol(stepProto) {
				override = NormalizeOCRProtocol(stepProto)
			} else if cfg := fe.store.Snapshot().Config; prov.ID != "" && prov.ID == cfg.OCRProvider {
				override = NormalizeOCRProtocol(cfg.OCRProtocol)
			}
			res, err := fe.engine.recognizeImage(ctx, prov, "", override, customPrompt, image, "流水线 · "+stepDisplayName(step), recordPrompt, onDelta)
			if recordRunMeta != nil {
				recordRunMeta(res)
			}
			return res, err
		},
		RecognizeRich: func(ctx context.Context, mode, customPrompt string, image []byte) (OCRResult, bool, error) {
			override := OCRProtocolAuto
			if stepProto := stringParam(step.Config, "protocol"); stepProto != "" && ValidOCRProtocol(stepProto) {
				override = NormalizeOCRProtocol(stepProto)
			}
			res, usedSystem, recPrompt, err := fe.engine.recognizeRichWithProvider(ctx, image, mode, customPrompt, override, prov, hasProv)
			if recordPrompt != nil && recPrompt != "" {
				recordPrompt(recPrompt)
			}
			if recordBarcodes != nil && len(res.Codes) > 0 {
				recordBarcodes(res.Codes, false)
			}
			if recordRunMeta != nil {
				recordRunMeta(RunResult{ProviderID: res.ProviderID, Elapsed: res.Elapsed, SentImageToAI: res.SentImageToAI})
			}
			return res, usedSystem, err
		},
		RecordBarcodes: recordBarcodes,
		SystemOCR:      fe.engine.systemOCR,
		Speak:          fe.engine.speak,
		HTTPClient:     fe.engine.client,
	}
}

// run validates and executes f. It is package-internal; Core.RunFlow always
// passes allowElevated=false, while Core.RunFlowAdmin passes true and still
// requires the user's explicit opt-in config switches.
func (fe *FlowEngine) run(ctx context.Context, f Flow, input FlowInput, allowElevated bool, onEvent func(FlowEvent)) (result FlowResult, err error) {
	start := time.Now()
	emitter := &flowEventEmitter{fn: onEvent}
	emitDone := false
	var (
		histCfg    Config
		histTarget string
		histSteps  []HistoryStep
		histOCRIn  string
	)
	defer func() {
		result.Elapsed = time.Since(start)
		if emitDone {
			emitter.emit(FlowEvent{
				Kind:             EventFlowDone,
				Elapsed:          result.Elapsed,
				MaskedCount:      result.MaskedCount,
				MaskedItems:      result.MaskedItems,
				MaskedInput:      result.MaskedInput,
				SentImageToAI:    result.SentImageToAI,
				Codes:            copyBarcodes(result.Codes),
				QRShortCircuited: result.QRShortCircuited,
				Err:              err,
			})
			if fe.history != nil && !histCfg.HistoryPaused {
				fe.recordFlowHistory(histCfg, f, input, histTarget, histOCRIn, histSteps, result, err)
			}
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
		return result, ErrHTTPBlockDisabled
	}
	if needsSys && (!allowElevated || !cfg.AllowSystemBlocks) {
		return result, ErrCommandBlockDisabled
	}
	if f.Input == MediaImage && len(input.Image) == 0 {
		return result, ErrFlowNeedsImage
	}
	target := targetOrDefault(cfg.TargetLang, input.TargetLang)
	if !cfg.ValidTargetLang(target) {
		return result, errInvalidTargetLang
	}

	result.FlowID, result.FlowName = f.ID, f.Name
	histCfg = cfg
	histTarget = target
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
				histSteps = append(histSteps, HistoryStep{
					StageIndex: stageIndex, StepID: step.ID, StepName: res.StepName, Block: step.Block,
					ProviderID: stepProvs[i].ID, ProviderName: stepProvs[i].Name, Model: stepProvs[i].Model,
					StartMs: time.Since(start).Milliseconds(), Status: "skipped",
				})
				emitter.emit(FlowEvent{Kind: EventStepSkip, StageIndex: stageIndex, StepID: step.ID, StepName: stepDisplayName(step), Block: step.Block})
			}
			continue
		}

		emitter.emit(FlowEvent{Kind: EventStageStart, StageIndex: stageIndex})
		results := make([]StepResult, len(stage.Steps))
		stageHist := make([]HistoryStep, len(stage.Steps))
		var wg sync.WaitGroup
		for i, step := range stage.Steps {
			i, step := i, step
			if !conditionMatches(step.When, currentKind, currentText, input.Image, input.Source) {
				results[i] = skippedStepResult(stageIndex, step, stepProvs[i].ID)
				stageHist[i] = HistoryStep{
					StageIndex: stageIndex, StepID: step.ID, StepName: results[i].StepName, Block: step.Block,
					ProviderID: stepProvs[i].ID, ProviderName: stepProvs[i].Name, Model: stepProvs[i].Model,
					StartMs: time.Since(start).Milliseconds(), Status: "skipped",
				}
				emitter.emit(FlowEvent{Kind: EventStepSkip, StageIndex: stageIndex, StepID: step.ID, StepName: stepDisplayName(step), Block: step.Block})
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				res := StepResult{StageIndex: stageIndex, StepID: step.ID, StepName: stepDisplayName(step), Block: step.Block, ProviderID: stepProvs[i].ID}
				hs := HistoryStep{
					StageIndex:   stageIndex,
					StepID:       step.ID,
					StepName:     res.StepName,
					Block:        step.Block,
					ProviderID:   stepProvs[i].ID,
					ProviderName: stepProvs[i].Name,
					Model:        stepProvs[i].Model,
					StartMs:      time.Since(start).Milliseconds(),
					InputText:    currentText,
				}
				if step.Provider != "" && !stepHasProv[i] {
					res.Err = ErrStepProviderNotFound
					hs.Status = "error"
					hs.ErrText = res.Err.Error()
					results[i] = res
					stageHist[i] = hs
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
					hs.StartMs = stepStart.Sub(start).Milliseconds()
					in := fe.blockInput(input, currentText, target, cfg.OCREngine, stepOutputs, step, stepProvs[i], stepHasProv[i], spec.Streaming, emitter, stageIndex, func(pr string) {
						hs.Prompt = pr
					}, func(rr RunResult) {
						if rr.SentImageToAI {
							res.SentImageToAI = true
							hs.SentImageToAI = true
						}
						if len(rr.MaskedItems) > 0 {
							res.MaskedItems = MergePrivacyMaskItems(res.MaskedItems, rr.MaskedItems)
							res.MaskedCount = len(res.MaskedItems)
							hs.MaskedCount = res.MaskedCount
						}
						if rr.MaskedInput != "" {
							res.MaskedInput = rr.MaskedInput
							hs.RedactedRequest = rr.MaskedInput
						}
					}, func(codes []Barcode, shortCircuit bool) {
						res.Codes = copyBarcodes(codes)
						res.QRShortCircuited = shortCircuit
					})
					output, runErr := handler(ctx, in)
					res.Elapsed = time.Since(stepStart)
					res.Output = output
					res.Err = runErr
				}
				hs.ElapsedMs = res.Elapsed.Milliseconds()
				hs.OutputText = res.Output
				if res.Err != nil {
					hs.Status = "error"
					hs.ErrText = res.Err.Error()
				} else {
					hs.Status = "ok"
				}
				if step.Block == "ocr" && strings.Contains(hs.Prompt, "system OCR") {
					hs.ProviderID = ""
					hs.ProviderName = systemOCRName()
					if res.QRShortCircuited {
						hs.Model = "local-barcode"
					} else {
						hs.Model = "system-ocr"
					}
				}
				if step.Block == "speak" && !stepHasProv[i] {
					hs.ProviderID = ""
					hs.ProviderName = "System TTS"
					hs.Model = "system-tts"
				}
				results[i] = res
				stageHist[i] = hs
				if res.Err != nil {
					emitter.emit(FlowEvent{Kind: EventStepError, StageIndex: stageIndex, StepID: step.ID, StepName: res.StepName, Block: step.Block, Elapsed: res.Elapsed, MaskedCount: res.MaskedCount, MaskedItems: res.MaskedItems, MaskedInput: res.MaskedInput, SentImageToAI: res.SentImageToAI, Codes: copyBarcodes(res.Codes), QRShortCircuited: res.QRShortCircuited, Err: res.Err})
				} else {
					emitter.emit(FlowEvent{Kind: EventStepDone, StageIndex: stageIndex, StepID: step.ID, StepName: res.StepName, Block: step.Block, Output: res.Output, Elapsed: res.Elapsed, MaskedCount: res.MaskedCount, MaskedItems: res.MaskedItems, MaskedInput: res.MaskedInput, SentImageToAI: res.SentImageToAI, Codes: copyBarcodes(res.Codes), QRShortCircuited: res.QRShortCircuited})
				}
			}()
		}
		wg.Wait()
		stageShortCircuit := false
		for _, r := range results {
			if r.SentImageToAI {
				result.SentImageToAI = true
			}
			if len(r.Codes) > 0 {
				result.Codes = append(result.Codes, copyBarcodes(r.Codes)...)
			}
			if r.QRShortCircuited {
				result.QRShortCircuited = true
				stageShortCircuit = true
			}
			if len(r.MaskedItems) > 0 {
				result.MaskedItems = MergePrivacyMaskItems(result.MaskedItems, r.MaskedItems)
				result.MaskedCount = len(result.MaskedItems)
			}
			if result.MaskedInput == "" && r.MaskedInput != "" {
				result.MaskedInput = r.MaskedInput
			}
		}
		result.Steps = append(result.Steps, results...)
		histSteps = append(histSteps, stageHist...)
		if histOCRIn == "" {
			for _, sh := range stageHist {
				if sh.Block == "ocr" && sh.Status == "ok" && strings.TrimSpace(sh.OutputText) != "" {
					histOCRIn = sh.OutputText
					break
				}
			}
		}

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
				firstErr = ErrNoBranchesRun
			}
			return finish(&StageError{Stage: stageIndex + 1, Err: firstErr})
		}
		currentText = mainOutput
		currentKind = MediaText
		finalText = mainOutput
		if stageShortCircuit {
			for remIdx := stageIndex + 1; remIdx < len(f.Stages); remIdx++ {
				for _, remStep := range f.Stages[remIdx].Steps {
					remProv, _ := flowStepProvider(cfg, remStep)
					sk := skippedStepResult(remIdx, remStep, remProv.ID)
					result.Steps = append(result.Steps, sk)
					histSteps = append(histSteps, HistoryStep{
						StageIndex: remIdx, StepID: remStep.ID, StepName: sk.StepName, Block: remStep.Block,
						ProviderID: remProv.ID, ProviderName: remProv.Name, Model: remProv.Model,
						StartMs: time.Since(start).Milliseconds(), Status: "skipped",
					})
					emitter.emit(FlowEvent{Kind: EventStepSkip, StageIndex: remIdx, StepID: remStep.ID, StepName: stepDisplayName(remStep), Block: remStep.Block})
				}
			}
			break
		}
	}
	result.FinalText = finalText
	return finish(nil)
}

func (fe *FlowEngine) recordFlowHistory(cfg Config, f Flow, input FlowInput, target, ocrIn string, steps []HistoryStep, result FlowResult, runErr error) {
	kind := HistoryKindFlow
	switch {
	case input.Source.Origin == OriginExternal:
		kind = HistoryKindExternal
	case f.ID == "builtin.translate":
		kind = HistoryKindTranslate
	case f.ID == "builtin.rewrite":
		kind = HistoryKindRewrite
	case f.Input == MediaImage || input.Source.Origin == OriginCapture:
		kind = HistoryKindOCR
	}

	status := HistoryStatusOK
	errText := ""
	if runErr != nil {
		errText = runErr.Error()
		if errors.Is(runErr, context.Canceled) {
			status = HistoryStatusCanceled
		} else {
			status = HistoryStatusError
		}
	} else {
		for _, st := range steps {
			if st.Status == "error" {
				status = HistoryStatusPartial
				break
			}
		}
	}

	var provID, provName, model string
	// Priority 1: last non-skipped text/vision LLM step (exclude pass-through
	// audio readout or local utility blocks so translate -> speak attributes the
	// translation model as the primary entry model).
	for i := len(steps) - 1; i >= 0; i-- {
		st := steps[i]
		if st.Status != "skipped" && st.Block != "speak" && st.Block != "transform" && st.Block != "http" && st.Block != "command" &&
			st.Model != "" && st.Model != "system-ocr" && st.Model != "system-tts" {
			provID, provName, model = st.ProviderID, st.ProviderName, st.Model
			break
		}
	}
	// Priority 2: standalone AI speak step when no LLM step ran.
	if model == "" {
		for i := len(steps) - 1; i >= 0; i-- {
			st := steps[i]
			if st.Status != "skipped" && st.Model != "" && st.Model != "system-ocr" && st.Model != "system-tts" {
				provID, provName, model = st.ProviderID, st.ProviderName, st.Model
				break
			}
		}
	}
	// Priority 3: offline system OCR / system TTS fallback.
	if model == "" {
		for i := len(steps) - 1; i >= 0; i-- {
			st := steps[i]
			if st.Status != "skipped" && st.Model != "" {
				provID, provName, model = st.ProviderID, st.ProviderName, st.Model
				break
			}
		}
	}

	if result.QRShortCircuited && model == "" {
		provName = systemOCRName()
		model = "local-barcode"
	}

	inText := input.Text
	if strings.TrimSpace(inText) == "" && ocrIn != "" {
		inText = ocrIn
	}
	title := strings.TrimSpace(f.Name)
	if title == "" {
		title = f.ID
	}
	if result.QRShortCircuited {
		title = "二维码识别"
	}

	var maskedKinds map[string]int
	if len(result.MaskedItems) > 0 {
		maskedKinds = map[string]int{}
		for _, it := range result.MaskedItems {
			maskedKinds[it.Kind]++
		}
	}
	histImg := input.Image
	if BarcodeContainsSensitiveSecret(result.Codes) {
		histImg = nil
	} else if cfg.HistorySaveScreenshots && len(histImg) > 0 && len(result.Codes) == 0 && fe.engine.detectBarcodes != nil {
		probeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if probed, perr := fe.engine.detectBarcodes(probeCtx, histImg); perr == nil && BarcodeContainsSensitiveSecret(probed) {
			histImg = nil
		}
		cancel()
	}
	fe.history.Append(HistoryEntry{
		Kind:          kind,
		Status:        status,
		Title:         title,
		FlowID:        f.ID,
		TargetLang:    target,
		Source:        input.Source,
		ProviderID:    provID,
		ProviderName:  provName,
		Model:         model,
		ElapsedMs:     result.Elapsed.Milliseconds(),
		InputText:     inText,
		OutputText:    result.FinalText,
		ErrText:       errText,
		MaskedCount:   result.MaskedCount,
		MaskedKinds:   maskedKinds,
		SentImageToAI: result.SentImageToAI,
		MaskedItems:   result.MaskedItems,
		Steps:         steps,
	}, histImg, cfg)
}
