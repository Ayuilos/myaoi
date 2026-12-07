package main

import (
	"encoding/json"
	"errors"
)

// Modes of the panel, in the order its capsules show them.
const (
	modeTranslate = iota
	modeRewrite
	modeOCR
	modeTemplates
)

var modeLabels = []string{"翻译", "重排", "截图识别", "模板"}

var targetLanguages = []string{"简体中文", "繁體中文", "English", "日本語", "한국어", "Français", "Deutsch", "Español"}

// rewriteStyles are the rewrites the panel offers, each an instruction.
var rewriteStyles = []struct{ Name, Instruction string }{
	{"更正式", "Make it more formal and professional."},
	{"更简洁", "Make it shorter and more concise, dropping filler while keeping every fact."},
	{"更友好", "Make it warmer and friendlier."},
	{"改成邮件", "Turn it into a well-structured email with a greeting and a sign-off."},
	{"改成要点", "Turn it into a concise bulleted list of its key points."},
}

func translatePrompt(target string) string {
	return "You are a professional translator. Translate the user's text into " + target + ". " +
		"If the text is already in " + target + ", translate it into English instead. " +
		"Preserve the meaning, tone, formatting, Markdown, code, URLs and line breaks. " +
		"Output only the translation, with no explanations or notes."
}

// rewritePrompt returns the instructions of a rewrite: instruction is a
// style's, or the user's own.
func rewritePrompt(instruction string) string {
	return "You rewrite text. Rewrite the user's text as follows: " + instruction + " " +
		"Keep its meaning, its facts and its original language unless told otherwise. " +
		"Keep Markdown, code, URLs and names unchanged. Output only the rewritten text, with no explanations."
}

const ocrPrompt = "Transcribe all the text in this image exactly as written, keeping its line breaks and reading order. Output only the text, with no comments. If there is no text, output nothing."

var errTemplateDraft = errors.New("AI 没有返回可用的模板，请换个说法再试")

func jsonUnmarshal(data []byte, v any) error { return json.Unmarshal(data, v) }
