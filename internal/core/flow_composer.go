package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// FlowComposerPrompt is the system prompt of the built-in AI flow composer.
// It is generated from the live registry so newly registered safe blocks are
// documented to the model automatically.
func FlowComposerPrompt(blocks []BlockSpec) string {
	var b strings.Builder
	b.WriteString(`You design JSON pipelines for a desktop translation and text-processing tool. Reply with one JSON object only: no Markdown fence, no explanation.

A flow has this shape:
{
  "id": "custom.snake_case_id",
  "name": "short user-facing name",
  "description": "one short sentence",
  "input": "text" | "image" | "any",
  "enabled": true,
  "stages": [
    {"id": "stage_id", "steps": [
      {"id": "step_id", "name": "optional label", "block": "block_kind", "config": {}}
    ]}
  ]
}

Rules:
- Steps in one stage run in parallel; stages run serially. Use at least one stage and one step.
- A stage or step may carry an optional local deterministic "when" condition with inputKind, appID, appName, minLen, maxLen, matches, notMatches and nonEmpty fields; omit it when the step should always run.
- Every step id must be unique and contain only letters, digits, underscores and hyphens.
- prompt.prompt and transform(op="join").template may use {{input}}, {{prev}}, {{text}}, {{target_lang}}, {{source_lang}}, {{source_app}}, {{source_app_id}} and {{steps.<stepID>}}. A steps reference may point only to a step of a strictly earlier stage.
- Use the deterministic local transform block instead of asking an LLM for mechanical text processing.
- 能用 1 个 prompt 步骤解决的任务，绝不强拆成两个同模型串行 LLM 步骤浪费延迟；仅在涉及跨模态（ocr）、本机确定性处理（transform）、语音朗读（speak）、异构模型接力、或多路并行对比/一文多用时才拆多步骤或并联分支。
- Do not use elevated or unavailable blocks. Use only the safe blocks below.
- Never use an id starting with "builtin." (always use "custom.<snake_case>", even when revising a built-in flow).

Available safe blocks:
`)
	for _, block := range blocks {
		if block.Trust != TrustSafe {
			continue
		}
		fmt.Fprintf(&b, "\n- %s (%s): input=%s output=%s. %s", block.Kind, block.Title, block.Input, block.Output, block.Description)
		if len(block.Params) > 0 {
			b.WriteString(" Params:")
			for _, p := range block.Params {
				req := ""
				if p.Required {
					req = " required"
				}
				fmt.Fprintf(&b, " %s(%s%s): %s;", p.Name, p.Type, req, p.Description)
			}
		}
		b.WriteByte('\n')
	}
	b.WriteString("\nReturn only the complete flow JSON.\n")
	return b.String()
}

func sanitizeDraftStepID(raw string, fallback string, used map[string]bool) string {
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

// ParseFlowDraft reads the JSON object a model wrote for FlowComposerPrompt.
// Model-generated missing or malformed step IDs are normalized before static
// validation, while duplicate IDs are made unique deterministically.
func ParseFlowDraft(reply string) (Flow, error) {
	s := strings.TrimSpace(reply)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	if i, j := strings.Index(s, "{"), strings.LastIndex(s, "}"); i >= 0 && j > i {
		s = s[i : j+1]
	}
	var f Flow
	if err := json.Unmarshal([]byte(s), &f); err != nil {
		return Flow{}, errors.New("AI 没有返回可用的流水线 JSON")
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return Flow{}, errors.New("AI 没有返回可用的流水线 JSON")
	}
	f.ID = strings.TrimSpace(f.ID)
	f.Name = strings.TrimSpace(f.Name)
	f.Description = strings.TrimSpace(f.Description)
	f.Builtin = false
	if f.Input == "" {
		f.Input = MediaText
	}
	if _, present := raw["enabled"]; !present {
		f.Enabled = true
	}
	used := map[string]bool{}
	for si := range f.Stages {
		if f.Stages[si].ID == "" {
			f.Stages[si].ID = fmt.Sprintf("stage_%d", si+1)
		}
		for pi := range f.Stages[si].Steps {
			step := &f.Stages[si].Steps[pi]
			step.ID = sanitizeDraftStepID(step.ID, fmt.Sprintf("step_%d_%d", si+1, pi+1), used)
			step.Block = strings.TrimSpace(step.Block)
		}
	}
	return f, nil
}

// DraftFlow asks the template-writing provider to create or revise a flow.
// current is included as JSON for incremental multi-turn editing.
func (c *Core) DraftFlow(ctx context.Context, ask string, current *Flow) (Flow, error) {
	return c.DraftFlowWithSource(ctx, ask, current, SourceContext{AppName: "设置", Origin: "system"})
}

// DraftFlowWithSource asks the template-writing provider to create or revise a
// flow while recording the caller's SourceContext (tagging OriginExternal
// requests as HistoryKindExternal).
func (c *Core) DraftFlowWithSource(ctx context.Context, ask string, current *Flow, source SourceContext) (Flow, error) {
	ask = strings.TrimSpace(ask)
	if ask == "" {
		return Flow{}, errors.New("先描述一下流水线要做什么")
	}
	if source.Origin == "" {
		source.Origin = "system"
	}
	if strings.TrimSpace(source.AppName) == "" {
		if source.Origin == OriginExternal {
			source.AppName = "CLI / MCP"
		} else {
			source.AppName = "设置"
		}
	}
	kind := HistoryKindSystem
	if source.Origin == OriginExternal {
		kind = HistoryKindExternal
	}
	cfg := c.store.Snapshot().Config
	user := ask
	if current != nil {
		data, err := json.Marshal(copyFlow(*current))
		if err != nil {
			return Flow{}, err
		}
		user = "Current flow JSON, which you must revise rather than discard:\n" + string(data) + "\n\nUser revision request:\n" + ask
	}
	p, ok := cfg.SceneProvider("template")
	if !ok {
		return Flow{}, ErrNoProvider
	}
	start := time.Now()
	sysPrompt := FlowComposerPrompt(c.registry.Blocks())
	result, err := c.engine.runWithProvider(ctx, p, "", sysPrompt, user, nil, "流水线草稿", nil)
	if err != nil {
		c.recordDirectCall(cfg, kind, "AI 生成流水线草稿", "", "", source, p, "draft", "流水线草稿", ask, sysPrompt, result.Text, nil, false, time.Since(start), err)
		return Flow{}, err
	}
	draft, err := ParseFlowDraft(result.Text)
	if err != nil {
		c.recordDirectCall(cfg, kind, "AI 生成流水线草稿", "", "", source, p, "draft", "流水线草稿", ask, sysPrompt, result.Text, nil, false, time.Since(start), err)
		return Flow{}, err
	}
	if strings.HasPrefix(draft.ID, "builtin.") {
		if suffix := strings.TrimPrefix(draft.ID, "builtin."); suffix != "" {
			draft.ID = "custom." + suffix
		} else {
			draft.ID = ""
		}
	}
	if err := ValidateFlow(c.registry, draft, false); err != nil {
		verr := fmt.Errorf("AI 草稿未通过静态校验：%w", err)
		c.recordDirectCall(cfg, kind, "AI 生成流水线草稿", "", "", source, p, "draft", "流水线草稿", ask, sysPrompt, result.Text, nil, false, time.Since(start), verr)
		return Flow{}, verr
	}
	c.recordDirectCall(cfg, kind, "AI 生成流水线草稿", draft.ID, "", source, p, "draft", "流水线草稿", ask, sysPrompt, result.Text, nil, false, time.Since(start), nil)
	return draft, nil
}
