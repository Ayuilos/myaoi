package core

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Template is a prompt the user runs on text. Prompt may use {{text}},
// {{target_lang}} and {{source_lang}}: with {{text}} it is the whole
// message to the model, without it the instructions the text follows.
type Template struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Prompt      string `json:"prompt"`
	// Provider is the ID of the provider to run it with, "" the default.
	Provider string `json:"provider,omitempty"`
	Builtin  bool   `json:"-"`
}

// BuiltinTemplates are the templates every installation has.
var BuiltinTemplates = []Template{
	{ID: "builtin.academic", Name: "学术润色翻译", Description: "保持术语准确，转为地道的学术表达", Builtin: true,
		Prompt: "Translate the text into {{target_lang}} as polished academic writing. Keep technical terms accurate and consistent, use a formal register, preserve paragraph breaks and line breaks, and keep citations, formulas and numbers unchanged. Output only the translation.\n\n{{text}}"},
	{ID: "builtin.email", Name: "中英邮件改写", Description: "将口语草稿转为礼貌清晰的商务邮件", Builtin: true,
		Prompt: "Rewrite the draft below as a polite, clear business email in the same language as the draft, with a subject line, a greeting, short paragraphs and a sign-off. Output only the email.\n\n{{text}}"},
	{ID: "builtin.points", Name: "提炼核心要点", Description: "提取 3–5 条结构化要点摘要", Builtin: true,
		Prompt: "Summarize the text below as 3 to 5 concise bullet points in {{target_lang}}, most important first. Output only the bullet points.\n\n{{text}}"},
}

// TemplateVars are the variables a template may use, as the editor inserts
// them.
var TemplateVars = []string{"{{text}}", "{{target_lang}}", "{{source_lang}}"}

// Render returns the system and user messages of t run on text.
func (t Template) Render(text, target string) (system, user string) {
	r := strings.NewReplacer("{{target_lang}}", target, "{{source_lang}}", "the language of the text")
	if strings.Contains(t.Prompt, "{{text}}") {
		return "", strings.ReplaceAll(r.Replace(t.Prompt), "{{text}}", text)
	}
	return r.Replace(t.Prompt), text
}

// AllTemplates returns the built-in templates, then the user's.
func AllTemplates(custom []Template) []Template {
	out := append([]Template{}, BuiltinTemplates...)
	return append(out, custom...)
}

// FilterTemplates returns the templates whose name or description has q.
func FilterTemplates(ts []Template, q string) []Template {
	q = strings.ToLower(strings.TrimSpace(q))
	var out []Template
	for _, t := range ts {
		if q == "" || strings.Contains(strings.ToLower(t.Name), q) || strings.Contains(strings.ToLower(t.Description), q) {
			out = append(out, t)
		}
	}
	return out
}

// TemplateDraftPrompt asks a model to write a template for a request.
const TemplateDraftPrompt = `You write prompt templates for a desktop text tool. The user describes what the template should do. Reply with a JSON object only, no Markdown fence, with the fields:
"name": a short name in the user's language (at most 12 characters for Chinese),
"description": one short sentence in the user's language,
"prompt": the prompt, in English unless the user asks otherwise, which must contain {{text}} where the user's text goes and may use {{target_lang}} for the target language. The prompt must tell the model to output only the result.`

// ParseTemplateDraft reads the JSON a model wrote for TemplateDraftPrompt.
func ParseTemplateDraft(reply string) (Template, error) {
	s := strings.TrimSpace(reply)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	if i, j := strings.Index(s, "{"), strings.LastIndex(s, "}"); i >= 0 && j > i {
		s = s[i : j+1]
	}
	var t Template
	if err := json.Unmarshal([]byte(s), &t); err != nil {
		return Template{}, ErrTemplateDraft
	}
	if strings.TrimSpace(t.Prompt) == "" {
		return Template{}, ErrTemplateDraft
	}
	if !strings.Contains(t.Prompt, "{{text}}") {
		t.Prompt = strings.TrimRight(t.Prompt, "\n") + "\n\n{{text}}"
	}
	return t, nil
}

// TargetLanguages is the built-in target language list. Together with
// Config.CustomTargetLanguages it forms the closed whitelist validated before
// interpolating into prompts.
var TargetLanguages = []string{"简体中文", "繁體中文", "English", "日本語", "한국어", "Français", "Deutsch", "Español"}

// ErrInvalidCustomTargetLang is returned when a user-supplied custom target
// language name fails safety validation (empty, too long, control characters,
// or prompt-injection punctuation).
var ErrInvalidCustomTargetLang = errors.New("目标语言名称不合法：仅支持 1–40 字的语言名称，不能包含换行或特殊控制符号")

// ValidateCustomTargetLang normalizes and validates a user-supplied custom
// target language name so it is safe to interpolate into prompts.
func ValidateCustomTargetLang(raw string) (string, error) {
	lang := strings.TrimSpace(raw)
	if lang == "" {
		return "", ErrInvalidCustomTargetLang
	}
	if utf8.RuneCountInString(lang) > 40 {
		return "", ErrInvalidCustomTargetLang
	}
	hasLetter := false
	for _, r := range lang {
		if unicode.IsControl(r) {
			return "", ErrInvalidCustomTargetLang
		}
		if unicode.IsLetter(r) {
			hasLetter = true
			continue
		}
		if unicode.IsMark(r) || unicode.IsDigit(r) || r == ' ' {
			continue
		}
		switch r {
		case '-', '(', ')', '/', '·', '（', '）':
			continue
		default:
			return "", ErrInvalidCustomTargetLang
		}
	}
	if !hasLetter {
		return "", ErrInvalidCustomTargetLang
	}
	return lang, nil
}

// AllTargetLanguages returns the built-in TargetLanguages followed by valid,
// deduplicated custom target languages.
func AllTargetLanguages(custom []string) []string {
	out := append([]string(nil), TargetLanguages...)
	seen := make(map[string]bool, len(out)+len(custom))
	for _, x := range out {
		seen[strings.ToLower(x)] = true
	}
	for _, raw := range custom {
		lang, err := ValidateCustomTargetLang(raw)
		if err != nil {
			continue
		}
		key := strings.ToLower(lang)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, lang)
	}
	return out
}

// ValidTargetLang reports whether lang is in the built-in TargetLanguages.
func ValidTargetLang(lang string) bool {
	for _, x := range TargetLanguages {
		if x == lang {
			return true
		}
	}
	return false
}

// RewriteStyle is one rewrite the panel offers, an instruction.
type RewriteStyle struct{ Name, Instruction string }

// RewriteStyles are the panel's preset rewrite styles.
var RewriteStyles = []RewriteStyle{
	{"更正式", "Make it more formal and professional."},
	{"更简洁", "Make it shorter and more concise, dropping filler while keeping every fact."},
	{"更友好", "Make it warmer and friendlier."},
	{"改成邮件", "Turn it into a well-structured email with a greeting and a sign-off."},
	{"改成要点", "Turn it into a concise bulleted list of its key points."},
}

// TranslatePrompt returns the translation instructions for target. Target
// must already have been validated against TargetLanguages.
func TranslatePrompt(target string) string {
	return "You are a professional translator. Translate the user's text into " + target + ". " +
		"If the text is already in " + target + ", translate it into English instead. " +
		"Strictly preserve paragraph breaks, blank lines, list items, headings, and intentional line breaks — do not merge separate paragraphs or distinct lines into a single block. " +
		"Also preserve the meaning, tone, formatting, Markdown, code, and URLs. " +
		"Output only the translation, with no explanations or notes."
}

// ReleaseNotesTranslatePrompt returns instructions for translating software
// release notes Markdown faithfully into target without flipping languages
// when the notes are already written in target.
func ReleaseNotesTranslatePrompt(target string) string {
	return "You are a professional software localization translator. Translate the software release notes below faithfully into " + target + ". " +
		"If the release notes are already in " + target + ", keep them in natural, idiomatic " + target + " without switching to another language. " +
		"Strictly preserve all Markdown structure: headings (#, ##, ###), bullet and numbered lists, nested indentation, bold/italic emphasis, inline `code`, fenced code blocks, links, version numbers, file paths, CLI commands, and keyboard shortcuts (such as ⌥M, ⌘C, Ctrl+C). " +
		"Use clear, natural phrasing suitable for end users. Output only the translated Markdown with no wrapping code fences, preamble, or commentary."
}

// ReleaseNotesSummaryPrompt returns instructions for distilling software
// release notes into 3–6 concise, plain-language user highlights in target.
func ReleaseNotesSummaryPrompt(target string) string {
	return "You are a helpful product release editor. Summarize the software release notes below in " + target + " as 3 to 6 concise, easy-to-read Markdown bullet points (`- **Highlight**: plain-language explanation`). " +
		"Translate low-level OS, API, or engineering jargon into clear everyday benefits for normal users, while keeping product feature names, version numbers, and keyboard shortcuts accurate. " +
		"Focus on what actually improved or got fixed for users. Output only the Markdown bullet list with no preamble or closing notes."
}

// RewritePrompt returns the instructions of a rewrite: instruction is a
// style's, or the user's own.
func RewritePrompt(instruction string) string {
	return "You rewrite text. Rewrite the user's text as follows: " + instruction + " " +
		"Keep its meaning, its facts, its paragraph breaks and line breaks (unless the instruction asks to restructure), and its original language unless told otherwise. " +
		"Keep Markdown, code, URLs and names unchanged. Output only the rewritten text, with no explanations."
}

// OCRPrompt asks a vision model for a verbatim transcription.
const OCRPrompt = "Transcribe all the text in this image faithfully in reading order. Preserve paragraphs (separate distinct paragraphs with a blank line), headings, lists, code blocks, and intentional line breaks. Do not merge separate paragraphs into one block. Output only the text, with no comments. If there is no text, output nothing."

// ErrTemplateDraft is the user-visible failure of AI template drafting.
var ErrTemplateDraft = errors.New("AI 没有返回可用的模板，请换个说法再试")
