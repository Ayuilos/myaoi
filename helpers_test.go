package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func init() {
	preferredLanguages = func() []string { return []string{"zh-Hans-CN"} }
}

type memSecrets struct {
	mu sync.Mutex
	m  map[string][]byte
}

func newSecrets(kv ...string) *memSecrets {
	s := &memSecrets{m: map[string][]byte{}}
	for i := 0; i+1 < len(kv); i += 2 {
		s.m[kv[i]] = []byte(kv[i+1])
	}
	return s
}

func (m *memSecrets) Get(key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.m[key]; ok && v != nil {
		return v, nil
	}
	return nil, mygo.ErrSecretNotFound
}

func (m *memSecrets) Set(key string, v []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v == nil {
		delete(m.m, key)
	} else {
		m.m[key] = v
	}
	return nil
}

// fakeClipboard keeps text, as the clipboard of the tests.
type fakeClipboard struct {
	mu          sync.Mutex
	text        string
	seq         int64
	readErr     error
	readTextErr error
	writes      int
}

func (c *fakeClipboard) Read(formats ...transfer.Format) (transfer.Data, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(formats) == 0 && c.readErr != nil {
		return transfer.Data{}, c.readErr
	}
	if len(formats) > 0 && c.readTextErr != nil {
		return transfer.Data{}, c.readTextErr
	}
	if c.text == "" {
		return transfer.Data{}, nil
	}
	return transfer.TextData(c.text), nil
}

func (c *fakeClipboard) Write(d transfer.Data) error {
	b, err := d.Read(transfer.Text)
	if err != nil && !errors.Is(err, transfer.ErrFormat) {
		return err
	}
	c.mu.Lock()
	c.writes++
	c.seq++
	c.text = string(b)
	c.mu.Unlock()
	return nil
}

func (c *fakeClipboard) ReadText() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text
}

func (c *fakeClipboard) set(s string) {
	c.mu.Lock()
	c.seq++
	c.text = s
	c.mu.Unlock()
}

func (c *fakeClipboard) clipboardChangeCount() (int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.seq, true
}

// fakeDesktop is the desktop of the tests.
type fakeDesktop struct {
	mu        sync.Mutex
	selection string
	// axEmpty makes selectedText return ("", nil) to simulate an AX-capable
	// control confirming that nothing is selected.
	axEmpty bool
	// preferClipboard simulates a rich/web AX element (e.g. AXWebArea) whose
	// AXSelectedText drops paragraph breaks and should be upgraded via Cmd+C.
	preferClipboard bool
	selDelay        time.Duration
	// copied is what Cmd+C copies to clip.
	copied  string
	clip    *fakeClipboard
	app     appInfo
	presses []string
	// pasted is what the clipboard held as Cmd+V was pressed.
	pasted  []string
	capture []byte
	capErr  error
	capFn   func(context.Context) ([]byte, error)
	ocr       string
	ocrErr    error
	untrusted bool
	watched   func(string)
	anchor    mygo.Point
	hasAnchor bool
	apps      []desktopApp
	bundles   map[string]desktopApp
}

func (d *fakeDesktop) listApps() []desktopApp {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.apps) == 0 {
		return nil
	}
	return append([]desktopApp(nil), d.apps...)
}

func (d *fakeDesktop) inspectAppBundle(path string) (desktopApp, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if app, ok := d.bundles[path]; ok {
		return app, true
	}
	for _, app := range d.apps {
		if app.Path == path {
			return app, true
		}
	}
	return desktopApp{}, false
}

func (d *fakeDesktop) appIconPNG(string) []byte { return nil }
func (d *fakeDesktop) supportsMouseWatch() bool { return true }
func (d *fakeDesktop) supportsSystemOCR() bool  { return true }

func (d *fakeDesktop) setUntrusted(v bool) {
	d.mu.Lock()
	d.untrusted = v
	d.mu.Unlock()
}

func (d *fakeDesktop) selectedTextDetail() (string, bool, error) {
	d.mu.Lock()
	delay := d.selDelay
	sel := d.selection
	axEmpty := d.axEmpty
	preferClip := d.preferClipboard
	d.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	if sel != "" {
		return sel, preferClip, nil
	}
	if axEmpty {
		return "", false, nil
	}
	return "", false, errSelectionUnavailable
}

func (d *fakeDesktop) selectedText() (string, error) {
	text, _, err := d.selectedTextDetail()
	return text, err
}

func (d *fakeDesktop) selectionAnchorPoint() (mygo.Point, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.anchor, d.hasAnchor
}
func (d *fakeDesktop) pressCopy() error {
	d.mu.Lock()
	d.presses = append(d.presses, "copy")
	d.mu.Unlock()
	if d.copied != "" {
		d.clip.set(d.copied)
	}
	return nil
}
func (d *fakeDesktop) pressPaste() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.presses = append(d.presses, "paste")
	d.pasted = append(d.pasted, d.clip.ReadText())
	return nil
}
func (d *fakeDesktop) frontmostApp() appInfo { return d.app }
func (d *fakeDesktop) trusted() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return !d.untrusted
}
func (d *fakeDesktop) captureRegion(ctx context.Context) ([]byte, error) {
	if d.capFn != nil {
		return d.capFn(ctx)
	}
	return d.capture, d.capErr
}
func (d *fakeDesktop) recognizeText(context.Context, []byte) (string, error) {
	return d.ocr, d.ocrErr
}
func (d *fakeDesktop) watchMouse(fn func(string)) (func(), error) {
	d.watched = fn
	return func() { d.watched = nil }, nil
}

// harness is an app with fakes around it and its panel in a Tester.
type harness struct {
	t          *testing.T
	a          *app
	tt         *ui.Tester
	settingsTT *ui.Tester
	desk       *fakeDesktop
	clip       *fakeClipboard
	secrets    *memSecrets
	mu         sync.Mutex
	reqs       []chatRequest
	reply      string
	stream     core.StreamFunc
	models     core.FetchModelsFunc
	hidden        int
	shown         int
	shownInactive int
	hudShown      int
	hudHidden     int
	hudFlowID     string
	visible       bool
	opened     []string
	screenOK   bool
	guided     []permissionflow.Permission
	chosenLoc   string
	curLoc      string
	relaunched  int
	pickedPaths []string
}

func testConfig() config {
	cfg := defaultConfig()
	cfg.Providers[0].Model = "test-model"
	cfg.Onboarded = true
	cfg.FreeNoticeDismissed = true
	return cfg
}

func newHarness(t *testing.T, cfg config, secrets *memSecrets, wbEndpoints ...string) *harness {
	t.Helper()
	clip := &fakeClipboard{}
	h := &harness{t: t, desk: &fakeDesktop{clip: clip, app: appInfo{ID: "com.example.Editor", Name: "Editor"}}, clip: clip, secrets: secrets, reply: "Hello, world", screenOK: true}
	h.stream = func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
		h.mu.Lock()
		h.reqs = append(h.reqs, r)
		reply := h.reply
		h.mu.Unlock()
		for _, piece := range strings.SplitAfter(reply, " ") {
			onDelta(piece)
		}
		return nil
	}
	h.models = func(context.Context, core.Provider, string) ([]core.ModelOption, error) {
		return nil, errors.New("no test models")
	}
	endpoint := ""
	if len(wbEndpoints) > 0 {
		endpoint = wbEndpoints[0]
	}
	dataDir := t.TempDir()
	var liveApp atomic.Pointer[app]
	kernel, err := core.NewWithConfig(cfg, core.Options{
		DataDir:           dataDir,
		Secrets:           secrets,
		WorkBuddyEndpoint: endpoint,
		DisableDiscovery:  true,
		DisableCatalog:    true,
		SystemOCR:         h.desk.recognizeText,
		Speak:             makeSpeakHook(&liveApp),
		Stream: func(ctx context.Context, r core.ChatRequest, onDelta func(string)) error {
			return h.stream(ctx, r, onDelta)
		},
		FetchModels: func(ctx context.Context, p core.Provider, key string) ([]core.ModelOption, error) {
			return h.models(ctx, p, key)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(kernel, h.desk, clip)
	liveApp.Store(a)
	a.dataDir = dataDir
	h.curLoc = "zh-Hans"
	a.hide = func() {
		a.cancelSummon()
		h.hidden++
		h.visible = false
		if a.island != nil {
			a.island.setPanelVisible(false)
		}
	}
	a.show = func() {
		h.shown++
		h.visible = true
		if a.island != nil {
			a.island.setPanelVisible(true)
		}
	}
	a.showInactive = func() { h.mu.Lock(); h.shownInactive++; h.mu.Unlock() }
	a.showCaptureHUD = func(activeFlowID string, _ []core.Flow) {
		h.mu.Lock()
		h.hudShown++
		h.hudFlowID = activeFlowID
		h.mu.Unlock()
	}
	a.hideCaptureHUD = func() {
		h.mu.Lock()
		h.hudHidden++
		h.mu.Unlock()
	}
	a.visible = func() bool { return h.visible }
	a.openSettings = func(tab int, tpl string) { h.opened = append(h.opened, tabLabels()[tab]+":"+tpl) }
	a.registerKeys = func() []string { return nil }
	a.loginState = func() bool { return false }
	a.setLogin = func(bool) error { return nil }
	a.screenAllowed = func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.screenOK
	}
	a.guidePermission = func(p permissionflow.Permission) {
		h.mu.Lock()
		h.guided = append(h.guided, p)
		h.mu.Unlock()
	}
	a.localeState = func() string {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.curLoc
	}
	a.chosenLocale = func() string {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.chosenLoc
	}
	a.setLocale = func(tag string) {
		eff := tag
		if eff == "" {
			eff = "zh-Hans"
		}
		h.mu.Lock()
		h.chosenLoc = tag
		h.curLoc = eff
		stt := h.settingsTT
		h.mu.Unlock()
		if h.tt != nil {
			h.tt.SetLocale(eff)
			h.tt.Frame()
		}
		if stt != nil {
			stt.SetLocale(eff)
			stt.Frame()
		}
		a.refreshLocaleChrome()
		if h.tt != nil {
			h.tt.Frame()
		}
		if stt != nil {
			stt.Frame()
		}
	}
	a.relaunch = func() {
		h.mu.Lock()
		h.relaunched++
		h.mu.Unlock()
	}
	a.pickAppPaths = func(*mygo.Window) []string {
		h.mu.Lock()
		defer h.mu.Unlock()
		return append([]string(nil), h.pickedPaths...)
	}
	h.a = a
	h.tt = ui.NewTester(a.panelView, panelWidth, panelHeight)
	t.Cleanup(func() { h.tt.SetLocale("") })
	h.tt.SetLocale("")
	h.tt.SetLocale("zh-Hans")
	h.tt.Frame()
	a.panel.sync(a, a.kernel.Snapshot())
	h.tt.Frame()
	return h
}

func (h *harness) requests() []chatRequest {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]chatRequest(nil), h.reqs...)
}

func (h *harness) setScreenOK(v bool) {
	h.mu.Lock()
	h.screenOK = v
	h.mu.Unlock()
}

func (h *harness) guidedPermissions() []permissionflow.Permission {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]permissionflow.Permission(nil), h.guided...)
}

// settle runs frames until cond holds, or fails.
func (h *harness) settle(cond func() bool) {
	h.t.Helper()
	for i := 0; i < 400; i++ {
		h.tt.Frame()
		if cond() {
			h.tt.Frame()
			return
		}
		sleepBrief()
	}
	h.t.Fatalf("condition not met; texts %q", h.tt.Texts())
}

func (h *harness) idle() { h.t.Helper(); h.settle(func() bool { return !h.a.panel.busy.Peek() }) }
