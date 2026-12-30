package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

type islandPhase int

const (
	islandHidden islandPhase = iota
	islandRunning
	islandDone
	islandError
	islandSpeaking
	islandUpdate
)

func isTransientIslandPhase(p islandPhase) bool {
	return p == islandDone || p == islandError || p == islandUpdate
}

type islandRunKind int

const (
	islandRunText islandRunKind = iota
	islandRunOCR
	islandRunPipeline
	islandRunParallel
)

const (
	islandDoneDuration     = 4000 * time.Millisecond
	islandErrorDuration    = 5000 * time.Millisecond
	islandUpdateDuration   = 6000 * time.Millisecond
	islandHoverLeaveDelay  = 160 * time.Millisecond
	islandDeltaThrottle    = 80 * time.Millisecond
	islandConflictPollFreq = 350 * time.Millisecond
	islandCopiedFlashDur   = 1600 * time.Millisecond
	islandYieldGap         = 8
)

var (
	islandBlack       = s.RGB(0, 0, 0)
	islandInk         = s.Hex("#F6EDE2")
	islandInkMuted    = s.Hex("#AD988D")
	islandRimColor    = s.RGBA(255, 255, 255, 0.14)
	islandEmerald     = s.Hex("#34D399")
	islandEmeraldSoft = s.RGBA(52, 211, 153, 0.18)
	islandCoralRed    = s.Hex("#F87171")
	islandCoralSoft   = s.RGBA(248, 113, 113, 0.20)
	islandCoralText   = s.Hex("#FCA5A5")
	islandTagGold     = s.Hex("#F8B882")

	islandPrimaryBtn = s.Of(
		s.Padding(4, 11),
		s.Radius(999),
		s.FontSize(11),
		s.FontWeight(s.Bold),
		s.MinHeight(0),
		s.NoShrink(true),
		s.Background(s.Palette.Accent),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.AccentText),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.AccentHover)),
		s.Pressed(s.Background(s.Palette.AccentPressed)),
	)
	islandCopiedBtn = s.Of(
		islandPrimaryBtn,
		s.Background(s.RGB(34, 150, 84)),
		s.TextColor(s.RGB(255, 255, 255)),
		s.Hover(s.Background(s.RGB(28, 130, 72))),
	)
	islandGhostBtn = s.Of(
		s.Padding(4, 11),
		s.Radius(999),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.MinHeight(0),
		s.NoShrink(true),
		s.Background(s.RGBA(255, 255, 255, 0.11)),
		s.BorderColor(s.Transparent),
		s.TextColor(islandInk),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.20))),
	)
	islandDangerBtn = s.Of(
		s.Padding(4, 11),
		s.Radius(999),
		s.FontSize(11),
		s.FontWeight(s.Bold),
		s.MinHeight(0),
		s.NoShrink(true),
		s.Background(s.RGBA(248, 113, 113, 0.18)),
		s.BorderColor(s.Transparent),
		s.TextColor(islandCoralText),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.RGBA(248, 113, 113, 0.28))),
	)
	islandCloseBtn = s.Of(
		s.Width(20),
		s.Height(20),
		s.Padding(0),
		s.Radius(999),
		s.FontSize(12),
		s.MinHeight(0),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.RGBA(255, 255, 255, 0.08)),
		s.BorderColor(s.Transparent),
		s.TextColor(s.RGBA(246, 237, 226, 0.72)),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.18)), s.TextColor(s.RGB(255, 255, 255))),
	)
)

// islandRunInfo describes a panel flow run surfaced in the Dynamic Island.
type islandRunInfo struct {
	Gen           int
	Kind          islandRunKind
	WingTag       string
	FloatingTitle string
	Title         string
	Snippet       string
	Steps         []stepView
	Branches      []stepView
}

// islandLayout describes the resolved geometry of the Dynamic Island window and
// its inner pure-black pill silhouette in logical DIPs.
type islandLayout struct {
	Floating      bool
	Expanded      bool
	WinBounds     mygo.Rectangle
	PillX, PillY  int
	PillW, PillH  int
	NotchW        int
	ChinH         int // black strip below the camera notch (notch-fusion compact)
	TopSafeInset  int // camera-notch height kept clear above expanded content
	EarR          float32
	Radius        float32
	ConflictOwner string
}

const islandNotchChin = 7

// islandPillGeo is the animated geometry of the black pill in window-local DIPs.
type islandPillGeo struct {
	X, Y, W, H float32
	Radius     float32
	EarR       float32
	Alpha      float32
}

// islandMorphAnim describes a spring morph between two pill geometries.
type islandMorphAnim struct {
	Gen    uint64
	From   islandPillGeo
	To     islandPillGeo
	Spring ui.SpringOptions
	Settle time.Duration
}

var (
	islandSpringExpand   = ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.14, Precision: 0.002}
	islandSpringCollapse = ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.04, Precision: 0.002}
	islandSpringRetract  = ui.SpringOptions{Duration: 210 * time.Millisecond, Bounce: 0, Precision: 0.004}
)

func islandSettleOf(sp ui.SpringOptions, capDur time.Duration) time.Duration {
	return min(sp.SettleTime(), capDur)
}

// evalIslandMorph returns the pill geometry elapsed after the morph started,
// and whether it is still moving. Under reduceMotion it jumps to the target.
func evalIslandMorph(a islandMorphAnim, elapsed time.Duration, reduceMotion bool) (islandPillGeo, bool) {
	if reduceMotion || a.Settle <= 0 || elapsed >= a.Settle {
		return a.To, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	p := float32(a.Spring.Progress(elapsed))
	pc := min(max(p, 0), 1)
	lerp := func(x, y, t float32) float32 { return x + (y-x)*t }
	return islandPillGeo{
		X:      lerp(a.From.X, a.To.X, p),
		Y:      lerp(a.From.Y, a.To.Y, p),
		W:      max(16, lerp(a.From.W, a.To.W, p)),
		H:      max(16, lerp(a.From.H, a.To.H, p)),
		Radius: max(0, lerp(a.From.Radius, a.To.Radius, pc)),
		EarR:   max(0, lerp(a.From.EarR, a.To.EarR, pc)),
		Alpha:  min(max(lerp(a.From.Alpha, a.To.Alpha, pc), 0), 1),
	}, true
}

func islandGlobalPill(l islandLayout) islandPillGeo {
	return islandPillGeo{
		X: float32(l.WinBounds.X + l.PillX), Y: float32(l.WinBounds.Y + l.PillY),
		W: float32(l.PillW), H: float32(l.PillH),
		Radius: l.Radius, EarR: l.EarR, Alpha: 1,
	}
}

func (g islandPillGeo) shifted(dx, dy float32) islandPillGeo {
	g.X += dx
	g.Y += dy
	return g
}

func staticIslandMorph(gen uint64, g islandPillGeo) islandMorphAnim {
	return islandMorphAnim{Gen: gen, From: g, To: g}
}

type islandCountdownPaint struct {
	Active   bool
	Paused   bool
	IsError  bool
	IsUpdate bool
	Start    time.Time
	Total    time.Duration
	Remain   time.Duration
}

// computeIslandLayout resolves the exact window bounds and inner pill geometry
// for a given display, hardware notch, conflict state, mode, and expansion.
func computeIslandLayout(display mygo.Display, geom notchGeometry, conflict notchConflict, mode string, phase islandPhase, expanded bool, parallel bool) islandLayout {
	mode = core.NormalizeDynamicIslandMode(mode)
	floating := mode == core.DynamicIslandModeFloating ||
		!geom.HasNotch ||
		(mode == core.DynamicIslandModeAuto && conflict.Occupied)

	var pillW, pillH, notchW, chinH, topSafe int
	var radius, earR float32

	if !expanded {
		if !floating {
			notchW = max(geom.NotchWidth, 180)
			pillW = max(344, notchW+156)
			chinH = islandNotchChin
			pillH = max(34, geom.NotchHeight) + chinH
			radius = 16
			earR = 12
		} else {
			pillW = 224
			pillH = 36
			radius = 18
			earR = 0
		}
	} else {
		switch {
		case phase == islandDone || phase == islandUpdate:
			pillW, pillH = 404, 142
		case phase == islandError:
			pillW, pillH = 396, 128
		case phase == islandRunning && parallel:
			pillW, pillH = 416, 154
		default:
			pillW, pillH = 396, 136
		}
		radius = 24
		if !floating {
			topSafe = max(34, geom.NotchHeight)
			notchW = max(geom.NotchWidth, 180)
			minW := notchW + 214
			switch {
			case phase == islandDone || phase == islandUpdate:
				pillW, pillH = max(404, minW), topSafe+104
			case phase == islandError:
				pillW, pillH = max(404, minW), topSafe+92
			case phase == islandRunning && parallel:
				pillW, pillH = max(420, minW), topSafe+120
			default:
				pillW, pillH = max(404, minW), topSafe+104
			}
			earR = 12
		}
	}

	centerX := display.Bounds.X + display.Bounds.Width/2
	if geom.HasNotch && (!floating || conflict.Occupied) && geom.NotchWidth > 0 {
		centerX = geom.NotchX + geom.NotchWidth/2
	}

	// Every state of one display/conflict situation shares one fixed window
	// envelope (sized for the largest card): the pill morphs inside it and the
	// window itself is never resized, which would repaint it with a flash.
	var padX, padTop, padBottom int
	var winW, winH, winX, winY int
	if !floating {
		padX, padTop, padBottom = 18, 0, 18
		envW := max(420, max(geom.NotchWidth, 180)+214)
		envH := max(34, geom.NotchHeight) + 120
		winW = envW + padX*2
		winH = envH + padBottom
		winX = centerX - winW/2
		winY = display.Bounds.Y
	} else {
		padX, padTop, padBottom = 16, 10, 18
		var targetTop int
		switch {
		case mode == core.DynamicIslandModeAuto && conflict.Occupied && conflict.BottomY > display.Bounds.Y:
			targetTop = conflict.BottomY + islandYieldGap
		case geom.HasNotch:
			targetTop = display.Bounds.Y + max(geom.NotchHeight, 34) + islandYieldGap
		case geom.MenuBarHeight > 0:
			targetTop = display.Bounds.Y + geom.MenuBarHeight + islandYieldGap
		default:
			targetTop = display.Bounds.Y + 12
		}
		winW = 416 + padX*2
		winH = 154 + padTop + padBottom
		winX = centerX - winW/2
		winY = targetTop - padTop
	}

	if display.Bounds.Width > 0 && winW <= display.Bounds.Width {
		minX := display.Bounds.X
		maxX := display.Bounds.X + display.Bounds.Width - winW
		if winX < minX {
			winX = minX
		} else if winX > maxX {
			winX = maxX
		}
	}

	owner := ""
	if mode == core.DynamicIslandModeAuto && conflict.Occupied {
		owner = conflict.Owner
	}

	return islandLayout{
		Floating:      floating,
		Expanded:      expanded,
		WinBounds:     mygo.Rectangle{X: winX, Y: winY, Width: winW, Height: winH},
		PillX:         (winW - pillW) / 2,
		PillY:         padTop,
		PillW:         pillW,
		PillH:         pillH,
		NotchW:        notchW,
		ChinH:         chinH,
		TopSafeInset:  topSafe,
		EarR:          earR,
		Radius:        radius,
		ConflictOwner: owner,
	}
}

func islandStepsEqual(a, b []stepView) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].id != b[i].id || a[i].name != b[i].name || a[i].block != b[i].block || a[i].status != b[i].status ||
			a[i].text != b[i].text || a[i].errText != b[i].errText {
			return false
		}
	}
	return true
}

func islandCollapseSnippet(raw string, maxRunes int) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if s == "" || maxRunes <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}

// islandWindowHost is the slice of the native island window the controller
// drives. It exists so tests can observe the window lifecycle (Hide,
// SetInputRegion) without a real OS window.
type islandWindowHost interface {
	IsVisible() bool
	IsDestroyed() bool
	ShowInactive()
	Hide()
	Destroy()
	SetInputRegion(rects []mygo.Rectangle)
	Configure(bounds mygo.Rectangle)
	Raise()
}

type mygoIslandWindow struct{ win *mygo.Window }

func (w mygoIslandWindow) IsVisible() bool                   { return w.win.IsVisible() }
func (w mygoIslandWindow) IsDestroyed() bool                 { return w.win.IsDestroyed() }
func (w mygoIslandWindow) ShowInactive()                     { w.win.ShowInactive() }
func (w mygoIslandWindow) Hide()                             { w.win.Hide() }
func (w mygoIslandWindow) Destroy()                          { w.win.Destroy() }
func (w mygoIslandWindow) SetInputRegion(r []mygo.Rectangle) {
	setDynamicIslandInputRegion(w.win, r)
}
func (w mygoIslandWindow) Configure(bounds mygo.Rectangle) {
	configureDynamicIslandWindow(w.win, bounds)
}
func (w mygoIslandWindow) Raise() { raiseDynamicIslandWindow(w.win) }

// dynamicIsland manages the macOS top-of-screen native notch-fusion / floating
// Dynamic Island window that tracks background panel runs and completion cards.
type dynamicIsland struct {
	a         *app
	win       *mygo.Window
	host      islandWindowHost
	supported bool

	// winAtomic mirrors win for background goroutines (timer callbacks, the
	// conflict poller); closed turns every late callback into a no-op.
	winAtomic atomic.Pointer[mygo.Window]
	closed    atomic.Bool

	// Test seams (default to real OS implementations on darwin).
	nowFn              func() time.Time
	queryGeometryFn    func(mygo.Display) notchGeometry
	queryTopWinsFn     func() []topWindowInfo
	cursorPointFn      func() mygo.Point
	directTouchFn      func() bool
	displayForRunFn    func() mygo.Display
	uiDispatchFn       func(func())
	hoverLeaveDelay    time.Duration
	copiedFlashDur     time.Duration
	retractSettleDelay func(islandMorphAnim) time.Duration
	conflictPollFreq   time.Duration

	hoverGen uint64
	copyGen  uint64

	// Controller state (mutated on the main/UI thread).
	mode          string
	alwaysShow    bool
	panelVisible  bool
	phase         islandPhase
	kind          islandRunKind
	hovered       bool
	runGen             int
	speakGen           uint64
	speakingActive     bool
	speakPhase         string
	speakTitle         string
	speakVoice         string
	speakText          string
	speakStartedAt     time.Time
	suppressDoneForGen int
	runTitle           string
	finalText          string
	updateVersion      string
	pendingUpdateVer   string
	pendingUpdateSub   string
	startedAt          time.Time
	lastDeltaAt   time.Time
	geom          notchGeometry
	conflict      notchConflict
	layout        islandLayout
	windowVisible bool
	captureActive bool
	epoch         time.Time

	// Spring morph state (see transitionTo / retract).
	activeWin     mygo.Rectangle
	currentAnim   islandMorphAnim
	animStartWall time.Time
	animGen       uint64
	settleTimer   *time.Timer
	retracting    bool
	lastTarget    islandLayout
	curDisp       mygo.Display

	// Timers & background conflict watcher.
	elapsedTimer    *time.Timer
	countdownTimer  *time.Timer
	countdownTick   *time.Timer
	countdownTotal  time.Duration
	countdownRemain time.Duration
	countdownStart  time.Time
	hoverLeaveTimer *time.Timer
	copiedTimer     *time.Timer
	pollMu          sync.Mutex
	pollCancel      context.CancelFunc
	pollDisp        mygo.Display
	pollGeom        notchGeometry

	// Reactive signals read by di.view().
	showingSig        *ui.Signal[bool]
	phaseSig          *ui.Signal[islandPhase]
	speakPhaseSig     *ui.Signal[string]
	kindSig           *ui.Signal[islandRunKind]
	layoutSig         *ui.Signal[islandLayout]
	animSig           *ui.Signal[islandMorphAnim]
	wingTagSig        *ui.Signal[string]
	floatingTitleSig  *ui.Signal[string]
	titleSig          *ui.Signal[string]
	runLabelSig       *ui.Signal[string]
	snippetSig        *ui.Signal[string]
	stepsSig          *ui.Signal[[]stepView]
	branchesSig       *ui.Signal[[]stepView]
	finalTextSig      *ui.Signal[string]
	updateVersionSig  *ui.Signal[string]
	errTextSig        *ui.Signal[string]
	elapsedSig        *ui.Signal[string]
	copiedSig         *ui.Signal[bool]
	pausedSig         *ui.Signal[bool]
	countdownHintSig  *ui.Signal[string]
	countdownPaintSig *ui.Signal[islandCountdownPaint]
}

// dynamicIslandSupportedForOS reports where the Dynamic Island is available.
func dynamicIslandSupportedForOS(goos string) bool {
	return goos == "darwin" || goos == "windows"
}

func newDynamicIsland(a *app) *dynamicIsland {
	cfg := a.config()
	now := time.Now()
	di := &dynamicIsland{
		a:               a,
		supported:       dynamicIslandSupportedForOS(runtime.GOOS),
		mode:            core.NormalizeDynamicIslandMode(cfg.DynamicIslandMode),
		alwaysShow:      cfg.DynamicIslandAlwaysShow,
		nowFn:           time.Now,
		queryGeometryFn: displayNotchGeometry,
		queryTopWinsFn:  listTopWindows,
		cursorPointFn: func() mygo.Point {
			// Without a native panel window the toolkit loop may not run; asking it
			// for the pointer would block forever.
			if a == nil || a.panelWin == nil {
				return mygo.Point{X: -1 << 20, Y: -1 << 20}
			}
			return mygo.Screen.CursorScreenPoint()
		},
		directTouchFn: isRecentDirectTouch,
		epoch:         now,

		showingSig:        ui.NewSignal(false),
		phaseSig:          ui.NewSignal(islandHidden),
		speakPhaseSig:     ui.NewSignal(""),
		kindSig:           ui.NewSignal(islandRunText),
		layoutSig:         ui.NewSignal(islandLayout{}),
		animSig:           ui.NewSignal(islandMorphAnim{}),
		wingTagSig:        ui.NewSignal(""),
		floatingTitleSig:  ui.NewSignal(""),
		titleSig:          ui.NewSignal(""),
		runLabelSig:       ui.NewSignal(""),
		snippetSig:        ui.NewSignal(""),
		stepsSig:          ui.NewSignalFunc[[]stepView](nil, islandStepsEqual),
		branchesSig:       ui.NewSignalFunc[[]stepView](nil, islandStepsEqual),
		finalTextSig:      ui.NewSignal(""),
		updateVersionSig:  ui.NewSignal(""),
		errTextSig:        ui.NewSignal(""),
		elapsedSig:        ui.NewSignal("0.0s"),
		copiedSig:         ui.NewSignal(false),
		pausedSig:         ui.NewSignal(false),
		countdownHintSig:  ui.NewSignal(""),
		countdownPaintSig: ui.NewSignal(islandCountdownPaint{}),
	}
	di.displayForRunFn = func() mygo.Display {
		if a != nil && a.lastPanelDisplay.Bounds.Width > 0 && a.lastPanelDisplay.Bounds.Height > 0 {
			return a.lastPanelDisplay
		}
		return mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	}
	return di
}

func (di *dynamicIsland) now() time.Time {
	if di.nowFn != nil {
		return di.nowFn()
	}
	return time.Now()
}

// hasTimerRuntime reports whether timers may be armed: either a UI dispatcher
// is injected (tests) or a native panel window exists.
func (di *dynamicIsland) hasTimerRuntime() bool {
	return di.uiDispatchFn != nil || (di.a != nil && di.a.panelWin != nil)
}

// onUI runs fn on the UI thread. It is called from timer and poller
// goroutines, so it only reads the atomic window pointers, and a late callback
// after shutdown is dropped instead of mutating UI state off the main thread.
func (di *dynamicIsland) onUI(fn func()) {
	if di.closed.Load() {
		return
	}
	if dispatch := di.uiDispatchFn; dispatch != nil {
		dispatch(func() {
			if !di.closed.Load() {
				fn()
			}
		})
		return
	}
	if w := di.winAtomic.Load(); w != nil && !w.IsDestroyed() {
		w.Update(func() {
			if !di.closed.Load() {
				fn()
			}
		})
		return
	}
	if di.a != nil {
		if pw := di.a.panelWinAtomic.Load(); pw != nil {
			if !pw.IsDestroyed() {
				pw.Update(func() {
					if !di.closed.Load() {
						fn()
					}
				})
			}
			// A native panel window existed; if it is gone, drop the late
			// callback rather than touching UI state from this goroutine.
			return
		}
	}
	fn()
}

func (di *dynamicIsland) shouldBeVisible() bool {
	if di.closed.Load() || !di.supported || di.mode == core.DynamicIslandModeOff || di.captureActive {
		return false
	}
	switch di.phase {
	case islandRunning, islandSpeaking:
		return !di.panelVisible || di.alwaysShow
	case islandDone, islandError:
		return !di.panelVisible
	case islandUpdate:
		return true
	default:
		return false
	}
}

func (di *dynamicIsland) shouldBeExpanded() bool {
	switch di.phase {
	case islandDone, islandError, islandUpdate:
		return true
	case islandRunning, islandSpeaking:
		return di.hovered
	default:
		return false
	}
}

func (di *dynamicIsland) syncConfig(mode string, alwaysShow bool) {
	di.mode = core.NormalizeDynamicIslandMode(mode)
	di.alwaysShow = alwaysShow
	if di.mode == core.DynamicIslandModeOff {
		di.hovered = false
		di.stopTimers()
	}
	di.reconcile()
}

func (di *dynamicIsland) setPanelVisible(visible bool) {
	if di.panelVisible == visible {
		return
	}
	di.panelVisible = visible
	if visible {
		if di.phase == islandDone || di.phase == islandError {
			di.clearOrResumeSpeaking()
			return
		}
		if !di.alwaysShow && di.phase != islandUpdate {
			di.stopHoverLeaveTimer()
			di.hovered = false
		}
	}
	di.reconcile()
}

// dismissTransient takes a Done/Error/Update card (or a card still retracting) off
// screen immediately, so a screenshot taken right afterwards never captures it.
func (di *dynamicIsland) dismissTransient() {
	if isTransientIslandPhase(di.phase) {
		di.stopTimers()
		di.stopConflictPoll()
		di.phase = islandHidden
		di.hovered = false
		di.phaseSig.Set(islandHidden)
		di.pausedSig.Set(false)
		di.countdownHintSig.Set("")
		di.countdownPaintSig.Set(islandCountdownPaint{})
		di.hideWindowImmediate()
		return
	}
	if di.retracting {
		di.hideWindowImmediate()
	}
}

// setCaptureActive suppresses the island while a screenshot capture is
// freezing or selecting on screen, hiding transient cards and a running pill
// immediately so nothing is baked into the screenshot.
func (di *dynamicIsland) setCaptureActive(active bool) {
	if di.closed.Load() {
		return
	}
	if active {
		if di.captureActive {
			return
		}
		di.captureActive = true
		di.dismissTransient()
		di.stopConflictPoll()
		di.stopHoverLeaveTimer()
		di.hovered = false
		di.hideWindowImmediate()
		return
	}
	if !di.captureActive {
		return
	}
	di.captureActive = false
	if di.phase == islandHidden && di.flushPendingUpdate() {
		return
	}
	if di.phase == islandHidden && di.speakingActive {
		di.enterSpeakingPhase()
		return
	}
	if isTransientIslandPhase(di.phase) && !di.hovered && di.countdownStart.IsZero() {
		di.resumeCountdown()
		if di.phase == islandHidden {
			return // the countdown had already run out
		}
	}
	di.reconcile()
}

func (di *dynamicIsland) onRunStart(info islandRunInfo) {
	if di.closed.Load() {
		return
	}
	di.stopTimers()
	di.runGen = info.Gen
	di.phase = islandRunning
	di.kind = info.Kind
	di.runTitle = info.Title
	di.runLabelSig.Set(info.Title)
	di.finalText = ""
	di.hovered = false
	di.startedAt = di.now()
	di.lastDeltaAt = time.Time{}

	di.phaseSig.Set(islandRunning)
	di.kindSig.Set(info.Kind)
	di.wingTagSig.Set(info.WingTag)
	di.floatingTitleSig.Set(info.FloatingTitle)
	di.titleSig.Set(info.Title)
	di.snippetSig.Set(islandCollapseSnippet(info.Snippet, 180))
	di.stepsSig.Set(append([]stepView(nil), info.Steps...))
	di.branchesSig.Set(append([]stepView(nil), info.Branches...))
	di.finalTextSig.Set("")
	di.errTextSig.Set("")
	di.elapsedSig.Set("0.0s")
	di.copiedSig.Set(false)
	di.pausedSig.Set(false)
	di.countdownHintSig.Set("")
	di.countdownPaintSig.Set(islandCountdownPaint{})
	di.syncRunningSpeakTag()

	di.scheduleElapsedTick()
	di.reconcile()
}

func (di *dynamicIsland) syncRunningSpeakTag() {
	if di.phase != islandRunning || !anySpeakStepRunning(di.stepsSig.Peek()) {
		return
	}
	if di.speakPhase == ttsPhaseSynthesizing {
		di.wingTagSig.Set(locales.IslandSynthesizingTag())
		di.floatingTitleSig.Set(locales.IslandSynthesizingTitle())
		return
	}
	di.wingTagSig.Set(locales.IslandSpeakingTag())
	di.floatingTitleSig.Set(locales.IslandSpeakingTitle())
}

func (di *dynamicIsland) enterSpeakingPhase() {
	di.stopTimers()
	di.phase = islandSpeaking
	di.hovered = false
	if !di.speakStartedAt.IsZero() {
		di.startedAt = di.speakStartedAt
	} else {
		di.startedAt = di.now()
	}
	di.phaseSig.Set(islandSpeaking)
	di.speakPhaseSig.Set(di.speakPhase)
	if di.speakPhase == ttsPhaseSynthesizing {
		di.wingTagSig.Set(locales.IslandSynthesizingTag())
		di.floatingTitleSig.Set(locales.IslandSynthesizingTitle())
		di.titleSig.Set(locales.IslandSynthesizingTitle())
	} else {
		di.wingTagSig.Set(locales.IslandSpeakingTag())
		di.floatingTitleSig.Set(locales.IslandSpeakingTag())
		title := strings.TrimSpace(di.speakTitle)
		if title == "" {
			title = locales.IslandSpeakingTitle()
		}
		di.titleSig.Set(title)
	}
	di.runLabelSig.Set(di.speakVoice)
	di.snippetSig.Set(islandCollapseSnippet(di.speakText, 180))
	elapsed := max(0, di.now().Sub(di.startedAt))
	di.elapsedSig.Set(fmt.Sprintf("%.1fs", elapsed.Seconds()))
	di.pausedSig.Set(false)
	di.countdownHintSig.Set("")
	di.countdownPaintSig.Set(islandCountdownPaint{})
	di.scheduleElapsedTick()
	di.reconcile()
}

func (di *dynamicIsland) clearOrResumeSpeaking() {
	if !di.closed.Load() && di.flushPendingUpdate() {
		return
	}
	if !di.closed.Load() && di.speakingActive {
		di.stopConflictPoll()
		di.enterSpeakingPhase()
		return
	}
	di.clearToHidden()
}

// onUpdateAvailable presents a calm, 6-second hover-pausable Dynamic Island
// update card when a background check discovers a newer version. It returns
// false when the Dynamic Island is off or unsupported on this OS so the caller
// can fall back to opening the Update Window directly.
func (di *dynamicIsland) onUpdateAvailable(version, summary string) bool {
	if di.closed.Load() || !di.supported || di.mode == core.DynamicIslandModeOff {
		return false
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return false
	}
	// Never interrupt an active translation/OCR run, active speech readout,
	// active screenshot capture, or a freshly completed result card: queue
	// until idle.
	if di.captureActive || di.phase == islandRunning || di.phase == islandSpeaking || di.phase == islandDone || di.phase == islandError {
		di.pendingUpdateVer = version
		di.pendingUpdateSub = summary
		return true
	}
	di.enterUpdatePhase(version, summary)
	return true
}

func (di *dynamicIsland) flushPendingUpdate() bool {
	ver := di.pendingUpdateVer
	sub := di.pendingUpdateSub
	if ver == "" {
		return false
	}
	di.pendingUpdateVer = ""
	di.pendingUpdateSub = ""
	if !di.supported || di.mode == core.DynamicIslandModeOff || di.captureActive {
		return false
	}
	if di.a != nil && di.a.availableUpdate != nil && di.a.availableUpdate() != ver {
		return false
	}
	di.enterUpdatePhase(ver, sub)
	return true
}

func (di *dynamicIsland) enterUpdatePhase(version, summary string) {
	di.stopTimers()
	di.runGen++
	di.phase = islandUpdate
	di.hovered = false
	di.updateVersion = version
	di.phaseSig.Set(islandUpdate)
	di.updateVersionSig.Set(version)
	di.wingTagSig.Set(locales.IslandUpdateWingTag())
	di.titleSig.Set(locales.IslandUpdateTitle(version))
	sub := islandCollapseSnippet(summary, 160)
	if sub == "" {
		sub = locales.IslandUpdateFallbackSub()
	}
	di.finalTextSig.Set(sub)
	di.startCountdown(islandUpdateDuration, false)
	di.reconcile()
}

// dismissUpdateForVersion clears any active or queued update card for version
// (or any version when version is empty), e.g. once the Update Window opens.
func (di *dynamicIsland) dismissUpdateForVersion(version string) {
	if di.closed.Load() {
		return
	}
	if version == "" || di.pendingUpdateVer == version {
		di.pendingUpdateVer = ""
		di.pendingUpdateSub = ""
	}
	if di.phase == islandUpdate && (version == "" || di.updateVersion == version) {
		di.clearOrResumeSpeaking()
	}
}

func (di *dynamicIsland) openUpdate() {
	di.pendingUpdateVer = ""
	di.pendingUpdateSub = ""
	di.clearOrResumeSpeaking()
	if di.a != nil && di.a.openUpdater != nil {
		di.a.openUpdater()
	}
}

func (di *dynamicIsland) startSpeaking(gen uint64, title, voiceLabel, text, phase string) {
	if di.closed.Load() {
		return
	}
	if phase == "" {
		phase = ttsPhasePlaying
	}
	di.speakingActive = true
	di.speakGen = gen
	di.speakPhase = phase
	di.speakTitle = strings.TrimSpace(title)
	di.speakVoice = strings.TrimSpace(voiceLabel)
	di.speakText = text
	di.speakStartedAt = di.now()
	di.speakPhaseSig.Set(phase)

	if di.phase == islandRunning {
		di.syncRunningSpeakTag()
		di.reconcile()
		return
	}
	// Visible Done/Error/Update card takes priority while counting down; once it
	// clears, clearOrResumeSpeaking hands back to islandSpeaking automatically.
	if isTransientIslandPhase(di.phase) {
		return
	}
	di.enterSpeakingPhase()
}

func (di *dynamicIsland) updateSpeakingPhase(gen uint64, phase string) {
	if di.closed.Load() || !di.speakingActive || (gen != 0 && di.speakGen != gen) {
		return
	}
	di.speakPhase = phase
	di.speakPhaseSig.Set(phase)
	switch di.phase {
	case islandSpeaking:
		if phase == ttsPhaseSynthesizing {
			di.wingTagSig.Set(locales.IslandSynthesizingTag())
			di.floatingTitleSig.Set(locales.IslandSynthesizingTitle())
			di.titleSig.Set(locales.IslandSynthesizingTitle())
		} else {
			di.wingTagSig.Set(locales.IslandSpeakingTag())
			di.floatingTitleSig.Set(locales.IslandSpeakingTag())
			title := strings.TrimSpace(di.speakTitle)
			if title == "" {
				title = locales.IslandSpeakingTitle()
			}
			di.titleSig.Set(title)
		}
	case islandRunning:
		di.syncRunningSpeakTag()
	}
}

func (di *dynamicIsland) finishSpeaking(gen uint64) {
	if di.closed.Load() || (gen != 0 && di.speakGen != gen) {
		return
	}
	di.stopSpeaking()
}

func (di *dynamicIsland) stopSpeaking() {
	di.speakingActive = false
	di.speakPhase = ""
	di.speakPhaseSig.Set("")
	if di.closed.Load() || di.phase != islandSpeaking {
		return
	}
	di.clearOrResumeSpeaking()
}

func (di *dynamicIsland) onRunProgress(info islandRunInfo) {
	if info.Gen != di.runGen || di.phase != islandRunning {
		return
	}
	prevParallel := di.kind == islandRunParallel
	di.kind = info.Kind
	di.kindSig.Set(info.Kind)
	if info.WingTag != "" {
		di.wingTagSig.Set(info.WingTag)
	}
	if info.FloatingTitle != "" {
		di.floatingTitleSig.Set(info.FloatingTitle)
	}
	if info.Title != "" {
		di.runTitle = info.Title
		di.runLabelSig.Set(info.Title)
		di.titleSig.Set(info.Title)
	}
	if info.Snippet != "" {
		di.snippetSig.Set(islandCollapseSnippet(info.Snippet, 180))
	}
	di.stepsSig.Set(append([]stepView(nil), info.Steps...))
	di.branchesSig.Set(append([]stepView(nil), info.Branches...))
	di.syncRunningSpeakTag()
	if prevParallel != (info.Kind == islandRunParallel) && di.windowVisible && di.hovered {
		di.reconcile()
	}
}

func (di *dynamicIsland) onRunDelta(gen int, rawText string, branches []stepView) {
	if gen != di.runGen || di.phase != islandRunning {
		return
	}
	now := di.now()
	if !di.lastDeltaAt.IsZero() && now.Sub(di.lastDeltaAt) < islandDeltaThrottle {
		return
	}
	di.lastDeltaAt = now
	if rawText != "" {
		di.snippetSig.Set(islandCollapseSnippet(rawText, 180))
	}
	if len(branches) > 0 {
		di.branchesSig.Set(append([]stepView(nil), branches...))
	}
}

func (di *dynamicIsland) onRunStopped(gen int) {
	if gen != di.runGen {
		return
	}
	di.clearOrResumeSpeaking()
}

func (di *dynamicIsland) onRunDone(gen int, finalText string, elapsed time.Duration) {
	di.onRunDoneSummary(gen, finalText, finalText, elapsed)
}

func (di *dynamicIsland) onRunDoneSummary(gen int, displayText, copyText string, elapsed time.Duration) {
	if di.closed.Load() {
		return
	}
	if gen != di.runGen {
		return
	}
	di.stopElapsedTimer()
	if gen == di.suppressDoneForGen {
		di.suppressDoneForGen = 0
		di.clearOrResumeSpeaking()
		return
	}
	if di.panelVisible || !di.supported || di.mode == core.DynamicIslandModeOff {
		di.clearOrResumeSpeaking()
		return
	}
	di.phase = islandDone
	di.finalText = copyText
	di.stopCopiedTimer()
	di.copiedSig.Set(false)
	di.phaseSig.Set(islandDone)
	if di.runTitle != "" {
		di.titleSig.Set(locales.IslandDoneTitleWithLabel(di.runTitle))
	} else {
		di.titleSig.Set(locales.IslandDoneTitle())
	}
	di.finalTextSig.Set(islandCollapseSnippet(displayText, 200))
	di.elapsedSig.Set(fmt.Sprintf("%.1fs", elapsed.Seconds()))
	di.startCountdown(islandDoneDuration, false)
	di.reconcile()
}

// onQRQuickCopied shows a brief hover-pausable emerald confirmation card on
// the Dynamic Island after 1-tap QR copy from the frozen capture overlay.
// summary must already be safe to display (never a raw Wi-Fi password or 2FA secret).
func (di *dynamicIsland) onQRQuickCopied(title, summary, copiedText string) {
	if di.closed.Load() || !di.supported {
		return
	}
	di.onUI(func() {
		if di.closed.Load() || di.captureActive || !di.supported || di.mode == core.DynamicIslandModeOff {
			return
		}
		di.stopTimers()
		di.runGen++
		di.phase = islandDone
		di.hovered = false
		di.finalText = copiedText
		di.phaseSig.Set(islandDone)
		di.copiedSig.Set(true)
		di.titleSig.Set(title)
		di.runLabelSig.Set(title)
		di.finalTextSig.Set(islandCollapseSnippet(summary, 160))
		di.elapsedSig.Set("")
		di.startCountdown(3200*time.Millisecond, false)
		di.reconcile()
	})
}

func (di *dynamicIsland) onRunError(gen int, errText string, elapsed time.Duration) {
	if di.closed.Load() {
		return
	}
	if gen != di.runGen {
		return
	}
	di.stopElapsedTimer()
	if di.panelVisible || !di.supported || di.mode == core.DynamicIslandModeOff {
		di.clearOrResumeSpeaking()
		return
	}
	di.phase = islandError
	di.finalText = ""
	di.phaseSig.Set(islandError)
	di.titleSig.Set(locales.IslandErrorTitle())
	di.errTextSig.Set(islandCollapseSnippet(errText, 200))
	di.elapsedSig.Set(fmt.Sprintf("%.1fs", elapsed.Seconds()))
	di.startCountdown(islandErrorDuration, true)
	di.reconcile()
}

func (di *dynamicIsland) clearToHidden() {
	di.stopTimers()
	di.stopConflictPoll()
	di.phase = islandHidden
	di.hovered = false
	di.phaseSig.Set(islandHidden)
	di.pausedSig.Set(false)
	di.countdownHintSig.Set("")
	di.countdownPaintSig.Set(islandCountdownPaint{})
	di.hideWindow()
}

func (di *dynamicIsland) setHovered(in bool) {
	di.stopHoverLeaveTimer()
	gen := di.hoverGen
	if in {
		if di.directTouchFn != nil && di.directTouchFn() {
			return
		}
		if di.hovered || !di.shouldBeVisible() {
			return
		}
		di.hovered = true
		di.pauseCountdown()
		di.reconcile()
		return
	}
	if !di.hovered {
		return
	}
	if !di.hasTimerRuntime() {
		// Headless unit test path: apply immediately without sleeping.
		di.applyHoverLeave()
		return
	}
	di.scheduleHoverLeaveCheck(gen)
}

// onExternalTouch clears any lingering hover state when a touch lands in
// another application (direct touches via BackBoard may not emit mouseExited:).
func (di *dynamicIsland) onExternalTouch() {
	if di.closed.Load() {
		return
	}
	di.onUI(func() {
		if di.hovered {
			di.stopHoverLeaveTimer()
			di.applyHoverLeave()
		}
	})
}

// scheduleHoverLeaveCheck confirms a hover leave after a short delay. While the
// pointer still rests in the thin band around the pill the leave is suppressed
// and re-checked, because the toolkit only fires one edge-triggered leave.
func (di *dynamicIsland) scheduleHoverLeaveCheck(gen uint64) {
	delay := islandHoverLeaveDelay
	if di.hoverLeaveDelay > 0 {
		delay = di.hoverLeaveDelay
	}
	di.hoverLeaveTimer = time.AfterFunc(delay, func() {
		di.onUI(func() {
			if di.hoverGen != gen || !di.hovered {
				return
			}
			if !di.windowVisible {
				di.applyHoverLeave()
				return
			}
			if di.realWindow() && di.host.IsVisible() && di.cursorPointFn != nil {
				pt := di.cursorPointFn()
				px, py := di.layout.WinBounds.X+di.layout.PillX, di.layout.WinBounds.Y+di.layout.PillY
				if pt.X >= px-2 && pt.X <= px+di.layout.PillW+2 && pt.Y >= py-2 && pt.Y <= py+di.layout.PillH+2 {
					di.scheduleHoverLeaveCheck(gen)
					return
				}
			}
			di.applyHoverLeave()
		})
	})
}

func (di *dynamicIsland) applyHoverLeave() {
	if !di.hovered {
		return
	}
	di.hovered = false
	di.resumeCountdown()
	di.reconcile()
}

func (di *dynamicIsland) startCountdown(dur time.Duration, isError bool) {
	di.stopCountdownTimers()
	di.countdownTotal = dur
	di.countdownRemain = dur
	if di.hovered || di.captureActive {
		// Not on screen (or held by the pointer): the countdown starts when
		// the card is actually visible and free to retract.
		di.countdownStart = time.Time{}
		di.pausedSig.Set(di.hovered)
		di.updateCountdownSignals(isError)
		return
	}
	di.countdownStart = di.now()
	di.pausedSig.Set(false)
	di.updateCountdownSignals(isError)
	di.armCountdownTimers(dur, isError)
}

func (di *dynamicIsland) pauseCountdown() {
	if !isTransientIslandPhase(di.phase) {
		return
	}
	if !di.countdownStart.IsZero() {
		elapsed := di.now().Sub(di.countdownStart)
		if elapsed > 0 {
			di.countdownRemain = max(0, di.countdownRemain-elapsed)
		}
		di.countdownStart = time.Time{}
	}
	di.stopCountdownTimers()
	di.pausedSig.Set(true)
	di.updateCountdownSignals(di.phase == islandError)
}

func (di *dynamicIsland) resumeCountdown() {
	if !isTransientIslandPhase(di.phase) {
		return
	}
	di.pausedSig.Set(false)
	if di.countdownRemain <= 0 {
		di.clearOrResumeSpeaking()
		return
	}
	di.countdownStart = di.now()
	isErr := di.phase == islandError
	di.updateCountdownSignals(isErr)
	di.armCountdownTimers(di.countdownRemain, isErr)
}

func (di *dynamicIsland) updateCountdownSignals(isError bool) {
	if di.hovered {
		di.countdownHintSig.Set(locales.IslandHintPaused())
	} else {
		di.countdownHintSig.Set(locales.IslandHintAutoHide(fmt.Sprintf("%.1f", di.countdownRemain.Seconds())))
	}
	di.countdownPaintSig.Set(islandCountdownPaint{
		Active:   isTransientIslandPhase(di.phase),
		Paused:   di.hovered,
		IsError:  isError,
		IsUpdate: di.phase == islandUpdate,
		Start:    di.countdownStart,
		Total:    di.countdownTotal,
		Remain:   di.countdownRemain,
	})
}

func (di *dynamicIsland) armCountdownTimers(rem time.Duration, isError bool) {
	di.stopCountdownTimers()
	if !di.hasTimerRuntime() {
		return
	}
	gen := di.runGen
	phase := di.phase
	di.countdownTimer = time.AfterFunc(rem, func() {
		di.onUI(func() {
			if di.runGen != gen || di.phase != phase || di.hovered {
				return
			}
			di.clearOrResumeSpeaking()
		})
	})
	var scheduleHint func()
	scheduleHint = func() {
		di.countdownTick = time.AfterFunc(120*time.Millisecond, func() {
			di.onUI(func() {
				if di.runGen != gen || di.phase != phase || di.hovered {
					return
				}
				left := max(0, di.countdownRemain-di.now().Sub(di.countdownStart))
				di.countdownHintSig.Set(locales.IslandHintAutoHide(fmt.Sprintf("%.1f", left.Seconds())))
				if left > 0 {
					scheduleHint()
				}
			})
		})
	}
	_ = isError
	scheduleHint()
}

func (di *dynamicIsland) scheduleElapsedTick() {
	di.stopElapsedTimer()
	if !di.hasTimerRuntime() {
		return
	}
	phase := di.phase
	runGen := di.runGen
	speakGen := di.speakGen
	var tick func()
	tick = func() {
		di.elapsedTimer = time.AfterFunc(150*time.Millisecond, func() {
			di.onUI(func() {
				if di.phase != phase || (phase == islandRunning && di.runGen != runGen) || (phase == islandSpeaking && di.speakGen != speakGen) {
					return
				}
				di.elapsedSig.Set(fmt.Sprintf("%.1fs", di.now().Sub(di.startedAt).Seconds()))
				tick()
			})
		})
	}
	tick()
}

func (di *dynamicIsland) stopElapsedTimer() {
	if di.elapsedTimer != nil {
		di.elapsedTimer.Stop()
		di.elapsedTimer = nil
	}
}

func (di *dynamicIsland) stopCountdownTimers() {
	if di.countdownTimer != nil {
		di.countdownTimer.Stop()
		di.countdownTimer = nil
	}
	if di.countdownTick != nil {
		di.countdownTick.Stop()
		di.countdownTick = nil
	}
}

// stopTimers stops the run/card timers. It deliberately leaves settleTimer
// alone: that timer owns the window teardown of a retract in flight.
func (di *dynamicIsland) stopTimers() {
	di.stopElapsedTimer()
	di.stopCountdownTimers()
	di.stopHoverLeaveTimer()
	di.stopCopiedTimer()
}

func (di *dynamicIsland) stopHoverLeaveTimer() {
	di.hoverGen++
	if di.hoverLeaveTimer != nil {
		di.hoverLeaveTimer.Stop()
		di.hoverLeaveTimer = nil
	}
}

func (di *dynamicIsland) stopCopiedTimer() {
	di.copyGen++
	if di.copiedTimer != nil {
		di.copiedTimer.Stop()
		di.copiedTimer = nil
	}
}

func (di *dynamicIsland) openPanel() {
	if di.phase == islandDone || di.phase == islandError {
		di.clearOrResumeSpeaking()
	} else {
		di.stopHoverLeaveTimer()
		di.hovered = false
		di.reconcile()
	}
	if di.a != nil && di.a.show != nil {
		di.a.show()
	}
}

func (di *dynamicIsland) stopRun() {
	if di.a != nil {
		if di.a.isRunningFinalSpeakOnly() {
			di.suppressDoneForGen = di.runGen
			di.a.stopTTS()
			di.clearToHidden()
			return
		}
		di.a.stop()
	}
	di.clearToHidden()
}

func (di *dynamicIsland) copyDone() {
	txt := di.finalText
	if txt == "" {
		return
	}
	if di.a != nil && di.a.clip != nil {
		_ = di.a.clip.Write(transfer.TextData(txt))
	}
	di.stopCopiedTimer()
	gen := di.copyGen
	di.copiedSig.Set(true)
	if di.hasTimerRuntime() {
		dur := islandCopiedFlashDur
		if di.copiedFlashDur > 0 {
			dur = di.copiedFlashDur
		}
		di.copiedTimer = time.AfterFunc(dur, func() {
			di.onUI(func() {
				if di.copyGen != gen {
					return
				}
				di.copiedSig.Set(false)
			})
		})
	}
}

func (di *dynamicIsland) dismiss() {
	di.clearOrResumeSpeaking()
}

func (di *dynamicIsland) close() {
	di.closed.Store(true)
	di.stopTimers()
	di.cancelSettle()
	di.stopConflictPoll()
	di.retracting = false
	di.phase = islandHidden
	di.hovered = false
	di.captureActive = false
	di.phaseSig.Set(islandHidden)
	di.showingSig.Set(false)
	if di.host != nil && !di.host.IsDestroyed() {
		di.setInputRect(nil)
		di.host.Hide()
		di.host.Destroy()
	}
	di.host = nil
	di.win = nil
	di.winAtomic.Store(nil)
	di.windowVisible = false
}

func (di *dynamicIsland) ensureWindow(bounds mygo.Rectangle) {
	if di.host != nil && !di.host.IsDestroyed() {
		return
	}
	if di.closed.Load() || di.a == nil || di.a.panelWin == nil || di.a.panelWin.IsDestroyed() || !di.supported {
		return
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:         appName(),
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		DisableFocus:  true,
		DisableResize: true,
		AlwaysOnTop:   true,
		Width:         max(bounds.Width, 240),
		Height:        max(bounds.Height, 48),
		Content:       ui.View(di.view),
	})
	di.win = win
	di.winAtomic.Store(win)
	di.host = mygoIslandWindow{win: win}
}

func (di *dynamicIsland) cancelSettle() {
	if di.settleTimer != nil {
		di.settleTimer.Stop()
		di.settleTimer = nil
	}
}

func (di *dynamicIsland) realWindow() bool {
	return di.supported && di.host != nil && !di.host.IsDestroyed()
}

// livePill is the pill's current on-screen geometry in global DIPs.
func (di *dynamicIsland) livePill() (islandPillGeo, bool) {
	if di.currentAnim.To.W <= 0 {
		return islandPillGeo{}, false
	}
	cur, _ := evalIslandMorph(di.currentAnim, di.now().Sub(di.animStartWall), false)
	return cur.shifted(float32(di.activeWin.X), float32(di.activeWin.Y)), true
}

// restPill is the geometry the pill morphs from/to when it is not shown: the
// camera notch itself when fused, a smaller faded pill when floating.
func (di *dynamicIsland) restPill(l islandLayout) islandPillGeo {
	g := islandGlobalPill(l)
	if l.Floating {
		return islandPillGeo{X: g.X + g.W*0.08, Y: g.Y - 8, W: g.W * 0.84, H: 28, Radius: 14, Alpha: 0}
	}
	geom, disp := di.geom, di.curDisp
	if geom.HasNotch {
		return islandPillGeo{X: float32(geom.NotchX), Y: float32(disp.Bounds.Y), W: float32(geom.NotchWidth), H: float32(geom.NotchHeight), Radius: 13, Alpha: 1}
	}
	return islandPillGeo{X: g.X + g.W*0.08, Y: g.Y - 8, W: g.W * 0.84, H: 28, Radius: 14, Alpha: 0}
}

func (di *dynamicIsland) setAnim(from, to islandPillGeo, spring ui.SpringOptions, capDur time.Duration) islandMorphAnim {
	di.animGen++
	anim := islandMorphAnim{
		Gen:    di.animGen,
		From:   from.shifted(-float32(di.activeWin.X), -float32(di.activeWin.Y)),
		To:     to.shifted(-float32(di.activeWin.X), -float32(di.activeWin.Y)),
		Spring: spring,
		Settle: islandSettleOf(spring, capDur),
	}
	di.currentAnim = anim
	di.animStartWall = di.now()
	di.animSig.Set(anim)
	return anim
}

// setInputRect limits the part of the (fixed-size) window that takes the
// mouse to the pill; the rest passes through to the apps behind it. nil gives
// the whole window back (and stops the OS from watching the pointer), an empty
// rectangle lets everything through.
func (di *dynamicIsland) setInputRect(r *mygo.Rectangle) {
	if !di.realWindow() {
		return
	}
	switch {
	case r == nil:
		di.host.SetInputRegion(nil)
	case r.Width <= 0 || r.Height <= 0:
		di.host.SetInputRegion([]mygo.Rectangle{})
	default:
		di.host.SetInputRegion([]mygo.Rectangle{*r})
	}
}

// transitionTo morphs the pill to target. The window keeps one fixed size for
// a display/conflict situation, so an expand or collapse never resizes it (a
// resize repaints the window with a flash); only the pill animates inside.
func (di *dynamicIsland) transitionTo(target islandLayout) {
	if di.windowVisible && !di.retracting && target == di.lastTarget {
		return
	}
	di.cancelSettle()
	targetPill := islandGlobalPill(target)
	visible := di.host.IsVisible()
	from, haveLive := islandPillGeo{}, false
	if visible {
		from, haveLive = di.livePill()
	}
	spring := islandSpringExpand
	if haveLive {
		if targetPill.H < from.H || targetPill.W < from.W {
			spring = islandSpringCollapse
		}
	} else {
		from = di.restPill(target)
	}
	di.retracting = false
	needMove := !visible || target.WinBounds != di.activeWin
	if needMove {
		di.activeWin = target.WinBounds
	}
	di.lastTarget = target
	// Signals first, so a frame painted synchronously by a move already has
	// the new coordinates.
	di.layoutSig.Set(target)
	di.showingSig.Set(true)
	di.setAnim(from, targetPill, spring, 600*time.Millisecond)
	if needMove {
		di.host.Configure(target.WinBounds)
	}
	di.setInputRect(&mygo.Rectangle{X: target.PillX, Y: target.PillY, Width: target.PillW, Height: target.PillH})
	if !visible {
		di.host.ShowInactive()
		di.host.Raise()
	}
	di.windowVisible = true
}

// hideWindow retracts the pill and hides the window once the retract settles.
// It is re-entrant: a second call while the retract is running must not touch
// settleTimer, the only thing that finishes the teardown.
func (di *dynamicIsland) hideWindow() {
	wasShown := di.windowVisible
	di.windowVisible = false
	di.showingSig.Set(false)
	if !di.realWindow() || !di.host.IsVisible() {
		di.cancelSettle()
		di.retracting = false
		return
	}
	if di.retracting {
		return
	}
	di.cancelSettle()
	if !wasShown {
		di.lastTarget = islandLayout{}
		di.currentAnim = islandMorphAnim{}
		di.host.Hide()
		di.setInputRect(nil)
		return
	}
	from, ok := di.livePill()
	if !ok {
		di.lastTarget = islandLayout{}
		di.host.Hide()
		di.setInputRect(nil)
		return
	}
	di.retracting = true
	di.setInputRect(&mygo.Rectangle{})
	anim := di.setAnim(from, di.restPill(di.lastTarget), islandSpringRetract, 280*time.Millisecond)
	gen := anim.Gen
	delay := anim.Settle + 30*time.Millisecond
	if di.retractSettleDelay != nil {
		delay = di.retractSettleDelay(anim)
	}
	di.settleTimer = time.AfterFunc(delay, func() {
		di.onUI(func() {
			if di.animGen != gen || !di.retracting || !di.realWindow() {
				return
			}
			di.retracting = false
			di.lastTarget = islandLayout{}
			di.currentAnim = islandMorphAnim{}
			di.animSig.Set(islandMorphAnim{Gen: gen})
			di.host.Hide()
			di.setInputRect(nil)
		})
	})
}

// hideWindowImmediate hides the window now, with no retract animation.
func (di *dynamicIsland) hideWindowImmediate() {
	di.cancelSettle()
	di.windowVisible = false
	di.retracting = false
	di.showingSig.Set(false)
	di.lastTarget = islandLayout{}
	di.currentAnim = islandMorphAnim{}
	if !di.realWindow() {
		return
	}
	di.setInputRect(nil)
	if di.host.IsVisible() {
		di.host.Hide()
	}
}

func (di *dynamicIsland) reconcile() {
	if di.closed.Load() {
		return
	}
	if !di.shouldBeVisible() {
		di.stopConflictPoll()
		di.hideWindow()
		return
	}
	// Resolve display & notch geometry when showing or updating layout.
	var disp mygo.Display
	if di.a != nil && di.a.panelWin != nil && di.displayForRunFn != nil {
		disp = di.displayForRunFn()
	}
	if disp.Bounds.Width <= 0 || disp.Bounds.Height <= 0 {
		disp = mygo.Display{
			Bounds:   mygo.Rectangle{X: 0, Y: 0, Width: 1512, Height: 982},
			WorkArea: mygo.Rectangle{X: 0, Y: 38, Width: 1512, Height: 944},
		}
	}
	if di.queryGeometryFn != nil && di.a != nil && di.a.panelWin != nil {
		di.geom = di.queryGeometryFn(disp)
	}
	// Run immediate conflict check before first show so we never flash over
	// another notch app even for one frame.
	if !di.windowVisible && di.mode == core.DynamicIslandModeAuto && di.geom.HasNotch && di.queryTopWinsFn != nil && di.a != nil && di.a.panelWin != nil {
		di.conflict = computeNotchConflict(disp, di.geom, int32(os.Getpid()), di.queryTopWinsFn())
	} else if di.mode != core.DynamicIslandModeAuto || !di.geom.HasNotch {
		di.conflict = notchConflict{}
	}

	expanded := di.shouldBeExpanded()
	parallel := di.kind == islandRunParallel
	nextLayout := computeIslandLayout(disp, di.geom, di.conflict, di.mode, di.phase, expanded, parallel)
	di.layout = nextLayout
	di.curDisp = disp

	native := di.a != nil && di.a.panelWin != nil
	if di.host == nil && (!native || !di.supported) {
		di.layoutSig.Set(nextLayout)
		di.showingSig.Set(true)
		di.animSig.Set(staticIslandMorph(0, islandGlobalPill(nextLayout).shifted(-float32(nextLayout.WinBounds.X), -float32(nextLayout.WinBounds.Y))))
		di.windowVisible = true
		return
	}
	di.ensureWindow(nextLayout.WinBounds)
	if !di.realWindow() {
		return
	}
	di.transitionTo(nextLayout)

	if native {
		if di.mode == core.DynamicIslandModeAuto && di.geom.HasNotch {
			di.startConflictPoll(disp, di.geom)
		} else {
			di.stopConflictPoll()
		}
	}
}

func (di *dynamicIsland) startConflictPoll(disp mygo.Display, geom notchGeometry) {
	di.pollMu.Lock()
	// The running poller must follow the island to another display or a
	// changed notch geometry, so the target is refreshed on every call.
	di.pollDisp = disp
	di.pollGeom = geom
	if di.pollCancel != nil {
		di.pollMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	di.pollCancel = cancel
	freq := islandConflictPollFreq
	if di.conflictPollFreq > 0 {
		freq = di.conflictPollFreq
	}
	di.pollMu.Unlock()

	myPID := int32(os.Getpid())
	queryFn := di.queryTopWinsFn
	go func() {
		ticker := time.NewTicker(freq)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if queryFn == nil {
					continue
				}
				di.pollMu.Lock()
				curDisp, curGeom := di.pollDisp, di.pollGeom
				di.pollMu.Unlock()
				conf := computeNotchConflict(curDisp, curGeom, myPID, queryFn())
				di.onUI(func() {
					if !di.windowVisible || di.mode != core.DynamicIslandModeAuto {
						return
					}
					if conf == di.conflict {
						return
					}
					di.conflict = conf
					di.reconcile()
				})
			}
		}
	}()
}

func (di *dynamicIsland) stopConflictPoll() {
	di.pollMu.Lock()
	cancel := di.pollCancel
	di.pollCancel = nil
	di.pollMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// paintIslandSilkRailDark draws the single-peak persimmon/apricot silk shuttle
// specifically calibrated for the pure-black #000000 Dynamic Island surface,
// independent of the host OS Light/Dark theme.
func paintIslandSilkRailDark(pt *ui.Painter, trackRect ui.Rect, epoch time.Time) {
	if trackRect.W <= 4 || trackRect.H <= 0 {
		return
	}
	mode := currentMotionStyle()
	if mode == core.MotionStyleOff {
		return
	}
	grads := silkGradientsFor(pt.Theme().Accent, true)
	radius := trackRect.H / 2
	pt.FillGradient(trackRect, grads.track, radius)
	barW := min(max(trackRect.W*0.42, 18), trackRect.W)
	pt.Clip(trackRect, radius, func() {
		if pt.ReduceMotion() || mode == core.MotionStyleMinimal {
			barX := trackRect.X + (trackRect.W-barW)/2
			pt.FillGradient(ui.Rect{X: barX, Y: trackRect.Y, W: barW, H: trackRect.H}, grads.barStill, radius)
			return
		}
		u := silkRailPhase(pt.Now().Sub(epoch), silkRailPeriod, false)
		barX := trackRect.X - 0.08*trackRect.W + u*(trackRect.W-barW+0.16*trackRect.W)
		pt.FillGradient(ui.Rect{X: barX, Y: trackRect.Y, W: barW, H: trackRect.H}, grads.bar, radius)
		pt.AnimationFrameRate(60)
	})
}

func paintIslandNotchEars(pt *ui.Painter, pillX, pillY, pillW, earR float32, col s.Color) {
	if earR <= 0 {
		return
	}
	// Left outward concave ear joining top bezel to pill left edge.
	left := &ui.Path{}
	left.MoveTo(pillX+0.5, pillY)
	left.LineTo(pillX-earR, pillY)
	left.QuadTo(pillX, pillY, pillX, pillY+earR)
	left.LineTo(pillX+0.5, pillY+earR)
	left.Close()
	pt.FillPath(left, col)

	// Right outward concave ear joining top bezel to pill right edge.
	pillRight := pillX + pillW
	right := &ui.Path{}
	right.MoveTo(pillRight-0.5, pillY)
	right.LineTo(pillRight+earR, pillY)
	right.QuadTo(pillRight, pillY, pillRight, pillY+earR)
	right.LineTo(pillRight-0.5, pillY+earR)
	right.Close()
	pt.FillPath(right, col)
}

func islandMascotAuraView(epoch time.Time, size float32) {
	ui.Box().Style(s.Width(size+4), s.Height(size+4), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			cx := r.X + r.W/2
			cy := r.Y + r.H/2
			alpha := float32(0.32)
			rad := size * 0.62
			accent := pt.Theme().Accent
			mode := currentMotionStyle()
			if mode == core.MotionStyleOff {
				return
			}
			if !pt.ReduceMotion() && mode == core.MotionStyleSilk {
				const period = 2100 * time.Millisecond
				rem := math.Mod(float64(pt.Now().Sub(epoch)), float64(period))
				if rem < 0 {
					rem += float64(period)
				}
				p := 0.5 * (1 - float32(math.Cos(2*math.Pi*rem/float64(period))))
				alpha = 0.20 + 0.24*p
				rad = size * (0.54 + 0.12*p)
				pt.AnimationFrameRate(60)
			}
			pt.Fill(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, accent.Alpha(alpha), rad)
		}).Children(func() {
		ui.Icon(iconBrandMark).Style(s.Width(size), s.Height(size), s.TextColor(s.RGB(255, 255, 255)))
	})
}

func islandLiveDotView(epoch time.Time) {
	ui.Box().Style(s.Width(10), s.Height(10), s.NoShrink(true)).Draw(func(pt *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		accent := pt.Theme().Accent
		mode := currentMotionStyle()
		if pt.ReduceMotion() || mode != core.MotionStyleSilk {
			if mode != core.MotionStyleOff {
				pt.Fill(ui.Rect{X: cx - 4, Y: cy - 4, W: 8, H: 8}, accent.Alpha(0.28), 4)
			}
			pt.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, accent, 2.5)
			return
		}
		rem := math.Mod(float64(pt.Now().Sub(epoch)), float64(liveDotPeriod))
		if rem < 0 {
			rem += float64(liveDotPeriod)
		}
		t := float32(rem / float64(liveDotPeriod))
		if t < 0.72 {
			u := t / 0.72
			e := 1 - (1-u)*(1-u)
			d := 5.0 + 5.5*e
			halo := accent.Mix(s.RGB(255, 255, 255), 0.25)
			pt.Fill(ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}, halo.Alpha(0.45*(1-e)), d/2)
		}
		pt.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, accent, 2.5)
		pt.AnimationFrameRate(60)
	})
}

func islandSilkWaveView(epoch time.Time) {
	ui.Box().Style(s.Width(12), s.Height(12), s.NoShrink(true)).Draw(func(pt *ui.Painter, r ui.Rect) {
		const barW float32 = 2
		const gap float32 = 2
		baseH := [3]float32{5, 11, 7}
		phases := [3]float64{0, 0.28, 0.56}
		startX := r.X + (r.W-(barW*3+gap*2))/2
		cy := r.Y + r.H/2
		barCol := pt.Theme().Accent.Mix(s.RGB(255, 255, 255), 0.25)
		animate := !pt.ReduceMotion() && currentMotionStyle() == core.MotionStyleSilk
		for i := range 3 {
			h := baseH[i]
			alpha := float32(0.88)
			if animate {
				const period = 1250 * time.Millisecond
				t := math.Mod(float64(pt.Now().Sub(epoch))/float64(period)+phases[i], 1.0)
				wave := float32(0.5 * (1 - math.Cos(2*math.Pi*t)))
				h = baseH[i] * (0.45 + 0.60*wave)
				alpha = 0.62 + 0.38*wave
			}
			x := startX + float32(i)*(barW+gap)
			pt.Fill(ui.Rect{X: x, Y: cy - h/2, W: barW, H: h}, barCol.Alpha(alpha), 1)
		}
		if animate {
			pt.AnimationFrameRate(60)
		}
	})
}

func (di *dynamicIsland) syncTheme(cfg core.Config) {
	setGlobalMotionStyle(cfg.MotionStyle)
	if w := di.winAtomic.Load(); w != nil && !w.IsDestroyed() {
		darkCfg := cfg
		darkCfg.Theme = 1
		w.Update(func() {
			if !w.IsDestroyed() {
				applyConfigTheme(darkCfg)
			}
		})
	}
}

func (di *dynamicIsland) view() {
	c := ui.Current()
	if di.a != nil {
		darkCfg := di.a.config()
		darkCfg.Theme = 1
		applyConfigTheme(darkCfg)
	} else {
		applyTheme(1)
	}
	c.Root().Style(s.Background(s.Transparent))

	// Content fades in shortly after the pill starts morphing so text never
	// pops over a pill that has not yet grown to hold it.
	fade := ui.NewAnimated(1, ui.Animation{Duration: 170 * time.Millisecond, Delay: 70 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true})
	ui.Watch(func() islandContentKey {
		return islandContentKey{showing: di.showingSig.Get(), phase: di.phaseSig.Get(), expanded: di.layoutSig.Get().Expanded}
	}, func(v, _ islandContentKey) {
		if !v.showing || v.phase == islandHidden {
			fade.Jump(0)
			return
		}
		fade.Jump(0)
		fade.Set(1)
	})

	var shellEl ui.Element
	var (
		paintLayout    islandLayout
		paintPhase     islandPhase
		paintShowing   bool
		paintCountdown islandCountdownPaint
		paintAnim      islandMorphAnim
		drawnGen       uint64
		drawStart      time.Time
	)

	ui.Box().Ref(&shellEl).Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Transparent),
	).Draw(func(pt *ui.Painter, r ui.Rect) {
		lay := paintLayout
		if paintAnim.Gen != drawnGen {
			drawnGen = paintAnim.Gen
			drawStart = pt.Now()
		}
		cur, animating := evalIslandMorph(paintAnim, pt.Now().Sub(drawStart), pt.ReduceMotion())
		if animating {
			pt.AnimationFrameRate(60)
		}
		if cur.W <= 0 || cur.H <= 0 || cur.Alpha <= 0.005 {
			return
		}
		pillRect := ui.Rect{X: cur.X, Y: cur.Y, W: cur.W, H: cur.H}
		black := islandBlack.Alpha(cur.Alpha)
		var radii [4]float32
		if lay.Floating {
			radii = [4]float32{cur.Radius, cur.Radius, cur.Radius, cur.Radius}
			pt.ShadowRadii(pillRect, radii, 0, 6, 14, 0, s.RGB(0, 0, 0).Alpha(0.36*cur.Alpha))
			pt.FillRadii(pillRect, radii, black)
			pt.Border(pillRect, islandRimColor.Alpha(cur.Alpha), 1, cur.Radius)
		} else {
			radii = [4]float32{0, 0, cur.Radius, cur.Radius}
			pt.ShadowRadii(pillRect, radii, 0, 6, 14, 0, s.RGB(0, 0, 0).Alpha(0.32*cur.Alpha))
			pt.FillRadii(pillRect, radii, black)
			paintIslandNotchEars(pt, pillRect.X, pillRect.Y, pillRect.W, cur.EarR, black)
		}

		// Bottom 2px single-peak silk-light rail while running or speaking.
		if paintShowing && (paintPhase == islandRunning || paintPhase == islandSpeaking) {
			inset := float32(18)
			if pillRect.W > inset*2+12 {
				railRect := ui.Rect{
					X: pillRect.X + inset,
					Y: pillRect.Y + pillRect.H - 3.5,
					W: pillRect.W - inset*2,
					H: 2,
				}
				paintIslandSilkRailDark(pt, railRect, di.epoch)
			}
			return
		}

		// Bottom 2px countdown hairline for Done / Error cards.
		cd := paintCountdown
		if paintShowing && cd.Active && cd.Total > 0 {
			inset := float32(22)
			if pillRect.W > inset*2+12 {
				track := ui.Rect{
					X: pillRect.X + inset,
					Y: pillRect.Y + pillRect.H - 3.5,
					W: pillRect.W - inset*2,
					H: 2,
				}
				pt.Fill(track, s.RGBA(255, 255, 255, 0.08), 1)
				rem := cd.Remain
				if !cd.Paused && !pt.ReduceMotion() {
					rem = max(0, cd.Remain-pt.Now().Sub(cd.Start))
				}
				frac := float32(rem) / float32(cd.Total)
				frac = min(max(frac, 0), 1)
				if frac > 0 {
					col := islandEmerald
					if cd.IsError {
						col = islandCoralRed
					} else if cd.IsUpdate {
						col = pt.Theme().Accent
					}
					pt.Fill(ui.Rect{X: track.X, Y: track.Y, W: track.W * frac, H: track.H}, col, 1)
				}
				if !cd.Paused && !pt.ReduceMotion() && rem > 0 {
					pt.AnimationFrameRate(60)
				}
			}
		}
	}).Children(func() {
		ui.Box().Style(s.Dynamic(func() s.Attr {
			lay := di.layoutSig.Get()
			if lay.PillW <= 0 || lay.PillH <= 0 {
				return s.Of(s.Width(s.Fill), s.Height(s.Fill))
			}
			return s.Of(
				s.Margin(float32(lay.PillY), 0, 0, float32(lay.PillX)),
				s.Width(float32(lay.PillW)),
				s.Height(float32(lay.PillH)),
				s.Overflow(s.Clip),
			)
		}), ui.LiveOpacity(fade)).OnHover(di.setHovered).Children(func() {
			// 1. Compact Running View
			ui.Show(func() bool {
				return di.showingSig.Get() && di.phaseSig.Get() == islandRunning && !di.layoutSig.Get().Expanded
			}, func() {
				di.compactView()
			})

			// 2. Expanded Running View (Hover)
			ui.Show(func() bool {
				return di.showingSig.Get() && di.phaseSig.Get() == islandRunning && di.layoutSig.Get().Expanded
			}, func() {
				di.expandedRunningView()
			})

			// 3. Expanded Done Card (4s auto-retract, hover pauses)
			ui.Show(func() bool {
				return di.showingSig.Get() && di.phaseSig.Get() == islandDone
			}, func() {
				di.expandedDoneView()
			})

			// 4. Expanded Error Card (5s auto-retract, hover pauses)
			ui.Show(func() bool {
				return di.showingSig.Get() && di.phaseSig.Get() == islandError
			}, func() {
				di.expandedErrorView()
			})

			// 5. Compact Speaking View (TTS background continuity)
			ui.Show(func() bool {
				return di.showingSig.Get() && di.phaseSig.Get() == islandSpeaking && !di.layoutSig.Get().Expanded
			}, func() {
				di.compactSpeakingView()
			})

			// 6. Expanded Speaking View (Hover)
			ui.Show(func() bool {
				return di.showingSig.Get() && di.phaseSig.Get() == islandSpeaking && di.layoutSig.Get().Expanded
			}, func() {
				di.expandedSpeakingView()
			})

			// 7. Expanded Update Notification Card (6s auto-retract, hover pauses)
			ui.Show(func() bool {
				return di.showingSig.Get() && di.phaseSig.Get() == islandUpdate
			}, func() {
				di.expandedUpdateView()
			})
		})
	})

	ui.Effect(func() {
		paintLayout = di.layoutSig.Get()
		paintPhase = di.phaseSig.Get()
		paintShowing = di.showingSig.Get()
		paintCountdown = di.countdownPaintSig.Get()
		paintAnim = di.animSig.Get()
		shellEl.Repaint()
	})
}

type islandContentKey struct {
	showing  bool
	phase    islandPhase
	expanded bool
}

func (di *dynamicIsland) inNotchMode() bool {
	l := di.layoutSig.Get()
	return !l.Floating && l.TopSafeInset > 0
}

func (di *dynamicIsland) inFloatingMode() bool {
	l := di.layoutSig.Get()
	return l.Floating || l.TopSafeInset == 0
}

// bodyPadding keeps expanded content clear of the header wings in notch mode.
func (di *dynamicIsland) bodyPadding() s.Attr {
	return s.Dynamic(func() s.Attr {
		if di.inNotchMode() {
			return s.Padding(4, 16, 12, 16)
		}
		return s.Padding(12, 16, 12, 16)
	})
}

// notchHeaderBar lays a header straddling the camera notch: content sits in the
// visible wings either side of it, so the strip beside the camera is used.
func (di *dynamicIsland) notchHeaderBar(left, right func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(0, 14),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.NoShrink(true),
		s.Dynamic(func() s.Attr { return s.Height(float32(di.layoutSig.Get().TopSafeInset)) }),
	).Children(func() {
		ui.Row().Style(s.Grow(1), s.Width(0), s.Align(s.Center), s.Justify(s.Start), s.Gap(6), s.Overflow(s.Clip)).Children(left)
		ui.Box().Style(s.Dynamic(func() s.Attr {
			w := max(di.layoutSig.Get().NotchW, 180)
			return s.Of(s.Width(float32(w)), s.Height(1), s.NoShrink(true))
		}))
		ui.Row().Style(s.Grow(1), s.Width(0), s.Align(s.Center), s.Justify(s.End), s.Gap(6), s.Overflow(s.Clip)).Children(right)
	})
}

func (di *dynamicIsland) compactSpeakingView() {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			return s.Padding(0, 12, float32(di.layoutSig.Get().ChinH), 12)
		}),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Cursor(s.CursorPointer),
	).OnClick(di.openPanel).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			islandMascotAuraView(di.epoch, 16)
			ui.Show(func() bool { return !di.layoutSig.Get().Floating }, func() {
				islandLiveDotView(di.epoch)
			})
			ui.Show(func() bool { return di.layoutSig.Get().Floating }, func() {
				ui.Text(di.floatingTitleSig).Style(
					s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(islandInk),
					s.SingleLine(true), s.MaxWidth(96), s.Ellipsis("…"),
				)
			})
		})
		ui.Show(func() bool { return !di.layoutSig.Get().Floating }, func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				w := di.layoutSig.Get().NotchW
				if w <= 0 {
					w = 180
				}
				return s.Of(s.Width(float32(w)), s.Height(1), s.NoShrink(true))
			}))
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			islandSilkWaveView(di.epoch)
			ui.Button("").Label(locales.IslandStopSpeak).Style(
				s.Width(20), s.Height(20), s.Padding(0), s.Radius(999), s.MinHeight(0),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Background(islandCoralSoft), s.BorderColor(s.Transparent), s.TextColor(islandCoralText),
				s.Cursor(s.CursorPointer),
			).Children(func() {
				ui.Icon(iconStopSquare).Style(s.Width(9), s.Height(9))
			}).OnClick(func() {
				if di.a != nil {
					di.a.stopTTS()
				}
			})
		})
	})
}

func (di *dynamicIsland) expandedSpeakingView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorPointer)).OnClick(di.openPanel).Children(func() {
		ui.Show(di.inNotchMode, func() {
			di.notchHeaderBar(func() {
				islandMascotAuraView(di.epoch, 16)
				ui.Text(di.wingTagSig).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(islandTagGold), s.NoWrap(true))
			}, func() {
				islandSilkWaveView(di.epoch)
				ui.Text(di.elapsedSig).Style(s.FontSize(11), s.TextColor(islandInkMuted), s.NoWrap(true))
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Justify(s.SpaceBetween), s.Gap(6), di.bodyPadding()).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Grow(1), s.Width(0)).Children(func() {
					ui.Show(di.inFloatingMode, func() { islandMascotAuraView(di.epoch, 15) })
					ui.Text(di.titleSig).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(islandInk), s.SingleLine(true), s.Ellipsis("…"))
					ui.Show(func() bool { return di.runLabelSig.Get() != "" }, func() {
						ui.Text(di.runLabelSig).Style(s.FontSize(10.5), s.TextColor(islandTagGold), s.SingleLine(true), s.Ellipsis("…"))
					})
				})
				ui.Show(di.inFloatingMode, func() {
					ui.Text(di.elapsedSig).Style(s.FontSize(11), s.TextColor(islandInkMuted), s.NoWrap(true), s.NoShrink(true))
				})
			})
			ui.Text(di.snippetSig).Style(
				s.FontSize(12), s.LineHeight(1.45), s.TextColor(islandInk.Alpha(0.88)),
				s.MaxLines(2), s.Ellipsis("…"),
			)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button(locales.IslandStopSpeak).Style(islandDangerBtn).OnClick(func() {
					if di.a != nil {
						di.a.stopTTS()
					}
				})
				ui.Button(locales.IslandOpenPanel).Style(islandGhostBtn).OnClick(di.openPanel)
			})
		})
	})
}

func (di *dynamicIsland) compactView() {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			return s.Padding(0, 12, float32(di.layoutSig.Get().ChinH), 12)
		}),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Cursor(s.CursorPointer),
	).OnClick(di.openPanel).Children(func() {
		// Left wing: mascot + breathing aura + (live dot in notch mode | label in floating mode)
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			islandMascotAuraView(di.epoch, 16)
			ui.Show(func() bool { return !di.layoutSig.Get().Floating }, func() {
				islandLiveDotView(di.epoch)
			})
			ui.Show(func() bool { return di.layoutSig.Get().Floating }, func() {
				ui.Text(di.floatingTitleSig).Style(
					s.FontSize(12),
					s.FontWeight(s.Medium),
					s.TextColor(islandInk),
					s.SingleLine(true),
					s.MaxWidth(118),
					s.Ellipsis("…"),
				)
			})
		})

		// Center physical camera notch spacer (notch-fusion mode only)
		ui.Show(func() bool { return !di.layoutSig.Get().Floating }, func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				w := di.layoutSig.Get().NotchW
				if w <= 0 {
					w = 180
				}
				return s.Of(s.Width(float32(w)), s.Height(1), s.NoShrink(true))
			}))
		})

		// Right wing: 3-bar silk wave + concise status tag
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			islandSilkWaveView(di.epoch)
			ui.Text(di.wingTagSig).Style(
				s.FontSize(11),
				s.FontWeight(s.Bold),
				s.TextColor(islandTagGold),
				s.NoWrap(true),
			)
		})
	})
}

func (di *dynamicIsland) expandedRunningView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorPointer)).OnClick(di.openPanel).Children(func() {
		ui.Show(di.inNotchMode, func() {
			di.notchHeaderBar(func() {
				islandMascotAuraView(di.epoch, 16)
				ui.Text(di.wingTagSig).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(islandTagGold), s.NoWrap(true))
			}, func() {
				islandSilkWaveView(di.epoch)
				ui.Text(di.elapsedSig).Style(s.FontSize(11), s.TextColor(islandInkMuted), s.NoWrap(true))
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Justify(s.SpaceBetween), s.Gap(5), di.bodyPadding()).Children(func() {
			// Header row (floating / no camera notch): mascot + task title + live elapsed timer
			ui.Show(di.inFloatingMode, func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Grow(1), s.Width(0)).Children(func() {
						islandMascotAuraView(di.epoch, 15)
						ui.Text(di.titleSig).Style(
							s.FontSize(12),
							s.FontWeight(s.Bold),
							s.TextColor(islandInk),
							s.SingleLine(true),
							s.Ellipsis("…"),
							s.Grow(1),
						)
					})
					ui.Text(di.elapsedSig).Style(
						s.FontSize(11),
						s.TextColor(islandInkMuted),
						s.NoWrap(true),
						s.NoShrink(true),
					)
				})
			})
			ui.Show(di.inNotchMode, func() {
				ui.Text(di.titleSig).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(islandInk), s.SingleLine(true), s.Ellipsis("…"))
			})

			// Body: Text/OCR streaming snippet
			ui.Show(func() bool {
				k := di.kindSig.Get()
				return k == islandRunText || k == islandRunOCR
			}, func() {
				ui.Text(func() string {
					if t := di.snippetSig.Get(); t != "" {
						return t
					}
					return locales.IslandStreamingFallback()
				}).Style(
					s.FontSize(12),
					s.LineHeight(1.45),
					s.TextColor(islandInk.Alpha(0.86)),
					s.MaxLines(2),
					s.Ellipsis("…"),
				)
			})

			// Body: Multi-step pipeline pills + 1-line snippet
			ui.Show(func() bool { return di.kindSig.Get() == islandRunPipeline }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
						ui.For(func() []stepView {
							st := di.stepsSig.Get()
							if len(st) > 4 {
								return st[:4]
							}
							return st
						}, func(sv stepView) string { return sv.id }, func(sv stepView) {
							stepID := sv.id
							ui.Text(func() string {
								for idx, cur := range di.stepsSig.Get() {
									if cur.id == stepID {
										name := cur.name
										if name == "" {
											name = cur.id
										}
										suffix := ""
										switch cur.status {
										case "done":
											suffix = " ✓"
										case "running":
											if cur.block == "speak" {
												if di.speakPhaseSig.Get() == ttsPhaseSynthesizing {
													suffix = locales.PanelStepSynthesizingSuffix()
												} else {
													suffix = locales.PanelStepSpeakingSuffix()
												}
											} else {
												suffix = " ↻"
											}
										case "error":
											suffix = " !"
										case "skipped":
											suffix = locales.PanelStepMarkSkipped()
										}
										return stepNumberBadge(idx) + " " + name + suffix
									}
								}
								return sv.name
							}).Style(s.Dynamic(func() s.Attr {
								st := ""
								for _, cur := range di.stepsSig.Get() {
									if cur.id == stepID {
										st = cur.status
										break
									}
								}
								base := s.Of(s.Padding(2, 7), s.Radius(999), s.FontSize(10), s.SingleLine(true), s.NoShrink(true))
								switch st {
								case "done":
									return s.Of(base, s.Background(islandEmeraldSoft), s.TextColor(islandEmerald))
								case "running":
									return s.Of(base, s.Background(s.Palette.Accent.Alpha(0.22)), s.TextColor(s.Palette.Accent))
								case "error":
									return s.Of(base, s.Background(islandCoralSoft), s.TextColor(islandCoralText))
								default:
									return s.Of(base, s.Background(s.RGBA(255, 255, 255, 0.07)), s.TextColor(islandInkMuted))
								}
							}))
						})
					})
					ui.Text(func() string {
						if t := di.snippetSig.Get(); t != "" {
							return t
						}
						return locales.IslandStreamingFallback()
					}).Style(
						s.FontSize(11),
						s.TextColor(islandInk.Alpha(0.76)),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
				})
			})

			// Body: Parallel branches (2-column compact cards)
			ui.Show(func() bool { return di.kindSig.Get() == islandRunParallel }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.For(func() []stepView {
						br := di.branchesSig.Get()
						if len(br) > 2 {
							return br[:2]
						}
						return br
					}, func(sv stepView) string { return sv.id }, func(sv stepView) {
						brID := sv.id
						ui.Column().Style(
							s.Grow(1),
							s.Width(0),
							s.Padding(6, 9),
							s.Gap(3),
							s.Radius(10),
							s.Background(s.RGBA(255, 255, 255, 0.06)),
							s.BorderWidth(1),
							s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4)).Children(func() {
								ui.Text(func() string {
									for _, cur := range di.branchesSig.Get() {
										if cur.id == brID {
											if cur.name != "" {
												return cur.name
											}
											return cur.id
										}
									}
									return sv.name
								}).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(islandTagGold), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
								ui.Text(func() string {
									for _, cur := range di.branchesSig.Get() {
										if cur.id == brID {
											switch cur.status {
											case "done":
												return locales.IslandBranchDone()
											case "error":
												return locales.IslandBranchError()
											case "skipped":
												return strings.TrimSpace(locales.PanelStepMarkSkipped())
											default:
												return locales.IslandBranchRunning()
											}
										}
									}
									return locales.IslandBranchRunning()
								}).Style(s.FontSize(10), s.TextColor(islandInkMuted), s.NoWrap(true))
							})
							ui.Text(func() string {
								for _, cur := range di.branchesSig.Get() {
									if cur.id == brID {
										if t := islandCollapseSnippet(cur.text, 60); t != "" {
											return t
										}
										switch cur.status {
										case "error":
											if t := islandCollapseSnippet(cur.errText, 60); t != "" {
												return t
											}
											return locales.IslandBranchError()
										case "skipped":
											return locales.PanelStepSkippedShort()
										}
									}
								}
								return locales.IslandStreamingFallback()
							}).Style(s.FontSize(11), s.TextColor(islandInk.Alpha(0.80)), s.SingleLine(true), s.Ellipsis("…"))
						})
					})
				})
			})

			// Footer actions
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Button(locales.IslandBtnOpenPanel).Style(islandPrimaryBtn).OnClick(di.openPanel)
					ui.Button(func() string {
						if onlySpeakStepsRunning(di.stepsSig.Get()) {
							return locales.IslandStopSpeak()
						}
						return locales.IslandBtnStop()
					}).Style(islandGhostBtn).OnClick(di.stopRun)
				})
				ui.Text(locales.IslandHintHoverPause).Style(s.FontSize(10), s.TextColor(islandInkMuted), s.NoWrap(true))
			})
		})
	})
}

func (di *dynamicIsland) expandedDoneView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorPointer)).OnClick(di.openPanel).Children(func() {
		ui.Show(di.inNotchMode, func() {
			di.notchHeaderBar(func() {
				ui.Box().Style(
					s.Width(18), s.Height(18), s.Radius(999),
					s.Background(islandEmeraldSoft), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				).Children(func() {
					ui.Text("✓").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(islandEmerald))
				})
				ui.Text(locales.IslandDoneTitle).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(islandInk), s.SingleLine(true), s.Ellipsis("…"))
			}, func() {
				ui.Text(di.elapsedSig).Style(s.FontSize(11), s.TextColor(islandInkMuted), s.NoWrap(true))
				ui.Button("×").Style(islandCloseBtn).OnClick(di.dismiss)
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Justify(s.SpaceBetween), s.Gap(5), di.bodyPadding()).Children(func() {
			// Header row (floating / no camera notch): emerald checkmark + title + elapsed + close button
			ui.Show(di.inFloatingMode, func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Grow(1), s.Width(0)).Children(func() {
						ui.Box().Style(
							s.Width(18), s.Height(18), s.Radius(999),
							s.Background(islandEmeraldSoft), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						).Children(func() {
							ui.Text("✓").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(islandEmerald))
						})
						ui.Text(di.titleSig).Style(
							s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(islandInk),
							s.SingleLine(true), s.Ellipsis("…"), s.Grow(1),
						)
						ui.Text(di.elapsedSig).Style(s.FontSize(11), s.TextColor(islandInkMuted), s.NoWrap(true), s.NoShrink(true))
					})
					ui.Button("×").Style(islandCloseBtn).OnClick(di.dismiss)
				})
			})
			ui.Show(func() bool { return di.inNotchMode() && di.runLabelSig.Get() != "" }, func() {
				ui.Text(di.runLabelSig).Style(s.FontSize(11), s.TextColor(islandInkMuted), s.SingleLine(true), s.Ellipsis("…"))
			})

			// 1-2 line translated result preview
			ui.Text(di.finalTextSig).Style(
				s.FontSize(12),
				s.LineHeight(1.48),
				s.TextColor(islandInk.Alpha(0.92)),
				s.MaxLines(2),
				s.Ellipsis("…"),
			)

			// Footer actions: Copy + Open Panel + Countdown hint
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Button(func() string {
						if di.copiedSig.Get() {
							return "✓ " + locales.IslandBtnCopied()
						}
						return locales.IslandBtnCopy()
					}).Style(
						islandPrimaryBtn,
						s.When(di.copiedSig.Get, islandCopiedBtn),
					).OnClick(di.copyDone)
					ui.Button(locales.IslandBtnOpenPanel).Style(islandGhostBtn).OnClick(di.openPanel)
				})
				ui.Text(di.countdownHintSig).Style(s.FontSize(10), s.TextColor(islandInkMuted), s.NoWrap(true))
			})
		})
	})
}

func (di *dynamicIsland) expandedErrorView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorPointer)).OnClick(di.openPanel).Children(func() {
		ui.Show(di.inNotchMode, func() {
			di.notchHeaderBar(func() {
				ui.Box().Style(
					s.Width(18), s.Height(18), s.Radius(999),
					s.Background(islandCoralSoft), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				).Children(func() {
					ui.Text("!").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(islandCoralRed))
				})
				ui.Text(di.titleSig).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(islandInk), s.SingleLine(true), s.Ellipsis("…"))
			}, func() {
				ui.Button("×").Style(islandCloseBtn).OnClick(di.dismiss)
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Justify(s.SpaceBetween), s.Gap(5), di.bodyPadding()).Children(func() {
			// Header row (floating / no camera notch): coral ! badge + error title + close button
			ui.Show(di.inFloatingMode, func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Grow(1), s.Width(0)).Children(func() {
						ui.Box().Style(
							s.Width(18), s.Height(18), s.Radius(999),
							s.Background(islandCoralSoft), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						).Children(func() {
							ui.Text("!").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(islandCoralRed))
						})
						ui.Text(di.titleSig).Style(
							s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(islandInk),
							s.SingleLine(true), s.Ellipsis("…"), s.Grow(1),
						)
					})
					ui.Button("×").Style(islandCloseBtn).OnClick(di.dismiss)
				})
			})

			// 1-2 line error summary
			ui.Text(di.errTextSig).Style(
				s.FontSize(12),
				s.LineHeight(1.45),
				s.TextColor(islandCoralText),
				s.MaxLines(2),
				s.Ellipsis("…"),
			)

			// Footer: Open & Retry + countdown hint
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Button(locales.IslandBtnRetry).Style(islandDangerBtn).OnClick(di.openPanel)
				ui.Text(di.countdownHintSig).Style(s.FontSize(10), s.TextColor(islandInkMuted), s.NoWrap(true))
			})
		})
	})
}

func (di *dynamicIsland) expandedUpdateView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorPointer)).OnClick(di.openUpdate).Children(func() {
		ui.Show(di.inNotchMode, func() {
			di.notchHeaderBar(func() {
				islandMascotAuraView(di.epoch, 16)
				ui.Text(di.wingTagSig).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(islandTagGold), s.NoWrap(true))
			}, func() {
				ui.Text(func() string {
					if v := di.updateVersionSig.Get(); v != "" {
						return "v" + v
					}
					return ""
				}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(islandTagGold), s.NoWrap(true))
				ui.Button("×").Style(islandCloseBtn).OnClick(di.dismiss)
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Justify(s.SpaceBetween), s.Gap(5), di.bodyPadding()).Children(func() {
			ui.Show(di.inFloatingMode, func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Grow(1), s.Width(0)).Children(func() {
						islandMascotAuraView(di.epoch, 15)
						ui.Text(di.titleSig).Style(
							s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(islandInk),
							s.SingleLine(true), s.Ellipsis("…"), s.Grow(1),
						)
					})
					ui.Button("×").Style(islandCloseBtn).OnClick(di.dismiss)
				})
			})
			ui.Show(di.inNotchMode, func() {
				ui.Text(di.titleSig).Style(
					s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(islandInk),
					s.SingleLine(true), s.Ellipsis("…"),
				)
			})
			ui.Text(di.finalTextSig).Style(
				s.FontSize(12),
				s.LineHeight(1.45),
				s.TextColor(islandInk.Alpha(0.90)),
				s.MaxLines(2),
				s.Ellipsis("…"),
			)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Button(locales.IslandUpdateOpenBtn).Style(islandPrimaryBtn).OnClick(di.openUpdate)
				ui.Text(di.countdownHintSig).Style(s.FontSize(10), s.TextColor(islandInkMuted), s.NoWrap(true))
			})
		})
	})
}
