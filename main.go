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
	"github.com/egoist/mygo/plugins/updater"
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
	lastPanelDisplay mygo.Display
	tray             *mygo.Tray

	// panelKeys and ocrKeys are the global shortcuts registered.
	panelKeys, ocrKeys string
	quitting           bool
	stopMouse            func()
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
	checkUpdates    func()
	autoChecks      func() bool
	setAutoChecks   func(bool)
	autoDownloads   func() bool
	setAutoDownloads func(bool)
	availableUpdate func() string
	setPrereleases  func(bool)
	onUpdaterChange func(func()) func()
}

func newApp(kernel core.Admin, d desktop, cb clipboard) *app {
	a := &app{
		kernel:               kernel,
		desk:                 d,
		clip:                 cb,
		pendingLocaleRestart: make(map[string]bool),
	}
	snap := kernel.Snapshot()
	a.panel = newPanel(snap.Config)
	a.panel.sync(a, snap)
	a.hide = func() {
		a.cancelSummon()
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
		a.panelBeforeSettings = a.visible()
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
	if a.panelWin != nil {
		a.copyItem = a.newCopyItem()
		if a.panel != nil && a.panel.result != nil {
			a.copyItem.SetEnabled(a.panel.result.Peek() != "")
		}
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
			oldW := a.lastPanelWidth
			if oldW <= 0 {
				oldW = panelWidth
			}
			a.lastPanelWidth = wantW
			h := a.lastPanelHeight
			if h <= 0 {
				h = panelHeightCompact
			}
			a.panelWin.SetSize(wantW, h)
			if a.panelWin.IsVisible() {
				b := a.panelWin.Bounds()
				a.panelWin.SetPosition(b.X+(oldW-wantW)/2, b.Y)
			}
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
				if pinned.AllowOCRSwap && flowIsImage(a.panel.flows.Peek(), req.FlowID) {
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
		wasVisible := a.visible()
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
	if err == nil {
		if p.useFreezeOverlay && a.captureOverlay != nil {
			img, chosenFlowID, err = a.captureOverlay.run(p.capCtx, p.dc, p.resolvedFlowID, p.hudFlows)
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
		a.panelWin.SetSize(w, h)
	}
}

// positionPanel centers the panel on the display with the pointer, anchored near
// the upper quarter using the expanded height so compact ↔ expanded never jumps.
func (a *app) positionPanel() {
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	a.lastPanelDisplay = d
	w, _ := a.panelWin.Size()
	if w <= 0 {
		w = panelWidthForMode(a.config().PanelWidthMode)
	}
	y := d.WorkArea.Y + max(56, (d.WorkArea.Height-panelHeight)/4)
	a.panelWin.SetPosition(d.WorkArea.X+(d.WorkArea.Width-w)/2, y)
}

// showPanelInactive brings the panel on screen immediately without taking
// keyboard focus from the frontmost app, so AX / Cmd+C selection capture can
// finish in the background while the user already sees the panel.
func (a *app) showPanelInactive() {
	if a.panelWin == nil || a.panelWin.IsDestroyed() {
		return
	}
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

func (a *app) summonPanelDefault(cfg config) {
	if a.visible() || a.summoning() {
		a.hide()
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
				acceptsSel := ok && (cur.InputSource.Kind == core.InputShared || cur.InputSource.Kind == core.InputSelection)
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
	if a.panelWin != nil {
		a.panelWin.Update(fn)
	} else {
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
	wasVisible := a.visible()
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
				img, chosenFlowID, err = a.captureOverlay.run(ctx, dc, resolvedFlow.ID, hudFlows)
				if errors.Is(err, errFreezeCaptureUnavailable) && ctx.Err() == nil {
					if a.showCaptureHUD != nil {
						a.onPanel(func() {
							if !captureCurrent() {
								return
							}
							a.showCaptureHUD(resolvedFlow.ID, hudFlows)
						})
					}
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
	a.panelWin.OnBlur(a.hide)
	a.setUpAppMenu()
	a.registerKeys()
	a.trigger = newTrigger(a)
	a.captureHUD = newCaptureHUD(a)
	a.captureOverlay = newCaptureOverlay(a)
	a.island = newDynamicIsland(a)
	a.showCaptureHUD = a.captureHUD.show
	a.hideCaptureHUD = a.captureHUD.hide
	a.setUpMouse()
	a.setUpTray()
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

// smartCopy is the menu's copy: the input's selection when it has one,
// else the panel's result.
func (a *app) smartCopy() {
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
		{Label: panelLabel, Accelerator: a.panelKeys, Click: func(*mygo.MenuItem, *mygo.Window) { panelAction() }},
		{Label: ocrLabel, Accelerator: a.ocrKeys, Click: func(*mygo.MenuItem, *mygo.Window) { ocrAction() }},
		{Label: locales.TraySelectionTrigger(), Type: mygo.MenuItemCheckbox, Checked: a.config().SelectionTrigger,
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				_ = a.kernel.SetSelectionBehavior(it.Checked, a.config().ClipboardFallback)
			}},
		mygo.Separator(),
		{Label: locales.TrayCurrentModel(label), Disabled: true},
		{Label: locales.TrayHistoryLogs(), Accelerator: "CmdOrCtrl+Shift+Y", Click: func(*mygo.MenuItem, *mygo.Window) { a.showHistory() }},
		{Label: locales.TrayPreferences(), Accelerator: "CmdOrCtrl+Comma", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings(tabGeneral) }},
		{Label: locales.TrayAboutApp(name), Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings(tabAbout) }},
		{Label: locales.TrayCheckUpdates(), Click: func(*mygo.MenuItem, *mygo.Window) {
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
	opts := core.Options{SystemOCR: desk.recognizeText}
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
	a.dataDir = dataDir
	mygo.Use(updater.New(updater.Options{Icon: mascotPNG}))
	a.checkUpdates = updater.CheckForUpdates
	a.autoChecks = updater.AutomaticChecks
	a.setAutoChecks = updater.SetAutomaticChecks
	a.autoDownloads = updater.AutomaticDownloads
	a.setAutoDownloads = updater.SetAutomaticDownloads
	a.availableUpdate = updater.AvailableVersion
	a.setPrereleases = mygo.Updater.SetPrereleases
	a.onUpdaterChange = updater.OnChange
	mygo.Updater.SetPrereleases(a.config().BetaUpdates)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) { a.show() })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.quitting = true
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
