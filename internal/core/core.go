package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// User-visible error sentinels. Their Chinese text is part of the UI's
// compatibility contract and must not change casually.
var (
	ErrNoAPIKey             = errors.New("还没有填写 API Key，请先打开设置")
	ErrNoModel              = errors.New("还没有选择模型，请先打开设置")
	ErrNoProvider           = errors.New("还没有配置 AI 服务商，请先打开设置")
	ErrEmptyOCR             = errors.New("没有在截图里找到文字")
	ErrHTTPBlockDisabled    = errors.New("外部 HTTP 模块未开启，请在「设置 › 高级 › Danger Zone」中手动启用")
	ErrCommandBlockDisabled = errors.New("本机命令模块未开启，请在「设置 › 高级 › Danger Zone」中手动启用")
	ErrFlowNotFound             = errors.New("流水线不存在")
	ErrProviderNotFound         = errors.New("服务商不存在")
	ErrKeepOneProvider          = errors.New("至少保留一个服务商")
	ErrExternalHistoryDisabled  = errors.New("外部历史读取未开启，请在「设置 › 高级 › 外部 CLI / Agent 集成」中开启")
	ErrExternalLayoutDisabled   = errors.New("外部工作台布局与语言编排未开启，请在「设置 › 高级 › 外部 CLI / Agent 集成」中开启")
	ErrExternalElevatedDisabled = errors.New("外部触发高阶流水线未授权，请在「设置 › 高级」及该流水线编辑页中同时开启")
	ErrExternalDesktopDisabled  = errors.New("外部桌面交互联动未开启，请在「设置 › 高级 › 外部 CLI / Agent 集成」中开启")
)

// SaveAPIKeyError wraps an underlying secret-store error when persisting an API key.
type SaveAPIKeyError struct{ Err error }

func (e *SaveAPIKeyError) Error() string { return fmt.Sprintf("保存 API Key 失败：%v", e.Err) }
func (e *SaveAPIKeyError) Unwrap() error { return e.Err }

type SystemOCRFunc func(ctx context.Context, png []byte) (string, error)
type BarcodeDetectorFunc func(ctx context.Context, png []byte) ([]Barcode, error)
type SystemRichOCRFunc func(ctx context.Context, png []byte) (string, []Barcode, error)
type StreamFunc func(ctx context.Context, req ChatRequest, onDelta func(string)) error
type FetchModelsFunc func(ctx context.Context, p Provider, apiKey string) ([]ModelOption, error)

// Options injects every platform capability the otherwise pure-standard-library
// core needs. DataDir empty means pure memory mode: no config.json and no
// session-*.enc files are read or written.
type Options struct {
	DataDir        string
	Secrets        SecretStore
	HTTPClient     *http.Client
	SystemOCR      SystemOCRFunc
	DetectBarcodes BarcodeDetectorFunc
	SystemRichOCR  SystemRichOCRFunc
	Speak          SpeakFunc
	AuthLog        io.Writer

	// Test seams; non-nil replaces the default network implementation.
	Stream            StreamFunc
	FetchModels       FetchModelsFunc
	WorkBuddyEndpoint string
	DisableDiscovery  bool
	DisableCatalog    bool
	CatalogURL        string
}

// AuthState: "key" | "session" | "keyless" | "none".
type ProviderStatus struct {
	Provider    Provider
	AuthState   string
	HasKey      bool
	MaskedKey   string
	AccountName string
	Usable      bool
	BadgeText   string
}

// Snapshot is an immutable deep copy of the core state at one moment.
type Snapshot struct {
	Rev       uint64
	Config    Config
	Providers []ProviderStatus
	Templates []Template  // built-ins first, then user templates
	Flows     []Flow      // user custom flows & legacy custom templates first, then grouped built-ins
	Blocks    []BlockSpec // the live block registry, deeply copied
}

type RunResult struct {
	Text          string
	Label         string
	ProviderID    string
	Elapsed       time.Duration
	MaskedCount   int
	MaskedItems   []PrivacyMaskItem `json:"-"`
	MaskedInput   string            `json:"-"`
	SentImageToAI bool              `json:"-"`
}

type TranslateRequest struct {
	Text       string
	TargetLang string
	ProviderID string
	Source     SourceContext
}

type RewriteRequest struct {
	Text              string
	StyleIndex        int
	CustomInstruction string
	ProviderID        string
	Source            SourceContext
}

type TemplateRequest struct {
	TemplateID string
	Inline     *Template
	Text       string
	TargetLang string
	Source     SourceContext
}

// ReleaseNotesMode selects how the in-app updater asks AI to render release notes.
type ReleaseNotesMode string

const (
	ReleaseNotesTranslate ReleaseNotesMode = "translate"
	ReleaseNotesSummary   ReleaseNotesMode = "summary"
)

// ReleaseNotesRequest translates or summarizes Markdown release notes for the
// native update window without recording entries into the user's daily history.
type ReleaseNotesRequest struct {
	Markdown   string
	Version    string
	TargetLang string
	Mode       ReleaseNotesMode
}

// Workspace is the safe work surface: the panel uses it today, and a future
// CLI, socket service or MCP adapter can expose it without gaining access to
// the trust-root operations of Admin.
type Workspace interface {
	Snapshot() Snapshot
	Subscribe(fn func(Snapshot)) (unsubscribe func())

	Translate(ctx context.Context, req TranslateRequest, onDelta func(string)) (RunResult, error)
	Rewrite(ctx context.Context, req RewriteRequest, onDelta func(string)) (RunResult, error)
	RunTemplate(ctx context.Context, req TemplateRequest, onDelta func(string)) (RunResult, error)
	DraftTemplate(ctx context.Context, ask string) (Template, error)
	RecognizeImage(ctx context.Context, png []byte) (string, error)
	RecognizeImageWithSource(ctx context.Context, png []byte, source SourceContext) (string, error)
	RecognizeImageDetail(ctx context.Context, png []byte, source SourceContext) (OCRResult, error)
	RecognizeImageDetailWithProvider(ctx context.Context, png []byte, providerID string, source SourceContext) (OCRResult, error)
	RecognizeImageSystemDetail(ctx context.Context, png []byte, source SourceContext) (OCRResult, error)
	DetectBarcodes(ctx context.Context, png []byte) ([]Barcode, error)
	RecordBarcodeScan(codes []Barcode, png []byte, source SourceContext, elapsed time.Duration)
	SynthesizeSpeech(ctx context.Context, req SynthesizeRequest) (SynthesizeResult, error)
	ListModels(ctx context.Context, providerID string) ([]ModelOption, error)
	ListTTSModels(ctx context.Context, providerID string) ([]TTSModelInfo, error)

	Blocks() []BlockSpec
	SuggestedFlows(source SourceContext, input MediaKind) []Flow
	RunFlow(ctx context.Context, req FlowRequest, onEvent func(FlowEvent)) (FlowResult, error)
	ValidateFlow(f Flow) error
	SaveFlow(f Flow) (Flow, error)
	DeleteFlow(id string) error
	MoveFlow(id string, delta int) error
	DraftFlow(ctx context.Context, ask string, current *Flow) (Flow, error)
	DraftFlowWithSource(ctx context.Context, ask string, current *Flow, source SourceContext) (Flow, error)

	SaveTemplate(t Template) (Template, error)
	DeleteTemplate(id string) error
	SetTargetLang(lang string) error
	SetAppearance(theme, fontSize int) error
	UpdateAppearance(req AppearanceUpdate) error
	SaveCustomTheme(t CustomTheme) (CustomTheme, error)
	DeleteCustomTheme(id string) error
	DraftTheme(ctx context.Context, ask string) (ThemeDraft, error)
	DraftThemeWithSource(ctx context.Context, ask string, source SourceContext) (ThemeDraft, error)
	DismissFreeNotice() error
}

// ExternalLayout describes the workspace layout and language settings exposed
// to local CLI/MCP when layout inspection or orchestration is used.
type ExternalLayout struct {
	TargetLang            string      `json:"targetLang"`
	TargetLanguages       []string    `json:"targetLanguages"`
	CustomTargetLanguages []string    `json:"customTargetLanguages,omitempty"`
	OCRFlowID             string      `json:"ocrFlowID"`
	PanelShortcutFlowID   string      `json:"panelShortcutFlowID,omitempty"`
	OCRShortcutFlowID     string      `json:"ocrShortcutFlowID,omitempty"`
	PanelSlots            []PanelSlot `json:"panelSlots"`
}

// ExternalLayoutUpdate applies partial updates to workspace layout and target
// language preferences when ExternalAllowLayout is enabled.
type ExternalLayoutUpdate struct {
	TargetLang            *string      `json:"targetLang,omitempty"`
	CustomTargetLanguages *[]string    `json:"customTargetLanguages,omitempty"`
	OCRFlowID             *string      `json:"ocrFlowID,omitempty"`
	PanelShortcutFlowID   *string      `json:"panelShortcutFlowID,omitempty"`
	OCRShortcutFlowID     *string      `json:"ocrShortcutFlowID,omitempty"`
	PanelSlots            *[]PanelSlot `json:"panelSlots,omitempty"`
}

// ExternalWorkspace extends Workspace with config-gated opt-in capabilities
// used by local IPC adapters. Every extended method enforces the user's
// explicit GUI opt-in flags inside core and never exposes Admin trust-root
// mutations (providers, vault secrets, blocklist, privacy mask, or permission
// switches themselves).
type ExternalWorkspace interface {
	Workspace

	ExternalQueryHistory(q HistoryQuery) ([]HistoryEntry, error)
	ExternalExportHistoryMarkdown(q HistoryQuery) (string, error)
	ExternalGetLayout() ExternalLayout
	ExternalUpdateLayout(req ExternalLayoutUpdate) (ExternalLayout, error)
	ExternalGetTheme() ExternalThemeState
	ExternalUpdateTheme(req AppearanceUpdate) (ExternalThemeState, error)
	ExternalSaveCustomTheme(t CustomTheme, activate bool) (CustomTheme, ExternalThemeState, error)
	ExternalDeleteCustomTheme(id string) (ExternalThemeState, error)
	CanExternalTriggerFlow(f Flow) bool
	ExternalRunSavedFlow(ctx context.Context, flowID string, input FlowInput, pinSystemOCR bool, onEvent func(FlowEvent)) (FlowResult, error)
}

// Admin is the trust-root management surface. Only the native GUI shell may
// hold it; external adapters must never be handed this interface.
type Admin interface {
	Workspace

	AddDefaultProvider() (Provider, error)
	SaveProvider(p Provider, newAPIKey string) (Provider, error)
	SaveOnboardingProvider(p Provider, newAPIKey string) (Provider, error)
	DeleteProvider(id string) error
	SetSceneProviders(textID, ocrID, templateID string) error
	SetSceneAssignments(text, ocr, template SceneTarget) error

	ListDraftModels(ctx context.Context, draft Provider, tempAPIKey string) ([]ModelOption, error)
	TestProvider(ctx context.Context, draft Provider, tempAPIKey string) (RunResult, error)
	DiscoverLocalGateways(ctx context.Context) []LocalGateway
	RefreshCatalog(ctx context.Context) error
	SearchCatalogProviders(query string, limit int) []CatalogProvider
	RecommendedFastModels(kind, catalogID string) []string

	SignInWorkBuddy(ctx context.Context, p Provider, openURL func(string)) (accountName string, err error)
	SignOutWorkBuddy(providerID string) error
	SignInChatGPT(ctx context.Context, p Provider, opts ChatGPTSignInOptions) (accountName string, err error)
	SignOutChatGPT(providerID string) error
	ConnectOpenRouter(ctx context.Context, saveToProviderID string, openURL func(string)) (apiKey string, err error)

	SetBlocklist(apps []string) error
	SetSelectionBehavior(trigger, clipboardFallback bool) error
	SetDynamicIsland(mode string, alwaysShow bool) error
	SetShortcuts(panel, ocr string) error
	SetShortcutTargets(panelFlowID, ocrFlowID string) error
	SetOCREngine(engine string) error
	SetOCRProtocol(protocol string) error
	SetOCRFlow(flowID string) error
	SetTTSSettings(settings TTSSettings) error
	SetTTSCacheEnabled(enabled bool) error
	TTSCacheStats() TTSCacheStats
	ClearTTSCache() error
	SetPanelSlots(slots []PanelSlot) error
	SetPanelPosition(custom bool, x, y int) error
	SetElevatedBlocks(allowExternal, allowSystem bool) error
	ValidateFlowAdmin(f Flow) error
	SaveFlowAdmin(f Flow) (Flow, error)
	RunFlowAdmin(ctx context.Context, req FlowRequest, onEvent func(FlowEvent)) (FlowResult, error)
	SetExternalAPI(enabled bool, allowedProviders []string) error
	SetExternalPermissions(perms ExternalPermissions) error
	SetCustomTargetLanguages(langs []string) error
	GenerateLocalePack(ctx context.Context, req LocaleGenRequest, onProgress func(LocaleGenProgress)) (LocaleGenResult, error)
	TranslateReleaseNotes(ctx context.Context, req ReleaseNotesRequest, onDelta func(string)) (RunResult, error)
	SetBetaUpdates(on bool) error
	SetOnboarded(done bool) error

	ListHistory(q HistoryQuery) []HistoryEntry
	GetHistory(id string) (HistoryEntry, bool)
	HistoryStats() HistoryStats
	SetHistoryStarred(id string, starred bool) error
	DeleteHistory(id string) error
	ClearHistory(filter string) error
	ReadHistoryImage(id string) ([]byte, error)
	ExportHistoryMarkdown(entries []HistoryEntry) string
	SetHistorySettings(s HistorySettings) error
	SubscribeHistory(fn func()) (unsubscribe func())

	SetPrivacyMaskSettings(s PrivacyMaskSettings) error
	PreviewPrivacyMask(text string, s PrivacyMaskSettings) PrivacyMaskPreview
}

// Core is the in-process headless kernel. It implements both Workspace and
// Admin; callers choose the narrower interface they are allowed to see.
type Core struct {
	store            *Store
	engine           *engine
	registry         *BlockRegistry
	flowEngine       *FlowEngine
	history          *historyStore
	catalog          *modelCatalog
	disableDiscovery bool
	discoveryClient  *http.Client
	ttsModelsMu      sync.RWMutex
	ttsModelsCache   map[string][]TTSModelInfo
	ttsCache         *ttsAudioCache
}

var (
	_ Admin             = (*Core)(nil)
	_ ExternalWorkspace = (*Core)(nil)
)

// New opens a core with opts. When opts.DataDir is non-empty it reads
// config.json there; production startup should normally use OpenDataDir,
// which also performs the legacy key and vault migrations in order.
func New(opts Options) (*Core, error) {
	cfg := DefaultConfig()
	if opts.DataDir != "" {
		loaded, _, err := LoadConfig(filepath.Join(opts.DataDir, "config.json"))
		if err != nil {
			return nil, err
		}
		cfg = loaded
	}
	return NewWithConfig(cfg, opts)
}

// NewWithConfig opens a core over cfg. It is primarily useful for tests and
// for embedders that perform their own migration before construction.
func NewWithConfig(cfg Config, opts Options) (*Core, error) {
	cfg.sanitizeAppearance()
	cfg.sanitizeSceneProviders()
	cfg.PanelSlots = sanitizePanelSlots(cfg.PanelSlots, cfg.OCRFlowID, AllFlows(cfg.Flows, cfg.Templates))
	registry := DefaultBlockRegistry()
	store := newStore(cfg, opts.DataDir, opts.Secrets)
	store.blocks = registry.Blocks
	engine := newEngine(store, opts)
	history := newHistoryStore(opts.DataDir)
	_ = history.Prune(cfg)
	catalog := newModelCatalog(opts.DataDir, opts.CatalogURL, opts.HTTPClient, opts.DisableCatalog)
	c := &Core{
		store:            store,
		engine:           engine,
		registry:         registry,
		flowEngine:       newFlowEngine(store, engine, registry, history),
		history:          history,
		catalog:          catalog,
		disableDiscovery: opts.DisableDiscovery,
		discoveryClient:  opts.HTTPClient,
		ttsCache:         newTTSAudioCache(opts.DataDir),
	}
	history.setSecretProvider(c.activeSecretValues)
	engine.setSecretProvider(c.activeSecretValues)
	return c, nil
}

func (c *Core) activeSecretValues() []string {
	if c == nil || c.store == nil || c.store.secrets == nil {
		return nil
	}
	var out []string
	if v, ok := c.store.secrets.(*Vault); ok {
		out = append(out, v.CachedSecretValues()...)
	} else {
		cfg := c.store.Snapshot().Config
		out = make([]string, 0, len(cfg.Providers))
		for _, p := range cfg.Providers {
			if raw, err := c.store.secrets.Get(p.SecretKey()); err == nil {
				if s := strings.TrimSpace(string(raw)); len(s) >= 8 {
					out = append(out, s)
				}
			}
		}
	}
	for _, p := range c.store.Snapshot().Config.Providers {
		if p.Kind == KindChatGPT {
			if sess := c.store.loadCGSession(p); sess != nil {
				for _, tok := range []string{sess.AccessToken, sess.RefreshToken, sess.IDToken} {
					if s := strings.TrimSpace(tok); len(s) >= 8 {
						out = append(out, s)
					}
				}
			}
		}
	}
	return out
}

// OpenDataDir opens the production core rooted at dir, preserving the
// legacy migration order: load config, move the v0 API key in the backing
// credential store, then initialize the vault and migrate loose secrets once.
func OpenDataDir(dir string, backing SecretStore, opts Options) (*Core, error) {
	configPath := filepath.Join(dir, "config.json")
	cfg, migrated, err := LoadConfig(configPath)
	if err != nil {
		return nil, err
	}
	if migrated && backing != nil {
		MigrateLegacyKey(backing)
		cfg.Onboarded = true
	}
	secrets := opts.Secrets
	if backing != nil {
		v := NewVault(backing, VaultFile(configPath))
		MigrateSecretsToVault(v, backing, cfg)
		_ = v.Warm(false)
		secrets = v
	}
	opts.DataDir = dir
	opts.Secrets = secrets
	return NewWithConfig(cfg, opts)
}

func (c *Core) Snapshot() Snapshot { return c.store.Snapshot() }

func (c *Core) Subscribe(fn func(Snapshot)) func() { return c.store.Subscribe(fn) }

func validTarget(lang string) bool { return ValidTargetLang(lang) }

func targetOrDefault(configured, requested string) string {
	if strings.TrimSpace(requested) != "" {
		return requested
	}
	return configured
}

// ErrInvalidTargetLang is returned when a target language is not in the
// configured whitelist (built-in or user-configured custom target languages).
var ErrInvalidTargetLang = errors.New("目标语言不在支持列表中")

var errInvalidTargetLang = ErrInvalidTargetLang

func validateTargetLang(lang string) error {
	if !validTarget(lang) {
		return errInvalidTargetLang
	}
	return nil
}

// Translate runs a translation request.
func (c *Core) Translate(ctx context.Context, req TranslateRequest, onDelta func(string)) (RunResult, error) {
	cfg := c.store.Snapshot().Config
	target := targetOrDefault(cfg.TargetLang, req.TargetLang)
	if !cfg.ValidTargetLang(target) {
		return RunResult{}, errInvalidTargetLang
	}
	prompt := TranslatePrompt(target)
	var (
		p     Provider
		ok    bool
		res   RunResult
		err   error
		start = time.Now()
	)
	if req.ProviderID != "" {
		p, ok = cfg.Provider(req.ProviderID)
		res, err = c.engine.run(ctx, req.ProviderID, prompt, req.Text, nil, "译文 · "+target, onDelta)
	} else {
		p, ok = cfg.SceneProvider("text")
		if !ok {
			return RunResult{Label: "译文 · " + target, ProviderID: cfg.TextProvider}, ErrNoProvider
		}
		res, err = c.engine.runWithProvider(ctx, p, "", prompt, req.Text, nil, "译文 · "+target, onDelta)
	}
	kind := HistoryKindTranslate
	if req.Source.Origin == OriginExternal {
		kind = HistoryKindExternal
	}
	c.recordDirectCall(cfg, kind, "快捷翻译", "builtin.translate", target, req.Source, p, "translate", "翻译", req.Text, prompt, res.Text, nil, false, time.Since(start), err)
	return res, err
}

// TranslateReleaseNotes translates or summarizes release-notes Markdown for the
// native update window using the configured text provider. It intentionally
// skips privacy masking and does NOT write entries to the user's daily history.
func (c *Core) TranslateReleaseNotes(ctx context.Context, req ReleaseNotesRequest, onDelta func(string)) (RunResult, error) {
	md := strings.TrimSpace(req.Markdown)
	if md == "" {
		return RunResult{}, nil
	}
	cfg := c.store.Snapshot().Config
	rawTarget := strings.TrimSpace(req.TargetLang)
	if rawTarget == "" {
		rawTarget = cfg.TargetLang
	}
	target, err := ValidateCustomTargetLang(rawTarget)
	if err != nil {
		return RunResult{}, err
	}
	p, ok := cfg.SceneProvider("text")
	if !ok {
		return RunResult{ProviderID: cfg.TextProvider}, ErrNoProvider
	}
	prompt := ReleaseNotesTranslatePrompt(target)
	label := "更新日志翻译 · " + target
	if req.Mode == ReleaseNotesSummary {
		prompt = ReleaseNotesSummaryPrompt(target)
		label = "更新日志摘要 · " + target
	}
	temp := 0.2
	return c.engine.runWithProviderOpts(ctx, p, "", prompt, md, nil, label, true, &temp, onDelta)
}

// Rewrite runs a rewrite request.
func (c *Core) Rewrite(ctx context.Context, req RewriteRequest, onDelta func(string)) (RunResult, error) {
	cfg := c.store.Snapshot().Config
	if req.StyleIndex < 0 || req.StyleIndex > len(RewriteStyles) {
		return RunResult{}, errors.New("重排风格不在支持列表中")
	}
	instruction := ""
	label := ""
	if req.StyleIndex < len(RewriteStyles) {
		style := RewriteStyles[req.StyleIndex]
		instruction = style.Instruction
		label = "重排结果 · " + style.Name
	} else {
		instruction = strings.TrimSpace(req.CustomInstruction)
		if instruction == "" {
			instruction = "Improve its clarity and structure."
		}
		label = "重排结果 · 自定义"
	}
	prompt := RewritePrompt(instruction)
	var (
		p     Provider
		ok    bool
		res   RunResult
		err   error
		start = time.Now()
	)
	if req.ProviderID != "" {
		p, ok = cfg.Provider(req.ProviderID)
		res, err = c.engine.run(ctx, req.ProviderID, prompt, req.Text, nil, label, onDelta)
	} else {
		p, ok = cfg.SceneProvider("text")
		if !ok {
			return RunResult{Label: label, ProviderID: cfg.TextProvider}, ErrNoProvider
		}
		res, err = c.engine.runWithProvider(ctx, p, "", prompt, req.Text, nil, label, onDelta)
	}
	kind := HistoryKindRewrite
	if req.Source.Origin == OriginExternal {
		kind = HistoryKindExternal
	}
	c.recordDirectCall(cfg, kind, label, "builtin.rewrite", "", req.Source, p, "rewrite", "重排", req.Text, prompt, res.Text, nil, false, time.Since(start), err)
	return res, err
}

// RunTemplate runs a saved template or an unsaved inline draft.
func (c *Core) RunTemplate(ctx context.Context, req TemplateRequest, onDelta func(string)) (RunResult, error) {
	cfg := c.store.Snapshot().Config
	target := targetOrDefault(cfg.TargetLang, req.TargetLang)
	if !cfg.ValidTargetLang(target) {
		return RunResult{}, errInvalidTargetLang
	}
	var t Template
	if req.Inline != nil {
		t = *req.Inline
		if strings.TrimSpace(t.Prompt) == "" {
			return RunResult{}, errors.New("请填写提示词正文")
		}
	} else {
		ts := AllTemplates(cfg.Templates)
		i := slices.IndexFunc(ts, func(x Template) bool { return x.ID == req.TemplateID })
		if i < 0 {
			return RunResult{}, errors.New("模板不存在")
		}
		t = ts[i]
	}
	system, user := t.Render(req.Text, target)
	label := t.Name
	if label == "" {
		label = "模板试跑"
	}
	var (
		p     Provider
		ok    bool
		res   RunResult
		err   error
		start = time.Now()
	)
	if t.Provider != "" {
		p, ok = cfg.Provider(t.Provider)
		res, err = c.engine.run(ctx, t.Provider, system, user, nil, label, onDelta)
	} else {
		p, ok = cfg.SceneProvider("text")
		if !ok {
			return RunResult{Label: label, ProviderID: cfg.TextProvider}, ErrNoProvider
		}
		res, err = c.engine.runWithProvider(ctx, p, "", system, user, nil, label, onDelta)
	}
	kind := HistoryKindFlow
	if req.Source.Origin == OriginExternal {
		kind = HistoryKindExternal
	}
	promptSummary := system
	if promptSummary == "" {
		promptSummary = t.Prompt
	}
	c.recordDirectCall(cfg, kind, label, t.ID, target, req.Source, p, "prompt", label, req.Text, promptSummary, res.Text, nil, false, time.Since(start), err)
	return res, err
}

// DraftTemplate asks the template provider to draft a template.
func (c *Core) DraftTemplate(ctx context.Context, ask string) (Template, error) {
	ask = strings.TrimSpace(ask)
	if ask == "" {
		return Template{}, errors.New("先描述一下模板要做什么")
	}
	cfg := c.store.Snapshot().Config
	p, ok := cfg.SceneProvider("template")
	if !ok {
		return Template{}, ErrNoProvider
	}
	start := time.Now()
	result, err := c.engine.runWithProvider(ctx, p, "", TemplateDraftPrompt, ask, nil, "模板草稿", nil)
	if err != nil {
		c.recordDirectCall(cfg, HistoryKindSystem, "AI 生成模板草稿", "", "", SourceContext{AppName: "设置", Origin: "system"}, p, "draft", "模板草稿", ask, TemplateDraftPrompt, result.Text, nil, false, time.Since(start), err)
		return Template{}, err
	}
	draft, perr := ParseTemplateDraft(result.Text)
	c.recordDirectCall(cfg, HistoryKindSystem, "AI 生成模板草稿", "", "", SourceContext{AppName: "设置", Origin: "system"}, p, "draft", "模板草稿", ask, TemplateDraftPrompt, result.Text, nil, false, time.Since(start), perr)
	return draft, perr
}

// RecognizeImage reads text from a PNG offline first, falling back to the
// configured vision model where the platform OCR is unavailable.
func (c *Core) RecognizeImage(ctx context.Context, png []byte) (string, error) {
	return c.RecognizeImageWithSource(ctx, png, SourceContext{Origin: OriginCapture})
}

// RecognizeImageWithSource reads text from a PNG while recording the caller's
// SourceContext (tagging OriginExternal requests as HistoryKindExternal).
func (c *Core) RecognizeImageWithSource(ctx context.Context, png []byte, source SourceContext) (string, error) {
	res, err := c.RecognizeImageDetail(ctx, png, source)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(res.Text) != "" {
		return res.Text, nil
	}
	if len(res.Codes) > 0 {
		return JoinBarcodePayloads(res.Codes), nil
	}
	return "", nil
}

// DetectBarcodes runs strictly offline 2D matrix code decoding on png without
// making any network requests or writing a history record.
func (c *Core) DetectBarcodes(ctx context.Context, png []byte) ([]Barcode, error) {
	return c.engine.detectLocalBarcodes(ctx, png)
}

// RecognizeImageSystemDetail runs strictly offline system OCR + 2D barcode
// decoding without invoking any remote AI provider. When system OCR is
// unsupported and no 2D codes are found, it returns errors.ErrUnsupported
// without writing a history record so callers may cleanly fall back or reject.
func (c *Core) RecognizeImageSystemDetail(ctx context.Context, png []byte, source SourceContext) (OCRResult, error) {
	if source.Origin == "" {
		source.Origin = OriginCapture
	}
	cfg := c.store.Snapshot().Config
	start := time.Now()
	res, _, recordedPrompt, err := c.engine.recognizeRichWithSource(ctx, png, "system", "", OCRProtocolAuto)
	res.Elapsed = time.Since(start)
	if errors.Is(err, errors.ErrUnsupported) && len(res.Codes) == 0 {
		return res, err
	}
	var p Provider
	if strings.TrimSpace(res.Text) == "" && len(res.Codes) > 0 {
		p = Provider{Name: systemOCRName(), Model: "local-barcode"}
	} else {
		p = Provider{Name: systemOCRName(), Model: "system-ocr"}
	}
	kind := HistoryKindOCR
	if source.Origin == OriginExternal {
		kind = HistoryKindExternal
	}
	histText := res.Text
	if strings.TrimSpace(histText) == "" && len(res.Codes) > 0 {
		histText = JoinBarcodePayloads(res.Codes)
	}
	histImg := png
	if BarcodeContainsSensitiveSecret(res.Codes) {
		histImg = nil
	} else if cfg.HistorySaveScreenshots && len(histImg) > 0 && len(res.Codes) == 0 && c.engine.detectBarcodes != nil {
		probeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if probed, perr := c.engine.detectBarcodes(probeCtx, histImg); perr == nil && BarcodeContainsSensitiveSecret(probed) {
			histImg = nil
		}
		cancel()
	}
	c.recordDirectCall(cfg, kind, "截图识别", "", "", source, p, "ocr", "视觉 OCR", histText, recordedPrompt, histText, histImg, false, res.Elapsed, err)
	return res, err
}

// RecognizeImageDetail reads text and decodes any 2D matrix codes from png,
// short-circuiting locally for dominant QR codes without uploading to cloud AI.
func (c *Core) RecognizeImageDetail(ctx context.Context, png []byte, source SourceContext) (OCRResult, error) {
	return c.RecognizeImageDetailWithProvider(ctx, png, "", source)
}

// RecognizeImageDetailWithProvider behaves like RecognizeImageDetail, pinning
// providerID when non-empty so concurrent configuration changes cannot redirect
// an already-authorized request onto another provider.
func (c *Core) RecognizeImageDetailWithProvider(ctx context.Context, png []byte, providerID string, source SourceContext) (OCRResult, error) {
	if source.Origin == "" {
		source.Origin = OriginCapture
	}
	cfg := c.store.Snapshot().Config
	var (
		explicitProv Provider
		hasExplicit  bool
	)
	if pid := strings.TrimSpace(providerID); pid != "" {
		p, ok := cfg.ProviderExact(pid)
		if !ok {
			return OCRResult{}, ErrNoProvider
		}
		explicitProv, hasExplicit = p, true
	}
	start := time.Now()
	var (
		res            OCRResult
		usedSystem     bool
		recordedPrompt string
		err            error
	)
	if hasExplicit {
		res, usedSystem, recordedPrompt, err = c.engine.recognizeRichWithProvider(ctx, png, "auto", "", OCRProtocolAuto, explicitProv, true)
	} else {
		res, usedSystem, recordedPrompt, err = c.engine.recognizeRichWithSource(ctx, png, "auto", "", OCRProtocolAuto)
	}
	res.Elapsed = time.Since(start)
	var p Provider
	if usedSystem {
		if strings.TrimSpace(res.Text) == "" && len(res.Codes) > 0 {
			p = Provider{Name: systemOCRName(), Model: "local-barcode"}
		} else {
			p = Provider{Name: systemOCRName(), Model: "system-ocr"}
		}
	} else if hasExplicit {
		p = explicitProv
	} else {
		p, _ = cfg.SceneProvider("ocr")
	}
	kind := HistoryKindOCR
	if source.Origin == OriginExternal {
		kind = HistoryKindExternal
	}
	histText := res.Text
	if strings.TrimSpace(histText) == "" && len(res.Codes) > 0 {
		histText = JoinBarcodePayloads(res.Codes)
	}
	histImg := png
	if BarcodeContainsSensitiveSecret(res.Codes) {
		histImg = nil
	} else if cfg.HistorySaveScreenshots && len(histImg) > 0 && len(res.Codes) == 0 && c.engine.detectBarcodes != nil {
		probeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if probed, perr := c.engine.detectBarcodes(probeCtx, histImg); perr == nil && BarcodeContainsSensitiveSecret(probed) {
			histImg = nil
		}
		cancel()
	}
	c.recordDirectCall(cfg, kind, "截图识别", "", "", source, p, "ocr", "视觉 OCR", histText, recordedPrompt, histText, histImg, res.SentImageToAI, res.Elapsed, err)
	return res, err
}

// RecordBarcodeScan persists a direct offline 2D code scan (for example from
// the frozen-screen 1-tap highlight) into redacted local history, suppressing
// screenshot image storage whenever a Wi-Fi password or 2FA secret is present.
func (c *Core) RecordBarcodeScan(codes []Barcode, png []byte, source SourceContext, elapsed time.Duration) {
	if len(codes) == 0 {
		return
	}
	if source.Origin == "" {
		source.Origin = OriginCapture
	}
	cfg := c.store.Snapshot().Config
	payload := JoinBarcodePayloads(codes)
	if payload == "" {
		return
	}
	histImg := png
	if BarcodeContainsSensitiveSecret(codes) {
		histImg = nil
	}
	kind := HistoryKindOCR
	if source.Origin == OriginExternal {
		kind = HistoryKindExternal
	}
	p := Provider{Name: systemOCRName(), Model: "local-barcode"}
	c.recordDirectCall(cfg, kind, "二维码识别", "", "", source, p, "ocr", "二维码识别", payload, "Local 2D Barcode Decoder", payload, histImg, false, elapsed, nil)
}

// ListModels lists the models of a configured provider.
func (c *Core) ListModels(ctx context.Context, providerID string) ([]ModelOption, error) {
	cfg := c.store.Snapshot().Config
	var p Provider
	var ok bool
	if providerID == "" {
		p, ok = cfg.Provider(providerID)
	} else {
		p, ok = cfg.ProviderExact(providerID)
	}
	if !ok {
		return nil, ErrNoProvider
	}
	return c.engine.listModels(ctx, p, "")
}

// Blocks returns the live block registry as immutable copies.
func (c *Core) Blocks() []BlockSpec { return c.registry.Blocks() }

// SuggestedFlows returns enabled flows whose FlowTrigger matches source.
func (c *Core) SuggestedFlows(source SourceContext, input MediaKind) []Flow {
	return MatchFlowsForSource(c.store.Snapshot().Flows, source, input)
}

// ValidateFlow statically validates a flow at the Workspace trust boundary.
func (c *Core) ValidateFlow(f Flow) error {
	cfg := c.store.Snapshot().Config
	return validateFlowWithTargets(c.registry, f, false, cfg.ValidTargetLang)
}

// ValidateFlowAdmin validates a flow at the Admin trust boundary, enforcing
// the user's explicit opt-in switches for elevated blocks.
func (c *Core) ValidateFlowAdmin(f Flow) error {
	cfg := c.store.Snapshot().Config
	if err := validateFlowWithTargets(c.registry, f, true, cfg.ValidTargetLang); err != nil {
		return err
	}
	needsExt, needsSys := FlowTrustNeeds(c.registry, f)
	if needsExt && !cfg.AllowExternalBlocks {
		return ErrHTTPBlockDisabled
	}
	if needsSys && !cfg.AllowSystemBlocks {
		return ErrCommandBlockDisabled
	}
	return nil
}

func (c *Core) resolveFlow(req FlowRequest) (Flow, error) {
	if req.Inline != nil {
		return copyFlow(*req.Inline), nil
	}
	cfg := c.store.Snapshot().Config
	flows := AllFlows(cfg.Flows, cfg.Templates)
	i := slices.IndexFunc(flows, func(x Flow) bool { return x.ID == req.FlowID })
	if i < 0 {
		return Flow{}, ErrFlowNotFound
	}
	return flows[i], nil
}

// RunFlow executes a saved/builtin safe flow or an unsaved inline safe draft.
// Elevated blocks are always rejected at the Workspace boundary.
func (c *Core) RunFlow(ctx context.Context, req FlowRequest, onEvent func(FlowEvent)) (FlowResult, error) {
	f, err := c.resolveFlow(req)
	if err != nil {
		return FlowResult{}, err
	}
	return c.flowEngine.run(ctx, f, req.Input, false, onEvent)
}

// RunFlowAdmin executes a flow at the Admin trust boundary, permitting opt-in
// elevated blocks only when enabled in Config.
func (c *Core) RunFlowAdmin(ctx context.Context, req FlowRequest, onEvent func(FlowEvent)) (FlowResult, error) {
	f, err := c.resolveFlow(req)
	if err != nil {
		return FlowResult{}, err
	}
	return c.flowEngine.run(ctx, f, req.Input, true, onEvent)
}

func flowIDTaken(flows []Flow, id string) bool {
	return slices.ContainsFunc(flows, func(f Flow) bool { return f.ID == id })
}

func (c *Core) saveFlowWithTrust(f Flow, allowElevated bool) (Flow, error) {
	f.ID = strings.TrimSpace(f.ID)
	f.Name = strings.TrimSpace(f.Name)
	f.Description = strings.TrimSpace(f.Description)
	if f.Input == "" {
		f.Input = MediaText
	}
	if f.Builtin || strings.HasPrefix(f.ID, "builtin.") {
		return Flow{}, errBuiltinFlow
	}
	var out Flow
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		all := AllFlows(cfg.Flows, cfg.Templates)
		if f.ID == "" || f.ID == "new" {
			base := "custom.flow." + strconv.FormatInt(time.Now().UnixNano(), 36)
			f.ID = base
			for n := 2; flowIDTaken(all, f.ID); n++ {
				f.ID = base + "-" + strconv.Itoa(n)
			}
		}
		f.Builtin = false
		if !allowElevated {
			f.AllowExternalTrigger = false
		}
		if err := validateFlowWithTargets(c.registry, f, allowElevated, cfg.ValidTargetLang); err != nil {
			return false, err
		}
		if allowElevated {
			needsExt, needsSys := FlowTrustNeeds(c.registry, f)
			if needsExt && !cfg.AllowExternalBlocks {
				return false, ErrHTTPBlockDisabled
			}
			if needsSys && !cfg.AllowSystemBlocks {
				return false, ErrCommandBlockDisabled
			}
			if !needsExt && !needsSys {
				f.AllowExternalTrigger = false
			}
		}
		if i := slices.IndexFunc(cfg.Flows, func(x Flow) bool { return x.ID == f.ID }); i >= 0 {
			cfg.Flows[i] = copyFlow(f)
		} else {
			cfg.Flows = append(cfg.Flows, copyFlow(f))
		}
		if cfg.OCRFlowID == f.ID && f.Input != MediaImage && f.Input != MediaAny {
			cfg.OCRFlowID = DefaultConfig().OCRFlowID
		}
		cfg.PanelSlots = sanitizePanelSlots(cfg.PanelSlots, cfg.OCRFlowID, AllFlows(cfg.Flows, cfg.Templates))
		out = copyFlow(f)
		return true, nil
	})
	return out, err
}

// SaveFlow creates or replaces a safe user flow. Built-in flows are immutable
// and Workspace authoring never accepts elevated blocks.
func (c *Core) SaveFlow(f Flow) (Flow, error) { return c.saveFlowWithTrust(f, false) }

// SaveFlowAdmin creates or replaces a user flow that may include opt-in
// elevated blocks (http, command) when enabled in Config.
func (c *Core) SaveFlowAdmin(f Flow) (Flow, error) { return c.saveFlowWithTrust(f, true) }

// DeleteFlow deletes a user flow, never a built-in one. Deleting the active
// OCR flow returns that setting to the safe built-in default.
func (c *Core) DeleteFlow(id string) error {
	if isBuiltinFlowID(id) {
		return errBuiltinFlow
	}
	return c.store.mutate(func(cfg *Config) (bool, error) {
		beforeFlows := len(cfg.Flows)
		cfg.Flows = slices.DeleteFunc(cfg.Flows, func(f Flow) bool { return f.ID == id })
		deleted := len(cfg.Flows) < beforeFlows
		if !deleted {
			beforeTpls := len(cfg.Templates)
			cfg.Templates = slices.DeleteFunc(cfg.Templates, func(t Template) bool { return t.ID == id })
			deleted = len(cfg.Templates) < beforeTpls
		}
		if !deleted {
			return false, ErrFlowNotFound
		}
		if cfg.OCRFlowID == id {
			cfg.OCRFlowID = DefaultConfig().OCRFlowID
		}
		if cfg.PanelShortcutFlowID == id {
			cfg.PanelShortcutFlowID = ""
		}
		if cfg.OCRShortcutFlowID == id {
			cfg.OCRShortcutFlowID = ""
		}
		cfg.sanitize()
		return true, nil
	})
}

// MoveFlow reorders a user custom flow (or legacy custom template) by delta
// positions within the user's custom flow list. Built-in flows cannot be moved.
func (c *Core) MoveFlow(id string, delta int) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return ErrFlowNotFound
	}
	if isBuiltinFlowID(id) {
		return errBuiltinFlow
	}
	return c.store.mutate(func(cfg *Config) (bool, error) {
		seen := map[string]bool{}
		var unified []Flow
		for _, f := range cfg.Flows {
			if f.ID == "" || f.Builtin || isBuiltinFlowID(f.ID) || seen[f.ID] {
				continue
			}
			seen[f.ID] = true
			unified = append(unified, copyFlow(f))
		}
		pureCount := len(unified)
		var legacyTemplates []Template
		for _, t := range cfg.Templates {
			if t.ID == "" || t.Builtin || isBuiltinFlowID(t.ID) || seen[t.ID] {
				continue
			}
			seen[t.ID] = true
			legacyTemplates = append(legacyTemplates, t)
			unified = append(unified, TemplateToFlow(t))
		}
		i := slices.IndexFunc(unified, func(f Flow) bool { return f.ID == id })
		if i < 0 {
			return false, ErrFlowNotFound
		}
		if delta == 0 || len(unified) <= 1 {
			return false, nil
		}
		j := max(0, min(len(unified)-1, i+delta))
		if j == i {
			return false, nil
		}
		// Move item from i to j.
		moved := unified[i]
		if j < i {
			copy(unified[j+1:i+1], unified[j:i])
		} else {
			copy(unified[i:j], unified[i+1:j+1])
		}
		unified[j] = moved

		switch {
		case len(legacyTemplates) == 0 || (i < pureCount && j < pureCount):
			cfg.Flows = unified[:pureCount]
		case i >= pureCount && j >= pureCount:
			li, lj := i-pureCount, j-pureCount
			movedT := legacyTemplates[li]
			if lj < li {
				copy(legacyTemplates[lj+1:li+1], legacyTemplates[lj:li])
			} else {
				copy(legacyTemplates[li:lj], legacyTemplates[li+1:lj+1])
			}
			legacyTemplates[lj] = movedT
			// Preserve any shadowed or non-participating cfg.Templates entries.
			participating := make(map[string]bool, len(legacyTemplates))
			for _, t := range legacyTemplates {
				participating[t.ID] = true
			}
			rebuilt := make([]Template, 0, len(cfg.Templates))
			rebuilt = append(rebuilt, legacyTemplates...)
			for _, t := range cfg.Templates {
				if !participating[t.ID] {
					rebuilt = append(rebuilt, t)
				}
			}
			cfg.Templates = rebuilt
		default:
			promoted := make(map[string]bool, len(legacyTemplates))
			for _, t := range legacyTemplates {
				promoted[t.ID] = true
			}
			cfg.Flows = unified
			cfg.Templates = slices.DeleteFunc(cfg.Templates, func(t Template) bool { return promoted[t.ID] })
		}
		return true, nil
	})
}

// SetOCRFlow selects the pipeline used by the image entry. The target must
// exist and accept image input; pure text flows are rejected.
func (c *Core) SetOCRFlow(flowID string) error {
	flowID = strings.TrimSpace(flowID)
	return c.store.mutate(func(cfg *Config) (bool, error) {
		flows := AllFlows(cfg.Flows, cfg.Templates)
		i := slices.IndexFunc(flows, func(f Flow) bool { return f.ID == flowID })
		if i < 0 {
			return false, ErrFlowNotFound
		}
		if flows[i].Input != MediaImage && flows[i].Input != MediaAny {
			return false, errors.New("截图识别流水线必须接受图像输入")
		}
		if err := ValidateFlow(c.registry, flows[i], false); err != nil {
			return false, err
		}
		if cfg.OCRFlowID == flowID {
			return false, nil
		}
		cfg.OCRFlowID = flowID
		for idx := range cfg.PanelSlots {
			if cfg.PanelSlots[idx].Kind == SlotKindFlow && cfg.PanelSlots[idx].InputSource.Kind == InputScreenshot && cfg.PanelSlots[idx].AllowOCRSwap {
				cfg.PanelSlots[idx].FlowID = flowID
				break
			}
		}
		return true, nil
	})
}

// SetPanelSlots replaces the central panel's top-bar functional slots (1..9).
// It is an Admin-only operation.
func (c *Core) SetPanelSlots(slots []PanelSlot) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		all := AllFlows(cfg.Flows, cfg.Templates)
		clean := copyPanelSlots(slots)
		seen := map[string]bool{}
		next := 1
		for i := range clean {
			clean[i].ID = strings.TrimSpace(clean[i].ID)
			if clean[i].ID == "" || seen[clean[i].ID] {
				for {
					cand := "slot.custom_" + strconv.Itoa(next)
					next++
					if !seen[cand] {
						clean[i].ID = cand
						break
					}
				}
			}
			seen[clean[i].ID] = true
			clean[i].Name = strings.TrimSpace(clean[i].Name)
			clean[i].FlowID = strings.TrimSpace(clean[i].FlowID)
			clean[i].InputSource.FromSlotID = strings.TrimSpace(clean[i].InputSource.FromSlotID)
			if clean[i].Kind == SlotKindLibrary {
				clean[i].FlowID = ""
				clean[i].AllowOCRSwap = false
			}
			if clean[i].InputSource.Kind != InputSlotOutput && clean[i].InputSource.Kind != InputSlotInput {
				clean[i].InputSource.FromSlotID = ""
			}
			if !SlotSupportsOCRSwap(clean[i], all) {
				clean[i].AllowOCRSwap = false
			}
		}
		if err := ValidatePanelSlots(clean, all); err != nil {
			return false, err
		}
		cfg.PanelSlots = clean
		// Keep OCRFlowID synced with the primary swappable screenshot slot if it points to an image flow.
		for _, sl := range clean {
			if sl.Kind == SlotKindFlow && sl.InputSource.Kind == InputScreenshot && sl.AllowOCRSwap {
				if f, ok := flowByIDSlice(all, sl.FlowID); ok && (f.Input == MediaImage || f.Input == MediaAny) {
					cfg.OCRFlowID = sl.FlowID
				}
				break
			}
		}
		return true, nil
	})
}

var (
	errBuiltinTemplate  = errors.New("内置模板不能修改或删除")
	errTemplateRequired = errors.New("模板名称和提示词正文不能为空")
)

func validateTemplateInput(t Template) error {
	if t.Builtin || strings.HasPrefix(t.ID, "builtin.") {
		return errBuiltinTemplate
	}
	if strings.TrimSpace(t.Name) == "" || strings.TrimSpace(t.Prompt) == "" {
		return errTemplateRequired
	}
	return nil
}

// SaveTemplate creates or replaces a user template. Built-in templates are
// immutable by construction, not merely hidden in the UI.
func (c *Core) SaveTemplate(t Template) (Template, error) {
	t.Name = strings.TrimSpace(t.Name)
	t.Description = strings.TrimSpace(t.Description)
	t.Prompt = strings.TrimSpace(t.Prompt)
	if err := validateTemplateInput(t); err != nil {
		return Template{}, err
	}
	var out Template
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		if t.ID == "" || t.ID == "new" {
			base := "custom." + strconv.FormatInt(time.Now().UnixNano(), 36)
			t.ID = base
			for n := 2; slices.ContainsFunc(cfg.Templates, func(x Template) bool { return x.ID == t.ID }); n++ {
				t.ID = base + "-" + strconv.Itoa(n)
			}
		}
		if t.Provider != "" {
			if _, ok := cfg.ProviderExact(t.Provider); !ok {
				t.Provider = ""
			}
		}
		t.Builtin = false
		if i := slices.IndexFunc(cfg.Templates, func(x Template) bool { return x.ID == t.ID }); i >= 0 {
			cfg.Templates[i] = t
		} else {
			cfg.Templates = append(cfg.Templates, t)
		}
		out = t
		return true, nil
	})
	return out, err
}

// DeleteTemplate deletes a user template, never a built-in one.
func (c *Core) DeleteTemplate(id string) error {
	if strings.HasPrefix(id, "builtin.") {
		return errBuiltinTemplate
	}
	return c.store.mutate(func(cfg *Config) (bool, error) {
		before := len(cfg.Templates)
		cfg.Templates = slices.DeleteFunc(cfg.Templates, func(t Template) bool { return t.ID == id })
		if len(cfg.Templates) == before {
			return false, errors.New("模板不存在")
		}
		cfg.sanitize()
		return true, nil
	})
}

// SetTargetLang changes the target language, strictly inside the configured
// whitelist (built-in or user-added custom target languages).
func (c *Core) SetTargetLang(lang string) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if !cfg.ValidTargetLang(lang) {
			return false, errInvalidTargetLang
		}
		if cfg.TargetLang == lang {
			return false, nil
		}
		cfg.TargetLang = lang
		return true, nil
	})
}

// SetCustomTargetLanguages replaces the user-configured custom target language
// list after validating every entry against prompt-injection rules.
func (c *Core) SetCustomTargetLanguages(langs []string) error {
	seen := make(map[string]bool, len(TargetLanguages)+len(langs))
	for _, x := range TargetLanguages {
		seen[strings.ToLower(x)] = true
	}
	clean := make([]string, 0, len(langs))
	for _, raw := range langs {
		lang, err := ValidateCustomTargetLang(raw)
		if err != nil {
			return err
		}
		key := strings.ToLower(lang)
		if seen[key] {
			continue
		}
		seen[key] = true
		clean = append(clean, lang)
	}
	return c.store.mutate(func(cfg *Config) (bool, error) {
		nextTarget := cfg.TargetLang
		if !ValidTargetLang(nextTarget) && !slices.Contains(clean, nextTarget) {
			nextTarget = TargetLanguages[0]
		}
		if slices.Equal(cfg.CustomTargetLanguages, clean) && cfg.TargetLang == nextTarget {
			return false, nil
		}
		cfg.CustomTargetLanguages = append([]string(nil), clean...)
		cfg.TargetLang = nextTarget
		return true, nil
	})
}

// SetAppearance changes theme and font size, both closed enumerations.
func (c *Core) SetAppearance(theme, fontSize int) error {
	if theme < 0 || theme > 2 || fontSize < 0 || fontSize > 2 {
		return errors.New("外观设置超出支持范围")
	}
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.Theme == theme && cfg.FontSize == fontSize {
			return false, nil
		}
		cfg.Theme, cfg.FontSize = theme, fontSize
		return true, nil
	})
}

// SetDynamicIsland changes the macOS Dynamic Island display mode and whether
// it also mirrors active tasks while the main panel is open.
func (c *Core) SetDynamicIsland(mode string, alwaysShow bool) error {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		m = DynamicIslandModeAuto
	}
	switch m {
	case DynamicIslandModeAuto, DynamicIslandModeFloating, DynamicIslandModeNotch, DynamicIslandModeOff:
	default:
		return errors.New("无效的灵动岛显示模式")
	}
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.DynamicIslandMode == m && cfg.DynamicIslandAlwaysShow == alwaysShow {
			return false, nil
		}
		cfg.DynamicIslandMode = m
		cfg.DynamicIslandAlwaysShow = alwaysShow
		return true, nil
	})
}

func validProviderKind(kind string) bool {
	return slices.ContainsFunc(ProviderKinds, func(k ProviderKind) bool { return k.Kind == kind })
}

func normalizeProvider(cfg *Config, p Provider, excludeID string) (Provider, error) {
	p.ID = strings.TrimSpace(p.ID)
	p.Kind = strings.TrimSpace(p.Kind)
	p.Name = strings.TrimSpace(p.Name)
	p.BaseURL = strings.TrimSpace(p.BaseURL)
	p.Model = strings.TrimSpace(p.Model)
	p.CatalogID = strings.TrimSpace(p.CatalogID)
	if p.ID == "" {
		p.ID = cfg.NewProviderID(p.Kind)
	}
	if !validProviderKind(p.Kind) {
		return p, errors.New("不支持的服务商类型")
	}
	if err := ValidateBaseURL(p.BaseURL); err != nil {
		return p, err
	}
	if p.Name == "" {
		p.Name = KindName(p.Kind)
	}
	p.Name = uniqueProviderName(cfg, p.Name, excludeID)
	return p, nil
}

func uniqueProviderName(cfg *Config, name, id string) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(cfg.Providers, func(p Provider) bool { return p.ID != id && p.Name == n })
	}
	out := name
	for n := 2; taken(out); n++ {
		out = name + " " + strconv.Itoa(n)
	}
	return out
}

// AddDefaultProvider adds the first kind of provider not configured yet.
func (c *Core) AddDefaultProvider() (Provider, error) {
	var out Provider
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		kind := KindOpenAI
		for _, k := range ProviderKinds {
			if !slices.ContainsFunc(cfg.Providers, func(p Provider) bool { return p.Kind == k.Kind }) {
				kind = k.Kind
				break
			}
		}
		p := Provider{ID: cfg.NewProviderID(kind), Kind: kind, Name: uniqueProviderName(cfg, KindName(kind), ""), BaseURL: KindBaseURL(kind)}
		cfg.Providers = append(cfg.Providers, p)
		out = p
		return true, nil
	})
	return out, err
}

// SaveProvider saves a provider. newAPIKey empty preserves the existing key.
func (c *Core) SaveProvider(p Provider, newAPIKey string) (Provider, error) {
	newAPIKey = strings.TrimSpace(newAPIKey)
	if newAPIKey != "" {
		c.store.warmVault(true)
	}
	var out Provider
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		var err error
		p, err = normalizeProvider(cfg, p, p.ID)
		if err != nil {
			return false, err
		}
		if newAPIKey != "" {
			if err := c.store.setAPIKey(p, newAPIKey); err != nil {
				return false, &SaveAPIKeyError{Err: err}
			}
		}
		if i := slices.IndexFunc(cfg.Providers, func(x Provider) bool { return x.ID == p.ID }); i >= 0 {
			cfg.Providers[i] = p
		} else {
			cfg.Providers = append(cfg.Providers, p)
		}
		out = p
		return true, nil
	})
	return out, err
}

// SaveOnboardingProvider keeps the provider of the first-run guide as the
// default for every scene.
func (c *Core) SaveOnboardingProvider(p Provider, newAPIKey string) (Provider, error) {
	newAPIKey = strings.TrimSpace(newAPIKey)
	if strings.TrimSpace(p.Model) == "" {
		return Provider{}, ErrNoModel
	}
	c.store.warmVault(true)
	// Resolve the ID exactly as the mutation below will before checking how
	// the provider is authenticated; a WorkBuddy sign-in is stored by ID.
	resolveID := func(cfg Config, cand Provider) string {
		id := strings.TrimSpace(cand.ID)
		if id != "" {
			if _, exact := cfg.ProviderExact(id); exact {
				return id
			}
			if cur, ok := cfg.Provider(cfg.TextProvider); ok && cur.Kind == cand.Kind {
				return cur.ID
			}
			return id
		}
		if cur, ok := cfg.Provider(cfg.TextProvider); ok && cur.Kind == cand.Kind &&
			cand.Kind != KindCustom && !IsLocalKind(cand.Kind) {
			return cur.ID
		}
		return ""
	}
	resolved := p
	cfgSnapshot := c.store.Snapshot().Config
	resolved.ID = resolveID(cfgSnapshot, p)
	state := "none"
	if newAPIKey != "" {
		state = "key"
	} else {
		state = c.store.authState(resolved)
		if state == "none" && resolved.ID != p.ID && strings.TrimSpace(p.ID) != "" {
			// A just-finished browser sign-in is still stored under the
			// unresolved draft ID; the mutation below moves it to resolved.
			state = c.store.authState(p)
		}
	}
	if state == "none" {
		if p.Kind == KindWorkbuddy {
			return Provider{}, errors.New("请先登录 WorkBuddy 或填写 API Key")
		}
		if p.Kind == KindChatGPT {
			return Provider{}, ErrChatGPTNotSignedIn
		}
		return Provider{}, ErrNoAPIKey
	}
	original := p
	var out Provider
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		p.ID = resolveID(*cfg, p)
		var err error
		p, err = normalizeProvider(cfg, p, p.ID)
		if err != nil {
			return false, err
		}
		if IsSubscriptionSessionKind(original.Kind) && original.ID != p.ID {
			from := original
			if err := c.store.moveSession(from, p); err != nil {
				return false, err
			}
		}
		if newAPIKey != "" {
			if err := c.store.setAPIKey(p, newAPIKey); err != nil {
				return false, err
			}
		}
		if i := slices.IndexFunc(cfg.Providers, func(x Provider) bool { return x.ID == p.ID }); i >= 0 {
			cfg.Providers[i] = p
		} else {
			cfg.Providers = append(cfg.Providers, p)
		}
		cfg.TextProvider, cfg.OCRProvider, cfg.TemplateProvider = p.ID, p.ID, p.ID
		cfg.TextModel, cfg.OCRModel, cfg.TemplateModel = "", "", ""
		out = p
		return true, nil
	})
	return out, err
}

// DeleteProvider removes a provider and gives its scenes and templates back
// to the first remaining provider/default. Credentials are removed only after
// the config mutation has committed, so a failed save can never orphan the
// still-configured provider without a way to authenticate it.
func (c *Core) DeleteProvider(id string) error {
	c.store.warmVault(false)
	var victim Provider
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		if len(cfg.Providers) <= 1 {
			return false, ErrKeepOneProvider
		}
		p, ok := cfg.ProviderExact(id)
		if !ok {
			return false, ErrProviderNotFound
		}
		victim = p
		cfg.Providers = slices.DeleteFunc(cfg.Providers, func(x Provider) bool { return x.ID == id })
		first := cfg.Providers[0].ID
		if cfg.TextProvider == id {
			cfg.TextProvider, cfg.TextModel = first, ""
		}
		if cfg.OCRProvider == id {
			cfg.OCRProvider, cfg.OCRModel = first, ""
		}
		if cfg.TemplateProvider == id {
			cfg.TemplateProvider, cfg.TemplateModel = first, ""
		}
		if cfg.TTSProvider == id {
			cfg.TTSProvider, cfg.TTSModel = "", ""
		}
		for i := range cfg.Templates {
			if cfg.Templates[i].Provider == id {
				cfg.Templates[i].Provider = ""
			}
		}
		cfg.ExternalProviders = slices.DeleteFunc(cfg.ExternalProviders, func(pid string) bool { return pid == id })
		return true, nil
	})
	if err != nil {
		return err
	}
	_ = c.store.setAPIKey(victim, "")
	c.store.dropSession(victim)
	return nil
}

// SetSceneProviders assigns the providers of the three scenes. When a scene's
// provider changes, its model override is cleared so a stale model ID is never
// sent to the new provider; unchanged providers keep their model override.
func (c *Core) SetSceneProviders(textID, ocrID, templateID string) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		for _, id := range []string{textID, ocrID, templateID} {
			if _, ok := cfg.ProviderExact(id); !ok {
				return false, errors.New("场景服务商不存在")
			}
		}
		if cfg.TextProvider == textID && cfg.OCRProvider == ocrID && cfg.TemplateProvider == templateID {
			return false, nil
		}
		if cfg.TextProvider != textID {
			cfg.TextProvider, cfg.TextModel = textID, ""
		}
		if cfg.OCRProvider != ocrID {
			cfg.OCRProvider, cfg.OCRModel = ocrID, ""
		}
		if cfg.TemplateProvider != templateID {
			cfg.TemplateProvider, cfg.TemplateModel = templateID, ""
		}
		return true, nil
	})
}

// SetSceneAssignments assigns both provider and optional per-scene model
// override for each of the three scenes.
func (c *Core) SetSceneAssignments(text, ocr, template SceneTarget) error {
	text.Model = strings.TrimSpace(text.Model)
	ocr.Model = strings.TrimSpace(ocr.Model)
	template.Model = strings.TrimSpace(template.Model)
	return c.store.mutate(func(cfg *Config) (bool, error) {
		for _, id := range []string{text.ProviderID, ocr.ProviderID, template.ProviderID} {
			if _, ok := cfg.ProviderExact(id); !ok {
				return false, errors.New("场景服务商不存在")
			}
		}
		if cfg.TextProvider == text.ProviderID && cfg.TextModel == text.Model &&
			cfg.OCRProvider == ocr.ProviderID && cfg.OCRModel == ocr.Model &&
			cfg.TemplateProvider == template.ProviderID && cfg.TemplateModel == template.Model {
			return false, nil
		}
		cfg.TextProvider, cfg.TextModel = text.ProviderID, text.Model
		cfg.OCRProvider, cfg.OCRModel = ocr.ProviderID, ocr.Model
		cfg.TemplateProvider, cfg.TemplateModel = template.ProviderID, template.Model
		return true, nil
	})
}

// ListDraftModels lists models for an unsaved provider form.
func (c *Core) ListDraftModels(ctx context.Context, draft Provider, tempAPIKey string) ([]ModelOption, error) {
	if err := ValidateBaseURL(strings.TrimSpace(draft.BaseURL)); err != nil {
		return nil, err
	}
	return c.engine.listModels(ctx, draft, strings.TrimSpace(tempAPIKey))
}

// TestProvider runs a tiny streaming request against an unsaved provider form.
func (c *Core) TestProvider(ctx context.Context, draft Provider, tempAPIKey string) (RunResult, error) {
	if err := ValidateBaseURL(strings.TrimSpace(draft.BaseURL)); err != nil {
		return RunResult{}, err
	}
	override := OCRProtocolAuto
	if cfg := c.store.Snapshot().Config; draft.ID != "" && draft.ID == cfg.OCRProvider {
		override = NormalizeOCRProtocol(cfg.OCRProtocol)
	}
	prof := ResolveOCRProfile(draft, override)
	if strings.TrimSpace(draft.Model) == "" && prof.Protocol != OCRProtocolDeepSeek {
		return RunResult{}, ErrNoModel
	}
	if prof.Dedicated || prof.Protocol != OCRProtocolChat {
		res, err := c.engine.recognizeImage(ctx, draft, strings.TrimSpace(tempAPIKey), override, "", tinyTestPNG(), "连接测试", nil, nil)
		if err == nil && strings.TrimSpace(res.Text) == "" {
			res.Text = "OK"
		}
		return res, err
	}
	return c.engine.runWithProvider(ctx, draft, strings.TrimSpace(tempAPIKey), "", "Reply with the single word OK.", nil, "连接测试", nil)
}

// SignInWorkBuddy signs in and stores the session against p.
func (c *Core) SignInWorkBuddy(ctx context.Context, p Provider, openURL func(string)) (string, error) {
	if p.Kind != KindWorkbuddy {
		return "", errors.New("只有 WorkBuddy 服务商可以登录")
	}
	return c.engine.signInWorkBuddy(ctx, p, openURL)
}

// SignOutWorkBuddy drops a provider's session.
func (c *Core) SignOutWorkBuddy(providerID string) error {
	c.store.warmVault(false)
	p, ok := c.store.Snapshot().Config.ProviderExact(providerID)
	if !ok {
		return ErrProviderNotFound
	}
	c.store.dropSession(p)
	return c.store.touch()
}

// SignInChatGPT runs the independent ChatGPT OAuth 2.0 PKCE sign-in and stores
// the sealed session in Myaoi's vault against p.
func (c *Core) SignInChatGPT(ctx context.Context, p Provider, opts ChatGPTSignInOptions) (string, error) {
	if p.Kind != KindChatGPT {
		return "", errors.New("只有 ChatGPT 服务商可以登录")
	}
	return c.engine.signInChatGPT(ctx, p, opts)
}

// SignOutChatGPT drops a ChatGPT provider's OAuth session.
func (c *Core) SignOutChatGPT(providerID string) error {
	return c.SignOutWorkBuddy(providerID)
}

// ConnectOpenRouter runs the PKCE flow. When saveToProviderID is non-empty
// the resulting key is stored immediately; otherwise it is only returned to
// the trusted native onboarding view.
func (c *Core) ConnectOpenRouter(ctx context.Context, saveToProviderID string, openURL func(string)) (string, error) {
	si, err := orBeginSignIn()
	if err != nil {
		return "", err
	}
	if openURL != nil {
		openURL(si.AuthURL)
	}
	key, err := si.waitSignIn(ctx, c.engine.client)
	if err != nil || saveToProviderID == "" {
		return key, err
	}
	p, ok := c.store.Snapshot().Config.ProviderExact(saveToProviderID)
	if !ok {
		return key, ErrProviderNotFound
	}
	c.store.warmVault(true)
	return key, c.store.mutate(func(*Config) (bool, error) {
		if err := c.store.setAPIKey(p, key); err != nil {
			return false, &SaveAPIKeyError{Err: err}
		}
		return true, nil
	})
}

// SetBlocklist replaces the applications in which selection reads and the
// selection trigger are suppressed.
func (c *Core) SetBlocklist(apps []string) error {
	clean := make([]string, 0, len(apps))
	for _, app := range apps {
		if app = strings.TrimSpace(app); app != "" {
			clean = append(clean, app)
		}
	}
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if slices.Equal(cfg.Blocklist, clean) {
			return false, nil
		}
		cfg.Blocklist = append([]string(nil), clean...)
		return true, nil
	})
}

func (c *Core) SetSelectionBehavior(trigger, clipboardFallback bool) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.SelectionTrigger == trigger && cfg.ClipboardFallback == clipboardFallback {
			return false, nil
		}
		cfg.SelectionTrigger, cfg.ClipboardFallback = trigger, clipboardFallback
		return true, nil
	})
}

func (c *Core) SetShortcuts(panel, ocr string) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.PanelShortcut == panel && cfg.OCRShortcut == ocr {
			return false, nil
		}
		cfg.PanelShortcut, cfg.OCRShortcut = panel, ocr
		return true, nil
	})
}

// SetTTSSettings updates the speech readout engine, provider/model/voice,
// speech rate, and short-text auto-speak behavior.
func (c *Core) SetTTSSettings(s TTSSettings) error {
	eng := NormalizeTTSEngine(s.Engine)
	provID := strings.TrimSpace(s.Provider)
	model := strings.TrimSpace(s.Model)
	voice := strings.TrimSpace(s.Voice)
	rate := NormalizeTTSRate(s.Rate)
	autoSpeak := NormalizeTTSAutoSpeak(s.AutoSpeak)
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if provID != "" {
			if _, ok := cfg.ProviderExact(provID); !ok {
				return false, ErrProviderNotFound
			}
		}
		if cfg.TTSEngine == eng && cfg.TTSProvider == provID && cfg.TTSModel == model &&
			cfg.TTSVoice == voice && cfg.TTSRate == rate && cfg.TTSAutoSpeak == autoSpeak &&
			cfg.TTSCacheDisabled == s.CacheDisabled {
			return false, nil
		}
		cfg.TTSEngine = eng
		cfg.TTSProvider = provID
		cfg.TTSModel = model
		cfg.TTSVoice = voice
		cfg.TTSRate = rate
		cfg.TTSAutoSpeak = autoSpeak
		cfg.TTSCacheDisabled = s.CacheDisabled
		return true, nil
	})
}

// SetTTSCacheEnabled toggles local hashed disk caching for synthesized AI speech.
func (c *Core) SetTTSCacheEnabled(enabled bool) error {
	disabled := !enabled
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.TTSCacheDisabled == disabled {
			return false, nil
		}
		cfg.TTSCacheDisabled = disabled
		return true, nil
	})
}

// TTSCacheStats returns the current file count and byte footprint of the local
// AI TTS audio cache.
func (c *Core) TTSCacheStats() TTSCacheStats {
	if c == nil || c.ttsCache == nil {
		return TTSCacheStats{}
	}
	return c.ttsCache.Stats()
}

// ClearTTSCache deletes all locally cached AI TTS audio clips.
func (c *Core) ClearTTSCache() error {
	if c == nil || c.ttsCache == nil {
		return nil
	}
	return c.ttsCache.Clear()
}

// SetPanelPosition persists the user's dragged panel top-left coordinate across
// restarts, or clears it back to default Spotlight centering when custom is false.
func (c *Core) SetPanelPosition(custom bool, x, y int) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if !custom {
			if !cfg.PanelCustomPos && cfg.PanelPosX == 0 && cfg.PanelPosY == 0 {
				return false, nil
			}
			cfg.PanelCustomPos = false
			cfg.PanelPosX = 0
			cfg.PanelPosY = 0
			return true, nil
		}
		if cfg.PanelCustomPos && cfg.PanelPosX == x && cfg.PanelPosY == y {
			return false, nil
		}
		cfg.PanelCustomPos = true
		cfg.PanelPosX = x
		cfg.PanelPosY = y
		return true, nil
	})
}

// SetShortcutTargets binds each global shortcut to a target flow ID, or "" for
// the built-in default behavior (panel default / default OCR flow).
func (c *Core) SetShortcutTargets(panelFlowID, ocrFlowID string) error {
	panelFlowID = strings.TrimSpace(panelFlowID)
	ocrFlowID = strings.TrimSpace(ocrFlowID)
	return c.store.mutate(func(cfg *Config) (bool, error) {
		flows := AllFlows(cfg.Flows, cfg.Templates)
		if panelFlowID != "" && !slices.ContainsFunc(flows, func(f Flow) bool { return f.ID == panelFlowID }) {
			return false, ErrFlowNotFound
		}
		if ocrFlowID != "" && !slices.ContainsFunc(flows, func(f Flow) bool { return f.ID == ocrFlowID }) {
			return false, ErrFlowNotFound
		}
		if cfg.PanelShortcutFlowID == panelFlowID && cfg.OCRShortcutFlowID == ocrFlowID {
			return false, nil
		}
		cfg.PanelShortcutFlowID = panelFlowID
		cfg.OCRShortcutFlowID = ocrFlowID
		return true, nil
	})
}

// SetOCREngine accepts only the closed enumeration "system" or "ai".
func (c *Core) SetOCREngine(engine string) error {
	if engine != OCRSystem && engine != OCRAI {
		return errors.New("识别引擎必须是 system 或 ai")
	}
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.OCREngine == engine {
			return false, nil
		}
		cfg.OCREngine = engine
		return true, nil
	})
}

// SetOCRProtocol sets the AI OCR protocol mode ("auto", "chat", "mistral", "zhipu_layout", "deepseek").
func (c *Core) SetOCRProtocol(protocol string) error {
	if !ValidOCRProtocol(protocol) {
		return errors.New("OCR 接口协议必须是 auto、chat、mistral、zhipu_layout 或 deepseek")
	}
	norm := string(NormalizeOCRProtocol(protocol))
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.OCRProtocol == norm {
			return false, nil
		}
		cfg.OCRProtocol = norm
		return true, nil
	})
}

func (c *Core) SetElevatedBlocks(allowExternal, allowSystem bool) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.AllowExternalBlocks == allowExternal && cfg.AllowSystemBlocks == allowSystem {
			return false, nil
		}
		cfg.AllowExternalBlocks = allowExternal
		cfg.AllowSystemBlocks = allowSystem
		return true, nil
	})
}

func (c *Core) SetExternalAPI(enabled bool, allowedProviders []string) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		clean := make([]string, 0, len(allowedProviders))
		seen := map[string]bool{}
		for _, id := range allowedProviders {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			if _, ok := cfg.ProviderExact(id); !ok {
				continue
			}
			seen[id] = true
			clean = append(clean, id)
		}
		if cfg.ExternalAPIEnabled == enabled && slices.Equal(cfg.ExternalProviders, clean) {
			return false, nil
		}
		cfg.ExternalAPIEnabled = enabled
		cfg.ExternalProviders = clean
		return true, nil
	})
}

// SetExternalPermissions updates the opt-in extended capabilities exposed over
// the local CLI / MCP Unix socket. Admin-only; external callers can never
// modify these flags.
func (c *Core) SetExternalPermissions(perms ExternalPermissions) error {
	if !ValidExternalHistoryMode(perms.HistoryMode) {
		return errors.New("外部历史读取模式无效")
	}
	storedMode := NormalizeExternalHistoryMode(perms.HistoryMode)
	if storedMode == ExternalHistoryOff {
		storedMode = ""
	}
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.ExternalHistoryMode == storedMode &&
			cfg.ExternalAllowLayout == perms.AllowLayout &&
			cfg.ExternalAllowElevatedTrigger == perms.AllowElevatedTrigger &&
			cfg.ExternalAllowDesktop == perms.AllowDesktop {
			return false, nil
		}
		cfg.ExternalHistoryMode = storedMode
		cfg.ExternalAllowLayout = perms.AllowLayout
		cfg.ExternalAllowElevatedTrigger = perms.AllowElevatedTrigger
		cfg.ExternalAllowDesktop = perms.AllowDesktop
		return true, nil
	})
}

func (c *Core) validateFlowAdminWithConfig(cfg Config, f Flow) error {
	if err := validateFlowWithTargets(c.registry, f, true, cfg.ValidTargetLang); err != nil {
		return err
	}
	needsExt, needsSys := FlowTrustNeeds(c.registry, f)
	if needsExt && !cfg.AllowExternalBlocks {
		return ErrHTTPBlockDisabled
	}
	if needsSys && !cfg.AllowSystemBlocks {
		return ErrCommandBlockDisabled
	}
	return nil
}

// CanExternalTriggerFlow reports whether f is either TrustSafe or a saved
// elevated flow explicitly authorized for external ID-based triggering.
func (c *Core) CanExternalTriggerFlow(f Flow) bool {
	cfg := c.store.Snapshot().Config
	if validateFlowWithTargets(c.registry, f, false, cfg.ValidTargetLang) == nil {
		return true
	}
	return !f.Builtin && f.AllowExternalTrigger && cfg.ExternalAllowElevatedTrigger && c.validateFlowAdminWithConfig(cfg, f) == nil
}

// ExternalRunSavedFlow executes a saved or built-in flow by ID for an external
// CLI / MCP caller. Elevated flows require all 4 opt-in gates and are always
// loaded directly from Store (never from caller-supplied inline JSON).
func (c *Core) ExternalRunSavedFlow(ctx context.Context, flowID string, input FlowInput, pinSystemOCR bool, onEvent func(FlowEvent)) (FlowResult, error) {
	flowID = strings.TrimSpace(flowID)
	cfg := c.store.Snapshot().Config
	flows := AllFlows(cfg.Flows, cfg.Templates)
	idx := slices.IndexFunc(flows, func(x Flow) bool { return x.ID == flowID })
	if idx < 0 {
		return FlowResult{}, ErrFlowNotFound
	}
	f := copyFlow(flows[idx])
	allowElevated := false
	if validateFlowWithTargets(c.registry, f, false, cfg.ValidTargetLang) != nil {
		if f.Builtin || !f.AllowExternalTrigger || !cfg.ExternalAllowElevatedTrigger || c.validateFlowAdminWithConfig(cfg, f) != nil {
			return FlowResult{}, ErrExternalElevatedDisabled
		}
		allowElevated = true
	}
	if pinSystemOCR {
		for si := range f.Stages {
			for ti := range f.Stages[si].Steps {
				step := &f.Stages[si].Steps[ti]
				if step.Block != "ocr" {
					continue
				}
				eng, _ := step.Config["engine"].(string)
				if eng == "" || eng == "auto" {
					if step.Config == nil {
						step.Config = map[string]any{}
					}
					step.Config["engine"] = "system"
				}
			}
		}
	}
	input.Source.Origin = OriginExternal
	if strings.TrimSpace(input.Source.AppName) == "" {
		input.Source.AppName = "CLI / MCP"
	}
	return c.flowEngine.run(ctx, f, input, allowElevated, onEvent)
}

// ExternalQueryHistory returns redacted text-only history entries according to
// the user's ExternalHistoryMode ("off" -> error, "starred" -> starred only,
// "all" -> all redacted entries). Raw screenshot paths are always stripped.
func (c *Core) ExternalQueryHistory(q HistoryQuery) ([]HistoryEntry, error) {
	mode := c.store.Snapshot().Config.ExternalPermissions().HistoryMode
	if mode == ExternalHistoryOff {
		return nil, ErrExternalHistoryDisabled
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 500 {
		limit = 500
	}
	rawQ := q
	rawQ.Limit = 0
	all := c.ListHistory(rawQ)
	out := make([]HistoryEntry, 0, min(len(all), limit))
	for _, e := range all {
		if mode == ExternalHistoryStarred && !e.Starred {
			continue
		}
		e.ImageFile = ""
		out = append(out, e)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// ExternalExportHistoryMarkdown exports authorized external history entries to Markdown.
func (c *Core) ExternalExportHistoryMarkdown(q HistoryQuery) (string, error) {
	entries, err := c.ExternalQueryHistory(q)
	if err != nil {
		return "", err
	}
	return c.ExportHistoryMarkdown(entries), nil
}

// ExternalGetLayout returns the current workspace layout and language settings.
func (c *Core) ExternalGetLayout() ExternalLayout {
	cfg := c.store.Snapshot().Config
	flows := AllFlows(cfg.Flows, cfg.Templates)
	return ExternalLayout{
		TargetLang:            cfg.TargetLang,
		TargetLanguages:       cfg.AllTargetLanguages(),
		CustomTargetLanguages: append([]string(nil), cfg.CustomTargetLanguages...),
		OCRFlowID:             cfg.OCRFlowID,
		PanelShortcutFlowID:   cfg.PanelShortcutFlowID,
		OCRShortcutFlowID:     cfg.OCRShortcutFlowID,
		PanelSlots:            sanitizePanelSlots(cfg.PanelSlots, cfg.OCRFlowID, flows),
	}
}

// ExternalUpdateLayout applies partial updates to panel tabs, OCR flow,
// shortcut target flow bindings, and target languages when ExternalAllowLayout
// is enabled.
func (c *Core) ExternalUpdateLayout(req ExternalLayoutUpdate) (ExternalLayout, error) {
	if !c.store.Snapshot().Config.ExternalAllowLayout {
		return ExternalLayout{}, ErrExternalLayoutDisabled
	}
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		if !cfg.ExternalAllowLayout {
			return false, ErrExternalLayoutDisabled
		}
		all := AllFlows(cfg.Flows, cfg.Templates)
		existingBound := map[string]bool{}
		if cfg.OCRFlowID != "" {
			existingBound[cfg.OCRFlowID] = true
		}
		if cfg.PanelShortcutFlowID != "" {
			existingBound[cfg.PanelShortcutFlowID] = true
		}
		if cfg.OCRShortcutFlowID != "" {
			existingBound[cfg.OCRShortcutFlowID] = true
		}
		for _, sl := range cfg.PanelSlots {
			if sl.Kind == SlotKindFlow && sl.FlowID != "" {
				existingBound[sl.FlowID] = true
			}
		}

		checkFlowBinding := func(flowID string) (Flow, error) {
			f, ok := flowByIDSlice(all, flowID)
			if !ok {
				return Flow{}, ErrFlowNotFound
			}
			if validateFlowWithTargets(c.registry, f, false, cfg.ValidTargetLang) == nil {
				return f, nil
			}
			if existingBound[flowID] {
				return f, nil
			}
			if !f.Builtin && f.AllowExternalTrigger && cfg.ExternalAllowElevatedTrigger && c.validateFlowAdminWithConfig(*cfg, f) == nil {
				return f, nil
			}
			return Flow{}, ErrExternalElevatedDisabled
		}

		changed := false

		if req.CustomTargetLanguages != nil {
			seen := make(map[string]bool, len(TargetLanguages)+len(*req.CustomTargetLanguages))
			for _, x := range TargetLanguages {
				seen[strings.ToLower(x)] = true
			}
			clean := make([]string, 0, len(*req.CustomTargetLanguages))
			for _, raw := range *req.CustomTargetLanguages {
				lang, err := ValidateCustomTargetLang(raw)
				if err != nil {
					return false, err
				}
				key := strings.ToLower(lang)
				if seen[key] {
					continue
				}
				seen[key] = true
				clean = append(clean, lang)
			}
			if !slices.Equal(cfg.CustomTargetLanguages, clean) {
				cfg.CustomTargetLanguages = clean
				changed = true
			}
			if req.TargetLang == nil && !cfg.ValidTargetLang(cfg.TargetLang) {
				cfg.TargetLang = TargetLanguages[0]
				changed = true
			}
		}

		if req.TargetLang != nil {
			lang := strings.TrimSpace(*req.TargetLang)
			if !cfg.ValidTargetLang(lang) {
				return false, errInvalidTargetLang
			}
			if cfg.TargetLang != lang {
				cfg.TargetLang = lang
				changed = true
			}
		}

		if req.PanelSlots != nil {
			clean := copyPanelSlots(*req.PanelSlots)
			seen := map[string]bool{}
			next := 1
			for i := range clean {
				clean[i].ID = strings.TrimSpace(clean[i].ID)
				if clean[i].ID == "" || seen[clean[i].ID] {
					for {
						cand := "slot.custom_" + strconv.Itoa(next)
						next++
						if !seen[cand] {
							clean[i].ID = cand
							break
						}
					}
				}
				seen[clean[i].ID] = true
				clean[i].Name = strings.TrimSpace(clean[i].Name)
				clean[i].FlowID = strings.TrimSpace(clean[i].FlowID)
				clean[i].InputSource.FromSlotID = strings.TrimSpace(clean[i].InputSource.FromSlotID)
				if clean[i].Kind == SlotKindLibrary {
					clean[i].FlowID = ""
					clean[i].AllowOCRSwap = false
				} else if clean[i].Kind == SlotKindFlow {
					if _, err := checkFlowBinding(clean[i].FlowID); err != nil {
						return false, err
					}
				}
				if clean[i].InputSource.Kind != InputSlotOutput && clean[i].InputSource.Kind != InputSlotInput {
					clean[i].InputSource.FromSlotID = ""
				}
				if !SlotSupportsOCRSwap(clean[i], all) {
					clean[i].AllowOCRSwap = false
				}
			}
			if err := ValidatePanelSlots(clean, all); err != nil {
				return false, err
			}
			if !slices.Equal(cfg.PanelSlots, clean) {
				cfg.PanelSlots = clean
				changed = true
			}
			if req.OCRFlowID == nil {
				for _, sl := range clean {
					if sl.Kind == SlotKindFlow && sl.InputSource.Kind == InputScreenshot && sl.AllowOCRSwap {
						if f, ok := flowByIDSlice(all, sl.FlowID); ok && (f.Input == MediaImage || f.Input == MediaAny) {
							if cfg.OCRFlowID != sl.FlowID {
								cfg.OCRFlowID = sl.FlowID
								changed = true
							}
						}
						break
					}
				}
			}
		}

		if req.OCRFlowID != nil {
			id := strings.TrimSpace(*req.OCRFlowID)
			f, err := checkFlowBinding(id)
			if err != nil {
				return false, err
			}
			if f.Input != MediaImage && f.Input != MediaAny {
				return false, errors.New("截图识别流水线必须接受图像输入")
			}
			if cfg.OCRFlowID != id {
				cfg.OCRFlowID = id
				changed = true
			}
			for idx := range cfg.PanelSlots {
				if cfg.PanelSlots[idx].Kind == SlotKindFlow && cfg.PanelSlots[idx].InputSource.Kind == InputScreenshot && cfg.PanelSlots[idx].AllowOCRSwap {
					if cfg.PanelSlots[idx].FlowID != id {
						cfg.PanelSlots[idx].FlowID = id
						changed = true
					}
					break
				}
			}
		}

		if req.PanelShortcutFlowID != nil {
			id := strings.TrimSpace(*req.PanelShortcutFlowID)
			if id != "" {
				if _, err := checkFlowBinding(id); err != nil {
					return false, err
				}
			}
			if cfg.PanelShortcutFlowID != id {
				cfg.PanelShortcutFlowID = id
				changed = true
			}
		}

		if req.OCRShortcutFlowID != nil {
			id := strings.TrimSpace(*req.OCRShortcutFlowID)
			if id != "" {
				if _, err := checkFlowBinding(id); err != nil {
					return false, err
				}
			}
			if cfg.OCRShortcutFlowID != id {
				cfg.OCRShortcutFlowID = id
				changed = true
			}
		}

		return changed, nil
	})
	if err != nil {
		return ExternalLayout{}, err
	}
	return c.ExternalGetLayout(), nil
}

func (c *Core) SetBetaUpdates(on bool) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.BetaUpdates == on {
			return false, nil
		}
		cfg.BetaUpdates = on
		return true, nil
	})
}

func (c *Core) SetOnboarded(done bool) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.Onboarded == done {
			return false, nil
		}
		cfg.Onboarded = done
		return true, nil
	})
}

// DismissFreeNotice records that the user acknowledged the one-time
// free-software & anti-resale notice in the main panel.
func (c *Core) DismissFreeNotice() error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.FreeNoticeDismissed {
			return false, nil
		}
		cfg.FreeNoticeDismissed = true
		return true, nil
	})
}

// DiscoverLocalGateways probes localhost for running AI gateways (Magpie,
// Ollama, LM Studio). Returns nil when discovery is disabled (e.g. in tests).
func (c *Core) DiscoverLocalGateways(ctx context.Context) []LocalGateway {
	if c.disableDiscovery {
		return nil
	}
	return DiscoverLocalGateways(ctx, c.discoveryClient)
}

// RefreshCatalog refreshes the cached models.dev provider/model catalog if
// stale or missing.
func (c *Core) RefreshCatalog(ctx context.Context) error {
	if c.catalog == nil {
		return nil
	}
	return c.catalog.Refresh(ctx)
}

// SearchCatalogProviders searches cached models.dev OpenAI-compatible
// providers by name or ID.
func (c *Core) SearchCatalogProviders(query string, limit int) []CatalogProvider {
	if c.catalog == nil {
		return nil
	}
	return c.catalog.SearchProviders(query, limit)
}

// RecommendedFastModels returns curated or models.dev-derived fast everyday
// translation/OCR model IDs for a provider kind or models.dev catalog ID.
func (c *Core) RecommendedFastModels(kind, catalogID string) []string {
	if c.catalog == nil {
		return nil
	}
	return c.catalog.RecommendedFastModels(kind, catalogID)
}

func (c *Core) recordDirectCall(cfg Config, kind HistoryKind, title, flowID, targetLang string, source SourceContext, p Provider, block, stepName, inputText, prompt, outputText string, imagePNG []byte, sentImageToAI bool, elapsed time.Duration, err error) {
	if c.history == nil || cfg.HistoryPaused {
		return
	}
	status := HistoryStatusOK
	stepStatus := "ok"
	errText := ""
	if err != nil {
		errText = err.Error()
		stepStatus = "error"
		if errors.Is(err, context.Canceled) {
			status = HistoryStatusCanceled
		} else {
			status = HistoryStatusError
		}
	}
	ms := elapsed.Milliseconds()
	c.history.Append(HistoryEntry{
		Kind:          kind,
		Status:        status,
		Title:         title,
		FlowID:        flowID,
		TargetLang:    targetLang,
		Source:        source,
		ProviderID:    p.ID,
		ProviderName:  p.Name,
		Model:         p.Model,
		ElapsedMs:     ms,
		InputText:     inputText,
		OutputText:    outputText,
		ErrText:       errText,
		SentImageToAI: sentImageToAI,
		Steps: []HistoryStep{{
			StageIndex:    0,
			StepID:        block,
			StepName:      stepName,
			Block:         block,
			ProviderID:    p.ID,
			ProviderName:  p.Name,
			Model:         p.Model,
			StartMs:       0,
			ElapsedMs:     ms,
			Status:        stepStatus,
			InputText:     inputText,
			Prompt:        prompt,
			OutputText:    outputText,
			ErrText:       errText,
			SentImageToAI: sentImageToAI,
		}},
	}, imagePNG, cfg)
}

func (c *Core) providerNameMap() map[string]string {
	provs := c.store.Snapshot().Config.Providers
	if len(provs) == 0 {
		return nil
	}
	names := make(map[string]string, len(provs))
	for _, p := range provs {
		if p.ID != "" && strings.TrimSpace(p.Name) != "" {
			names[p.ID] = p.Name
		}
	}
	return names
}

func (c *Core) ListHistory(q HistoryQuery) []HistoryEntry {
	if c.history == nil {
		return nil
	}
	return c.history.QueryWithProviders(q, c.providerNameMap())
}

func (c *Core) GetHistory(id string) (HistoryEntry, bool) {
	if c.history == nil {
		return HistoryEntry{}, false
	}
	return c.history.GetWithProviders(id, c.providerNameMap())
}

func (c *Core) HistoryStats() HistoryStats {
	if c.history == nil {
		return HistoryStats{}
	}
	return c.history.StatsWithProviders(time.Now(), c.providerNameMap())
}

func (c *Core) SetHistoryStarred(id string, starred bool) error {
	if c.history == nil {
		return nil
	}
	return c.history.SetStarred(id, starred)
}

func (c *Core) DeleteHistory(id string) error {
	if c.history == nil {
		return nil
	}
	return c.history.Delete(id)
}

func (c *Core) ClearHistory(filter string) error {
	if c.history == nil {
		return nil
	}
	return c.history.Clear(filter)
}

func (c *Core) ReadHistoryImage(id string) ([]byte, error) {
	if c.history == nil {
		return nil, errors.New("历史记录未初始化")
	}
	return c.history.ReadImage(id)
}

func (c *Core) ExportHistoryMarkdown(entries []HistoryEntry) string {
	names := c.providerNameMap()
	if len(names) == 0 || len(entries) == 0 {
		return ExportHistoryMarkdown(entries)
	}
	resolved := make([]HistoryEntry, len(entries))
	for i := range entries {
		resolved[i] = copyHistoryEntry(entries[i])
		applyHistoryProviderNames(&resolved[i], names)
	}
	return ExportHistoryMarkdown(resolved)
}

func (c *Core) SetHistorySettings(s HistorySettings) error {
	days := sanitizeHistoryRetentionDays(s.RetentionDays)
	maxN := sanitizeHistoryMaxEntries(s.MaxEntries)
	var updatedCfg Config
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		if cfg.HistoryPaused == s.Paused &&
			cfg.HistorySaveScreenshots == s.SaveScreenshots &&
			cfg.HistoryRetentionDays == days &&
			cfg.HistoryMaxEntries == maxN {
			updatedCfg = *cfg
			return false, nil
		}
		cfg.HistoryPaused = s.Paused
		cfg.HistorySaveScreenshots = s.SaveScreenshots
		cfg.HistoryRetentionDays = days
		cfg.HistoryMaxEntries = maxN
		updatedCfg = *cfg
		return true, nil
	})
	if err != nil {
		return err
	}
	if c.history != nil {
		_ = c.history.Prune(updatedCfg)
	}
	return nil
}

func (c *Core) SubscribeHistory(fn func()) func() {
	if c.history == nil {
		return func() {}
	}
	return c.history.Subscribe(fn)
}

// SetPrivacyMaskSettings updates the pre-send reversible privacy masking
// toggles and custom word/allowlist rules.
func (c *Core) SetPrivacyMaskSettings(s PrivacyMaskSettings) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		words := sanitizePrivacyWords(s.Words)
		allow := sanitizePrivacyWords(s.Allow)
		if cfg.PrivacyMaskDisabled == !s.Enabled &&
			cfg.PrivacyMaskSecretsDisabled == !s.Secrets &&
			cfg.PrivacyMaskPersonalDisabled == !s.Personal &&
			slices.Equal(cfg.PrivacyMaskWords, words) &&
			slices.Equal(cfg.PrivacyMaskAllow, allow) {
			return false, nil
		}
		cfg.PrivacyMaskDisabled = !s.Enabled
		cfg.PrivacyMaskSecretsDisabled = !s.Secrets
		cfg.PrivacyMaskPersonalDisabled = !s.Personal
		cfg.PrivacyMaskWords = words
		cfg.PrivacyMaskAllow = allow
		return true, nil
	})
}

// PreviewPrivacyMask runs an offline dry-run of the privacy masker for the
// Settings › Advanced "Try it" sandbox.
func (c *Core) PreviewPrivacyMask(text string, s PrivacyMaskSettings) PrivacyMaskPreview {
	return PreviewPrivacyMask(text, s, c.activeSecretValues())
}
