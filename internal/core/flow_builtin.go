package core

import "strings"

// BuiltinFlows are the safe example pipelines every installation has. They
// are immutable trust metadata; callers always receive deep copies through
// AllFlows.
var BuiltinFlows = []Flow{
	{
		ID: "builtin.ocr_translate", Name: "截图识别并翻译", Description: "先识别截图文字，再翻译成目标语言",
		Input: MediaImage, Enabled: true, Builtin: true,
		Stages: []FlowStage{
			{ID: "ocr", Steps: []FlowStep{{ID: "ocr", Name: "识别截图文字", Block: "ocr", Config: map[string]any{"engine": "auto"}}}},
			{ID: "translate", Steps: []FlowStep{{ID: "translate", Name: "翻译识别结果", Block: "translate"}}},
		},
	},
	{
		ID: "builtin.ocr_academic", Name: "论文截图精读", Description: "识别论文截图，整理硬换行后同时给出学术译文与要点",
		Input: MediaImage, Enabled: true, Builtin: true,
		Stages: []FlowStage{
			{ID: "ocr", Steps: []FlowStep{{ID: "ocr", Name: "识别截图文字", Block: "ocr", Config: map[string]any{"engine": "auto"}}}},
			{ID: "cleanup", Steps: []FlowStep{{ID: "unwrap", Name: "修复硬换行", Block: "transform", Config: map[string]any{"op": "unwrap_lines"}}}},
			{ID: "read", Steps: []FlowStep{
				{ID: "translation", Name: "学术中文译文", Block: "prompt", Config: map[string]any{
					"prompt": "Translate the text below into polished academic {{target_lang}}. Preserve paragraph breaks, line breaks, citations, formulas, numbers and technical terminology. Output only the translation.\n\n{{prev}}",
				}},
				{ID: "points", Name: "核心要点与术语", Block: "prompt", Config: map[string]any{
					"prompt": "Read the text below and output 3 to 5 concise bullet points in {{target_lang}}, followed by a short glossary of important technical terms. Output only the notes.\n\n{{prev}}",
				}},
			}},
		},
	},
	{
		ID: "builtin.parallel_summary", Name: "长文速读（译文 ∥ 要点）", Description: "同一段长文同时翻译并提炼核心要点",
		Input: MediaText, Enabled: true, Builtin: true,
		Stages: []FlowStage{{ID: "read", Steps: []FlowStep{
			{ID: "translation", Name: "译文", Block: "translate"},
			{ID: "points", Name: "核心要点", Block: "prompt", Config: map[string]any{
				"prompt": "Summarize the text below as 3 to 5 concise bullet points in {{target_lang}}, most important first. Output only the bullet points.\n\n{{prev}}",
			}},
		}}},
	},
	{
		ID: "builtin.dual_rewrite", Name: "双语气改写（正式 ∥ 简洁）", Description: "同时生成更正式与更简洁两个改写版本",
		Input: MediaText, Enabled: true, Builtin: true,
		Stages: []FlowStage{{ID: "rewrite", Steps: []FlowStep{
			{ID: "formal", Name: "更正式", Block: "rewrite", Config: map[string]any{"style_index": 0}},
			{ID: "concise", Name: "更简洁", Block: "rewrite", Config: map[string]any{"style_index": 1}},
		}}},
	},
	{
		ID: "builtin.translate", Name: "快捷翻译", Description: "将输入文本翻译为当前目标语言",
		Input: MediaText, Enabled: true, Builtin: true,
		Stages: []FlowStage{{ID: "main", Steps: []FlowStep{
			{ID: "translate", Name: "翻译", Block: "translate"},
		}}},
	},
	{
		ID: "builtin.rewrite", Name: "风格重排", Description: "按所选风格或自定义指令改写文本",
		Input: MediaText, Enabled: true, Builtin: true,
		Stages: []FlowStage{{ID: "main", Steps: []FlowStep{
			{ID: "rewrite", Name: "重排", Block: "rewrite"},
		}}},
	},
}

// AllFlows returns built-in flows, then user flows, then legacy templates
// mapped as one-step flows where their IDs do not collide with a flow.
func AllFlows(customFlows []Flow, customTemplates []Template) []Flow {
	out := copyFlows(BuiltinFlows)
	seen := map[string]bool{}
	for _, f := range out {
		seen[f.ID] = true
	}
	for _, f := range customFlows {
		if f.Builtin || strings.HasPrefix(f.ID, "builtin.") || seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		out = append(out, copyFlow(f))
	}
	for _, t := range AllTemplates(customTemplates) {
		if t.ID == "" || seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		out = append(out, TemplateToFlow(t))
	}
	return out
}
