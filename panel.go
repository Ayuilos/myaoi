package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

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

var mascot = func() *ui.Bitmap {
	b, err := ui.DecodeBitmap(mascotPNG)
	if err != nil {
		panic(err)
	}
	return b
}()

var (
	page        = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	header      = s.Of(s.Direction(s.Horizontal), s.Padding(12, 14, 8, 14), s.Gap(6), s.Align(s.Center))
	capsule     = s.Of(s.Padding(5, 12), s.Radius(999), s.FontSize(13), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover)))
	capsuleOn   = s.Of(capsule, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Hover(s.Background(s.Palette.AccentHover)))
	chipRow     = s.Of(s.Direction(s.Horizontal), s.Padding(0, 14, 8, 14), s.Gap(6), s.Align(s.Center), s.Wrap(true))
	chip        = s.Of(s.Padding(3, 10), s.Radius(999), s.FontSize(12))
	chipOn      = s.Of(chip, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.BorderColor(s.Palette.Accent))
	sourceBox   = s.Of(s.Width(s.Fill), s.FontSize(16), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(s.Transparent)), s.Padding(8, 16))
	sourceCard  = s.Of(s.Margin(0, 14, 6, 14), s.Padding(8, 12), s.Radius(10), s.Background(s.Palette.Surface), s.Gap(4))
	cardHead    = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	cardTitle   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
	preview     = s.Of(s.FontSize(13), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	linkButton  = s.Of(s.Padding(0, 4), s.FontSize(12), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.Accent), s.MinHeight(0))
	resultHead  = s.Of(s.Direction(s.Horizontal), s.Padding(8, 16, 0, 16), s.Gap(8), s.Align(s.Center))
	resultLabel = s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
	resultBox   = s.Of(s.Grow(1), s.Height(0), s.Padding(6, 16, 12, 16))
	emptyBox    = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))
	emptyLogo   = s.Of(s.Width(64), s.Height(64))
	emptyTitle  = s.Of(s.FontSize(15), s.FontWeight(s.Bold))
	smallLogo   = s.Of(s.Width(16), s.Height(16), s.NoShrink(true))
	footer      = s.Of(s.Direction(s.Horizontal), s.Padding(8, 14), s.Gap(10), s.Align(s.Center))
	hint        = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	copiedStyle = s.Of(s.FontSize(12), s.Background(s.RGB(34, 150, 84)), s.TextColor(s.RGB(255, 255, 255)), s.Radius(7))
	errorText   = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1), s.SingleLine(true))
	searchBox   = s.Of(s.Grow(1), s.FontSize(16), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(s.Transparent)))
	listStyle   = s.Of(s.Grow(1), s.Height(0), s.Padding(4, 8), s.Background(s.Transparent))
	tplRow      = s.Of(s.Direction(s.Horizontal), s.Padding(8, 10), s.Gap(10), s.Align(s.Center), s.Radius(8), s.Width(s.Fill))
	tplRowOn    = s.Of(tplRow, s.Background(s.Palette.Accent.Alpha(0.14)))
	tplName     = s.Of(s.FontSize(14), s.FontWeight(s.Bold))
	tplDesc     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	badge       = s.Of(s.FontSize(11), s.Padding(1, 6), s.Radius(4), s.Background(s.Palette.Surface), s.TextColor(s.Palette.TextMuted))
)

// output is one generated answer, kept by the key of the function,
// its parameters and the input that made it.
type output struct {
	label string
	text  string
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
	err, status *ui.Signal[string]
	copied      *ui.Signal[bool]
	mode                       *ui.Signal[int]
	target                     *ui.Signal[string]
	// style is the rewrite chosen, an index of rewriteStyles, or
	// len(rewriteStyles) for the user's own instruction in custom.
	style  *ui.Signal[int]
	custom *ui.Signal[string]
	busy   *ui.Signal[bool]
	// fromSelection says the input is the selection of another app, which
	// the result can replace.
	fromSelection *ui.Signal[bool]
	sourceOpen    *ui.Signal[bool]
	// template is the ID of the template run in modeTemplates; "" shows
	// the list, filtered by query, with chosen highlighted.
	template, query, chosen *ui.Signal[string]
	templates               *ui.Signal[[]template]
	providerLabel           *ui.Signal[string]
	fontSize                *ui.Signal[int]
	keys, ocrKeys           *ui.Signal[string]

	gen    int
	cancel context.CancelFunc
	field  *ui.TextAreaElement
	search *ui.TextInputElement
	list   *ui.ListElement[template, string]
	shown  *ui.Memo[[]template]
	post   func(func())
	clip   ui.Clipboard
}

func newPanel(cfg config) *panel {
	p := &panel{
		input: ui.NewSignal(""), outputs: ui.NewSignalFunc(map[string]output{}, nil),
		copied: ui.NewSignal(false), err: ui.NewSignal(""), status: ui.NewSignal(""),
		mode: ui.NewSignal(modeTranslate), target: ui.NewSignal(cfg.TargetLang),
		style: ui.NewSignal(0), custom: ui.NewSignal(""), busy: ui.NewSignal(false),
		fromSelection: ui.NewSignal(false), sourceOpen: ui.NewSignal(false),
		template: ui.NewSignal(""), query: ui.NewSignal(""), chosen: ui.NewSignal(""),
		templates: ui.NewSignalFunc(allTemplates(cfg.Templates), nil),
		providerLabel: ui.NewSignal(""),
		fontSize: ui.NewSignal(cfg.FontSize), keys: ui.NewSignal(""), ocrKeys: ui.NewSignal(""),
	}
	p.post = func(fn func()) { fn() }
	return p
}

// sync brings the panel in line with the config.
func (p *panel) sync(a *app, cfg config) {
	p.templates.Set(allTemplates(cfg.Templates))
	if pr, ok := cfg.provider(cfg.TextProvider); ok {
		p.providerLabel.Set(pr.label())
	} else {
		p.providerLabel.Set("未配置服务商")
	}
	p.fontSize.Set(cfg.FontSize)
	p.keys.Set(keysText(cfg.PanelShortcut))
	p.ocrKeys.Set(keysText(cfg.OCRShortcut))
	if t := p.template.Peek(); t != "" && !slices.ContainsFunc(p.templates.Peek(), func(x template) bool { return x.ID == t }) {
		p.template.Set("")
	}
}

// errNoAPIKey and errNoModel ask the user to finish the settings.
var (
	errNoAPIKey   = errors.New("还没有填写 API Key，请先打开设置（⌘,）")
	errNoModel    = errors.New("还没有选择模型，请先打开设置（⌘,）")
	errNoProvider = errors.New("还没有配置 AI 服务商，请先打开设置（⌘,）")
)

func isUnsupported(err error) bool { return errors.Is(err, errors.ErrUnsupported) }

// listShown reports whether the panel shows the template list.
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
		return "O\x00" + p.target.Get() + "\x00" + input
	}
	return "T\x00" + p.target.Get() + "\x00" + input
}

// updateOutput rewrites the answer of key, copying the map as signals
// of slices and maps ask.
func (p *panel) updateOutput(key string, f func(output) output) {
	p.outputs.Update(func(m map[string]output) map[string]output {
		n := make(map[string]output, len(m)+1)
		for k, v := range m {
			n[k] = v
		}
		n[key] = f(m[key])
		return n
	})
}

// outputHere is the answer of the current key, if one was generated.
func (p *panel) outputHere() (output, bool) {
	o, ok := p.outputs.Peek()[p.key()]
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
		if ts := p.templates.Peek(); len(ts) > 0 {
			p.chosen.Set(ts[0].ID)
		}
	}
	p.mode.Set(m)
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

// useTemplate shows template id's answer for the input, generating it
// when the input never flowed through it.
func (a *app) useTemplate(id string) {
	p := a.panel
	p.mode.Set(modeTemplates)
	p.template.Set(id)
	p.err.Set("")
	p.focus()
	a.runIfInput()
}

func (a *app) panelView() {
	p := a.panel
	c := ui.Current()
	p.post, p.clip = c.Post, c.Clipboard()
	applyTheme(a.cfg.Theme)
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			// The glass follows the system's appearance, the theme may
			// not: a wash of the theme's background keeps text readable.
			return s.Background(s.Palette.Background.Alpha(0.72))
		}
		return s.Attr{}
	}))
	p.result = ui.NewMemo(func() string { return p.outputs.Get()[p.key()].text })
	p.resultLabel = ui.NewMemo(func() string { return p.outputs.Get()[p.key()].label })
	p.shown = ui.NewMemoFunc(func() []template { return filterTemplates(p.templates.Get(), p.query.Get()) }, slices.Equal)
	ui.WatchFunc(p.shown.Get, func(ts, _ []template) {
		if !slices.ContainsFunc(ts, func(t template) bool { return t.ID == p.chosen.Peek() }) {
			if len(ts) > 0 {
				p.chosen.Set(ts[0].ID)
			} else {
				p.chosen.Set("")
			}
		}
	}, slices.Equal)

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
	for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4} {
		ui.Shortcut(ui.Cmd, k, func() { a.selectMode(i) })
	}
	for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		ui.Shortcut(ui.Alt, k, func() {
			if ts := p.templates.Peek(); i < len(ts) {
				a.useTemplate(ts[i].ID)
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
	ui.Row().Style(header).Children(func() {
		ui.Image(mascot).Style(s.Width(20), s.Height(20), s.NoShrink(true), s.Margin(0, 4, 0, 0))
		for i, label := range modeLabels {
			ui.Button(label).Style(s.Dynamic(func() s.Attr {
				if p.mode.Get() == i {
					return capsuleOn
				}
				return capsule
			})).OnClick(func() { a.selectMode(i) })
		}
		ui.Spacer()
		ui.Show(func() bool { m := p.mode.Get(); return m == modeTranslate || m == modeOCR || m == modeTemplates }, func() {
			ui.Select(p.target, targetLanguages).Label("目标语言").Style(s.MinWidth(120), s.FontSize(12))
		})
		ui.Show(func() bool { return p.mode.Get() == modeOCR }, func() {
			ui.Button("重新框选").Style(s.FontSize(12)).OnClick(a.startCapture)
		})
		ui.Button("设置").Style(s.FontSize(12)).OnClick(func() { a.openSettings(tabGeneral, "") })
	})
	ui.Watch(p.target.Get, func(t, prev string) {
		if t != a.cfg.TargetLang {
			a.updateConfig(func(c *config) { c.TargetLang = t })
		}
		// Languages are dials like the rewrite styles: switching shows
		// the answer made for it, generating nothing — ⌘R or ↵ does.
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
	working := func() bool { return p.result.Get() != "" || p.busy.Get() }
	ui.Column().Style(s.Grow(1), s.Height(0)).Children(func() {
		ui.Show(func() bool { return p.mode.Get() == modeTemplates }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Padding(0, 14, 4, 14), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button("← 模板列表").Style(linkButton).OnClick(func() { a.selectMode(modeTemplates) })
				ui.Text(func() string { return "模板 · " + a.templateName(p.template.Get()) }).Style(hint)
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
						return "识别出的文字会出现在这里，可以修改后按 ↵ 重新翻译"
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
					ui.Image(mascot).Style(emptyLogo)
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
	if i := slices.IndexFunc(a.panel.templates.Peek(), func(t template) bool { return t.ID == id }); i >= 0 {
		return a.panel.templates.Peek()[i].Name
	}
	return ""
}

func (a *app) resultView() {
	p := a.panel
	ui.Row().Style(resultHead).Children(func() {
		ui.Text(p.resultLabel).Style(resultLabel)
		ui.Text(p.status).Style(hint, s.Grow(1))
		ui.Show(p.busy, func() {
			ui.Image(mascot).Style(smallLogo)
			ui.Button("停止").Style(linkButton).OnClick(a.stop)
		})
	})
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

func (a *app) templateListView() {
	p := a.panel
	ui.Column().Style(s.Grow(1), s.Height(0)).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Padding(0, 16, 6, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
			p.search = ui.TextInput(p.query).Placeholder("搜索模板").Search().
				OnTextKey(func(k ui.TextKey) bool { return a.listKey(k) })
			p.search.Label("搜索模板").Style(searchBox).AutoFocus()
			ui.Button("新建模板").Style(s.FontSize(12)).OnClick(a.newTemplate)
		})
		ui.Divider()
		p.list = ui.List(p.shown, func(t template) string { return t.ID }, a.templateRow).
			Select(p.chosen).RowLabel(func(t template) string { return t.Name }).
			RowStyle(s.Of(s.Padding(0), s.Background(s.Transparent))).
			OnActivate(func(t template) { a.useTemplate(t.ID) }).
			Style(listStyle)
		ui.Show(func() bool { return len(p.shown.Get()) == 0 }, func() {
			ui.Text("没有找到模板").Style(hint, s.Padding(16))
		})
	})
}

func (a *app) templateRow(t template, r ui.ListRow) {
	p := a.panel
	ts := p.templates.Peek()
	i := slices.IndexFunc(ts, func(x template) bool { return x.ID == t.ID })
	ui.Row().Style(s.Dynamic(func() s.Attr {
		if r.Selected() {
			return tplRowOn
		}
		return tplRow
	})).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(t.Name).Style(tplName)
			ui.Text(t.Description).Style(tplDesc)
		})
		kind := "自定义"
		if t.Builtin {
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
					return "↑↓ 选择   ↵ 使用模板   ⌘E 编辑   esc 返回"
				case p.busy.Get():
					return p.providerLabel.Get() + " · esc 停止"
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

// listKey handles the keys of the template search.
func (a *app) listKey(k ui.TextKey) bool {
	p := a.panel
	switch {
	case k.Key == ui.KeyDown || k.Key == ui.KeyUp:
		ts := p.shown.Peek()
		if len(ts) == 0 {
			return true
		}
		i := slices.IndexFunc(ts, func(t template) bool { return t.ID == p.chosen.Peek() })
		if k.Key == ui.KeyDown {
			i++
		} else {
			i--
		}
		i = max(0, min(i, len(ts)-1))
		p.chosen.Set(ts[i].ID)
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

// prompt returns the messages of the panel's mode for text, the provider
// to send them to and the label of the result.
func (a *app) prompt(text string) (system, user, providerID, label string) {
	p := a.panel
	target := p.target.Peek()
	switch p.mode.Peek() {
	case modeRewrite:
		i := p.style.Peek()
		if i < len(rewriteStyles) {
			return rewritePrompt(rewriteStyles[i].Instruction), text, a.cfg.TextProvider, "重排结果 · " + rewriteStyles[i].Name
		}
		instr := strings.TrimSpace(p.custom.Peek())
		if instr == "" {
			instr = "Improve its clarity and structure."
		}
		return rewritePrompt(instr), text, a.cfg.TextProvider, "重排结果 · 自定义"
	case modeTemplates:
		ts := p.templates.Peek()
		if i := slices.IndexFunc(ts, func(t template) bool { return t.ID == p.template.Peek() }); i >= 0 {
			t := ts[i]
			system, user = t.render(text, target)
			pid := t.Provider
			if pid == "" {
				pid = a.cfg.TextProvider
			}
			return system, user, pid, t.Name
		}
	}
	return translatePrompt(target), text, a.cfg.TextProvider, "译文 · " + target
}

// run sends the input to the model, streaming the reply into the result.
func (a *app) run() {
	p := a.panel
	text := strings.TrimSpace(p.input.Peek())
	if text == "" || p.listShown() {
		return
	}
	if p.cancel != nil {
		p.cancel()
	}
	system, user, providerID, label := a.prompt(text)
	key := p.key()
	p.gen++
	gen := p.gen
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.updateOutput(key, func(o output) output { return output{label: label} })
	p.err.Set("")
	p.status.Set("生成中…")
	p.busy.Set(true)
	p.sourceOpen.Set(false)
	post := p.post
	start := time.Now()
	go func() {
		defer cancel()
		req, err := a.request(ctx, providerID)
		if err == nil {
			req.System, req.User = system, user
			err = a.stream(ctx, req, func(delta string) {
				post(func() {
					if p.gen == gen {
						p.updateOutput(key, func(o output) output {
							o.text += delta
							return o
						})
					}
				})
			})
		}
		elapsed := time.Since(start)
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

// request returns a request to the provider of id, with its key or
// sign-in. It runs off the main thread: a WorkBuddy sign-in may be renewed
// here, which is a network call.
func (a *app) request(ctx context.Context, id string) (chatRequest, error) {
	pr, ok := a.cfg.provider(id)
	if !ok {
		return chatRequest{}, errNoProvider
	}
	if strings.TrimSpace(pr.Model) == "" {
		return chatRequest{}, errNoModel
	}
	return a.prepareRequest(ctx, pr)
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

// escape stops the reply being streamed, leaves the template list or the
// template, or hides the panel.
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
