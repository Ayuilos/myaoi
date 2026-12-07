package main

import (
	"strings"
)

// template is a prompt the user runs on text. Prompt may use {{text}},
// {{target_lang}} and {{source_lang}}: with {{text}} it is the whole
// message to the model, without it the instructions the text follows.
type template struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Prompt      string `json:"prompt"`
	// Provider is the ID of the provider to run it with, "" the default.
	Provider string `json:"provider,omitempty"`
	Builtin  bool   `json:"-"`
}

var builtinTemplates = []template{
	{ID: "builtin.academic", Name: "学术润色翻译", Description: "保持术语准确，转为地道的学术表达", Builtin: true,
		Prompt: "Translate the text into {{target_lang}} as polished academic writing. Keep technical terms accurate and consistent, use a formal register, and keep citations, formulas and numbers unchanged. Output only the translation.\n\n{{text}}"},
	{ID: "builtin.email", Name: "中英邮件改写", Description: "将口语草稿转为礼貌清晰的商务邮件", Builtin: true,
		Prompt: "Rewrite the draft below as a polite, clear business email in the same language as the draft, with a subject line, a greeting, short paragraphs and a sign-off. Output only the email.\n\n{{text}}"},
	{ID: "builtin.points", Name: "提炼核心要点", Description: "提取 3–5 条结构化要点摘要", Builtin: true,
		Prompt: "Summarize the text below as 3 to 5 concise bullet points in {{target_lang}}, most important first. Output only the bullet points.\n\n{{text}}"},
}

// templateVars are the variables a template may use, as the editor inserts
// them.
var templateVars = []string{"{{text}}", "{{target_lang}}", "{{source_lang}}"}

// render returns the system and user messages of t run on text.
func (t template) render(text, target string) (system, user string) {
	r := strings.NewReplacer("{{target_lang}}", target, "{{source_lang}}", "the language of the text")
	if strings.Contains(t.Prompt, "{{text}}") {
		return "", strings.ReplaceAll(r.Replace(t.Prompt), "{{text}}", text)
	}
	return r.Replace(t.Prompt), text
}

// allTemplates returns the built-in templates, then the user's.
func allTemplates(custom []template) []template {
	return append(append([]template{}, builtinTemplates...), custom...)
}

// filterTemplates returns the templates whose name or description has q.
func filterTemplates(ts []template, q string) []template {
	q = strings.ToLower(strings.TrimSpace(q))
	var out []template
	for _, t := range ts {
		if q == "" || strings.Contains(strings.ToLower(t.Name), q) || strings.Contains(strings.ToLower(t.Description), q) {
			out = append(out, t)
		}
	}
	return out
}

// templateDraftPrompt asks a model to write a template for a request.
const templateDraftPrompt = `You write prompt templates for a desktop text tool. The user describes what the template should do. Reply with a JSON object only, no Markdown fence, with the fields:
"name": a short name in the user's language (at most 12 characters for Chinese),
"description": one short sentence in the user's language,
"prompt": the prompt, in English unless the user asks otherwise, which must contain {{text}} where the user's text goes and may use {{target_lang}} for the target language. The prompt must tell the model to output only the result.`

// parseTemplateDraft reads the JSON a model wrote for templateDraftPrompt.
func parseTemplateDraft(reply string) (template, error) {
	s := strings.TrimSpace(reply)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	if i, j := strings.Index(s, "{"), strings.LastIndex(s, "}"); i >= 0 && j > i {
		s = s[i : j+1]
	}
	var t template
	if err := jsonUnmarshal([]byte(s), &t); err != nil {
		return template{}, errTemplateDraft
	}
	if strings.TrimSpace(t.Prompt) == "" {
		return template{}, errTemplateDraft
	}
	if !strings.Contains(t.Prompt, "{{text}}") {
		t.Prompt = strings.TrimRight(t.Prompt, "\n") + "\n\n{{text}}"
	}
	return t, nil
}
