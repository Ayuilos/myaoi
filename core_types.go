package main

import core "github.com/ayuilos/myaoi/internal/core"

// Shell-side aliases for core value types. They exist only so the desktop
// shell and its tests read naturally; all behavior is implemented in
// internal/core, never duplicated here.
type (
	config      = core.Config
	provider    = core.Provider
	template    = core.Template
	chatRequest = core.ChatRequest
	modelOption = core.ModelOption
	appInfo     = core.AppInfo
)

const (
	kindWorkbuddy  = core.KindWorkbuddy
	kindDeepseek   = core.KindDeepseek
	kindQwen       = core.KindQwen
	kindOpenRouter = core.KindOpenRouter
	kindOpenAI     = core.KindOpenAI
	kindAnthropic  = core.KindAnthropic
	kindGemini     = core.KindGemini
	kindCustom     = core.KindCustom

	groupCN     = core.GroupCN
	groupGlobal = core.GroupGlobal
	groupCustom = core.GroupCustom

	ocrSystem = core.OCRSystem
	ocrAI     = core.OCRAI

	defaultPanelShortcut = core.DefaultPanelShortcut
	defaultOCRShortcut   = core.DefaultOCRShortcut

	wbAPI      = core.WorkBuddyAPI
	wbKeysPage = core.WBKeysPage

	ocrPrompt           = core.OCRPrompt
	templateDraftPrompt = core.TemplateDraftPrompt
)

var (
	providerKinds   = core.ProviderKinds
	targetLanguages = core.TargetLanguages
	rewriteStyles   = core.RewriteStyles
	themeLabels     = core.ThemeLabels
	fontSizeLabels  = core.FontSizeLabels
	templateVars    = core.TemplateVars

	errNoAPIKey      = core.ErrNoAPIKey
	errNoModel       = core.ErrNoModel
	errNoProvider    = core.ErrNoProvider
	errTemplateDraft = core.ErrTemplateDraft
)

func defaultConfig() config                              { return core.DefaultConfig() }
func kindName(kind string) string                        { return core.KindName(kind) }
func kindBaseURL(kind string) string                     { return core.KindBaseURL(kind) }
func validateBaseURL(raw string) error                   { return core.ValidateBaseURL(raw) }
func allTemplates(ts []template) []template              { return core.AllTemplates(ts) }
func filterTemplates(ts []template, q string) []template { return core.FilterTemplates(ts, q) }
