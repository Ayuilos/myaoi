package main

import (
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
	a     *app
	win   *mygo.Window
	text  string
	timer *time.Timer
	gen   int
}

func newTrigger(a *app) *trigger { return &trigger{a: a} }

// gesture handles a gesture of the mouse in another app, on the main thread.
func (t *trigger) gesture(g string) {
	if g == "press" {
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
		text, err := t.a.desk.selectedText()
		if err != nil || strings.TrimSpace(text) == "" {
			return
		}
		mygo.RunOnMain(func() {
			if gen == t.gen {
				t.showAt(text, mygo.Screen.CursorScreenPoint())
			}
		})
	}()
}

func (t *trigger) showAt(text string, at mygo.Point) {
	t.text = text
	if t.win == nil {
		t.win = mygo.NewWindow(mygo.WindowOptions{
			Title:        appName(),
			Panel:        true,
			Hidden:       true,
			Frameless:    true,
			Transparent:  true,
			DisableFocus: true,
			AlwaysOnTop:  true,
			CornerRadius: triggerSize / 2,
			Width:        triggerSize,
			Height:       triggerSize,
			Content:      ui.View(t.view),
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
	t.gen++
	t.hide()
	a := t.a
	a.onPanel(func() {
		a.panel.loadSelection(text, true)
		app := a.desk.frontmostApp()
		a.panel.source = core.SourceContext{AppID: app.ID, AppName: app.Name, Origin: core.OriginSelection}
		a.run()
		a.show()
	})
}

func (t *trigger) view() {
	ui.Current().Root().Style(s.Background(s.Transparent))
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(triggerSize/2), s.Background(s.Palette.Background),
		s.BorderColor(terracotta.Alpha(0.5)), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
		Label(locales.TriggerOpen(appName())).OnClick(t.open).Children(func() {
		ui.Image(mascot()).Style(s.Width(20), s.Height(20))
	})
}
