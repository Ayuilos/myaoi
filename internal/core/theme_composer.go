package core

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ThemeDraft is the structured result returned by the AI Theme Composer.
type ThemeDraft struct {
	Name          string      `json:"name"`
	Theme         CustomTheme `json:"theme"`
	Mode          string      `json:"mode,omitempty"`
	GlassMaterial string      `json:"glassMaterial,omitempty"`
	GlassFrost    string      `json:"glassFrost,omitempty"`
	CornerRadius  int         `json:"cornerRadius,omitempty"`
	UIDensity     string      `json:"uiDensity,omitempty"`
	FontFamily    string      `json:"fontFamily,omitempty"`
	MotionStyle   string      `json:"motionStyle,omitempty"`
}

// ThemeDraftPrompt instructs the LLM to return a single JSON object describing
// a cohesive Myaoi theme palette plus optional ergonomic material/typography
// recommendations.
const ThemeDraftPrompt = `You are a visual theme designer for Myaoi (喵译), a native desktop AI translation & reading panel.
Given the user's description of a desired mood, color theme, or reading atmosphere, reply with ONLY ONE valid JSON object (no markdown commentary outside JSON) in this exact schema:
{
  "name": "Short evocative theme name (2-12 chars, matching user language)",
  "sub": "2-4 char vibe subtitle",
  "accent": "#RRGGBB primary brand accent color for light mode",
  "mode": "optional: light | dark | system",
  "glassMaterial": "optional: frosted | clear | solid",
  "glassFrost": "optional: clear | balanced | dense",
  "cornerRadius": 8,
  "uiDensity": "optional: compact | standard | roomy",
  "fontFamily": "optional: sans | serif | mono",
  "motionStyle": "optional: silk | minimal | off",
  "light": {
    "background": "#RRGGBB soft light paper/tinted canvas",
    "surface": "#RRGGBB crisp card surface",
    "text": "#RRGGBB high-contrast dark ink (>= 7:1 on surface)",
    "textMuted": "#RRGGBB muted ink (>= 4.5:1 on surface)",
    "accent": "#RRGGBB",
    "accentText": "#RRGGBB high-contrast ink on accent",
    "grad": ["#RRGGBB", "#RRGGBB", "#RRGGBB"]
  },
  "dark": {
    "background": "#RRGGBB deep tinted dark canvas",
    "surface": "#RRGGBB elevated dark card",
    "text": "#RRGGBB high-contrast light ink (>= 7:1 on surface)",
    "textMuted": "#RRGGBB muted light ink (>= 4.5:1 on surface)",
    "accent": "#RRGGBB bright readable accent in dark mode",
    "accentText": "#RRGGBB high-contrast ink on dark accent",
    "grad": ["#RRGGBB", "#RRGGBB", "#RRGGBB"]
  }
}
Rules:
- Every color MUST be a valid 6-digit hex string (#RRGGBB).
- cornerRadius must be 4, 8, or 12.
- Keep palettes refined, calm, and legible for long-form reading. Never use blinding neon backgrounds.`

type rawThemeDraftJSON struct {
	Name          string       `json:"name"`
	Sub           string       `json:"sub"`
	Accent        string       `json:"accent"`
	Mode          string       `json:"mode"`
	GlassMaterial string       `json:"glassMaterial"`
	GlassFrost    string       `json:"glassFrost"`
	CornerRadius  int          `json:"cornerRadius"`
	UIDensity     string       `json:"uiDensity"`
	FontFamily    string       `json:"fontFamily"`
	MotionStyle   string       `json:"motionStyle"`
	Light         ThemePalette `json:"light"`
	Dark          ThemePalette `json:"dark"`
}

// ParseThemeDraft extracts and validates a ThemeDraft from raw model output,
// Sentinel errors returned by AI theme drafting & parsing.
var (
	ErrThemeDraftEmptyPrompt   = errors.New("请先描述你想要的主题风格")
	ErrThemeDraftInvalidJSON   = errors.New("AI 未返回有效的主题 JSON，请换个描述再试")
	ErrThemeDraftMissingAccent = errors.New("AI 返回的主题缺少有效的十六进制强调色")
)

// ParseThemeDraft parses and sanitizes an LLM's JSON response into a ThemeDraft,
// deriving any missing palette tokens and repairing low-contrast colors so the
// result is always WCAG AA legible.
func ParseThemeDraft(raw string) (ThemeDraft, error) {
	s := strings.TrimSpace(raw)
	if start := strings.IndexByte(s, '{'); start >= 0 {
		if end := strings.LastIndexByte(s, '}'); end > start {
			s = s[start : end+1]
		}
	}
	var parsed rawThemeDraftJSON
	if err := json.Unmarshal([]byte(s), &parsed); err != nil {
		return ThemeDraft{}, ErrThemeDraftInvalidJSON
	}

	accent, ok := NormalizeHexColor(parsed.Accent)
	if !ok {
		accent, ok = NormalizeHexColor(parsed.Light.Accent)
	}
	if !ok {
		accent, ok = NormalizeHexColor(parsed.Dark.Accent)
	}
	if !ok {
		return ThemeDraft{}, ErrThemeDraftMissingAccent
	}

	baseL, baseD, err := DeriveThemeFromAccent(accent)
	if err != nil {
		return ThemeDraft{}, err
	}
	name := strings.TrimSpace(parsed.Name)
	if name == "" {
		name = "AI 定制主题"
	}
	ct := CustomTheme{
		Name:  name,
		Sub:   strings.TrimSpace(parsed.Sub),
		Light: SanitizeThemePalette(parsed.Light, baseL, false),
		Dark:  SanitizeThemePalette(parsed.Dark, baseD, true),
	}
	ct, _ = sanitizeCustomTheme(ct)
	// Keep ID empty on unsaved drafts so SaveCustomTheme always creates a unique entry.
	ct.ID = ""

	out := ThemeDraft{
		Name:  ct.Name,
		Theme: ct,
	}
	if m := strings.TrimSpace(parsed.Mode); m != "" {
		if idx, valid := ParseThemeMode(m); valid {
			out.Mode = ThemeModeName(idx)
		}
	}
	if gm := strings.TrimSpace(parsed.GlassMaterial); gm != "" {
		out.GlassMaterial = NormalizeGlassMaterial(gm)
	}
	if gf := strings.TrimSpace(parsed.GlassFrost); gf != "" {
		out.GlassFrost = NormalizeGlassFrost(gf)
	}
	if parsed.CornerRadius > 0 {
		out.CornerRadius = NormalizeCornerRadius(parsed.CornerRadius)
	}
	if ud := strings.TrimSpace(parsed.UIDensity); ud != "" {
		out.UIDensity = NormalizeUIDensity(ud)
	}
	if ff := strings.TrimSpace(parsed.FontFamily); ff != "" {
		switch strings.ToLower(ff) {
		case FontFamilySans, "sans-serif", "system":
			out.FontFamily = FontFamilySans
		case FontFamilySerif:
			out.FontFamily = FontFamilySerif
		case FontFamilyMono, "monospace":
			out.FontFamily = FontFamilyMono
		}
	}
	if ms := strings.TrimSpace(parsed.MotionStyle); ms != "" {
		out.MotionStyle = NormalizeMotionStyle(ms)
	}
	return out, nil
}

// DraftTheme asks the configured template (or fallback text) provider to design
// a cohesive theme from a natural-language description.
func (c *Core) DraftTheme(ctx context.Context, ask string) (ThemeDraft, error) {
	return c.DraftThemeWithSource(ctx, ask, SourceContext{AppName: "设置", Origin: "system"})
}

// DraftThemeWithSource runs DraftTheme while tagging the caller's SourceContext
// in local execution history.
func (c *Core) DraftThemeWithSource(ctx context.Context, ask string, source SourceContext) (ThemeDraft, error) {
	ask = strings.TrimSpace(ask)
	if ask == "" {
		return ThemeDraft{}, ErrThemeDraftEmptyPrompt
	}
	cfg := c.store.Snapshot().Config
	p, ok := cfg.SceneProvider("template")
	if !ok {
		p, ok = cfg.SceneProvider("text")
	}
	if !ok {
		return ThemeDraft{}, ErrNoProvider
	}
	kind := HistoryKindSystem
	if source.Origin == OriginExternal {
		kind = HistoryKindExternal
	}
	start := time.Now()
	result, err := c.engine.runWithProvider(ctx, p, "", ThemeDraftPrompt, ask, nil, "AI 主题工坊", nil)
	if err != nil {
		c.recordDirectCall(cfg, kind, "AI 主题工坊", "", "", source, p, "theme_draft", "AI 主题工坊", ask, ThemeDraftPrompt, result.Text, nil, false, time.Since(start), err)
		return ThemeDraft{}, err
	}
	draft, perr := ParseThemeDraft(result.Text)
	c.recordDirectCall(cfg, kind, "AI 主题工坊", "", "", source, p, "theme_draft", "AI 主题工坊", ask, ThemeDraftPrompt, result.Text, nil, false, time.Since(start), perr)
	return draft, perr
}
