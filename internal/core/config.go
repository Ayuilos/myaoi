package core

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Provider kinds, each an OpenAI-compatible chat completions endpoint.
const (
	KindWorkbuddy  = "workbuddy"
	KindDeepseek   = "deepseek"
	KindQwen       = "qwen"
	KindChatGPT    = "chatgpt"
	KindOpenRouter = "openrouter"
	KindOpenAI     = "openai"
	KindAnthropic  = "anthropic"
	KindGemini     = "gemini"
	KindMagpie     = "magpie"
	KindOllama     = "ollama"
	KindLMStudio   = "lmstudio"
	KindCustom     = "custom"

	MagpieDefaultBaseURL   = "http://127.0.0.1:3425/v1"
	OllamaDefaultBaseURL   = "http://127.0.0.1:11434/v1"
	LMStudioDefaultBaseURL = "http://127.0.0.1:1234/v1"
)

// IsLocalKind reports whether a kind is a local AI runtime on this machine.
func IsLocalKind(kind string) bool {
	return kind == KindOllama || kind == KindLMStudio || kind == KindMagpie
}

// IsSubscriptionSessionKind reports whether a kind authenticates via a personal
// subscription OAuth/browser session (and should not be auto-enabled for
// external CLI/MCP callers).
func IsSubscriptionSessionKind(kind string) bool {
	return kind == KindWorkbuddy || kind == KindChatGPT
}

// IsKeylessKind reports whether a kind may be used without an API key.
func IsKeylessKind(kind string) bool {
	return kind == KindCustom || IsLocalKind(kind)
}

// NormalizeLocalBaseURL makes endpoints comparable: lower-case scheme and
// host, localhost and ::1 as 127.0.0.1, no trailing slash.
func NormalizeLocalBaseURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return strings.ToLower(strings.TrimRight(raw, "/"))
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "::1" {
		host = "127.0.0.1"
	}
	if port := u.Port(); port != "" {
		host = net.JoinHostPort(host, port)
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	return strings.ToLower(u.Scheme) + "://" + host + path
}

// GatewayMatchesProvider reports whether a discovered local gateway is the
// service an already saved provider points at.
func GatewayMatchesProvider(gw LocalGateway, p Provider) bool {
	if IsLocalKind(gw.Kind) && p.Kind == gw.Kind {
		return true
	}
	if gw.CatalogID != "" && strings.EqualFold(strings.TrimSpace(p.CatalogID), strings.TrimSpace(gw.CatalogID)) {
		return true
	}
	pb := NormalizeLocalBaseURL(p.BaseURL)
	return pb != "" && pb == NormalizeLocalBaseURL(gw.BaseURL)
}

// IsChatModelOption reports whether m is a general chat/translation model
// (excluding dedicated OCR, embedding, rerank, and speech models).
func IsChatModelOption(m ModelOption) bool {
	if m.OCR || IsDedicatedOCRModel(m.ID) {
		return false
	}
	id := strings.ToLower(m.ID)
	for _, k := range []string{"embed", "rerank", "whisper", "tts", "bge-"} {
		if strings.Contains(id, k) {
			return false
		}
	}
	return true
}

// PickDefaultChatModel picks the model to preselect from a list: not an
// embedding, rerank, speech or dedicated OCR model, free ones first.
func PickDefaultChatModel(models []ModelOption) string {
	if len(models) == 0 {
		return ""
	}
	for _, m := range models {
		if m.Free && IsChatModelOption(m) {
			return m.ID
		}
	}
	for _, m := range models {
		if IsChatModelOption(m) {
			return m.ID
		}
	}
	return models[0].ID
}

// IsLoopbackBaseURL reports whether rawURL points to the local loopback
// interface (localhost, *.localhost, 127.0.0.0/8, or ::1). Remote LAN,
// Tailscale, and public endpoints return false.
func IsLoopbackBaseURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// Provider groups of the onboarding and the settings: "cn" are the
// services reachable in mainland China, "global" those of elsewhere, and
// "" everywhere.
const (
	GroupCN     = "cn"
	GroupGlobal = "global"
	GroupCustom = ""
)

// ProviderKind describes one kind of AI service the interface offers.
type ProviderKind struct{ Kind, Name, BaseURL, Group string }

// ProviderKinds are the kinds the settings offer, in order.
var ProviderKinds = []ProviderKind{
	{KindWorkbuddy, "WorkBuddy", WorkBuddyAPI, GroupCN},
	{KindDeepseek, "DeepSeek", "https://api.deepseek.com/v1", GroupCN},
	{KindQwen, "通义千问", "https://dashscope.aliyuncs.com/compatible-mode/v1", GroupCN},
	{KindChatGPT, "ChatGPT", ChatGPTBackendAPI, GroupGlobal},
	{KindOpenRouter, "OpenRouter", "https://openrouter.ai/api/v1", GroupGlobal},
	{KindOpenAI, "OpenAI", "https://api.openai.com/v1", GroupGlobal},
	{KindAnthropic, "Anthropic", "https://api.anthropic.com/v1", GroupGlobal},
	{KindGemini, "Gemini", "https://generativelanguage.googleapis.com/v1beta/openai", GroupGlobal},
	{KindOllama, "Ollama", OllamaDefaultBaseURL, GroupCustom},
	{KindLMStudio, "LM Studio", LMStudioDefaultBaseURL, GroupCustom},
	{KindMagpie, "Magpie", MagpieDefaultBaseURL, GroupCustom},
	{KindCustom, "OpenAI 兼容", "http://127.0.0.1:8080/v1", GroupCustom},
}

// GroupLabel names a provider group in the interface.
func GroupLabel(group string) string {
	switch group {
	case GroupCN:
		return "中国大陆"
	case GroupGlobal:
		return "海外"
	}
	return "本地 / 自定义"
}

// KindName is the display name of a provider kind.
func KindName(kind string) string {
	for _, k := range ProviderKinds {
		if k.Kind == kind {
			return k.Name
		}
	}
	return kind
}

// KindBaseURL is the default endpoint of a provider kind.
func KindBaseURL(kind string) string {
	for _, k := range ProviderKinds {
		if k.Kind == kind {
			return k.BaseURL
		}
	}
	return ""
}

// KindUsesKey reports whether a kind signs in with an API key. Subscription
// kinds (WorkBuddy, ChatGPT) sign in with an account session, and a custom
// endpoint may be open.
func KindUsesKey(kind string) bool {
	return !IsSubscriptionSessionKind(kind) && !IsKeylessKind(kind)
}

// Provider is a configured AI service. Its API key is kept in the secret
// store under SecretKey, never in Config.
type Provider struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	BaseURL   string `json:"baseURL"`
	Model     string `json:"model"`
	CatalogID string `json:"catalogID,omitempty"`
}

// SecretKey is the secret-store key of the provider's API key.
func (p Provider) SecretKey() string { return "provider." + p.ID }

// SessionKey is the secret-store key naming the provider's WorkBuddy
// sign-in metadata.
func (p Provider) SessionKey() string { return p.SecretKey() + ".session" }

// Label is how the interface names the provider and its model.
func (p Provider) Label() string {
	m := p.Model
	if m == "" {
		m = "未选模型"
	}
	return p.Name + " · " + m
}

// OCR engines.
const (
	OCRSystem = "system"
	OCRAI     = "ai"
)

// macOS Dynamic Island display modes.
const (
	DynamicIslandModeAuto     = "auto"
	DynamicIslandModeFloating = "floating"
	DynamicIslandModeNotch    = "notch"
	DynamicIslandModeOff      = "off"
)

// NormalizeDynamicIslandMode maps raw config input onto a supported Dynamic
// Island display mode, defaulting to DynamicIslandModeAuto for empty or unknown
// values.
func NormalizeDynamicIslandMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case DynamicIslandModeAuto:
		return DynamicIslandModeAuto
	case DynamicIslandModeFloating:
		return DynamicIslandModeFloating
	case DynamicIslandModeNotch:
		return DynamicIslandModeNotch
	case DynamicIslandModeOff:
		return DynamicIslandModeOff
	default:
		return DynamicIslandModeAuto
	}
}

// Themes and font sizes of the appearance settings.
var (
	ThemeLabels    = []string{"浅色", "深色", "跟随系统"}
	FontSizeLabels = []string{"小", "中", "大"}
)

// Config is what the app keeps in config.json of the user data directory.
// API keys are kept in the secret store instead.
type Config struct {
	Providers []Provider `json:"providers"`
	// TextProvider, OCRProvider and TemplateProvider are the IDs of the
	// providers translating and rewriting, recognizing screenshots (with
	// OCREngine OCRAI) and writing templates. TextModel, OCRModel and
	// TemplateModel optionally override the chosen provider's default Model
	// for that scene (empty means follow the provider's default Model).
	TextProvider     string `json:"textProvider"`
	OCRProvider      string `json:"ocrProvider"`
	TemplateProvider string `json:"templateProvider"`
	TextModel        string `json:"textModel,omitempty"`
	OCRModel         string `json:"ocrModel,omitempty"`
	TemplateModel    string `json:"templateModel,omitempty"`

	TargetLang                  string      `json:"targetLang"`
	CustomTargetLanguages       []string    `json:"customTargetLanguages,omitempty"`
	PanelShortcut               string      `json:"panelShortcut"`
	OCRShortcut                 string      `json:"ocrShortcut"`
	PanelShortcutFlowID         string      `json:"panelShortcutFlowID,omitempty"`
	OCRShortcutFlowID           string      `json:"ocrShortcutFlowID,omitempty"`
	SelectionTrigger            bool        `json:"selectionTrigger"`
	ClipboardFallback           bool        `json:"clipboardFallback"`
	Blocklist                   []string    `json:"blocklist"`
	OCREngine                   string      `json:"ocrEngine"`
	OCRProtocol                 string      `json:"ocrProtocol,omitempty"`
	TTSEngine                   string      `json:"ttsEngine,omitempty"`
	TTSProvider                 string      `json:"ttsProvider,omitempty"`
	TTSModel                    string      `json:"ttsModel,omitempty"`
	TTSVoice                    string      `json:"ttsVoice,omitempty"`
	TTSRate                     float64     `json:"ttsRate,omitempty"`
	TTSAutoSpeak                string      `json:"ttsAutoSpeak,omitempty"`
	TTSCacheDisabled            bool        `json:"ttsCacheDisabled,omitempty"`
	Theme                       int           `json:"theme"`
	FontSize                    int           `json:"fontSize"`
	ThemePreset                 string        `json:"themePreset,omitempty"`
	CustomAccent                string        `json:"customAccent,omitempty"`
	CustomPalette               *CustomTheme  `json:"customPalette,omitempty"`
	CustomThemes                []CustomTheme `json:"customThemes,omitempty"`
	GlassMaterial               string        `json:"glassMaterial,omitempty"`
	GlassFrost                  string        `json:"glassFrost,omitempty"`
	WindowOpacity               float64       `json:"windowOpacity,omitempty"`
	CornerRadius                int           `json:"cornerRadius,omitempty"`
	UIDensity                   string        `json:"uiDensity,omitempty"`
	FontFamily                  string        `json:"fontFamily,omitempty"`
	PanelWidthMode              string        `json:"panelWidthMode,omitempty"`
	PanelCustomPos              bool          `json:"panelCustomPos,omitempty"`
	PanelPosX                   int           `json:"panelPosX,omitempty"`
	PanelPosY                   int           `json:"panelPosY,omitempty"`
	MotionStyle                 string        `json:"motionStyle,omitempty"`
	TrayIconStyle               string        `json:"trayIconStyle,omitempty"`
	DynamicIslandMode           string        `json:"dynamicIslandMode,omitempty"`
	DynamicIslandAlwaysShow     bool        `json:"dynamicIslandAlwaysShow,omitempty"`
	Templates                   []Template  `json:"templates"`
	Flows                       []Flow      `json:"flows,omitempty"`
	OCRFlowID                   string      `json:"ocrFlowID,omitempty"`
	PanelSlots                  []PanelSlot `json:"panelSlots,omitempty"`
	AllowExternalBlocks         bool        `json:"allowExternalBlocks,omitempty"`
	AllowSystemBlocks           bool        `json:"allowSystemBlocks,omitempty"`
	ExternalAPIEnabled           bool        `json:"externalAPIEnabled,omitempty"`
	ExternalProviders            []string    `json:"externalProviders,omitempty"`
	ExternalHistoryMode          string      `json:"externalHistoryMode,omitempty"`
	ExternalAllowLayout          bool        `json:"externalAllowLayout,omitempty"`
	ExternalAllowElevatedTrigger bool        `json:"externalAllowElevatedTrigger,omitempty"`
	ExternalAllowDesktop         bool        `json:"externalAllowDesktop,omitempty"`
	HistoryPaused               bool        `json:"historyPaused,omitempty"`
	HistorySaveScreenshots      bool        `json:"historySaveScreenshots,omitempty"`
	HistoryRetentionDays        int         `json:"historyRetentionDays,omitempty"`
	HistoryMaxEntries           int         `json:"historyMaxEntries,omitempty"`
	PrivacyMaskDisabled         bool        `json:"privacyMaskDisabled,omitempty"`
	PrivacyMaskSecretsDisabled  bool        `json:"privacyMaskSecretsDisabled,omitempty"`
	PrivacyMaskPersonalDisabled bool        `json:"privacyMaskPersonalDisabled,omitempty"`
	PrivacyMaskWords            []string    `json:"privacyMaskWords,omitempty"`
	PrivacyMaskAllow            []string    `json:"privacyMaskAllow,omitempty"`
	BetaUpdates                 bool        `json:"betaUpdates,omitempty"`
	Onboarded                   bool        `json:"onboarded"`
	FreeNoticeDismissed         bool        `json:"freeNoticeDismissed,omitempty"`

	// BaseURL and Model are the first version's single provider, read to
	// migrate it.
	BaseURL string `json:"baseURL,omitempty"`
	Model   string `json:"model,omitempty"`
}

const (
	DefaultPanelShortcut        = "Alt+M"
	DefaultOCRShortcut          = "Alt+Shift+M"
	DefaultHistoryRetentionDays = 90
	DefaultHistoryMaxEntries    = 2000

	ExternalHistoryOff     = "off"
	ExternalHistoryStarred = "starred"
	ExternalHistoryAll     = "all"
)

// ExternalPermissions holds the opt-in extended capabilities exposed over the
// local CLI / MCP Unix socket. All fields default to off/false.
type ExternalPermissions struct {
	HistoryMode          string `json:"historyMode"`          // "off" | "starred" | "all"
	AllowLayout          bool   `json:"allowLayout"`          // panel tabs, OCR flow, shortcut flow targets, target languages
	AllowElevatedTrigger bool   `json:"allowElevatedTrigger"` // master gate for triggering human-authorized elevated flows by ID
	AllowDesktop         bool   `json:"allowDesktop"`         // summon/populate main panel & interactive screenshot capture
}

// ValidExternalHistoryMode reports whether m is a supported external history read mode.
func ValidExternalHistoryMode(m string) bool {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "", ExternalHistoryOff, ExternalHistoryStarred, ExternalHistoryAll:
		return true
	default:
		return false
	}
}

// NormalizeExternalHistoryMode canonicalizes an external history mode to off/starred/all.
func NormalizeExternalHistoryMode(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case ExternalHistoryStarred:
		return ExternalHistoryStarred
	case ExternalHistoryAll:
		return ExternalHistoryAll
	default:
		return ExternalHistoryOff
	}
}

// ExternalPermissions returns the normalized opt-in external permissions of c.
func (c Config) ExternalPermissions() ExternalPermissions {
	return ExternalPermissions{
		HistoryMode:          NormalizeExternalHistoryMode(c.ExternalHistoryMode),
		AllowLayout:          c.ExternalAllowLayout,
		AllowElevatedTrigger: c.ExternalAllowElevatedTrigger,
		AllowDesktop:         c.ExternalAllowDesktop,
	}
}

// HistorySettings bundles the user-configurable history recording and retention options.
type HistorySettings struct {
	Paused          bool
	SaveScreenshots bool
	RetentionDays   int
	MaxEntries      int
}

// HistorySettings returns the normalized history configuration of c.
func (c Config) HistorySettings() HistorySettings {
	return HistorySettings{
		Paused:          c.HistoryPaused,
		SaveScreenshots: c.HistorySaveScreenshots,
		RetentionDays:   sanitizeHistoryRetentionDays(c.HistoryRetentionDays),
		MaxEntries:      sanitizeHistoryMaxEntries(c.HistoryMaxEntries),
	}
}

// PrivacyMaskSettings returns the normalized pre-send privacy masking config.
// Enabled, Secrets, and Personal all default to true.
func (c Config) PrivacyMaskSettings() PrivacyMaskSettings {
	return PrivacyMaskSettings{
		Enabled:  !c.PrivacyMaskDisabled,
		Secrets:  !c.PrivacyMaskSecretsDisabled,
		Personal: !c.PrivacyMaskPersonalDisabled,
		Words:    sanitizePrivacyWords(c.PrivacyMaskWords),
		Allow:    sanitizePrivacyWords(c.PrivacyMaskAllow),
	}
}

func sanitizeHistoryRetentionDays(v int) int {
	switch v {
	case 7, 30, 90, 365, -1:
		return v
	default:
		return DefaultHistoryRetentionDays
	}
}

func sanitizeHistoryMaxEntries(v int) int {
	switch v {
	case 500, 1000, 2000, 5000, -1:
		return v
	default:
		return DefaultHistoryMaxEntries
	}
}

// DefaultConfig returns the configuration of a first run.
func DefaultConfig() Config {
	return Config{
		Providers:            []Provider{{ID: "openai", Kind: KindOpenAI, Name: "OpenAI", BaseURL: KindBaseURL(KindOpenAI)}},
		TextProvider:         "openai",
		OCRProvider:          "openai",
		TemplateProvider:     "openai",
		TargetLang:           TargetLanguages[0],
		PanelShortcut:        DefaultPanelShortcut,
		OCRShortcut:          DefaultOCRShortcut,
		ClipboardFallback:    true,
		Blocklist:            []string{},
		OCREngine:            OCRSystem,
		OCRProtocol:          string(OCRProtocolAuto),
		TTSEngine:            TTSSystem,
		TTSRate:              DefaultTTSRate,
		TTSAutoSpeak:         TTSAutoOff,
		Theme:                2,
		FontSize:             1,
		ThemePreset:          ThemePresetKaki,
		GlassMaterial:        GlassMaterialFrosted,
		GlassFrost:           GlassFrostBalanced,
		WindowOpacity:        DefaultWindowOpacity,
		CornerRadius:         DefaultCornerRadius,
		UIDensity:            UIDensityStandard,
		FontFamily:           FontFamilySans,
		PanelWidthMode:       PanelWidthStandard,
		MotionStyle:          MotionStyleSilk,
		TrayIconStyle:        TrayIconTemplate,
		DynamicIslandMode:    DynamicIslandModeAuto,
		Templates:            []Template{},
		Flows:                []Flow{},
		OCRFlowID:            "builtin.ocr_translate",
		PanelSlots:           DefaultPanelSlots(),
		HistoryRetentionDays: DefaultHistoryRetentionDays,
		HistoryMaxEntries:    DefaultHistoryMaxEntries,
	}
}

// Provider returns the provider of id, or the first one.
func (c Config) Provider(id string) (Provider, bool) {
	if i := slices.IndexFunc(c.Providers, func(p Provider) bool { return p.ID == id }); i >= 0 {
		return c.Providers[i], true
	}
	if len(c.Providers) > 0 {
		return c.Providers[0], true
	}
	return Provider{}, false
}

// SceneTarget binds one scene ("text", "ocr", "template") to a provider and
// optional model override (empty uses the provider's default Model).
type SceneTarget struct {
	ProviderID string
	Model      string
}

// SceneProvider returns the configured Provider for scene ("text", "ocr",
// "template"), with its Model overridden by the scene's specific model when
// non-empty.
func (c Config) SceneProvider(scene string) (Provider, bool) {
	var provID, model string
	switch scene {
	case "ocr":
		provID, model = c.OCRProvider, c.OCRModel
	case "template":
		provID, model = c.TemplateProvider, c.TemplateModel
	case "tts":
		provID, model = c.TTSProvider, c.TTSModel
		if provID == "" {
			provID = c.TextProvider
		}
	default:
		provID, model = c.TextProvider, c.TextModel
	}
	p, ok := c.Provider(provID)
	if !ok {
		return Provider{}, false
	}
	if m := strings.TrimSpace(model); m != "" {
		p.Model = m
	}
	return p, true
}

// AllTargetLanguages returns the built-in target languages followed by any
// configured custom target languages.
func (c Config) AllTargetLanguages() []string {
	return AllTargetLanguages(c.CustomTargetLanguages)
}

// ValidTargetLang reports whether lang is in built-in TargetLanguages or
// configured CustomTargetLanguages.
func (c Config) ValidTargetLang(lang string) bool {
	if ValidTargetLang(lang) {
		return true
	}
	return slices.Contains(c.CustomTargetLanguages, lang)
}

// ProviderExact returns only the provider whose ID is id.
func (c Config) ProviderExact(id string) (Provider, bool) {
	if i := slices.IndexFunc(c.Providers, func(p Provider) bool { return p.ID == id }); i >= 0 {
		return c.Providers[i], true
	}
	return Provider{}, false
}

// Blocked reports whether the app of id or name is on the blocklist.
func (c Config) Blocked(app AppInfo) bool {
	for _, b := range c.Blocklist {
		if b = strings.TrimSpace(b); b != "" && (strings.EqualFold(b, app.ID) || strings.EqualFold(b, app.Name)) {
			return true
		}
	}
	return false
}

// NewProviderID returns an ID for a provider of kind no provider has.
func (c Config) NewProviderID(kind string) string {
	id := kind
	for n := 2; slices.ContainsFunc(c.Providers, func(p Provider) bool { return p.ID == id }); n++ {
		id = kind + "-" + strconv.Itoa(n)
	}
	return id
}

// LoadConfig reads the config at path, the defaults where it has none.
// migrated reports a config of the first version, whose API key is to be
// moved (see MigrateLegacyKey).
func LoadConfig(path string) (c Config, migrated bool, err error) {
	c = DefaultConfig()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return DefaultConfig(), false, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return DefaultConfig(), false, err
	}
	if _, ok := raw["providers"]; !ok && c.BaseURL != "" {
		c.Providers = []Provider{{ID: "default", Kind: KindCustom, Name: "OpenAI 兼容", BaseURL: c.BaseURL, Model: c.Model}}
		c.TextProvider, c.OCRProvider, c.TemplateProvider = "default", "default", "default"
		migrated = true
	}
	c.BaseURL, c.Model = "", ""
	if c.PanelShortcut == "" {
		c.PanelShortcut = DefaultPanelShortcut
	}
	if c.OCREngine == "" {
		c.OCREngine = OCRSystem
	}
	c.sanitize()
	return c, migrated, nil
}

// sanitize clamps hand-edited or forward-compatible config values back into
// the closed enumerations the kernel can safely interpolate or interpret.
// Unknown JSON keys are ignored by encoding/json; this pass handles values
// whose keys are known but whose contents are not.
func (c *Config) sanitize() {
	defaults := DefaultConfig()
	if len(c.CustomTargetLanguages) > 0 {
		seen := make(map[string]bool, len(TargetLanguages)+len(c.CustomTargetLanguages))
		for _, x := range TargetLanguages {
			seen[strings.ToLower(x)] = true
		}
		clean := make([]string, 0, len(c.CustomTargetLanguages))
		for _, raw := range c.CustomTargetLanguages {
			lang, err := ValidateCustomTargetLang(raw)
			if err != nil {
				continue
			}
			key := strings.ToLower(lang)
			if seen[key] {
				continue
			}
			seen[key] = true
			clean = append(clean, lang)
		}
		c.CustomTargetLanguages = clean
	}
	if !c.ValidTargetLang(c.TargetLang) {
		c.TargetLang = defaults.TargetLang
	}
	if c.Theme < 0 || c.Theme >= len(ThemeLabels) {
		c.Theme = defaults.Theme
	}
	if c.FontSize < 0 || c.FontSize >= len(FontSizeLabels) {
		c.FontSize = defaults.FontSize
	}
	c.sanitizeAppearance()
	c.DynamicIslandMode = NormalizeDynamicIslandMode(c.DynamicIslandMode)
	if c.OCREngine != OCRSystem && c.OCREngine != OCRAI {
		c.OCREngine = OCRSystem
	}
	c.OCRProtocol = string(NormalizeOCRProtocol(c.OCRProtocol))
	c.TextModel = strings.TrimSpace(c.TextModel)
	c.OCRModel = strings.TrimSpace(c.OCRModel)
	c.TemplateModel = strings.TrimSpace(c.TemplateModel)
	c.sanitizeSceneProviders()
	c.Templates = slices.DeleteFunc(c.Templates, func(t Template) bool {
		return t.Builtin || strings.HasPrefix(t.ID, "builtin.")
	})
	c.Flows = slices.DeleteFunc(c.Flows, func(f Flow) bool {
		return f.Builtin || strings.HasPrefix(f.ID, "builtin.")
	})
	flows := AllFlows(c.Flows, c.Templates)
	if i := slices.IndexFunc(flows, func(f Flow) bool { return f.ID == c.OCRFlowID }); i < 0 || (flows[i].Input != MediaImage && flows[i].Input != MediaAny) {
		c.OCRFlowID = defaults.OCRFlowID
	}
	c.PanelShortcutFlowID = strings.TrimSpace(c.PanelShortcutFlowID)
	if c.PanelShortcutFlowID != "" && !slices.ContainsFunc(flows, func(f Flow) bool { return f.ID == c.PanelShortcutFlowID }) {
		c.PanelShortcutFlowID = ""
	}
	c.OCRShortcutFlowID = strings.TrimSpace(c.OCRShortcutFlowID)
	if c.OCRShortcutFlowID != "" && !slices.ContainsFunc(flows, func(f Flow) bool { return f.ID == c.OCRShortcutFlowID }) {
		c.OCRShortcutFlowID = ""
	}
	c.PanelSlots = sanitizePanelSlots(c.PanelSlots, c.OCRFlowID, flows)
	c.HistoryRetentionDays = sanitizeHistoryRetentionDays(c.HistoryRetentionDays)
	c.HistoryMaxEntries = sanitizeHistoryMaxEntries(c.HistoryMaxEntries)
	c.PrivacyMaskWords = sanitizePrivacyWords(c.PrivacyMaskWords)
	c.PrivacyMaskAllow = sanitizePrivacyWords(c.PrivacyMaskAllow)
	if len(c.ExternalProviders) > 0 {
		seen := map[string]bool{}
		clean := make([]string, 0, len(c.ExternalProviders))
		for _, id := range c.ExternalProviders {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			if len(c.Providers) > 0 {
				if _, ok := c.ProviderExact(id); !ok {
					continue
				}
			}
			seen[id] = true
			clean = append(clean, id)
		}
		c.ExternalProviders = clean
	}
	if mode := NormalizeExternalHistoryMode(c.ExternalHistoryMode); mode == ExternalHistoryOff {
		c.ExternalHistoryMode = ""
	} else {
		c.ExternalHistoryMode = mode
	}
}

func (c *Config) sanitizeAppearance() {
	if len(c.CustomThemes) > 0 {
		seen := make(map[string]bool, len(c.CustomThemes))
		clean := make([]CustomTheme, 0, min(len(c.CustomThemes), maxCustomThemes))
		for _, raw := range c.CustomThemes {
			ct, ok := sanitizeCustomTheme(raw)
			if !ok {
				continue
			}
			if seen[ct.ID] {
				continue
			}
			seen[ct.ID] = true
			clean = append(clean, ct)
			if len(clean) >= maxCustomThemes {
				break
			}
		}
		c.CustomThemes = clean
	}
	if c.CustomPalette != nil {
		cp, _ := sanitizeCustomTheme(*c.CustomPalette)
		cp.ID = ThemePresetCustom
		cp.Builtin = false
		c.CustomPalette = &cp
		if c.CustomAccent == "" {
			c.CustomAccent = cp.Light.Accent
		}
	}
	if hex, ok := NormalizeHexColor(c.CustomAccent); ok {
		c.CustomAccent = hex
	} else {
		c.CustomAccent = ""
	}
	preset := strings.TrimSpace(c.ThemePreset)
	switch {
	case preset == "":
		c.ThemePreset = ThemePresetKaki
	case strings.EqualFold(preset, ThemePresetCustom):
		if c.CustomAccent != "" || c.CustomPalette != nil {
			c.ThemePreset = ThemePresetCustom
			if c.CustomPalette != nil && c.CustomAccent == "" {
				c.CustomAccent = c.CustomPalette.Light.Accent
			}
		} else {
			c.ThemePreset = ThemePresetKaki
		}
	case IsBuiltinThemeID(preset):
		c.ThemePreset = strings.ToLower(preset)
	case slices.ContainsFunc(c.CustomThemes, func(t CustomTheme) bool { return t.ID == preset }):
		c.ThemePreset = preset
	default:
		c.ThemePreset = ThemePresetKaki
	}
	c.GlassMaterial = NormalizeGlassMaterial(c.GlassMaterial)
	c.GlassFrost = NormalizeGlassFrost(c.GlassFrost)
	c.WindowOpacity = NormalizeWindowOpacity(c.WindowOpacity)
	c.CornerRadius = NormalizeCornerRadius(c.CornerRadius)
	c.UIDensity = NormalizeUIDensity(c.UIDensity)
	c.FontFamily = NormalizeFontFamily(c.FontFamily)
	c.PanelWidthMode = NormalizePanelWidthMode(c.PanelWidthMode)
	c.MotionStyle = NormalizeMotionStyle(c.MotionStyle)
	c.TrayIconStyle = NormalizeTrayIconStyle(c.TrayIconStyle)
}

func (c *Config) sanitizeSceneProviders() {
	if len(c.Providers) == 0 {
		return
	}
	fallbackID := c.Providers[0].ID
	repair := func(id, model *string) {
		*id = strings.TrimSpace(*id)
		if _, ok := c.ProviderExact(*id); !ok {
			*id = fallbackID
			*model = ""
		}
	}
	repair(&c.TextProvider, &c.TextModel)
	repair(&c.OCRProvider, &c.OCRModel)
	repair(&c.TemplateProvider, &c.TemplateModel)
	c.TTSProvider = strings.TrimSpace(c.TTSProvider)
	if c.TTSProvider != "" {
		if _, ok := c.ProviderExact(c.TTSProvider); !ok {
			c.TTSProvider = ""
			c.TTSModel = ""
		}
	}
}

// MigrateLegacyKey moves the first version's API key to its provider.
func MigrateLegacyKey(s SecretStore) {
	if k, err := s.Get(LegacyKeySecret); err == nil && len(k) > 0 {
		if s.Set((Provider{ID: "default"}).SecretKey(), k) == nil {
			_ = s.Set(LegacyKeySecret, nil)
		}
	}
}

// LegacyKeySecret is the first version's credential-store key.
const LegacyKeySecret = "api-key"

// SaveConfig writes c to path, through a temporary file so that a crash
// leaves the old config whole.
func SaveConfig(path string, c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ErrInvalidBaseURL reports a provider base URL that does not use http:// or https://.
var ErrInvalidBaseURL = errors.New("接口地址需要以 https:// 或 http:// 开头")

// ValidateBaseURL rejects endpoints that are not HTTP or HTTPS URLs.
func ValidateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ErrInvalidBaseURL
	}
	return nil
}

// SecretStore is the credential store backing the vault. It is deliberately
// the shape of mygo.Secrets without depending on mygo.
type SecretStore interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
}

func copyConfig(c Config) Config {
	c.Providers = append([]Provider(nil), c.Providers...)
	c.CustomTargetLanguages = append([]string(nil), c.CustomTargetLanguages...)
	c.Blocklist = append([]string(nil), c.Blocklist...)
	c.Templates = append([]Template(nil), c.Templates...)
	c.CustomThemes = append([]CustomTheme(nil), c.CustomThemes...)
	if c.CustomPalette != nil {
		cp := *c.CustomPalette
		c.CustomPalette = &cp
	}
	c.Flows = copyFlows(c.Flows)
	c.PanelSlots = copyPanelSlots(c.PanelSlots)
	c.ExternalProviders = append([]string(nil), c.ExternalProviders...)
	c.PrivacyMaskWords = append([]string(nil), c.PrivacyMaskWords...)
	c.PrivacyMaskAllow = append([]string(nil), c.PrivacyMaskAllow...)
	return c
}
