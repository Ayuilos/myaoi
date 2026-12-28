package main

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestComputeNotchConflict(t *testing.T) {
	disp := mygo.Display{
		ID:       1,
		Bounds:   mygo.Rectangle{X: 0, Y: 0, Width: 1512, Height: 982},
		WorkArea: mygo.Rectangle{X: 0, Y: 38, Width: 1512, Height: 944},
	}
	geom := notchGeometry{
		HasNotch:      true,
		NotchX:        661,
		NotchWidth:    190,
		NotchHeight:   38,
		MenuBarHeight: 38,
	}
	const myPID int32 = 4242

	t.Run("ignores system menu bar and own process", func(t *testing.T) {
		wins := []topWindowInfo{
			// macOS Window Server full-width menu bar
			{PID: 100, OwnerName: "Window Server", Layer: 24, Alpha: 1, X: 0, Y: 0, Width: 1512, Height: 38},
			// Control Center status bar
			{PID: 101, BundleID: "com.apple.controlcenter", OwnerName: "Control Center", Layer: 25, Alpha: 1, X: 650, Y: 0, Width: 220, Height: 38},
			// Myaoi's own Dynamic Island window
			{PID: myPID, BundleID: "me.ayuilos.myaoi", OwnerName: "Myaoi", Layer: 26, Alpha: 1, X: 584, Y: 0, Width: 344, Height: 38},
			// Full-width screen dimmer overlay
			{PID: 555, BundleID: "com.example.dimmer", OwnerName: "Dimmer", Layer: 25, Alpha: 0.4, X: 0, Y: 0, Width: 1512, Height: 982},
			// Normal browser window below menu bar
			{PID: 600, BundleID: "com.google.Chrome", OwnerName: "Google Chrome", Layer: 0, Alpha: 1, X: 100, Y: 38, Width: 1200, Height: 800},
		}
		if got := computeNotchConflict(disp, geom, myPID, wins); got.Occupied {
			t.Fatalf("expected no conflict, got %+v", got)
		}
	})

	t.Run("detects known notch app compact and expanded", func(t *testing.T) {
		compact := []topWindowInfo{
			{PID: 800, BundleID: "com.henrikruscon.Alcove", OwnerName: "Alcove", Layer: 25, Alpha: 1, X: 606, Y: 0, Width: 300, Height: 38},
		}
		got := computeNotchConflict(disp, geom, myPID, compact)
		if !got.Occupied || got.BottomY != 38 || got.Owner != "Alcove" {
			t.Fatalf("compact conflict = %+v, want Occupied=true BottomY=38 Owner=Alcove", got)
		}

		expanded := []topWindowInfo{
			{PID: 801, BundleID: "theboringteam.boringnotch", OwnerName: "Boring Notch", Layer: 3, Alpha: 1, X: 576, Y: 0, Width: 360, Height: 120},
		}
		gotExp := computeNotchConflict(disp, geom, myPID, expanded)
		if !gotExp.Occupied || gotExp.BottomY != 120 || gotExp.Owner != "Boring Notch" {
			t.Fatalf("expanded conflict = %+v, want Occupied=true BottomY=120 Owner=Boring Notch", gotExp)
		}
	})

	t.Run("detects unknown high-layer third-party notch window", func(t *testing.T) {
		wins := []topWindowInfo{
			{PID: 900, BundleID: "io.custom.myisland", OwnerName: "CustomIsland", Layer: 25, Alpha: 1, X: 620, Y: 0, Width: 280, Height: 64},
		}
		got := computeNotchConflict(disp, geom, myPID, wins)
		if !got.Occupied || got.BottomY != 64 || got.Owner != "CustomIsland" {
			t.Fatalf("unknown notch app conflict = %+v", got)
		}
	})

	t.Run("ignores windows on another monitor or far from notch", func(t *testing.T) {
		wins := []topWindowInfo{
			// On a right-side external monitor
			{PID: 800, BundleID: "com.henrikruscon.Alcove", OwnerName: "Alcove", Layer: 25, Alpha: 1, X: 1800, Y: 0, Width: 300, Height: 38},
			// Far left menu bar helper
			{PID: 802, BundleID: "com.example.menu", OwnerName: "LeftMenu", Layer: 25, Alpha: 1, X: 20, Y: 0, Width: 120, Height: 32},
		}
		if got := computeNotchConflict(disp, geom, myPID, wins); got.Occupied {
			t.Fatalf("expected no conflict for off-notch windows, got %+v", got)
		}
	})
}

func TestComputeIslandLayout(t *testing.T) {
	notchedDisp := mygo.Display{
		ID:       1,
		Bounds:   mygo.Rectangle{X: 0, Y: 0, Width: 1512, Height: 982},
		WorkArea: mygo.Rectangle{X: 0, Y: 38, Width: 1512, Height: 944},
	}
	notchedGeom := notchGeometry{
		HasNotch:      true,
		NotchX:        661,
		NotchWidth:    190,
		NotchHeight:   38,
		MenuBarHeight: 38,
	}

	t.Run("notch fusion compact", func(t *testing.T) {
		lay := computeIslandLayout(notchedDisp, notchedGeom, notchConflict{}, core.DynamicIslandModeAuto, islandRunning, false, false)
		if lay.Floating || lay.Expanded {
			t.Fatalf("want notch-fusion compact, got %+v", lay)
		}
		if lay.WinBounds.Y != 0 || lay.PillY != 0 || lay.EarR != 12 {
			t.Fatalf("notch-fusion compact geometry mismatch: %+v", lay)
		}
		if lay.ChinH != islandNotchChin || lay.PillH != 38+islandNotchChin || lay.NotchW != 190 {
			t.Fatalf("notch-fusion compact size mismatch: %+v", lay)
		}
	})

	t.Run("every state shares one fixed window envelope", func(t *testing.T) {
		for _, mode := range []string{core.DynamicIslandModeAuto, core.DynamicIslandModeFloating} {
			for _, g := range []notchGeometry{notchedGeom, {MenuBarHeight: 25}} {
				base := computeIslandLayout(notchedDisp, g, notchConflict{}, mode, islandRunning, false, false)
				for _, st := range []struct {
					phase    islandPhase
					parallel bool
				}{{islandRunning, false}, {islandRunning, true}, {islandDone, false}, {islandError, false}} {
					lay := computeIslandLayout(notchedDisp, g, notchConflict{}, mode, st.phase, true, st.parallel)
					if lay.WinBounds != base.WinBounds {
						t.Fatalf("mode=%s notch=%v: expanded window %+v differs from compact %+v", mode, g.HasNotch, lay.WinBounds, base.WinBounds)
					}
					if lay.PillX < 0 || lay.PillX+lay.PillW > lay.WinBounds.Width || lay.PillY+lay.PillH > lay.WinBounds.Height {
						t.Fatalf("mode=%s notch=%v: pill %+v does not fit window %+v", mode, g.HasNotch, lay, lay.WinBounds)
					}
				}
			}
		}
	})

	t.Run("notch fusion expanded keeps content below camera", func(t *testing.T) {
		lay := computeIslandLayout(notchedDisp, notchedGeom, notchConflict{}, core.DynamicIslandModeAuto, islandDone, true, false)
		if lay.Floating || lay.TopSafeInset != 38 || lay.PillH != 38+104 || lay.PillW < 190+214 {
			t.Fatalf("notch-fusion expanded geometry mismatch: %+v", lay)
		}
	})

	t.Run("auto conflict avoidance yields 8pt below occupying window", func(t *testing.T) {
		conf := notchConflict{Occupied: true, BottomY: 110, Owner: "Alcove"}
		lay := computeIslandLayout(notchedDisp, notchedGeom, conf, core.DynamicIslandModeAuto, islandRunning, false, false)
		if !lay.Floating || lay.EarR != 0 {
			t.Fatalf("want floating yield mode, got %+v", lay)
		}
		visualTop := lay.WinBounds.Y + lay.PillY
		if visualTop != 118 {
			t.Fatalf("visualTop = %d, want 118 (BottomY 110 + 8pt gap)", visualTop)
		}
	})

	t.Run("forced notch mode ignores conflict", func(t *testing.T) {
		conf := notchConflict{Occupied: true, BottomY: 110, Owner: "Alcove"}
		lay := computeIslandLayout(notchedDisp, notchedGeom, conf, core.DynamicIslandModeNotch, islandRunning, false, false)
		if lay.Floating || lay.WinBounds.Y != 0 {
			t.Fatalf("forced notch mode should stay fused at y=0, got %+v", lay)
		}
	})

	t.Run("forced floating mode sits below notch", func(t *testing.T) {
		lay := computeIslandLayout(notchedDisp, notchedGeom, notchConflict{}, core.DynamicIslandModeFloating, islandDone, true, false)
		if !lay.Floating || !lay.Expanded {
			t.Fatalf("want floating expanded done card, got %+v", lay)
		}
		if visualTop := lay.WinBounds.Y + lay.PillY; visualTop != 46 {
			t.Fatalf("visualTop = %d, want 46 (NotchHeight 38 + 8)", visualTop)
		}
	})

	t.Run("windows display below top taskbar or at screen edge", func(t *testing.T) {
		noBar := mygo.Display{ID: 3, Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}, WorkArea: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}}
		lay := computeIslandLayout(noBar, notchGeometry{MenuBarHeight: 0}, notchConflict{}, core.DynamicIslandModeAuto, islandRunning, false, false)
		if !lay.Floating || lay.EarR != 0 || lay.TopSafeInset != 0 || lay.WinBounds.Y+lay.PillY != 12 {
			t.Fatalf("bottom-taskbar layout mismatch: %+v visualTop=%d", lay, lay.WinBounds.Y+lay.PillY)
		}
		topBar := mygo.Display{ID: 3, Bounds: noBar.Bounds, WorkArea: mygo.Rectangle{X: 0, Y: 40, Width: 1920, Height: 1040}}
		lay = computeIslandLayout(topBar, notchGeometry{MenuBarHeight: 40}, notchConflict{}, core.DynamicIslandModeAuto, islandRunning, false, false)
		if !lay.Floating || lay.WinBounds.Y+lay.PillY != 48 {
			t.Fatalf("top-taskbar layout mismatch: %+v visualTop=%d", lay, lay.WinBounds.Y+lay.PillY)
		}
	})

	t.Run("non-notched external display with offset bounds", func(t *testing.T) {
		extDisp := mygo.Display{
			ID:       2,
			Bounds:   mygo.Rectangle{X: 1512, Y: -200, Width: 2560, Height: 1440},
			WorkArea: mygo.Rectangle{X: 1512, Y: -175, Width: 2560, Height: 1415},
		}
		extGeom := notchGeometry{HasNotch: false, MenuBarHeight: 25}
		lay := computeIslandLayout(extDisp, extGeom, notchConflict{}, core.DynamicIslandModeAuto, islandRunning, false, false)
		if !lay.Floating {
			t.Fatalf("non-notched display must use floating mode: %+v", lay)
		}
		visualTop := lay.WinBounds.Y + lay.PillY
		if visualTop != -167 {
			t.Fatalf("visualTop = %d, want -167 (-200 + 25 + 8)", visualTop)
		}
		centerX := lay.WinBounds.X + lay.WinBounds.Width/2
		wantCenterX := extDisp.Bounds.X + extDisp.Bounds.Width/2
		if centerX != wantCenterX {
			t.Fatalf("centerX = %d, want %d", centerX, wantCenterX)
		}
	})
}

func TestDynamicIslandStateMachine(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	di := newDynamicIsland(h.a)
	di.supported = true
	now := time.Unix(1_700_000_000, 0)
	di.nowFn = func() time.Time { return now }

	// 1. Panel open + default mode -> hidden while running.
	di.setPanelVisible(true)
	di.onRunStart(islandRunInfo{Gen: 1, Kind: islandRunText, WingTag: "译中", FloatingTitle: "正在翻译…", Title: "翻译 · 简体中文"})
	if di.windowVisible {
		t.Fatal("island should stay hidden while panel is visible in default mode")
	}

	// 2. Panel hides mid-run -> island takes over in compact running state.
	di.setPanelVisible(false)
	if !di.windowVisible || di.phase != islandRunning || di.layout.Expanded {
		t.Fatalf("island should appear compact when panel hides: visible=%v phase=%v expanded=%v", di.windowVisible, di.phase, di.layout.Expanded)
	}

	// 3. Hover expands running island; leave collapses it.
	di.setHovered(true)
	if !di.layout.Expanded {
		t.Fatal("hover should expand running island")
	}
	di.setHovered(false)
	if di.layout.Expanded {
		t.Fatal("hover leave should collapse running island")
	}

	// 4. Stale gen events are ignored.
	di.onRunDone(999, "stale", time.Second)
	if di.phase != islandRunning {
		t.Fatalf("stale gen changed phase to %v", di.phase)
	}

	// 5. Run completes while hidden -> expands to Done card.
	di.onRunDone(1, "你好世界", 1800*time.Millisecond)
	if !di.windowVisible || di.phase != islandDone || !di.layout.Expanded {
		t.Fatalf("expected expanded done card: visible=%v phase=%v expanded=%v", di.windowVisible, di.phase, di.layout.Expanded)
	}

	// 6. Hover pauses countdown, copy writes clipboard, openPanel dismisses & shows panel.
	now = now.Add(1500 * time.Millisecond)
	di.setHovered(true)
	if !di.pausedSig.Peek() {
		t.Fatal("hovering done card should pause countdown")
	}
	if di.countdownRemain <= 0 || di.countdownRemain >= islandDoneDuration {
		t.Fatalf("unexpected remaining countdown after pause: %v", di.countdownRemain)
	}
	di.copyDone()
	if got := h.clip.ReadText(); got != "你好世界" {
		t.Fatalf("clipboard = %q, want %q", got, "你好世界")
	}
	if !di.copiedSig.Peek() {
		t.Fatal("copiedSig should be true right after copyDone")
	}

	showCalled := false
	h.a.show = func() { showCalled = true }
	di.openPanel()
	if !showCalled || di.windowVisible || di.phase != islandHidden {
		t.Fatalf("openPanel failed: showCalled=%v visible=%v phase=%v", showCalled, di.windowVisible, di.phase)
	}

	// 7. AlwaysShow=true mirrors running state even while panel is visible.
	di.syncConfig(core.DynamicIslandModeAuto, true)
	di.setPanelVisible(true)
	di.onRunStart(islandRunInfo{Gen: 2, Kind: islandRunOCR, WingTag: "OCR", FloatingTitle: "截图识别中…", Title: "截图识别并翻译"})
	if !di.windowVisible {
		t.Fatal("alwaysShow=true should show island even while panel is open")
	}

	// 8. Mode=off hides immediately.
	di.syncConfig(core.DynamicIslandModeOff, true)
	if di.windowVisible {
		t.Fatal("mode=off must hide island immediately")
	}
}

func TestDynamicIslandViewsRenderCleanly(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	di := newDynamicIsland(h.a)
	di.supported = true
	di.panelVisible = false
	di.geom = notchGeometry{HasNotch: true, NotchX: 661, NotchWidth: 190, NotchHeight: 38, MenuBarHeight: 38}

	checkClean := func(t *testing.T, name string, w, h int, wants ...string) {
		t.Helper()
		tt := ui.NewTester(di.view, float32(w), float32(h))
		t.Cleanup(func() { tt.SetLocale("") })
		tt.SetLocale("")
		tt.SetLocale("zh-Hans")
		tt.Frame()
		for _, want := range wants {
			if !tt.HasText(want) {
				t.Errorf("%s: missing %q in %q", name, want, tt.Texts())
			}
		}
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("%s: untracked signal reads: %v", name, u)
		}
		if se := tt.StaticEffects(); len(se) > 0 {
			t.Errorf("%s: static effects: %v", name, se)
		}
	}

	// 1. Compact notch-fusion running
	di.onRunStart(islandRunInfo{Gen: 1, Kind: islandRunText, WingTag: "译中", FloatingTitle: "正在翻译…", Title: "翻译 · 简体中文"})
	checkClean(t, "compact-notch", di.layout.WinBounds.Width, di.layout.WinBounds.Height, "译中")

	// 2. Compact floating running (conflict avoidance / non-notch)
	di.syncConfig(core.DynamicIslandModeFloating, false)
	checkClean(t, "compact-floating", di.layout.WinBounds.Width, di.layout.WinBounds.Height, "正在翻译…", "译中")

	// 3. Expanded running text
	di.syncConfig(core.DynamicIslandModeAuto, false)
	di.onRunDelta(1, "后台流式译文预览内容", nil)
	di.setHovered(true)
	checkClean(t, "expanded-text", di.layout.WinBounds.Width, di.layout.WinBounds.Height, "翻译 · 简体中文", "后台流式译文预览内容", "打开面板", "停止")

	// 4. Expanded pipeline multi-step
	di.onRunProgress(islandRunInfo{
		Gen: 1, Kind: islandRunPipeline, WingTag: "2/3", FloatingTitle: "流水线 · 2/3", Title: "学术精读流水线",
		Snippet: "第 2 步正在翻译…",
		Steps: []stepView{
			{id: "s1", name: "识别原文", status: "done"},
			{id: "s2", name: "译为中文", status: "running"},
			{id: "s3", name: "术语校对", status: "pending"},
		},
	})
	checkClean(t, "expanded-pipeline", di.layout.WinBounds.Width, di.layout.WinBounds.Height, "学术精读流水线", "① 识别原文 ✓", "② 译为中文 ↻")

	// 5. Expanded parallel 2-branch
	di.onRunProgress(islandRunInfo{
		Gen: 1, Kind: islandRunParallel, WingTag: "2路", FloatingTitle: "并行 · 2 路", Title: "双语对照润色",
		Branches: []stepView{
			{id: "b1", name: "信达雅译文", status: "running", text: "原生液态胶囊…"},
			{id: "b2", name: "关键术语表", status: "done", text: "Notch Fusion"},
		},
	})
	checkClean(t, "expanded-parallel", di.layout.WinBounds.Width, di.layout.WinBounds.Height, "双语对照润色", "信达雅译文", "关键术语表")

	// 6. Expanded Done card
	di.setHovered(false)
	di.onRunDone(1, "翻译完成的最终文本", 1900*time.Millisecond)
	checkClean(t, "expanded-done", di.layout.WinBounds.Width, di.layout.WinBounds.Height, "翻译完成的最终文本", "一键复制", "打开面板")

	// 7. Expanded Error card
	di.onRunStart(islandRunInfo{Gen: 2, Kind: islandRunText, WingTag: "译中", FloatingTitle: "正在翻译…", Title: "翻译 · 简体中文"})
	di.onRunError(2, "连接超时", 800*time.Millisecond)
	checkClean(t, "expanded-error", di.layout.WinBounds.Width, di.layout.WinBounds.Height, "处理失败", "连接超时", "打开面板重试")
}

func TestEvalIslandMorphSpring(t *testing.T) {
	from := islandPillGeo{X: 100, Y: 0, W: 190, H: 38, Radius: 13, EarR: 0, Alpha: 1}
	to := islandPillGeo{X: 50, Y: 0, W: 400, H: 170, Radius: 24, EarR: 12, Alpha: 1}
	anim := islandMorphAnim{Gen: 1, From: from, To: to, Spring: islandSpringExpand, Settle: islandSettleOf(islandSpringExpand, 600*time.Millisecond)}
	if anim.Settle <= 0 {
		t.Fatal("settle time must be positive")
	}

	g, active := evalIslandMorph(anim, 0, false)
	if !active || g.W != from.W || g.H != from.H {
		t.Fatalf("t=0 should sit at From and be active: %+v active=%v", g, active)
	}

	g, active = evalIslandMorph(anim, anim.Settle/3, false)
	if !active || g.W <= from.W || g.H <= from.H {
		t.Fatalf("mid-flight must be growing: %+v active=%v", g, active)
	}
	if g.Radius < 0 || g.EarR < 0 || g.Alpha < 0 || g.Alpha > 1 {
		t.Fatalf("radius/ear/alpha must stay clamped: %+v", g)
	}

	g, active = evalIslandMorph(anim, anim.Settle, false)
	if active || g != to {
		t.Fatalf("settled must be To and inactive: %+v active=%v", g, active)
	}

	g, active = evalIslandMorph(anim, anim.Settle/4, true)
	if active || g != to {
		t.Fatalf("reduce motion must jump to To: %+v active=%v", g, active)
	}

	fade := islandMorphAnim{From: islandPillGeo{W: 100, H: 30, Alpha: 0}, To: islandPillGeo{W: 100, H: 30, Alpha: 1}, Spring: islandSpringExpand, Settle: anim.Settle}
	for d := time.Duration(0); d < anim.Settle; d += 20 * time.Millisecond {
		if g, _ := evalIslandMorph(fade, d, false); g.Alpha < 0 || g.Alpha > 1 {
			t.Fatalf("alpha out of range at %v: %v", d, g.Alpha)
		}
	}
}

func TestDynamicIslandNotchHeaderAndFloatingHeader(t *testing.T) {
	render := func(t *testing.T, mode string, geom notchGeometry, finish func(di *dynamicIsland), wants ...string) {
		t.Helper()
		h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
		di := newDynamicIsland(h.a)
		di.supported = true
		di.geom = geom
		di.mode = mode
		di.onRunStart(islandRunInfo{Gen: 1, Kind: islandRunText, WingTag: "译中", FloatingTitle: "正在翻译…", Title: "翻译 · 简体中文"})
		finish(di)
		tt := ui.NewTester(di.view, float32(di.layout.WinBounds.Width), float32(di.layout.WinBounds.Height))
		t.Cleanup(func() { tt.SetLocale("") })
		tt.SetLocale("")
		tt.SetLocale("zh-Hans")
		tt.Frame()
		for _, w := range wants {
			if !tt.HasText(w) {
				t.Errorf("missing %q in %q", w, tt.Texts())
			}
		}
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked: %v", u)
		}
		if se := tt.StaticEffects(); len(se) > 0 {
			t.Errorf("static effects: %v", se)
		}
	}
	notched := notchGeometry{HasNotch: true, NotchX: 661, NotchWidth: 190, NotchHeight: 38, MenuBarHeight: 38}

	t.Run("notch done uses wings", func(t *testing.T) {
		render(t, core.DynamicIslandModeNotch, notched, func(di *dynamicIsland) { di.onRunDone(1, "最终译文", 1500*time.Millisecond) },
			"已完成", "翻译 · 简体中文", "最终译文", "×")
	})
	t.Run("notch error uses wings", func(t *testing.T) {
		render(t, core.DynamicIslandModeNotch, notched, func(di *dynamicIsland) { di.onRunError(1, "超时", time.Second) },
			"处理失败", "超时", "×")
	})
	t.Run("notch running uses wings", func(t *testing.T) {
		render(t, core.DynamicIslandModeNotch, notched, func(di *dynamicIsland) { di.setHovered(true) },
			"译中", "翻译 · 简体中文", "停止")
	})
	t.Run("floating done keeps full header", func(t *testing.T) {
		render(t, core.DynamicIslandModeFloating, notched, func(di *dynamicIsland) { di.onRunDone(1, "最终译文", 1500*time.Millisecond) },
			"翻译 · 简体中文 · 已完成", "最终译文", "×")
	})
	t.Run("floating error keeps full header", func(t *testing.T) {
		render(t, core.DynamicIslandModeFloating, notched, func(di *dynamicIsland) { di.onRunError(1, "超时", time.Second) },
			"处理失败", "超时")
	})
}

func TestDynamicIslandSupportedForOS(t *testing.T) {
	for goos, want := range map[string]bool{"darwin": true, "windows": true, "linux": false} {
		if got := dynamicIslandSupportedForOS(goos); got != want {
			t.Errorf("dynamicIslandSupportedForOS(%q) = %v, want %v", goos, got, want)
		}
	}
}

// fakeIslandWindow records the native window lifecycle the controller drives.
type fakeIslandWindow struct {
	mu         sync.Mutex
	visible    bool
	destroyed  bool
	regionNil  bool
	region     []mygo.Rectangle
	hideCalls  int
	showCalls  int
	regionSets int
}

func (f *fakeIslandWindow) IsVisible() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.visible && !f.destroyed
}
func (f *fakeIslandWindow) IsDestroyed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.destroyed
}
func (f *fakeIslandWindow) ShowInactive() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.visible = true
	f.showCalls++
}
func (f *fakeIslandWindow) Hide() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.visible = false
	f.hideCalls++
}
func (f *fakeIslandWindow) Destroy() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.destroyed = true
	f.visible = false
}
func (f *fakeIslandWindow) SetInputRegion(r []mygo.Rectangle) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.regionNil = r == nil
	f.region = append([]mygo.Rectangle(nil), r...)
	f.regionSets++
}
func (f *fakeIslandWindow) Configure(mygo.Rectangle) {}
func (f *fakeIslandWindow) Raise()                   {}

func (f *fakeIslandWindow) snapshot() (visible, regionNil bool, regionLen int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.visible, f.regionNil, len(f.region)
}

// islandRig drives a dynamicIsland on a fake window, serializing the test
// goroutine and every timer callback the way the real UI thread would.
type islandRig struct {
	t    *testing.T
	mu   sync.Mutex
	h    *harness
	di   *dynamicIsland
	host *fakeIslandWindow
}

func newIslandRig(t *testing.T) *islandRig {
	t.Helper()
	r := &islandRig{t: t, h: newHarness(t, testConfig(), newSecrets(key, "sk-test")), host: &fakeIslandWindow{}}
	di := newDynamicIsland(r.h.a)
	di.supported = true
	di.geom = notchGeometry{HasNotch: true, NotchX: 661, NotchWidth: 190, NotchHeight: 38, MenuBarHeight: 38}
	di.host = r.host
	di.uiDispatchFn = func(fn func()) { r.do(fn) }
	di.retractSettleDelay = func(islandMorphAnim) time.Duration { return 20 * time.Millisecond }
	di.hoverLeaveDelay = 15 * time.Millisecond
	di.copiedFlashDur = 400 * time.Millisecond
	di.conflictPollFreq = 10 * time.Millisecond
	di.cursorPointFn = func() mygo.Point { return mygo.Point{X: -1 << 20, Y: -1 << 20} }
	di.queryTopWinsFn = func() []topWindowInfo { return nil }
	r.di = di
	t.Cleanup(func() { r.do(di.close) })
	return r
}

func (r *islandRig) do(fn func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn()
}

func (r *islandRig) startRun(gen int) {
	r.do(func() {
		r.di.setPanelVisible(false)
		r.di.onRunStart(islandRunInfo{Gen: gen, Kind: islandRunText, WingTag: "译中", FloatingTitle: "正在翻译…", Title: "翻译 · 简体中文"})
	})
}

func (r *islandRig) showDone(gen int) {
	r.startRun(gen)
	r.do(func() { r.di.onRunDone(gen, "你好世界", time.Second) })
	if v, _, _ := r.host.snapshot(); !v {
		r.t.Fatal("done card should be on screen")
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (r *islandRig) waitSettled(what string) {
	r.t.Helper()
	waitFor(r.t, what, func() bool {
		v, _, _ := r.host.snapshot()
		var retracting bool
		r.do(func() { retracting = r.di.retracting })
		return !v && !retracting
	})
	if _, regionNil, _ := r.host.snapshot(); !regionNil {
		r.t.Fatalf("%s: SetInputRegion(nil) was never restored; the pointer watcher would leak", what)
	}
}

// P1-1: a second hideWindow() while the retract is running used to cancel the
// settle timer, leaving the topmost window visible and the input watcher alive.
func TestDynamicIslandRetractReentrantHide(t *testing.T) {
	t.Run("open panel from done card", func(t *testing.T) {
		r := newIslandRig(t)
		r.showDone(1)
		r.h.a.show = func() { r.di.setPanelVisible(true) }
		r.do(r.di.openPanel)
		r.waitSettled("open panel retract")
	})
	t.Run("run starts while retracting with panel open", func(t *testing.T) {
		r := newIslandRig(t)
		r.showDone(1)
		r.do(func() {
			r.di.setPanelVisible(true)
			r.di.onRunStart(islandRunInfo{Gen: 2, Kind: islandRunText, WingTag: "译中", Title: "翻译"})
		})
		r.waitSettled("run start during retract")
	})
	t.Run("config off while retracting", func(t *testing.T) {
		r := newIslandRig(t)
		r.showDone(1)
		r.do(func() {
			r.di.dismiss()
			r.di.syncConfig(core.DynamicIslandModeOff, false)
		})
		r.waitSettled("config off during retract")
	})
	t.Run("run stops then panel opens during retract", func(t *testing.T) {
		r := newIslandRig(t)
		r.startRun(1)
		r.do(func() {
			r.di.onRunStopped(1)
			r.di.setPanelVisible(true)
		})
		r.waitSettled("stop then open")
	})
	t.Run("re-show mid retract keeps the window", func(t *testing.T) {
		r := newIslandRig(t)
		r.startRun(1)
		r.do(func() { r.di.setPanelVisible(true) })
		r.do(func() { r.di.setPanelVisible(false) })
		time.Sleep(80 * time.Millisecond)
		v, regionNil, n := r.host.snapshot()
		var retracting bool
		r.do(func() { retracting = r.di.retracting })
		if !v || retracting || regionNil || n == 0 {
			t.Fatalf("island must stay up with a live input rect: visible=%v retracting=%v regionNil=%v rects=%d", v, retracting, regionNil, n)
		}
	})
}

// P1-2: callbacks that outlive close() are dropped, never run off-thread.
func TestDynamicIslandOnUIDropsAfterClose(t *testing.T) {
	r := newIslandRig(t)
	r.startRun(1)
	var closed bool // guarded by r.mu
	var late atomic.Int64
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					r.di.onUI(func() {
						if closed {
							late.Add(1)
						}
					})
				}
			}
		}()
	}
	time.Sleep(10 * time.Millisecond)
	r.do(func() {
		r.di.winAtomic.Store(&mygo.Window{}) // close() must clear it
		r.di.close()
		closed = true
	})
	time.Sleep(20 * time.Millisecond)
	close(stop)
	wg.Wait()
	if n := late.Load(); n != 0 {
		t.Fatalf("%d callbacks ran after close()", n)
	}
	r.do(func() {
		if r.di.phase != islandHidden {
			t.Errorf("close() must reset the phase, got %v", r.di.phase)
		}
	})
	if r.di.winAtomic.Load() != nil {
		t.Fatal("winAtomic must be cleared by close()")
	}
	if !r.host.IsDestroyed() {
		t.Fatal("close() must destroy the window")
	}
	// A late callback after shutdown must not resurrect the island.
	r.host.mu.Lock()
	showsBefore := r.host.showCalls
	r.host.mu.Unlock()
	r.do(func() {
		r.di.setPanelVisible(false)
		r.di.setCaptureActive(true)
		r.di.setCaptureActive(false)
		r.di.onRunStart(islandRunInfo{Gen: 9, Kind: islandRunText, WingTag: "译中", Title: "x"})
		r.di.reconcile()
		if r.di.phase != islandHidden || r.di.windowVisible {
			t.Errorf("island came back after close(): phase=%v visible=%v", r.di.phase, r.di.windowVisible)
		}
	})
	r.host.mu.Lock()
	showsAfter := r.host.showCalls
	r.host.mu.Unlock()
	if showsAfter != showsBefore {
		t.Fatal("a closed island must never show its window again")
	}
}

// P2-1: a hover leave suppressed near the pill edge must be re-checked.
func TestDynamicIslandHoverLeaveRearmsAndGenGuards(t *testing.T) {
	r := newIslandRig(t)
	var cursor mygo.Point
	r.di.cursorPointFn = func() mygo.Point { return cursor }
	r.startRun(1)
	r.do(func() { r.di.setHovered(true) })
	r.do(func() {
		l := r.di.layout
		cursor = mygo.Point{X: l.WinBounds.X + l.PillX + l.PillW + 1, Y: l.WinBounds.Y + l.PillY + l.PillH/2}
		r.di.setHovered(false)
	})
	time.Sleep(90 * time.Millisecond)
	var hovered bool
	r.do(func() { hovered = r.di.hovered })
	if !hovered {
		t.Fatal("leave must stay suppressed while the pointer rests next to the pill")
	}
	r.do(func() { cursor = mygo.Point{X: -5000, Y: -5000} })
	waitFor(t, "hover leave after the pointer moved away", func() bool {
		var h bool
		r.do(func() { h = r.di.hovered })
		return !h
	})

	// A queued leave check must not fire after a newer hover-in.
	r.do(func() { r.di.setHovered(true) })
	r.do(func() {
		r.di.setHovered(false)
		r.di.setHovered(true)
	})
	time.Sleep(90 * time.Millisecond)
	r.do(func() { hovered = r.di.hovered })
	if !hovered {
		t.Fatal("stale hover-leave callback collapsed the island")
	}
}

func TestDynamicIslandParallelErrorAndSkippedSteps(t *testing.T) {
	steps := func(st ...string) []stepView {
		out := make([]stepView, len(st))
		for i, v := range st {
			out[i] = stepView{id: string(rune('a' + i)), name: "s", status: v}
		}
		return out
	}
	for _, tc := range []struct {
		statuses []string
		want     string
	}{
		{[]string{"done", "skipped", "pending"}, "3/3"},
		{[]string{"done", "error", "pending"}, "3/3"},
		{[]string{"done", "pending", "pending"}, "2/3"},
		{[]string{"skipped", "pending", "pending"}, "2/3"},
	} {
		_, wing, _, _ := islandRunDescriptor(core.Flow{}, "x", false, steps(tc.statuses...), nil)
		if wing != tc.want {
			t.Errorf("statuses %v: wing = %q, want %q", tc.statuses, wing, tc.want)
		}
	}

	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	di := newDynamicIsland(h.a)
	di.supported = true
	di.geom = notchGeometry{HasNotch: true, NotchX: 661, NotchWidth: 190, NotchHeight: 38, MenuBarHeight: 38}
	di.onRunStart(islandRunInfo{Gen: 1, Kind: islandRunText, WingTag: "译中", Title: "x"})
	di.setHovered(true)
	di.onRunProgress(islandRunInfo{
		Gen: 1, Kind: islandRunParallel, WingTag: "2路", FloatingTitle: "并行", Title: "对照",
		Branches: []stepView{
			{id: "b1", name: "甲路", status: "error", errText: "请求超时"},
			{id: "b2", name: "乙路", status: "skipped"},
		},
	})
	tt := ui.NewTester(di.view, float32(di.layout.WinBounds.Width), float32(di.layout.WinBounds.Height))
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if !tt.HasText("请求超时") {
		t.Errorf("failed branch must show its error, got %q", tt.Texts())
	}
	zh := locales.In("zh-Hans")
	if !tt.HasText(zh.PanelStepSkippedShort()) {
		t.Errorf("skipped branch must be marked, got %q", tt.Texts())
	}
	if tt.HasText(zh.IslandStreamingFallback()) {
		t.Errorf("no branch should show the streaming fallback, got %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("static effects: %v", se)
	}
}

// P2-3: opening the panel mid-run must unmount the pill content, not leave it
// floating over the desktop while the pill background retracts.
func TestDynamicIslandMidRunPanelOpenHidesContent(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	di := newDynamicIsland(h.a)
	di.supported = true
	di.geom = notchGeometry{HasNotch: true, NotchX: 661, NotchWidth: 190, NotchHeight: 38, MenuBarHeight: 38}
	di.onRunStart(islandRunInfo{Gen: 1, Kind: islandRunText, WingTag: "译中", FloatingTitle: "正在翻译…", Title: "翻译"})

	render := func() *ui.Tester {
		tt := ui.NewTester(di.view, float32(di.layout.WinBounds.Width), float32(di.layout.WinBounds.Height))
		t.Cleanup(func() { tt.SetLocale("") })
		tt.SetLocale("")
		tt.SetLocale("zh-Hans")
		tt.Frame()
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked: %v", u)
		}
		if se := tt.StaticEffects(); len(se) > 0 {
			t.Errorf("static effects: %v", se)
		}
		return tt
	}
	if !di.showingSig.Peek() || !render().HasText("译中") {
		t.Fatal("running island should show its content while on screen")
	}
	di.setPanelVisible(true)
	if di.phase != islandRunning || di.showingSig.Peek() {
		t.Fatalf("phase=%v showing=%v, want running + not showing", di.phase, di.showingSig.Peek())
	}
	if render().HasText("译中") {
		t.Fatal("content must be unmounted once the pill is retracting")
	}
}

// P2-4: the running poller follows the island to another display.
func TestDynamicIslandConflictPollUpdatesDisplay(t *testing.T) {
	r := newIslandRig(t)
	disp1 := mygo.Display{ID: 1, Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 1512, Height: 982}}
	disp2 := mygo.Display{ID: 2, Bounds: mygo.Rectangle{X: 1512, Y: 0, Width: 1512, Height: 982}}
	geom1 := notchGeometry{HasNotch: true, NotchX: 661, NotchWidth: 190, NotchHeight: 38, MenuBarHeight: 38}
	geom2 := notchGeometry{HasNotch: true, NotchX: 1512 + 661, NotchWidth: 190, NotchHeight: 38, MenuBarHeight: 38}
	r.di.queryTopWinsFn = func() []topWindowInfo {
		return []topWindowInfo{{PID: 800, BundleID: "com.henrikruscon.Alcove", OwnerName: "Alcove", Layer: 25, Alpha: 1, X: 1512 + 606, Y: 0, Width: 300, Height: 38}}
	}
	r.startRun(1)
	r.do(func() { r.di.startConflictPoll(disp1, geom1) })
	time.Sleep(60 * time.Millisecond)
	var occupied bool
	r.do(func() { occupied = r.di.conflict.Occupied })
	if occupied {
		t.Fatal("no notch app sits on display 1")
	}
	r.do(func() { r.di.startConflictPoll(disp2, geom2) })
	waitFor(t, "conflict on display 2", func() bool {
		var o bool
		r.do(func() { o = r.di.conflict.Occupied })
		return o
	})
}

func TestDynamicIslandCopyGenAndDismissTransientImmediate(t *testing.T) {
	t.Run("copy flash is not cleared early by a stale timer", func(t *testing.T) {
		r := newIslandRig(t)
		r.showDone(1)
		r.do(func() {
			r.di.copiedFlashDur = 40 * time.Millisecond
			r.di.copyDone()
		})
		time.Sleep(20 * time.Millisecond)
		r.do(func() {
			r.di.copiedFlashDur = 800 * time.Millisecond
			r.di.copyDone()
		})
		time.Sleep(60 * time.Millisecond) // past the stale 40ms deadline, far from the 800ms one
		var copied bool
		r.do(func() { copied = r.di.copiedSig.Peek() })
		if !copied {
			t.Fatal("first copy timer cleared the second copy's flash early")
		}
		waitFor(t, "copy flash to clear", func() bool {
			var c bool
			r.do(func() { c = r.di.copiedSig.Peek() })
			return !c
		})
	})
	t.Run("done card hides synchronously", func(t *testing.T) {
		r := newIslandRig(t)
		r.showDone(1)
		r.do(r.di.dismissTransient)
		v, regionNil, _ := r.host.snapshot()
		var retracting bool
		r.do(func() { retracting = r.di.retracting })
		if v || !regionNil || retracting {
			t.Fatalf("visible=%v regionNil=%v retracting=%v, want hidden/true/false", v, regionNil, retracting)
		}
	})
	t.Run("mid retract flushes synchronously", func(t *testing.T) {
		r := newIslandRig(t)
		r.showDone(1)
		r.do(r.di.dismiss)
		var retracting bool
		r.do(func() { retracting = r.di.retracting })
		if !retracting {
			t.Fatal("dismiss should start a retract")
		}
		r.do(r.di.dismissTransient)
		v, regionNil, _ := r.host.snapshot()
		r.do(func() { retracting = r.di.retracting })
		if v || !regionNil || retracting {
			t.Fatalf("visible=%v regionNil=%v retracting=%v, want hidden/true/false", v, regionNil, retracting)
		}
	})
}

// A screenshot freeze must never capture the island, running or finished.
func TestDynamicIslandCaptureSuppressesRunningPill(t *testing.T) {
	visible := func(r *islandRig) bool { v, _, _ := r.host.snapshot(); return v }
	t.Run("panel hides during capture", func(t *testing.T) {
		r := newIslandRig(t)
		r.do(func() { r.di.setPanelVisible(true) })
		r.do(func() {
			r.di.onRunStart(islandRunInfo{Gen: 1, Kind: islandRunText, WingTag: "译中", Title: "翻译"})
		})
		r.do(func() {
			r.di.setCaptureActive(true)
			r.di.setPanelVisible(false) // startCaptureWithKey -> a.hide()
		})
		_, regionNil, _ := r.host.snapshot()
		var phase islandPhase
		r.do(func() { phase = r.di.phase })
		if visible(r) || !regionNil || phase != islandRunning {
			t.Fatalf("visible=%v regionNil=%v phase=%v, want hidden/true/running", visible(r), regionNil, phase)
		}
		r.do(func() { r.di.setCaptureActive(false) })
		if !visible(r) {
			t.Fatal("running island must come back once the capture ends")
		}
	})
	t.Run("running pill already on screen", func(t *testing.T) {
		r := newIslandRig(t)
		r.startRun(1)
		if !visible(r) {
			t.Fatal("running pill should be on screen")
		}
		r.do(func() { r.di.setCaptureActive(true) })
		if _, regionNil, _ := r.host.snapshot(); visible(r) || !regionNil {
			t.Fatalf("pill must vanish synchronously: visible=%v regionNil=%v", visible(r), regionNil)
		}
		r.do(func() { r.di.setCaptureActive(false) })
		if !visible(r) {
			t.Fatal("pill must return after the capture")
		}
	})
	t.Run("done card", func(t *testing.T) {
		r := newIslandRig(t)
		r.showDone(1)
		r.do(func() { r.di.setCaptureActive(true) })
		_, regionNil, _ := r.host.snapshot()
		var phase islandPhase
		r.do(func() { phase = r.di.phase })
		if visible(r) || !regionNil || phase != islandHidden {
			t.Fatalf("visible=%v regionNil=%v phase=%v, want hidden/true/hidden", visible(r), regionNil, phase)
		}
		r.do(func() { r.di.setCaptureActive(false) })
		if visible(r) {
			t.Fatal("a dismissed card must stay hidden")
		}
	})
}

// P2-2: a Done card finishing while a capture hides the island must not burn
// down its countdown off screen.
func TestDynamicIslandDoneDuringCaptureDefersCountdown(t *testing.T) {
	t.Run("card shows with a fresh countdown after the capture", func(t *testing.T) {
		r := newIslandRig(t)
		r.startRun(1)
		r.do(func() {
			r.di.setCaptureActive(true)
			r.di.onRunDone(1, "译文", time.Second)
		})
		var phase islandPhase
		var started bool
		var timerArmed bool
		r.do(func() {
			phase = r.di.phase
			started = !r.di.countdownStart.IsZero()
			timerArmed = r.di.countdownTimer != nil
		})
		if v, _, _ := r.host.snapshot(); v || phase != islandDone || started || timerArmed {
			t.Fatalf("visible=%v phase=%v countdownStarted=%v timerArmed=%v, want hidden/done/false/false", v, phase, started, timerArmed)
		}
		r.do(func() { r.di.setCaptureActive(false) })
		var remain time.Duration
		r.do(func() {
			phase = r.di.phase
			started = !r.di.countdownStart.IsZero()
			remain = r.di.countdownRemain
		})
		if v, _, _ := r.host.snapshot(); !v || phase != islandDone || !started || remain != islandDoneDuration {
			t.Fatalf("visible=%v phase=%v countdownStarted=%v remain=%v, want visible/done/true/%v", v, phase, started, remain, islandDoneDuration)
		}
	})
	t.Run("card is dropped when the panel opened first", func(t *testing.T) {
		r := newIslandRig(t)
		r.startRun(1)
		r.do(func() {
			r.di.setCaptureActive(true)
			r.di.onRunDone(1, "译文", time.Second)
			r.di.setPanelVisible(true)
			r.di.setCaptureActive(false)
		})
		var phase islandPhase
		r.do(func() { phase = r.di.phase })
		time.Sleep(60 * time.Millisecond)
		if v, _, _ := r.host.snapshot(); v || phase != islandHidden {
			t.Fatalf("visible=%v phase=%v, want hidden/hidden", v, phase)
		}
	})
	t.Run("overlapping capture and late hover-in preserve deferred card and countdown", func(t *testing.T) {
		r := newIslandRig(t)
		r.startRun(1)
		r.do(func() {
			r.di.setCaptureActive(true)
			r.di.onRunDone(1, "译文", time.Second)
			r.di.setCaptureActive(true) // idempotent across overlapping captures
			r.di.setHovered(true)       // late hover-in while suppressed must be ignored
		})
		var phase islandPhase
		var hovered bool
		r.do(func() {
			phase = r.di.phase
			hovered = r.di.hovered
		})
		if phase != islandDone || hovered {
			t.Fatalf("phase=%v hovered=%v, want done/false", phase, hovered)
		}
		r.do(func() { r.di.setCaptureActive(false) })
		var started bool
		r.do(func() {
			phase = r.di.phase
			started = !r.di.countdownStart.IsZero()
		})
		if v, _, _ := r.host.snapshot(); !v || phase != islandDone || !started {
			t.Fatalf("visible=%v phase=%v started=%v, want visible/done/true", v, phase, started)
		}
	})
}

// captureIslandRig wires a real dynamicIsland (on a fake window) into the
// harness app exactly like main.go does: hide/show drive setPanelVisible.
type captureIslandRig struct {
	h    *harness
	di   *dynamicIsland
	host *fakeIslandWindow
}

func newCaptureIslandRig(t *testing.T) *captureIslandRig {
	t.Helper()
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	di := newDynamicIsland(h.a)
	di.supported = true
	di.geom = notchGeometry{HasNotch: true, NotchX: 661, NotchWidth: 190, NotchHeight: 38, MenuBarHeight: 38}
	host := &fakeIslandWindow{}
	di.host = host
	di.uiDispatchFn = func(fn func()) { h.a.panel.post(fn) }
	di.retractSettleDelay = func(islandMorphAnim) time.Duration { return 20 * time.Millisecond }
	di.cursorPointFn = func() mygo.Point { return mygo.Point{X: -1 << 20, Y: -1 << 20} }
	di.queryTopWinsFn = func() []topWindowInfo { return nil }
	h.a.island = di
	hide, show := h.a.hide, h.a.show
	h.a.hide = func() { hide(); di.setPanelVisible(false) }
	h.a.show = func() { show(); di.setPanelVisible(true) }
	t.Cleanup(di.close)
	return &captureIslandRig{h: h, di: di, host: host}
}

func (c *captureIslandRig) startBackgroundRun() {
	c.di.onRunStart(islandRunInfo{Gen: 1, Kind: islandRunText, WingTag: "译中", Title: "翻译"})
}

func (c *captureIslandRig) waitCaptureOver() {
	c.h.t.Helper()
	c.h.settle(func() bool { return !c.di.captureActive })
}

// startCaptureWithKey and the island: every way a capture can end must hand
// the island back, and a superseded capture must touch nothing.
func TestStartCaptureWithIslandIntegration(t *testing.T) {
	type outcome struct {
		img []byte
		err error
	}
	blockUntil := func(release <-chan outcome) func(context.Context) ([]byte, error) {
		return func(ctx context.Context) ([]byte, error) {
			select {
			case o := <-release:
				return o.img, o.err
			case <-ctx.Done():
				return nil, errors.New("signal: killed")
			}
		}
	}

	t.Run("cancel with the panel closed hides then restores the running pill", func(t *testing.T) {
		c := newCaptureIslandRig(t)
		c.startBackgroundRun()
		release := make(chan outcome, 1)
		c.h.desk.capFn = blockUntil(release)
		c.h.a.startCapture()
		if v, _, _ := c.host.snapshot(); v || !c.di.captureActive || c.di.phase != islandRunning {
			t.Fatalf("pill must be hidden during the capture: visible=%v active=%v phase=%v", v, c.di.captureActive, c.di.phase)
		}
		release <- outcome{err: errCaptureCanceled}
		c.waitCaptureOver()
		if v, _, _ := c.host.snapshot(); !v {
			t.Fatal("running pill must return after a cancelled capture")
		}
		if c.h.shown != 0 {
			t.Fatalf("panel was shown %d times for a cancelled background capture", c.h.shown)
		}
	})

	t.Run("cancel with the panel open brings the panel back", func(t *testing.T) {
		c := newCaptureIslandRig(t)
		c.h.visible = true
		c.di.panelVisible = true
		c.startBackgroundRun()
		release := make(chan outcome, 1)
		c.h.desk.capFn = blockUntil(release)
		c.h.a.startCapture()
		release <- outcome{err: errCaptureCanceled}
		c.waitCaptureOver()
		if c.h.shown != 1 || !c.h.visible {
			t.Fatalf("shown=%d visible=%v, want the panel back", c.h.shown, c.h.visible)
		}
		if v, _, _ := c.host.snapshot(); v {
			t.Fatal("island must stay hidden while the panel is open")
		}
	})

	t.Run("capture error and empty image show the panel", func(t *testing.T) {
		for name, o := range map[string]outcome{
			"error": {err: errors.New("boom")},
			"empty": {},
		} {
			t.Run(name, func(t *testing.T) {
				c := newCaptureIslandRig(t)
				c.startBackgroundRun()
				release := make(chan outcome, 1)
				c.h.desk.capFn = blockUntil(release)
				c.h.a.startCapture()
				release <- o
				c.waitCaptureOver()
				if c.h.shown != 1 || c.h.a.panel.err.Peek() == "" {
					t.Fatalf("shown=%d err=%q, want panel + error", c.h.shown, c.h.a.panel.err.Peek())
				}
			})
		}
	})

	t.Run("success runs the OCR flow", func(t *testing.T) {
		c := newCaptureIslandRig(t)
		c.h.desk.ocr = "Local-first tools"
		release := make(chan outcome, 1)
		c.h.desk.capFn = blockUntil(release)
		c.h.a.startCapture()
		release <- outcome{img: []byte("png")}
		c.waitCaptureOver()
		c.h.settle(func() bool { return c.h.a.panel.input.Peek() != "" && !c.h.a.panel.busy.Peek() })
		if c.h.shown == 0 {
			t.Fatal("panel must show the capture result")
		}
	})

	t.Run("overlapping captures: the superseded one touches nothing", func(t *testing.T) {
		c := newCaptureIslandRig(t)
		c.h.desk.ocr = "Local-first tools"
		c.h.visible = true // capture 1 starts from the open panel and sleeps 140ms
		var calls atomic.Int64
		release := make(chan outcome, 1)
		inner := blockUntil(release)
		c.h.desk.capFn = func(ctx context.Context) ([]byte, error) {
			calls.Add(1)
			return inner(ctx)
		}
		c.h.a.startCapture() // capture 1
		hudHiddenBefore := c.h.hudHidden
		c.h.a.startCapture() // capture 2 supersedes it before the 140ms are over
		deadline := time.Now().Add(400 * time.Millisecond)
		for time.Now().Before(deadline) {
			c.h.tt.Frame()
			sleepBrief()
		}
		if n := calls.Load(); n != 1 {
			t.Fatalf("captureRegion called %d times, want only capture 2's call", n)
		}
		c.h.mu.Lock()
		hudHidden := c.h.hudHidden
		c.h.mu.Unlock()
		if c.h.shown != 0 || c.h.a.panel.err.Peek() != "" || hudHidden != hudHiddenBefore {
			t.Fatalf("superseded capture touched the UI: shown=%d err=%q hudHidden=%d->%d", c.h.shown, c.h.a.panel.err.Peek(), hudHiddenBefore, hudHidden)
		}
		if !c.di.captureActive {
			t.Fatal("capture 2 is still running; the island must stay hidden")
		}
		release <- outcome{img: []byte("png")}
		c.waitCaptureOver()
		c.h.settle(func() bool { return c.h.a.panel.input.Peek() != "" && !c.h.a.panel.busy.Peek() })
		if c.h.a.panel.err.Peek() != "" {
			t.Fatalf("capture 2 failed: %q", c.h.a.panel.err.Peek())
		}
	})
}

func TestDynamicIslandDirectTouchTapAndHoverGuard(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	di := newDynamicIsland(h.a)
	di.supported = true
	di.panelVisible = false
	di.geom = notchGeometry{HasNotch: false, MenuBarHeight: 30}
	now := time.Unix(1_700_000_000, 0)
	di.nowFn = func() time.Time { return now }

	// 1. Recent direct touch must not trigger synthetic hover expand or countdown pause.
	directTouch := true
	di.directTouchFn = func() bool { return directTouch }
	di.onRunStart(islandRunInfo{Gen: 1, Kind: islandRunText, WingTag: "译中", FloatingTitle: "正在翻译…", Title: "翻译 · 简体中文"})
	di.setHovered(true)
	if di.hovered || di.layout.Expanded {
		t.Fatalf("direct touch must not hover-expand compact island: hovered=%v expanded=%v", di.hovered, di.layout.Expanded)
	}

	// Mouse hover (directTouch=false) expands, and external touch collapses it back.
	directTouch = false
	di.setHovered(true)
	if !di.hovered || !di.layout.Expanded {
		t.Fatalf("mouse hover should expand compact island: hovered=%v expanded=%v", di.hovered, di.layout.Expanded)
	}
	di.onExternalTouch()
	if di.hovered || di.layout.Expanded {
		t.Fatalf("onExternalTouch should collapse hovered island: hovered=%v expanded=%v", di.hovered, di.layout.Expanded)
	}

	// 2. Tapping compact running pill calls openPanel.
	directTouch = true
	showCalls := 0
	h.a.show = func() { showCalls++ }
	ttCompact := ui.NewTester(di.view, float32(di.layout.WinBounds.Width), float32(di.layout.WinBounds.Height))
	t.Cleanup(func() { ttCompact.SetLocale("") })
	ttCompact.SetLocale("")
	ttCompact.SetLocale("zh-Hans")
	ttCompact.Frame()
	if err := ttCompact.Click("正在翻译…"); err != nil {
		t.Fatalf("failed to click compact running pill: %v; texts=%q", err, ttCompact.Texts())
	}
	if showCalls != 1 {
		t.Fatalf("showCalls = %d after tapping compact pill, want 1", showCalls)
	}
	if u := ttCompact.Untracked(); len(u) > 0 {
		t.Errorf("compact untracked: %v", u)
	}
	if se := ttCompact.StaticEffects(); len(se) > 0 {
		t.Errorf("compact static effects: %v", se)
	}

	// 3. Expanded Done card: direct touch does not pause countdown; Copy & Close
	// buttons handle clicks exclusively, while tapping preview text opens panel.
	di.onRunStart(islandRunInfo{Gen: 2, Kind: islandRunText, WingTag: "译中", FloatingTitle: "正在翻译…", Title: "翻译 · 简体中文"})
	di.onRunDone(2, "你好世界", time.Second)
	di.setHovered(true)
	if di.pausedSig.Peek() {
		t.Fatal("direct touch must not freeze Done card countdown via hover")
	}

	ttDone := ui.NewTester(di.view, float32(di.layout.WinBounds.Width), float32(di.layout.WinBounds.Height))
	t.Cleanup(func() { ttDone.SetLocale("") })
	ttDone.SetLocale("")
	ttDone.SetLocale("zh-Hans")
	ttDone.Frame()

	showCalls = 0
	if err := ttDone.Click("一键复制"); err != nil {
		t.Fatalf("failed to click copy button: %v; texts=%q", err, ttDone.Texts())
	}
	if got := h.clip.ReadText(); got != "你好世界" {
		t.Fatalf("clipboard = %q, want %q", got, "你好世界")
	}
	if showCalls != 0 {
		t.Fatalf("clicking copy button must not open panel; showCalls=%d", showCalls)
	}

	if err := ttDone.Click("你好世界"); err != nil {
		t.Fatalf("failed to click Done preview text: %v; texts=%q", err, ttDone.Texts())
	}
	if showCalls != 1 {
		t.Fatalf("tapping Done preview text should open panel; showCalls=%d", showCalls)
	}

	// Re-show Done card and verify × dismisses without opening panel.
	di.onRunStart(islandRunInfo{Gen: 3, Kind: islandRunText, WingTag: "译中", FloatingTitle: "正在翻译…", Title: "翻译 · 简体中文"})
	di.onRunDone(3, "第二段译文", time.Second)
	ttDone.Frame()
	showCalls = 0
	if err := ttDone.Click("×"); err != nil {
		t.Fatalf("failed to click close button: %v; texts=%q", err, ttDone.Texts())
	}
	if showCalls != 0 || di.phase != islandHidden {
		t.Fatalf("close button should dismiss without opening panel: showCalls=%d phase=%v", showCalls, di.phase)
	}
	if u := ttDone.Untracked(); len(u) > 0 {
		t.Errorf("done untracked: %v", u)
	}
	if se := ttDone.StaticEffects(); len(se) > 0 {
		t.Errorf("done static effects: %v", se)
	}
}

func TestDynamicIslandUpdateNotificationCard(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	curTime := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	di := newDynamicIsland(h.a)
	di.supported = true
	di.nowFn = func() time.Time { return curTime }
	di.directTouchFn = func() bool { return false }
	di.mode = core.DynamicIslandModeFloating
	h.a.island = di

	opened := 0
	h.a.openUpdater = func() { opened++ }
	avail := "0.3.6"
	h.a.availableUpdate = func() string { return avail }

	// 1. Dynamic Island Off returns false so updater falls back to Update Window.
	di.mode = core.DynamicIslandModeOff
	if di.onUpdateAvailable("0.3.6", "Native AI updater") {
		t.Fatal("expected onUpdateAvailable=false when Dynamic Island is Off")
	}

	// 2. Dynamic Island Floating shows the 6-second hover-pausable update card.
	di.mode = core.DynamicIslandModeFloating
	if !di.onUpdateAvailable("0.3.6", "Native AI-powered update window with changelog translation.") {
		t.Fatal("expected onUpdateAvailable=true when Dynamic Island is enabled")
	}
	if di.phase != islandUpdate || !di.windowVisible || !di.layout.Expanded {
		t.Fatalf("state after onUpdateAvailable: phase=%v visible=%v expanded=%v", di.phase, di.windowVisible, di.layout.Expanded)
	}
	if di.countdownRemain != islandUpdateDuration {
		t.Fatalf("countdownRemain = %v, want %v", di.countdownRemain, islandUpdateDuration)
	}

	// Hover pauses the 6s countdown.
	curTime = curTime.Add(2 * time.Second)
	di.setHovered(true)
	if !di.pausedSig.Peek() || di.countdownRemain != 4*time.Second {
		t.Fatalf("hover pause: paused=%v remain=%v, want true / 4s", di.pausedSig.Peek(), di.countdownRemain)
	}
	di.setHovered(false)
	if di.pausedSig.Peek() {
		t.Fatal("hover leave should resume countdown")
	}

	// Render view and verify clicking [View Update] clears the card and opens updater.
	tt := ui.NewTester(di.view, float32(di.layout.WinBounds.Width), float32(di.layout.WinBounds.Height))
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if !tt.HasText("发现新版本 v0.3.6") || !tt.HasText("查看更新") {
		t.Fatalf("update card texts missing: %q", tt.Texts())
	}
	if err := tt.Click("查看更新"); err != nil {
		t.Fatalf("click View Update: %v", err)
	}
	if opened != 1 || di.phase != islandHidden {
		t.Fatalf("after clicking View Update: opened=%d phase=%v", opened, di.phase)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("update card untracked: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("update card static effects: %v", se)
	}

	// 3. Queueing behind an active running task: does not interrupt running, shows once idle.
	di.onRunStart(islandRunInfo{Gen: 10, Kind: islandRunText, WingTag: "译中", FloatingTitle: "正在翻译…", Title: "翻译"})
	if !di.onUpdateAvailable("0.3.6", "Queued update summary") {
		t.Fatal("expected queued onUpdateAvailable=true during active run")
	}
	if di.phase != islandRunning {
		t.Fatalf("active run should not be interrupted; phase=%v", di.phase)
	}
	di.onRunStopped(10)
	if di.phase != islandUpdate || di.updateVersion != "0.3.6" {
		t.Fatalf("expected queued update card after run stops; phase=%v ver=%q", di.phase, di.updateVersion)
	}
	di.dismissUpdateForVersion("0.3.6")
	if di.phase != islandHidden {
		t.Fatalf("dismissUpdateForVersion should hide update card; phase=%v", di.phase)
	}

	// 4. Hover-paused islandUpdate card must NOT wedge when Main Panel opens (HIGH-3).
	if !di.onUpdateAvailable("0.3.6", "Hover pause check") {
		t.Fatal("expected onUpdateAvailable=true")
	}
	di.setHovered(true)
	if !di.pausedSig.Peek() {
		t.Fatal("expected paused on hover")
	}
	di.setPanelVisible(true)
	di.setHovered(false)
	if di.pausedSig.Peek() {
		t.Fatal("islandUpdate remained wedged paused after setPanelVisible(true) + hover leave")
	}
	di.setPanelVisible(false)
	di.dismissUpdateForVersion("0.3.6")

	// 5. Queueing behind active islandSpeaking TTS pill; flushes when speech stops (MEDIUM-1).
	di.startSpeaking(1, "Reading", "System", "hello", ttsPhasePlaying)
	if di.phase != islandSpeaking {
		t.Fatalf("expected islandSpeaking, got %v", di.phase)
	}
	if !di.onUpdateAvailable("0.3.6", "Queued behind TTS") {
		t.Fatal("expected queued update during speech")
	}
	if di.phase != islandSpeaking {
		t.Fatalf("update card interrupted active speech: phase=%v", di.phase)
	}
	di.stopSpeaking()
	if di.phase != islandUpdate || di.updateVersion != "0.3.6" {
		t.Fatalf("expected queued update card after stopSpeaking; phase=%v ver=%q", di.phase, di.updateVersion)
	}
}
