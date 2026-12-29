package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const (
	updaterStateFile      = "updater.json"
	updaterNotesCacheFile = "updater-notes-cache.json"
	updaterCheckInterval  = 24 * time.Hour
	updaterFirstCheckWait = 10 * time.Second
	updaterNotesCacheMax  = 48
	updaterCopiedFlashDur = 1600 * time.Millisecond

	updaterCompactWidth  = 376
	updaterCompactHeight = 266
	updaterReleaseWidth  = 580
	updaterReleaseHeight = 564
)

type updaterPhase int

const (
	updaterPhaseIdle updaterPhase = iota
	updaterPhaseChecking
	updaterPhaseUpToDate
	updaterPhaseUnavailable
	updaterPhaseError
	updaterPhaseAvailable
	updaterPhaseDownloading
	updaterPhaseInstalling
	updaterPhaseReady
)

const (
	updaterNotesModeOriginal  = 0
	updaterNotesModeTranslate = 1
	updaterNotesModeSummary   = 2
)

// updaterRelease is the update metadata returned by mygo.Updater.Check (or a
// test seam).
type updaterRelease struct {
	Version string
	Notes   string
	Date    time.Time
	Install func(ctx context.Context, progress func(downloaded, total int64)) error
}

// updaterPersistedState matches github.com/egoist/mygo/plugins/updater's
// updater.json schema byte-for-byte so existing user preferences migrate
// seamlessly.
type updaterPersistedState struct {
	AutomaticChecks    *bool     `json:"automaticChecks,omitempty"`
	AutomaticDownloads bool      `json:"automaticDownloads,omitzero"`
	SkippedVersion     string    `json:"skippedVersion,omitzero"`
	LastCheck          time.Time `json:"lastCheck,omitzero"`
}

func (st updaterPersistedState) same(o updaterPersistedState) bool {
	if (st.AutomaticChecks == nil) != (o.AutomaticChecks == nil) ||
		st.AutomaticChecks != nil && *st.AutomaticChecks != *o.AutomaticChecks {
		return false
	}
	return st.AutomaticDownloads == o.AutomaticDownloads &&
		st.SkippedVersion == o.SkippedVersion &&
		st.LastCheck.Equal(o.LastCheck)
}

type updaterNotesCacheEntry struct {
	Version    string    `json:"version"`
	TargetLang string    `json:"targetLang"`
	Mode       string    `json:"mode"`
	SourceHash string    `json:"sourceHash"`
	Output     string    `json:"output"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type updaterNotesCache struct {
	mu      sync.Mutex
	path    string
	loaded  bool
	entries map[string]updaterNotesCacheEntry
}

func newUpdaterNotesCache(path string) *updaterNotesCache {
	return &updaterNotesCache{
		path:    path,
		entries: make(map[string]updaterNotesCacheEntry),
	}
}

func updaterNotesCacheKey(version, targetLang string, mode core.ReleaseNotesMode) string {
	return strings.TrimSpace(version) + "|" + strings.TrimSpace(targetLang) + "|" + string(mode)
}

func updaterNotesHash(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))))
	return hex.EncodeToString(sum[:16])
}

func (c *updaterNotesCache) loadLocked() {
	if c.loaded {
		return
	}
	c.loaded = true
	if c.path == "" {
		return
	}
	data, err := os.ReadFile(c.path)
	if err != nil {
		return
	}
	var list []updaterNotesCacheEntry
	if err := json.Unmarshal(data, &list); err != nil {
		return
	}
	for _, e := range list {
		if e.Version == "" || e.TargetLang == "" || e.Mode == "" || e.Output == "" {
			continue
		}
		k := updaterNotesCacheKey(e.Version, e.TargetLang, core.ReleaseNotesMode(e.Mode))
		c.entries[k] = e
	}
}

func (c *updaterNotesCache) get(version, targetLang string, mode core.ReleaseNotesMode, rawNotes string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadLocked()
	e, ok := c.entries[updaterNotesCacheKey(version, targetLang, mode)]
	if !ok || e.SourceHash != updaterNotesHash(rawNotes) || strings.TrimSpace(e.Output) == "" {
		return "", false
	}
	return e.Output, true
}

func (c *updaterNotesCache) put(version, targetLang string, mode core.ReleaseNotesMode, rawNotes, output string, now time.Time) {
	if strings.TrimSpace(output) == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadLocked()
	k := updaterNotesCacheKey(version, targetLang, mode)
	c.entries[k] = updaterNotesCacheEntry{
		Version:    strings.TrimSpace(version),
		TargetLang: strings.TrimSpace(targetLang),
		Mode:       string(mode),
		SourceHash: updaterNotesHash(rawNotes),
		Output:     output,
		UpdatedAt:  now.UTC(),
	}
	list := make([]updaterNotesCacheEntry, 0, len(c.entries))
	for _, e := range c.entries {
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].UpdatedAt.After(list[j].UpdatedAt)
	})
	if len(list) > updaterNotesCacheMax {
		for _, dropped := range list[updaterNotesCacheMax:] {
			delete(c.entries, updaterNotesCacheKey(dropped.Version, dropped.TargetLang, core.ReleaseNotesMode(dropped.Mode)))
		}
		list = list[:updaterNotesCacheMax]
	}
	if c.path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		_ = os.Rename(tmp, c.path)
	}
}

type updaterSelSnapshot struct {
	text      string
	selecting bool
}

// appUpdater owns Myaoi's first-party update lifecycle, updater.json state,
// isolated release-notes AI translation/summary cache, and native Update Window.
type appUpdater struct {
	a *app

	// Test seams (default to real mygo.Updater / OS implementations).
	enabledFn        func() bool
	isDevFn          func() bool
	checkFn          func(ctx context.Context) (*updaterRelease, error)
	relaunchFn       func()
	versionFn        func() string
	rolledBackFn     func() string
	localeFn         func() string
	nowFn            func() time.Time
	afterFunc        func(time.Duration, func()) *time.Timer
	runOnMainFn      func(func())
	openWindowFn     func()
	cursorPointFn    func() mygo.Point
	directTouchFn    func() bool
	checkInterval    time.Duration
	firstCheckWait   time.Duration
	stateDirFn     func() string
	testPost       func(func())
	testFocused    bool

	loadOnce sync.Once
	mu       sync.Mutex
	closed   atomic.Bool
	running  bool
	file     string
	state    updaterPersistedState
	changes  []*func()

	timer         *time.Timer
	stopResume    func()
	failed        time.Time
	installFailed time.Time
	launchChecked bool
	checking      bool
	checkUser     bool
	installing    bool
	checkCancel   context.CancelFunc
	installCancel context.CancelFunc
	aiCancelMu    sync.Mutex
	aiCancel      context.CancelFunc
	offerRelease  *updaterRelease
	installed     *updaterRelease
	available     string
	rolledBackVer string

	notesCache *updaterNotesCache

	// Native window & UI-thread state.
	win             *mygo.Window
	winAtomic       atomic.Pointer[mygo.Window]
	winReleaseSize  bool
	unregisterTouch func()
	uiCtx           *ui.Context
	topBarEl        ui.Element
	heroDragEl      ui.Element
	skipBtnEl       ui.Element
	laterBtnEl      ui.Element
	recheckBtnEl    ui.Element
	viewMounted     bool
	viewPostAtomic  atomic.Pointer[func(func())]

	// Reactive signals read by u.view().
	activeThemeSig       *ui.Signal[core.CustomTheme]
	phaseSig             *ui.Signal[updaterPhase]
	versionSig           *ui.Signal[string]
	currentVersionSig    *ui.Signal[string]
	rolledBackSig        *ui.Signal[string]
	rawNotesSig          *ui.Signal[string]
	notesModeSig         *ui.Signal[int]
	targetLangSig        *ui.Signal[string]
	targetLangOptionsSig *ui.Signal[[]string]
	displayNotesSig      *ui.Signal[string]
	notesStreamDoneSig   *ui.Signal[bool]
	notesBusySig         *ui.Signal[bool]
	notesCachedSig       *ui.Signal[bool]
	notesErrSig          *ui.Signal[string]
	notesNeedProviderSig *ui.Signal[bool]
	copiedSig            *ui.Signal[bool]
	progressSig          *ui.Signal[float64]
	progressTextSig      *ui.Signal[string]
	errorTitleSig        *ui.Signal[string]
	errorDetailSig       *ui.Signal[string]
	autoDownloadSig      *ui.Signal[bool]
	installBusySig       *ui.Signal[bool]

	// UI-thread-only helpers.
	userOverrodeLang bool
	quietTargetLang  string
	aiGen            uint64
	copyGen          uint64
	copyTimer        *time.Timer
	liveSelectedText string
	lastSelParts     []ui.SelectedText
}

func newAppUpdater(a *app) *appUpdater {
	u := &appUpdater{
		a:            a,
		enabledFn:    mygo.Updater.Enabled,
		isDevFn:      mygo.IsDev,
		relaunchFn:   func() { mygo.App.Relaunch() },
		rolledBackFn: mygo.Updater.RolledBack,
		nowFn:        time.Now,
		afterFunc:    time.AfterFunc,
		runOnMainFn:  mygo.RunOnMain,
		cursorPointFn: func() mygo.Point {
			if a == nil || a.panelWin == nil {
				return mygo.Point{}
			}
			return mygo.Screen.CursorScreenPoint()
		},
		directTouchFn:  isRecentDirectTouch,
		checkInterval:  updaterCheckInterval,
		firstCheckWait: updaterFirstCheckWait,
		versionFn: func() string {
			if v := strings.TrimSpace(mygo.App.Version()); v != "" && v != "0.0.0" {
				return v
			}
			return version
		},
		localeFn: func() string {
			if a != nil && a.localeState != nil {
				return a.localeState()
			}
			return mygo.App.Locale()
		},
		stateDirFn: func() string {
			if a != nil && a.dataDir != "" {
				return a.dataDir
			}
			dir, err := mygo.App.Path(mygo.PathUserData)
			if err != nil {
				return ""
			}
			return dir
		},
		checkFn: func(ctx context.Context) (*updaterRelease, error) {
			up, err := mygo.Updater.Check(ctx)
			if err != nil || up == nil {
				return nil, err
			}
			return &updaterRelease{
				Version: up.Version,
				Notes:   up.Notes,
				Date:    up.Date,
				Install: up.Install,
			}, nil
		},
	}
	cfg := core.DefaultConfig()
	if a != nil {
		cfg = a.config()
	}
	defLang := resolveUpdaterTargetLang("", cfg)
	u.activeThemeSig = ui.NewSignal(core.ResolveActiveTheme(cfg))
	u.phaseSig = ui.NewSignal(updaterPhaseIdle)
	u.versionSig = ui.NewSignal("")
	u.currentVersionSig = ui.NewSignal(version)
	u.rolledBackSig = ui.NewSignal("")
	u.rawNotesSig = ui.NewSignal("")
	u.notesModeSig = ui.NewSignal(updaterNotesModeOriginal)
	u.targetLangSig = ui.NewSignal(defLang)
	u.targetLangOptionsSig = ui.NewSignalFunc(updaterTargetLanguageOptions(defLang, cfg), slices.Equal)
	u.displayNotesSig = ui.NewSignal("")
	u.notesStreamDoneSig = ui.NewSignal(true)
	u.notesBusySig = ui.NewSignal(false)
	u.notesCachedSig = ui.NewSignal(false)
	u.notesErrSig = ui.NewSignal("")
	u.notesNeedProviderSig = ui.NewSignal(false)
	u.copiedSig = ui.NewSignal(false)
	u.progressSig = ui.NewSignal[float64](-1)
	u.progressTextSig = ui.NewSignal("")
	u.errorTitleSig = ui.NewSignal("")
	u.errorDetailSig = ui.NewSignal("")
	u.autoDownloadSig = ui.NewSignal(false)
	u.installBusySig = ui.NewSignal(false)
	return u
}

func (u *appUpdater) now() time.Time {
	if u.nowFn != nil {
		return u.nowFn()
	}
	return time.Now()
}

func (u *appUpdater) currentVersion() string {
	if u.versionFn != nil {
		if v := strings.TrimSpace(u.versionFn()); v != "" {
			return v
		}
	}
	return version
}

func (u *appUpdater) currentLocale() string {
	if u.localeFn != nil {
		return u.localeFn()
	}
	return ""
}

func (u *appUpdater) hasMainRuntime() bool {
	if u.testPost != nil {
		return true
	}
	return u.a != nil && u.a.panelWinAtomic.Load() != nil
}

func (u *appUpdater) runOnMain(fn func()) {
	if fn == nil || u.closed.Load() {
		return
	}
	if u.testPost != nil {
		u.testPost(fn)
		return
	}
	if !u.hasMainRuntime() {
		return
	}
	if u.runOnMainFn != nil {
		u.runOnMainFn(fn)
		return
	}
	fn()
}

func (u *appUpdater) postUI(fn func()) {
	if fn == nil || u.closed.Load() {
		return
	}
	if u.testPost != nil {
		u.testPost(fn)
		return
	}
	if w := u.winAtomic.Load(); w != nil && !w.IsDestroyed() {
		w.Update(func() {
			if !u.closed.Load() && !w.IsDestroyed() {
				fn()
			}
		})
		return
	}
	if p := u.viewPostAtomic.Load(); p != nil && *p != nil {
		(*p)(func() {
			if !u.closed.Load() {
				fn()
			}
		})
		return
	}
	if u.hasMainRuntime() {
		u.runOnMain(fn)
	}
}

func (u *appUpdater) load() {
	u.loadOnce.Do(func() {
		dir := ""
		if u.stateDirFn != nil {
			dir = u.stateDirFn()
		}
		u.mu.Lock()
		defer u.mu.Unlock()
		if dir != "" {
			u.notesCache = newUpdaterNotesCache(filepath.Join(dir, updaterNotesCacheFile))
			file := filepath.Join(dir, updaterStateFile)
			data, err := os.ReadFile(file)
			switch {
			case err == nil:
				_ = json.Unmarshal(data, &u.state)
			case !errors.Is(err, fs.ErrNotExist):
				return
			}
			u.file = file
		} else {
			u.notesCache = newUpdaterNotesCache("")
		}
	})
}

func (u *appUpdater) cache() *updaterNotesCache {
	u.load()
	u.mu.Lock()
	c := u.notesCache
	u.mu.Unlock()
	if c == nil {
		c = newUpdaterNotesCache("")
	}
	return c
}

func (u *appUpdater) saveLocked() {
	if u.file == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(u.file), 0o700); err != nil {
		return
	}
	data, err := json.Marshal(u.state)
	if err != nil {
		return
	}
	tmp := u.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		_ = os.Rename(tmp, u.file)
	}
}

func (u *appUpdater) updateState(fn func(*updaterPersistedState)) {
	u.load()
	u.mu.Lock()
	before := u.state
	beforeAvail := u.available
	fn(&u.state)
	u.saveLocked()
	var listeners []*func()
	if !u.state.same(before) || u.available != beforeAvail {
		listeners = slices.Clone(u.changes)
	}
	u.mu.Unlock()
	u.notifyChanges(listeners)
}

func (u *appUpdater) notifyChanges(listeners []*func()) {
	if len(listeners) == 0 || u.closed.Load() {
		return
	}
	fire := func() {
		if u.closed.Load() {
			return
		}
		for _, fn := range listeners {
			if fn != nil && *fn != nil {
				(*fn)()
			}
		}
	}
	if u.testPost != nil {
		u.testPost(fire)
		return
	}
	if u.hasMainRuntime() {
		go u.runOnMain(fire)
	}
}

func (u *appUpdater) automaticChecksLocked() bool {
	if u.state.AutomaticChecks != nil {
		return *u.state.AutomaticChecks
	}
	return true
}

func (u *appUpdater) AutomaticChecks() bool {
	u.load()
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.automaticChecksLocked()
}

func (u *appUpdater) SetAutomaticChecks(on bool) {
	u.updateState(func(st *updaterPersistedState) {
		st.AutomaticChecks = &on
	})
	u.schedule()
}

func (u *appUpdater) AutomaticDownloads() bool {
	u.load()
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state.AutomaticDownloads
}

func (u *appUpdater) SetAutomaticDownloads(on bool) {
	reschedule := false
	u.updateState(func(st *updaterPersistedState) {
		st.AutomaticDownloads = on
		if !on && !u.installFailed.IsZero() {
			u.installFailed = time.Time{}
			reschedule = true
		}
	})
	u.postUI(func() {
		u.autoDownloadSig.Set(on)
	})
	if reschedule {
		u.schedule()
	}
}

func (u *appUpdater) AvailableVersion() string {
	u.load()
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.available
}

func (u *appUpdater) OnChange(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	p := &fn
	u.mu.Lock()
	u.changes = append(u.changes, p)
	u.mu.Unlock()
	return func() {
		u.mu.Lock()
		u.changes = slices.DeleteFunc(u.changes, func(q *func()) bool { return q == p })
		u.mu.Unlock()
	}
}

func (u *appUpdater) start() {
	u.load()
	if u.rolledBackFn != nil {
		if rb := strings.TrimSpace(u.rolledBackFn()); rb != "" {
			u.mu.Lock()
			u.rolledBackVer = rb
			u.mu.Unlock()
		}
	}
	if u.enabledFn == nil || !u.enabledFn() {
		return
	}
	u.mu.Lock()
	if u.closed.Load() {
		u.mu.Unlock()
		return
	}
	u.running = true
	stopResume := mygo.Power.OnResume(func() { go u.schedule() })
	u.stopResume = stopResume
	u.mu.Unlock()
	u.schedule()
}

func (u *appUpdater) close() {
	u.closed.Store(true)
	u.mu.Lock()
	u.running = false
	if u.timer != nil {
		u.timer.Stop()
		u.timer = nil
	}
	stopResume := u.stopResume
	u.stopResume = nil
	checkCancel := u.checkCancel
	u.checkCancel = nil
	installCancel := u.installCancel
	u.installCancel = nil
	u.mu.Unlock()

	if stopResume != nil {
		stopResume()
	}
	if checkCancel != nil {
		checkCancel()
	}
	if installCancel != nil {
		installCancel()
	}
	u.aiCancelMu.Lock()
	aiCancel := u.aiCancel
	u.aiCancel = nil
	u.aiCancelMu.Unlock()
	if aiCancel != nil {
		aiCancel()
	}
	u.copyGen++
	if u.copyTimer != nil {
		u.copyTimer.Stop()
		u.copyTimer = nil
	}
	if w := u.winAtomic.Swap(nil); w != nil && !w.IsDestroyed() {
		w.Close()
	}
	u.win = nil
}

func nextUpdaterCheck(last, failed, installFailed time.Time, interval time.Duration, now time.Time) time.Time {
	if last.After(now) {
		last = now
	}
	backoff := min(interval, time.Hour)
	due := last.Add(interval)
	if !installFailed.IsZero() {
		if installFailed.After(now) {
			installFailed = now
		}
		if retry := installFailed.Add(backoff); retry.Before(due) {
			due = retry
		}
	}
	if !failed.IsZero() {
		if failed.After(now) {
			failed = now
		}
		if retry := failed.Add(backoff); retry.After(due) {
			due = retry
		}
	}
	return due
}

func (u *appUpdater) schedule() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.timer != nil {
		u.timer.Stop()
		u.timer = nil
	}
	if u.closed.Load() || !u.running || u.checking || u.installing || u.installed != nil || !u.automaticChecksLocked() {
		return
	}
	wait := u.firstCheckWait
	if wait <= 0 {
		wait = updaterFirstCheckWait
	}
	if u.launchChecked {
		t := u.now()
		installFailed := u.installFailed
		if !u.state.AutomaticDownloads {
			installFailed = time.Time{}
		}
		interval := u.checkInterval
		if interval <= 0 {
			interval = updaterCheckInterval
		}
		wait = max(nextUpdaterCheck(u.state.LastCheck, u.failed, installFailed, interval, t).Sub(t), wait)
	}
	after := u.afterFunc
	if after == nil {
		after = time.AfterFunc
	}
	u.timer = after(wait, func() { go u.runCheck(false) })
}

func (u *appUpdater) recordCheckOutcome(err error, version string, user bool) {
	u.mu.Lock()
	if err != nil {
		u.failed = u.now()
		u.mu.Unlock()
		u.updateState(func(st *updaterPersistedState) {
			if u.installed != nil {
				u.available = u.installed.Version
				return
			}
			// Preserve an already-cached unskipped offer if a later background
			// check happens while the machine is offline.
			if u.offerRelease != nil && st.SkippedVersion != u.offerRelease.Version {
				u.available = u.offerRelease.Version
				return
			}
			u.available = ""
		})
		return
	}
	u.failed = time.Time{}
	u.installFailed = time.Time{}
	u.mu.Unlock()
	t := u.now()
	u.updateState(func(st *updaterPersistedState) {
		st.LastCheck = t
		if u.installed != nil {
			u.available = u.installed.Version
			return
		}
		u.available = version
		if !user && st.SkippedVersion == version {
			u.available = ""
		}
	})
}

// CheckForUpdates starts a user-initiated update check and brings the Update
// Window to the front immediately.
func (u *appUpdater) CheckForUpdates() {
	go u.runCheck(true)
}

// OpenOfferOrCheck opens the Update Window immediately with an already-found
// update (for example from the Dynamic Island card or tray badge), or falls
// back to CheckForUpdates if no update is cached in memory.
func (u *appUpdater) OpenOfferOrCheck() {
	u.load()
	u.mu.Lock()
	installed := u.installed
	offer := u.offerRelease
	autoDl := u.state.AutomaticDownloads
	rb := u.rolledBackVer
	u.mu.Unlock()

	if installed != nil {
		u.dismissIslandUpdate(installed.Version)
		u.presentReady(installed, rb)
		u.openWindow()
		return
	}
	if offer != nil {
		u.dismissIslandUpdate(offer.Version)
		u.presentOffer(offer, autoDl, rb)
		u.openWindow()
		return
	}
	u.CheckForUpdates()
}

func (u *appUpdater) dismissIslandUpdate(ver string) {
	if u.a == nil || u.a.island == nil {
		return
	}
	di := u.a.island
	di.onUI(func() {
		di.dismissUpdateForVersion(ver)
	})
}

func (u *appUpdater) runCheck(user bool) {
	u.load()
	u.mu.Lock()
	if u.closed.Load() {
		u.mu.Unlock()
		return
	}
	if u.installing {
		u.mu.Unlock()
		if user {
			u.openWindow()
		}
		return
	}
	if u.installed != nil {
		installed := u.installed
		rb := u.rolledBackVer
		u.mu.Unlock()
		if user {
			u.dismissIslandUpdate(installed.Version)
			u.presentReady(installed, rb)
			u.openWindow()
		}
		return
	}
	if u.checking {
		promoted := false
		if user && !u.checkUser {
			u.checkUser = true
			promoted = true
		}
		rb := u.rolledBackVer
		u.mu.Unlock()
		if promoted {
			u.presentStatus(updaterPhaseChecking, "", "", rb)
		}
		if user {
			u.openWindow()
		}
		return
	}
	u.checking = true
	u.checkUser = user
	u.launchChecked = true
	if u.timer != nil {
		u.timer.Stop()
		u.timer = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.checkCancel = cancel
	rb := u.rolledBackVer
	u.mu.Unlock()

	defer func() {
		cancel()
		u.mu.Lock()
		u.checking = false
		u.checkUser = false
		u.checkCancel = nil
		u.mu.Unlock()
		u.schedule()
	}()

	if u.enabledFn == nil || !u.enabledFn() {
		u.updateState(func(*updaterPersistedState) { u.available = "" })
		u.mu.Lock()
		user = user || u.checkUser
		u.mu.Unlock()
		if user {
			u.presentStatus(updaterPhaseUnavailable, "", "", rb)
			u.openWindow()
		}
		return
	}

	if user {
		u.presentStatus(updaterPhaseChecking, "", "", rb)
		u.openWindow()
	}

	r, err := u.checkFn(ctx)
	if ctx.Err() != nil {
		return
	}
	u.mu.Lock()
	user = user || u.checkUser
	u.mu.Unlock()
	ver := ""
	if err == nil && r != nil {
		ver = strings.TrimSpace(r.Version)
		r.Version = ver
	}
	u.recordCheckOutcome(err, ver, user)

	switch {
	case err != nil:
		if user {
			u.presentStatus(updaterPhaseError, locales.UpdaterCheckErrorTitle(), err.Error(), rb)
			u.openWindow()
		}
		return
	case r == nil:
		u.mu.Lock()
		u.offerRelease = nil
		u.mu.Unlock()
		if user {
			u.presentStatus(updaterPhaseUpToDate, "", "", rb)
			u.openWindow()
		}
		return
	}

	u.mu.Lock()
	skipped := u.state.SkippedVersion == r.Version
	autoDl := u.state.AutomaticDownloads
	u.offerRelease = r
	u.mu.Unlock()

	if !user {
		if skipped {
			return
		}
		if autoDl {
			u.runInstall(r, false)
			return
		}
		// Prepare offer state so clicking the Dynamic Island card or tray item
		// opens the Update Window immediately with release notes ready.
		u.presentOffer(r, autoDl, rb)
		summaryHint := extractReleaseSummaryHint(r.Notes)
		if u.a != nil && u.a.island != nil {
			di := u.a.island
			di.onUI(func() {
				if u.closed.Load() {
					return
				}
				if !di.onUpdateAvailable(r.Version, summaryHint) {
					u.openWindow()
				}
			})
			return
		}
		u.openWindow()
		return
	}

	u.dismissIslandUpdate(r.Version)
	u.presentOffer(r, autoDl, rb)
	u.openWindow()
}

func (u *appUpdater) startInstallFromUI() {
	u.mu.Lock()
	if u.closed.Load() || u.installing {
		u.mu.Unlock()
		return
	}
	if u.installed != nil {
		installed := u.installed
		rb := u.rolledBackVer
		u.mu.Unlock()
		u.presentReady(installed, rb)
		return
	}
	if u.offerRelease == nil {
		u.mu.Unlock()
		return
	}
	r := u.offerRelease
	u.mu.Unlock()
	go u.runInstall(r, true)
}

func (u *appUpdater) runInstall(r *updaterRelease, interactive bool) {
	if r == nil || r.Install == nil {
		return
	}
	u.mu.Lock()
	if u.closed.Load() || u.installing || u.installed != nil {
		u.mu.Unlock()
		return
	}
	u.installing = true
	ctx, cancel := context.WithCancel(context.Background())
	u.installCancel = cancel
	rb := u.rolledBackVer
	u.mu.Unlock()

	defer func() {
		cancel()
		u.mu.Lock()
		u.installing = false
		u.installCancel = nil
		u.mu.Unlock()
		u.schedule()
	}()

	if interactive {
		u.dismissIslandUpdate(r.Version)
		u.postUI(func() {
			u.installBusySig.Set(true)
			u.phaseSig.Set(updaterPhaseDownloading)
			u.versionSig.Set(r.Version)
			u.progressSig.Set(-1)
			u.progressTextSig.Set("")
		})
	}

	var lastEmit time.Time
	err := r.Install(ctx, func(downloaded, total int64) {
		if !interactive {
			return
		}
		if total > 0 && downloaded >= total {
			u.postUI(func() {
				u.phaseSig.Set(updaterPhaseInstalling)
				u.progressSig.Set(-1)
				u.progressTextSig.Set("")
			})
			return
		}
		now := u.now()
		if !lastEmit.IsZero() && now.Sub(lastEmit) < 60*time.Millisecond {
			return
		}
		lastEmit = now
		prog := float64(-1)
		txt := ""
		if total > 0 {
			prog = min(max(float64(downloaded)/float64(total), 0), 1)
			txt = locales.UpdaterDownloadProgress(formatUpdaterMB(downloaded), formatUpdaterMB(total))
		}
		u.postUI(func() {
			u.phaseSig.Set(updaterPhaseDownloading)
			u.progressSig.Set(prog)
			u.progressTextSig.Set(txt)
		})
	})

	if ctx.Err() != nil {
		if interactive {
			u.postUI(func() {
				u.installBusySig.Set(false)
			})
		}
		return
	}

	if err != nil {
		if interactive {
			u.postUI(func() {
				u.installBusySig.Set(false)
			})
			u.presentStatus(updaterPhaseError, locales.UpdaterInstallErrorTitle(), err.Error(), rb)
			u.openWindow()
		} else {
			u.mu.Lock()
			u.installFailed = u.now()
			u.mu.Unlock()
		}
		return
	}

	u.mu.Lock()
	u.installed = r
	u.offerRelease = r
	u.installFailed = time.Time{}
	u.mu.Unlock()
	u.updateState(func(*updaterPersistedState) {
		u.available = r.Version
	})
	if interactive {
		u.presentReady(r, rb)
		u.openWindow()
	} else if u.winAtomic.Load() != nil {
		// Transition an already-open Update Window to Ready so the user sees
		// Install & Relaunch rather than a stale Install button.
		u.presentReady(r, rb)
	}
}

func (u *appUpdater) skipCurrentVersion() {
	u.mu.Lock()
	var ver string
	if u.offerRelease != nil {
		ver = u.offerRelease.Version
	}
	u.offerRelease = nil
	u.mu.Unlock()
	if ver != "" {
		u.updateState(func(st *updaterPersistedState) {
			st.SkippedVersion = ver
			u.available = ""
		})
		u.dismissIslandUpdate(ver)
	}
	u.closeWindow()
}

func (u *appUpdater) cancelActiveOrClose() {
	u.mu.Lock()
	checkCancel := u.checkCancel
	installCancel := u.installCancel
	installing := u.installing
	u.mu.Unlock()
	if installing && u.phaseSig.Peek() == updaterPhaseInstalling {
		// Already verifying/staging final bundle; do not interrupt mid-swap.
		return
	}
	if checkCancel != nil {
		checkCancel()
	}
	if installCancel != nil {
		installCancel()
	}
	u.closeWindow()
}

func (u *appUpdater) relaunchNow() {
	if u.relaunchFn != nil {
		u.relaunchFn()
	}
}

func (u *appUpdater) presentStatus(phase updaterPhase, errTitle, errDetail, rolledBack string) {
	u.postUI(func() {
		u.cancelAI()
		u.liveSelectedText = ""
		u.lastSelParts = nil
		u.phaseSig.Set(phase)
		u.currentVersionSig.Set(u.currentVersion())
		if u.a != nil {
			u.activeThemeSig.Set(core.ResolveActiveTheme(u.a.config()))
		}
		u.rolledBackSig.Set(rolledBack)
		u.errorTitleSig.Set(errTitle)
		u.errorDetailSig.Set(errDetail)
		u.progressSig.Set(-1)
		u.progressTextSig.Set("")
		u.installBusySig.Set(false)
		if phase == updaterPhaseChecking || phase == updaterPhaseUpToDate || phase == updaterPhaseUnavailable || phase == updaterPhaseError {
			u.rawNotesSig.Set("")
			u.displayNotesSig.Set("")
			u.notesStreamDoneSig.Set(true)
			u.notesErrSig.Set("")
			u.notesNeedProviderSig.Set(false)
			u.notesCachedSig.Set(false)
			u.notesModeSig.Set(updaterNotesModeOriginal)
			u.resizeWindowForRelease(false)
		}
		if u.a != nil {
			u.a.syncCopyMenuItem()
		}
	})
}

func (u *appUpdater) presentOffer(r *updaterRelease, autoDl bool, rolledBack string) {
	u.postUI(func() {
		u.cancelAI()
		u.liveSelectedText = ""
		u.lastSelParts = nil
		cfg := core.DefaultConfig()
		if u.a != nil {
			cfg = u.a.config()
			u.activeThemeSig.Set(core.ResolveActiveTheme(cfg))
		}
		u.syncTargetLangChoices(cfg)
		notes := strings.TrimSpace(r.Notes)
		u.phaseSig.Set(updaterPhaseAvailable)
		u.versionSig.Set(r.Version)
		u.currentVersionSig.Set(u.currentVersion())
		u.rolledBackSig.Set(rolledBack)
		u.rawNotesSig.Set(notes)
		u.notesModeSig.Set(updaterNotesModeOriginal)
		u.displayNotesSig.Set(notes)
		u.notesStreamDoneSig.Set(true)
		u.notesBusySig.Set(false)
		u.notesCachedSig.Set(false)
		u.notesErrSig.Set("")
		u.notesNeedProviderSig.Set(false)
		u.copiedSig.Set(false)
		u.installBusySig.Set(false)
		u.autoDownloadSig.Set(autoDl)
		u.resizeWindowForRelease(notes != "")
		if u.a != nil {
			u.a.syncCopyMenuItem()
		}
	})
}

func (u *appUpdater) presentReady(r *updaterRelease, rolledBack string) {
	u.postUI(func() {
		cfg := core.DefaultConfig()
		if u.a != nil {
			cfg = u.a.config()
			u.activeThemeSig.Set(core.ResolveActiveTheme(cfg))
		}
		u.installBusySig.Set(false)
		u.phaseSig.Set(updaterPhaseReady)
		u.versionSig.Set(r.Version)
		u.currentVersionSig.Set(u.currentVersion())
		u.rolledBackSig.Set(rolledBack)
		u.progressSig.Set(1)
		u.progressTextSig.Set("")
		notes := strings.TrimSpace(r.Notes)
		if notes != u.rawNotesSig.Peek() {
			u.cancelAI()
			u.liveSelectedText = ""
			u.lastSelParts = nil
			u.syncTargetLangChoices(cfg)
			u.rawNotesSig.Set(notes)
			u.notesModeSig.Set(updaterNotesModeOriginal)
			u.displayNotesSig.Set(notes)
			u.notesStreamDoneSig.Set(true)
			u.notesBusySig.Set(false)
			u.notesCachedSig.Set(false)
			u.notesErrSig.Set("")
			u.notesNeedProviderSig.Set(false)
			u.copiedSig.Set(false)
		}
		u.resizeWindowForRelease(u.rawNotesSig.Peek() != "")
		if u.a != nil {
			u.a.syncCopyMenuItem()
		}
	})
}

func (u *appUpdater) resizeWindowForRelease(release bool) {
	w := u.winAtomic.Load()
	if w == nil || w.IsDestroyed() || u.winReleaseSize == release {
		return
	}
	u.winReleaseSize = release
	if release {
		w.SetSize(updaterReleaseWidth, updaterReleaseHeight)
	} else {
		w.SetSize(updaterCompactWidth, updaterCompactHeight)
	}
	w.Center()
}

func (u *appUpdater) openWindow() {
	if u.openWindowFn != nil {
		u.openWindowFn()
		return
	}
	u.runOnMain(func() {
		if u.closed.Load() {
			return
		}
		mygo.App.Focus()
		if w := u.win; w != nil && !w.IsDestroyed() {
			w.Show()
			w.Focus()
			return
		}
		if u.a != nil {
			u.activeThemeSig.Set(core.ResolveActiveTheme(u.a.config()))
		}
		release := u.rawNotesSig.Peek() != ""
		w, h := updaterCompactWidth, updaterCompactHeight
		if release {
			w, h = updaterReleaseWidth, updaterReleaseHeight
		}
		opts := mygo.WindowOptions{
			Title:             locales.UpdaterWindowTitle(appName()),
			Width:             w,
			Height:            h,
			DisableResize:     true,
			DisableMaximize:   true,
			DisableFullScreen: true,
			Content:           ui.View(u.view),
		}
		if runtime.GOOS == "darwin" {
			opts.TitleBarStyle = mygo.TitleBarHiddenInset
		}
		win := mygo.NewWindow(opts)
		u.win = win
		u.winAtomic.Store(win)
		u.winReleaseSize = release
		u.unregisterTouch = registerTouchWindowPolicy(win, touchWindowPolicy{
			classify: func(x, y, _, _ float64) touchPanMode {
				return ui.Untrack(func() touchPanMode {
					if u.uiCtx != nil && (u.uiCtx.FocusInOverlay() || u.uiCtx.PopoverMenuOpen()) {
						return touchPanScroll
					}
					if uiElementContains(u.topBarEl, x, y) || uiElementContains(u.heroDragEl, x, y) {
						return touchPanDragWindow
					}
					return touchPanScroll
				})
			},
		})
		win.OnFocus(func() {
			if u.a != nil {
				u.a.syncCopyMenuItem()
			}
		})
		win.OnBlur(func() {
			if u.a != nil {
				u.a.syncCopyMenuItem()
			}
		})
		win.OnClosed(func() {
			if u.unregisterTouch != nil {
				u.unregisterTouch()
				u.unregisterTouch = nil
			}
			u.win = nil
			u.winAtomic.Store(nil)
			u.uiCtx = nil
			u.viewMounted = false
			u.liveSelectedText = ""
			u.lastSelParts = nil
			u.copyGen++
			if u.copyTimer != nil {
				u.copyTimer.Stop()
				u.copyTimer = nil
			}
			u.cancelAI()
			u.mu.Lock()
			if u.checking && u.checkCancel != nil {
				u.checkCancel()
			}
			if u.installing && u.installCancel != nil && u.phaseSig.Peek() == updaterPhaseDownloading {
				u.installCancel()
			}
			u.mu.Unlock()
			if u.a != nil {
				u.a.syncCopyMenuItem()
			}
		})
		win.Center()
		win.Show()
		win.Focus()
	})
}

func (u *appUpdater) closeWindow() {
	u.runOnMain(func() {
		if w := u.win; w != nil && !w.IsDestroyed() {
			w.Close()
		}
	})
}

func (u *appUpdater) syncTheme(cfg core.Config) {
	if w := u.winAtomic.Load(); w != nil && !w.IsDestroyed() {
		w.Update(func() {
			if !w.IsDestroyed() {
				applyConfigTheme(cfg)
				u.activeThemeSig.Set(core.ResolveActiveTheme(cfg))
				u.syncTargetLangChoices(cfg)
			}
		})
	}
}

func (u *appUpdater) refreshLocaleChrome() {
	if w := u.winAtomic.Load(); w != nil && !w.IsDestroyed() {
		w.SetTitle(locales.UpdaterWindowTitle(appName()))
		w.Update(func() {
			if !w.IsDestroyed() && u.a != nil {
				u.syncTargetLangChoices(u.a.config())
			}
		})
	}
}

func (u *appUpdater) syncTargetLangChoices(cfg core.Config) {
	defLang := resolveUpdaterTargetLang(u.currentLocale(), cfg)
	opts := updaterTargetLanguageOptions(defLang, cfg)
	u.targetLangOptionsSig.Set(opts)
	cur := strings.TrimSpace(u.targetLangSig.Peek())
	if !u.userOverrodeLang || cur == "" || !slices.Contains(opts, cur) {
		if cur != defLang {
			u.quietTargetLang = defLang
			u.targetLangSig.Set(defLang)
		}
	}
}

// resolveUpdaterTargetLang picks the default changelog translation/summary
// language: follow Myaoi's active UI language whenever it is non-English;
// fall back to the user's configured main panel TargetLang when UI is English.
func resolveUpdaterTargetLang(uiLocale string, cfg core.Config) string {
	loc := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(uiLocale), "_", "-"))
	switch {
	case strings.HasPrefix(loc, "zh-hant") || loc == "zh-tw" || loc == "zh-hk" || loc == "zh-mo":
		return "繁體中文"
	case loc == "zh" || strings.HasPrefix(loc, "zh-hans") || loc == "zh-cn" || loc == "zh-sg":
		return "简体中文"
	case loc != "" && !strings.HasPrefix(loc, "en"):
		norm := i18n.Normalize(loc)
		allLangs := cfg.AllTargetLanguages()
		canonical := func(cand string) string {
			for _, existing := range allLangs {
				if strings.EqualFold(existing, cand) {
					return existing
				}
			}
			return cand
		}
		if name := strings.TrimSpace(i18n.Autonym(norm)); name != "" {
			if valid, err := core.ValidateCustomTargetLang(name); err == nil {
				return canonical(valid)
			}
		}
		for _, preset := range localePresets {
			if strings.EqualFold(preset.Tag, norm) || strings.HasPrefix(norm, strings.ToLower(preset.Tag)+"-") {
				clean := strings.TrimSpace(strings.Split(preset.Label, "(")[0])
				if valid, err := core.ValidateCustomTargetLang(clean); err == nil {
					return canonical(valid)
				}
			}
		}
	}
	if t := strings.TrimSpace(cfg.TargetLang); t != "" && !strings.EqualFold(t, "English") {
		if valid, err := core.ValidateCustomTargetLang(t); err == nil {
			return valid
		}
	}
	return "简体中文"
}

func updaterTargetLanguageOptions(defaultLang string, cfg core.Config) []string {
	base := cfg.AllTargetLanguages()
	out := make([]string, 0, len(base)+1)
	seen := make(map[string]bool, len(base)+1)
	add := func(lang string) {
		lang = strings.TrimSpace(lang)
		if lang == "" {
			return
		}
		k := strings.ToLower(lang)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, lang)
	}
	if defaultLang != "" && !slices.ContainsFunc(base, func(x string) bool { return strings.EqualFold(x, defaultLang) }) {
		add(defaultLang)
	}
	for _, lang := range base {
		add(lang)
	}
	return out
}

func (u *appUpdater) cancelAI() {
	u.aiGen++
	u.aiCancelMu.Lock()
	cancel := u.aiCancel
	u.aiCancel = nil
	u.aiCancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
	u.notesBusySig.Set(false)
}

func (u *appUpdater) selectNotesMode(mode int, forceRefresh bool) {
	u.liveSelectedText = ""
	u.lastSelParts = nil
	raw := u.rawNotesSig.Peek()
	u.notesModeSig.Set(mode)
	if mode == updaterNotesModeOriginal {
		u.cancelAI()
		u.notesCachedSig.Set(false)
		u.notesErrSig.Set("")
		u.notesNeedProviderSig.Set(false)
		u.displayNotesSig.Set(raw)
		u.notesStreamDoneSig.Set(true)
		return
	}
	if strings.TrimSpace(raw) == "" {
		u.cancelAI()
		u.displayNotesSig.Set("")
		u.notesStreamDoneSig.Set(true)
		return
	}

	coreMode := core.ReleaseNotesTranslate
	if mode == updaterNotesModeSummary {
		coreMode = core.ReleaseNotesSummary
	}
	ver := u.versionSig.Peek()
	lang := strings.TrimSpace(u.targetLangSig.Peek())
	if lang == "" {
		cfg := core.DefaultConfig()
		if u.a != nil {
			cfg = u.a.config()
		}
		lang = resolveUpdaterTargetLang(u.currentLocale(), cfg)
	}

	if !forceRefresh {
		if cached, ok := u.cache().get(ver, lang, coreMode, raw); ok {
			u.cancelAI()
			u.notesErrSig.Set("")
			u.notesNeedProviderSig.Set(false)
			u.notesCachedSig.Set(true)
			u.displayNotesSig.Set(cached)
			u.notesStreamDoneSig.Set(true)
			return
		}
	}

	u.cancelAI()
	if u.a == nil || u.a.kernel == nil {
		u.notesErrSig.Set(localizeCoreError(core.ErrNoProvider))
		u.notesNeedProviderSig.Set(true)
		u.displayNotesSig.Set(raw)
		u.notesStreamDoneSig.Set(true)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	u.aiCancelMu.Lock()
	u.aiCancel = cancel
	u.aiCancelMu.Unlock()
	gen := u.aiGen
	u.notesBusySig.Set(true)
	u.notesCachedSig.Set(false)
	u.notesErrSig.Set("")
	u.notesNeedProviderSig.Set(false)
	u.displayNotesSig.Set("")
	u.notesStreamDoneSig.Set(false)

	go func() {
		defer cancel()
		var buf strings.Builder
		res, err := u.a.kernel.TranslateReleaseNotes(ctx, core.ReleaseNotesRequest{
			Markdown:   raw,
			Version:    ver,
			TargetLang: lang,
			Mode:       coreMode,
		}, func(delta string) {
			buf.WriteString(delta)
			cur := buf.String()
			u.postUI(func() {
				if u.aiGen != gen || u.notesModeSig.Peek() != mode {
					return
				}
				u.displayNotesSig.Set(cur)
			})
		})
		if ctx.Err() == context.Canceled {
			return
		}
		if err != nil {
			needsProv := isProviderConfigError(err)
			errMsg := localizeCoreError(err)
			u.postUI(func() {
				if u.aiGen != gen || u.notesModeSig.Peek() != mode {
					return
				}
				u.aiCancelMu.Lock()
				u.aiCancel = nil
				u.aiCancelMu.Unlock()
				u.notesBusySig.Set(false)
				u.notesStreamDoneSig.Set(true)
				u.notesErrSig.Set(errMsg)
				u.notesNeedProviderSig.Set(needsProv)
				// Keep the original release notes visible when nothing streamed
				// so the user can still read, select, or install uninterrupted.
				if strings.TrimSpace(u.displayNotesSig.Peek()) == "" {
					u.displayNotesSig.Set(raw)
				}
			})
			return
		}
		finalText := strings.TrimSpace(res.Text)
		if finalText == "" {
			finalText = strings.TrimSpace(buf.String())
		}
		if finalText != "" {
			u.cache().put(ver, lang, coreMode, raw, finalText, u.now())
		}
		u.postUI(func() {
			if u.aiGen != gen || u.notesModeSig.Peek() != mode {
				return
			}
			u.aiCancelMu.Lock()
			u.aiCancel = nil
			u.aiCancelMu.Unlock()
			u.notesBusySig.Set(false)
			u.notesStreamDoneSig.Set(true)
			u.notesCachedSig.Set(false)
			u.notesErrSig.Set("")
			u.notesNeedProviderSig.Set(false)
			if finalText != "" {
				u.displayNotesSig.Set(finalText)
			}
		})
	}()
}

func isProviderConfigError(err error) bool {
	return errors.Is(err, core.ErrNoProvider) ||
		errors.Is(err, core.ErrNoAPIKey) ||
		errors.Is(err, core.ErrNoModel) ||
		errors.Is(err, core.ErrWBNotSignedIn) ||
		errors.Is(err, core.ErrWBExpired) ||
		errors.Is(err, core.ErrChatGPTNotSignedIn) ||
		errors.Is(err, core.ErrChatGPTExpired)
}

func (u *appUpdater) isFocused() bool {
	if u.testFocused {
		return true
	}
	w := u.winAtomic.Load()
	return w != nil && !w.IsDestroyed() && w.IsVisible() && w.IsFocused()
}

func (u *appUpdater) activeSelectedText() (string, bool) {
	sel := strings.TrimSpace(u.liveSelectedText)
	if sel == "" {
		return "", false
	}
	if u.isFocused() {
		return sel, true
	}
	return "", false
}

func (u *appUpdater) hasCopyableFocus() bool {
	return u.isFocused() && u.activeNotesForCopy() != ""
}

func (u *appUpdater) activeNotesForCopy() string {
	if sel := strings.TrimSpace(u.liveSelectedText); sel != "" {
		return sel
	}
	if disp := strings.TrimSpace(u.displayNotesSig.Peek()); disp != "" {
		return disp
	}
	return strings.TrimSpace(u.rawNotesSig.Peek())
}

func (u *appUpdater) copySelectionOrAll() bool {
	txt := u.activeNotesForCopy()
	if txt == "" {
		return false
	}
	if u.a != nil && u.a.clip != nil {
		_ = u.a.clip.Write(transfer.TextData(txt))
	} else if u.uiCtx != nil {
		u.uiCtx.WriteClipboard(txt)
	}
	u.flashCopied()
	return true
}

func (u *appUpdater) copyIfFocused() bool {
	if !u.isFocused() {
		return false
	}
	// Always consume Cmd+C when the Update Window holds focus so a status view
	// without release notes never silently copies a stale Main Panel result.
	u.copySelectionOrAll()
	return true
}

func (u *appUpdater) flashCopied() {
	u.copyGen++
	gen := u.copyGen
	if u.copyTimer != nil {
		u.copyTimer.Stop()
		u.copyTimer = nil
	}
	u.copiedSig.Set(true)
	if u.winAtomic.Load() == nil && u.testPost == nil {
		return
	}
	u.copyTimer = time.AfterFunc(updaterCopiedFlashDur, func() {
		u.postUI(func() {
			if u.copyGen != gen {
				return
			}
			u.copiedSig.Set(false)
		})
	})
}

// sendTextToPanel opens Myaoi's AlwaysOnTop Main Panel with text selected from
// the Update Window while keeping the Update Window open beside/behind it.
func (u *appUpdater) sendTextToPanel(text string) {
	text = strings.TrimSpace(text)
	if text == "" || u.a == nil {
		return
	}
	a := u.a
	a.onPanel(func() {
		a.panel.source = core.SourceContext{
			AppID:   "me.ayuilos.myaoi",
			AppName: appName(),
			Origin:  core.OriginSelection,
		}
		a.panel.loadSelection(text, true)
		// The Update Window is read-only: keep ⌘↵ Replace disabled.
		a.panel.fromSelection.Set(false)
		a.panel.sourceAppName.Set(appName())
		a.panel.suggestedFlows.Set(a.workspace().SuggestedFlows(a.panel.source, core.MediaText))
		a.panel.saveActiveSession()
		a.run()
		a.show()
	})
}

func (u *appUpdater) fireSelectionTrigger(text string, parts []ui.SelectedText) {
	if u.a == nil || u.a.trigger == nil || !u.a.config().SelectionTrigger {
		return
	}
	var pt mygo.Point
	hasBounds := false
	if len(parts) > 0 {
		b := parts[len(parts)-1].Element.Bounds()
		if b.W > 0 || b.H > 0 {
			pt = mygo.Point{X: int(b.X + b.W/2), Y: int(b.Y + b.H)}
			hasBounds = true
		}
	}
	if w := u.winAtomic.Load(); w != nil && !w.IsDestroyed() {
		if u.directTouchFn != nil && u.directTouchFn() && hasBounds {
			wx, wy := w.Position()
			pt.X += wx
			pt.Y += wy
		} else if u.cursorPointFn != nil {
			pt = u.cursorPointFn()
		}
	}
	t := u.a.trigger
	t.gen++
	if t.showHook != nil {
		t.showHook(text, false, pt)
		return
	}
	t.showAtWithOrigin(text, false, true, pt)
}

func joinSelectedTexts(parts []ui.SelectedText) string {
	if len(parts) == 0 {
		return ""
	}
	var b strings.Builder
	wrote := 0
	for _, p := range parts {
		runes := []rune(p.Text)
		start := min(max(p.Start, 0), len(runes))
		end := min(max(p.End, start), len(runes))
		if start == end {
			continue
		}
		if wrote > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(string(runes[start:end]))
		wrote++
	}
	return b.String()
}

func extractReleaseSummaryHint(md string) string {
	for _, raw := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "![") || strings.HasPrefix(line, "```") {
			continue
		}
		line = strings.TrimLeft(line, "-*+• ")
		line = strings.ReplaceAll(line, "**", "")
		line = strings.ReplaceAll(line, "`", "")
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

func formatUpdaterMB(bytes int64) string {
	if bytes <= 0 {
		return "0.0 MB"
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
}

var (
	updSquircleBase = s.Of(
		s.Background(s.LightDark(s.RGB(255, 255, 255), s.Palette.Surface.Alpha(0.92))),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.65)),
		s.Shadow(
			s.BoxShadow{Y: 8, Blur: 22, Color: s.Palette.Accent.Alpha(0.16)},
			s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, 0.06)},
		),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	)
	updSquircleStyle = s.Of(
		updSquircleBase,
		s.Width(48),
		s.Height(48),
		s.Radius(14),
	)
	updSquircleLgStyle = s.Of(
		updSquircleBase,
		s.Width(52),
		s.Height(52),
		s.Radius(16),
	)
	updCapsuleTrack = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Padding(3),
		s.Radius(999),
		s.Background(s.Palette.Text.Alpha(0.06)),
		s.Gap(2),
		s.NoShrink(true),
	)
	updCapsuleBtn = s.Of(
		s.Padding(4, 14),
		s.Radius(999),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.MinHeight(0),
		s.NoShrink(true),
		s.NoWrap(true),
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.BorderWidth(0),
		s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.TextColor(s.Palette.Text)),
	)
	updCapsuleBtnActive = s.Of(
		updCapsuleBtn,
		s.Background(s.LightDark(s.RGB(255, 255, 255), s.Palette.SurfaceHover)),
		s.TextColor(s.Palette.Text),
		s.FontWeight(s.Semibold),
		s.Hover(s.Background(s.LightDark(s.RGB(255, 255, 255), s.Palette.SurfaceHover)), s.TextColor(s.Palette.Text)),
		cardShadow,
	)
	updFrostedCard = s.Of(
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(0),
		s.Radius(18),
		s.Background(s.Palette.Surface.Alpha(0.78)),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.70)),
		s.Overflow(s.Clip),
		cardShadow,
	)
	updGhostChip = s.Of(
		s.Padding(2, 8),
		s.Radius(999),
		s.FontSize(11.5),
		s.FontWeight(s.Medium),
		s.MinHeight(0),
		s.NoShrink(true),
		s.NoWrap(true),
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.BorderWidth(0),
		s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.Text.Alpha(0.06)), s.TextColor(s.Palette.Text)),
	)
	updGhostChipAccent = s.Of(
		updGhostChip,
		s.TextColor(s.Palette.Accent),
		s.FontWeight(s.Semibold),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.10)), s.TextColor(s.Palette.Accent)),
	)
	updLangSelect = s.Of(
		s.FontSize(11.5),
		s.MinHeight(0),
		s.Padding(2, 8),
		s.Radius(999),
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.BorderWidth(0),
		s.TextColor(s.Palette.TextMuted),
		s.NoShrink(true),
		s.Hover(s.Background(s.Palette.Text.Alpha(0.06)), s.TextColor(s.Palette.Text)),
	)
	updFooterStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(12),
		s.Padding(14, 36, 22, 36),
		s.NoShrink(true),
	)
)

func (u *appUpdater) view() {
	c := ui.Current()
	u.uiCtx = c
	postFn := c.Post
	u.viewPostAtomic.Store(&postFn)
	u.viewMounted = true
	cfg := core.DefaultConfig()
	if u.a != nil {
		cfg = u.a.config()
	}
	applyConfigTheme(cfg)
	ui.OnCleanup(func() {
		u.viewMounted = false
		u.liveSelectedText = ""
		u.lastSelParts = nil
		if u.uiCtx == c {
			u.uiCtx = nil
		}
		u.viewPostAtomic.CompareAndSwap(&postFn, nil)
	})

	ui.Shortcut(ui.Cmd, ui.KeyW, u.closeWindow)
	ui.Shortcut(ui.Cmd, ui.KeyC, func() { u.copySelectionOrAll() })
	ui.Shortcut(0, ui.KeyEscape, func() {
		if c.FocusInOverlay() || c.PopoverMenuOpen() {
			return
		}
		switch u.phaseSig.Peek() {
		case updaterPhaseChecking, updaterPhaseDownloading:
			u.cancelActiveOrClose()
		case updaterPhaseInstalling:
			// Do not cancel mid-install bundle swap.
		default:
			u.closeWindow()
		}
	})
	ui.Shortcut(0, ui.KeyEnter, func() {
		if c.FocusInOverlay() || c.PopoverMenuOpen() {
			return
		}
		switch {
		case u.skipBtnEl.Valid() && u.skipBtnEl.Focused():
			u.skipCurrentVersion()
			return
		case u.laterBtnEl.Valid() && u.laterBtnEl.Focused():
			u.closeWindow()
			return
		case u.recheckBtnEl.Valid() && u.recheckBtnEl.Focused():
			u.CheckForUpdates()
			return
		}
		switch u.phaseSig.Peek() {
		case updaterPhaseAvailable:
			u.startInstallFromUI()
		case updaterPhaseReady:
			u.relaunchNow()
		case updaterPhaseUpToDate, updaterPhaseUnavailable, updaterPhaseError:
			u.closeWindow()
		}
	})

	// Watch inline target-language changes and trigger translation/summary
	// immediately when an AI tab is active. Value-based quietTargetLang guard
	// survives MyGo's batched reactive.Handle flush.
	langMounted := false
	ui.Watch(u.targetLangSig.Get, func(lang, prev string) {
		if !langMounted {
			langMounted = true
			return
		}
		if lang == "" || lang == prev {
			return
		}
		if u.quietTargetLang != "" && u.quietTargetLang == lang {
			u.quietTargetLang = ""
			return
		}
		u.quietTargetLang = ""
		u.userOverrodeLang = true
		if mode := u.notesModeSig.Peek(); mode == updaterNotesModeTranslate || mode == updaterNotesModeSummary {
			u.selectNotesMode(mode, false)
		}
	})

	isReleaseMemo := ui.NewMemo(func() bool {
		p := u.phaseSig.Get()
		return (p == updaterPhaseAvailable || p == updaterPhaseDownloading || p == updaterPhaseInstalling || p == updaterPhaseReady) &&
			u.rawNotesSig.Get() != ""
	})

	ui.Column().Style(s.Dynamic(func() s.Attr {
		return obPageStyleForTheme(u.activeThemeSig.Get())
	})).Children(func() {
		u.topBar()
		ui.Show(isReleaseMemo.Get, u.releaseSheetView, u.compactSheetView)
	})
}

func (u *appUpdater) topBar() {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Row().Ref(&u.topBarEl).DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		left, right := float32(18), float32(18)
		if b.Left > 0 {
			left = b.Left + 10
		}
		if b.Right > 0 {
			right = b.Right + 10
		}
		h := float32(38)
		if b.Height > 0 && b.Height+6 > h {
			h = b.Height + 6
		}
		if runtime.GOOS != "darwin" && b.Height == 0 {
			p := u.phaseSig.Get()
			isRel := (p == updaterPhaseAvailable || p == updaterPhaseDownloading || p == updaterPhaseInstalling || p == updaterPhaseReady) && u.rawNotesSig.Get() != ""
			if isRel {
				h = 34
			} else {
				h = 16
			}
		}
		return s.Of(obTopBar, s.Height(h), s.Padding(float32(6), right, float32(0), left))
	})).Children(func() {
		ui.Spacer()
		ui.Show(func() bool {
			return u.phaseSig.Get() == updaterPhaseAvailable && u.rawNotesSig.Get() != ""
		}, func() {
			ui.Button(locales.UpdaterSkipVersionBtn).Ref(&u.skipBtnEl).Style(obTopSkip).OnClick(u.skipCurrentVersion)
		})
	})
}

func (u *appUpdater) titleText() string {
	switch u.phaseSig.Get() {
	case updaterPhaseChecking:
		return locales.UpdaterCheckingTitle()
	case updaterPhaseUpToDate:
		return locales.UpdaterUpToDateTitle()
	case updaterPhaseUnavailable:
		return locales.UpdaterUnavailableTitle()
	case updaterPhaseError:
		if t := u.errorTitleSig.Get(); t != "" {
			return t
		}
		return locales.UpdaterCheckErrorTitle()
	case updaterPhaseAvailable:
		return locales.UpdaterAvailableTitle(u.versionSig.Get())
	case updaterPhaseDownloading:
		return locales.UpdaterDownloadingTitle(u.versionSig.Get())
	case updaterPhaseInstalling:
		return locales.UpdaterInstallingTitle()
	case updaterPhaseReady:
		return locales.UpdaterReadyTitle(u.versionSig.Get())
	default:
		return locales.UpdaterWindowTitle(appName())
	}
}

func (u *appUpdater) subtitleText() string {
	switch u.phaseSig.Get() {
	case updaterPhaseChecking:
		return locales.UpdaterCheckingSub()
	case updaterPhaseUpToDate:
		return locales.UpdaterUpToDateSub(appName(), u.currentVersionSig.Get())
	case updaterPhaseUnavailable:
		if u.isDevFn != nil && u.isDevFn() {
			return locales.UpdaterUnavailableDevSub()
		}
		return locales.UpdaterUnavailableSub(appName())
	case updaterPhaseError:
		return u.errorDetailSig.Get()
	case updaterPhaseAvailable:
		return locales.UpdaterAvailableSub(u.currentVersionSig.Get())
	case updaterPhaseDownloading:
		return locales.UpdaterDownloadingSub()
	case updaterPhaseInstalling:
		return locales.UpdaterAvailableSub(u.currentVersionSig.Get())
	case updaterPhaseReady:
		return locales.UpdaterReadySub(appName(), u.versionSig.Get())
	default:
		return ""
	}
}

func (u *appUpdater) rolledBackBanner() {
	ui.Show(func() bool { return u.rolledBackSig.Get() != "" }, func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
			s.Padding(7, 12), s.Radius(12),
			s.Background(s.Palette.Warning.Alpha(0.10)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.28)),
			s.NoShrink(true),
		).Children(func() {
			ui.Icon(iconInfo).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Warning), s.NoShrink(true))
			ui.Text(func() string { return locales.UpdaterRolledBackBanner(u.rolledBackSig.Get()) }).
				Style(s.FontSize(11.5), s.TextColor(s.Palette.Warning), s.TextAlign(s.Center))
		})
	})
}

// compactSheetView renders the centered Apple vertical alert used for status
// phases (Up to Date, Checking, Error, Unavailable) and rare releases without
// published notes.
func (u *appUpdater) compactSheetView() {
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(2, 32, 26, 32), s.Gap(0),
	).Children(func() {
		ui.Column().Ref(&u.heroDragEl).DragWindow().Style(
			s.Width(s.Fill), s.Align(s.Center), s.Gap(0),
		).Children(func() {
			ui.Box().Style(updSquircleLgStyle).Children(func() {
				ui.Icon(iconBrandMark).Style(s.Width(26), s.Height(26), s.TextColor(s.Palette.Accent))
			})
			ui.Text(u.titleText).Style(
				s.Margin(14, 0, 0, 0),
				s.FontSize(19), s.FontWeight(s.Bold),
				s.TextColor(s.Palette.Text), s.TextAlign(s.Center),
			)
			ui.Text(u.subtitleText).Style(s.Dynamic(func() s.Attr {
				maxLines := 3
				if u.rolledBackSig.Get() != "" {
					maxLines = 2
				}
				return s.Of(
					s.Margin(6, 0, 0, 0),
					s.FontSize(13), s.TextColor(s.Palette.TextMuted),
					s.TextAlign(s.Center), s.MaxWidth(308), s.MaxLines(maxLines),
				)
			}))
		})

		ui.Show(func() bool { return u.rolledBackSig.Get() != "" }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Margin(8, 0, 0, 0)).Children(u.rolledBackBanner)
		})

		ui.Show(func() bool {
			p := u.phaseSig.Get()
			return p == updaterPhaseChecking || p == updaterPhaseDownloading || p == updaterPhaseInstalling
		}, func() {
			ui.Box().Style(s.Width(180), s.Margin(12, 0, 0, 0), s.NoShrink(true)).Children(func() {
				ui.ProgressBar(u.progressSig.Get).Label(u.titleText)
			})
		})

		ui.Row().Style(s.Dynamic(func() s.Attr {
			top := float32(20)
			if u.rolledBackSig.Get() != "" {
				top = 12
			}
			return s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
				s.Gap(10), s.Margin(top, 0, 0, 0), s.NoShrink(true),
			)
		})).Children(func() {
			ui.Show(func() bool {
				p := u.phaseSig.Get()
				return p == updaterPhaseUpToDate || p == updaterPhaseUnavailable
			}, func() {
				ui.PrimaryButton(locales.UpdaterOKBtn).Style(obPrimaryButton, s.MinWidth(116)).OnClick(u.closeWindow)
			})
			ui.Show(func() bool { return u.phaseSig.Get() == updaterPhaseError }, func() {
				ui.Button(locales.UpdaterOKBtn).Style(obSecondaryButton, s.MinWidth(84)).OnClick(u.closeWindow)
				ui.PrimaryButton(locales.UpdaterRecheckBtn).Ref(&u.recheckBtnEl).Style(obPrimaryButton).OnClick(u.CheckForUpdates)
			})
			ui.Show(func() bool {
				p := u.phaseSig.Get()
				return p == updaterPhaseChecking || p == updaterPhaseDownloading || p == updaterPhaseInstalling
			}, func() {
				ui.Button(locales.UpdaterCancelBtn).Style(obSecondaryButton, s.MinWidth(96)).
					Disabled(func() bool { return u.phaseSig.Get() == updaterPhaseInstalling }).
					OnClick(u.cancelActiveOrClose)
			})
			ui.Show(func() bool { return u.phaseSig.Get() == updaterPhaseAvailable }, func() {
				ui.Button(locales.UpdaterRemindLaterBtn).Ref(&u.laterBtnEl).Style(obSecondaryButton).OnClick(u.closeWindow)
				ui.PrimaryButton(locales.UpdaterInstallBtn).Style(obPrimaryButton).Disabled(u.installBusySig.Get).OnClick(u.startInstallFromUI)
			})
			ui.Show(func() bool { return u.phaseSig.Get() == updaterPhaseReady }, func() {
				ui.Button(locales.UpdaterLaterBtn).Ref(&u.laterBtnEl).Style(obSecondaryButton).OnClick(u.closeWindow)
				ui.PrimaryButton(locales.UpdaterRelaunchBtn).Style(obPrimaryButton).OnClick(u.relaunchNow)
			})
		})
	})
}

// releaseSheetView renders the Apple Setup-Assistant update sheet aligned with
// Myaoi's Onboarding guide: centered haloed emblem + title + capsule mode
// switcher, frosted reading card, and borderless capsule footer with zero-jump
// inline download progress.
func (u *appUpdater) releaseSheetView() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(0)).Children(func() {
		// Centered Hero (non-button sub-column carries DragWindow + heroDragEl
		// so direct-touch clicks on the capsule switcher never trigger drag).
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 36, 0, 36), s.NoShrink(true)).Children(func() {
			ui.Column().Ref(&u.heroDragEl).DragWindow().Style(
				s.Width(s.Fill), s.Align(s.Center), s.Gap(0),
			).Children(func() {
				ui.Box().Style(updSquircleStyle).Children(func() {
					ui.Icon(iconBrandMark).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Accent))
				})
				ui.Text(u.titleText).Style(
					s.Margin(11, 0, 0, 0),
					s.FontSize(22), s.FontWeight(s.Bold),
					s.TextColor(s.Palette.Text), s.TextAlign(s.Center),
				)
				ui.Text(u.subtitleText).Style(
					s.Margin(4, 0, 0, 0),
					s.FontSize(13), s.TextColor(s.Palette.TextMuted),
					s.TextAlign(s.Center),
				)
			})

			// Centered full-capsule reading mode switcher.
			ui.Row().Style(updCapsuleTrack, s.Margin(12, 0, 0, 0)).Children(func() {
				ui.Button(locales.UpdaterTabOriginal).Style(s.Dynamic(func() s.Attr {
					if u.notesModeSig.Get() == updaterNotesModeOriginal {
						return updCapsuleBtnActive
					}
					return updCapsuleBtn
				})).OnClick(func() { u.selectNotesMode(updaterNotesModeOriginal, false) })

				ui.Button(locales.UpdaterTabTranslate).Style(s.Dynamic(func() s.Attr {
					if u.notesModeSig.Get() == updaterNotesModeTranslate {
						return updCapsuleBtnActive
					}
					return updCapsuleBtn
				})).OnClick(func() { u.selectNotesMode(updaterNotesModeTranslate, false) })

				ui.Button(locales.UpdaterTabSummary).Style(s.Dynamic(func() s.Attr {
					if u.notesModeSig.Get() == updaterNotesModeSummary {
						return updCapsuleBtnActive
					}
					return updCapsuleBtn
				})).OnClick(func() { u.selectNotesMode(updaterNotesModeSummary, false) })
			})
		})

		ui.Show(func() bool { return u.rolledBackSig.Get() != "" }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Padding(10, 36, 0, 36), s.NoShrink(true)).Children(u.rolledBackBanner)
		})

		// Frosted reading stage card (obCard sibling).
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(14, 36, 0, 36)).Children(func() {
			u.releaseNotesCard()
		})

		// Borderless Onboarding-style footer with zero-jump inline progress.
		ui.Row().Style(updFooterStyle).Children(func() {
			ui.Show(func() bool { return u.phaseSig.Get() == updaterPhaseAvailable }, func() {
				ui.Button(locales.UpdaterRemindLaterBtn).Ref(&u.laterBtnEl).Style(obQuietButton).OnClick(u.closeWindow)
				ui.Spacer()
				ui.PrimaryButton(locales.UpdaterInstallBtn).Style(obPrimaryButton).Disabled(u.installBusySig.Get).OnClick(u.startInstallFromUI)
			})
			ui.Show(func() bool {
				p := u.phaseSig.Get()
				return p == updaterPhaseDownloading || p == updaterPhaseInstalling
			}, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Box().Style(
						s.Width(168), s.Height(6), s.Radius(999),
						s.Background(s.Palette.Text.Alpha(0.08)),
						s.Overflow(s.Clip), s.NoShrink(true),
					).Children(func() {
						ui.Box().Style(s.Dynamic(func() s.Attr {
							p := u.progressSig.Get()
							pct := float32(36)
							if p >= 0 {
								pct = float32(min(max(p, 0.05), 1.0) * 100)
							}
							return s.Of(s.Width(s.Percent(pct)), s.Height(6), s.Radius(999), s.Background(s.Palette.Accent))
						}))
					})
					ui.Text(func() string {
						if u.phaseSig.Get() == updaterPhaseInstalling {
							return locales.UpdaterInstallingTitle()
						}
						if txt := u.progressTextSig.Get(); txt != "" {
							return txt
						}
						return locales.UpdaterCheckingSub()
					}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				})
				ui.Button(locales.UpdaterCancelBtn).Style(obSecondaryButton).
					Disabled(func() bool { return u.phaseSig.Get() == updaterPhaseInstalling }).
					OnClick(u.cancelActiveOrClose)
			})
			ui.Show(func() bool { return u.phaseSig.Get() == updaterPhaseReady }, func() {
				ui.Button(locales.UpdaterLaterBtn).Ref(&u.laterBtnEl).Style(obQuietButton).OnClick(u.closeWindow)
				ui.Spacer()
				ui.PrimaryButton(locales.UpdaterRelaunchBtn).Style(obPrimaryButton).OnClick(u.relaunchNow)
			})
		})
	})
}

func (u *appUpdater) releaseNotesCard() {
	var mdEl *markdown.ViewElement
	hasSelSig := ui.NewSignal(false)
	ui.OnCleanup(func() {
		u.liveSelectedText = ""
		u.lastSelParts = nil
	})

	showCornerRow := ui.NewMemo(func() bool {
		return u.notesModeSig.Get() != updaterNotesModeOriginal || hasSelSig.Get() || u.notesBusySig.Get()
	})

	ui.Column().Style(updFrostedCard).Children(func() {
		// Calm inline error / unconfigured provider notice strip.
		ui.Show(func() bool { return u.notesErrSig.Get() != "" }, func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				s.Padding(10, 18),
				s.Background(s.Palette.Warning.Alpha(0.08)),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(0.65)),
				s.NoShrink(true),
			).Children(func() {
				ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(2)).Children(func() {
					ui.Text(u.notesErrSig).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Warning))
					ui.Show(u.notesNeedProviderSig, func() {
						ui.Text(locales.UpdaterNeedProviderBanner).Style(caption)
					})
				})
				ui.Show(u.notesNeedProviderSig, func() {
					ui.Button(locales.UpdaterConfigureProviderBtn).Style(updGhostChipAccent).OnClick(func() {
						if u.a != nil && u.a.openSettings != nil {
							u.a.openSettings(tabProviders, "")
						}
					})
				})
				ui.Button(locales.UpdaterRetryBtn).Style(updGhostChip).OnClick(func() {
					u.selectNotesMode(u.notesModeSig.Peek(), true)
				})
			})
		})

		// Whisper-quiet top-right utility row: hidden completely in idle Original
		// mode; shows faint language picker in AI modes, streaming status while
		// generating, and contextual selection chips only while text is highlighted.
		ui.Show(showCornerRow.Get, func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
				s.Padding(9, 18, 0, 22), s.NoShrink(true),
			).Children(func() {
				ui.Show(u.notesBusySig, func() {
					ui.Text(func() string {
						if u.notesModeSig.Get() == updaterNotesModeSummary {
							return locales.UpdaterSummarizingStatus()
						}
						return locales.UpdaterTranslatingStatus()
					}).Style(s.FontSize(11.5), s.TextColor(s.Palette.Accent))
				})
				ui.Spacer()
				ui.Show(hasSelSig, func() {
					ui.Button(locales.UpdaterTranslateSelectionBtn).Style(updGhostChipAccent).OnClick(func() {
						u.sendTextToPanel(u.activeNotesForCopy())
					})
					ui.Button(func() string {
						if u.copiedSig.Get() {
							return locales.UpdaterCopiedBtn()
						}
						return locales.UpdaterCopySelectionBtn()
					}).Style(updGhostChip).OnClick(func() {
						u.copySelectionOrAll()
					})
				})
				ui.Show(func() bool { return u.notesModeSig.Get() != updaterNotesModeOriginal }, func() {
					ui.Select(u.targetLangSig, u.targetLangOptionsSig.Get).Label(locales.UpdaterTargetLangLabel).Style(updLangSelect)
				})
			})
		})

		// Unified cross-paragraph selectable Markdown body.
		ui.ScrollView().Style(s.Dynamic(func() s.Attr {
			top := float32(16)
			if showCornerRow.Get() {
				top = 6
			}
			return s.Of(s.Width(s.Fill), s.Grow(1), s.Height(0), s.Padding(top, 22, 18, 22))
		})).Children(func() {
			mdOpts := markdown.Options{
				Reveal: &markdown.Reveal{Unit: markdown.AtOnce, Fade: -1},
				Theme: &markdown.Theme{
					FontSize:       13,
					LineHeight:     1.65,
					Link:           s.Palette.Accent,
					Code:           s.Palette.Text,
					CodeBackground: s.Palette.Text.Alpha(0.06),
				},
				Menu: func(m *ui.Menu, selection string) {
					if strings.TrimSpace(selection) == "" {
						return
					}
					keyHint := "⌥M"
					if u.a != nil {
						keyHint = keysText(u.a.config().PanelShortcut)
					}
					m.Separator()
					m.Item(locales.UpdaterMenuTranslateSelection(keyHint)).OnClick(func() {
						u.sendTextToPanel(selection)
					})
				},
			}
			mdEl = markdown.Stream(u.displayNotesSig, u.notesStreamDoneSig, &mdOpts)
		})
	})

	// Reactive cross-block selection tracking (no OnPointer attached to keep
	// 60fps touchscreen finger pan-scrolling intact; zero signal writes in memos).
	selMemo := ui.NewMemo(func() string {
		return joinSelectedTexts(mdEl.SelectedTexts())
	})
	ui.Watch(func() updaterSelSnapshot {
		return updaterSelSnapshot{
			text:      selMemo.Get(),
			selecting: mdEl.Selecting(),
		}
	}, func(cur, prev updaterSelSnapshot) {
		u.liveSelectedText = cur.text
		hasSelSig.Set(strings.TrimSpace(cur.text) != "")
		parts := ui.Untrack(func() []ui.SelectedText { return mdEl.SelectedTexts() })
		u.lastSelParts = parts
		if prev.selecting && !cur.selecting && strings.TrimSpace(cur.text) != "" {
			u.fireSelectionTrigger(cur.text, parts)
		}
	})
}
