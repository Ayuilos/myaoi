package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// panelVibrancyTint tints macOS 26 Liquid Glass with a light warm Kaki wash;
// other materials and platforms ignore it. Kept as default fallback constant.
const panelVibrancyTint = "light-dark(rgba(251, 246, 238, 0.16), rgba(26, 20, 19, 0.22))"

// themeSourceFor maps the appearance setting (0 light, 1 dark, 2 system) to
// the OS-level appearance override so native glass/Acrylic backdrops match.
func themeSourceFor(theme int) mygo.ThemeSource {
	switch theme {
	case 0:
		return mygo.ThemeLight
	case 1:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

// Myaoi brand colors and subtle elevation shadows.
var (
	// Kaki (persimmon) brand scale: 0% / 33% / 59% / 100% of the colour sheet.
	kakiWine      = s.Hex("#632E2B")
	kakiWineDeep  = s.Hex("#431B19") // icon and dark wine badge backdrop
	kakiPersimmon = s.Hex("#BC5638") // light-mode accent
	kakiApricot   = s.Hex("#F18F50") // dark-mode accent
	kakiCream     = s.Hex("#F4D8B1")
	kakiDarkInk   = s.Hex("#2A1210") // text on the apricot accent
	dangerHover   = s.LightDark(s.Hex("#B91C1C"), s.Hex("#DC2626"))
	dangerPressed = s.LightDark(s.Hex("#991B1B"), s.Hex("#B91C1C"))

	cardShadow = s.Shadow(
		s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(44, 27, 24, 0.07)},
	)
	pillShadow = s.Shadow(
		s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(44, 27, 24, 0.11)},
	)
	scrollEdgeShadowStrong = s.LightDark(
		s.RGBA(26, 22, 18, 0.16),
		s.RGBA(0, 0, 0, 0.40),
	)
	scrollEdgeShadowMid = s.LightDark(
		s.RGBA(26, 22, 18, 0.06),
		s.RGBA(0, 0, 0, 0.15),
	)
	scrollEdgeSeam = s.LightDark(
		s.RGBA(26, 22, 18, 0.10),
		s.RGBA(255, 255, 255, 0.08),
	)
)

func spacingForDensity(density string) float32 {
	switch core.NormalizeUIDensity(density) {
	case core.UIDensityCompact:
		return 3.4
	case core.UIDensityRoomy:
		return 4.6
	default:
		return 4.0
	}
}

func fontFamilyForConfig(raw string) string {
	switch fam := core.NormalizeFontFamily(raw); fam {
	case core.FontFamilySans:
		return ""
	case core.FontFamilySerif:
		return "serif"
	case core.FontFamilyMono:
		return "monospace"
	default:
		return fam
	}
}

func uiThemeFromPalette(pal core.ThemePalette, dark bool, cfg core.Config) *ui.Theme {
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = s.Hex(pal.Background)
	t.Surface = s.Hex(pal.Surface)
	t.SurfaceHover = s.Hex(pal.SurfaceHover)
	t.SurfacePressed = s.Hex(pal.SurfacePressed)
	t.Border = s.Hex(pal.Border)
	t.BorderStrong = s.Hex(pal.BorderStrong)
	t.Text = s.Hex(pal.Text)
	t.TextMuted = s.Hex(pal.TextMuted)
	t.Accent = s.Hex(pal.Accent)
	t.AccentHover = s.Hex(pal.AccentHover)
	t.AccentPressed = s.Hex(pal.AccentPressed)
	t.AccentText = s.Hex(pal.AccentText)
	if dark {
		t.Selection = t.Accent.Alpha(0.26)
		t.Focus = t.Accent.Alpha(0.56)
	} else {
		t.Selection = t.Accent.Alpha(0.20)
		t.Focus = t.Accent.Alpha(0.48)
	}
	t.Radius = float32(core.NormalizeCornerRadius(cfg.CornerRadius))
	t.Spacing = spacingForDensity(cfg.UIDensity)
	t.Font = fontFamilyForConfig(cfg.FontFamily)
	return t
}

func lightThemeFor(cfg core.Config) *ui.Theme {
	return uiThemeFromPalette(core.ResolveActiveTheme(cfg).Light, false, cfg)
}

func darkThemeFor(cfg core.Config) *ui.Theme {
	return uiThemeFromPalette(core.ResolveActiveTheme(cfg).Dark, true, cfg)
}

func lightTheme() *ui.Theme { return lightThemeFor(core.DefaultConfig()) }
func darkTheme() *ui.Theme  { return darkThemeFor(core.DefaultConfig()) }

// applyConfigTheme gives the current window the full resolved theme (palette,
// radius, spacing density, font family, and light/dark/system mode) of cfg.
func applyConfigTheme(cfg core.Config) {
	c := ui.Current()
	lt, dt := lightThemeFor(cfg), darkThemeFor(cfg)
	switch cfg.Theme {
	case 0:
		c.SetTheme(lt)
	case 1:
		c.SetTheme(dt)
	default:
		c.SetTheme(nil)
		c.SetThemes(lt, dt)
	}
}

// applyTheme gives the current window the theme of the appearance setting:
// 0 light, 1 dark, 2 the system's (using default Kaki palette).
func applyTheme(theme int) {
	cfg := core.DefaultConfig()
	cfg.Theme = theme
	applyConfigTheme(cfg)
}

// panelVibrancyFor maps the configured glass material to a platform Vibrancy.
func panelVibrancyFor(goos, material string) mygo.Vibrancy {
	switch core.NormalizeGlassMaterial(material) {
	case core.GlassMaterialSolid:
		return mygo.VibrancyNone
	case core.GlassMaterialClear:
		if goos == "darwin" {
			return mygo.VibrancyGlassClear
		}
		if goos == "windows" {
			return mygo.VibrancyAcrylic
		}
		return mygo.VibrancyNone
	case core.GlassMaterialAcrylic:
		if goos == "windows" {
			return mygo.VibrancyAcrylic
		}
		return mygo.VibrancyGlass
	case core.GlassMaterialMica:
		if goos == "windows" {
			return mygo.VibrancyMica
		}
		return mygo.VibrancyGlass
	default:
		return mygo.VibrancyGlass
	}
}

// panelVibrancyTintFor returns the macOS 26 Liquid Glass light-dark CSS tint
// derived from the active theme's Light/Dark backgrounds, material, and
// frosting density. Clear Liquid Glass carries a higher tint alpha so the
// refractive shader preserves legibility over extreme dark/light backdrops.
func panelVibrancyTintFor(cfg core.Config) string {
	active := core.ResolveActiveTheme(cfg)
	lr, lg, lb, lok := core.ParseHexRGB(active.Light.Background)
	dr, dg, db, dok := core.ParseHexRGB(active.Dark.Background)
	if !lok || !dok {
		return panelVibrancyTint
	}
	lAlpha, dAlpha := 0.16, 0.22
	if core.NormalizeGlassMaterial(cfg.GlassMaterial) == core.GlassMaterialClear {
		switch core.NormalizeGlassFrost(cfg.GlassFrost) {
		case core.GlassFrostClear:
			lAlpha, dAlpha = 0.44, 0.50
		case core.GlassFrostDense:
			lAlpha, dAlpha = 0.66, 0.72
		default:
			lAlpha, dAlpha = 0.54, 0.60
		}
	} else {
		switch core.NormalizeGlassFrost(cfg.GlassFrost) {
		case core.GlassFrostClear:
			lAlpha, dAlpha = 0.08, 0.12
		case core.GlassFrostDense:
			lAlpha, dAlpha = 0.28, 0.36
		}
	}
	return fmt.Sprintf("light-dark(rgba(%d, %d, %d, %.2f), rgba(%d, %d, %d, %.2f))", lr, lg, lb, lAlpha, dr, dg, db, dAlpha)
}

// panelWidthForMode maps PanelWidthMode onto native panel width in DIP.
func panelWidthForMode(mode string) int {
	switch core.NormalizePanelWidthMode(mode) {
	case core.PanelWidthCompact:
		return 560
	case core.PanelWidthWide:
		return 820
	default:
		return panelWidth
	}
}

var decodedTrayMask = sync.OnceValue(func() image.Image {
	img, err := png.Decode(bytes.NewReader(trayTemplatePNG))
	if err != nil {
		return nil
	}
	return img
})

// renderColoredTrayPNG renders a crisp 44x44 Retina rounded squircle tray icon
// filled with the 3-stop theme gradient and compositing the monoline cat-ear
// book glyph from templatePNG on top.
func renderColoredTrayPNG(templatePNG []byte, grad [3]string) []byte {
	const size = 44
	const pad = 2.0
	const rad = 10.0

	var mask image.Image
	if bytes.Equal(templatePNG, trayTemplatePNG) {
		mask = decodedTrayMask()
	}
	if mask == nil && len(templatePNG) > 0 {
		mask, _ = png.Decode(bytes.NewReader(templatePNG))
	}

	r0, g0, b0, ok0 := core.ParseHexRGB(grad[0])
	r1, g1, b1, ok1 := core.ParseHexRGB(grad[1])
	r2, g2, b2, ok2 := core.ParseHexRGB(grad[2])
	if !ok0 || !ok1 || !ok2 {
		return trayColorPNG
	}

	// Pick crisp foreground glyph ink (white on rich/dark gradients, deep ink when white contrast drops).
	glyphR, glyphG, glyphB := 255.0, 255.0, 255.0
	whiteContrast := core.ContrastRatio(grad[1], "#FFFFFF")
	darkContrast := core.ContrastRatio(grad[1], "#141212")
	if whiteContrast < 3.2 && darkContrast > whiteContrast {
		glyphR, glyphG, glyphB = 20.0, 18.0, 18.0
	}

	// Signed distance to a rounded rectangle [pad, size-pad] with corner radius rad.
	rectSDF := func(x, y float64) float64 {
		cx := float64(size) / 2.0
		cy := float64(size) / 2.0
		hx := cx - pad - rad
		hy := cy - pad - rad
		dx := math.Abs(x-cx) - hx
		dy := math.Abs(y-cy) - hy
		ox := math.Max(dx, 0)
		oy := math.Max(dy, 0)
		return math.Hypot(ox, oy) + math.Min(math.Max(dx, dy), 0) - rad
	}

	var maskBounds image.Rectangle
	if mask != nil {
		maskBounds = mask.Bounds()
	}
	sampleMaskAlpha := func(u, v float64) float64 {
		if mask == nil || maskBounds.Empty() || u < 0 || u >= 1 || v < 0 || v >= 1 {
			return 0
		}
		fx := float64(maskBounds.Min.X) + u*float64(maskBounds.Dx()-1)
		fy := float64(maskBounds.Min.Y) + v*float64(maskBounds.Dy()-1)
		x0 := int(math.Floor(fx))
		y0 := int(math.Floor(fy))
		x1 := min(x0+1, maskBounds.Max.X-1)
		y1 := min(y0+1, maskBounds.Max.Y-1)
		tx := fx - float64(x0)
		ty := fy - float64(y0)
		aOf := func(x, y int) float64 {
			_, _, _, a := mask.At(x, y).RGBA()
			return float64(a) / 65535.0
		}
		a00 := aOf(x0, y0)
		a10 := aOf(x1, y0)
		a01 := aOf(x0, y1)
		a11 := aOf(x1, y1)
		return (a00*(1-tx)+a10*tx)*(1-ty) + (a01*(1-tx)+a11*tx)*ty
	}

	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 4
	for y := 0; y < size; y++ {
		t := float64(y) / float64(size-1)
		var br, bg, bb float64
		if t <= 0.54 {
			k := t / 0.54
			br = float64(r0)*(1-k) + float64(r1)*k
			bg = float64(g0)*(1-k) + float64(g1)*k
			bb = float64(b0)*(1-k) + float64(b1)*k
		} else {
			k := (t - 0.54) / 0.46
			br = float64(r1)*(1-k) + float64(r2)*k
			bg = float64(g1)*(1-k) + float64(g2)*k
			bb = float64(b1)*(1-k) + float64(b2)*k
		}

		for x := 0; x < size; x++ {
			cov := 0.0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					px := float64(x) + (float64(sx)+0.5)/ss
					py := float64(y) + (float64(sy)+0.5)/ss
					if rectSDF(px, py) <= 0 {
						cov += 1.0 / float64(ss*ss)
					}
				}
			}
			if cov <= 0 {
				continue
			}
			// Center glyph inside the squircle at 78% scale.
			const glyphMargin = 0.11
			u := ((float64(x)+0.5)/float64(size) - glyphMargin) / (1.0 - 2*glyphMargin)
			v := ((float64(y)+0.5)/float64(size) - glyphMargin) / (1.0 - 2*glyphMargin)
			ga := sampleMaskAlpha(u, v)

			fr := br*(1-ga) + glyphR*ga
			fg := bg*(1-ga) + glyphG*ga
			fb := bb*(1-ga) + glyphB*ga
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(min(max(fr, 0), 255))),
				G: uint8(math.Round(min(max(fg, 0), 255))),
				B: uint8(math.Round(min(max(fb, 0), 255))),
				A: uint8(math.Round(cov * 255)),
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return trayColorPNG
	}
	return buf.Bytes()
}

// resultFontSizes are the sizes of the result text, as fontSizeLabels.
var resultFontSizes = []float32{14, 16, 18}
