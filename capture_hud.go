package main

import (
	"runtime"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func useUnifiedFullscreenHUD() bool {
	return runtime.GOOS == "linux"
}

const (
	captureHUDWidth  = 900
	captureHUDHeight = 46
)

var (
	captureHUDMascotBox = s.Of(
		s.Padding(3),
		s.Radius(7),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Accent.Alpha(0.5)),
		s.Background(s.Palette.Accent.Alpha(0.10)),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	captureHUDTitle = s.Of(
		s.FontSize(13),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
		s.NoWrap(true),
		s.NoShrink(true),
	)
	captureHUDDot = s.Of(
		s.Width(6),
		s.Height(6),
		s.Radius(999),
		s.Background(s.Palette.Accent),
		s.NoShrink(true),
	)
	captureHUDHint = s.Of(
		s.FontSize(11),
		s.TextColor(s.Palette.TextMuted),
		s.NoWrap(true),
		s.NoShrink(true),
	)
	captureHUDDivider = s.Of(
		s.Width(1),
		s.Height(16),
		s.Background(s.Palette.Border),
		s.NoShrink(true),
	)
	captureHUDPill = s.Of(
		s.Padding(3, 10),
		s.Radius(999),
		s.FontSize(11),
		s.Background(s.Palette.Surface),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
		s.MaxWidth(210),
		s.Overflow(s.Clip),
		s.NoShrink(true),
	)
	captureHUDPillOn = s.Of(
		captureHUDPill,
		s.Padding(3, 10),
		s.FontWeight(s.Bold),
		s.Background(s.Palette.Accent),
		s.TextColor(s.Palette.AccentText),
	)
	captureHUDKeycap = s.Of(
		s.Padding(2, 6),
		s.Radius(5),
		s.FontSize(10),
		s.FontWeight(s.Bold),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.TextColor(s.Palette.Text),
		s.NoWrap(true),
		s.NoShrink(true),
	)
)

// captureHUD displays a lightweight click-through, capture-excluded brand HUD
// and subtle screen-edge viewfinder frame while the OS interactive region
// capture is active, so screenshot OCR feels unmistakably like Myaoi without
// sacrificing native multi-monitor / HiDPI capture speed.
type captureHUD struct {
	a             *app
	hudWin        *mygo.Window
	frameWin      *mygo.Window
	activeFlowID  *ui.Signal[string]
	flows         *ui.Signal[[]core.Flow]
	glassMaterial *ui.Signal[string]
	glassFrost    *ui.Signal[string]
}

func newCaptureHUD(a *app) *captureHUD {
	cfg := core.DefaultConfig()
	if a != nil {
		cfg = a.config()
	}
	return &captureHUD{
		a:             a,
		activeFlowID:  ui.NewSignal(""),
		flows:         ui.NewSignalFunc[[]core.Flow](nil, flowsEqual),
		glassMaterial: ui.NewSignal(core.NormalizeGlassMaterial(cfg.GlassMaterial)),
		glassFrost:    ui.NewSignal(core.NormalizeGlassFrost(cfg.GlassFrost)),
	}
}

func (h *captureHUD) ensureWindows() {
	unified := useUnifiedFullscreenHUD()
	if h.frameWin == nil {
		h.frameWin = mygo.NewWindow(mygo.WindowOptions{
			Title:             appName(),
			Panel:             true,
			Hidden:            true,
			Frameless:         true,
			Transparent:       true,
			DisableShadow:     true,
			DisableFocus:      true,
			AlwaysOnTop:       true,
			IgnoreMouseEvents: true,
			DisableResize:     !unified,
			Width:             800,
			Height:            600,
			Content:           ui.View(h.frameView),
		})
		h.frameWin.SetContentProtection(true)
	}
	if !unified && h.hudWin == nil {
		// On Windows 11, DisableFocus: true (WS_EX_NOACTIVATE) keeps DWM Acrylic
		// in an inactive opaque base with fixed 8 DIP corners, conflicting with
		// the 23px pill silhouette. Use Myaoi's opaque Kaki pill there instead.
		vib := panelVibrancyFor(runtime.GOOS, h.a.config().GlassMaterial)
		if runtime.GOOS == "windows" {
			vib = ""
		}
		h.hudWin = mygo.NewWindow(mygo.WindowOptions{
			Title:             appName(),
			Panel:             true,
			Hidden:            true,
			Frameless:         true,
			Transparent:       true,
			Vibrancy:          vib,
			VibrancyTint:      panelVibrancyTintFor(h.a.config()),
			DisableFocus:      true,
			AlwaysOnTop:       true,
			IgnoreMouseEvents: true,
			DisableResize:     true,
			CornerRadius:      captureHUDHeight / 2,
			Width:             captureHUDWidth,
			Height:            captureHUDHeight,
			Content:           ui.View(h.hudView),
		})
		h.hudWin.SetActiveAppearance(true)
		h.hudWin.SetContentProtection(true)
	}
}

func (h *captureHUD) show(activeFlowID string, flows []core.Flow) {
	h.ensureWindows()
	copied := append([]core.Flow(nil), flows...)
	if useUnifiedFullscreenHUD() {
		h.frameWin.Update(func() {
			h.activeFlowID.Set(activeFlowID)
			h.flows.Set(copied)
		})
		d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
		if d.Bounds.Width > 0 && d.Bounds.Height > 0 {
			h.frameWin.SetBounds(d.Bounds)
		}
		elevateCaptureOverlayWindow(h.frameWin, d)
		h.frameWin.ShowInactive()
		return
	}
	cfg := h.a.config()
	h.hudWin.Update(func() {
		h.activeFlowID.Set(activeFlowID)
		h.flows.Set(copied)
		h.glassMaterial.Set(core.NormalizeGlassMaterial(cfg.GlassMaterial))
		h.glassFrost.Set(core.NormalizeGlassFrost(cfg.GlassFrost))
	})
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	if d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
		h.frameWin.SetPosition(d.WorkArea.X, d.WorkArea.Y)
		h.frameWin.SetSize(d.WorkArea.Width, d.WorkArea.Height)
		h.frameWin.ShowInactive()

		w := min(captureHUDWidth, max(480, d.WorkArea.Width-32))
		x := d.WorkArea.X + (d.WorkArea.Width-w)/2
		y := d.WorkArea.Y + 12
		h.hudWin.SetSize(w, captureHUDHeight)
		h.hudWin.SetPosition(x, y)
		h.hudWin.ShowInactive()
		return
	}
	h.hudWin.ShowInactive()
}

func (h *captureHUD) hide() {
	if h.hudWin != nil && !h.hudWin.IsDestroyed() && h.hudWin.IsVisible() {
		h.hudWin.Hide()
	}
	if h.frameWin != nil && !h.frameWin.IsDestroyed() && h.frameWin.IsVisible() {
		h.frameWin.Hide()
	}
}

func (h *captureHUD) hudView() {
	c := ui.Current()
	applyConfigTheme(h.a.config())
	c.Root().Style(s.Background(s.Transparent))
	h.hudPillView(c.Vibrancy(), true)
}

func (h *captureHUD) hudPillView(vibrant ui.Reader[bool], fill bool) {
	c := ui.Current()
	attrs := []s.Attr{
		s.Height(captureHUDHeight),
		s.Padding(0, 14),
		s.Gap(10),
		s.Align(s.Center),
		s.Radius(captureHUDHeight / 2),
		s.Dynamic(func() s.Attr {
			if vibrant.Get() && !c.Preferences().ReduceTransparency && fill {
				isClear := core.NormalizeGlassMaterial(h.glassMaterial.Get()) == core.GlassMaterialClear
				if c.NativeGlassSupported() {
					if isClear {
						la, da := clearGlassRootVeilAlphas(h.glassFrost.Get())
						return s.Background(s.LightDark(s.Palette.Background.Alpha(la), s.Palette.Background.Alpha(da)))
					}
					return s.Background(s.Transparent)
				}
				if isClear {
					frostScale := float32(1.0)
					switch core.NormalizeGlassFrost(h.glassFrost.Get()) {
					case core.GlassFrostClear:
						frostScale = 0.65
					case core.GlassFrostDense:
						frostScale = 1.45
					}
					la := min(max(0.68*frostScale, 0.54), 0.84)
					da := min(max(0.52*frostScale, 0.42), 0.78)
					return s.Background(s.LightDark(s.Palette.Background.Alpha(la), s.Palette.Background.Alpha(da)))
				}
				return s.Background(s.LightDark(s.Palette.Background.Alpha(0.30), s.Palette.Background.Alpha(0.40)))
			}
			return s.Background(s.Palette.Background)
		}),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	}
	if fill {
		attrs = append(attrs, s.Width(s.Fill), s.Height(s.Fill))
	} else {
		attrs = append(attrs, s.MaxWidth(captureHUDWidth), s.Overflow(s.Clip))
	}
	ui.Row().Style(attrs...).Children(func() {
		// Left: Myaoi book-cat brand anchor + drag status.
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Box().Style(captureHUDMascotBox).Children(func() {
				ui.Icon(iconBrandMark).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
			})
			ui.Text(func() string { return locales.CaptureHUDTitle(appName()) }).Style(captureHUDTitle)
			ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Box().Style(captureHUDDot)
				ui.Text(locales.CaptureHUDDragHint).Style(captureHUDHint)
			})
		})

		ui.Box().Style(captureHUDDivider)

		// Center: Active OCR pipeline pill + sibling OCR pipelines.
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Justify(s.Center)).Children(func() {
			ui.For(h.flows.Get, func(f core.Flow) string { return f.ID }, func(f core.Flow) {
				flowID := f.ID
				flowName := f.Name
				ui.Text(flowName).Style(
					captureHUDPill,
					s.When(func() bool { return h.activeFlowID.Get() == flowID }, captureHUDPillOn),
				)
			})
		})

		ui.Box().Style(captureHUDDivider)

		// Right: Compact keycap hints.
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if runtime.GOOS == "darwin" {
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Text("Space").Style(captureHUDKeycap)
					ui.Text(locales.CaptureHUDSpaceWindow).Style(captureHUDHint)
				})
			}
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Text("Esc").Style(captureHUDKeycap)
				ui.Text(locales.CaptureHUDEscCancel).Style(captureHUDHint)
			})
		})
	})
}

func (h *captureHUD) frameView() {
	c := ui.Current()
	applyConfigTheme(h.a.config())
	c.Root().Style(s.Background(s.Transparent))
	vibrant := c.Vibrancy()
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6), s.Background(s.Transparent)).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Radius(12),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Accent.Alpha(0.32)),
			s.Background(s.Transparent),
		).Children(func() {
			const corner = 22
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(corner), s.Height(corner),
				s.Radius(10), s.BorderWidth(2.5, 0, 0, 2.5), s.BorderColor(s.Palette.Accent), s.Background(s.Transparent))
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Width(corner), s.Height(corner),
				s.Radius(10), s.BorderWidth(2.5, 2.5, 0, 0), s.BorderColor(s.Palette.Accent), s.Background(s.Transparent))
			ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Width(corner), s.Height(corner),
				s.Radius(10), s.BorderWidth(0, 0, 2.5, 2.5), s.BorderColor(s.Palette.Accent), s.Background(s.Transparent))
			ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Right(0), s.Width(corner), s.Height(corner),
				s.Radius(10), s.BorderWidth(0, 2.5, 2.5, 0), s.BorderColor(s.Palette.Accent), s.Background(s.Transparent))
			if useUnifiedFullscreenHUD() {
				ui.Row().Style(
					s.Position(s.Absolute), s.Top(12), s.Left(16), s.Right(16),
					s.Justify(s.Center), s.Align(s.Center),
					s.Background(s.Transparent),
				).Children(func() {
					h.hudPillView(vibrant, false)
				})
			}
		})
	})
}
