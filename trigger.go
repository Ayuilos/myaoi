package main

import (
	"context"
	"runtime"
	"strings"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const triggerSize = 30

// trigger is the small book-cat that shows by the pointer as the user
// selects text, with the selection trigger on. A click on it opens the
// panel with the text.
type trigger struct {
	a               *app
	win             *mygo.Window
	text            string
	preferClipboard bool
	timer           *time.Timer
	gen             int
}

func newTrigger(a *app) *trigger { return &trigger{a: a} }

// gesture handles a gesture of the mouse in another app, on the main thread.
func (t *trigger) gesture(g string) {
	if g == "press" {
		if t.win != nil && t.win.IsVisible() {
			pt := mygo.Screen.CursorScreenPoint()
			b := t.win.Bounds()
			if pt.X >= b.X-2 && pt.X <= b.X+b.Width+2 && pt.Y >= b.Y-2 && pt.Y <= b.Y+b.Height+2 {
				return
			}
		}
		t.hide()
		return
	}
	t.gen++
	gen := t.gen
	go func() {
		// Let the app take the selection in.
		time.Sleep(60 * time.Millisecond)
		app := t.a.desk.frontmostApp()
		if ownApp(app) || t.a.config().Blocked(app) {
			return
		}
		var text string
		var preferClip bool
		var err error
		if r, ok := t.a.desk.(richSelectionReader); ok {
			text, preferClip, err = r.selectedTextDetail()
		} else {
			text, err = t.a.desk.selectedText()
		}
		text = normalizeLineBreaks(text)
		if err != nil || strings.TrimSpace(text) == "" {
			return
		}
		mygo.RunOnMain(func() {
			if gen == t.gen {
				t.showAt(text, preferClip, mygo.Screen.CursorScreenPoint())
			}
		})
	}()
}

func (t *trigger) showAt(text string, preferClipboard bool, at mygo.Point) {
	t.text = text
	t.preferClipboard = preferClipboard
	if t.win == nil {
		// On Windows, MyGo uses WS_POPUP (avoiding Win32's 136x39 WS_CAPTION
		// minimum size clamp) only when Frameless && !shadow && !resizable &&
		// CornerRadius <= 0. Keep native CornerRadius + shadow on macOS while
		// letting the transparent view draw the circular 30x30 badge elsewhere.
		cornerRadius := triggerSize / 2
		disableShadow := false
		if runtime.GOOS != "darwin" {
			cornerRadius = 0
			disableShadow = true
		}
		t.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         appName(),
			Panel:         true,
			Hidden:        true,
			Frameless:     true,
			Transparent:   true,
			DisableResize: true,
			DisableShadow: disableShadow,
			DisableFocus:  true,
			AlwaysOnTop:   true,
			CornerRadius:  cornerRadius,
			Width:         triggerSize,
			Height:        triggerSize,
			Content:       ui.View(t.view),
		})
	}
	t.win.SetPosition(at.X+10, at.Y+14)
	t.win.Show()
	if t.timer != nil {
		t.timer.Stop()
	}
	gen := t.gen
	t.timer = time.AfterFunc(4*time.Second, func() {
		mygo.RunOnMain(func() {
			if gen == t.gen {
				t.hide()
			}
		})
	})
}

func (t *trigger) hide() {
	if t.win != nil && t.win.IsVisible() {
		t.win.Hide()
	}
}

func (t *trigger) open() {
	text := t.text
	preferClip := t.preferClipboard
	t.gen++
	t.hide()
	a := t.a
	deliver := func(finalText string) {
		a.onPanel(func() {
			a.panel.loadSelection(finalText, true)
			app := a.desk.frontmostApp()
			a.panel.source = core.SourceContext{AppID: app.ID, AppName: app.Name, Origin: core.OriginSelection}
			a.run()
			a.show()
		})
	}
	if preferClip && a.config().ClipboardFallback && a.desk.trusted() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			clipText, err := copySelection(ctx, a.desk, a.clip)
			cancel()
			if err == nil && strings.TrimSpace(clipText) != "" {
				text = normalizeLineBreaks(clipText)
			}
			deliver(text)
		}()
		return
	}
	deliver(text)
}

func (t *trigger) view() {
	applyConfigTheme(t.a.config())
	ui.Current().Root().Style(s.Background(s.Transparent))
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(triggerSize/2), s.Background(s.Palette.Background),
		s.BorderColor(s.Palette.Accent.Alpha(0.5)), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
		Label(locales.TriggerOpen(appName())).OnClick(t.open).Children(func() {
		ui.Icon(iconBrandMark).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
	})
}
