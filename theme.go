package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Myaoi brand colors and subtle elevation shadows.
var (
	terracotta      = s.Hex("#C76644")
	terracottaLight = s.Hex("#D97A57")
	riceCream       = s.Hex("#F6DE9C")
	paleSky         = s.Hex("#CFE6F7")
	dangerHover     = s.LightDark(s.Hex("#B91C1C"), s.Hex("#DC2626"))
	dangerPressed   = s.LightDark(s.Hex("#991B1B"), s.Hex("#B91C1C"))

	cardShadow = s.Shadow(
		s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(26, 22, 18, 0.06)},
	)
	pillShadow = s.Shadow(
		s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(26, 22, 18, 0.10)},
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
	t.Background = s.Hex("#FAF8F5")
	t.Surface = s.Hex("#FFFFFF")
	t.SurfaceHover = s.Hex("#F3EFEA")
	t.SurfacePressed = s.Hex("#EAE4DC")
	t.Border = s.Hex("#E6DFD6")
	t.BorderStrong = s.Hex("#CFC5B9")
	t.Text = s.Hex("#1C1A17")
	t.TextMuted = s.Hex("#6E665E")
	t.Accent, t.AccentHover, t.AccentPressed = terracotta, s.Hex("#B45A3A"), s.Hex("#9E4E32")
	t.AccentText = s.Hex("#FFFFFF")
	t.Selection, t.Focus = s.RGBA(199, 102, 68, 0.20), s.RGBA(199, 102, 68, 0.48)
	t.Radius = 8
	return t
}

func darkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#1C1B19")
	t.Surface = s.Hex("#272421")
	t.SurfaceHover = s.Hex("#312D29")
	t.SurfacePressed = s.Hex("#3A3530")
	t.Border = s.Hex("#3A3631")
	t.BorderStrong = s.Hex("#4E4841")
	t.Text = s.Hex("#F2EDE6")
	t.TextMuted = s.Hex("#A39C93")
	t.Accent, t.AccentHover, t.AccentPressed = terracottaLight, s.Hex("#E28A68"), s.Hex("#C46948")
	t.AccentText = s.Hex("#FFFFFF")
	t.Selection, t.Focus = s.RGBA(217, 122, 87, 0.28), s.RGBA(217, 122, 87, 0.55)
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
