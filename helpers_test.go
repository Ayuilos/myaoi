package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo"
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
	mu   sync.Mutex
	text string
}

func (c *fakeClipboard) Read(...transfer.Format) (transfer.Data, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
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
	c.text = string(b)
	c.mu.Unlock()
	return nil
}

func (c *fakeClipboard) ReadText() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text
}

func (c *fakeClipboard) set(s string) { c.mu.Lock(); c.text = s; c.mu.Unlock() }

// fakeDesktop is the desktop of the tests.
type fakeDesktop struct {
	mu        sync.Mutex
	selection string
	// copied is what Cmd+C copies to clip.
	copied  string
	clip    *fakeClipboard
	app     appInfo
	presses []string
	// pasted is what the clipboard held as Cmd+V was pressed.
	pasted  []string
	capture []byte
	capErr  error
	ocr     string
	ocrErr  error
	watched func(string)
}

func (d *fakeDesktop) selectedText() (string, error) { return d.selection, nil }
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
func (d *fakeDesktop) trusted() bool         { return true }
func (d *fakeDesktop) captureRegion(context.Context) ([]byte, error) {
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
	t       *testing.T
	a       *app
	tt      *ui.Tester
	desk    *fakeDesktop
	clip    *fakeClipboard
	secrets *memSecrets
	mu      sync.Mutex
	reqs    []chatRequest
	reply   string
	hidden  int
	shown   int
	visible bool
	opened  []string
}

func testConfig() config {
	cfg := defaultConfig()
	cfg.Providers[0].Model = "test-model"
	cfg.Onboarded = true
	return cfg
}

func newHarness(t *testing.T, cfg config, secrets *memSecrets) *harness {
	t.Helper()
	clip := &fakeClipboard{}
	h := &harness{t: t, desk: &fakeDesktop{clip: clip, app: appInfo{ID: "com.example.Editor", Name: "Editor"}}, clip: clip, secrets: secrets, reply: "Hello, world"}
	a := newApp(cfg, secrets, h.desk, clip)
	a.hide = func() { h.hidden++; h.visible = false }
	a.show = func() { h.shown++; h.visible = true }
	a.visible = func() bool { return h.visible }
	a.openSettings = func(tab int, tpl string) { h.opened = append(h.opened, tabLabels()[tab]+":"+tpl) }
	a.registerKeys = func() []string { return nil }
	a.loginState = func() bool { return false }
	a.setLogin = func(bool) error { return nil }
	a.afterConfig = func() { a.panel.sync(a, a.cfg) }
	a.stream = func(_ context.Context, r chatRequest, onDelta func(string)) error {
		h.mu.Lock()
		h.reqs = append(h.reqs, r)
		reply := h.reply
		h.mu.Unlock()
		for _, piece := range strings.SplitAfter(reply, " ") {
			onDelta(piece)
		}
		return nil
	}
	h.a = a
	h.tt = ui.NewTester(a.panelView, panelWidth, panelHeight)
	return h
}

func (h *harness) requests() []chatRequest {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]chatRequest(nil), h.reqs...)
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
