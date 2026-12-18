package core

import (
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Theme preset IDs.
const (
	ThemePresetKaki     = "kaki"
	ThemePresetCerulean = "cerulean"
	ThemePresetMatcha   = "matcha"
	ThemePresetObsidian = "obsidian"
	ThemePresetNord     = "nord"
	ThemePresetRose     = "rose"
	ThemePresetCustom   = "custom"
)

// Window backdrop glass materials.
const (
	GlassMaterialFrosted = "frosted"
	GlassMaterialClear   = "clear"
	GlassMaterialSolid   = "solid"
	GlassMaterialAcrylic = "acrylic"
	GlassMaterialMica    = "mica"
)

// Card frosting density levels.
const (
	GlassFrostClear    = "clear"
	GlassFrostBalanced = "balanced"
	GlassFrostDense    = "dense"
)

// UI spacing density levels.
const (
	UIDensityCompact  = "compact"
	UIDensityStandard = "standard"
	UIDensityRoomy    = "roomy"
)

// Built-in font family presets.
const (
	FontFamilySans  = "sans"
	FontFamilySerif = "serif"
	FontFamilyMono  = "mono"
)

// Main panel width presets.
const (
	PanelWidthCompact  = "compact"
	PanelWidthStandard = "standard"
	PanelWidthWide     = "wide"
)

// Streaming silk-light motion modes.
const (
	MotionStyleSilk    = "silk"
	MotionStyleMinimal = "minimal"
	MotionStyleOff     = "off"
)

// Menu-bar tray icon styles (primarily macOS).
const (
	TrayIconTemplate = "template"
	TrayIconColor    = "color"
)

const (
	DefaultWindowOpacity = 1.0
	MinWindowOpacity     = 0.75
	MaxWindowOpacity     = 1.0
	DefaultCornerRadius  = 8
	maxCustomThemes      = 32
)

// ThemePalette holds one complete Light or Dark color token set as uppercase
// #RRGGBB strings, keeping internal/core pure Go stdlib.
type ThemePalette struct {
	Background     string    `json:"background"`
	Surface        string    `json:"surface"`
	SurfaceHover   string    `json:"surfaceHover"`
	SurfacePressed string    `json:"surfacePressed"`
	Border         string    `json:"border"`
	BorderStrong   string    `json:"borderStrong"`
	Text           string    `json:"text"`
	TextMuted      string    `json:"textMuted"`
	Accent         string    `json:"accent"`
	AccentHover    string    `json:"accentHover"`
	AccentPressed  string    `json:"accentPressed"`
	AccentText     string    `json:"accentText"`
	Grad           [3]string `json:"grad"`
}

// CustomTheme describes a paired Light + Dark theme preset or user-saved theme.
type CustomTheme struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Sub     string       `json:"sub,omitempty"`
	Builtin bool         `json:"builtin,omitempty"`
	Light   ThemePalette `json:"light"`
	Dark    ThemePalette `json:"dark"`
}

// AppearanceUpdate applies a partial update to user appearance preferences.
// Any nil field is left unchanged.
type AppearanceUpdate struct {
	Theme          *int     `json:"theme,omitempty"`
	ThemePreset    *string      `json:"themePreset,omitempty"`
	CustomAccent   *string      `json:"customAccent,omitempty"`
	CustomPalette  *CustomTheme `json:"customPalette,omitempty"`
	GlassMaterial  *string  `json:"glassMaterial,omitempty"`
	GlassFrost     *string  `json:"glassFrost,omitempty"`
	WindowOpacity  *float64 `json:"windowOpacity,omitempty"`
	CornerRadius   *int     `json:"cornerRadius,omitempty"`
	UIDensity      *string  `json:"uiDensity,omitempty"`
	FontFamily     *string  `json:"fontFamily,omitempty"`
	FontSize       *int     `json:"fontSize,omitempty"`
	PanelWidthMode *string  `json:"panelWidthMode,omitempty"`
	MotionStyle    *string  `json:"motionStyle,omitempty"`
	TrayIconStyle  *string  `json:"trayIconStyle,omitempty"`
}

// ExternalThemeState describes the active appearance configuration and
// available themes exposed over local CLI/MCP.
type ExternalThemeState struct {
	Mode           string        `json:"mode"`
	Theme          int           `json:"theme"`
	Preset         string        `json:"preset"`
	CustomAccent   string        `json:"customAccent,omitempty"`
	ActiveTheme    CustomTheme   `json:"activeTheme"`
	GlassMaterial  string        `json:"glassMaterial"`
	GlassFrost     string        `json:"glassFrost"`
	WindowOpacity  float64       `json:"windowOpacity"`
	CornerRadius   int           `json:"cornerRadius"`
	UIDensity      string        `json:"uiDensity"`
	FontFamily     string        `json:"fontFamily"`
	FontSize       int           `json:"fontSize"`
	FontSizePx     int           `json:"fontSizePx"`
	PanelWidthMode string        `json:"panelWidthMode"`
	MotionStyle    string        `json:"motionStyle"`
	TrayIconStyle  string        `json:"trayIconStyle"`
	BuiltinThemes  []CustomTheme `json:"builtinThemes"`
	CustomThemes   []CustomTheme `json:"customThemes,omitempty"`
}

var builtinThemes = []CustomTheme{
	{
		ID:      ThemePresetKaki,
		Name:    "柿染 Kaki",
		Sub:     "品牌默认",
		Builtin: true,
		Light: ThemePalette{
			Background:     "#FBF6EE",
			Surface:        "#FFFDF9",
			SurfaceHover:   "#F4ECE0",
			SurfacePressed: "#EBDFCE",
			Border:         "#E8DAC8",
			BorderStrong:   "#D2BFA9",
			Text:           "#2C1B18",
			TextMuted:      "#6E564E",
			Accent:         "#BC5638",
			AccentHover:    "#A6492D",
			AccentPressed:  "#8F3D24",
			AccentText:     "#FFFDF9",
			Grad:           [3]string{"#D65E3A", "#9E3D26", "#5C2420"},
		},
		Dark: ThemePalette{
			Background:     "#1A1413",
			Surface:        "#261D1B",
			SurfaceHover:   "#322623",
			SurfacePressed: "#3D2E2A",
			Border:         "#3C2E2A",
			BorderStrong:   "#54413B",
			Text:           "#F6EDE2",
			TextMuted:      "#AD988D",
			Accent:         "#F18F50",
			AccentHover:    "#F5A068",
			AccentPressed:  "#DC7A3D",
			AccentText:     "#2A1210",
			Grad:           [3]string{"#D65E3A", "#9E3D26", "#5C2420"},
		},
	},
	{
		ID:      ThemePresetCerulean,
		Name:    "晴空 Cerulean",
		Sub:     "天青通透",
		Builtin: true,
		Light: ThemePalette{
			Background:     "#F2F7FC",
			Surface:        "#FFFFFF",
			SurfaceHover:   "#E6F0FA",
			SurfacePressed: "#D7E6F5",
			Border:         "#D0E0F0",
			BorderStrong:   "#A8C4DF",
			Text:           "#142230",
			TextMuted:      "#53697E",
			Accent:         "#2E77B8",
			AccentHover:    "#24639C",
			AccentPressed:  "#1C5182",
			AccentText:     "#FFFFFF",
			Grad:           [3]string{"#4996D8", "#2E77B8", "#1B4A78"},
		},
		Dark: ThemePalette{
			Background:     "#101822",
			Surface:        "#172230",
			SurfaceHover:   "#202F42",
			SurfacePressed: "#293B52",
			Border:         "#2A3C52",
			BorderStrong:   "#3F5875",
			Text:           "#EAF2FA",
			TextMuted:      "#8EA6BF",
			Accent:         "#6CB4EE",
			AccentHover:    "#86C4F4",
			AccentPressed:  "#529EDB",
			AccentText:     "#0E1D2D",
			Grad:           [3]string{"#4996D8", "#2E77B8", "#1B4A78"},
		},
	},
	{
		ID:      ThemePresetMatcha,
		Name:    "竹青 Matcha",
		Sub:     "松烟护眼",
		Builtin: true,
		Light: ThemePalette{
			Background:     "#F3F7F4",
			Surface:        "#FCFDFB",
			SurfaceHover:   "#E6EFE9",
			SurfacePressed: "#D8E6DD",
			Border:         "#D2E2D7",
			BorderStrong:   "#AEC8B7",
			Text:           "#18261E",
			TextMuted:      "#546B5D",
			Accent:         "#3B7A57",
			AccentHover:    "#2F6547",
			AccentPressed:  "#255239",
			AccentText:     "#FCFDFB",
			Grad:           [3]string{"#549B73", "#3B7A57", "#214B34"},
		},
		Dark: ThemePalette{
			Background:     "#111915",
			Surface:        "#1A251F",
			SurfaceHover:   "#23322A",
			SurfacePressed: "#2D3F35",
			Border:         "#2C3E34",
			BorderStrong:   "#415C4D",
			Text:           "#EBF4EE",
			TextMuted:      "#93AE9E",
			Accent:         "#79C298",
			AccentHover:    "#91D0AC",
			AccentPressed:  "#61AD82",
			AccentText:     "#0F2117",
			Grad:           [3]string{"#549B73", "#3B7A57", "#214B34"},
		},
	},
	{
		ID:      ThemePresetObsidian,
		Name:    "水墨 Obsidian",
		Sub:     "瑞士黑白",
		Builtin: true,
		Light: ThemePalette{
			Background:     "#F5F4F0",
			Surface:        "#FFFFFF",
			SurfaceHover:   "#ECEAE4",
			SurfacePressed: "#E0DDD5",
			Border:         "#DDDAD2",
			BorderStrong:   "#BDB9AE",
			Text:           "#181715",
			TextMuted:      "#66635C",
			Accent:         "#22201E",
			AccentHover:    "#3A3734",
			AccentPressed:  "#121110",
			AccentText:     "#FFFFFF",
			Grad:           [3]string{"#3D3B38", "#22201E", "#0E0D0C"},
		},
		Dark: ThemePalette{
			Background:     "#111110",
			Surface:        "#1C1C1A",
			SurfaceHover:   "#272724",
			SurfacePressed: "#32322E",
			Border:         "#30302C",
			BorderStrong:   "#4A4A44",
			Text:           "#F2F0EB",
			TextMuted:      "#9D9A92",
			Accent:         "#EAE8E2",
			AccentHover:    "#FFFFFF",
			AccentPressed:  "#D2CFC7",
			AccentText:     "#141412",
			Grad:           [3]string{"#4E4C48", "#2B2927", "#141312"},
		},
	},
	{
		ID:      ThemePresetNord,
		Name:    "冷岩 Nord",
		Sub:     "北欧极客",
		Builtin: true,
		Light: ThemePalette{
			Background:     "#EFF3F7",
			Surface:        "#FAFBFD",
			SurfaceHover:   "#E3EAF2",
			SurfacePressed: "#D6E0EC",
			Border:         "#CFD9E5",
			BorderStrong:   "#AEBFD2",
			Text:           "#1E2836",
			TextMuted:      "#5A6B80",
			Accent:         "#4A6B8A",
			AccentHover:    "#3B5874",
			AccentPressed:  "#2E475F",
			AccentText:     "#FAFBFD",
			Grad:           [3]string{"#668BAE", "#4A6B8A", "#2C4359"},
		},
		Dark: ThemePalette{
			Background:     "#151B23",
			Surface:        "#1E2733",
			SurfaceHover:   "#273342",
			SurfacePressed: "#314052",
			Border:         "#303E50",
			BorderStrong:   "#465B75",
			Text:           "#EBF0F6",
			TextMuted:      "#94A6BA",
			Accent:         "#88C0D0",
			AccentHover:    "#9FD0DE",
			AccentPressed:  "#6FAAC0",
			AccentText:     "#122129",
			Grad:           [3]string{"#668BAE", "#4A6B8A", "#2C4359"},
		},
	},
	{
		ID:      ThemePresetRose,
		Name:    "暮樱 Rose",
		Sub:     "温润灰粉",
		Builtin: true,
		Light: ThemePalette{
			Background:     "#FCF5F7",
			Surface:        "#FFFDFE",
			SurfaceHover:   "#F5E7EC",
			SurfacePressed: "#ECD8E0",
			Border:         "#E9D4DC",
			BorderStrong:   "#D1B0BC",
			Text:           "#2C1820",
			TextMuted:      "#755562",
			Accent:         "#A84E68",
			AccentHover:    "#8F3F56",
			AccentPressed:  "#783347",
			AccentText:     "#FFFDFE",
			Grad:           [3]string{"#C96A85", "#A84E68", "#692B3D"},
		},
		Dark: ThemePalette{
			Background:     "#1C1317",
			Surface:        "#281C22",
			SurfaceHover:   "#34242C",
			SurfacePressed: "#412D37",
			Border:         "#402C35",
			BorderStrong:   "#5B404C",
			Text:           "#F8EDF1",
			TextMuted:      "#B495A2",
			Accent:         "#E593AA",
			AccentHover:    "#EEA9BD",
			AccentPressed:  "#D17A93",
			AccentText:     "#2A1219",
			Grad:           [3]string{"#C96A85", "#A84E68", "#692B3D"},
		},
	},
}

// BuiltinThemes returns a fresh copy of all 6 built-in paired theme presets.
func BuiltinThemes() []CustomTheme {
	return append([]CustomTheme(nil), builtinThemes...)
}

// IsBuiltinThemeID reports whether id is one of the 6 built-in preset IDs.
func IsBuiltinThemeID(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	return slices.ContainsFunc(builtinThemes, func(t CustomTheme) bool { return t.ID == id })
}

// ThemeModeName maps Theme int (0 light, 1 dark, 2 system) to its canonical name.
func ThemeModeName(theme int) string {
	switch theme {
	case 0:
		return "light"
	case 1:
		return "dark"
	default:
		return "system"
	}
}

// ParseThemeMode parses "light", "dark", or "system" into Config.Theme (0/1/2).
func ParseThemeMode(raw string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "light", "0":
		return 0, true
	case "dark", "1":
		return 1, true
	case "system", "auto", "2":
		return 2, true
	default:
		return 2, false
	}
}

// NormalizeGlassMaterial clamps raw onto a supported window backdrop material.
func NormalizeGlassMaterial(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case GlassMaterialClear:
		return GlassMaterialClear
	case GlassMaterialSolid:
		return GlassMaterialSolid
	case GlassMaterialAcrylic:
		return GlassMaterialAcrylic
	case GlassMaterialMica:
		return GlassMaterialMica
	default:
		return GlassMaterialFrosted
	}
}

// NormalizeGlassFrost clamps raw onto a supported card frosting density.
func NormalizeGlassFrost(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case GlassFrostClear:
		return GlassFrostClear
	case GlassFrostDense:
		return GlassFrostDense
	default:
		return GlassFrostBalanced
	}
}

// NormalizeWindowOpacity clamps opacity to [0.75, 1.00]; <= 0 defaults to 1.00.
func NormalizeWindowOpacity(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return DefaultWindowOpacity
	}
	if v > 1.0 && v <= 100.0 {
		// Accept percentage inputs like 92 -> 0.92 gracefully.
		v = v / 100.0
	}
	if v < MinWindowOpacity {
		v = MinWindowOpacity
	}
	if v > MaxWindowOpacity {
		v = MaxWindowOpacity
	}
	return math.Round(v*100) / 100
}

// NormalizeCornerRadius snaps radius to 4, 8, or 12 (default 8).
func NormalizeCornerRadius(v int) int {
	switch {
	case v <= 0:
		return DefaultCornerRadius
	case v <= 5:
		return 4
	case v >= 10:
		return 12
	default:
		return 8
	}
}

// NormalizeUIDensity clamps raw onto compact / standard / roomy.
func NormalizeUIDensity(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case UIDensityCompact:
		return UIDensityCompact
	case UIDensityRoomy:
		return UIDensityRoomy
	default:
		return UIDensityStandard
	}
}

// NormalizeFontFamily normalizes "sans", "serif", "mono", or a sanitized custom
// single-line font family name (<= 64 runes, no control chars or commas).
func NormalizeFontFamily(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return FontFamilySans
	}
	switch strings.ToLower(s) {
	case FontFamilySans, "sans-serif", "system", "system-ui", "default":
		return FontFamilySans
	case FontFamilySerif:
		return FontFamilySerif
	case FontFamilyMono, "monospace":
		return FontFamilyMono
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if unicode.IsControl(r) || r == ',' || r == ';' || r == '"' || r == '\'' {
			continue
		}
		b.WriteRune(r)
		count++
		if count >= 64 {
			break
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return FontFamilySans
	}
	return out
}

// NormalizePanelWidthMode clamps raw onto compact / standard / wide.
func NormalizePanelWidthMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case PanelWidthCompact:
		return PanelWidthCompact
	case PanelWidthWide, "reading":
		return PanelWidthWide
	default:
		return PanelWidthStandard
	}
}

// NormalizeMotionStyle clamps raw onto silk / minimal / off.
func NormalizeMotionStyle(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case MotionStyleMinimal:
		return MotionStyleMinimal
	case MotionStyleOff, "none":
		return MotionStyleOff
	default:
		return MotionStyleSilk
	}
}

// NormalizeTrayIconStyle clamps raw onto template / color.
func NormalizeTrayIconStyle(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case TrayIconColor:
		return TrayIconColor
	default:
		return TrayIconTemplate
	}
}

// NormalizeHexColor accepts #RGB, RGB, #RRGGBB, or RRGGBB and returns uppercase
// #RRGGBB.
func NormalizeHexColor(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return "", false
	}
	for i := 0; i < 6; i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return "", false
		}
	}
	return "#" + strings.ToUpper(s), true
}

// ParseHexRGB parses a #RRGGBB (or #RGB) string into 8-bit RGB channels.
func ParseHexRGB(hex string) (r, g, b uint8, ok bool) {
	norm, valid := NormalizeHexColor(hex)
	if !valid {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(norm[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return uint8((v >> 16) & 0xFF), uint8((v >> 8) & 0xFF), uint8(v & 0xFF), true
}

// FormatHexRGB formats RGB channels as uppercase #RRGGBB.
func FormatHexRGB(r, g, b uint8) string {
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

// MixHex linearly blends hexA toward hexB by factor t in [0, 1].
func MixHex(hexA, hexB string, t float64) string {
	if t <= 0 {
		if n, ok := NormalizeHexColor(hexA); ok {
			return n
		}
	}
	if t >= 1 {
		if n, ok := NormalizeHexColor(hexB); ok {
			return n
		}
	}
	r1, g1, b1, ok1 := ParseHexRGB(hexA)
	r2, g2, b2, ok2 := ParseHexRGB(hexB)
	if !ok1 || !ok2 {
		if ok1 {
			return FormatHexRGB(r1, g1, b1)
		}
		if ok2 {
			return FormatHexRGB(r2, g2, b2)
		}
		return "#BC5638"
	}
	lerp := func(a, b uint8) uint8 {
		v := math.Round(float64(a)*(1-t) + float64(b)*t)
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	return FormatHexRGB(lerp(r1, r2), lerp(g1, g2), lerp(b1, b2))
}

func linearizeChannel(v uint8) float64 {
	s := float64(v) / 255.0
	if s <= 0.03928 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

// RelativeLuminance returns WCAG 2.1 relative luminance in [0, 1].
func RelativeLuminance(hex string) float64 {
	r, g, b, ok := ParseHexRGB(hex)
	if !ok {
		return 0
	}
	return 0.2126*linearizeChannel(r) + 0.7152*linearizeChannel(g) + 0.0722*linearizeChannel(b)
}

// ContrastRatio returns WCAG 2.1 contrast ratio in [1, 21].
func ContrastRatio(hexA, hexB string) float64 {
	l1 := RelativeLuminance(hexA)
	l2 := RelativeLuminance(hexB)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func bestInkOn(bg string) (ink string, ratio float64) {
	wRatio := ContrastRatio(bg, "#FFFFFF")
	dRatio := ContrastRatio(bg, "#141212")
	if wRatio >= dRatio {
		return "#FFFFFF", wRatio
	}
	return "#141212", dRatio
}

// ensureContrastAgainst nudges fg toward dark or light until ContrastRatio(fg, bg) >= minRatio.
func ensureContrastAgainst(fg, bg string, minRatio float64, preferLight bool) string {
	norm, ok := NormalizeHexColor(fg)
	if !ok {
		if preferLight {
			return "#FFFFFF"
		}
		return "#141212"
	}
	if ContrastRatio(norm, bg) >= minRatio {
		return norm
	}
	target := "#0D0C0B"
	if preferLight {
		target = "#FFFFFF"
	}
	for step := 1; step <= 18; step++ {
		cand := MixHex(norm, target, float64(step)/18.0)
		if ContrastRatio(cand, bg) >= minRatio {
			return cand
		}
	}
	return target
}

// ErrInvalidHexColor is returned when a supplied theme color is not a valid #RRGGBB hex string.
var (
	ErrInvalidHexColor       = errors.New("颜色格式无效，请使用 #RRGGBB 十六进制色值（如 #2E77B8）")
	ErrMaxCustomThemes       = errors.New("已达到自定义主题数量上限（最多 32 套）")
	ErrBuiltinThemeImmutable = errors.New("内置主题不能删除")
	ErrThemeNotFound         = errors.New("未找到指定的主题")
)

// DeriveThemeFromAccent generates harmonious Light & Dark ThemePalettes from a
// single accent hex color while guaranteeing WCAG AA contrast on text & buttons.
func DeriveThemeFromAccent(accentHex string) (light, dark ThemePalette, err error) {
	a, ok := NormalizeHexColor(accentHex)
	if !ok {
		return ThemePalette{}, ThemePalette{}, ErrInvalidHexColor
	}

	// Light mode palette
	lBg := MixHex("#FAF9F7", a, 0.05)
	lSurface := "#FFFFFF"
	lAccent := a
	lInk, lRatio := bestInkOn(lAccent)
	if lRatio < 4.5 {
		if lInk == "#FFFFFF" {
			lAccent = ensureContrastAgainst(lAccent, "#FFFFFF", 4.5, false)
		} else {
			lAccent = ensureContrastAgainst(lAccent, "#141212", 4.5, true)
		}
		lInk, _ = bestInkOn(lAccent)
	}
	lAccentHover := MixHex(lAccent, "#000000", 0.14)
	lAccentPressed := MixHex(lAccent, "#000000", 0.26)
	if RelativeLuminance(lAccent) < 0.05 {
		lAccentHover = MixHex(lAccent, "#FFFFFF", 0.14)
		lAccentPressed = MixHex(lAccent, "#000000", 0.35)
	}
	lGrad := [3]string{MixHex(lAccent, "#FFFFFF", 0.14), lAccent, MixHex(lAccent, "#000000", 0.42)}

	light = ThemePalette{
		Background:     lBg,
		Surface:        lSurface,
		SurfaceHover:   MixHex("#F2F0EC", a, 0.08),
		SurfacePressed: MixHex("#E8E4DE", a, 0.12),
		Border:         MixHex("#E4E0D8", a, 0.14),
		BorderStrong:   MixHex("#CCC6BC", a, 0.22),
		Text:           ensureContrastAgainst(MixHex("#1E1A18", a, 0.06), lSurface, 7.0, false),
		TextMuted:      ensureContrastAgainst(MixHex("#68605A", a, 0.08), lSurface, 4.5, false),
		Accent:         lAccent,
		AccentHover:    lAccentHover,
		AccentPressed:  lAccentPressed,
		AccentText:     lInk,
		Grad:           lGrad,
	}

	// Dark mode palette
	dBg := MixHex("#121214", a, 0.08)
	dSurface := MixHex("#1C1C20", a, 0.11)
	dAccent := MixHex(a, "#FFFFFF", 0.26)
	if ContrastRatio(dAccent, dSurface) < 3.5 {
		dAccent = ensureContrastAgainst(dAccent, dSurface, 3.8, true)
	}
	dInk, dRatio := bestInkOn(dAccent)
	if dRatio < 4.5 {
		if dInk == "#141212" {
			dAccent = ensureContrastAgainst(dAccent, "#141212", 4.5, true)
		} else {
			dAccent = ensureContrastAgainst(dAccent, "#FFFFFF", 4.5, false)
		}
		dInk, _ = bestInkOn(dAccent)
	}
	dAccentHover := MixHex(dAccent, "#FFFFFF", 0.14)
	dAccentPressed := MixHex(dAccent, "#000000", 0.16)
	dGrad := lGrad
	if RelativeLuminance(dGrad[1]) < 0.04 {
		dGrad = [3]string{"#4E4C48", "#2B2927", "#141312"}
	}

	dark = ThemePalette{
		Background:     dBg,
		Surface:        dSurface,
		SurfaceHover:   MixHex("#26262C", a, 0.14),
		SurfacePressed: MixHex("#303038", a, 0.16),
		Border:         MixHex("#32323A", a, 0.16),
		BorderStrong:   MixHex("#484854", a, 0.22),
		Text:           ensureContrastAgainst("#F5F2EE", dSurface, 7.0, true),
		TextMuted:      ensureContrastAgainst("#A6A09A", dSurface, 4.5, true),
		Accent:         dAccent,
		AccentHover:    dAccentHover,
		AccentPressed:  dAccentPressed,
		AccentText:     dInk,
		Grad:           dGrad,
	}

	return light, dark, nil
}

// SanitizeThemePalette validates every hex field in p against base and enforces
// WCAG AA contrast on Text, TextMuted, and AccentText so hand-edited or AI
// generated palettes are always readable.
func SanitizeThemePalette(p, base ThemePalette, dark bool) ThemePalette {
	pick := func(raw, def string) string {
		if n, ok := NormalizeHexColor(raw); ok {
			return n
		}
		if n, ok := NormalizeHexColor(def); ok {
			return n
		}
		return "#BC5638"
	}
	out := ThemePalette{
		Background:     pick(p.Background, base.Background),
		Surface:        pick(p.Surface, base.Surface),
		SurfaceHover:   pick(p.SurfaceHover, base.SurfaceHover),
		SurfacePressed: pick(p.SurfacePressed, base.SurfacePressed),
		Border:         pick(p.Border, base.Border),
		BorderStrong:   pick(p.BorderStrong, base.BorderStrong),
		Text:           pick(p.Text, base.Text),
		TextMuted:      pick(p.TextMuted, base.TextMuted),
		Accent:         pick(p.Accent, base.Accent),
		AccentHover:    pick(p.AccentHover, base.AccentHover),
		AccentPressed:  pick(p.AccentPressed, base.AccentPressed),
		AccentText:     pick(p.AccentText, base.AccentText),
		Grad: [3]string{
			pick(p.Grad[0], base.Grad[0]),
			pick(p.Grad[1], base.Grad[1]),
			pick(p.Grad[2], base.Grad[2]),
		},
	}

	// Ensure light palettes stay light and dark palettes stay dark when AI mixes them up.
	if dark && RelativeLuminance(out.Background) > 0.28 {
		out.Background = base.Background
	}
	if !dark && RelativeLuminance(out.Background) < 0.50 {
		out.Background = base.Background
	}
	if dark && RelativeLuminance(out.Surface) > 0.35 {
		out.Surface = base.Surface
	}
	if !dark && RelativeLuminance(out.Surface) < 0.60 {
		out.Surface = base.Surface
	}

	// Enforce readable text & muted text contrast against both Surface and Background.
	if ContrastRatio(out.Text, out.Surface) < 4.5 || ContrastRatio(out.Text, out.Background) < 4.5 {
		out.Text = ensureContrastAgainst(out.Text, out.Surface, 7.0, dark)
		if ContrastRatio(out.Text, out.Background) < 4.5 {
			out.Text = ensureContrastAgainst(out.Text, out.Background, 7.0, dark)
		}
	}
	if ContrastRatio(out.TextMuted, out.Surface) < 4.5 {
		out.TextMuted = ensureContrastAgainst(out.TextMuted, out.Surface, 4.5, dark)
	}
	if dark && ContrastRatio(out.Accent, out.Surface) < 3.0 {
		out.Accent = ensureContrastAgainst(out.Accent, out.Surface, 3.5, true)
		out.AccentHover = MixHex(out.Accent, "#FFFFFF", 0.14)
		out.AccentPressed = MixHex(out.Accent, "#000000", 0.16)
	}
	if ContrastRatio(out.AccentText, out.Accent) < 4.5 {
		ink, ratio := bestInkOn(out.Accent)
		if ratio < 4.5 {
			out.Accent = ensureContrastAgainst(out.Accent, ink, 4.5, ink != "#FFFFFF")
			ink, _ = bestInkOn(out.Accent)
		}
		out.AccentText = ink
	}
	return out
}

func slugifyThemeID(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "custom.theme"
	}
	lower := strings.ToLower(trimmed)
	hasNonASCII := false
	for _, r := range lower {
		if r > unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsNumber(r)) {
			hasNonASCII = true
			break
		}
	}
	maxASCII := 28
	if hasNonASCII {
		maxASCII = 20
	}
	var b strings.Builder
	lastDash := false
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() >= maxASCII {
			break
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" || hasNonASCII {
		h := fnv.New32a()
		_, _ = h.Write([]byte(lower))
		suffix := fmt.Sprintf("%06x", h.Sum32()&0xffffff)
		if slug == "" {
			slug = "t-" + suffix
		} else {
			slug = slug + "-" + suffix
		}
	}
	return "custom." + slug
}

func sanitizeCustomThemeID(raw string) (string, bool) {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
			if b.Len() >= 48 {
				break
			}
		}
	}
	id := strings.Trim(b.String(), ".")
	if id == "" || IsBuiltinThemeID(id) || strings.HasPrefix(strings.ToLower(id), "builtin.") || strings.EqualFold(id, ThemePresetCustom) {
		return "", false
	}
	if !strings.HasPrefix(id, "custom.") {
		id = "custom." + strings.TrimPrefix(id, ".")
	}
	if id == "custom." {
		return "", false
	}
	return id, true
}

func sanitizeCustomTheme(t CustomTheme) (CustomTheme, bool) {
	t.Builtin = false
	t.Name = strings.TrimSpace(t.Name)
	t.Sub = strings.TrimSpace(t.Sub)
	if t.Name == "" {
		t.Name = "自定义主题"
	}
	if len([]rune(t.Name)) > 40 {
		t.Name = string([]rune(t.Name)[:40])
	}
	if len([]rune(t.Sub)) > 24 {
		t.Sub = string([]rune(t.Sub)[:24])
	}
	if id, ok := sanitizeCustomThemeID(t.ID); ok {
		t.ID = id
	} else {
		t.ID = slugifyThemeID(t.Name)
	}

	seedAccent := t.Light.Accent
	if _, ok := NormalizeHexColor(seedAccent); !ok {
		seedAccent = t.Dark.Accent
	}
	if _, ok := NormalizeHexColor(seedAccent); !ok {
		seedAccent = builtinThemes[0].Light.Accent
	}
	baseL, baseD, err := DeriveThemeFromAccent(seedAccent)
	if err != nil {
		baseL, baseD = builtinThemes[0].Light, builtinThemes[0].Dark
	}
	t.Light = SanitizeThemePalette(t.Light, baseL, false)
	t.Dark = SanitizeThemePalette(t.Dark, baseD, true)
	return t, true
}

// ResolveActiveTheme returns the active paired Light+Dark CustomTheme for cfg.
func ResolveActiveTheme(cfg Config) CustomTheme {
	preset := strings.TrimSpace(cfg.ThemePreset)
	if strings.EqualFold(preset, ThemePresetCustom) {
		if cfg.CustomPalette != nil {
			cp := *cfg.CustomPalette
			cp.ID = ThemePresetCustom
			cp.Builtin = false
			return cp
		}
		if hex, ok := NormalizeHexColor(cfg.CustomAccent); ok {
			l, d, err := DeriveThemeFromAccent(hex)
			if err == nil {
				return CustomTheme{
					ID:    ThemePresetCustom,
					Name:  hex,
					Sub:   "Custom",
					Light: l,
					Dark:  d,
				}
			}
		}
	}
	for _, ct := range cfg.CustomThemes {
		if ct.ID == preset {
			return ct
		}
	}
	for _, bt := range builtinThemes {
		if strings.EqualFold(bt.ID, preset) {
			return bt
		}
	}
	return builtinThemes[0]
}

func applyAppearanceUpdateToConfig(cfg *Config, req AppearanceUpdate) (bool, error) {
	before := copyConfig(*cfg)

	if req.Theme != nil {
		if *req.Theme < 0 || *req.Theme >= len(ThemeLabels) {
			return false, errors.New("明暗模式取值无效（需为 0 浅色 / 1 深色 / 2 跟随系统）")
		}
		cfg.Theme = *req.Theme
	}
	if req.FontSize != nil {
		if *req.FontSize < 0 || *req.FontSize >= len(FontSizeLabels) {
			return false, errors.New("字号档位无效（需为 0 小 / 1 中 / 2 大）")
		}
		cfg.FontSize = *req.FontSize
	}
	if req.CustomPalette != nil {
		cp, _ := sanitizeCustomTheme(*req.CustomPalette)
		cp.ID = ThemePresetCustom
		cp.Builtin = false
		cfg.CustomPalette = &cp
		cfg.CustomAccent = cp.Light.Accent
		if req.ThemePreset == nil {
			cfg.ThemePreset = ThemePresetCustom
		}
	}
	if req.CustomAccent != nil {
		raw := strings.TrimSpace(*req.CustomAccent)
		if raw == "" {
			cfg.CustomAccent = ""
			if req.CustomPalette == nil {
				cfg.CustomPalette = nil
			}
			if cfg.ThemePreset == ThemePresetCustom && req.ThemePreset == nil && cfg.CustomPalette == nil {
				cfg.ThemePreset = ThemePresetKaki
			}
		} else {
			hex, ok := NormalizeHexColor(raw)
			if !ok {
				return false, ErrInvalidHexColor
			}
			cfg.CustomAccent = hex
			if req.CustomPalette == nil {
				cfg.CustomPalette = nil
			}
			if req.ThemePreset == nil {
				cfg.ThemePreset = ThemePresetCustom
			}
		}
	}
	if req.ThemePreset != nil {
		preset := strings.TrimSpace(*req.ThemePreset)
		switch {
		case preset == "":
			cfg.ThemePreset = ThemePresetKaki
			if req.CustomAccent == nil {
				cfg.CustomAccent = ""
			}
			if req.CustomPalette == nil {
				cfg.CustomPalette = nil
			}
		case strings.EqualFold(preset, ThemePresetCustom):
			if cfg.CustomPalette == nil {
				if _, ok := NormalizeHexColor(cfg.CustomAccent); !ok {
					return false, ErrInvalidHexColor
				}
			}
			cfg.ThemePreset = ThemePresetCustom
		case IsBuiltinThemeID(preset):
			cfg.ThemePreset = strings.ToLower(preset)
			if req.CustomAccent == nil {
				cfg.CustomAccent = ""
			}
			if req.CustomPalette == nil {
				cfg.CustomPalette = nil
			}
		case slices.ContainsFunc(cfg.CustomThemes, func(t CustomTheme) bool { return t.ID == preset }):
			cfg.ThemePreset = preset
			if req.CustomAccent == nil {
				cfg.CustomAccent = ""
			}
			if req.CustomPalette == nil {
				cfg.CustomPalette = nil
			}
		default:
			return false, fmt.Errorf("%w: %s", ErrThemeNotFound, preset)
		}
	}
	if req.GlassMaterial != nil {
		cfg.GlassMaterial = NormalizeGlassMaterial(*req.GlassMaterial)
	}
	if req.GlassFrost != nil {
		cfg.GlassFrost = NormalizeGlassFrost(*req.GlassFrost)
	}
	if req.WindowOpacity != nil {
		cfg.WindowOpacity = NormalizeWindowOpacity(*req.WindowOpacity)
	}
	if req.CornerRadius != nil {
		cfg.CornerRadius = NormalizeCornerRadius(*req.CornerRadius)
	}
	if req.UIDensity != nil {
		cfg.UIDensity = NormalizeUIDensity(*req.UIDensity)
	}
	if req.FontFamily != nil {
		cfg.FontFamily = NormalizeFontFamily(*req.FontFamily)
	}
	if req.PanelWidthMode != nil {
		cfg.PanelWidthMode = NormalizePanelWidthMode(*req.PanelWidthMode)
	}
	if req.MotionStyle != nil {
		cfg.MotionStyle = NormalizeMotionStyle(*req.MotionStyle)
	}
	if req.TrayIconStyle != nil {
		cfg.TrayIconStyle = NormalizeTrayIconStyle(*req.TrayIconStyle)
	}

	cfg.sanitizeAppearance()
	changed := before.Theme != cfg.Theme ||
		before.FontSize != cfg.FontSize ||
		before.ThemePreset != cfg.ThemePreset ||
		before.CustomAccent != cfg.CustomAccent ||
		!equalCustomPalettePtr(before.CustomPalette, cfg.CustomPalette) ||
		before.GlassMaterial != cfg.GlassMaterial ||
		before.GlassFrost != cfg.GlassFrost ||
		before.WindowOpacity != cfg.WindowOpacity ||
		before.CornerRadius != cfg.CornerRadius ||
		before.UIDensity != cfg.UIDensity ||
		before.FontFamily != cfg.FontFamily ||
		before.PanelWidthMode != cfg.PanelWidthMode ||
		before.MotionStyle != cfg.MotionStyle ||
		before.TrayIconStyle != cfg.TrayIconStyle
	return changed, nil
}

func equalCustomPalettePtr(a, b *CustomTheme) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func upsertCustomTheme(list []CustomTheme, raw CustomTheme) ([]CustomTheme, CustomTheme, error) {
	_, explicitID := sanitizeCustomThemeID(raw.ID)
	clean, _ := sanitizeCustomTheme(raw)
	if explicitID {
		if idx := slices.IndexFunc(list, func(x CustomTheme) bool { return x.ID == clean.ID }); idx >= 0 {
			list[idx] = clean
			return list, clean, nil
		}
	}
	if len(list) >= maxCustomThemes {
		return list, CustomTheme{}, ErrMaxCustomThemes
	}
	baseID := clean.ID
	for n := 2; slices.ContainsFunc(list, func(x CustomTheme) bool { return x.ID == clean.ID }); n++ {
		clean.ID = fmt.Sprintf("%s-%d", baseID, n)
	}
	return append(list, clean), clean, nil
}

// UpdateAppearance applies partial updates to the user's appearance settings.
func (c *Core) UpdateAppearance(req AppearanceUpdate) error {
	return c.store.mutate(func(cfg *Config) (bool, error) {
		return applyAppearanceUpdateToConfig(cfg, req)
	})
}

// SaveCustomTheme validates, sanitizes, and persists a user custom theme
// (updating in place only when the caller supplies an explicit existing ID,
// otherwise always creating a new unique custom.<slug> ID).
func (c *Core) SaveCustomTheme(t CustomTheme) (CustomTheme, error) {
	var saved CustomTheme
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		next, ct, err := upsertCustomTheme(cfg.CustomThemes, t)
		if err != nil {
			return false, err
		}
		cfg.CustomThemes = next
		saved = ct
		return true, nil
	})
	return saved, err
}

// DeleteCustomTheme removes a user custom theme by ID. If it was active,
// ThemePreset falls back to the default Kaki preset.
func (c *Core) DeleteCustomTheme(id string) error {
	id = strings.TrimSpace(id)
	if id == "" || IsBuiltinThemeID(id) {
		return ErrBuiltinThemeImmutable
	}
	return c.store.mutate(func(cfg *Config) (bool, error) {
		idx := slices.IndexFunc(cfg.CustomThemes, func(x CustomTheme) bool { return x.ID == id })
		if idx < 0 {
			return false, fmt.Errorf("%w: %s", ErrThemeNotFound, id)
		}
		cfg.CustomThemes = slices.Delete(cfg.CustomThemes, idx, idx+1)
		if cfg.ThemePreset == id {
			cfg.ThemePreset = ThemePresetKaki
		}
		return true, nil
	})
}

func externalThemeStateFromConfig(cfg Config) ExternalThemeState {
	fontPx := 16
	switch cfg.FontSize {
	case 0:
		fontPx = 14
	case 2:
		fontPx = 18
	}
	return ExternalThemeState{
		Mode:           ThemeModeName(cfg.Theme),
		Theme:          cfg.Theme,
		Preset:         cfg.ThemePreset,
		CustomAccent:   cfg.CustomAccent,
		ActiveTheme:    ResolveActiveTheme(cfg),
		GlassMaterial:  NormalizeGlassMaterial(cfg.GlassMaterial),
		GlassFrost:     NormalizeGlassFrost(cfg.GlassFrost),
		WindowOpacity:  NormalizeWindowOpacity(cfg.WindowOpacity),
		CornerRadius:   NormalizeCornerRadius(cfg.CornerRadius),
		UIDensity:      NormalizeUIDensity(cfg.UIDensity),
		FontFamily:     NormalizeFontFamily(cfg.FontFamily),
		FontSize:       cfg.FontSize,
		FontSizePx:     fontPx,
		PanelWidthMode: NormalizePanelWidthMode(cfg.PanelWidthMode),
		MotionStyle:    NormalizeMotionStyle(cfg.MotionStyle),
		TrayIconStyle:  NormalizeTrayIconStyle(cfg.TrayIconStyle),
		BuiltinThemes:  BuiltinThemes(),
		CustomThemes:   append([]CustomTheme(nil), cfg.CustomThemes...),
	}
}

// ExternalGetTheme returns the current appearance configuration and available
// themes for local CLI/MCP inspection.
func (c *Core) ExternalGetTheme() ExternalThemeState {
	return externalThemeStateFromConfig(c.store.Snapshot().Config)
}

// ExternalUpdateTheme applies partial appearance updates when
// ExternalAllowLayout is enabled.
func (c *Core) ExternalUpdateTheme(req AppearanceUpdate) (ExternalThemeState, error) {
	if !c.store.Snapshot().Config.ExternalAllowLayout {
		return ExternalThemeState{}, ErrExternalLayoutDisabled
	}
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		if !cfg.ExternalAllowLayout {
			return false, ErrExternalLayoutDisabled
		}
		return applyAppearanceUpdateToConfig(cfg, req)
	})
	if err != nil {
		return ExternalThemeState{}, err
	}
	return c.ExternalGetTheme(), nil
}

// ExternalSaveCustomTheme saves a custom theme (and optionally activates it)
// when ExternalAllowLayout is enabled, returning the persisted theme and updated state.
func (c *Core) ExternalSaveCustomTheme(t CustomTheme, activate bool) (CustomTheme, ExternalThemeState, error) {
	if !c.store.Snapshot().Config.ExternalAllowLayout {
		return CustomTheme{}, ExternalThemeState{}, ErrExternalLayoutDisabled
	}
	var saved CustomTheme
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		if !cfg.ExternalAllowLayout {
			return false, ErrExternalLayoutDisabled
		}
		next, ct, err := upsertCustomTheme(cfg.CustomThemes, t)
		if err != nil {
			return false, err
		}
		cfg.CustomThemes = next
		saved = ct
		if activate {
			cfg.ThemePreset = saved.ID
			cfg.CustomAccent = ""
			cfg.CustomPalette = nil
		}
		return true, nil
	})
	if err != nil {
		return CustomTheme{}, ExternalThemeState{}, err
	}
	return saved, c.ExternalGetTheme(), nil
}

// ExternalDeleteCustomTheme deletes a saved custom theme when
// ExternalAllowLayout is enabled.
func (c *Core) ExternalDeleteCustomTheme(id string) (ExternalThemeState, error) {
	if !c.store.Snapshot().Config.ExternalAllowLayout {
		return ExternalThemeState{}, ErrExternalLayoutDisabled
	}
	id = strings.TrimSpace(id)
	if id == "" || IsBuiltinThemeID(id) {
		return ExternalThemeState{}, errors.New("内置主题不能删除")
	}
	err := c.store.mutate(func(cfg *Config) (bool, error) {
		if !cfg.ExternalAllowLayout {
			return false, ErrExternalLayoutDisabled
		}
		idx := slices.IndexFunc(cfg.CustomThemes, func(x CustomTheme) bool { return x.ID == id })
		if idx < 0 {
			return false, fmt.Errorf("自定义主题 %q 不存在", id)
		}
		cfg.CustomThemes = slices.Delete(cfg.CustomThemes, idx, idx+1)
		if cfg.ThemePreset == id {
			cfg.ThemePreset = ThemePresetKaki
		}
		return true, nil
	})
	if err != nil {
		return ExternalThemeState{}, err
	}
	return c.ExternalGetTheme(), nil
}
