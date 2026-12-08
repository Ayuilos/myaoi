package main

// Modes of the panel, in the order its capsules show them.
const (
	modeTranslate = iota
	modeRewrite
	modeOCR
	modeTemplates
	modeFlows = modeTemplates
)

var modeLabels = []string{"翻译", "重排", "截图识别", "流水线"}
