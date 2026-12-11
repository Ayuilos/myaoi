package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// cmdHeld and altHeld read the window's reactive modifier state. Callers must
// invoke them inside reactive closures (ui.Show, func() string, s.Dynamic).
func cmdHeld(c *ui.Context) bool { return c.Modifiers()&ui.Cmd != 0 }
func altHeld(c *ui.Context) bool { return c.Modifiers()&ui.Alt != 0 }

func cmdModSymbol() string {
	if ui.Cmd == ui.Super {
		return "⌘"
	}
	return "Ctrl"
}

func altModSymbol() string {
	if ui.Cmd == ui.Super {
		return "⌥"
	}
	return "Alt"
}

var (
	kbdBadge = s.Of(
		s.FontSize(10),
		s.FontWeight(s.Bold),
		s.Padding(1, 5),
		s.Radius(5),
		s.NoShrink(true),
		s.Background(s.Palette.Accent.Alpha(0.14)),
		s.BorderColor(s.Palette.Accent.Alpha(0.32)),
		s.BorderWidth(1),
		s.TextColor(s.Palette.Accent),
	)
	kbdBadgeOnAccent = s.Of(
		s.FontSize(10),
		s.FontWeight(s.Bold),
		s.Padding(1, 5),
		s.Radius(5),
		s.NoShrink(true),
		s.Background(s.LightDark(s.RGB(255, 255, 255).Alpha(0.22), kakiDarkInk.Alpha(0.14))),
		s.BorderColor(s.LightDark(s.RGB(255, 255, 255).Alpha(0.42), kakiDarkInk.Alpha(0.28))),
		s.BorderWidth(1),
		s.TextColor(s.Palette.AccentText),
	)
	kbdBtnLit = s.Of(
		s.FontSize(12),
		s.Background(s.Palette.Accent.Alpha(0.12)),
		s.BorderColor(s.Palette.Accent.Alpha(0.45)),
		s.BorderWidth(1),
		s.TextColor(s.Palette.Accent),
	)
	kbdFooterHint = s.Of(hint, s.TextColor(s.Palette.Accent), s.Grow(1), s.SingleLine(true))
	kbdKeycap     = s.Of(
		s.FontSize(10),
		s.Padding(1, 5),
		s.Radius(4),
		s.NoShrink(true),
		s.Background(s.Palette.Surface),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		s.TextColor(s.Palette.TextMuted),
	)
)
