package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Provider kinds, each an OpenAI-compatible chat completions endpoint.
const (
	kindWorkbuddy  = "workbuddy"
	kindDeepseek   = "deepseek"
	kindQwen       = "qwen"
	kindOpenRouter = "openrouter"
	kindOpenAI     = "openai"
	kindAnthropic  = "anthropic"
	kindGemini     = "gemini"
	kindCustom     = "custom"
)

// Provider groups of the onboarding and the settings: "cn" are the
// services reachable in mainland China, "global" those of elsewhere, and
// "" everywhere.
const (
	groupCN     = "cn"
	groupGlobal = "global"
	groupCustom = ""
)

// providerKinds are the kinds the settings offer, in order.
var providerKinds = []struct{ Kind, Name, BaseURL, Group string }{
	{kindWorkbuddy, "WorkBuddy", wbAPI, groupCN},
	{kindDeepseek, "DeepSeek", "https://api.deepseek.com/v1", groupCN},
	{kindQwen, "通义千问", "https://dashscope.aliyuncs.com/compatible-mode/v1", groupCN},
	{kindOpenRouter, "OpenRouter", "https://openrouter.ai/api/v1", groupGlobal},
	{kindOpenAI, "OpenAI", "https://api.openai.com/v1", groupGlobal},
	{kindAnthropic, "Anthropic", "https://api.anthropic.com/v1", groupGlobal},
	{kindGemini, "Gemini", "https://generativelanguage.googleapis.com/v1beta/openai", groupGlobal},
	{kindCustom, "OpenAI 兼容", "http://127.0.0.1:11434/v1", groupCustom},
}

// groupLabel names a provider group in the interface.
func groupLabel(group string) string {
	switch group {
	case groupCN:
		return "中国大陆"
	case groupGlobal:
		return "海外"
	}
	return "自定义"
}

func kindName(kind string) string {
	for _, k := range providerKinds {
		if k.Kind == kind {
			return k.Name
		}
	}
	return kind
}

func kindBaseURL(kind string) string {
	for _, k := range providerKinds {
		if k.Kind == kind {
			return k.BaseURL
		}
	}
	return ""
}

// provider is a configured AI service. Its API key is kept in the system's
// credential store under secretKey.
type provider struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	BaseURL string `json:"baseURL"`
	Model   string `json:"model"`
}

func (p provider) secretKey() string { return "provider." + p.ID }

// label is how the interface names the provider and its model.
func (p provider) label() string {
	m := p.Model
	if m == "" {
		m = "未选模型"
	}
	return p.Name + " · " + m
}

// OCR engines.
const (
	ocrSystem = "system"
	ocrAI     = "ai"
)

// Themes and font sizes of the appearance settings.
var (
	themeLabels    = []string{"浅色", "深色", "跟随系统"}
	fontSizeLabels = []string{"小", "中", "大"}
)

// config is what the app keeps in config.json of the user data directory.
// API keys are kept in the system's credential store instead.
type config struct {
	Providers []provider `json:"providers"`
	// TextProvider, OCRProvider and TemplateProvider are the IDs of the
	// providers translating and rewriting, recognizing screenshots (with
	// OCREngine ocrAI) and writing templates.
	TextProvider     string `json:"textProvider"`
	OCRProvider      string `json:"ocrProvider"`
	TemplateProvider string `json:"templateProvider"`

	TargetLang        string     `json:"targetLang"`
	PanelShortcut     string     `json:"panelShortcut"`
	OCRShortcut       string     `json:"ocrShortcut"`
	SelectionTrigger  bool       `json:"selectionTrigger"`
	ClipboardFallback bool       `json:"clipboardFallback"`
	Blocklist         []string   `json:"blocklist"`
	OCREngine         string     `json:"ocrEngine"`
	Theme             int        `json:"theme"`
	FontSize          int        `json:"fontSize"`
	Templates         []template `json:"templates"`
	Onboarded         bool       `json:"onboarded"`

	// BaseURL and Model are the first version's single provider, read to
	// migrate it.
	BaseURL string `json:"baseURL,omitempty"`
	Model   string `json:"model,omitempty"`
}

const (
	defaultPanelShortcut = "Alt+M"
	defaultOCRShortcut   = "Alt+Shift+M"
)

func defaultConfig() config {
	return config{
		Providers:         []provider{{ID: "openai", Kind: kindOpenAI, Name: "OpenAI", BaseURL: kindBaseURL(kindOpenAI)}},
		TextProvider:      "openai",
		OCRProvider:       "openai",
		TemplateProvider:  "openai",
		TargetLang:        targetLanguages[0],
		PanelShortcut:     defaultPanelShortcut,
		OCRShortcut:       defaultOCRShortcut,
		ClipboardFallback: true,
		Blocklist:         []string{},
		OCREngine:         ocrSystem,
		Theme:             2,
		FontSize:          1,
		Templates:         []template{},
	}
}

// provider returns the provider of id, or the first one.
func (c config) provider(id string) (provider, bool) {
	if i := slices.IndexFunc(c.Providers, func(p provider) bool { return p.ID == id }); i >= 0 {
		return c.Providers[i], true
	}
	if len(c.Providers) > 0 {
		return c.Providers[0], true
	}
	return provider{}, false
}

// blocked reports whether the app of id or name is on the blocklist.
func (c config) blocked(app appInfo) bool {
	for _, b := range c.Blocklist {
		if b = strings.TrimSpace(b); b != "" && (strings.EqualFold(b, app.ID) || strings.EqualFold(b, app.Name)) {
			return true
		}
	}
	return false
}

// newProviderID returns an ID for a provider of kind no provider has.
func (c config) newProviderID(kind string) string {
	id := kind
	for n := 2; slices.ContainsFunc(c.Providers, func(p provider) bool { return p.ID == id }); n++ {
		id = kind + "-" + strconv.Itoa(n)
	}
	return id
}

// loadConfig reads the config at path, the defaults where it has none.
// migrated reports a config of the first version, whose API key is to be
// moved (see migrateKey).
func loadConfig(path string) (c config, migrated bool, err error) {
	c = defaultConfig()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return defaultConfig(), false, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return defaultConfig(), false, err
	}
	if _, ok := raw["providers"]; !ok && c.BaseURL != "" {
		c.Providers = []provider{{ID: "default", Kind: kindCustom, Name: "OpenAI 兼容", BaseURL: c.BaseURL, Model: c.Model}}
		c.TextProvider, c.OCRProvider, c.TemplateProvider = "default", "default", "default"
		migrated = true
	}
	c.BaseURL, c.Model = "", ""
	if c.PanelShortcut == "" {
		c.PanelShortcut = defaultPanelShortcut
	}
	if c.OCREngine == "" {
		c.OCREngine = ocrSystem
	}
	return c, migrated, nil
}

// migrateKey moves the first version's API key to its provider.
func migrateKey(s secretStore) {
	if k, err := s.Get(legacyKeySecret); err == nil && len(k) > 0 {
		if s.Set(provider{ID: "default"}.secretKey(), k) == nil {
			s.Set(legacyKeySecret, nil)
		}
	}
}

const legacyKeySecret = "api-key"

// saveConfig writes c to path, through a temporary file so that a crash
// leaves the old config whole.
func saveConfig(path string, c config) error {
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

// secretStore is the system's credential store, mygo.Secrets.
type secretStore interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
}
