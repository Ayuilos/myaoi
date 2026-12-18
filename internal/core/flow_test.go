package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func newFlowTestCore(t *testing.T, stream StreamFunc, ocrText string) *Core {
	t.Helper()
	secrets := newMemorySecrets()
	_ = secrets.Set("provider.openai", []byte("sk-test"))
	c, err := NewWithConfig(testCoreConfig(), Options{
		Secrets: secrets,
		Stream:  stream,
		SystemOCR: func(context.Context, []byte) (string, error) {
			return ocrText, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func validPromptFlow() Flow {
	return Flow{
		ID: "custom.valid", Name: "有效流水线", Description: "测试", Input: MediaText, Enabled: true,
		Stages: []FlowStage{{ID: "main", Steps: []FlowStep{{ID: "main", Block: "prompt", Config: map[string]any{"prompt": "{{prev}}"}}}}},
	}
}

func eventKinds(events []FlowEvent) []FlowEventKind {
	out := make([]FlowEventKind, len(events))
	for i, ev := range events {
		out[i] = ev.Kind
	}
	return out
}

func TestFlowSerialExecutionEventsAndOutputs(t *testing.T) {
	var users []string
	stream := func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
		users = append(users, req.User)
		onDelta("译文")
		onDelta("结果")
		return nil
	}
	c := newFlowTestCore(t, stream, "first hard\nwrapped")
	flow := Flow{
		ID: "custom.serial", Name: "串联", Input: MediaImage, Enabled: true,
		Stages: []FlowStage{
			{ID: "ocr", Steps: []FlowStep{{ID: "ocr", Block: "ocr", Config: map[string]any{"engine": "system"}}}},
			{ID: "clean", Steps: []FlowStep{{ID: "unwrap", Block: "transform", Config: map[string]any{"op": "unwrap_lines"}}}},
			{ID: "translate", Steps: []FlowStep{{ID: "translate", Block: "translate"}}},
		},
	}
	var events []FlowEvent
	result, err := c.RunFlow(context.Background(), FlowRequest{Inline: &flow, Input: FlowInput{Image: []byte{1, 2, 3}}}, func(ev FlowEvent) {
		events = append(events, ev)
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.FinalText != "译文结果" {
		t.Errorf("final %q", result.FinalText)
	}
	if len(users) != 1 || users[0] != "first hard wrapped" {
		t.Errorf("llm inputs %q", users)
	}
	if len(result.Steps) != 3 {
		t.Fatalf("steps %+v", result.Steps)
	}
	if result.Steps[0].Output != "first hard\nwrapped" || result.Steps[1].Output != "first hard wrapped" || result.Steps[2].Output != "译文结果" {
		t.Errorf("intermediate outputs %+v", result.Steps)
	}
	if result.Steps[0].Elapsed <= 0 || result.Steps[2].Elapsed <= 0 || result.Elapsed <= 0 {
		t.Errorf("elapsed not recorded: %+v, flow %v", result.Steps, result.Elapsed)
	}
	want := []FlowEventKind{
		EventStageStart, EventStepStart, EventStepDone,
		EventStageStart, EventStepStart, EventStepDone,
		EventStageStart, EventStepStart, EventStepDelta, EventStepDelta, EventStepDone,
		EventFlowDone,
	}
	if got := eventKinds(events); !slices.Equal(got, want) {
		t.Errorf("events %v, want %v", got, want)
	}
	if events[len(events)-2].Output != "译文结果" || events[len(events)-2].Elapsed <= 0 {
		t.Errorf("done event %+v", events[len(events)-2])
	}
}

func TestFlowParallelConcurrencyOrderingAndSerializedEvents(t *testing.T) {
	started := make(chan string, 2)
	release := make(chan struct{})
	stream := func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
		kind := "points"
		if strings.Contains(req.System, "professional translator") {
			kind = "translation"
		}
		started <- kind
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
		onDelta(kind + "-delta")
		return nil
	}
	c := newFlowTestCore(t, stream, "")
	flow := copyFlow(BuiltinFlows[2])
	if flow.ID != "builtin.parallel_summary" {
		t.Fatalf("unexpected builtin %q", flow.ID)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type outcome struct {
		result FlowResult
		err    error
	}
	done := make(chan outcome, 1)
	eventCalls := 0 // deliberately non-atomic: the race gate proves callbacks are serialized
	var events []FlowEvent
	go func() {
		result, err := c.RunFlow(ctx, FlowRequest{FlowID: flow.ID, Input: FlowInput{Text: "long text"}}, func(ev FlowEvent) {
			eventCalls++
			events = append(events, ev)
		})
		done <- outcome{result, err}
	}()
	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case kind := <-started:
			seen[kind] = true
		case <-time.After(2 * time.Second):
			t.Fatal("parallel branches did not start concurrently")
		}
	}
	close(release)
	out := <-done
	if out.err != nil {
		t.Fatal(out.err)
	}
	if len(out.result.Branches) != 2 || out.result.Branches[0].StepID != "translation" || out.result.Branches[1].StepID != "points" {
		t.Fatalf("branch order %+v", out.result.Branches)
	}
	if out.result.Branches[0].Output != "translation-delta" || out.result.Branches[1].Output != "points-delta" {
		t.Errorf("branch outputs %+v", out.result.Branches)
	}
	if out.result.FinalText != "translation-delta" {
		t.Errorf("final %q", out.result.FinalText)
	}
	if eventCalls == 0 || len(events) != eventCalls {
		t.Errorf("event log inconsistent: %d %d", eventCalls, len(events))
	}
	if !slices.Contains(eventKinds(events), EventStepDelta) {
		t.Error("no streaming delta event")
	}
}

func TestFlowParallelPartialSuccess(t *testing.T) {
	stream := func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
		if strings.Contains(req.User, "FAIL") {
			return errors.New("model branch timed out")
		}
		onDelta("successful branch")
		return nil
	}
	c := newFlowTestCore(t, stream, "")
	flow := Flow{
		ID: "custom.partial", Name: "部分成功", Input: MediaText, Enabled: true,
		Stages: []FlowStage{{Steps: []FlowStep{
			{ID: "bad", Block: "prompt", Config: map[string]any{"prompt": "FAIL\n{{prev}}"}},
			{ID: "good", Block: "prompt", Config: map[string]any{"prompt": "OK\n{{prev}}"}},
		}}},
	}
	var kinds []FlowEventKind
	result, err := c.RunFlow(context.Background(), FlowRequest{Inline: &flow, Input: FlowInput{Text: "input"}}, func(ev FlowEvent) {
		kinds = append(kinds, ev.Kind)
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.FinalText != "successful branch" {
		t.Errorf("final %q", result.FinalText)
	}
	if len(result.Steps) != 2 || result.Steps[0].Err == nil || result.Steps[1].Err != nil {
		t.Errorf("partial results %+v", result.Steps)
	}
	if !slices.Contains(kinds, EventStepError) || !slices.Contains(kinds, EventStepDone) {
		t.Errorf("events %v", kinds)
	}
}

func TestFlowWhenConditions(t *testing.T) {
	c := newFlowTestCore(t, func(context.Context, ChatRequest, func(string)) error {
		return errors.New("LLM must not run")
	}, "")
	passWhen := &Condition{InputKind: MediaText, AppID: "com.example.Editor", AppName: "Editor", MinLen: 1, MaxLen: 20, Matches: `^he`, NotMatches: `bye`, NonEmpty: true}
	flow := Flow{
		ID: "custom.when", Name: "条件", Input: MediaText, Enabled: true,
		Stages: []FlowStage{
			{ID: "wrong_app", When: &Condition{AppID: "com.other"}, Steps: []FlowStep{{ID: "wrong_app", Block: "transform", Config: map[string]any{"op": "trim"}}}},
			{ID: "main", Steps: []FlowStep{
				{ID: "too_short", When: &Condition{MinLen: 100}, Block: "transform", Config: map[string]any{"op": "trim"}},
				{ID: "pass", When: passWhen, Block: "transform", Config: map[string]any{"op": "trim"}},
			}},
			{ID: "image_only", When: &Condition{InputKind: MediaImage}, Steps: []FlowStep{{ID: "image_only", Block: "transform", Config: map[string]any{"op": "trim"}}}},
		},
	}
	skips := 0
	result, err := c.RunFlow(context.Background(), FlowRequest{Inline: &flow, Input: FlowInput{
		Text:   "hello  ",
		Source: SourceContext{AppID: "com.example.Editor", AppName: "Editor"},
	}}, func(ev FlowEvent) {
		if ev.Kind == EventStepSkip {
			skips++
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.FinalText != "hello" {
		t.Errorf("final %q", result.FinalText)
	}
	if len(result.Steps) != 4 || !result.Steps[0].Skipped || !result.Steps[1].Skipped || result.Steps[2].Skipped || !result.Steps[3].Skipped {
		t.Errorf("skip results %+v", result.Steps)
	}
	if skips != 3 {
		t.Errorf("skip events %d", skips)
	}
}

func runTransformFlow(t *testing.T, c *Core, text string, cfg map[string]any, extraStages ...FlowStage) FlowResult {
	t.Helper()
	stages := []FlowStage{{Steps: []FlowStep{{ID: "transform", Block: "transform", Config: cfg}}}}
	stages = append(stages, extraStages...)
	flow := Flow{ID: "custom.transform_test", Name: "转换", Input: MediaText, Enabled: true, Stages: stages}
	result, err := c.RunFlow(context.Background(), FlowRequest{Inline: &flow, Input: FlowInput{Text: text}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestFlowTransformOperations(t *testing.T) {
	c := newFlowTestCore(t, func(context.Context, ChatRequest, func(string)) error {
		return errors.New("LLM must not run")
	}, "")

	t.Run("trim", func(t *testing.T) {
		if got := runTransformFlow(t, c, "  hello\n", map[string]any{"op": "trim"}).FinalText; got != "hello" {
			t.Errorf("trim %q", got)
		}
	})

	t.Run("unwrap_lines", func(t *testing.T) {
		input := "English hard\nwrapped trans-\nlation\n\n中文硬\n换行\n\n# 标题\n\n- first\nitem\n- second\n\n```go\nfmt.Println(\"x\")\n// no unwrap\n```"
		want := "English hard wrapped translation\n\n中文硬换行\n\n# 标题\n\n- first item\n- second\n\n```go\nfmt.Println(\"x\")\n// no unwrap\n```"
		if got := runTransformFlow(t, c, input, map[string]any{"op": "unwrap_lines"}).FinalText; got != want {
			t.Errorf("unwrap:\n%q\nwant:\n%q", got, want)
		}
	})

	t.Run("regex_replace", func(t *testing.T) {
		cfg := map[string]any{"op": "regex_replace", "pattern": `\b\w+@example\.com\b`, "replacement": "[redacted]"}
		if got := runTransformFlow(t, c, "mail a@example.com or b@example.com", cfg).FinalText; got != "mail [redacted] or [redacted]" {
			t.Errorf("replace %q", got)
		}
	})

	t.Run("regex_extract", func(t *testing.T) {
		cfg := map[string]any{"op": "regex_extract", "pattern": `(?:order|订单)\s*#?(\d+)`}
		if got := runTransformFlow(t, c, "order #123 and 订单 456", cfg).FinalText; got != "123\n456" {
			t.Errorf("extract %q", got)
		}
	})

	t.Run("join", func(t *testing.T) {
		flow := Flow{
			ID: "custom.join", Name: "拼接", Input: MediaText, Enabled: true,
			Stages: []FlowStage{
				{ID: "parallel", Steps: []FlowStep{
					{ID: "left", Block: "transform", Config: map[string]any{"op": "regex_replace", "pattern": "hello", "replacement": "LEFT"}},
					{ID: "right", Block: "transform", Config: map[string]any{"op": "regex_replace", "pattern": "hello", "replacement": "RIGHT"}},
				}},
				{ID: "join", Steps: []FlowStep{{ID: "join", Block: "transform", Config: map[string]any{
					"op": "join", "template": "## 左\n{{steps.left}}\n\n## 右\n{{steps.right}}",
				}}}},
			},
		}
		result, err := c.RunFlow(context.Background(), FlowRequest{Inline: &flow, Input: FlowInput{Text: "hello"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := "## 左\nLEFT\n\n## 右\nRIGHT"
		if result.FinalText != want {
			t.Errorf("join %q, want %q", result.FinalText, want)
		}
		if len(result.Steps) != 3 || result.Steps[0].StepID != "left" || result.Steps[1].StepID != "right" || result.Steps[2].StepID != "join" {
			t.Errorf("join trace %+v", result.Steps)
		}
	})

	t.Run("glossary_lookup", func(t *testing.T) {
		glossary := "machine learning => 机器学习\nneural network -> 神经网络\nAPI: 应用程序接口"
		cfg := map[string]any{"op": "glossary_lookup", "glossary": glossary}
		want := "machine learning => 机器学习\nAPI: 应用程序接口"
		if got := runTransformFlow(t, c, "Machine learning systems often call an API.", cfg).FinalText; got != want {
			t.Errorf("glossary %q, want %q", got, want)
		}
	})
}

func TestValidateFlowNegativeCases(t *testing.T) {
	c := newFlowTestCore(t, func(context.Context, ChatRequest, func(string)) error { return nil }, "")
	valid := validPromptFlow()
	if err := c.ValidateFlow(valid); err != nil {
		t.Fatalf("valid baseline rejected: %v", err)
	}

	forward := validPromptFlow()
	forward.Stages = []FlowStage{
		{Steps: []FlowStep{{ID: "first", Block: "prompt", Config: map[string]any{"prompt": "{{steps.later}}"}}}},
		{Steps: []FlowStep{{ID: "later", Block: "prompt", Config: map[string]any{"prompt": "{{prev}}"}}}},
	}
	if err := c.ValidateFlow(forward); err == nil {
		t.Error("forward steps reference accepted")
	}

	sameStage := validPromptFlow()
	sameStage.Stages = []FlowStage{{Steps: []FlowStep{
		{ID: "a", Block: "prompt", Config: map[string]any{"prompt": "{{steps.b}}"}},
		{ID: "b", Block: "prompt", Config: map[string]any{"prompt": "{{prev}}"}},
	}}}
	if err := c.ValidateFlow(sameStage); err == nil {
		t.Error("same-stage steps reference accepted")
	}

	badTarget := validPromptFlow()
	badTarget.Stages[0].Steps[0] = FlowStep{ID: "translate", Block: "translate", Config: map[string]any{"target_lang": "Klingon"}}
	if err := c.ValidateFlow(badTarget); err == nil {
		t.Error("invalid target_lang accepted")
	}

	badTransformRegex := validPromptFlow()
	badTransformRegex.Stages[0].Steps[0] = FlowStep{ID: "re", Block: "transform", Config: map[string]any{"op": "regex_replace", "pattern": "["}}
	if err := c.ValidateFlow(badTransformRegex); err == nil {
		t.Error("invalid transform regex accepted")
	}

	badConditionRegex := validPromptFlow()
	badConditionRegex.Stages[0].Steps[0].When = &Condition{Matches: "["}
	if err := c.ValidateFlow(badConditionRegex); err == nil {
		t.Error("invalid condition regex accepted")
	}

	ocrTextFlow := validPromptFlow()
	ocrTextFlow.Stages[0].Steps[0] = FlowStep{ID: "ocr", Block: "ocr"}
	if err := c.ValidateFlow(ocrTextFlow); err == nil {
		t.Error("ocr accepted in pure text flow")
	}

	builtinOverwrite := copyFlow(BuiltinFlows[0])
	builtinOverwrite.Builtin = false
	if _, err := c.SaveFlow(builtinOverwrite); !errors.Is(err, errBuiltinFlow) {
		t.Errorf("builtin overwrite: %v", err)
	}
	builtinFlag := validPromptFlow()
	builtinFlag.Builtin = true
	if _, err := c.SaveFlow(builtinFlag); !errors.Is(err, errBuiltinFlow) {
		t.Errorf("builtin flag overwrite: %v", err)
	}
	if err := c.DeleteFlow("builtin.ocr_translate"); !errors.Is(err, errBuiltinFlow) {
		t.Errorf("builtin delete: %v", err)
	}

	err := c.registry.Register(BlockSpec{
		Kind: "sysprobe", Title: "system probe", Input: MediaText, Output: MediaText, Trust: TrustSystem,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	elevated := validPromptFlow()
	elevated.Stages[0].Steps[0] = FlowStep{ID: "shell", Block: "sysprobe"}
	if err := c.ValidateFlow(elevated); err == nil {
		t.Error("TrustSystem block accepted by ValidateFlow")
	}
	if _, err := c.SaveFlow(elevated); err == nil {
		t.Error("TrustSystem block accepted by SaveFlow")
	}
	if err := ValidateFlow(c.registry, elevated, true); err != nil {
		t.Errorf("elevated validation slot rejected: %v", err)
	}
}

func TestDraftFlowSingleAndIncremental(t *testing.T) {
	reply := `{"id":"custom.summary","name":"速读摘要","description":"提炼长文要点","input":"text","enabled":true,"stages":[{"id":"main","steps":[{"id":"summary","block":"prompt","config":{"prompt":"Summarize in {{target_lang}}:\\n{{prev}}"}}]}]}`
	t.Run("single turn", func(t *testing.T) {
		var systems, users []string
		stream := func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
			systems = append(systems, req.System)
			users = append(users, req.User)
			onDelta(reply)
			return nil
		}
		c := newFlowTestCore(t, stream, "")
		draft, err := c.DraftFlow(context.Background(), "帮我做一个长文速读流水线", nil)
		if err != nil {
			t.Fatal(err)
		}
		if draft.ID != "custom.summary" || draft.Name != "速读摘要" || len(draft.Stages) != 1 || draft.Stages[0].Steps[0].ID != "summary" {
			t.Errorf("draft %+v", draft)
		}
		if len(systems) != 1 || !strings.Contains(systems[0], "绝不强拆成两个同模型串行 LLM 步骤") || !strings.Contains(systems[0], "transform") {
			t.Errorf("composer prompt missing guidance/blocks: %q", systems)
		}
		if len(users) != 1 || !strings.Contains(users[0], "长文速读") {
			t.Errorf("composer user %q", users)
		}
	})

	t.Run("incremental with current", func(t *testing.T) {
		current := validPromptFlow()
		current.ID = "custom.current"
		current.Name = "当前流水线"
		var user string
		stream := func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
			user = req.User
			onDelta(reply)
			return nil
		}
		c := newFlowTestCore(t, stream, "")
		draft, err := c.DraftFlow(context.Background(), "保留结构，只把名字改得更清楚", &current)
		if err != nil {
			t.Fatal(err)
		}
		if draft.ID != "custom.summary" {
			t.Errorf("draft %+v", draft)
		}
		if !strings.Contains(user, `"id":"custom.current"`) || !strings.Contains(user, "当前流水线") || !strings.Contains(user, "保留结构") {
			t.Errorf("incremental context missing: %q", user)
		}
	})
}

func TestSetOCRFlowValidation(t *testing.T) {
	c := newFlowTestCore(t, func(context.Context, ChatRequest, func(string)) error { return nil }, "ocr")
	custom := copyFlow(BuiltinFlows[0])
	custom.ID = "custom.ocr"
	custom.Builtin = false
	if _, err := c.SaveFlow(custom); err != nil {
		t.Fatal(err)
	}
	if err := c.SetOCRFlow(custom.ID); err != nil {
		t.Fatal(err)
	}
	if got := c.Snapshot().Config.OCRFlowID; got != custom.ID {
		t.Errorf("ocr flow %q", got)
	}
	if err := c.SetOCRFlow("builtin.parallel_summary"); err == nil {
		t.Error("pure text flow accepted as OCR flow")
	}
	if err := c.SetOCRFlow("missing.flow"); err == nil {
		t.Error("missing flow accepted as OCR flow")
	}
	if err := c.SetOCRFlow("builtin.ocr_academic"); err != nil {
		t.Errorf("valid image builtin rejected: %v", err)
	}
}

func TestFlowConfigPersistenceDeepCopyAndTemplateCompatibility(t *testing.T) {
	flow := validPromptFlow()
	flow.ID = "custom.persist"
	flow.Description = "持久化"
	flow.Trigger = &FlowTrigger{AppIDs: []string{"com.example.App"}, AppNames: []string{"Example"}}
	flow.Stages[0].Steps[0].Config["prompt"] = "Keep {{target_lang}}:\n{{prev}}"

	t.Run("config round trip and sanitize", func(t *testing.T) {
		cfg := testCoreConfig()
		cfg.Flows = []Flow{copyFlow(flow)}
		cfg.OCRFlowID = "builtin.ocr_academic"
		path := filepath.Join(t.TempDir(), "config.json")
		if err := SaveConfig(path, cfg); err != nil {
			t.Fatal(err)
		}
		loaded, _, err := LoadConfig(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(loaded.Flows) != 1 || loaded.Flows[0].ID != flow.ID || loaded.Flows[0].Trigger.AppIDs[0] != "com.example.App" || loaded.OCRFlowID != "builtin.ocr_academic" {
			t.Errorf("loaded flows %+v, ocr %q", loaded.Flows, loaded.OCRFlowID)
		}

		bad := `{"flows":[{"id":"builtin.evil","name":"evil","input":"text","stages":[{"steps":[{"id":"x","block":"transform","config":{"op":"trim"}}]}]}],"ocrFlowID":""}`
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, _, err = LoadConfig(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(loaded.Flows) != 0 || loaded.OCRFlowID != "builtin.ocr_translate" {
			t.Errorf("sanitize flows %+v, ocr %q", loaded.Flows, loaded.OCRFlowID)
		}
	})

	t.Run("snapshot deep copies", func(t *testing.T) {
		cfg := testCoreConfig()
		cfg.Flows = []Flow{copyFlow(flow)}
		secrets := newMemorySecrets()
		c, err := NewWithConfig(cfg, Options{Secrets: secrets})
		if err != nil {
			t.Fatal(err)
		}
		snap := c.Snapshot()
		if len(snap.Config.Flows) != 1 {
			t.Fatalf("config flows %+v", snap.Config.Flows)
		}
		snap.Config.Flows[0].Stages[0].Steps[0].Config["prompt"] = "evil"
		snap.Config.Flows[0].Trigger.AppIDs[0] = "evil"
		flowIndex := slices.IndexFunc(snap.Flows, func(f Flow) bool { return f.ID == flow.ID })
		if flowIndex < 0 {
			t.Fatalf("snapshot flows %+v", snap.Flows)
		}
		snap.Flows[flowIndex].Stages[0].Steps[0].Config["prompt"] = "evil"
		snap.Flows[flowIndex].Trigger.AppIDs[0] = "evil"
		snap.Blocks[0].Params[0].Enum[0] = "evil"

		fresh := c.Snapshot()
		if fresh.Config.Flows[0].Stages[0].Steps[0].Config["prompt"] == "evil" || fresh.Config.Flows[0].Trigger.AppIDs[0] == "evil" {
			t.Error("Snapshot.Config.Flows shares mutable state")
		}
		freshIndex := slices.IndexFunc(fresh.Flows, func(f Flow) bool { return f.ID == flow.ID })
		if freshIndex < 0 || fresh.Flows[freshIndex].Stages[0].Steps[0].Config["prompt"] == "evil" || fresh.Flows[freshIndex].Trigger.AppIDs[0] == "evil" {
			t.Error("Snapshot.Flows shares mutable state")
		}
		if fresh.Blocks[0].Params[0].Enum[0] == "evil" {
			t.Error("Snapshot.Blocks shares mutable state")
		}
	})

	t.Run("legacy templates map to compatible flows", func(t *testing.T) {
		cfg := testCoreConfig()
		cfg.Templates = []Template{{ID: "custom.legacy", Name: "旧模板", Description: "legacy", Prompt: "Be brief."}}
		var system, user string
		stream := func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
			system, user = req.System, req.User
			onDelta("legacy output")
			return nil
		}
		secrets := newMemorySecrets()
		_ = secrets.Set("provider.openai", []byte("sk-test"))
		c, err := NewWithConfig(cfg, Options{Secrets: secrets, Stream: stream})
		if err != nil {
			t.Fatal(err)
		}
		flowIndex := slices.IndexFunc(c.Snapshot().Flows, func(f Flow) bool { return f.ID == "custom.legacy" })
		if flowIndex < 0 {
			t.Fatalf("legacy template not mapped: %+v", c.Snapshot().Flows)
		}
		mapped := c.Snapshot().Flows[flowIndex]
		if mapped.Input != MediaText || mapped.Stages[0].Steps[0].Config["system"] != "Be brief." || mapped.Stages[0].Steps[0].Config["prompt"] != "{{prev}}" {
			t.Errorf("legacy mapping %+v", mapped)
		}
		result, err := c.RunFlow(context.Background(), FlowRequest{FlowID: "custom.legacy", Input: FlowInput{Text: "hello"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if result.FinalText != "legacy output" || system != "Be brief." || user != "hello" {
			t.Errorf("legacy run result=%q system=%q user=%q", result.FinalText, system, user)
		}

		conflict := validPromptFlow()
		conflict.ID = "custom.legacy"
		conflict.Description = "flow wins"
		flows := AllFlows([]Flow{conflict}, cfg.Templates)
		count := 0
		description := ""
		for _, f := range flows {
			if f.ID == "custom.legacy" {
				count++
				description = f.Description
			}
		}
		if count != 1 || description != "flow wins" {
			t.Errorf("conflict resolution count=%d description=%q", count, description)
		}
	})
}

func TestFlowInterpolationAndIncludeImage(t *testing.T) {
	var user, system string
	var imageLen int
	stream := func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
		user, system, imageLen = req.User, req.System, len(req.Image)
		onDelta("done")
		return nil
	}
	c := newFlowTestCore(t, stream, "")
	flow := Flow{
		ID: "custom.interpolate", Name: "插值", Input: MediaAny, Enabled: true,
		Stages: []FlowStage{
			{Steps: []FlowStep{{ID: "clean-text", Block: "transform", Config: map[string]any{"op": "regex_replace", "pattern": "hello", "replacement": "hi"}}}},
			{Steps: []FlowStep{{ID: "prompt", Block: "prompt", Config: map[string]any{
				"system":        "sys {{source_app}}",
				"prompt":        "input={{input}} prev={{prev}} text={{text}} target={{target_lang}} source={{source_lang}} app={{source_app}} appid={{source_app_id}} step={{steps.clean-text}}",
				"include_image": true,
			}}}},
		},
	}
	_, err := c.RunFlow(context.Background(), FlowRequest{Inline: &flow, Input: FlowInput{
		Text: "hello", Image: []byte{9, 9}, TargetLang: "English",
		Source: SourceContext{AppID: "com.example.App", AppName: "Example"},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "input=hello prev=hi text=hi target=English source=the language of the text app=Example appid=com.example.App step=hi"
	if user != want || system != "sys Example" || imageLen != 2 {
		t.Errorf("interpolation user=%q system=%q image=%d", user, system, imageLen)
	}
}

func TestFlowCancellationStopsParallelBranches(t *testing.T) {
	started := make(chan string, 2)
	stream := func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
		started <- req.User
		<-ctx.Done()
		return ctx.Err()
	}
	c := newFlowTestCore(t, stream, "")
	flow := Flow{
		ID: "custom.cancel", Name: "取消", Input: MediaText, Enabled: true,
		Stages: []FlowStage{{Steps: []FlowStep{
			{ID: "a", Block: "prompt", Config: map[string]any{"prompt": "a"}},
			{ID: "b", Block: "prompt", Config: map[string]any{"prompt": "b"}},
		}}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	type outcome struct {
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		_, err := c.RunFlow(ctx, FlowRequest{Inline: &flow, Input: FlowInput{Text: "x"}}, nil)
		done <- outcome{err}
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("branches did not start")
		}
	}
	cancel()
	select {
	case out := <-done:
		if !errors.Is(out.err, context.Canceled) {
			t.Errorf("cancel error %v", out.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("flow did not stop after cancellation")
	}
}

func TestFlowSaveAndOCRFlowPersistThroughCoreConfig(t *testing.T) {
	dir := t.TempDir()
	secrets := newMemorySecrets()
	c, err := NewWithConfig(testCoreConfig(), Options{DataDir: dir, Secrets: secrets})
	if err != nil {
		t.Fatal(err)
	}
	flow := validPromptFlow()
	flow.ID = "custom.persisted"
	if _, err := c.SaveFlow(flow); err != nil {
		t.Fatal(err)
	}
	if err := c.SetOCRFlow("builtin.ocr_academic"); err != nil {
		t.Fatal(err)
	}

	reopened, err := New(Options{DataDir: dir, Secrets: secrets})
	if err != nil {
		t.Fatal(err)
	}
	loaded := reopened.Snapshot().Config
	if len(loaded.Flows) != 1 || loaded.Flows[0].ID != "custom.persisted" || loaded.OCRFlowID != "builtin.ocr_academic" {
		t.Errorf("reloaded flows %+v, ocr %q", loaded.Flows, loaded.OCRFlowID)
	}
}

func TestFlowOCRBlockRespectsDefaultEngineAndOfflineSystemMode(t *testing.T) {
	systemCalls := 0
	aiCalls := 0
	stream := func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
		aiCalls++
		onDelta("ai-ocr-text")
		return nil
	}
	cfg := testCoreConfig()
	cfg.OCREngine = OCRAI
	secrets := newMemorySecrets()
	_ = secrets.Set("provider.openai", []byte("sk-test"))
	c, err := NewWithConfig(cfg, Options{
		Secrets: secrets,
		Stream:  stream,
		SystemOCR: func(context.Context, []byte) (string, error) {
			systemCalls++
			return "system-ocr-text", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	autoFlow := Flow{
		ID: "custom.ocr_auto", Name: "自动识图", Input: MediaImage, Enabled: true,
		Stages: []FlowStage{{Steps: []FlowStep{{ID: "ocr", Block: "ocr", Config: map[string]any{"engine": "auto"}}}}},
	}
	res, err := c.RunFlow(context.Background(), FlowRequest{Inline: &autoFlow, Input: FlowInput{Image: []byte{1, 2}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalText != "ai-ocr-text" || aiCalls != 1 || systemCalls != 0 {
		t.Errorf("auto with OCRAI got text=%q ai=%d sys=%d", res.FinalText, aiCalls, systemCalls)
	}

	// Explicit system OCR must override OCRAI and succeed even with zero configured providers.
	emptyCfg := testCoreConfig()
	emptyCfg.Providers = nil
	emptyCfg.OCREngine = OCRAI
	offlineCore, err := NewWithConfig(emptyCfg, Options{
		Secrets: newMemorySecrets(),
		SystemOCR: func(context.Context, []byte) (string, error) {
			systemCalls++
			return "offline-vision-text", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	sysFlow := Flow{
		ID: "custom.ocr_sys", Name: "离线识图", Input: MediaImage, Enabled: true,
		Stages: []FlowStage{{Steps: []FlowStep{{ID: "ocr", Block: "ocr", Config: map[string]any{"engine": "system"}}}}},
	}
	res, err = offlineCore.RunFlow(context.Background(), FlowRequest{Inline: &sysFlow, Input: FlowInput{Image: []byte{1, 2}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalText != "offline-vision-text" || systemCalls != 1 {
		t.Errorf("offline system ocr got text=%q sys=%d", res.FinalText, systemCalls)
	}
}

func TestFlowGlossaryLookupInterpolatesIntoTranslate(t *testing.T) {
	var systems []string
	stream := func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
		systems = append(systems, req.System)
		onDelta("translated")
		return nil
	}
	c := newFlowTestCore(t, stream, "")
	flow := Flow{
		ID: "custom.glossary_translate", Name: "术语翻译", Input: MediaText, Enabled: true,
		Stages: []FlowStage{
			{ID: "prep", Steps: []FlowStep{
				{ID: "clean", Block: "transform", Config: map[string]any{"op": "trim"}},
				{ID: "terms", Block: "transform", Config: map[string]any{"op": "glossary_lookup", "glossary": "Attention => 注意力机制\nKV Cache => 键值缓存"}},
			}},
			{ID: "translate", Steps: []FlowStep{
				{ID: "tr", Block: "translate", Config: map[string]any{"glossary": "{{steps.terms}}"}},
			}},
		},
	}

	if _, err := c.RunFlow(context.Background(), FlowRequest{Inline: &flow, Input: FlowInput{Text: "  Attention improves latency.  "}}, nil); err != nil {
		t.Fatal(err)
	}
	if len(systems) != 1 || !strings.Contains(systems[0], "Attention => 注意力机制") || strings.Contains(systems[0], "KV Cache") {
		t.Errorf("expected matched glossary injected, got %q", systems)
	}

	if _, err := c.RunFlow(context.Background(), FlowRequest{Inline: &flow, Input: FlowInput{Text: "No terms match here."}}, nil); err != nil {
		t.Fatal(err)
	}
	if len(systems) != 2 || strings.Contains(systems[1], "Use these glossary entries") {
		t.Errorf("expected glossary section omitted when empty, got %q", systems[1])
	}
}

func TestFlowOCRFlowIDInvariantOnSaveAndSanitize(t *testing.T) {
	c := newFlowTestCore(t, func(context.Context, ChatRequest, func(string)) error { return nil }, "")
	custom := copyFlow(BuiltinFlows[0])
	custom.ID = "custom.ocr_switch"
	custom.Builtin = false
	if _, err := c.SaveFlow(custom); err != nil {
		t.Fatal(err)
	}
	if err := c.SetOCRFlow(custom.ID); err != nil {
		t.Fatal(err)
	}
	// Editing the active OCR flow into a pure-text flow resets OCRFlowID to the safe built-in default.
	edited := validPromptFlow()
	edited.ID = custom.ID
	if _, err := c.SaveFlow(edited); err != nil {
		t.Fatal(err)
	}
	if got := c.Snapshot().Config.OCRFlowID; got != "builtin.ocr_translate" {
		t.Errorf("OCRFlowID after converting to text = %q, want builtin.ocr_translate", got)
	}

	path := filepath.Join(t.TempDir(), "config.json")
	for _, raw := range []string{
		`{"ocrFlowID":"builtin.parallel_summary"}`,
		`{"ocrFlowID":"nonexistent.flow"}`,
	} {
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, _, err := LoadConfig(path)
		if err != nil {
			t.Fatal(err)
		}
		if loaded.OCRFlowID != "builtin.ocr_translate" {
			t.Errorf("sanitize %s -> OCRFlowID=%q, want builtin.ocr_translate", raw, loaded.OCRFlowID)
		}
	}
}

func TestDraftFlowRemixingBuiltinRewritesID(t *testing.T) {
	reply := `{"id":"builtin.ocr_academic","name":"论文截图精读（改）","description":"微调版","input":"image","enabled":true,"stages":[{"id":"ocr","steps":[{"id":"ocr","block":"ocr","config":{"engine":"auto"}}]}]}`
	c := newFlowTestCore(t, func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
		onDelta(reply)
		return nil
	}, "")
	current := copyFlow(BuiltinFlows[1])
	draft, err := c.DraftFlow(context.Background(), "只保留识图步骤", &current)
	if err != nil {
		t.Fatalf("remixing builtin failed: %v", err)
	}
	if draft.ID != "custom.ocr_academic" {
		t.Errorf("draft.ID = %q, want custom.ocr_academic", draft.ID)
	}
}

func TestFlowOCREmptyTextStopsPipeline(t *testing.T) {
	llmCalls := 0
	c := newFlowTestCore(t, func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
		llmCalls++
		onDelta("should not run")
		return nil
	}, "   \n\t  ")
	_, err := c.RunFlow(context.Background(), FlowRequest{
		FlowID: "builtin.ocr_translate",
		Input:  FlowInput{Image: []byte{1, 2, 3}},
	}, nil)
	if !errors.Is(err, ErrEmptyOCR) {
		t.Fatalf("err = %v, want ErrEmptyOCR", err)
	}
	if llmCalls != 0 {
		t.Errorf("downstream LLM called %d times on empty OCR", llmCalls)
	}
}

func TestAllFlowsOrderingMoveFlowAndInsertPinnedSlot(t *testing.T) {
	f1 := validPromptFlow()
	f1.ID = "custom.one"
	f1.Name = "翻译并朗读"
	f2 := validPromptFlow()
	f2.ID = "custom.two"
	f2.Name = "润色摘要"
	legacy := Template{ID: "custom.legacy_tpl", Name: "旧版模板", Prompt: "Summarize:\n{{text}}"}

	got := AllFlows([]Flow{f1, f2}, []Template{legacy})
	wantIDs := []string{
		"custom.one",
		"custom.two",
		"custom.legacy_tpl",
		"builtin.parallel_summary",
		"builtin.dual_rewrite",
		"builtin.academic",
		"builtin.email",
		"builtin.points",
		"builtin.ocr_translate",
		"builtin.ocr_academic",
		"builtin.translate",
		"builtin.rewrite",
	}
	gotIDs := make([]string, len(got))
	for i, f := range got {
		gotIDs[i] = f.ID
	}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("AllFlows order =\n  %v\nwant:\n  %v", gotIDs, wantIDs)
	}

	// Verify MoveFlow swaps custom flows, clamps at boundaries, rejects built-ins/missing,
	// persists across reload, and interoperates with legacy templates.
	dir := t.TempDir()
	sec := newMemorySecrets()
	c, err := OpenDataDir(dir, sec, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveFlow(f1); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveFlow(f2); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveTemplate(legacy); err != nil {
		t.Fatal(err)
	}

	if err := c.MoveFlow("builtin.parallel_summary", -1); !errors.Is(err, errBuiltinFlow) {
		t.Fatalf("MoveFlow builtin err = %v, want errBuiltinFlow", err)
	}
	if err := c.MoveFlow("builtin.academic", 1); !errors.Is(err, errBuiltinFlow) {
		t.Fatalf("MoveFlow builtin template err = %v, want errBuiltinFlow", err)
	}
	if err := c.MoveFlow("custom.nonexistent", 1); !errors.Is(err, ErrFlowNotFound) {
		t.Fatalf("MoveFlow missing err = %v, want ErrFlowNotFound", err)
	}

	// Boundary no-op at top/bottom.
	if err := c.MoveFlow("custom.one", -1); err != nil {
		t.Fatalf("boundary move up: %v", err)
	}
	if err := c.MoveFlow("custom.legacy_tpl", 1); err != nil {
		t.Fatalf("boundary move down: %v", err)
	}

	// Swap custom.one down -> custom.two, custom.one, custom.legacy_tpl.
	if err := c.MoveFlow("custom.one", 1); err != nil {
		t.Fatalf("move down custom.one: %v", err)
	}
	snap := c.Snapshot()
	if snap.Flows[0].ID != "custom.two" || snap.Flows[1].ID != "custom.one" || snap.Flows[2].ID != "custom.legacy_tpl" {
		t.Fatalf("after swap flows[0..2] = %q, %q, %q", snap.Flows[0].ID, snap.Flows[1].ID, snap.Flows[2].ID)
	}

	// Move legacy template across boundary above custom.one -> promotes seamlessly.
	if err := c.MoveFlow("custom.legacy_tpl", -1); err != nil {
		t.Fatalf("move legacy template up: %v", err)
	}
	snap = c.Snapshot()
	if snap.Flows[0].ID != "custom.two" || snap.Flows[1].ID != "custom.legacy_tpl" || snap.Flows[2].ID != "custom.one" {
		t.Fatalf("after cross-boundary move flows[0..2] = %q, %q, %q", snap.Flows[0].ID, snap.Flows[1].ID, snap.Flows[2].ID)
	}

	// Reload from disk and confirm order persisted.
	reloaded, err := OpenDataDir(dir, sec, Options{})
	if err != nil {
		t.Fatal(err)
	}
	rFlows := reloaded.Snapshot().Flows
	if rFlows[0].ID != "custom.two" || rFlows[1].ID != "custom.legacy_tpl" || rFlows[2].ID != "custom.one" {
		t.Fatalf("reloaded flows[0..2] = %q, %q, %q", rFlows[0].ID, rFlows[1].ID, rFlows[2].ID)
	}

	// Verify InsertPinnedPanelSlot inserts before SlotKindLibrary and appends when absent.
	pinned := PanelSlot{ID: "slot.custom_1", Kind: SlotKindFlow, FlowID: "custom.one", InputSource: SlotInputSource{Kind: InputShared}}
	withLib, idx := InsertPinnedPanelSlot(DefaultPanelSlots(), pinned)
	if idx != 3 || len(withLib) != 5 || withLib[3].FlowID != "custom.one" || withLib[4].Kind != SlotKindLibrary {
		t.Fatalf("InsertPinnedPanelSlot(with library) idx=%d slots=%+v", idx, withLib)
	}
	noLibSlots := []PanelSlot{
		{ID: "slot.translate", Kind: SlotKindFlow, FlowID: "builtin.translate", InputSource: SlotInputSource{Kind: InputShared}},
	}
	withoutLib, idx2 := InsertPinnedPanelSlot(noLibSlots, pinned)
	if idx2 != 1 || len(withoutLib) != 2 || withoutLib[1].FlowID != "custom.one" {
		t.Fatalf("InsertPinnedPanelSlot(without library) idx=%d slots=%+v", idx2, withoutLib)
	}
}
