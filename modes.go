package main

// Default slot indexes for the out-of-the-box 4-slot layout, preserved as
// convenience aliases for tests and index-based navigation.
const (
	modeTranslate = iota
	modeRewrite
	modeOCR
	modeTemplates
	modeFlows = modeTemplates
	modeCount = 4
)
