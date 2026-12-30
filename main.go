// Command myaoi is 喵译 (Myaoi by Miffan): a panel summoned from anywhere
// with a shortcut, which translates, rewrites and reads text with AI.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/ayuilos/myaoi/internal/cli"
	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/internal/ipc"
	"github.com/ayuilos/myaoi/internal/mcp"

	// The app's language catalogs, which register themselves.
	"github.com/ayuilos/myaoi/locales"
)

//go:embed resources/tray-template.png
var trayTemplatePNG []byte

//go:embed resources/tray-color.png
var trayColorPNG []byte

type mygoSecretStore struct{}

func (mygoSecretStore) Get(key string) ([]byte, error)        { return mygo.Secrets.Get(key) }
func (mygoSecretStore) Set(key string, value []byte) error    { return mygo.Secrets.Set(key, value) }

// secretBacking is the OS credential store in production. Isolated e2e runs
// and mygo's binding-generation mode replace it with memory secrets, so an
// unsigned development binary never blocks first launch on a keychain prompt.
var secretBacking core.SecretStore = mygoSecretStore{}

type aiLocaleJobState struct {
	Busy         bool
	Tag          string
	Name         string
	Status       string
	StatusErr    bool
	DoneKeys     int
	TotalKeys    int
	Batch        int
	TotalBatches int
	ApplyTag     string
	Completed    bool
	NeedsRestart bool
}

type app struct {
	kernel              core.Admin
	unsubscribe         func()
	copyItem            *mygo.MenuItem
	panelBeforeSettings bool
	desk                desktop
	clip                clipboard

	panel          *panel
	panelWin       *mygo.Window
	panelWinAtomic atomic.Pointer[mygo.Window]
	settingsWin    *mygo.Window
	settings    *settingsState
	historyWin  *mygo.Window
	history     *historyState
	onboardWin  *mygo.Window
	trigger          *trigger
	captureHUD       *captureHUD
	captureOverlay   *captureOverlay
	island           *dynamicIsland
	updater          *appUpdater
	tts              *ttsController
	lastPanelDisplay mygo.Display
	tray             *mygo.Tray

	// panelKeys and ocrKeys are the global shortcuts registered.
	panelKeys, ocrKeys string
	quitting             bool
	stopMouse            func()
	stopExternalTouch    func()
	captureCancel        context.CancelFunc
	captureGen           uint64
	summonMu             sync.Mutex
	summonGen            uint64
	summonActive         bool
	summonCancel         context.CancelFunc
	dataDir              string
	ipcMu                sync.Mutex
	ipcServer            *ipc.Server
	localeMu             sync.Mutex
	pendingLocaleRestart map[string]bool
	localeJob            aiLocaleJobState
	localeJobGen         uint64
	localeJobCancel      context.CancelFunc
	localeJobSubs        map[int]func(aiLocaleJobState, bool)
	localeJobNextSub     int
	appIconMu            sync.RWMutex
	appIconCache         map[string]*ui.Bitmap

	// Seams, which tests replace.
	hide            func()
	show            func()
	showInactive    func()
	showCaptureHUD  func(activeFlowID string, flows []core.Flow)
	hideCaptureHUD  func()
	visible         func() bool
	openSettings    func(tab int, template string)
	openHistory     func()
	registerKeys    func() []string
	loginState      func() bool
	setLogin        func(bool) error
	screenAllowed   func() bool
	guidePermission func(permissionflow.Permission)
	localeState     func() string
	chosenLocale    func() string
	setLocale       func(string)
	relaunch        func()
	pickAppPaths    func(parent *mygo.Window) []string
	lastPanelWidth  int
	lastPanelHeight int
	lastTrayIconKey string
	setPanelHeight  func(int)

	// Panel drag-position persistence and programmatic-move suppression.
	suppressPanelMove int
	lastProgPosX      int
	lastProgPosY      int
	hasProgPos        bool
	liveCustomPos     bool
	livePosX             int
	livePosY             int
	posSaveTimer         *time.Timer
	posAnimTimer         *time.Timer
	posAnimGen           uint64
	posAnimCooldownUntil time.Time
	lastPanelShowAt      time.Time
	checkUpdates         func()
	openUpdater          func()
	autoChecks           func() bool
	setAutoChecks        func(bool)
	autoDownloads        func() bool
	setAutoDownloads     func(bool)
	availableUpdate      func() string
	setPrereleases       func(bool)
	onUpdaterChange      func(func()) func()
	offUpdaterTrayChange func()
}

func newApp(kernel core.Admin, d desktop, cb clipboard) *app {
	a := &app{
		kernel:               kernel,
		desk:                 d,
		clip:                 cb,
		pendingLocaleRestart: make(map[string]bool),
	}
	snap := kernel.Snapshot()
	a.liveCustomPos = snap.Config.PanelCustomPos
	a.livePosX = snap.Config.PanelPosX
	a.livePosY = snap.Config.PanelPosY
	a.panel = newPanel(snap.Config)
	a.tts = newTTSController(a, nil)
	a.panel.sync(a, snap)
	a.hide = func() {
		a.lastPanelShowAt = time.Time{}
		a.stopPanelPosAnim()
		a.cancelSummon()
		if a.panel != nil {
			a.panel.resetQROnHide()
		}
		a.panelWin.Hide()
		if a.island != nil {
			a.island.setPanelVisible(false)
		}
	}
	a.show = a.showPanel
	a.showInactive = a.showPanelInactive
	// A panel left behind another app shows again rather than hides.
	a.visible = func() bool { return a.panelWin.IsVisible() && a.panelWin.IsFocused() }
	a.openSettings = func(tab int, template string) {
		a.panelBeforeSettings = a.panelShown()
		a.hide()
		a.showSettingsWith(tab, template)
	}
	a.openHistory = func() {
		a.hide()
		a.showHistory()
	}
	a.registerKeys = a.registerShortcuts
	a.loginState = mygo.App.OpenAtLogin
	a.setLogin = mygo.App.SetOpenAtLogin
	a.screenAllowed = func() bool {
		if runtime.GOOS != "darwin" {
			return true
		}
		return permissionflow.Allowed(permissionflow.ScreenRecording)
	}
	a.guidePermission = func(p permissionflow.Permission) {
		go permissionflow.Guide(context.Background(), p, permissionflow.GuideOptions{Name: "Myaoi"})
	}
	a.localeState = mygo.App.Locale
	a.chosenLocale = mygo.App.ChosenLocale
	a.setLocale = mygo.App.SetLocale
	a.relaunch = func() { mygo.App.Relaunch() }
	switch runtime.GOOS {
	case "darwin":
		a.pickAppPaths = func(parent *mygo.Window) []string {
			// Omit Filters: macOS UTType.typeWithFilenameExtension("app") defaults
			// to conformingTo: UTTypeData, which mismatches .app packages
			// (com.apple.application-bundle / public.directory) and grays out every app.
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:      parent,
				Title:       locales.AdvancedBlocklistPickTitle(),
				DefaultPath: "/Applications",
				Multiple:    true,
			})
			if err != nil {
				return nil
			}
			return paths
		}
	case "linux":
		a.pickAppPaths = func(parent *mygo.Window) []string {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:      parent,
				Title:       locales.AdvancedBlocklistPickTitle(),
				DefaultPath: "/usr/share/applications",
				Multiple:    true,
			})
			if err != nil {
				return nil
			}
			return paths
		}
	case "windows":
		a.pickAppPaths = func(parent *mygo.Window) []string {
			defaultDir := os.Getenv("ProgramFiles")
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:      parent,
				Title:       locales.AdvancedBlocklistPickTitle(),
				DefaultPath: defaultDir,
				Filters:     []mygo.FileFilter{{Name: "Applications", Extensions: []string{"exe"}}},
				Multiple:    true,
			})
			if err != nil {
				return nil
			}
			return paths
		}
	}
	a.copyItem = a.newCopyItem()
	a.unsubscribe = kernel.Subscribe(a.coreChanged)
	return a
}

func (a *app) markLocalePendingRestart(tag string) {
	a.localeMu.Lock()
	if a.pendingLocaleRestart == nil {
		a.pendingLocaleRestart = make(map[string]bool)
	}
	a.pendingLocaleRestart[tag] = true
	a.localeMu.Unlock()
}

func (a *app) clearLocalePendingRestart(tag string) {
	a.localeMu.Lock()
	delete(a.pendingLocaleRestart, tag)
	a.localeMu.Unlock()
}

func (a *app) snapshotPendingLocaleRestart() map[string]bool {
	a.localeMu.Lock()
	defer a.localeMu.Unlock()
	if len(a.pendingLocaleRestart) == 0 {
		return nil
	}
	out := make(map[string]bool, len(a.pendingLocaleRestart))
	for k, v := range a.pendingLocaleRestart {
		out[k] = v
	}
	return out
}

// refreshLocaleChrome updates non-reactive native chrome (window titles, menus,
// tray) and re-syncs localized flow display copies after a locale change.
func (a *app) refreshLocaleChrome() {
	if a.panelWin != nil && !a.panelWin.IsDestroyed() {
		a.panelWin.SetTitle(appName())
	}
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		a.settingsWin.SetTitle(locales.SettingsWindowTitle(appName()))
	}
	if a.historyWin != nil && !a.historyWin.IsDestroyed() {
		a.historyWin.SetTitle(locales.HistoryWindowTitle(appName()))
	}
	if a.onboardWin != nil && !a.onboardWin.IsDestroyed() {
		a.onboardWin.SetTitle(locales.OnboardWindowTitle(appName()))
	}
	if a.island != nil && a.island.win != nil && !a.island.win.IsDestroyed() {
		a.island.win.SetTitle(appName())
	}
	if a.updater != nil {
		a.updater.refreshLocaleChrome()
	}
	if a.panelWin != nil {
		a.copyItem = a.newCopyItem()
		a.syncCopyMenuItem()
		a.setUpAppMenu()
	}
	a.updateTray()
	snap := a.kernel.Snapshot()
	if a.panel != nil {
		a.onPanel(func() { a.panel.sync(a, snap) })
	}
	if a.settings != nil {
		if a.settingsWin != nil {
			a.settingsWin.Update(func() { a.settings.sync(a, snap) })
		} else if a.settings.post != nil {
			a.settings.post(func() { a.settings.sync(a, snap) })
		} else {
			a.settings.sync(a, snap)
		}
	}
}

// config is the current deeply copied core configuration.
func (a *app) config() config { return a.kernel.Snapshot().Config }

// workspace is the safe execution surface the panel and template UI use.
func (a *app) workspace() core.Workspace { return a.kernel }

// keysText writes an accelerator as the platform does: "⌥M" on a Mac.
func keysText(accel string) string {
	if k, err := ui.ParseKeyShortcut(accel); err == nil && !k.IsZero() {
		return k.String()
	}
	return accel
}

// coreChanged queues core broadcasts on the UI thread of each window. The
// snapshot passed by the core is deliberately not captured: by the time the
// queued callback runs, a newer mutation may already have landed, and applying
// the stale one would make consecutive edits appear to bounce back.
func (a *app) coreChanged(snap core.Snapshot) {
	if pw := a.panelWinAtomic.Load(); pw != nil && !pw.IsDestroyed() {
		pw.Update(func() {
			latest := a.kernel.Snapshot()
			a.applyPanelSnapshot(latest)
			if sw := a.settingsWin; sw != nil && !sw.IsDestroyed() {
				sw.Update(func() {
					sSnap := a.kernel.Snapshot()
					a.applySettingsSnapshot(sSnap)
					applyConfigTheme(sSnap.Config)
				})
			}
			if hw, hs := a.historyWin, a.history; hw != nil && !hw.IsDestroyed() && hs != nil {
				hw.Update(func() {
					if a.historyWin == hw && !hw.IsDestroyed() && a.history == hs {
						hs.refresh(a)
					}
				})
			}
			a.syncWindowThemes(latest.Config)
		})
		return
	}

	var panelPost, settingsPost func(func())
	if a.panel != nil && a.panel.post != nil {
		panelPost = a.panel.post
	}
	if a.settings != nil && a.settings.post != nil {
		settingsPost = a.settings.post
	}

	switch {
	case panelPost != nil:
		panelPost(func() { a.applyPanelSnapshot(a.kernel.Snapshot()) })
	case settingsPost != nil:
		// A headless settings-only test still needs shell-level mouse/tray
		// reconciliation; production always has the panel as well.
		settingsPost(func() { a.applyPanelSnapshot(a.kernel.Snapshot()) })
	default:
		a.applyPanelSnapshot(a.kernel.Snapshot())
	}
	if settingsPost != nil {
		settingsPost(func() { a.applySettingsSnapshot(a.kernel.Snapshot()) })
	} else if panelPost == nil {
		a.applySettingsSnapshot(a.kernel.Snapshot())
	}
}

// syncWindowThemes applies an appearance change inside every real window.
// Unlike the headless tester paths, a window update has a ui.Context, so
// applyConfigTheme is safe there; a window closed before the update runs is
// left alone.
func (a *app) syncWindowThemes(cfg core.Config) {
	mygo.Theme.SetSource(themeSourceFor(cfg.Theme))
	wins := []*mygo.Window{a.panelWin, a.settingsWin, a.historyWin, a.onboardWin}
	if a.trigger != nil && a.trigger.win != nil {
		wins = append(wins, a.trigger.win)
	}
	if a.captureHUD != nil {
		wins = append(wins, a.captureHUD.hudWin, a.captureHUD.frameWin)
	}
	if a.island != nil && a.island.win != nil {
		a.island.syncTheme(cfg)
	}
	if a.updater != nil {
		a.updater.syncTheme(cfg)
	}
	for _, w := range wins {
		if w == nil {
			continue
		}
		w := w
		w.Update(func() {
			if !w.IsDestroyed() {
				applyConfigTheme(cfg)
			}
		})
	}
}

// syncPanelWindowChrome hot-swaps native glass material, Liquid Glass tint,
// window opacity, and panel width on the live panel & capture HUD windows.
func (a *app) syncPanelWindowChrome(cfg core.Config) {
	if a.panelWin != nil && !a.panelWin.IsDestroyed() {
		a.panelWin.SetVibrancy(panelVibrancyFor(runtime.GOOS, cfg.GlassMaterial))
		_ = a.panelWin.SetVibrancyTint(panelVibrancyTintFor(cfg))
		a.panelWin.SetOpacity(core.NormalizeWindowOpacity(cfg.WindowOpacity))
		wantW := panelWidthForMode(cfg.PanelWidthMode)
		if wantW != a.lastPanelWidth {
			a.stopPanelPosAnim()
			oldW := a.lastPanelWidth
			if oldW <= 0 {
				oldW = panelWidth
			}
			a.lastPanelWidth = wantW
			h := a.lastPanelHeight
			if h <= 0 {
				h = panelHeightCompact
			}
			a.withSuppressedPanelMove(func() {
				a.panelWin.SetSize(wantW, h)
				if a.panelWin.IsVisible() {
					b := a.panelWin.Bounds()
					nx := b.X + (oldW-wantW)/2
					a.lastProgPosX, a.lastProgPosY, a.hasProgPos = nx, b.Y, true
					a.panelWin.SetPosition(nx, b.Y)
				}
			})
		}
	}
	if a.captureHUD != nil && a.captureHUD.hudWin != nil && !a.captureHUD.hudWin.IsDestroyed() {
		if runtime.GOOS != "windows" {
			a.captureHUD.hudWin.SetVibrancy(panelVibrancyFor(runtime.GOOS, cfg.GlassMaterial))
			_ = a.captureHUD.hudWin.SetVibrancyTint(panelVibrancyTintFor(cfg))
		}
		mat := core.NormalizeGlassMaterial(cfg.GlassMaterial)
		frost := core.NormalizeGlassFrost(cfg.GlassFrost)
		a.captureHUD.hudWin.Update(func() {
			if !a.captureHUD.hudWin.IsDestroyed() {
				a.captureHUD.glassMaterial.Set(mat)
				a.captureHUD.glassFrost.Set(frost)
			}
		})
	}
}

// applyPanelSnapshot brings the panel and shell chrome in line with the
// latest core state. It must run on the panel's UI thread.
func (a *app) applyPanelSnapshot(snap core.Snapshot) {
	if !snap.Config.PanelCustomPos && a.posSaveTimer == nil {
		a.liveCustomPos = false
	}
	if a.panel != nil {
		a.panel.sync(a, snap)
	}
	if a.island != nil {
		a.island.syncConfig(snap.Config.DynamicIslandMode, snap.Config.DynamicIslandAlwaysShow)
		a.island.syncTheme(snap.Config)
	}
	a.syncPanelWindowChrome(snap.Config)
	a.setUpMouse()
	a.updateTray()
	a.syncIPCServer()
}

func (a *app) syncIPCServer() {
	a.ipcMu.Lock()
	defer a.ipcMu.Unlock()
	cfg := a.config()
	sockPath := strings.TrimSpace(os.Getenv("MYAOI_SOCK"))
	if sockPath == "" && a.dataDir != "" {
		sockPath = ipc.DefaultSocketPath(a.dataDir)
	}
	if !cfg.ExternalAPIEnabled || sockPath == "" {
		if a.ipcServer != nil {
			_ = a.ipcServer.Close()
			a.ipcServer = nil
		}
		return
	}
	if a.ipcServer != nil && a.ipcServer.SocketPath() == sockPath {
		return
	}
	if a.ipcServer != nil {
		_ = a.ipcServer.Close()
		a.ipcServer = nil
	}
	srv := ipc.NewServerWithDesktop(a.workspace(), sockPath, a)
	if err := srv.Start(); err != nil {
		log.Printf("ipc socket %s: %v", sockPath, err)
		return
	}
	a.ipcServer = srv
}

func (a *app) stopIPCServer() {
	a.ipcMu.Lock()
	srv := a.ipcServer
	a.ipcServer = nil
	a.ipcMu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

// OpenPanel implements ipc.DesktopBridge, populating and showing the main panel
// on the UI thread for human review without ever synthesizing paste into other apps.
func (a *app) OpenPanel(ctx context.Context, req ipc.DesktopOpenReq) (ipc.DesktopOpenResp, error) {
	if a.quitting {
		return ipc.DesktopOpenResp{}, errors.New("喵译正在退出")
	}
	type result struct {
		resp ipc.DesktopOpenResp
		err  error
	}
	done := make(chan result, 1)
	a.onPanel(func() {
		if a.quitting || (a.panelWin != nil && a.panelWin.IsDestroyed()) {
			done <- result{err: errors.New("主面板当前不可用")}
			return
		}
		a.cancelSummon()
		if req.TargetLang != "" {
			a.panel.target.Set(req.TargetLang)
		}
		if req.SlotID != "" {
			sl, _, ok := a.panel.slotByIDPeek(req.SlotID)
			if !ok {
				done <- result{err: fmt.Errorf("面板功能区 %q 不存在", req.SlotID)}
				return
			}
			a.panel.clearEphemeral()
			a.panel.activateSlotState(sl.ID, false)
		} else if req.FlowID != "" {
			if pinned, hasPinned := a.panel.findPinnedSlotForFlow(req.FlowID); hasPinned {
				a.panel.clearEphemeral()
				a.panel.activateSlotState(pinned.ID, false)
				if a.panel.slotAllowsOCRSwap(pinned, false) && flowIsImage(a.panel.flows.Peek(), req.FlowID) {
					a.panel.ocrFlowID.Set(req.FlowID)
					if name := flowNameByID(a.panel.flows.Peek(), req.FlowID); name != "" {
						a.panel.ocrFlowName.Set(name)
					}
				}
			} else {
				a.panel.enterEphemeral(req.FlowID, "CLI")
			}
		}
		if req.Text != "" {
			a.panel.source = core.SourceContext{AppName: "CLI / MCP", Origin: core.OriginExternal}
			a.panel.input.Set(req.Text)
			a.panel.fromSelection.Set(false)
			a.panel.err.Set("")
			a.panel.sourceOpen.Set(true)
			a.panel.sourceAppName.Set("CLI / MCP")
			a.panel.suggestedFlows.Set(nil)
			a.panel.saveActiveSession()
		}
		a.show()
		activeSlotID := a.panel.activeSlotID.Peek()
		if a.panel.ephemeralFlowID.Peek() != "" {
			activeSlotID = ephemeralSlotID
		}
		af, _ := a.panel.activeFlowPeek()
		if req.Run && strings.TrimSpace(a.panel.input.Peek()) != "" {
			a.run()
		}
		done <- result{resp: ipc.DesktopOpenResp{
			Opened:       true,
			ActiveSlotID: activeSlotID,
			FlowID:       af.ID,
		}}
	})
	select {
	case r := <-done:
		return r.resp, r.err
	case <-ctx.Done():
		return ipc.DesktopOpenResp{}, ctx.Err()
	}
}

// CaptureRegion implements ipc.DesktopBridge, launching interactive screen
// region capture and returning the captured PNG bytes to the IPC caller.
func (a *app) CaptureRegion(ctx context.Context, preferredFlowID string) ([]byte, string, bool, error) {
	if a.quitting {
		return nil, "", false, errors.New("喵译正在退出")
	}
	type prep struct {
		capCtx           context.Context
		capCancel        context.CancelFunc
		capGen           uint64
		wasVisible       bool
		resolvedFlowID   string
		hudFlows         []core.Flow
		dc               displayCapturer
		useFreezeOverlay bool
		err              error
	}
	prepCh := make(chan prep, 1)
	a.onPanel(func() {
		if a.quitting || (a.panelWin != nil && a.panelWin.IsDestroyed()) {
			prepCh <- prep{err: errors.New("主面板当前不可用")}
			return
		}
		if a.captureCancel != nil {
			a.captureCancel()
		}
		capCtx, capCancel := context.WithCancel(ctx)
		a.captureCancel = capCancel
		a.captureGen++
		capGen := a.captureGen
		if a.island != nil {
			a.island.setCaptureActive(true)
		}
		wasVisible := a.panelShown()
		a.hide()

		var initialSlot core.PanelSlot
		if sl, _, ok := a.panel.findScreenshotSlot(); ok {
			initialSlot = sl
		}
		resolvedFlow := a.resolveCaptureFlow(initialSlot, preferredFlowID)
		hudFlows := a.imageFlowsForHUD(resolvedFlow)
		dc, useFreezeOverlay := a.desk.(displayCapturer)
		if useFreezeOverlay {
			if checker, ok := a.desk.(screenCaptureAccessChecker); ok && !checker.hasScreenCaptureAccess() {
				useFreezeOverlay = false
			}
		}
		if !useFreezeOverlay || a.captureOverlay == nil {
			if a.showCaptureHUD != nil {
				a.showCaptureHUD(resolvedFlow.ID, hudFlows)
			}
		} else if a.hideCaptureHUD != nil {
			a.hideCaptureHUD()
		}
		prepCh <- prep{
			capCtx:           capCtx,
			capCancel:        capCancel,
			capGen:           capGen,
			wasVisible:       wasVisible,
			resolvedFlowID:   resolvedFlow.ID,
			hudFlows:         hudFlows,
			dc:               dc,
			useFreezeOverlay: useFreezeOverlay,
		}
	})

	var p prep
	select {
	case p = <-prepCh:
	case <-ctx.Done():
		return nil, "", true, ctx.Err()
	}
	if p.err != nil {
		return nil, "", false, p.err
	}
	defer p.capCancel()

	var (
		img          []byte
		chosenFlowID = p.resolvedFlowID
		err          error
	)
	if p.wasVisible {
		timer := time.NewTimer(140 * time.Millisecond)
		select {
		case <-p.capCtx.Done():
			timer.Stop()
			err = errCaptureCanceled
		case <-timer.C:
		}
	}
	if err == nil && p.capCtx.Err() != nil {
		err = errCaptureCanceled
	}
	var directCopyCode *core.Barcode
	if err == nil {
		if p.useFreezeOverlay && a.captureOverlay != nil {
			outcome := a.captureOverlay.runOutcome(p.capCtx, p.dc, p.resolvedFlowID, p.hudFlows)
			img, chosenFlowID, err = outcome.png, outcome.flowID, outcome.err
			if err == nil && outcome.action == captureActionCopyQR && outcome.directCode != nil {
				bc := *outcome.directCode
				directCopyCode = &bc
			}
			if errors.Is(err, errFreezeCaptureUnavailable) && p.capCtx.Err() == nil {
				if a.showCaptureHUD != nil {
					a.onPanel(func() {
						if a.captureGen == p.capGen && !a.quitting {
							a.showCaptureHUD(p.resolvedFlowID, p.hudFlows)
						}
					})
				}
				chosenFlowID = p.resolvedFlowID
				img, err = a.desk.captureRegion(p.capCtx)
			}
		} else {
			img, err = a.desk.captureRegion(p.capCtx)
		}
	}
	if chosenFlowID == "" {
		chosenFlowID = p.resolvedFlowID
	}

	canceled := errors.Is(err, errCaptureCanceled) || (err != nil && errors.Is(p.capCtx.Err(), context.Canceled) && ctx.Err() == nil)
	cleanDone := make(chan struct{}, 1)
	a.onPanel(func() {
		if a.captureGen == p.capGen {
			if a.hideCaptureHUD != nil {
				a.hideCaptureHUD()
			}
			if a.island != nil {
				a.island.setCaptureActive(false)
			}
			if directCopyCode != nil {
				copyVal, toastTitle, toastSummary := quickCopyForBarcode(*directCopyCode)
				if copyVal != "" && a.clip != nil {
					_ = a.clip.Write(transfer.TextData(copyVal))
				}
				if a.island != nil {
					a.island.onQRQuickCopied(toastTitle, toastSummary, copyVal)
				}
			}
			if canceled && p.wasVisible && !a.quitting {
				a.show()
			}
		}
		cleanDone <- struct{}{}
	})
	select {
	case <-cleanDone:
	case <-time.After(2 * time.Second):
	}
	if canceled {
		return nil, chosenFlowID, true, nil
	}
	if err != nil {
		return nil, chosenFlowID, false, err
	}
	return img, chosenFlowID, false, nil
}

// applySettingsSnapshot brings the settings window in line with the latest
// core state. It must run on the settings window's UI thread.
func (a *app) applySettingsSnapshot(snap core.Snapshot) {
	if a.settings != nil {
		a.settings.sync(a, snap)
	}
}

// applyPanelHeight resizes the panel window vertically while keeping its
// top-left corner anchored (Spotlight-style downward expansion).
func (a *app) applyPanelHeight(h int) {
	w := panelWidthForMode(a.config().PanelWidthMode)
	if h <= 0 || (h == a.lastPanelHeight && w == a.lastPanelWidth) {
		return
	}
	a.lastPanelWidth = w
	a.lastPanelHeight = h
	if a.setPanelHeight != nil {
		a.setPanelHeight(h)
	}
	if a.panelWin != nil && !a.panelWin.IsDestroyed() {
		a.withSuppressedPanelMove(func() {
			a.panelWin.SetSize(w, h)
		})
	}
}

func (a *app) withSuppressedPanelMove(fn func()) {
	a.suppressPanelMove++
	defer func() { a.suppressPanelMove-- }()
	fn()
}

func rectContainsPoint(r mygo.Rectangle, x, y int) bool {
	return r.Width > 0 && r.Height > 0 && x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// resolvePanelPosition returns the panel's target top-left coordinate and
// display. When custom position is saved, it restores that coordinate on its
// display (clamped inside WorkArea so unplugged monitors or height changes
// never strand the panel off-screen); otherwise it centers near the upper
// quarter of the display containing the cursor.
func resolvePanelPosition(custom bool, posX, posY, w, h int, cursorDisp mygo.Display, displays []mygo.Display) (x, y int, disp mygo.Display) {
	if !custom {
		y = cursorDisp.WorkArea.Y + max(56, (cursorDisp.WorkArea.Height-panelHeight)/4)
		return cursorDisp.WorkArea.X + (cursorDisp.WorkArea.Width-w)/2, y, cursorDisp
	}
	disp = cursorDisp
	cx, cy := posX+w/2, posY+24
	found := false
	for _, d := range displays {
		if rectContainsPoint(d.WorkArea, cx, cy) || rectContainsPoint(d.Bounds, cx, cy) {
			disp = d
			found = true
			break
		}
	}
	if !found && len(displays) > 0 {
		bestDist := int64(1 << 62)
		for _, d := range displays {
			dcx := d.WorkArea.X + d.WorkArea.Width/2
			dcy := d.WorkArea.Y + d.WorkArea.Height/2
			dx := int64(cx - dcx)
			dy := int64(cy - dcy)
			if dist := dx*dx + dy*dy; dist < bestDist {
				bestDist = dist
				disp = d
			}
		}
	}
	wa := disp.WorkArea
	if wa.Width <= 0 || wa.Height <= 0 {
		wa = disp.Bounds
	}
	effH := max(h, panelHeightCompact)
	if wa.Height > 0 && effH > wa.Height {
		effH = wa.Height
	}
	x = clampInt(posX, wa.X, wa.X+wa.Width-w)
	y = clampInt(posY, wa.Y, wa.Y+wa.Height-effH)
	return x, y, disp
}

// positionPanel restores the user's saved dragged position (clamped to visible
// work area) or centers the panel near the upper quarter of the pointer's
// display when no custom position is saved.
func (a *app) positionPanel() {
	a.stopPanelPosAnim()
	cursorDisp := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	displays := mygo.Screen.Displays()
	w, h := a.panelWin.Size()
	if w <= 0 {
		w = panelWidthForMode(a.config().PanelWidthMode)
	}
	if h <= 0 {
		h = panelHeightCompact
	}
	x, y, disp := resolvePanelPosition(a.liveCustomPos, a.livePosX, a.livePosY, w, h, cursorDisp, displays)
	a.lastPanelDisplay = disp
	a.withSuppressedPanelMove(func() {
		a.lastProgPosX, a.lastProgPosY, a.hasProgPos = x, y, true
		a.panelWin.SetPosition(x, y)
	})
}

func (a *app) handlePanelMoved() {
	if a.quitting || a.panelWin == nil || a.panelWin.IsDestroyed() || !a.panelWin.IsVisible() || a.suppressPanelMove > 0 || a.posAnimTimer != nil {
		return
	}
	if !a.posAnimCooldownUntil.IsZero() && time.Now().Before(a.posAnimCooldownUntil) {
		return
	}
	x, y := a.panelWin.Position()
	if a.hasProgPos {
		dx, dy := x-a.lastProgPosX, y-a.lastProgPosY
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx < 2 && dy < 2 {
			return
		}
	}
	a.liveCustomPos = true
	a.livePosX = x
	a.livePosY = y
	a.hasProgPos = false
	a.lastPanelDisplay = mygo.Screen.DisplayNearestPoint(mygo.Point{X: x, Y: y})
	if a.posSaveTimer != nil {
		a.posSaveTimer.Stop()
	}
	saveX, saveY := x, y
	a.posSaveTimer = time.AfterFunc(250*time.Millisecond, func() {
		a.onPanel(func() {
			a.posSaveTimer = nil
			if !a.quitting && a.liveCustomPos && a.livePosX == saveX && a.livePosY == saveY {
				_ = a.kernel.SetPanelPosition(true, saveX, saveY)
			}
		})
	})
}

func (a *app) panelShown() bool {
	if a.panelWin != nil && !a.panelWin.IsDestroyed() {
		return a.panelWin.IsVisible()
	}
	return a.visible()
}

func easePanelReset(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return 1 - math.Pow(1-t, 4.5)
}

func panelResetAnimDuration(motionStyle string, dx, dy int) time.Duration {
	dist := math.Hypot(float64(dx), float64(dy))
	if dist < 2 {
		return 0
	}
	switch core.NormalizeMotionStyle(motionStyle) {
	case core.MotionStyleOff:
		return 0
	case core.MotionStyleMinimal:
		return 150 * time.Millisecond
	default:
		ms := 190.0 + min(dist*0.14, 90.0)
		return time.Duration(math.Round(ms)) * time.Millisecond
	}
}

func (a *app) stopPanelPosAnim() {
	a.posAnimGen++
	if a.posAnimTimer != nil {
		a.posAnimTimer.Stop()
		a.posAnimTimer = nil
		a.posAnimCooldownUntil = time.Now().Add(40 * time.Millisecond)
	}
}

func (a *app) beginPanelTouchDrag() {
	a.stopPanelPosAnim()
	a.posAnimCooldownUntil = time.Time{}
}

func (a *app) animatePanelTo(startX, startY, targetX, targetY int, dur time.Duration) {
	a.stopPanelPosAnim()
	gen := a.posAnimGen
	started := time.Now()
	const frameInterval = 8 * time.Millisecond

	var step func()
	step = func() {
		if a.quitting || a.posAnimGen != gen || a.panelWin == nil || a.panelWin.IsDestroyed() || !a.panelWin.IsVisible() {
			if a.posAnimGen == gen {
				a.posAnimTimer = nil
			}
			return
		}
		elapsed := time.Since(started)
		if elapsed >= dur {
			a.posAnimTimer = nil
			a.posAnimCooldownUntil = time.Now().Add(40 * time.Millisecond)
			a.withSuppressedPanelMove(func() {
				a.lastProgPosX, a.lastProgPosY, a.hasProgPos = targetX, targetY, true
				a.panelWin.SetPosition(targetX, targetY)
			})
			return
		}
		p := easePanelReset(float64(elapsed) / float64(dur))
		nx := startX + int(math.Round(float64(targetX-startX)*p))
		ny := startY + int(math.Round(float64(targetY-startY)*p))
		a.withSuppressedPanelMove(func() {
			a.lastProgPosX, a.lastProgPosY, a.hasProgPos = nx, ny, true
			a.panelWin.SetPosition(nx, ny)
		})
		a.posAnimTimer = time.AfterFunc(frameInterval, func() {
			a.onPanel(step)
		})
	}
	a.posAnimTimer = time.AfterFunc(frameInterval, func() {
		a.onPanel(step)
	})
}

func (a *app) resetPanelPosition() {
	a.stopPanelPosAnim()
	if a.posSaveTimer != nil {
		a.posSaveTimer.Stop()
		a.posSaveTimer = nil
	}
	a.liveCustomPos = false
	a.livePosX = 0
	a.livePosY = 0
	_ = a.kernel.SetPanelPosition(false, 0, 0)
	if a.panelWin == nil || a.panelWin.IsDestroyed() {
		return
	}
	if !a.panelWin.IsVisible() {
		a.positionPanel()
		return
	}
	cursorDisp := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	displays := mygo.Screen.Displays()
	w, h := a.panelWin.Size()
	if w <= 0 {
		w = panelWidthForMode(a.config().PanelWidthMode)
	}
	if h <= 0 {
		h = panelHeightCompact
	}
	targetX, targetY, disp := resolvePanelPosition(false, 0, 0, w, h, cursorDisp, displays)
	a.lastPanelDisplay = disp
	startX, startY := a.panelWin.Position()
	dur := panelResetAnimDuration(a.config().MotionStyle, targetX-startX, targetY-startY)
	if dur <= 0 {
		a.withSuppressedPanelMove(func() {
			a.lastProgPosX, a.lastProgPosY, a.hasProgPos = targetX, targetY, true
			a.panelWin.SetPosition(targetX, targetY)
		})
		return
	}
	a.animatePanelTo(startX, startY, targetX, targetY, dur)
}

func (a *app) setPanelPinned(v bool) {
	if a.panel != nil && a.panel.pinned != nil {
		a.panel.pinned.Set(v)
	}
	// panelWin is created with Panel: true, which in MyGo must always keep
	// AlwaysOnTop = true (NSFloatingWindowLevel on macOS, WS_EX_TOPMOST on
	// Windows) so a non-activating LSUIElement panel floats above the active
	// app's windows. Calling SetAlwaysOnTop(false) drops panelWin to
	// NSNormalWindowLevel and causes subsequent summons to flash and vanish
	// behind the frontmost app. Pinning only controls whether OnBlur hides it.
	if v && a.panelWin != nil && !a.panelWin.IsDestroyed() {
		a.panelWin.SetAlwaysOnTop(true)
	}
}

func (a *app) togglePanelPin() {
	if a.panel == nil || a.panel.pinned == nil {
		return
	}
	a.setPanelPinned(!a.panel.pinned.Peek())
}

func (a *app) isSpeaking() bool {
	return a.tts != nil && a.tts.isSpeaking()
}

func (a *app) stopTTS() {
	if a.tts != nil {
		a.tts.stop()
	}
}

func (a *app) speakText(target, text string) {
	if a.tts == nil || strings.TrimSpace(text) == "" {
		return
	}
	_ = a.tts.start(context.Background(), speakOptions{
		Target: target,
		Text:   text,
	})
}

func (a *app) toggleSpeakTarget(target, text string) {
	if a.tts == nil {
		return
	}
	if a.tts.activeTarget() == target {
		a.tts.stop()
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	_ = a.tts.start(context.Background(), speakOptions{
		Target: target,
		Text:   text,
	})
}

func (a *app) toggleSpeakResult() {
	if a.panel == nil {
		return
	}
	if a.panel.historyOpen.Peek() {
		if e, ok := a.selectedQuickHistoryPeek(); ok {
			a.toggleSpeakTarget("qhist:out:"+e.ID, speakableHistoryText(e.OutputText))
		}
		return
	}
	if a.panel.listShownPeek() {
		return
	}
	if a.tts != nil && isFlowSpeakTarget(a.tts.activeTarget()) {
		a.tts.stop()
		return
	}
	o := a.panel.outputs.Peek()[a.panel.keyPeek()]
	if len(o.branches) > 1 {
		idx := min(max(a.panel.activeBranch.Peek(), 0), len(o.branches)-1)
		b := o.branches[idx]
		a.toggleSpeakTarget("branch:"+b.id, b.text)
		return
	}
	a.toggleSpeakTarget("result", a.panel.result.Peek())
}

func (a *app) toggleSpeakSource() {
	if a.panel == nil {
		return
	}
	if a.panel.historyOpen.Peek() {
		if e, ok := a.selectedQuickHistoryPeek(); ok {
			a.toggleSpeakTarget("qhist:src:"+e.ID, speakableHistoryText(e.InputText))
		}
		return
	}
	if a.panel.listShownPeek() {
		return
	}
	a.toggleSpeakTarget("source", a.panel.input.Peek())
}

// Speak implements ipc.SpeechBridge for local CLI / MCP audible playback.
func (a *app) Speak(ctx context.Context, req ipc.TTSReq) (ipc.TTSResp, error) {
	if a.quitting || a.tts == nil {
		return ipc.TTSResp{}, errors.New("语音播放器当前不可用")
	}
	cfg := a.config()
	ttsCfg := cfg.EffectiveTTSSettings()
	eng := strings.TrimSpace(req.Engine)
	if eng == "" {
		eng = ttsCfg.Engine
	}
	eng = core.NormalizeTTSEngine(eng)
	if err := a.tts.start(context.Background(), speakOptions{
		Target:     "external",
		Text:       req.Text,
		Engine:     eng,
		ProviderID: req.ProviderID,
		Model:      req.Model,
		Voice:      req.Voice,
		Rate:       req.Rate,
	}); err != nil {
		return ipc.TTSResp{}, err
	}
	return ipc.TTSResp{
		Spoken:     true,
		Engine:     eng,
		ProviderID: req.ProviderID,
		Model:      req.Model,
		Voice:      req.Voice,
	}, nil
}

// StopSpeech implements ipc.SpeechBridge.
func (a *app) StopSpeech(ctx context.Context) error {
	a.stopTTS()
	return nil
}

// showPanelInactive brings the panel on screen immediately without taking
// keyboard focus from the frontmost app, so AX / Cmd+C selection capture can
// finish in the background while the user already sees the panel.
func (a *app) showPanelInactive() {
	if a.panelWin == nil || a.panelWin.IsDestroyed() {
		return
	}
	a.lastPanelShowAt = time.Now()
	a.positionPanel()
	a.panelWin.ShowInactive()
	if a.island != nil {
		a.island.setPanelVisible(true)
	}
}

// showPanel centers and shows the panel, or focuses it in place if it is
// already visible from showPanelInactive.
func (a *app) showPanel() {
	if a.panelWin == nil || a.panelWin.IsDestroyed() {
		return
	}
	a.lastPanelShowAt = time.Now()
	if !a.panelWin.IsVisible() {
		a.positionPanel()
		a.panelWin.Show()
	} else {
		a.panelWin.Focus()
	}
	activatePanelWindow(a.panelWin)
	a.panelWin.Update(a.panel.focus)
	if a.island != nil {
		a.island.setPanelVisible(true)
	}
}

func (a *app) shouldIgnorePanelBlur(now time.Time) (ignore bool, refocus bool) {
	if a.panel != nil && a.panel.pinned != nil && a.panel.pinned.Peek() {
		return true, false
	}
	if a.summoning() {
		return true, false
	}
	if !a.lastPanelShowAt.IsZero() && now.Sub(a.lastPanelShowAt) < 150*time.Millisecond {
		return true, true
	}
	return false, false
}

// handleExternalTouch runs on the main thread when a direct touch or click
// lands in another application. It closes an unpinned floating panel (matching
// mouse OnBlur) and yields key focus back to the external app even when pinned.
func (a *app) handleExternalTouch() {
	if a.quitting {
		return
	}
	if a.island != nil {
		a.island.onExternalTouch()
	}
	ignore, refocus := a.shouldIgnorePanelBlur(time.Now())
	if refocus {
		return
	}
	yieldPanelKeyFocus(a.panelWin)
	if !ignore && a.panelShown() {
		a.hide()
	}
}

func (a *app) beginSummon() (uint64, context.Context) {
	a.summonMu.Lock()
	if a.summonCancel != nil {
		a.summonCancel()
	}
	a.summonGen++
	gen := a.summonGen
	a.summonActive = true
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	a.summonCancel = cancel
	a.summonMu.Unlock()
	return gen, ctx
}

func (a *app) summonCurrent(gen uint64) bool {
	a.summonMu.Lock()
	defer a.summonMu.Unlock()
	return a.summonActive && a.summonGen == gen
}

func (a *app) finishSummon(gen uint64) {
	a.summonMu.Lock()
	var cancel context.CancelFunc
	if a.summonGen == gen {
		a.summonActive = false
		cancel = a.summonCancel
		a.summonCancel = nil
	}
	a.summonMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *app) cancelSummon() {
	a.summonMu.Lock()
	a.summonGen++
	a.summonActive = false
	cancel := a.summonCancel
	a.summonCancel = nil
	a.summonMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *app) summoning() bool {
	a.summonMu.Lock()
	defer a.summonMu.Unlock()
	return a.summonActive
}

// ownApp reports whether app is Myaoi itself.
func ownApp(app appInfo) bool {
	return strings.HasPrefix(app.ID, "me.ayuilos.myaoi") ||
		strings.EqualFold(app.ID, "com.ayuilos.myaoi") ||
		strings.EqualFold(app.ID, "myaoi") ||
		strings.EqualFold(app.ID, "myaoi.exe") ||
		strings.EqualFold(app.Name, "Myaoi")
}

// summon toggles the panel: shown with the text selected in the app the
// user is in, which it then translates. When PanelShortcutFlowID is configured,
// it dispatches directly to that flow (pinned or unpinned ephemeral mode).
func (a *app) summon() {
	cfg := a.config()
	if cfg.PanelShortcutFlowID != "" {
		a.triggerBoundFlow(cfg.PanelShortcutFlowID, keysText(cfg.PanelShortcut))
		return
	}
	a.summonPanelDefault(cfg)
}

func (a *app) updaterSelectedText() (string, bool) {
	if a.updater == nil {
		return "", false
	}
	return a.updater.activeSelectedText()
}

func (a *app) summonPanelDefault(cfg config) {
	if a.visible() || a.summoning() {
		a.hide()
		return
	}
	if selText, ok := a.updaterSelectedText(); ok {
		a.updater.sendTextToPanel(selText)
		return
	}
	app := a.desk.frontmostApp()
	if ownApp(app) || cfg.Blocked(app) {
		a.show()
		return
	}
	if !a.desk.trusted() {
		a.onPanel(func() {
			a.panel.axMissing.Set(true)
			a.show()
		})
		return
	}
	gen, ctx := a.beginSummon()
	if a.showInactive != nil {
		a.showInactive()
	}
	useClipboard := cfg.ClipboardFallback
	go func() {
		text := readSelection(ctx, a.desk, a.clip, useClipboard)
		if !a.summonCurrent(gen) {
			a.finishSummon(gen)
			return
		}
		a.onPanel(func() {
			if !a.summonCurrent(gen) {
				return
			}
			a.finishSummon(gen)
			a.panel.axMissing.Set(false)
			if strings.TrimSpace(text) != "" {
				// Compare against the selection-accepting slot (not an isolated screenshot tab).
				cur, ok := a.panel.activeSlotPeek()
				acceptsSel := ok && a.panel.slotAcceptsTextSelection(cur) && !(cur.Kind == core.SlotKindLibrary && a.panel.template.Peek() == "")
				var existing string
				if acceptsSel {
					existing = a.panel.input.Peek()
				} else if target, _, found := a.panel.findSlotForSelection(); found {
					existing = a.panel.currentInputOfSlot(target.ID)
				}
				if text != existing || !acceptsSel {
					a.panel.source = core.SourceContext{AppID: app.ID, AppName: app.Name, Origin: core.OriginSelection}
					a.panel.loadSelection(text, true)
					a.panel.sourceAppName.Set(app.Name)
					a.panel.suggestedFlows.Set(a.workspace().SuggestedFlows(a.panel.source, core.MediaText))
				}
				// The answer of a selection the panel already made is
				// simply shown: regenerating it would spend the model
				// for nothing.
				if _, ok := a.panel.outputHere(); !ok {
					a.run()
				}
			}
			a.show()
		})
	}()
}

// triggerOCRShortcut is the global handler for Shortcut 2 (default ⌥⇧M).
// When OCRShortcutFlowID is configured, it dispatches to that flow (image or
// text, pinned or unpinned); otherwise it launches screenshot capture using
// the default OCR flow.
func (a *app) triggerOCRShortcut() {
	cfg := a.config()
	keys := keysText(cfg.OCRShortcut)
	if cfg.OCRShortcutFlowID != "" {
		a.triggerBoundFlow(cfg.OCRShortcutFlowID, keys)
		return
	}
	a.startCaptureWithKey("", "", keys)
}

// triggerBoundFlow runs a flow bound to a global shortcut. Image-input flows
// launch branded screenshot capture; text flows capture selected text with
// instant ShowInactive() summon. Unpinned flows open in the ephemeral shortcut
// pill tab (Option 1A, leftmost in the top bar) without hijacking pinned tabs.
func (a *app) triggerBoundFlow(flowID, shortcutKeys string) {
	cfg := a.config()
	f, ok := flowByID(a.panel.flows.Peek(), flowID)
	if !ok {
		a.summonPanelDefault(cfg)
		return
	}
	pinned, hasPinned := a.panel.findPinnedSlotForFlow(f.ID)
	if core.FlowIsImageInput(f) {
		if hasPinned {
			a.startCaptureWithKey(pinned.ID, f.ID, shortcutKeys)
			return
		}
		a.startCaptureForEphemeral(f.ID, shortcutKeys)
		return
	}

	// Text-input bound flow: toggle hide if already showing this exact target.
	if a.visible() || a.summoning() {
		alreadyThere := (hasPinned && a.panel.ephemeralFlowID.Peek() == "" && a.panel.activeSlotID.Peek() == pinned.ID) ||
			(!hasPinned && a.panel.ephemeralFlowID.Peek() == f.ID)
		if alreadyThere {
			a.hide()
			return
		}
	}

	activateTarget := func(app appInfo, text string) {
		if hasPinned {
			a.panel.activateSlotState(pinned.ID, false)
		} else {
			a.panel.enterEphemeral(f.ID, shortcutKeys)
		}
		if strings.TrimSpace(text) != "" {
			if text != a.panel.input.Peek() {
				a.panel.source = core.SourceContext{AppID: app.ID, AppName: app.Name, Origin: core.OriginSelection}
				a.panel.input.Set(text)
				a.panel.fromSelection.Set(true)
				a.panel.err.Set("")
				a.panel.sourceOpen.Set(false)
				a.panel.saveActiveSession()
				a.panel.sourceAppName.Set(app.Name)
				a.panel.suggestedFlows.Set(a.workspace().SuggestedFlows(a.panel.source, core.MediaText))
			}
			if _, ok := a.panel.outputHere(); !ok {
				a.run()
			}
		}
		a.show()
	}

	if selText, ok := a.updaterSelectedText(); ok {
		a.onPanel(func() {
			activateTarget(appInfo{ID: "me.ayuilos.myaoi", Name: appName()}, selText)
			a.panel.fromSelection.Set(false)
			a.panel.saveActiveSession()
		})
		return
	}
	app := a.desk.frontmostApp()
	if ownApp(app) || cfg.Blocked(app) {
		a.onPanel(func() { activateTarget(app, "") })
		return
	}
	if !a.desk.trusted() {
		a.onPanel(func() {
			a.panel.axMissing.Set(true)
			activateTarget(app, "")
		})
		return
	}
	gen, ctx := a.beginSummon()
	if a.showInactive != nil {
		a.showInactive()
	}
	useClipboard := cfg.ClipboardFallback
	go func() {
		text := readSelection(ctx, a.desk, a.clip, useClipboard)
		if !a.summonCurrent(gen) {
			a.finishSummon(gen)
			return
		}
		a.onPanel(func() {
			if !a.summonCurrent(gen) {
				return
			}
			a.finishSummon(gen)
			a.panel.axMissing.Set(false)
			activateTarget(app, text)
		})
	}()
}

// onPanel runs fn on the main thread with the panel's context current.
func (a *app) onPanel(fn func()) {
	if pw := a.panelWinAtomic.Load(); pw != nil {
		if !pw.IsDestroyed() {
			pw.Update(fn)
		}
		return
	}
	if a.panel != nil && a.panel.post != nil {
		a.panel.post(fn)
	}
}

// startCapture lets the user select an area of the screen and runs the active
// screenshot OCR flow in the target screenshot slot (or ephemeral mode if no
// screenshot slot is pinned to the top bar).
func (a *app) startCapture() { a.startCaptureWithKey("", "", "") }

func (a *app) startCaptureWithFlow(flowID string) {
	a.startCaptureWithKey("", flowID, "")
}

func (a *app) startCaptureForSlot(slotID, flowID string) {
	a.startCaptureWithKey(slotID, flowID, "")
}

func (a *app) startCaptureForEphemeral(flowID, shortcutKeys string) {
	a.startCaptureWithKey(ephemeralSlotID, flowID, shortcutKeys)
}

func (a *app) startCaptureWithKey(slotID, flowID, shortcutKeys string) {
	if a.captureCancel != nil {
		a.captureCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.captureCancel = cancel
	a.captureGen++
	capGen := a.captureGen
	// Keep the Dynamic Island off screen for the whole capture so neither a
	// finished card nor a running pill is baked into the frozen screenshot.
	if a.island != nil {
		a.island.setCaptureActive(true)
	}
	endCapture := func() {
		if a.captureGen == capGen && a.island != nil {
			a.island.setCaptureActive(false)
		}
	}
	// captureCurrent reports, on the UI thread, whether this capture is still
	// the live one: a newer capture, quitting or a destroyed panel window turn
	// every late callback of this one into a no-op.
	captureCurrent := func() bool {
		if a.captureGen != capGen || a.quitting {
			return false
		}
		return a.panelWin == nil || !a.panelWin.IsDestroyed()
	}
	wasVisible := a.panelShown()
	a.hide()

	useEphemeral := slotID == ephemeralSlotID
	resolveSlot := func() (core.PanelSlot, string, bool) {
		if useEphemeral {
			return core.PanelSlot{}, ephemeralSlotID, true
		}
		if slotID != "" {
			if sl, _, ok := a.panel.slotByIDPeek(slotID); ok {
				return sl, slotID, false
			}
		}
		if sl, _, ok := a.panel.findScreenshotSlot(); ok {
			return sl, sl.ID, false
		}
		// No screenshot slot is pinned on the panel: use ephemeral shortcut
		// mode instead of falsely highlighting a pinned text tab.
		return core.PanelSlot{}, ephemeralSlotID, true
	}
	initialSlot, _, _ := resolveSlot()
	resolvedFlow := a.resolveCaptureFlow(initialSlot, flowID)
	// Snapshot HUD flows on the UI thread before spawning the capture goroutine.
	hudFlows := a.imageFlowsForHUD(resolvedFlow)
	dc, useFreezeOverlay := a.desk.(displayCapturer)
	if useFreezeOverlay {
		if checker, ok := a.desk.(screenCaptureAccessChecker); ok && !checker.hasScreenCaptureAccess() {
			useFreezeOverlay = false
		}
	}
	if !useFreezeOverlay || a.captureOverlay == nil {
		if a.showCaptureHUD != nil {
			a.showCaptureHUD(resolvedFlow.ID, hudFlows)
		}
	} else if a.hideCaptureHUD != nil {
		a.hideCaptureHUD()
	}

	go func() {
		var (
			outcome      captureOverlayResult
			img          []byte
			chosenFlowID = resolvedFlow.ID
			err          error
		)
		if wasVisible {
			// Let the panel finish hiding before freezing or capturing the
			// screen; a newer capture or quit wakes this up at once.
			timer := time.NewTimer(140 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				err = errCaptureCanceled
			case <-timer.C:
			}
		}
		if err == nil && ctx.Err() != nil {
			err = errCaptureCanceled
		}
		if err == nil {
			if useFreezeOverlay && a.captureOverlay != nil {
				outcome = a.captureOverlay.runOutcome(ctx, dc, resolvedFlow.ID, hudFlows)
				img, chosenFlowID, err = outcome.png, outcome.flowID, outcome.err
				if errors.Is(err, errFreezeCaptureUnavailable) && ctx.Err() == nil {
					if a.showCaptureHUD != nil {
						a.onPanel(func() {
							if !captureCurrent() {
								return
							}
							a.showCaptureHUD(resolvedFlow.ID, hudFlows)
						})
					}
					outcome = captureOverlayResult{}
					chosenFlowID = resolvedFlow.ID
					img, err = a.desk.captureRegion(ctx)
				}
			} else {
				img, err = a.desk.captureRegion(ctx)
			}
		}
		if chosenFlowID == "" {
			chosenFlowID = resolvedFlow.ID
		}
		if err == nil && outcome.directCode != nil && (outcome.action == captureActionCopyQR || outcome.action == captureActionOpenQR) {
			directCode := *outcome.directCode
			copyOnly := outcome.action == captureActionCopyQR
			a.onPanel(func() {
				if !captureCurrent() {
					return
				}
				if a.hideCaptureHUD != nil {
					a.hideCaptureHUD()
				}
				_, targetID, ephemeral := resolveSlot()
				if ephemeral {
					if copyOnly {
						a.panel.enterEphemeralQuiet(chosenFlowID, shortcutKeys)
					} else {
						a.panel.enterEphemeral(chosenFlowID, shortcutKeys)
					}
					targetID = ephemeralSlotID
				}
				if copyOnly {
					copyVal, toastTitle, toastSummary := quickCopyForBarcode(directCode)
					if copyVal != "" {
						_ = a.clip.Write(transfer.TextData(copyVal))
					}
					a.presentDirectQRInPanel(targetID, chosenFlowID, img, directCode, false)
					endCapture()
					if a.island != nil {
						a.island.onQRQuickCopied(toastTitle, toastSummary, copyVal)
					}
					return
				}
				endCapture()
				a.presentDirectQRInPanel(targetID, chosenFlowID, img, directCode, true)
			})
			return
		}
		if err != nil {
			a.onPanel(func() {
				if !captureCurrent() {
					return
				}
				if a.hideCaptureHUD != nil {
					a.hideCaptureHUD()
				}
				if !errors.Is(err, errCaptureCanceled) && ctx.Err() == nil {
					_, targetID, ephemeral := resolveSlot()
					if ephemeral {
						a.panel.enterEphemeral(chosenFlowID, shortcutKeys)
					} else if targetID != "" {
						a.panel.activateSlotState(targetID, false)
					}
					a.panel.err.Set(locales.PanelErrCaptureFailed(localizeCoreError(err)))
					a.show()
				} else if wasVisible {
					a.show()
				}
				endCapture()
			})
			return
		}
		if len(img) == 0 {
			a.onPanel(func() {
				if !captureCurrent() {
					return
				}
				if a.hideCaptureHUD != nil {
					a.hideCaptureHUD()
				}
				_, targetID, ephemeral := resolveSlot()
				if ephemeral {
					a.panel.enterEphemeral(chosenFlowID, shortcutKeys)
				} else if targetID != "" {
					a.panel.activateSlotState(targetID, false)
				}
				a.panel.err.Set(localizeCoreError(core.ErrEmptyOCR))
				a.show()
				endCapture()
			})
			return
		}
		a.onPanel(func() {
			if !captureCurrent() {
				return
			}
			if a.hideCaptureHUD != nil {
				a.hideCaptureHUD()
			}
			_, targetID, ephemeral := resolveSlot()
			if ephemeral {
				a.panel.enterEphemeral(chosenFlowID, shortcutKeys)
				targetID = ephemeralSlotID
			}
			a.panel.startOCRForSlot(targetID)
			a.panel.lastImage = append([]byte(nil), img...)
			a.panel.lastOCRText = ""
			if chosenFlowID != "" && (flowID != "" || chosenFlowID != resolvedFlow.ID) {
				a.panel.ocrFlowID.Set(chosenFlowID)
				if name := flowNameByID(a.panel.flows.Peek(), chosenFlowID); name != "" {
					a.panel.ocrFlowName.Set(name)
				}
			}
			a.panel.saveActiveSession()
			a.show()
			endCapture()
			a.runCaptureFlowForSlot(targetID, chosenFlowID, img)
		})
	}()
}

// recognize reads the text of a screenshot, with the system or a model.
func (a *app) recognize(ctx context.Context, img []byte) (string, error) {
	return a.workspace().RecognizeImage(ctx, img)
}

// registerShortcuts registers the global shortcuts of the config, keeping
// those registered before for any that fail.
func (a *app) registerShortcuts() (errs []string) {
	for _, s := range []struct {
		want string
		have *string
		fn   func()
	}{{a.config().PanelShortcut, &a.panelKeys, a.summon}, {a.config().OCRShortcut, &a.ocrKeys, a.triggerOCRShortcut}} {
		if sameKeys(s.want, *s.have) && (s.want == "") == (*s.have == "") {
			continue
		}
		if *s.have != "" {
			mygo.GlobalShortcut.Unregister(*s.have)
		}
		if s.want == "" {
			*s.have = ""
			continue
		}
		if err := mygo.GlobalShortcut.Register(s.want, s.fn); err != nil {
			log.Printf("shortcut %s: %v", s.want, err)
			errs = append(errs, keysText(s.want)+"："+err.Error())
			if *s.have != "" {
				mygo.GlobalShortcut.Register(*s.have, s.fn)
			}
			continue
		}
		*s.have = s.want
	}
	return errs
}

func (a *app) ready() {
	cfg := a.config()
	mygo.Theme.SetSource(themeSourceFor(cfg.Theme))
	initW := panelWidthForMode(cfg.PanelWidthMode)
	a.panelWin = mygo.NewWindow(mygo.WindowOptions{
		Title:         appName(),
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		Vibrancy:      panelVibrancyFor(runtime.GOOS, cfg.GlassMaterial),
		VibrancyTint:  panelVibrancyTintFor(cfg),
		CornerRadius:  16,
		Width:         initW,
		Height:        panelHeightCompact,
		DisableResize: true,
		Content:       ui.View(a.panelView),
	})
	a.panelWin.SetActiveAppearance(true)
	a.panelWin.SetOpacity(core.NormalizeWindowOpacity(cfg.WindowOpacity))
	a.panelWinAtomic.Store(a.panelWin)
	a.lastPanelWidth = initW
	a.lastPanelHeight = panelHeightCompact
	a.panelWin.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.hide()
		}
	})
	a.panelWin.OnBlur(func() {
		ignore, refocus := a.shouldIgnorePanelBlur(time.Now())
		if ignore {
			if refocus {
				a.onPanel(func() {
					if !a.quitting && a.panelWin != nil && !a.panelWin.IsDestroyed() && a.panelWin.IsVisible() && !a.panelWin.IsFocused() {
						a.panelWin.Focus()
						activatePanelWindow(a.panelWin)
					}
				})
			}
			return
		}
		a.hide()
	})
	a.panelWin.OnMove(a.handlePanelMoved)
	registerTouchWindowPolicy(a.panelWin, touchWindowPolicy{
		classify: func(x, y, dx, dy float64) touchPanMode {
			if a.panel == nil {
				return touchPanDragWindow
			}
			return a.panel.classifyTouchPan(x, y, dx, dy)
		},
		onDragStart: a.beginPanelTouchDrag,
	})
	a.setUpAppMenu()
	a.registerKeys()
	a.trigger = newTrigger(a)
	a.captureHUD = newCaptureHUD(a)
	a.captureOverlay = newCaptureOverlay(a)
	a.island = newDynamicIsland(a)
	a.showCaptureHUD = a.captureHUD.show
	a.hideCaptureHUD = a.captureHUD.hide
	a.setUpMouse()
	if w, ok := a.desk.(externalTouchWatcher); ok {
		if stop, err := w.watchExternalTouch(a.handleExternalTouch); err == nil {
			a.stopExternalTouch = stop
		}
	}
	a.setUpTray()
	if a.updater != nil {
		a.offUpdaterTrayChange = a.updater.OnChange(func() { a.updateTray() })
		go a.updater.start()
	}
	a.syncIPCServer()
	go func() {
		if w, ok := a.desk.(warmer); ok {
			w.warmUp()
		}
		_ = mascot()
	}()
	mygo.App.OnLocaleChanged(func(string) { a.refreshLocaleChrome() })
	if !a.config().Onboarded || !a.hasUsableProvider() {
		a.showOnboarding()
	} else if !mygo.App.WasOpenedAtLogin() {
		a.show()
	}
}

// hasUsableProvider reports whether the provider translating can answer a
// request: authenticated and named a model. The guide opens while there is
// none, as the app can do nothing without one.
func (a *app) hasUsableProvider() bool {
	snap := a.kernel.Snapshot()
	p, ok := snap.Config.SceneProvider("text")
	if !ok || p.Model == "" {
		return false
	}
	return slices.ContainsFunc(snap.Providers, func(st core.ProviderStatus) bool { return st.Provider.ID == p.ID && st.AuthState != "none" })
}

// setUpMouse watches the mouse for the selection trigger while it is on.
func (a *app) setUpMouse() {
	on := a.config().SelectionTrigger && a.trigger != nil
	switch {
	case on && a.stopMouse == nil:
		stop, err := a.desk.watchMouse(a.trigger.gesture)
		if err != nil {
			log.Print("selection trigger: ", err)
			return
		}
		a.stopMouse = stop
	case !on && a.stopMouse != nil:
		a.stopMouse()
		a.stopMouse = nil
		a.trigger.hide()
	}
}

// setUpAppMenu installs the menu bar in place of the default: its View
// menu's Reload takes ⌘R and its Copy ⌘C before the panel can see them.
// Copy here is the app's own: off while there is no result, so the key
// falls through to the input being edited, which copies its selection.
func (a *app) setUpAppMenu() {
	if a.copyItem == nil {
		a.copyItem = a.newCopyItem()
	}
	// Only macOS has a global top-of-screen menu bar; installing an application
	// menu on Windows/Linux attaches a classic "Edit | Window" menu bar to every
	// decorated window (onboarding, settings, history). Text-field shortcuts and
	// panel smartCopy (panel.go ui.Shortcut Ctrl+C) work without it.
	if runtime.GOOS != "darwin" {
		mygo.App.SetMenu(nil)
		return
	}
	edit := &mygo.MenuItem{Label: locales.MenuEdit(), Submenu: []*mygo.MenuItem{
		{Role: mygo.RoleUndo}, {Role: mygo.RoleRedo}, mygo.Separator(),
		{Role: mygo.RoleCut}, a.copyItem, {Role: mygo.RolePaste}, {Role: mygo.RoleSelectAll},
	}}
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		edit,
		{Role: mygo.RoleWindowMenu},
	}))
}

// newCopyItem makes the menu's copy item, which starts disabled.
func (a *app) newCopyItem() *mygo.MenuItem {
	return &mygo.MenuItem{Label: locales.MenuCopy(), Accelerator: "CmdOrCtrl+C", Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
		a.smartCopy()
	}}
}

// syncCopyMenuItem keeps macOS's global Edit -> Copy item enabled whenever
// the Main Panel holds a result or decoded QR code, or the Update Window is
// focused with copyable release notes / selection.
func (a *app) syncCopyMenuItem() {
	if a.copyItem == nil {
		return
	}
	panelHasResult := a.panel != nil && a.panel.result != nil && a.panel.result.Peek() != ""
	panelHasCodes := a.panel != nil && a.panel.codes != nil && len(a.panel.codes.Peek()) > 0
	updaterCanCopy := a.updater != nil && a.updater.hasCopyableFocus()
	a.copyItem.SetEnabled(panelHasResult || panelHasCodes || updaterCanCopy)
}

// smartCopy is the menu's copy: the update window's selection when focused,
// else the input's selection when it has one, else the active QR card payload
// when viewing Pure-QR / QR Inspect overlay, else the panel's result.
func (a *app) smartCopy() {
	if a.updater != nil && a.updater.copyIfFocused() {
		return
	}
	if p := a.panel; p != nil && p.field != nil {
		if start, end := p.field.TextSelection(); start != end {
			text := p.input.Peek()
			runes := []rune(text)
			if start >= 0 && end <= len(runes) && start < end {
				p.clip.SetText(string(runes[start:end]))
				a.flashCopied()
				return
			}
		}
	}
	if p := a.panel; p != nil && (p.qrShortCircuited.Peek() || p.qrInspectOverlay.Peek()) && len(p.codes.Peek()) > 0 {
		if b, ok := p.activeBarcodePeek(); ok {
			a.copyQRText(b.Payload)
			return
		}
	}
	a.copyResult()
}

func (a *app) trayShortcutItems() (panelLabel string, panelAction func(), ocrLabel string, ocrAction func()) {
	cfg := a.config()
	flows := localizeFlows(core.AllFlows(cfg.Flows, cfg.Templates))
	panelLabel = locales.TrayOpenPanel()
	panelAction = func() { a.show() }
	if cfg.PanelShortcutFlowID != "" {
		if n := flowNameByID(flows, cfg.PanelShortcutFlowID); n != "" {
			panelLabel = n
			panelAction = a.summon
		}
	}
	ocrLabel = locales.TrayScreenshotOCR()
	ocrAction = a.triggerOCRShortcut
	if cfg.OCRShortcutFlowID != "" {
		if n := flowNameByID(flows, cfg.OCRShortcutFlowID); n != "" {
			ocrLabel = n
		}
	}
	return panelLabel, panelAction, ocrLabel, ocrAction
}

func (a *app) trayMenu() *mygo.Menu {
	label := locales.TrayNoModel()
	if p, ok := a.config().SceneProvider("text"); ok {
		label = p.Label()
	}
	name := appName()
	panelLabel, panelAction, ocrLabel, ocrAction := a.trayShortcutItems()
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: locales.TrayReady(name), Disabled: true},
		mygo.Separator(),
		{Label: panelLabel, Accelerator: a.panelKeys, Click: func(*mygo.MenuItem, *mygo.Window) { a.onPanel(panelAction) }},
		{Label: ocrLabel, Accelerator: a.ocrKeys, Click: func(*mygo.MenuItem, *mygo.Window) { a.onPanel(ocrAction) }},
		{Label: locales.TraySelectionTrigger(), Type: mygo.MenuItemCheckbox, Checked: a.config().SelectionTrigger,
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				_ = a.kernel.SetSelectionBehavior(it.Checked, a.config().ClipboardFallback)
			}},
		mygo.Separator(),
		{Label: locales.TrayCurrentModel(label), Disabled: true},
		{Label: locales.TrayHistoryLogs(), Accelerator: "CmdOrCtrl+Shift+Y", Click: func(*mygo.MenuItem, *mygo.Window) { a.showHistory() }},
		{Label: locales.TrayPreferences(), Accelerator: "CmdOrCtrl+Comma", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings(tabGeneral) }},
		{Label: locales.TrayAboutApp(name), Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings(tabAbout) }},
		{Label: func() string {
			if a.availableUpdate != nil {
				if ver := strings.TrimSpace(a.availableUpdate()); ver != "" {
					return locales.TrayCheckUpdatesAvailable(ver)
				}
			}
			return locales.TrayCheckUpdates()
		}(), Click: func(*mygo.MenuItem, *mygo.Window) {
			if a.availableUpdate != nil && strings.TrimSpace(a.availableUpdate()) != "" && a.openUpdater != nil {
				a.openUpdater()
				return
			}
			if a.checkUpdates != nil {
				a.checkUpdates()
			}
		}},
		mygo.Separator(),
		{Label: locales.TrayQuitApp(name), Accelerator: "CmdOrCtrl+Q", Role: mygo.RoleQuit},
	})
}

func (a *app) desiredTrayIconSpec(cfg core.Config) (isTemplate bool, useStaticKaki bool, grad [3]string, cacheKey string) {
	if runtime.GOOS == "darwin" && core.NormalizeTrayIconStyle(cfg.TrayIconStyle) != core.TrayIconColor {
		return true, false, [3]string{}, "template"
	}
	active := core.ResolveActiveTheme(cfg)
	grad = active.Light.Grad
	if cfg.Theme == 1 {
		grad = active.Dark.Grad
	}
	if active.ID == core.ThemePresetKaki && cfg.CustomAccent == "" && cfg.CustomPalette == nil && cfg.Theme != 1 {
		return false, true, grad, "color:kaki-static"
	}
	return false, false, grad, "color:" + grad[0] + ":" + grad[1] + ":" + grad[2]
}

func renderTrayIconFromSpec(isTemplate, useStaticKaki bool, grad [3]string) []byte {
	if isTemplate {
		return trayTemplatePNG
	}
	if useStaticKaki {
		return trayColorPNG
	}
	return renderColoredTrayPNG(trayTemplatePNG, grad)
}

func (a *app) setUpTray() {
	isTemplate, useStaticKaki, grad, key := a.desiredTrayIconSpec(a.config())
	icon := renderTrayIconFromSpec(isTemplate, useStaticKaki, grad)
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: icon, IconIsTemplate: isTemplate, ToolTip: appName()})
	if err != nil {
		log.Print("no tray icon: ", err)
		return
	}
	a.lastTrayIconKey = key
	a.tray.SetMenu(a.trayMenu())
}

func (a *app) updateTray() {
	if a.tray == nil {
		return
	}
	if isTemplate, useStaticKaki, grad, key := a.desiredTrayIconSpec(a.config()); key != a.lastTrayIconKey {
		a.lastTrayIconKey = key
		icon := renderTrayIconFromSpec(isTemplate, useStaticKaki, grad)
		_ = a.tray.SetIcon(icon, isTemplate)
	}
	a.tray.SetMenu(a.trayMenu())
}

func runMCPCommand(args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	sock := fs.String("socket", "", "Unix socket path")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	if err := mcp.NewServer(client, version).Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mcp error:", err)
		return 1
	}
	return 0
}

func makeSpeakHook(liveApp *atomic.Pointer[app]) core.SpeakFunc {
	return func(ctx context.Context, req core.SpeakBlockRequest) error {
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		a := liveApp.Load()
		if a == nil || a.tts == nil {
			return nil
		}
		if req.Source.Origin == core.OriginExternal && !a.config().ExternalAllowDesktop {
			return core.ErrExternalDesktopDisabled
		}
		target := "flow"
		if sid := strings.TrimSpace(req.StepID); sid != "" {
			target = "flow:" + sid
		}
		return a.tts.start(ctx, speakOptions{
			Target:     target,
			Text:       req.Text,
			Engine:     req.Engine,
			ProviderID: req.ProviderID,
			Voice:      req.Voice,
			Rate:       req.Rate,
			Wait:       true,
		})
	}
}

func main() {
	// mygo generate runs the app far enough for App.Run to emit bindings.
	// No window or user interaction exists in that mode, so never touch the
	// login keychain there; rebuilding an unsigned development binary must
	// not block catalog generation on a keychain consent prompt.
	if os.Getenv("MYGO_GENERATE") != "" {
		secretBacking = nil
	}
	if len(os.Args) > 1 && cli.IsSubcommand(os.Args[1]) {
		if os.Args[1] == "mcp" {
			os.Exit(runMCPCommand(os.Args[2:]))
		}
		os.Exit(cli.Run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr, version))
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.SetName("Myaoi")
	desk := newDesktop()
	var liveApp atomic.Pointer[app]
	opts := core.Options{
		SystemOCR:      desk.recognizeText,
		DetectBarcodes: func(ctx context.Context, png []byte) ([]core.Barcode, error) { return detectDesktopBarcodes(ctx, desk, png) },
		SystemRichOCR:  func(ctx context.Context, png []byte) (string, []core.Barcode, error) { return recognizeDesktopRich(ctx, desk, png) },
		Speak:          makeSpeakHook(&liveApp),
	}
	var kernel core.Admin
	dataDir := ""
	if dir, err := mygo.App.Path(mygo.PathUserData); err != nil {
		log.Print("user data: ", err)
		kernel, err = core.NewWithConfig(core.DefaultConfig(), opts)
		if err != nil {
			log.Fatal(err)
		}
	} else {
		dataDir = dir
		loadUserLocales(dataDir)
		// Sign-in diagnostics land next to the config, so a stuck login
		// has something to show.
		if f, err := os.OpenFile(filepath.Join(dir, "auth-debug.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
			opts.AuthLog = f
		}
		k, err := core.OpenDataDir(dir, secretBacking, opts)
		if err != nil {
			log.Print("core: ", err)
			// A corrupt config must not turn the app into an unpersisted,
			// keyless memory-mode install. Keep the data directory and the
			// same vault backing even though the config itself falls back.
			fallback := opts
			fallback.DataDir = dir
			if secretBacking != nil {
				fallback.Secrets = core.NewVault(secretBacking, core.VaultFile(filepath.Join(dir, "config.json")))
			}
			k, err = core.NewWithConfig(core.DefaultConfig(), fallback)
			if err != nil {
				log.Fatal(err)
			}
		}
		kernel = k
	}
	a := newApp(kernel, desk, systemClipboard{})
	liveApp.Store(a)
	a.dataDir = dataDir
	a.updater = newAppUpdater(a)
	a.checkUpdates = a.updater.CheckForUpdates
	a.openUpdater = a.updater.OpenOfferOrCheck
	a.autoChecks = a.updater.AutomaticChecks
	a.setAutoChecks = a.updater.SetAutomaticChecks
	a.autoDownloads = a.updater.AutomaticDownloads
	a.setAutoDownloads = a.updater.SetAutomaticDownloads
	a.availableUpdate = a.updater.AvailableVersion
	a.setPrereleases = mygo.Updater.SetPrereleases
	a.onUpdaterChange = a.updater.OnChange
	mygo.Updater.SetPrereleases(a.config().BetaUpdates)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) { a.show() })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.quitting = true
		a.stopPanelPosAnim()
		if a.posSaveTimer != nil {
			a.posSaveTimer.Stop()
			a.posSaveTimer = nil
			if a.liveCustomPos {
				_ = a.kernel.SetPanelPosition(true, a.livePosX, a.livePosY)
			}
		}
		a.stopTTS()
		a.cancelLocaleJob()
		if a.captureCancel != nil {
			a.captureCancel()
			a.captureCancel = nil
		}
		a.captureGen++
		if a.captureHUD != nil {
			a.captureHUD.hide()
		}
		if a.captureOverlay != nil {
			a.captureOverlay.cancelActive()
		}
		if a.island != nil {
			a.island.close()
		}
		if a.offUpdaterTrayChange != nil {
			a.offUpdaterTrayChange()
			a.offUpdaterTrayChange = nil
		}
		if a.updater != nil {
			a.updater.close()
		}
		if a.stopMouse != nil {
			a.stopMouse()
			a.stopMouse = nil
		}
		if a.stopExternalTouch != nil {
			a.stopExternalTouch()
			a.stopExternalTouch = nil
		}
		a.stopIPCServer()
		if a.unsubscribe != nil {
			a.unsubscribe()
		}
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
