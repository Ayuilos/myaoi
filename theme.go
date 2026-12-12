package main

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// panelVibrancyTint tints macOS 26 Liquid Glass with a light warm Kaki wash;
// other materials and platforms ignore it.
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

func lightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = s.Hex("#FBF6EE")
	t.Surface = s.Hex("#FFFDF9")
	t.SurfaceHover = s.Hex("#F4ECE0")
	t.SurfacePressed = s.Hex("#EBDFCE")
	t.Border = s.Hex("#E8DAC8")
	t.BorderStrong = s.Hex("#D2BFA9")
	t.Text = s.Hex("#2C1B18")
	t.TextMuted = s.Hex("#6E564E")
	t.Accent, t.AccentHover, t.AccentPressed = kakiPersimmon, s.Hex("#A6492D"), s.Hex("#8F3D24")
	t.AccentText = s.Hex("#FFFDF9")
	t.Selection, t.Focus = s.RGBA(188, 86, 56, 0.20), s.RGBA(188, 86, 56, 0.48)
	t.Radius = 8
	return t
}

func darkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#1A1413")
	t.Surface = s.Hex("#261D1B")
	t.SurfaceHover = s.Hex("#322623")
	t.SurfacePressed = s.Hex("#3D2E2A")
	t.Border = s.Hex("#3C2E2A")
	t.BorderStrong = s.Hex("#54413B")
	t.Text = s.Hex("#F6EDE2")
	t.TextMuted = s.Hex("#AD988D")
	t.Accent, t.AccentHover, t.AccentPressed = kakiApricot, s.Hex("#F5A068"), s.Hex("#DC7A3D")
	t.AccentText = kakiDarkInk
	t.Selection, t.Focus = s.RGBA(241, 143, 80, 0.26), s.RGBA(241, 143, 80, 0.56)
	t.Radius = 8
	return t
}

// applyTheme gives the current window the theme of the appearance setting:
// 0 light, 1 dark, 2 the system's.
func applyTheme(theme int) {
	c := ui.Current()
	switch theme {
	case 0:
		c.SetTheme(lightTheme())
	case 1:
		c.SetTheme(darkTheme())
	default:
		c.SetTheme(nil)
		c.SetThemes(lightTheme(), darkTheme())
	}
}

// resultFontSizes are the sizes of the result text, as fontSizeLabels.
var resultFontSizes = []float32{14, 16, 18}
