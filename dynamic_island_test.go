package main

import (
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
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
