package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Miffan's colors.
var (
	terracotta      = s.Hex("#C76644")
	terracottaLight = s.Hex("#D9805F")
	riceCream       = s.Hex("#F6DE9C")
	paleSky         = s.Hex("#CFE6F7")
)

func lightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Accent, t.AccentHover, t.AccentPressed = terracotta, s.Hex("#B45A3A"), s.Hex("#9E4E32")
	t.Selection, t.Focus = s.RGBA(199, 102, 68, 0.22), s.RGBA(199, 102, 68, 0.5)
	return t
}

func darkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Accent, t.AccentHover, t.AccentPressed = terracottaLight, s.Hex("#E3906F"), s.Hex("#C76644")
	t.AccentText = s.Hex("#1F1410")
	t.Selection, t.Focus = s.RGBA(217, 128, 95, 0.3), s.RGBA(217, 128, 95, 0.55)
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
