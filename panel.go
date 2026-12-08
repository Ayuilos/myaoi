package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	panelWidth  = 680
	panelHeight = 500
)

//go:embed resources/mascot.png
var mascotPNG []byte

var mascot = sync.OnceValue(func() *ui.Bitmap {
	b, err := ui.DecodeBitmap(mascotPNG)
	if err != nil {
		panic(err)
	}
	return b
})

var (
	page            = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	header          = s.Of(s.Direction(s.Horizontal), s.Padding(12, 14, 8, 14), s.Gap(6), s.Align(s.Center))
	capsule         = s.Of(s.Padding(5, 12), s.Radius(999), s.FontSize(13), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover)))
	capsuleOn       = s.Of(capsule, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Hover(s.Background(s.Palette.AccentHover)))
	chipRow         = s.Of(s.Direction(s.Horizontal), s.Padding(0, 14, 8, 14), s.Gap(6), s.Align(s.Center), s.Wrap(true))
	chip            = s.Of(s.Padding(3, 10), s.Radius(999), s.FontSize(12))
	chipOn          = s.Of(chip, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.BorderColor(s.Palette.Accent))
	sourceBox       = s.Of(s.Width(s.Fill), s.FontSize(16), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(s.Transparent)), s.Padding(8, 16))
	sourceCard      = s.Of(s.Margin(0, 14, 6, 14), s.Padding(8, 12), s.Radius(10), s.Background(s.Palette.Surface), s.Gap(4))
	cardHead        = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	cardTitle       = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
	preview         = s.Of(s.FontSize(13), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	linkButton      = s.Of(s.Padding(0, 4), s.FontSize(12), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.Accent), s.MinHeight(0))
	resultHead      = s.Of(s.Direction(s.Horizontal), s.Padding(8, 16, 0, 16), s.Gap(8), s.Align(s.Center))
	resultLabel     = s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
	resultBox       = s.Of(s.Grow(1), s.Height(0), s.Padding(6, 16, 12, 16))
	emptyBox        = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))
	emptyLogo       = s.Of(s.Width(64), s.Height(64))
	emptyTitle      = s.Of(s.FontSize(15), s.FontWeight(s.Bold))
	smallLogo       = s.Of(s.Width(16), s.Height(16), s.NoShrink(true))
	footer          = s.Of(s.Direction(s.Horizontal), s.Padding(8, 14), s.Gap(10), s.Align(s.Center))
	hint            = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	copiedStyle     = s.Of(s.FontSize(12), s.Background(s.RGB(34, 150, 84)), s.TextColor(s.RGB(255, 255, 255)), s.Radius(7))
	errorText       = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1), s.SingleLine(true))
	searchBox       = s.Of(s.Grow(1), s.FontSize(16), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(s.Transparent)))
	listStyle       = s.Of(s.Grow(1), s.Height(0), s.Padding(4, 8), s.Background(s.Transparent))
	tplRow          = s.Of(s.Direction(s.Horizontal), s.Padding(8, 10), s.Gap(10), s.Align(s.Center), s.Radius(8), s.Width(s.Fill))
	tplRowOn        = s.Of(tplRow, s.Background(s.Palette.Accent.Alpha(0.14)))
	tplName         = s.Of(s.FontSize(14), s.FontWeight(s.Bold))
	tplDesc         = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	badge           = s.Of(s.FontSize(11), s.Padding(1, 6), s.Radius(4), s.Background(s.Palette.Surface), s.TextColor(s.Palette.TextMuted))
	badgeAccent     = s.Of(badge, s.Background(s.Palette.Accent.Alpha(0.14)), s.TextColor(s.Palette.Accent))
	stepStrip       = s.Of(s.Direction(s.Horizontal), s.Padding(2, 14, 4, 14), s.Gap(4), s.Align(s.Center), s.Wrap(true))
	stepPill        = s.Of(s.Padding(2, 8), s.Radius(999), s.FontSize(11), s.Background(s.Palette.Surface), s.BorderColor(s.Transparent), s.TextColor(s.Palette.TextMuted), s.MinHeight(0))
	stepPillOn      = s.Of(stepPill, s.Background(s.Palette.Accent.Alpha(0.16)), s.TextColor(s.Palette.Accent))
	stepPillErr     = s.Of(stepPill, s.Background(s.Palette.Danger.Alpha(0.14)), s.TextColor(s.Palette.Danger))
	inspectCard     = s.Of(s.Margin(0, 14, 4, 14), s.Padding(8, 12), s.Radius(10), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Gap(4))
	branchBar       = s.Of(s.Direction(s.Horizontal), s.Padding(4, 14, 2, 14), s.Gap(6), s.Align(s.Center), s.Wrap(true))
	splitRow        = s.Of(s.Direction(s.Horizontal), s.Grow(1), s.Height(0), s.Gap(10), s.Padding(6, 14, 12, 14))
	branchCard      = s.Of(s.Grow(1), s.Width(0), s.Height(s.Fill), s.Padding(10, 12), s.Radius(10), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Gap(6))
	branchCardOn    = s.Of(branchCard, s.BorderColor(s.Palette.Accent), s.BorderWidth(2))
	branchHead      = s.Of(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center))
	branchTitleBtn  = s.Of(s.Padding(0, 2), s.FontSize(12), s.FontWeight(s.Bold), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.Text), s.MinHeight(0))
	branchTitleOn   = s.Of(branchTitleBtn, s.TextColor(s.Palette.Accent))
	branchErrNotice = s.Of(s.FontSize(13), s.TextColor(s.Palette.Danger))
)

var circledDigits = []string{"①", "②", "③", "④", "⑤", "⑥", "⑦", "⑧", "⑨"}

func stepNumberBadge(i int) string {
	if i >= 0 && i < len(circledDigits) {
		return circledDigits[i]
	}
	return fmt.Sprintf("%d.", i+1)
}

// stepView is one step's live display state inside a panel output.
type stepView struct {
	stageIndex int
	id         string
	name       string
	block      string
	status     string // "pending" | "running" | "done" | "skipped" | "error"
	text       string
	errText    string
	elapsed    time.Duration
}

// output is one generated answer, kept by the key of the function,
// its parameters and the input that made it.
type output struct {
	label    string
	text     string
	flowID   string
	steps    []stepView
	branches []stepView // steps of the latest active stage; len > 1 => parallel
}

func cloneOutput(o output) output {
	if len(o.steps) > 0 {
		o.steps = append([]stepView(nil), o.steps...)
	}
	if len(o.branches) > 0 {
		o.branches = append([]stepView(nil), o.branches...)
	}
	return o
}

// panel is the state of the central panel.
type panel struct {
	input *ui.Signal[string]
	// outputs is every answer the panel generated, keyed as key() is:
	// looking at another mode's output and coming back shows it again,
	// never generating anew. result and resultLabel derive from it.
	outputs     *ui.Signal[map[string]output]
	result      *ui.Memo[string]
	resultLabel *ui.Memo[string]
	stepIDs     *ui.Memo[[]string]
	branchIDs   *ui.Memo[[]string]
	err, status *ui.Signal[string]
	copied      *ui.Signal[bool]
	mode        *ui.Signal[int]
	target      *ui.Signal[string]
	// style is the rewrite chosen, an index of rewriteStyles, or
	// len(rewriteStyles) for the user's own instruction in custom.
	style  *ui.Signal[int]
	custom *ui.Signal[string]
	busy   *ui.Signal[bool]
	// fromSelection says the input is the selection of another app, which
	// the result can replace.
	fromSelection *ui.Signal[bool]
	sourceOpen    *ui.Signal[bool]
	// template is the ID of the flow/template run in modeTemplates; "" shows
	// the list, filtered by query, with chosen highlighted.
	template, query, chosen *ui.Signal[string]
	templates               *ui.Signal[[]template]
	flows                   *ui.Signal[[]core.Flow]
	suggestedFlows          *ui.Signal[[]core.Flow]
	sourceAppName           *ui.Signal[string]
	ocrFlowID               *ui.Signal[string]
	ocrFlowName             *ui.Signal[string]
	activeBranch            *ui.Signal[int]
	// parallelLayout: 0 = default split (12b) when 2 branches, 1 = tabs (12a).
	parallelLayout *ui.Signal[int]
	inspectStep    *ui.Signal[string]
	providerLabel  *ui.Signal[string]
	fontSize       *ui.Signal[int]
	keys, ocrKeys  *ui.Signal[string]

	gen         int
	cancel      context.CancelFunc
	field       *ui.TextAreaElement
	search      *ui.TextInputElement
	list        *ui.ListElement[core.Flow, string]
	shown       *ui.Memo[[]core.Flow]
	post        func(func())
	clip        ui.Clipboard
	source      core.SourceContext
	lastImage   []byte
	lastOCRText string
}

func newPanel(cfg config) *panel {
	fs := core.AllFlows(cfg.Flows, cfg.Templates)
	ocrID := cfg.OCRFlowID
	if ocrID == "" {
		ocrID = core.DefaultConfig().OCRFlowID
	}
	p := &panel{
		input: ui.NewSignal(""), outputs: ui.NewSignalFunc(map[string]output{}, nil),
		copied: ui.NewSignal(false), err: ui.NewSignal(""), status: ui.NewSignal(""),
		mode: ui.NewSignal(modeTranslate), target: ui.NewSignal(cfg.TargetLang),
		style: ui.NewSignal(0), custom: ui.NewSignal(""), busy: ui.NewSignal(false),
		fromSelection: ui.NewSignal(false), sourceOpen: ui.NewSignal(false),
		template: ui.NewSignal(""), query: ui.NewSignal(""), chosen: ui.NewSignal(""),
		templates:      ui.NewSignalFunc(allTemplates(cfg.Templates), nil),
		flows:          ui.NewSignalFunc(fs, nil),
		suggestedFlows: ui.NewSignalFunc[[]core.Flow](nil, flowsEqual),
		sourceAppName:  ui.NewSignal(""),
		ocrFlowID:      ui.NewSignal(ocrID),
		ocrFlowName:    ui.NewSignal(flowNameByID(fs, ocrID)),
		activeBranch:   ui.NewSignal(0),
		parallelLayout: ui.NewSignal(0),
		inspectStep:    ui.NewSignal(""),
		providerLabel:  ui.NewSignal(""),
		fontSize:       ui.NewSignal(cfg.FontSize), keys: ui.NewSignal(""), ocrKeys: ui.NewSignal(""),
	}
	p.post = func(fn func()) { fn() }
	return p
}

// sync brings the panel in line with a core snapshot.
func (p *panel) sync(a *app, snap core.Snapshot) {
	cfg := snap.Config
	p.templates.Set(core.AllTemplates(cfg.Templates))
	flows := append([]core.Flow(nil), snap.Flows...)
	p.flows.Set(flows)
	if pr, ok := cfg.Provider(cfg.TextProvider); ok {
		p.providerLabel.Set(pr.Label())
	} else {
		p.providerLabel.Set("未配置服务商")
	}
	p.target.Set(cfg.TargetLang)
	p.fontSize.Set(cfg.FontSize)
	p.keys.Set(keysText(cfg.PanelShortcut))
	p.ocrKeys.Set(keysText(cfg.OCRShortcut))
	ocrID := cfg.OCRFlowID
	if ocrID == "" {
		ocrID = core.DefaultConfig().OCRFlowID
	}
	p.ocrFlowID.Set(ocrID)
	if name := flowNameByID(flows, ocrID); name != "" {
		p.ocrFlowName.Set(name)
	}
	if t := p.template.Peek(); t != "" && !slices.ContainsFunc(flows, func(x core.Flow) bool { return x.ID == t }) {
		p.template.Set("")
	}
	if p.source.AppID != "" || p.source.AppName != "" {
		p.suggestedFlows.Set(core.MatchFlowsForSource(flows, p.source, core.MediaText))
	}
}

func isUnsupported(err error) bool { return errors.Is(err, errors.ErrUnsupported) }

// listShown reports whether the panel shows the flow/template list.
func (p *panel) listShown() bool { return p.mode.Get() == modeTemplates && p.template.Get() == "" }

// key identifies the answer of the panel's current function: its mode,
// the parameters the answer depends on and the input. Every combination
// keeps its own output, so looking at one and then another never
// regenerates.
func (p *panel) key() string {
	input := strings.TrimSpace(p.input.Get())
	switch p.mode.Get() {
	case modeRewrite:
		return fmt.Sprintf("R\x00%d\x00%s\x00%s", p.style.Get(), p.custom.Get(), input)
	case modeTemplates:
		return "M\x00" + p.template.Get() + "\x00" + p.target.Get() + "\x00" + input
	case modeOCR:
		return "O\x00" + p.ocrFlowID.Get() + "\x00" + p.target.Get() + "\x00" + input
	}
	return "T\x00" + p.target.Get() + "\x00" + input
}

func (p *panel) keyPeek() string {
	input := strings.TrimSpace(p.input.Peek())
	switch p.mode.Peek() {
	case modeRewrite:
		return fmt.Sprintf("R\x00%d\x00%s\x00%s", p.style.Peek(), p.custom.Peek(), input)
	case modeTemplates:
		return "M\x00" + p.template.Peek() + "\x00" + p.target.Peek() + "\x00" + input
	case modeOCR:
		return "O\x00" + p.ocrFlowID.Peek() + "\x00" + p.target.Peek() + "\x00" + input
	}
	return "T\x00" + p.target.Peek() + "\x00" + input
}

// updateOutput rewrites the answer of key, copying the map and inner slices
// as signals of slices and maps ask.
func (p *panel) updateOutput(key string, f func(output) output) {
	p.outputs.Update(func(m map[string]output) map[string]output {
		n := make(map[string]output, len(m)+1)
		for k, v := range m {
			n[k] = v
		}
		n[key] = cloneOutput(f(cloneOutput(m[key])))
		return n
	})
}

func (p *panel) moveOutputKey(oldKey, newKey string) {
	if oldKey == newKey {
		return
	}
	p.outputs.Update(func(m map[string]output) map[string]output {
		n := make(map[string]output, len(m)+1)
		for k, v := range m {
			n[k] = v
		}
		if o, ok := m[oldKey]; ok {
			n[newKey] = cloneOutput(o)
		}
		return n
	})
}

// outputHere is the answer of the current key, if one was generated.
func (p *panel) outputHere() (output, bool) {
	o, ok := p.outputs.Peek()[p.keyPeek()]
	return o, ok
}

func (p *panel) focus() {
	if p.mode.Peek() == modeTemplates && p.template.Peek() == "" {
		if p.search != nil {
			p.search.Focus()
		}
	} else if p.field != nil {
		p.field.Focus()
	}
}

// setMode shows mode, keeping the input. Outputs are kept by their
// key: switching views never drops one.
func (p *panel) setMode(m int) {
	if m == modeTemplates {
		p.template.Set("")
		p.query.Set("")
		if fs := p.flows.Peek(); len(fs) > 0 {
			p.chosen.Set(fs[0].ID)
		}
	}
	p.mode.Set(m)
	p.activeBranch.Set(0)
	p.inspectStep.Set("")
	p.copied.Set(false)
	p.err.Set("")
	p.status.Set("")
	p.focus()
}

// loadSelection puts text in the input, as the text to work on.
func (p *panel) loadSelection(text string, fromSelection bool) {
	if fromSelection {
		switch p.mode.Peek() {
		case modeOCR:
			p.setMode(modeTranslate)
		case modeTemplates:
			if p.template.Peek() == "" {
				p.setMode(modeTranslate)
			}
		}
	}
	p.input.Set(text)
	p.fromSelection.Set(fromSelection)
	p.err.Set("")
	p.sourceOpen.Set(false)
}

// startOCR shows the panel recognizing a screenshot.
func (p *panel) startOCR() {
	p.setMode(modeOCR)
	p.input.Set("")
	p.fromSelection.Set(false)
	p.busy.Set(true)
	p.status.Set("识别中…")
}

// selectMode switches to mode m as its capsule does.
func (a *app) selectMode(m int) {
	p := a.panel
	if m == modeOCR {
		a.startCapture()
		return
	}
	if m == p.mode.Peek() && m != modeTemplates {
		return
	}
	p.setMode(m)
	if m != modeTemplates {
		a.runIfInput()
	}
}

// runIfInput generates on looking at a function whose answer for the
// input was never made: the input flows into it once. Answers it made
// before are simply shown — regenerating is the user's call (⌘R or ↵),
// as every run spends the model.
func (a *app) runIfInput() {
	p := a.panel
	if strings.TrimSpace(p.input.Peek()) == "" {
		return
	}
	if _, ok := p.outputHere(); ok {
		return
	}
	a.run()
}

func (a *app) cycleMode(by int) {
	m := (a.panel.mode.Peek() + by + len(modeLabels)) % len(modeLabels)
	if m == modeOCR {
		m = (m + by + len(modeLabels)) % len(modeLabels)
	}
	a.selectMode(m)
}

func (a *app) chooseStyle(i int) {
	a.panel.style.Set(i)
	// Styles are dials one flips through: unlike mode tabs, picking one
	// never generates by itself — ⌘R or ↵ does. An answer made for it
	// before simply shows.
}

// useTemplate shows flow/template id's answer for the input, generating it
// when the input never flowed through it. Image-input flows capture when no
// screenshot is held yet.
func (a *app) useTemplate(id string) {
	p := a.panel
	if f, ok := flowByID(p.flows.Peek(), id); ok && f.Input == core.MediaImage {
		if len(p.lastImage) == 0 {
			a.startCaptureWithFlow(id)
			return
		}
		p.ocrFlowID.Set(id)
		if f.Name != "" {
			p.ocrFlowName.Set(f.Name)
		}
		p.setMode(modeOCR)
		a.runCaptureFlow(p.lastImage)
		return
	}
	p.mode.Set(modeTemplates)
	p.template.Set(id)
	p.activeBranch.Set(0)
	p.inspectStep.Set("")
	p.err.Set("")
	p.focus()
	a.runIfInput()
}

func (a *app) stepBranch(delta int) {
	p := a.panel
	o := p.outputs.Peek()[p.keyPeek()]
	if len(o.branches) <= 1 {
		return
	}
	n := len(o.branches)
	cur := min(max(p.activeBranch.Peek(), 0), n-1)
	p.activeBranch.Set((cur + delta + n) % n)
}

func (a *app) stepBranchIfNoEditor(delta int) {
	p := a.panel
	if p.mode.Peek() == modeTemplates && p.template.Peek() == "" {
		return
	}
	if p.sourceOpen.Peek() {
		return
	}
	if p.mode.Peek() == modeRewrite && p.style.Peek() == len(rewriteStyles) {
		return
	}
	a.stepBranch(delta)
}

func (a *app) panelView() {
	p := a.panel
	c := ui.Current()
	p.post, p.clip = c.Post, c.Clipboard()
	applyTheme(a.config().Theme)
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			// The glass follows the system's appearance, the theme may
			// not: a wash of the theme's background keeps text readable.
			return s.Background(s.Palette.Background.Alpha(0.72))
		}
		return s.Attr{}
	}))
	p.result = ui.NewMemo(func() string {
		o := p.outputs.Get()[p.key()]
		if len(o.branches) > 1 {
			idx := min(max(p.activeBranch.Get(), 0), len(o.branches)-1)
			if o.branches[idx].text != "" {
				return o.branches[idx].text
			}
		}
		return o.text
	})
	p.resultLabel = ui.NewMemo(func() string { return p.outputs.Get()[p.key()].label })
	p.stepIDs = ui.NewMemoFunc(func() []string {
		o := p.outputs.Get()[p.key()]
		if len(o.steps) <= 1 {
			return nil
		}
		// Only show the step progress strip when the flow has multiple stages;
		// a single-stage parallel flow already has its dedicated branch bar.
		multiStage := false
		for _, st := range o.steps[1:] {
			if st.stageIndex != o.steps[0].stageIndex {
				multiStage = true
				break
			}
		}
		if !multiStage {
			return nil
		}
		ids := make([]string, len(o.steps))
		for i, st := range o.steps {
			ids[i] = st.id
		}
		return ids
	}, slices.Equal)
	p.branchIDs = ui.NewMemoFunc(func() []string {
		o := p.outputs.Get()[p.key()]
		if len(o.branches) <= 1 {
			return nil
		}
		ids := make([]string, len(o.branches))
		for i, b := range o.branches {
			ids[i] = b.id
		}
		return ids
	}, slices.Equal)
	p.shown = ui.NewMemoFunc(func() []core.Flow { return filterFlows(p.flows.Get(), p.query.Get()) }, flowsEqual)
	ui.WatchFunc(p.shown.Get, func(fs, _ []core.Flow) {
		if !slices.ContainsFunc(fs, func(f core.Flow) bool { return f.ID == p.chosen.Peek() }) {
			if len(fs) > 0 {
				p.chosen.Set(fs[0].ID)
			} else {
				p.chosen.Set("")
			}
		}
	}, flowsEqual)

	ui.Watch(p.result.Get, func(r, prev string) {
		if a.copyItem != nil {
			a.copyItem.SetEnabled(r != "")
		}
	})
	ui.Shortcut(0, ui.KeyEscape, a.escape)
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.openSettings(tabGeneral, "") })
	ui.Shortcut(ui.Cmd, ui.KeyR, a.regenerate)
	ui.Shortcut(ui.Cmd, ui.KeyC, func() {
		// The input copies its own selection; without one the result.
		if p.result.Peek() != "" {
			a.smartCopy()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyEnter, a.replaceSource)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyC, a.copySource)
	ui.Shortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)
	ui.Shortcut(ui.Alt, ui.KeyLeft, func() { a.stepBranch(-1) })
	ui.Shortcut(ui.Alt, ui.KeyRight, func() { a.stepBranch(1) })
	ui.Shortcut(0, ui.KeyLeft, func() { a.stepBranchIfNoEditor(-1) })
	ui.Shortcut(0, ui.KeyRight, func() { a.stepBranchIfNoEditor(1) })
	for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4} {
		ui.Shortcut(ui.Cmd, k, func() { a.selectMode(i) })
	}
	for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		ui.Shortcut(ui.Alt, k, func() {
			if fs := p.flows.Peek(); i < len(fs) {
				a.useTemplate(fs[i].ID)
			}
		})
	}

	ui.Column().Style(page).Children(func() {
		a.headerView()
		ui.Show(func() bool { return p.mode.Get() == modeRewrite }, a.stylesView)
		ui.Show(p.listShown, a.templateListView, a.workView)
		ui.Divider()
		a.footerView()
	})
}

func (a *app) headerView() {
	p := a.panel
	ocrFlowNames := func() []string {
		var ns []string
		for _, f := range imageFlows(p.flows.Get()) {
			ns = append(ns, f.Name)
		}
		return ns
	}
	ui.Row().Style(header).Children(func() {
		ui.Image(mascot()).Style(s.Width(20), s.Height(20), s.NoShrink(true), s.Margin(0, 4, 0, 0))
		for i, label := range modeLabels {
			ui.Button(label).Style(s.Dynamic(func() s.Attr {
				if p.mode.Get() == i {
					return capsuleOn
				}
				return capsule
			})).OnClick(func() { a.selectMode(i) })
		}
		ui.Spacer()
		ui.Show(func() bool { return p.mode.Get() == modeOCR }, func() {
			ui.Select(p.ocrFlowName, ocrFlowNames).Label("截图流水线").Style(s.MinWidth(120), s.FontSize(12))
			ui.Button("重新框选").Style(s.FontSize(12)).OnClick(a.startCapture)
		})
		ui.Show(func() bool { m := p.mode.Get(); return m == modeTranslate || m == modeOCR || m == modeTemplates }, func() {
			ui.Select(p.target, targetLanguages).Label("目标语言").Style(s.MinWidth(104), s.FontSize(12))
		})
		ui.Button("设置").Style(s.FontSize(12)).OnClick(func() { a.openSettings(tabGeneral, "") })
	})
	ui.Watch(p.target.Get, func(t, prev string) {
		if t != a.config().TargetLang {
			_ = a.workspace().SetTargetLang(t)
		}
		// Languages are dials like the rewrite styles: switching shows
		// the answer made for it, generating nothing — ⌘R or ↵ does.
	})
	ui.Watch(p.ocrFlowName.Get, func(name, prev string) {
		if name == "" {
			return
		}
		for _, f := range imageFlows(p.flows.Peek()) {
			if f.Name == name {
				if f.ID == p.ocrFlowID.Peek() {
					return
				}
				p.ocrFlowID.Set(f.ID)
				_ = a.kernel.SetOCRFlow(f.ID)
				return
			}
		}
	})
}

func (a *app) stylesView() {
	p := a.panel
	ui.Row().Style(chipRow).Children(func() {
		for i, st := range rewriteStyles {
			ui.Button(st.Name).Style(s.Dynamic(func() s.Attr {
				if p.style.Get() == i {
					return chipOn
				}
				return chip
			})).OnClick(func() { a.chooseStyle(i) })
		}
		custom := len(rewriteStyles)
		ui.Show(func() bool { return p.style.Get() == custom }, func() {
			ui.TextInput(p.custom).Placeholder("例如：改成适合发推的语气").OnSubmit(a.run).
				Label("自定义指令").Style(s.Grow(1), s.FontSize(12), s.MinWidth(180))
		}, func() {
			ui.Button("+ 自定义指令").Style(chip).OnClick(func() { a.chooseStyle(custom) })
		})
	})
}

func (a *app) workView() {
	p := a.panel
	working := func() bool {
		if p.result.Get() != "" || p.busy.Get() {
			return true
		}
		o := p.outputs.Get()[p.key()]
		return len(o.steps) > 0 || len(o.branches) > 0
	}
	ui.Column().Style(s.Grow(1), s.Height(0)).Children(func() {
		ui.Show(func() bool { return len(p.suggestedFlows.Get()) > 0 && p.mode.Get() != modeTemplates }, func() {
			ui.Row().Style(chipRow).Children(func() {
				ui.Text(func() string {
					if appName := p.sourceAppName.Get(); appName != "" {
						return "匹配 " + appName + "："
					}
					return "推荐流水线："
				}).Style(hint)
				ui.For(p.suggestedFlows, func(f core.Flow) string { return f.ID }, func(f core.Flow) {
					ui.Button("✦ " + f.Name).Style(chip).OnClick(func() { a.useTemplate(f.ID) })
				})
			})
		})
		ui.Show(func() bool { return p.mode.Get() == modeTemplates }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Padding(0, 14, 4, 14), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button("← 流水线列表").Style(linkButton).OnClick(func() { a.selectMode(modeTemplates) })
				ui.Text(func() string { return "流水线 · " + a.templateName(p.template.Get()) }).Style(hint)
			})
		})
		// The input, a card above the result once there is one.
		ui.Show(func() bool { return working() && !p.sourceOpen.Get() }, func() {
			ui.Column().Style(sourceCard).Children(func() {
				ui.Row().Style(cardHead).Children(func() {
					ui.Text(a.sourceTitle).Style(cardTitle)
					ui.Button("编辑").Style(linkButton).OnClick(func() {
						p.sourceOpen.Set(true)
						p.focus()
					})
				})
				ui.Text(func() string { return firstLine(p.input.Get()) }).Style(preview)
			})
		}, func() {
			ui.Show(working, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Padding(0, 16), s.Align(s.Center)).Children(func() {
					ui.Text(a.sourceTitle).Style(cardTitle)
					ui.Button("收起").Style(linkButton).OnClick(func() { p.sourceOpen.Set(false) })
				})
			})
			p.field = ui.TextArea(p.input).Lines(2, 8).
				Placeholder(func() string {
					if p.mode.Get() == modeOCR {
						return "识别出的文字会出现在这里，可以修改后按 ↵ 重跑流水线"
					}
					return "输入或粘贴文字，按 ↵ 执行，⇧↵ 换行"
				}).
				OnTextKey(func(k ui.TextKey) bool { return a.inputKey(k) }).
				OnSubmit(a.replaceSource)
			p.field.Label("原文").Style(sourceBox).AutoFocus()
		})
		ui.Show(working, a.resultView, func() {
			ui.Show(func() bool { return strings.TrimSpace(p.input.Get()) == "" }, func() {
				ui.Column().Style(emptyBox).Children(func() {
					ui.Image(mascot()).Style(emptyLogo)
					ui.Text("喵译就绪").Style(emptyTitle)
					ui.Text(func() string {
						return "选中文字后按 " + p.keys.Get() + " 自动填入并执行 · " + p.ocrKeys.Get() + " 截图识别"
					}).Style(hint)
				})
			}, func() { ui.Spacer() })
		})
	})
}

func (a *app) sourceTitle() string {
	p := a.panel
	switch {
	case p.mode.Get() == modeOCR:
		return "识别文本（可编辑）"
	case p.fromSelection.Get():
		return "原文 · 来自选区"
	}
	return "原文"
}

func (a *app) templateName(id string) string {
	if name := flowNameByID(a.panel.flows.Peek(), id); name != "" {
		return name
	}
	if i := slices.IndexFunc(a.panel.templates.Peek(), func(t template) bool { return t.ID == id }); i >= 0 {
		return a.panel.templates.Peek()[i].Name
	}
	return ""
}

func (p *panel) stepAt(stepID string) (stepView, int, bool) {
	o := p.outputs.Get()[p.key()]
	for i, st := range o.steps {
		if st.id == stepID {
			return st, i, true
		}
	}
	return stepView{}, -1, false
}

func (p *panel) branchAt(stepID string) (stepView, int, bool) {
	o := p.outputs.Get()[p.key()]
	for i, b := range o.branches {
		if b.id == stepID {
			return b, i, true
		}
	}
	return stepView{}, -1, false
}

func (p *panel) branchAtPeek(stepID string) (stepView, int, bool) {
	o := p.outputs.Peek()[p.keyPeek()]
	for i, b := range o.branches {
		if b.id == stepID {
			return b, i, true
		}
	}
	return stepView{}, -1, false
}

func stepStatusMark(status string) string {
	switch status {
	case "done":
		return " ✓"
	case "running":
		return " …"
	case "skipped":
		return " 跳过"
	case "error":
		return " ✕"
	default:
		return ""
	}
}

func (a *app) resultView() {
	p := a.panel
	ui.Row().Style(resultHead).Children(func() {
		ui.Text(p.resultLabel).Style(resultLabel)
		ui.Text(p.status).Style(hint, s.Grow(1))
		ui.Show(p.busy, func() {
			ui.Image(mascot()).Style(smallLogo)
			ui.Button("停止").Style(linkButton).OnClick(a.stop)
		})
	})
	ui.Show(func() bool { return len(p.stepIDs.Get()) > 1 }, a.stepProgressView)
	ui.Show(func() bool { return len(p.branchIDs.Get()) > 1 }, a.parallelResultView, a.singleResultView)
}

func (a *app) stepProgressView() {
	p := a.panel
	ui.Row().Style(stepStrip).Children(func() {
		ui.For(p.stepIDs, func(id string) string { return id }, func(stepID string) {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Show(func() bool {
					_, i, ok := p.stepAt(stepID)
					return ok && i > 0
				}, func() {
					ui.Text(func() string {
						o := p.outputs.Get()[p.key()]
						for i, st := range o.steps {
							if st.id == stepID && i > 0 {
								if o.steps[i-1].stageIndex == st.stageIndex {
									return "∥"
								}
								return "→"
							}
						}
						return ""
					}).Style(hint)
				})
				ui.Button(func() string {
					st, i, ok := p.stepAt(stepID)
					if !ok {
						return stepID
					}
					return stepNumberBadge(i) + " " + st.name + stepStatusMark(st.status)
				}).Style(s.Dynamic(func() s.Attr {
					st, _, ok := p.stepAt(stepID)
					if !ok {
						return stepPill
					}
					if st.status == "error" {
						return stepPillErr
					}
					if p.inspectStep.Get() == stepID || st.status == "running" {
						return stepPillOn
					}
					return stepPill
				})).OnClick(func() {
					if p.inspectStep.Peek() == stepID {
						p.inspectStep.Set("")
					} else {
						p.inspectStep.Set(stepID)
					}
				})
			})
		})
	})
	ui.Show(func() bool {
		id := p.inspectStep.Get()
		if id == "" {
			return false
		}
		_, _, ok := p.stepAt(id)
		return ok
	}, func() {
		ui.Column().Style(inspectCard).Children(func() {
			ui.Row().Style(cardHead).Children(func() {
				ui.Text(func() string {
					st, _, ok := p.stepAt(p.inspectStep.Get())
					if !ok {
						return ""
					}
					if st.elapsed > 0 {
						return fmt.Sprintf("步骤输出 · %s · %dms", st.name, st.elapsed.Milliseconds())
					}
					return "步骤输出 · " + st.name
				}).Style(cardTitle)
				ui.Button("复制步骤").Style(linkButton).OnClick(func() {
					o := p.outputs.Peek()[p.keyPeek()]
					id := p.inspectStep.Peek()
					for _, st := range o.steps {
						if st.id == id && st.text != "" {
							p.clip.SetText(st.text)
							a.flashCopied()
							return
						}
					}
				})
				ui.Button("收起").Style(linkButton).OnClick(func() { p.inspectStep.Set("") })
			})
			ui.Text(func() string {
				st, _, ok := p.stepAt(p.inspectStep.Get())
				if !ok {
					return ""
				}
				if st.errText != "" {
					return "错误：" + st.errText
				}
				if st.text != "" {
					return st.text
				}
				if st.status == "skipped" {
					return "（条件未满足，已跳过）"
				}
				return "…"
			}).Selectable().Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (a *app) singleResultView() {
	p := a.panel
	ui.ScrollView().Style(resultBox).Children(func() {
		ui.Text(func() string {
			if r := p.result.Get(); r != "" {
				return r
			}
			return "…"
		}).Selectable().Style(s.Dynamic(func() s.Attr {
			return s.Of(s.FontSize(resultFontSizes[min(max(p.fontSize.Get(), 0), 2)]), s.LineHeight(1.5))
		}))
	})
}

func (a *app) parallelResultView() {
	p := a.panel
	ui.Row().Style(branchBar).Children(func() {
		ui.For(p.branchIDs, func(id string) string { return id }, func(stepID string) {
			ui.Button(func() string {
				b, i, ok := p.branchAt(stepID)
				if !ok {
					return stepID
				}
				return stepNumberBadge(i) + " " + b.name + stepStatusMark(b.status)
			}).Style(s.Dynamic(func() s.Attr {
				b, i, ok := p.branchAt(stepID)
				if !ok {
					return chip
				}
				if i == min(max(p.activeBranch.Get(), 0), max(len(p.branchIDs.Get())-1, 0)) {
					return chipOn
				}
				if b.status == "error" {
					return stepPillErr
				}
				return chip
			})).OnClick(func() {
				if _, i, ok := p.branchAtPeek(stepID); ok {
					p.activeBranch.Set(i)
				}
			})
		})
		ui.Spacer()
		ui.Text(func() string { return fmt.Sprintf("%d 路并行", len(p.branchIDs.Get())) }).Style(badge)
		ui.Show(func() bool { return len(p.branchIDs.Get()) == 2 }, func() {
			ui.Button(func() string {
				if p.parallelLayout.Get() == 0 {
					return "标签视图"
				}
				return "并排对比"
			}).Style(linkButton).OnClick(func() {
				p.parallelLayout.Set(1 - p.parallelLayout.Peek())
			})
		})
	})
	ui.Show(func() bool { return len(p.branchIDs.Get()) == 2 && p.parallelLayout.Get() == 0 }, a.parallelSplitView, a.parallelTabsView)
}

func (a *app) parallelSplitView() {
	p := a.panel
	ui.Row().Style(splitRow).Children(func() {
		ui.For(p.branchIDs, func(id string) string { return id }, func(stepID string) {
			initialName := stepID
			if b, _, ok := p.branchAtPeek(stepID); ok && b.name != "" {
				initialName = b.name
			}
			ui.Column().Style(s.Dynamic(func() s.Attr {
				_, i, ok := p.branchAt(stepID)
				if ok && i == min(max(p.activeBranch.Get(), 0), max(len(p.branchIDs.Get())-1, 0)) {
					return branchCardOn
				}
				return branchCard
			})).Children(func() {
				ui.Row().Style(branchHead).Children(func() {
					ui.Button(func() string {
						b, i, ok := p.branchAt(stepID)
						if !ok {
							return stepID
						}
						return stepNumberBadge(i) + " " + b.name + stepStatusMark(b.status)
					}).Style(s.Dynamic(func() s.Attr {
						_, i, ok := p.branchAt(stepID)
						if ok && i == min(max(p.activeBranch.Get(), 0), max(len(p.branchIDs.Get())-1, 0)) {
							return branchTitleOn
						}
						return branchTitleBtn
					})).OnClick(func() {
						if _, i, ok := p.branchAtPeek(stepID); ok {
							p.activeBranch.Set(i)
						}
					})
					ui.Spacer()
					ui.Button("复制").Label("复制 " + initialName).Style(linkButton).OnClick(func() {
						if b, i, ok := p.branchAtPeek(stepID); ok {
							p.activeBranch.Set(i)
							if b.text != "" {
								p.clip.SetText(b.text)
								a.flashCopied()
							}
						}
					})
				})
				ui.ScrollView().Style(s.Grow(1), s.Height(0)).Children(func() {
					ui.Text(func() string {
						b, _, ok := p.branchAt(stepID)
						if !ok {
							return "…"
						}
						if b.errText != "" {
							return "错误：" + b.errText
						}
						if b.text != "" {
							return b.text
						}
						if b.status == "skipped" {
							return "（已跳过）"
						}
						return "…"
					}).Selectable().Style(s.Dynamic(func() s.Attr {
						b, _, ok := p.branchAt(stepID)
						fs := resultFontSizes[min(max(p.fontSize.Get(), 0), 2)]
						if ok && b.errText != "" {
							return s.Of(branchErrNotice, s.LineHeight(1.5))
						}
						return s.Of(s.FontSize(fs), s.LineHeight(1.5))
					}))
				})
			})
		})
	})
}

func (a *app) parallelTabsView() {
	p := a.panel
	ui.ScrollView().Style(resultBox).Children(func() {
		ui.Text(func() string {
			o := p.outputs.Get()[p.key()]
			if len(o.branches) == 0 {
				return "…"
			}
			idx := min(max(p.activeBranch.Get(), 0), len(o.branches)-1)
			b := o.branches[idx]
			if b.errText != "" {
				return "错误：" + b.errText
			}
			if b.text != "" {
				return b.text
			}
			if b.status == "skipped" {
				return "（已跳过）"
			}
			return "…"
		}).Selectable().Style(s.Dynamic(func() s.Attr {
			o := p.outputs.Get()[p.key()]
			fs := resultFontSizes[min(max(p.fontSize.Get(), 0), 2)]
			if len(o.branches) > 0 {
				idx := min(max(p.activeBranch.Get(), 0), len(o.branches)-1)
				if o.branches[idx].errText != "" {
					return s.Of(branchErrNotice, s.LineHeight(1.5))
				}
			}
			return s.Of(s.FontSize(fs), s.LineHeight(1.5))
		}))
	})
}

func (a *app) templateListView() {
	p := a.panel
	ui.Column().Style(s.Grow(1), s.Height(0)).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Padding(0, 16, 6, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
			p.search = ui.TextInput(p.query).Placeholder("搜索流水线或模板").Search().
				OnTextKey(func(k ui.TextKey) bool { return a.listKey(k) })
			p.search.Label("搜索流水线或模板").Style(searchBox).AutoFocus()
			ui.Button("+ 用 AI 组合").Style(s.FontSize(12)).OnClick(a.newTemplate)
		})
		ui.Divider()
		p.list = ui.List(p.shown, func(f core.Flow) string { return f.ID }, a.flowRow).
			Select(p.chosen).RowLabel(func(f core.Flow) string { return f.Name }).
			RowStyle(s.Of(s.Padding(0), s.Background(s.Transparent))).
			OnActivate(func(f core.Flow) { a.useTemplate(f.ID) }).
			Style(listStyle)
		ui.Show(func() bool { return len(p.shown.Get()) == 0 }, func() {
			ui.Text("没有找到流水线或模板").Style(hint, s.Padding(16))
		})
	})
}

func (a *app) flowRow(f core.Flow, r ui.ListRow) {
	p := a.panel
	fs := p.flows.Peek()
	i := slices.IndexFunc(fs, func(x core.Flow) bool { return x.ID == f.ID })
	topo := flowTopologyBadge(f)
	subtitle := f.Description
	if topo != "单步" {
		if summary := flowStepsSummary(f); summary != "" {
			subtitle = summary
		}
	}
	ui.Row().Style(s.Dynamic(func() s.Attr {
		if r.Selected() {
			return tplRowOn
		}
		return tplRow
	})).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(f.Name).Style(tplName)
			ui.Text(subtitle).Style(tplDesc)
		})
		if slices.ContainsFunc(p.suggestedFlows.Peek(), func(x core.Flow) bool { return x.ID == f.ID }) {
			ui.Text("当前应用").Style(badgeAccent)
		}
		if f.Input == core.MediaImage {
			ui.Text("截图").Style(badge)
		} else {
			ui.Text("文本").Style(badge)
		}
		if topo != "单步" {
			ui.Text(topo).Style(badgeAccent)
		}
		kind := "自定义"
		if f.Builtin {
			kind = "内置"
		}
		ui.Text(kind).Style(badge)
		if i >= 0 && i < 9 {
			ui.Text(ui.ShortcutText(ui.Alt, ui.Key1+ui.Key(i))).Style(hint, s.MinWidth(28), s.TextAlign(s.End))
		}
	})
}

func (a *app) footerView() {
	p := a.panel
	ui.Row().Style(footer).Children(func() {
		ui.Show(func() bool { return p.err.Get() != "" }, func() {
			ui.Text(p.err).Style(errorText)
		}, func() {
			ui.Text(func() string {
				switch {
				case p.listShown():
					return "↑↓ 选择   ↵ 运行   ⌘E 编辑   ⌘N 用 AI 组合   esc 返回"
				case p.busy.Get():
					return p.providerLabel.Get() + " · esc 停止"
				case len(p.branchIDs.Get()) > 1:
					return p.providerLabel.Get() + " · ←/→ 切换分支"
				case p.result.Get() != "":
					return p.providerLabel.Get()
				}
				return p.providerLabel.Get() + " · Tab 切换模式   ↵ 执行   esc 关闭"
			}).Style(hint, s.Grow(1), s.SingleLine(true))
		})
		ui.Show(func() bool { return p.result.Get() != "" && !p.listShown() }, func() {
			ui.Button(func() string {
				if p.copied.Get() {
					return "已复制 ✓"
				}
				return "复制 ⌘C"
			}).Style(s.Dynamic(func() s.Attr {
				if p.copied.Get() {
					return copiedStyle
				}
				return s.FontSize(12)
			})).OnClick(a.copyResult)
			ui.Show(p.fromSelection, func() {
				ui.Button("替换原文 ⌘↵").Style(s.FontSize(12)).OnClick(a.replaceSource)
			})
			ui.Button("重新生成 ⌘R").Style(s.FontSize(12)).OnClick(a.regenerate)
		})
	})
}

// inputKey handles the keys of the input before it does.
func (a *app) inputKey(k ui.TextKey) bool {
	switch {
	case k.Key == ui.KeyEnter && k.Mods == 0:
		a.run()
	case k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift):
		by := 1
		if k.Mods == ui.Shift {
			by = -1
		}
		a.cycleMode(by)
	case k.Key == ui.KeyC && k.Mods == ui.Cmd:
		// Cmd+C copies the result unless text of the input is selected.
		if start, end := a.panel.field.TextSelection(); start != end || a.panel.result.Peek() == "" {
			return false
		}
		a.copyResult()
	default:
		return false
	}
	return true
}

// listKey handles the keys of the flow/template search.
func (a *app) listKey(k ui.TextKey) bool {
	p := a.panel
	switch {
	case k.Key == ui.KeyDown || k.Key == ui.KeyUp:
		fs := p.shown.Peek()
		if len(fs) == 0 {
			return true
		}
		i := slices.IndexFunc(fs, func(f core.Flow) bool { return f.ID == p.chosen.Peek() })
		if k.Key == ui.KeyDown {
			i++
		} else {
			i--
		}
		i = max(0, min(i, len(fs)-1))
		p.chosen.Set(fs[i].ID)
		if p.list != nil {
			p.list.ScrollTo(i, 0)
		}
	case k.Key == ui.KeyEnter && k.Mods == 0:
		if id := p.chosen.Peek(); id != "" {
			a.useTemplate(id)
		}
	case k.Key == ui.KeyE && k.Mods == ui.Cmd:
		a.editTemplate(p.chosen.Peek())
	case k.Key == ui.KeyN && k.Mods == ui.Cmd:
		a.newTemplate()
	case k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift):
		by := 1
		if k.Mods == ui.Shift {
			by = -1
		}
		a.cycleMode(by)
	default:
		return false
	}
	return true
}

func (a *app) editTemplate(id string) {
	if id != "" {
		a.openSettings(tabTemplates, id)
	}
}

func (a *app) newTemplate() { a.editTemplate(newTemplateID) }

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}

// runLabel is the label the result will carry, shown before the first delta.
func (a *app) runLabel() string {
	p := a.panel
	switch p.mode.Peek() {
	case modeRewrite:
		if i := p.style.Peek(); i < len(rewriteStyles) {
			return "重排结果 · " + rewriteStyles[i].Name
		}
		return "重排结果 · 自定义"
	case modeTemplates:
		return a.templateName(p.template.Peek())
	case modeOCR:
		if name := a.templateName(p.ocrFlowID.Peek()); name != "" {
			return name
		}
		return "译文 · " + p.target.Peek()
	}
	return "译文 · " + p.target.Peek()
}

func initialFlowSteps(f core.Flow) ([]stepView, []stepView) {
	var steps []stepView
	var firstStage []stepView
	for si, st := range f.Stages {
		for _, step := range st.Steps {
			name := strings.TrimSpace(step.Name)
			if name == "" {
				name = blockShortTitle(step.Block)
			}
			sv := stepView{stageIndex: si, id: step.ID, name: name, block: step.Block, status: "pending"}
			steps = append(steps, sv)
			if si == 0 {
				firstStage = append(firstStage, sv)
			}
		}
	}
	return steps, firstStage
}

func stepsOfStage(steps []stepView, stageIndex int) []stepView {
	var out []stepView
	for _, st := range steps {
		if st.stageIndex == stageIndex {
			out = append(out, st)
		}
	}
	return out
}

func stepViewsFromResults(res []core.StepResult) []stepView {
	out := make([]stepView, len(res))
	for i, r := range res {
		status := "done"
		errText := ""
		switch {
		case r.Skipped:
			status = "skipped"
		case r.Err != nil:
			status = "error"
			errText = r.Err.Error()
		}
		name := r.StepName
		if name == "" {
			name = blockShortTitle(r.Block)
		}
		out[i] = stepView{
			stageIndex: r.StageIndex, id: r.StepID, name: name, block: r.Block,
			status: status, text: r.Output, errText: errText, elapsed: r.Elapsed,
		}
	}
	return out
}

// runCaptureFlow runs the configured image OCR flow on img in modeOCR.
func (a *app) runCaptureFlow(img []byte) {
	p := a.panel
	flowID := p.ocrFlowID.Peek()
	f, ok := flowByID(p.flows.Peek(), flowID)
	if !ok {
		f, _ = flowByID(p.flows.Peek(), core.DefaultConfig().OCRFlowID)
	}
	p.source = core.SourceContext{Origin: core.OriginCapture}
	a.runFlowInPanel(f, core.FlowInput{
		Image:      append([]byte(nil), img...),
		TargetLang: p.target.Peek(),
		Source:     p.source,
	}, true)
}

// runFlowInPanel executes f through Workspace.RunFlow, streaming step progress
// and parallel branch outputs cleanly into the panel's signals.
func (a *app) runFlowInPanel(f core.Flow, input core.FlowInput, isCapture bool) {
	p := a.panel
	if p.cancel != nil {
		p.cancel()
	}
	label := f.Name
	if label == "" {
		label = a.runLabel()
	}
	activeKey := p.keyPeek()
	p.gen++
	gen := p.gen
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	initSteps, initBranches := initialFlowSteps(f)
	p.updateOutput(activeKey, func(output) output {
		return output{label: label, flowID: f.ID, steps: initSteps, branches: initBranches}
	})
	p.activeBranch.Set(0)
	p.inspectStep.Set("")
	p.err.Set("")
	if isCapture {
		p.status.Set("识别中…")
	} else {
		p.status.Set("生成中…")
	}
	p.busy.Set(true)
	p.sourceOpen.Set(false)
	post := p.post
	start := time.Now()
	flowCopy := f
	isMulti := len(initSteps) > 1
	go func() {
		defer cancel()
		runFn := a.workspace().RunFlow
		if flowHasElevated(flowCopy) {
			runFn = a.kernel.RunFlowAdmin
		}
		res, err := runFn(ctx, core.FlowRequest{Inline: &flowCopy, Input: input}, func(ev core.FlowEvent) {
			post(func() {
				if p.gen != gen {
					return
				}
				switch ev.Kind {
				case core.EventStageStart:
					p.updateOutput(activeKey, func(o output) output {
						if br := stepsOfStage(o.steps, ev.StageIndex); len(br) > 0 {
							o.branches = br
						}
						return o
					})
				case core.EventStepStart:
					if isCapture && ev.Block == "ocr" {
						p.status.Set("识别中…")
					} else if ev.StepName != "" && isMulti {
						p.status.Set(ev.StepName + "…")
					}
					p.updateOutput(activeKey, func(o output) output {
						for i := range o.steps {
							if o.steps[i].id == ev.StepID {
								o.steps[i].status = "running"
							}
						}
						for i := range o.branches {
							if o.branches[i].id == ev.StepID {
								o.branches[i].status = "running"
							}
						}
						return o
					})
				case core.EventStepDelta:
					p.updateOutput(activeKey, func(o output) output {
						for i := range o.steps {
							if o.steps[i].id == ev.StepID {
								o.steps[i].text += ev.Delta
							}
						}
						for i := range o.branches {
							if o.branches[i].id == ev.StepID {
								o.branches[i].text += ev.Delta
							}
						}
						if len(o.branches) <= 1 {
							o.text += ev.Delta
						} else {
							for _, b := range o.branches {
								if b.text != "" {
									o.text = b.text
									break
								}
							}
						}
						return o
					})
				case core.EventStepDone:
					if isCapture && ev.Block == "ocr" {
						p.input.Set(ev.Output)
						p.lastOCRText = ev.Output
						newKey := p.keyPeek()
						if newKey != activeKey {
							p.moveOutputKey(activeKey, newKey)
							activeKey = newKey
						}
					}
					p.updateOutput(activeKey, func(o output) output {
						for i := range o.steps {
							if o.steps[i].id == ev.StepID {
								o.steps[i].status = "done"
								o.steps[i].text = ev.Output
								o.steps[i].elapsed = ev.Elapsed
							}
						}
						for i := range o.branches {
							if o.branches[i].id == ev.StepID {
								o.branches[i].status = "done"
								o.branches[i].text = ev.Output
								o.branches[i].elapsed = ev.Elapsed
							}
						}
						if len(o.branches) <= 1 {
							o.text = ev.Output
						} else if o.branches[0].id == ev.StepID || o.text == "" {
							o.text = ev.Output
						}
						return o
					})
				case core.EventStepSkip:
					p.updateOutput(activeKey, func(o output) output {
						for i := range o.steps {
							if o.steps[i].id == ev.StepID {
								o.steps[i].status = "skipped"
							}
						}
						for i := range o.branches {
							if o.branches[i].id == ev.StepID {
								o.branches[i].status = "skipped"
							}
						}
						return o
					})
				case core.EventStepError:
					errMsg := ""
					if ev.Err != nil {
						errMsg = ev.Err.Error()
					}
					p.updateOutput(activeKey, func(o output) output {
						for i := range o.steps {
							if o.steps[i].id == ev.StepID {
								o.steps[i].status = "error"
								o.steps[i].errText = errMsg
								o.steps[i].elapsed = ev.Elapsed
							}
						}
						for i := range o.branches {
							if o.branches[i].id == ev.StepID {
								o.branches[i].status = "error"
								o.branches[i].errText = errMsg
								o.branches[i].elapsed = ev.Elapsed
							}
						}
						return o
					})
				}
			})
		})
		elapsed := res.Elapsed
		if elapsed == 0 {
			elapsed = time.Since(start)
		}
		post(func() {
			if p.gen != gen {
				return
			}
			p.busy.Set(false)
			p.cancel = nil
			switch {
			case errors.Is(err, context.Canceled):
				p.status.Set("已停止")
			case err != nil:
				p.status.Set("")
				if errors.Is(err, core.ErrEmptyOCR) {
					p.err.Set(core.ErrEmptyOCR.Error())
				} else if isCapture && strings.TrimSpace(p.input.Peek()) == "" {
					p.err.Set("识别失败：" + err.Error())
				} else {
					p.err.Set(err.Error())
				}
				if p.result.Peek() == "" {
					p.sourceOpen.Set(true)
				}
			default:
				p.updateOutput(activeKey, func(o output) output {
					o.text = res.FinalText
					if len(res.Steps) > 0 {
						o.steps = stepViewsFromResults(res.Steps)
					}
					if len(res.Branches) > 0 {
						o.branches = stepViewsFromResults(res.Branches)
					}
					return o
				})
				if isMulti {
					doneCount := 0
					for _, st := range res.Steps {
						if !st.Skipped && st.Err == nil {
							doneCount++
						}
					}
					p.status.Set(fmt.Sprintf("%d 步完成 · %.1fs", doneCount, elapsed.Seconds()))
				} else {
					p.status.Set(fmt.Sprintf("生成完成 · %.1fs", elapsed.Seconds()))
				}
			}
		})
	}()
}

// run sends the input to the core, streaming the reply into the result.
func (a *app) run() {
	p := a.panel
	text := strings.TrimSpace(p.input.Peek())
	if p.listShown() {
		return
	}
	mode := p.mode.Peek()
	source := p.source
	if source.Origin == "" {
		source.Origin = core.OriginManual
	}
	target := p.target.Peek()

	if mode == modeOCR {
		ocrFlow, ok := flowByID(p.flows.Peek(), p.ocrFlowID.Peek())
		if !ok {
			ocrFlow, _ = flowByID(p.flows.Peek(), core.DefaultConfig().OCRFlowID)
		}
		if text != "" && (len(p.lastImage) == 0 || text != p.lastOCRText) {
			if cont, ok := flowAfterLeadingOCR(ocrFlow); ok {
				a.runFlowInPanel(cont, core.FlowInput{Text: text, Image: p.lastImage, TargetLang: target, Source: source}, false)
				return
			}
			// OCR-only flow with edited text: fall through to atomic Translate below.
		} else if len(p.lastImage) > 0 {
			a.runCaptureFlow(p.lastImage)
			return
		} else if text == "" {
			return
		}
	}

	if text == "" {
		return
	}
	if mode == modeTemplates {
		f, ok := flowByID(p.flows.Peek(), p.template.Peek())
		if !ok {
			p.err.Set("流水线不存在")
			return
		}
		a.runFlowInPanel(f, core.FlowInput{Text: text, Image: p.lastImage, TargetLang: target, Source: source}, false)
		return
	}

	if p.cancel != nil {
		p.cancel()
	}
	label := a.runLabel()
	key := p.keyPeek()
	p.gen++
	gen := p.gen
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.updateOutput(key, func(output) output { return output{label: label} })
	p.activeBranch.Set(0)
	p.inspectStep.Set("")
	p.err.Set("")
	p.status.Set("生成中…")
	p.busy.Set(true)
	p.sourceOpen.Set(false)
	post := p.post
	start := time.Now()
	// Signals belong to the UI thread. Snapshot every request input here;
	// the worker below must not touch the panel's signals.
	style := p.style.Peek()
	custom := p.custom.Peek()
	go func() {
		defer cancel()
		onDelta := func(delta string) {
			post(func() {
				if p.gen == gen {
					p.updateOutput(key, func(o output) output {
						o.text += delta
						return o
					})
				}
			})
		}
		var result core.RunResult
		var err error
		switch mode {
		case modeRewrite:
			result, err = a.workspace().Rewrite(ctx, core.RewriteRequest{
				Text: text, StyleIndex: style, CustomInstruction: custom, Source: source,
			}, onDelta)
		default:
			result, err = a.workspace().Translate(ctx, core.TranslateRequest{
				Text: text, TargetLang: target, Source: source,
			}, onDelta)
		}
		elapsed := result.Elapsed
		if elapsed == 0 {
			elapsed = time.Since(start)
		}
		post(func() {
			if p.gen != gen {
				return
			}
			p.busy.Set(false)
			p.cancel = nil
			switch {
			case errors.Is(err, context.Canceled):
				p.status.Set("已停止")
			case err != nil:
				p.status.Set("")
				p.err.Set(err.Error())
				if p.result.Peek() == "" {
					p.sourceOpen.Set(true)
				}
			default:
				p.status.Set(fmt.Sprintf("生成完成 · %.1fs", elapsed.Seconds()))
			}
		})
	}()
}

func (a *app) regenerate() {
	if !a.panel.listShown() {
		a.run()
	}
}

func (a *app) stop() {
	if p := a.panel; p.cancel != nil {
		p.cancel()
	}
}

// escape stops the reply being streamed, leaves the flow list or active flow,
// or hides the panel.
func (a *app) escape() {
	p := a.panel
	switch {
	case p.busy.Peek() && p.cancel != nil:
		p.cancel()
	case p.mode.Peek() == modeTemplates && p.template.Peek() != "":
		a.selectMode(modeTemplates)
	case p.listShown():
		p.setMode(modeTranslate)
	default:
		a.hide()
	}
}

func (a *app) copyResult() {
	if r := a.panel.result.Peek(); r != "" {
		a.panel.clip.SetText(r)
		a.flashCopied()
	}
}

// flashCopied shows 已复制 on the copy button briefly.
func (a *app) flashCopied() {
	p := a.panel
	p.copied.Set(true)
	post := p.post
	time.AfterFunc(1500*time.Millisecond, func() {
		post(func() { p.copied.Set(false) })
	})
}

func (a *app) copySource() {
	if t := a.panel.input.Peek(); t != "" {
		a.panel.clip.SetText(t)
		a.panel.status.Set("已复制原文")
	}
}

// replaceSource puts the result in place of the selection it came from.
func (a *app) replaceSource() {
	p := a.panel
	r := p.result.Peek()
	if r == "" || !p.fromSelection.Peek() || p.busy.Peek() {
		return
	}
	a.hide()
	go func() {
		// The app the text came from takes the keyboard back as the panel
		// hides.
		time.Sleep(120 * time.Millisecond)
		if err := pasteText(a.desk, a.clip, r); err != nil {
			a.onPanel(func() {
				p.err.Set("替换失败：" + err.Error())
				a.show()
			})
		}
	}()
}
