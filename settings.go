package main

import (
	"context"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	settingsWidth  = 760
	settingsHeight = 540
)

// Tabs of the settings window.
const (
	tabGeneral = iota
	tabProviders
	tabTemplates
	tabAppearance
	tabAbout
)

func tabLabels() []string {
	return []string{"通用", "服务商与模型", "流水线与模板", "外观", "关于" + appName()}
}

var (
	sidebar      = s.Of(s.Width(190), s.NoShrink(true), s.Height(s.Fill), s.Padding(16, 10), s.Gap(4), s.Background(s.Palette.Surface))
	sideBrand    = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(4, 8, 14, 8))
	sideItem     = s.Of(s.Width(s.Fill), s.Justify(s.Start), s.Padding(7, 10), s.Radius(8), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover)))
	sideItemOn   = s.Of(sideItem, s.Background(s.Palette.Accent.Alpha(0.16)), s.TextColor(s.Palette.Accent), s.Hover(s.Background(s.Palette.Accent.Alpha(0.2))))
	content      = s.Of(s.Grow(1), s.Height(s.Fill), s.Width(0))
	contentInner = s.Of(s.Padding(22, 26), s.Gap(14), s.Width(s.Fill))
	pageTitle    = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	sectionTitle = s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.Margin(6, 0, 0, 0))
	group        = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Radius(10), s.Background(s.Palette.Surface), s.Gap(10))
	settingRow   = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Width(s.Fill))
	rowLabel     = s.Of(s.Grow(1), s.Gap(2))
	caption      = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	fieldStyle   = s.Width(s.Fill)
	tag          = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.Padding(2, 4, 2, 10), s.Radius(999), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(1))
	smallButton  = s.Of(s.FontSize(12))
	statusText   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	cardStyle    = s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Radius(10), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Gap(4))
	cardOn       = s.Of(cardStyle, s.BorderColor(s.Palette.Accent), s.BorderWidth(2))
)

// settingsState is the state of the settings window, made as it opens.
type settingsState struct {
	tab    *ui.Signal[int]
	status *ui.Signal[string]

	panelKeys, ocrKeys       *ui.Signal[ui.KeyShortcut]
	trigger, clip, login     *ui.Signal[bool]
	blockEntry               *ui.Signal[string]
	blocklist                *ui.Signal[[]string]
	ocrEngine, theme, fontSz *ui.Signal[int]

	providers                     *ui.Signal[[]core.ProviderStatus]
	editing                       *ui.Signal[string]
	pKind                         *ui.Signal[string]
	pName, pBase, pModel, pKey    *ui.Signal[string]
	pHasKey                       *ui.Signal[bool]
	modelList                     *ui.Signal[[]modelOption]
	pStatus                       *ui.Signal[string]
	wbAccount                     *ui.Signal[string]
	loggingIn                     *ui.Signal[bool]
	fetchingModels                *ui.Signal[bool]
	orConnecting                  *ui.Signal[bool]
	loginCancel                   context.CancelFunc
	orCancel                      context.CancelFunc
	sceneText, sceneOCR, sceneTpl *ui.Signal[string]

	tplFilter                    *ui.Signal[int]
	tplQuery                     *ui.Signal[string]
	tplEditing                   *ui.Signal[string]
	tName, tDesc, tPrompt, tProv *ui.Signal[string]
	tBuiltin                     *ui.Signal[bool]
	aiAsk, tryInput, tryOutput   *ui.Signal[string]
	aiBusy, tryBusy              *ui.Signal[bool]
	tStatus                      *ui.Signal[string]
	tPromptEl                    *ui.TextAreaElement
	custom                       *ui.Signal[[]template]

	flows            *ui.Signal[[]core.Flow]
	blocks           *ui.Signal[[]core.BlockSpec]
	ocrFlowID        *ui.Signal[string]
	ocrFlowName      *ui.Signal[string]
	allowExternal    *ui.Signal[bool]
	allowSystem      *ui.Signal[bool]
	extEnabled       *ui.Signal[bool]
	extProviders     *ui.Signal[[]string]
	fInput           *ui.Signal[int]
	fStages          *ui.Signal[[]*stageDraft]
	fNextKey         int
	fTriggerOpen     *ui.Signal[bool]
	fTriggerAppIDs   *ui.Signal[string]
	fTriggerAppNames *ui.Signal[string]
	draftID          string
	trySteps         *ui.Signal[[]stepView]
	tryStepIDs       *ui.Memo[[]string]
	draftCancel      context.CancelFunc
	tryCancel        context.CancelFunc

	post    func(func())
	openURL func(string)
}

const newTemplateID = "new"

func newSettingsState(a *app) *settingsState {
	snap := a.kernel.Snapshot()
	cfg := snap.Config
	ks := func(accel string) ui.KeyShortcut { k, _ := ui.ParseKeyShortcut(accel); return k }
	st := &settingsState{
		tab: ui.NewSignal(tabGeneral), status: ui.NewSignal(""),
		panelKeys: ui.NewSignal(ks(cfg.PanelShortcut)), ocrKeys: ui.NewSignal(ks(cfg.OCRShortcut)),
		trigger: ui.NewSignal(cfg.SelectionTrigger), clip: ui.NewSignal(cfg.ClipboardFallback), login: ui.NewSignal(a.openAtLogin()),
		blockEntry: ui.NewSignal(""), blocklist: ui.NewSignalFunc(cfg.Blocklist, slices.Equal),
		ocrEngine: ui.NewSignal(map[bool]int{true: 1, false: 0}[cfg.OCREngine == ocrAI]),
		theme:     ui.NewSignal(cfg.Theme), fontSz: ui.NewSignal(cfg.FontSize),

		providers: ui.NewSignalFunc(snap.Providers, func(x, y []core.ProviderStatus) bool { return slices.Equal(x, y) }), editing: ui.NewSignal(""),
		pKind: ui.NewSignal(""), pName: ui.NewSignal(""), pBase: ui.NewSignal(""), pModel: ui.NewSignal(""), pKey: ui.NewSignal(""),
		pHasKey: ui.NewSignal(false), modelList: ui.NewSignalFunc[[]modelOption](nil, slices.Equal), pStatus: ui.NewSignal(""),
		wbAccount: ui.NewSignal(""), loggingIn: ui.NewSignal(false), fetchingModels: ui.NewSignal(false), orConnecting: ui.NewSignal(false),

		tplFilter: ui.NewSignal(0), tplQuery: ui.NewSignal(""), tplEditing: ui.NewSignal(""),
		tName: ui.NewSignal(""), tDesc: ui.NewSignal(""), tPrompt: ui.NewSignal(""), tProv: ui.NewSignal(followDefault),
		tBuiltin: ui.NewSignal(false), aiAsk: ui.NewSignal(""), tryInput: ui.NewSignal(""), tryOutput: ui.NewSignal(""),
		aiBusy: ui.NewSignal(false), tryBusy: ui.NewSignal(false), tStatus: ui.NewSignal(""),
		custom: ui.NewSignalFunc(cfg.Templates, slices.Equal),

		flows:            ui.NewSignalFunc(append([]core.Flow(nil), snap.Flows...), nil),
		blocks:           ui.NewSignalFunc(append([]core.BlockSpec(nil), snap.Blocks...), nil),
		ocrFlowID:        ui.NewSignal(cfg.OCRFlowID),
		ocrFlowName:      ui.NewSignal(flowNameByID(snap.Flows, cfg.OCRFlowID)),
		allowExternal:    ui.NewSignal(cfg.AllowExternalBlocks),
		allowSystem:      ui.NewSignal(cfg.AllowSystemBlocks),
		extEnabled:       ui.NewSignal(cfg.ExternalAPIEnabled),
		extProviders:     ui.NewSignalFunc(append([]string(nil), cfg.ExternalProviders...), slices.Equal),
		fInput:           ui.NewSignal(0),
		fStages:          ui.NewSignalFunc[[]*stageDraft](nil, nil),
		fTriggerOpen:     ui.NewSignal(false),
		fTriggerAppIDs:   ui.NewSignal(""),
		fTriggerAppNames: ui.NewSignal(""),
		trySteps:         ui.NewSignalFunc[[]stepView](nil, nil),
	}
	name := func(id string) string { p, _ := cfg.Provider(id); return p.Name }
	st.sceneText, st.sceneOCR, st.sceneTpl = ui.NewSignal(name(cfg.TextProvider)), ui.NewSignal(name(cfg.OCRProvider)), ui.NewSignal(name(cfg.TemplateProvider))
	st.post = func(fn func()) { fn() }
	return st
}

const followDefault = "跟随默认"

// open shows tab, editing template id ("" none, newTemplateID a new one).
func (st *settingsState) open(a *app, tab int, id string) {
	st.tab.Set(tab)
	if tab == tabTemplates && id != "" {
		st.editTemplate(a, id)
	}
}

func (a *app) showSettings(tab int) { a.showSettingsWith(tab, "") }

func (a *app) showSettingsWith(tab int, id string) {
	mygo.App.Focus()
	if a.settingsWin != nil {
		a.settingsWin.Update(func() { a.settings.open(a, tab, id) })
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}
	a.settings = newSettingsState(a)
	st := a.settings
	st.open(a, tab, id)
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           appName() + " 设置",
		Width:           settingsWidth,
		Height:          settingsHeight,
		MinWidth:        settingsWidth,
		MinHeight:       420,
		DisableMaximize: true,
		Content:         ui.View(a.settingsView),
	})
	a.settingsWin.OnClosed(func() {
		if st.loginCancel != nil {
			st.loginCancel()
		}
		if st.orCancel != nil {
			st.orCancel()
		}
		if st.draftCancel != nil {
			st.draftCancel()
		}
		if st.tryCancel != nil {
			st.tryCancel()
		}
		a.settingsWin, a.settings = nil, nil
		if a.panelBeforeSettings {
			a.panelBeforeSettings = false
			a.show()
		}
	})
	a.settingsWin.Focus()
}

func (a *app) settingsView() {
	if a.settings == nil {
		a.settings = newSettingsState(a)
	}
	st := a.settings
	st.post = ui.Current().Post
	st.openURL = ui.Current().OpenURL
	applyTheme(a.config().Theme)
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if a.settingsWin != nil {
			a.settingsWin.Close()
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(sidebar).Children(func() {
			ui.Row().Style(sideBrand).Children(func() {
				ui.Image(mascot()).Style(s.Width(26), s.Height(26))
				ui.Text(appName()).Style(s.FontSize(16), s.FontWeight(s.Bold))
			})
			for i, label := range tabLabels() {
				ui.Button(label).Style(s.Dynamic(func() s.Attr {
					if st.tab.Get() == i {
						return sideItemOn
					}
					return sideItem
				})).OnClick(func() { st.tab.Set(i) })
			}
			ui.Spacer()
			ui.Text("v"+version+" · "+platformName()).Style(caption, s.Padding(0, 10))
		})
		ui.ScrollView().Style(content).Children(func() {
			ui.Column().Style(contentInner).Children(func() {
				ui.Show(func() bool { return st.tab.Get() == tabGeneral }, func() { a.generalTab(st) })
				ui.Show(func() bool { return st.tab.Get() == tabProviders }, func() { a.providersTab(st) })
				ui.Show(func() bool { return st.tab.Get() == tabTemplates }, func() { a.templatesTab(st) })
				ui.Show(func() bool { return st.tab.Get() == tabAppearance }, func() { a.appearanceTab(st) })
				ui.Show(func() bool { return st.tab.Get() == tabAbout }, func() { a.aboutTab(st) })
			})
		})
	})
}

func platformName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	}
	return "Linux"
}

// labeled shows a field's label above it.
func labeled(label string, field func()) {
	ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
		ui.Text(label).Style(caption)
		field()
	})
}

// settingRowView is a row of a group: a label and a caption, then controls.
func settingRowView(label, note string, controls func()) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Column().Style(rowLabel).Children(func() {
			ui.Text(label)
			if note != "" {
				ui.Text(note).Style(caption)
			}
		})
		controls()
	})
}

func (a *app) generalTab(st *settingsState) {
	ui.Text("通用").Style(pageTitle)
	ui.Text("全局快捷键").Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView("唤出翻译面板", "有选中文字时自动填入并翻译", func() {
			ui.ShortcutRecorder(st.panelKeys).Label("唤出翻译面板")
		})
		settingRowView("截图识别并翻译", "框选屏幕区域，识别文字后在面板里翻译", func() {
			ui.ShortcutRecorder(st.ocrKeys).Label("截图识别并翻译")
		})
		ui.Text(st.status).Style(caption)
	})
	ui.Watch(func() string { return st.panelKeys.Get().Accelerator() }, func(k, prev string) { a.setShortcuts(st) })
	ui.Watch(func() string { return st.ocrKeys.Get().Accelerator() }, func(k, prev string) { a.setShortcuts(st) })

	ui.Text("划词").Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		mouse := runtime.GOOS == "darwin"
		note := "开启后在光标旁显示书猫小图标，点击后打开中央面板（默认关闭）"
		if !mouse {
			note = "目前仅支持 macOS"
		}
		settingRowView("选中文字时显示悬浮小图标", note, func() {
			ui.Switch(st.trigger, "").Label("选中文字时显示悬浮小图标").Disabled(!mouse)
		})
		settingRowView("读不到选区时用复制读取", "部分应用不提供选区，会短暂借用剪贴板，之后自动恢复", func() {
			ui.Switch(st.clip, "").Label("读不到选区时用复制读取")
		})
	})
	ui.Watch(st.trigger.Get, func(v, _ bool) {
		if v != a.config().SelectionTrigger {
			_ = a.kernel.SetSelectionBehavior(v, a.config().ClipboardFallback)
		}
	})
	ui.Watch(st.clip.Get, func(v, _ bool) {
		if v != a.config().ClipboardFallback {
			_ = a.kernel.SetSelectionBehavior(a.config().SelectionTrigger, v)
		}
	})

	ui.Text("应用黑名单").Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		ui.Text("在这些应用里按快捷键不读取选区，也不显示划词图标。填写应用名或 Bundle ID。").Style(caption)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Width(s.Fill)).Children(func() {
			ui.For(st.blocklist, func(b string) string { return b }, func(b string) {
				ui.Row().Style(tag).Children(func() {
					ui.Text(b).Style(s.FontSize(12))
					ui.Button("×").Label("移除 " + b).Style(linkButton).OnClick(func() { a.unblock(st, b) })
				})
			})
		})
		ui.Row().Style(settingRow).Children(func() {
			ui.TextInput(st.blockEntry).Placeholder("例如 Terminal 或 com.apple.Terminal").OnSubmit(func() { a.block(st) }).
				Label("添加应用").Style(s.Grow(1))
			ui.Button("+ 添加应用").Style(smallButton).OnClick(func() { a.block(st) })
		})
	})

	ui.Text("截图识别").Style(sectionTitle)
	ocrFlowNames := func() []string {
		var ns []string
		for _, f := range imageFlows(st.flows.Get()) {
			ns = append(ns, f.Name)
		}
		return ns
	}
	ui.Column().Style(group).Children(func() {
		mac := runtime.GOOS == "darwin"
		note := "AI 识图使用「服务商与模型」里为截图识别指定的模型"
		if !mac {
			note = "本平台使用 AI 识图，需要支持图片输入的模型"
		}
		settingRowView("识别引擎", note, func() {
			ui.Segmented(st.ocrEngine, "系统识别（本机）", "AI 识图").Label("识别引擎").Disabled(!mac)
		})
		settingRowView("默认截图流水线", "按下截图快捷键后自动运行的图像处理流程", func() {
			ui.Select(st.ocrFlowName, ocrFlowNames).Label("默认截图流水线")
		})
	})
	ui.Watch(st.ocrEngine.Get, func(v, _ int) {
		e := ocrSystem
		if v == 1 {
			e = ocrAI
		}
		if e != a.config().OCREngine {
			_ = a.kernel.SetOCREngine(e)
		}
	})
	ui.Watch(st.ocrFlowName.Get, func(name, _ string) {
		if name == "" {
			return
		}
		for _, f := range imageFlows(st.flows.Peek()) {
			if f.Name == name {
				if f.ID == st.ocrFlowID.Peek() {
					return
				}
				st.ocrFlowID.Set(f.ID)
				_ = a.kernel.SetOCRFlow(f.ID)
				return
			}
		}
	})

	ui.Text("高阶模块（默认关闭）").Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		ui.Text("仅限本人在原生面板与设置页中主动编排使用，外部 CLI / Agent 与 AI 自动编排永远不可调用。").Style(caption)
		settingRowView("允许外部 HTTP 模块", "在流水线中调用 Webhook 或本地 HTTP API", func() {
			ui.Switch(st.allowExternal, "").Label("允许外部 HTTP 模块")
		})
		settingRowView("允许本机命令模块", "在流水线中直接执行本机 CLI 程序（stdin 进、stdout 出，不经 shell）", func() {
			ui.Switch(st.allowSystem, "").Label("允许本机命令模块")
		})
	})
	ui.Watch(st.allowExternal.Get, func(v, _ bool) {
		if v != a.config().AllowExternalBlocks {
			_ = a.kernel.SetElevatedBlocks(v, a.config().AllowSystemBlocks)
		}
	})
	ui.Watch(st.allowSystem.Get, func(v, _ bool) {
		if v != a.config().AllowSystemBlocks {
			_ = a.kernel.SetElevatedBlocks(a.config().AllowExternalBlocks, v)
		}
	})

	ui.Text("外部 CLI / Agent 集成（默认关闭）").Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		ui.Text("通过仅限当前用户的 Unix Socket（myaoi.sock · 0600 权限）对外开放安全工作面，绝不暴露密钥、历史或高阶命令模块。").Style(caption)
		settingRowView("允许本机 CLI / Agent 调用", "开启后可使用 myaoi cli 或 myaoi mcp 连接运行中的喵译", func() {
			ui.Switch(st.extEnabled, "").Label("允许本机 CLI / Agent 调用")
		})
		ui.Show(st.extEnabled, func() {
			ui.Text("授权可用于外部调用的服务商（默认不勾选 WorkBuddy 以防风控）").Style(caption)
			ui.For(st.providers, func(ps core.ProviderStatus) string { return ps.Provider.ID }, func(ps core.ProviderStatus) {
				pid := ps.Provider.ID
				note := ps.Provider.Model
				if ps.Provider.Kind == kindWorkbuddy {
					note = "WorkBuddy 默认不勾选，避免触发风控"
				}
				settingRowView(ps.Provider.Name, note, func() {
					ui.Button(func() string {
						if slices.Contains(st.extProviders.Get(), pid) {
							return "已授权 ✓"
						}
						return "未授权"
					}).Label("外部授权 " + ps.Provider.Name).Style(s.Dynamic(func() s.Attr {
						if slices.Contains(st.extProviders.Get(), pid) {
							return chipOn
						}
						return smallButton
					})).OnClick(func() { a.toggleExternalProvider(pid) })
				})
			})
		})
	})
	ui.Watch(st.extEnabled.Get, func(v, _ bool) {
		cfg := a.config()
		if v == cfg.ExternalAPIEnabled {
			return
		}
		allowed := append([]string(nil), cfg.ExternalProviders...)
		if v && len(allowed) == 0 {
			for _, p := range cfg.Providers {
				if p.Kind != kindWorkbuddy {
					allowed = append(allowed, p.ID)
				}
			}
		}
		_ = a.kernel.SetExternalAPI(v, allowed)
	})

	ui.Text("系统行为").Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView("登录时自动启动", "", func() { ui.Switch(st.login, "").Label("登录时自动启动") })
		settingRowView("常驻菜单栏", "不显示程序坞图标，从菜单栏或快捷键打开", func() { ui.Text("已开启").Style(caption) })
		settingRowView("首次引导", "重新查看权限、模型和快捷键说明", func() {
			ui.Button("打开引导").Style(smallButton).OnClick(a.showOnboarding)
		})
	})
	ui.Watch(st.login.Get, func(v, prev bool) {
		if v == a.openAtLogin() {
			return
		}
		if err := a.setLogin(v); err != nil {
			st.status.Set("登录时启动设置失败：" + err.Error())
			st.login.Set(!v)
		}
	})
}

// setShortcuts registers the shortcuts recorded, saying which fail.
func (a *app) setShortcuts(st *settingsState) {
	pk, ok := st.panelKeys.Peek().Accelerator(), st.ocrKeys.Peek().Accelerator()
	if sameKeys(pk, a.config().PanelShortcut) && sameKeys(ok, a.config().OCRShortcut) {
		return
	}
	if pk != "" && pk == ok {
		st.status.Set("两个快捷键不能相同")
		return
	}
	_ = a.kernel.SetShortcuts(pk, ok)
	if errs := a.registerKeys(); len(errs) > 0 {
		st.status.Set("快捷键注册失败，可能已被其他应用占用：" + strings.Join(errs, "；"))
		_ = a.kernel.SetShortcuts(a.panelKeys, a.ocrKeys)
		return
	}
	st.status.Set("快捷键已更新")
}

// sameKeys reports whether two accelerators are the same shortcut.
func sameKeys(x, y string) bool {
	kx, err1 := ui.ParseKeyShortcut(x)
	ky, err2 := ui.ParseKeyShortcut(y)
	return err1 == nil && err2 == nil && kx == ky
}

func (a *app) block(st *settingsState) {
	b := strings.TrimSpace(st.blockEntry.Peek())
	if b == "" || slices.ContainsFunc(a.config().Blocklist, func(x string) bool { return strings.EqualFold(x, b) }) {
		st.blockEntry.Set("")
		return
	}
	apps := append([]string(nil), a.config().Blocklist...)
	apps = append(apps, b)
	_ = a.kernel.SetBlocklist(apps)
	st.blockEntry.Set("")
}

func (a *app) unblock(st *settingsState, b string) {
	apps := slices.DeleteFunc(append([]string(nil), a.config().Blocklist...), func(x string) bool { return x == b })
	_ = a.kernel.SetBlocklist(apps)
}

func (a *app) toggleExternalProvider(id string) {
	cfg := a.config()
	allowed := append([]string(nil), cfg.ExternalProviders...)
	if slices.Contains(allowed, id) {
		allowed = slices.DeleteFunc(allowed, func(x string) bool { return x == id })
	} else {
		allowed = append(allowed, id)
	}
	_ = a.kernel.SetExternalAPI(cfg.ExternalAPIEnabled, allowed)
}

func (a *app) appearanceTab(st *settingsState) {
	ui.Text("外观").Style(pageTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView("主题模式", "", func() { ui.Segmented(st.theme, themeLabels...).Label("主题模式") })
		settingRowView("结果字号", "面板里译文和改写结果的字号", func() { ui.Segmented(st.fontSz, fontSizeLabels...).Label("结果字号") })
	})
	ui.Watch(st.theme.Get, func(v, _ int) {
		if v != a.config().Theme {
			_ = a.kernel.SetAppearance(v, a.config().FontSize)
			applyTheme(v)
		}
	})
	ui.Watch(st.fontSz.Get, func(v, _ int) {
		if v != a.config().FontSize {
			_ = a.kernel.SetAppearance(a.config().Theme, v)
		}
	})
	ui.Text("快捷键参考").Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		for _, r := range [][2]string{
			{"唤出面板", keysText(a.config().PanelShortcut)}, {"截图识别", keysText(a.config().OCRShortcut)},
			{"切换模式", "Tab · " + ui.ShortcutText(ui.Cmd, ui.Key1) + "–4"}, {"执行", "↵"}, {"换行", "⇧↵"},
			{"复制结果", ui.ShortcutText(ui.Cmd, ui.KeyC)}, {"替换原文", ui.ShortcutText(ui.Cmd, ui.KeyEnter)},
			{"重新生成", ui.ShortcutText(ui.Cmd, ui.KeyR)}, {"运行第 n 条流水线", ui.ShortcutText(ui.Alt, ui.Key1) + "–9"},
			{"切换并联分支", "← / → · " + ui.ShortcutText(ui.Alt, ui.KeyLeft) + " / " + ui.ShortcutText(ui.Alt, ui.KeyRight)}, {"关闭", "Esc"},
		} {
			settingRowView(r[0], "", func() { ui.Text(r[1]).Style(badge) })
		}
	})
}

func (a *app) aboutTab(st *settingsState) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(20, 0)).Children(func() {
		ui.Box().Style(s.Width(160), s.Height(160), s.Radius(36), s.Background(paleSky), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Image(mascot()).Style(s.Width(116), s.Height(116))
		})
		ui.Text(appName()).Style(s.FontSize(24), s.FontWeight(s.Bold))
		ui.Text("Myaoi · Myaoi by Miffan").Style(caption, s.FontSize(13))
		ui.Text("版本 " + version).Style(caption)
		ui.Text("在任何地方，用一个快捷键，对文字做 AI 翻译、重排和识别。").Style(s.FontSize(13), s.Margin(8, 0, 0, 0))
		ui.Text("API Key 保存在系统钥匙串中；选区和截图只发送给你配置的 AI 服务商。").Style(caption)
	})
}

// openAtLogin reads whether the app opens at login, false in tests.
func (a *app) openAtLogin() bool {
	if a.loginState != nil {
		return a.loginState()
	}
	return false
}

// --- Providers ---

// sync refreshes the settings window's shared state from a core snapshot.
// It deliberately leaves the provider and template form fields alone while
// they are open: those are unsaved drafts owned by the user, not mirror state.
func (st *settingsState) sync(a *app, snap core.Snapshot) {
	cfg := snap.Config
	ks := func(accel string) ui.KeyShortcut { k, _ := ui.ParseKeyShortcut(accel); return k }
	st.panelKeys.Set(ks(cfg.PanelShortcut))
	st.ocrKeys.Set(ks(cfg.OCRShortcut))
	st.trigger.Set(cfg.SelectionTrigger)
	st.clip.Set(cfg.ClipboardFallback)
	st.blocklist.Set(append([]string(nil), cfg.Blocklist...))
	st.ocrEngine.Set(map[bool]int{true: 1, false: 0}[cfg.OCREngine == ocrAI])
	st.theme.Set(cfg.Theme)
	st.fontSz.Set(cfg.FontSize)
	st.providers.Set(append([]core.ProviderStatus(nil), snap.Providers...))
	name := func(id string) string {
		for _, p := range snap.Providers {
			if p.Provider.ID == id {
				return p.Provider.Name
			}
		}
		return ""
	}
	st.sceneText.Set(name(cfg.TextProvider))
	st.sceneOCR.Set(name(cfg.OCRProvider))
	st.sceneTpl.Set(name(cfg.TemplateProvider))
	if st.custom != nil {
		st.custom.Set(append([]template(nil), cfg.Templates...))
	}
	if st.flows != nil {
		st.flows.Set(append([]core.Flow(nil), snap.Flows...))
	}
	if st.blocks != nil {
		st.blocks.Set(append([]core.BlockSpec(nil), snap.Blocks...))
	}
	if st.ocrFlowID != nil {
		st.ocrFlowID.Set(cfg.OCRFlowID)
	}
	if st.ocrFlowName != nil {
		if n := flowNameByID(snap.Flows, cfg.OCRFlowID); n != "" {
			st.ocrFlowName.Set(n)
		}
	}
	if st.allowExternal != nil {
		st.allowExternal.Set(cfg.AllowExternalBlocks)
	}
	if st.allowSystem != nil {
		st.allowSystem.Set(cfg.AllowSystemBlocks)
	}
	if st.extEnabled != nil {
		st.extEnabled.Set(cfg.ExternalAPIEnabled)
	}
	if st.extProviders != nil {
		st.extProviders.Set(append([]string(nil), cfg.ExternalProviders...))
	}

	if id := st.editing.Peek(); id != "" {
		if ps, ok := providerStatusOf(snap, id); ok {
			st.pHasKey.Set(ps.HasKey)
			st.wbAccount.Set(ps.AccountName)
		} else {
			// The editor's subject is gone. Close the editor shell, while
			// drafts for providers that still exist remain untouched.
			st.editing.Set("")
		}
	}
}

func providerStatusOf(snap core.Snapshot, id string) (core.ProviderStatus, bool) {
	for _, p := range snap.Providers {
		if p.Provider.ID == id {
			return p, true
		}
	}
	return core.ProviderStatus{}, false
}

func (a *app) providersTab(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Text("服务商与模型").Style(pageTitle, s.Grow(1))
		ui.Button("+ 添加服务商").Style(smallButton).OnClick(func() { a.addProvider(st) })
	})
	ui.Text("默认场景分配").Style(sectionTitle)
	names := func() []string {
		var ns []string
		for _, p := range st.providers.Get() {
			ns = append(ns, p.Provider.Name)
		}
		return ns
	}
	ui.Column().Style(group).Children(func() {
		settingRowView("文本翻译 & 改写", "", func() { ui.Select(st.sceneText, names).Label("文本翻译 & 改写") })
		settingRowView("截图 OCR 识别", "使用 AI 识图时，需要支持图片输入的模型", func() { ui.Select(st.sceneOCR, names).Label("截图 OCR 识别") })
		settingRowView("AI 辅助编排流水线与模板", "", func() { ui.Select(st.sceneTpl, names).Label("AI 辅助编排流水线与模板") })
	})
	watchScene := func(sig *ui.Signal[string], which string) {
		ui.Watch(sig.Get, func(name, prev string) {
			if prev == "" || name == prev {
				return
			}
			a.setSceneProvider(which, name)
		})
	}
	watchScene(st.sceneText, "text")
	watchScene(st.sceneOCR, "ocr")
	watchScene(st.sceneTpl, "template")

	ui.Text("已配置服务商").Style(sectionTitle)
	ui.For(st.providers, func(ps core.ProviderStatus) string { return ps.Provider.ID }, func(ps core.ProviderStatus) {
		p := ps.Provider
		ui.Column().Style(s.Dynamic(func() s.Attr {
			if st.editing.Get() == p.ID {
				return cardOn
			}
			return cardStyle
		})).Children(func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Column().Style(rowLabel).Children(func() {
					ui.Text(p.Name).Style(s.FontWeight(s.Bold))
					ui.Text(kindName(p.Kind)+" · "+p.BaseURL).Style(caption, s.SingleLine(true))
				})
				ui.Text(ps.BadgeText).Style(badge)
				ui.Button("配置").Style(smallButton).OnClick(func() { st.editProvider(a, p.ID) })
			})
			ui.Text(func() string {
				if p.Model == "" {
					return "模型：未选择"
				}
				return "模型：" + p.Model
			}).Style(caption)
		})
	})
	ui.Show(func() bool { return st.editing.Get() != "" }, func() { a.providerEditor(st) })
}

// setSceneProvider assigns one scene by provider display name, preserving
// the other two scene assignments.
func (a *app) setSceneProvider(which, name string) {
	snap := a.kernel.Snapshot()
	id := ""
	for _, p := range snap.Providers {
		if p.Provider.Name == name {
			id = p.Provider.ID
			break
		}
	}
	if id == "" {
		return
	}
	cfg := snap.Config
	text, ocr, tpl := cfg.TextProvider, cfg.OCRProvider, cfg.TemplateProvider
	switch which {
	case "text":
		text = id
	case "ocr":
		ocr = id
	case "template":
		tpl = id
	}
	_ = a.kernel.SetSceneProviders(text, ocr, tpl)
}

func (st *settingsState) editProvider(a *app, id string) {
	snap := a.kernel.Snapshot()
	ps, ok := providerStatusOf(snap, id)
	if !ok {
		return
	}
	p := ps.Provider
	st.editing.Set(id)
	st.pKind.Set(kindName(p.Kind))
	st.pName.Set(p.Name)
	st.pBase.Set(p.BaseURL)
	st.pModel.Set(p.Model)
	st.pKey.Set("")
	st.pHasKey.Set(ps.HasKey)
	st.modelList.Set(nil)
	st.pStatus.Set("")
	st.wbAccount.Set(ps.AccountName)
	st.loggingIn.Set(false)
}

func (a *app) addProvider(st *settingsState) {
	p, err := a.kernel.AddDefaultProvider()
	if err != nil {
		st.pStatus.Set(err.Error())
		return
	}
	st.editProvider(a, p.ID)
}

// uniqueName returns name, numbered if another provider than id has it.
func (a *app) uniqueName(name, id string) string {
	cfg := a.config()
	taken := func(n string) bool {
		return slices.ContainsFunc(cfg.Providers, func(p provider) bool { return p.ID != id && p.Name == n })
	}
	out := name
	for n := 2; taken(out); n++ {
		out = name + " " + strconv.Itoa(n)
	}
	return out
}

func kindOf(name string) string {
	for _, k := range providerKinds {
		if k.Name == name {
			return k.Kind
		}
	}
	return kindCustom
}

// orConnectEditor is the OpenRouter row of the provider editor: one click
// connects the account, filling and keeping the key the flow yields.
func (a *app) orConnectEditor(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Column().Style(rowLabel).Children(func() {
			ui.Text("OpenRouter 账号").Style(s.FontWeight(s.Bold))
			ui.Text("在浏览器里授权后自动填入密钥").Style(caption)
		})
		ui.Show(st.orConnecting, func() {
			ui.Text("请在浏览器中完成授权…").Style(statusText)
			ui.Button("取消").Style(smallButton).OnClick(func() {
				if st.orCancel != nil {
					st.orCancel()
				}
			})
		}, func() {
			ui.Button("一键连接 OpenRouter").OnClick(func() { a.settingsORSignIn(st) })
		})
	})
}

func (a *app) settingsORSignIn(st *settingsState) {
	if st.orConnecting.Peek() {
		return
	}
	st.orConnecting.Set(true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	st.orCancel = cancel
	post, openURL := st.post, st.openURL
	providerID := st.editing.Peek()
	go func() {
		defer cancel()
		_, err := a.kernel.ConnectOpenRouter(ctx, providerID, func(u string) { post(func() { openURL(u) }) })
		post(func() {
			st.orConnecting.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					st.pStatus.Set("连接失败：" + err.Error())
				}
				return
			}
			st.pHasKey.Set(true)
			st.pStatus.Set("已连接 OpenRouter")
		})
	}()
}

// wbSignInEditor is the WorkBuddy sign-in of the provider editor.
func (a *app) wbSignInEditor(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Column().Style(rowLabel).Children(func() {
			ui.Text("WorkBuddy 账号").Style(s.FontWeight(s.Bold))
			ui.Text(func() string {
				if st.wbAccount.Get() != "" {
					return "已登录 · " + st.wbAccount.Get()
				}
				if st.pHasKey.Get() {
					return "未登录，正在使用 API Key"
				}
				return "登录后使用账号内的模型；也可以只填 API Key"
			}).Style(caption)
		})
		ui.Show(func() bool { return st.wbAccount.Get() != "" }, func() {
			ui.Button("退出登录").Style(smallButton).OnClick(func() {
				_ = a.kernel.SignOutWorkBuddy(st.editing.Peek())
				st.wbAccount.Set("")
			})
		}, func() {
			ui.Show(st.loggingIn, func() {
				ui.Text("等待浏览器登录…").Style(statusText)
				ui.Button("取消").Style(smallButton).OnClick(func() {
					if st.loginCancel != nil {
						st.loginCancel()
					}
				})
			}, func() {
				ui.PrimaryButton("登录").Style(smallButton).OnClick(func() { a.settingsSignIn(st) })
			})
		})
	})
}

// settingsSignIn runs the browser sign-in for the provider being edited.
func (a *app) settingsSignIn(st *settingsState) {
	if st.loggingIn.Peek() {
		return
	}
	st.loggingIn.Set(true)
	st.pStatus.Set("")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	st.loginCancel = cancel
	post := st.post
	// Form fields are UI signals; read them before the worker starts.
	p, _, formErr := a.formProvider(st)
	go func() {
		defer cancel()
		var account string
		var err error
		if formErr == nil {
			account, err = a.kernel.SignInWorkBuddy(ctx, p, func(u string) { post(func() { st.openURL(u) }) })
		} else {
			err = formErr
		}
		post(func() {
			st.loggingIn.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					st.pStatus.Set("登录失败：" + err.Error())
				}
				return
			}
			st.wbAccount.Set(account)
			st.pStatus.Set("登录成功")
			a.fetchModels(post, st.pModel, st.modelList, st.fetchingModels, st.pStatus, p, true)
		})
	}()
}

func (a *app) providerEditor(st *settingsState) {
	var kinds []string
	for _, k := range providerKinds {
		kinds = append(kinds, k.Name)
	}
	ui.Column().Style(group).Children(func() {
		ui.Text(func() string { return "配置 · " + st.pName.Get() }).Style(sectionTitle)
		settingRowView("类型", "", func() { ui.Select(st.pKind, kinds).Label("类型") })
		labeled("名称", func() { ui.TextInput(st.pName).Placeholder("名称").Label("名称").Style(fieldStyle) })
		labeled("接口地址", func() {
			ui.TextInput(st.pBase).Placeholder("https://api.openai.com/v1").Label("接口地址").Style(fieldStyle)
		})
		ui.Show(func() bool { return kindOf(st.pKind.Get()) == kindWorkbuddy }, func() { a.wbSignInEditor(st) })
		ui.Show(func() bool { return kindOf(st.pKind.Get()) == kindOpenRouter }, func() { a.orConnectEditor(st) })
		labeled("API Key", func() {
			ui.TextInput(st.pKey).Password(true).Placeholder(func() string {
				if kindOf(st.pKind.Get()) == kindWorkbuddy {
					return "可选，代替登录；在 workbuddy.cn/profile/keys 创建"
				}
				if st.pHasKey.Get() {
					return "已保存在系统钥匙串中，留空则不修改"
				}
				return "API Key"
			}).Label("API Key").Style(fieldStyle)
		})
		ui.Dynamic(func() {
			if u := providerKeyURL(kindOf(st.pKind.Get())); u != "" {
				ui.Link("申请或查看 API Key →", u).Style(s.FontSize(12)).Label("申请 API Key")
			}
		})
		ui.Text("模型").Style(caption)
		ui.Row().Style(settingRow).Children(func() {
			ui.TextInput(st.pModel).Placeholder("模型 ID").Label("模型").Style(s.Grow(1))
			ui.Button("获取模型列表").Style(smallButton).Disabled(st.fetchingModels.Get).OnClick(func() { a.fetchProviderModels(st) })
		})
		ui.Show(func() bool { return len(st.modelList.Get()) > 0 }, func() {
			ui.Select(st.pModel, modelIDs(st.modelList)).Label("选择模型").Style(s.Width(s.Fill))
		})
		ui.Row().Style(settingRow).Children(func() {
			ui.Text(st.pStatus).Style(statusText, s.Grow(1))
			ui.Button("删除").Style(smallButton).Disabled(func() bool { return len(st.providers.Get()) <= 1 }).OnClick(func() { a.deleteProvider(st) })
			ui.Button("测试连接").Style(smallButton).OnClick(func() { a.testProvider(st) })
			ui.PrimaryButton("保存").Style(smallButton).OnClick(func() { a.saveProvider(st) })
		})
	})
	ui.Watch(st.pKind.Get, func(k, prev string) {
		if prev == "" || k == prev {
			return
		}
		if b := strings.TrimSpace(st.pBase.Peek()); b == "" || b == kindBaseURL(kindOf(prev)) {
			st.pBase.Set(kindBaseURL(kindOf(k)))
		}
		if n := st.pName.Peek(); n == "" || strings.HasPrefix(n, prev) {
			st.pName.Set(a.uniqueName(k, st.editing.Peek()))
		}
	})
}

// formProvider returns the provider the editor shows and the unsaved key typed in it.
func (a *app) formProvider(st *settingsState) (provider, string, error) {
	p := provider{ID: st.editing.Peek(), Kind: kindOf(st.pKind.Peek()), Name: strings.TrimSpace(st.pName.Peek()),
		BaseURL: strings.TrimSpace(st.pBase.Peek()), Model: strings.TrimSpace(st.pModel.Peek())}
	if p.Name == "" {
		p.Name = kindName(p.Kind)
	}
	p.Name = a.uniqueName(p.Name, p.ID)
	if err := validateBaseURL(p.BaseURL); err != nil {
		return p, "", err
	}
	return p, strings.TrimSpace(st.pKey.Peek()), nil
}

func (a *app) saveProvider(st *settingsState) {
	p, key, err := a.formProvider(st)
	if err != nil {
		st.pStatus.Set(err.Error())
		return
	}
	p, err = a.kernel.SaveProvider(p, key)
	if err != nil {
		st.pStatus.Set("保存失败：" + err.Error())
		return
	}
	st.pKey.Set("")
	st.pHasKey.Set(st.pHasKey.Peek() || key != "")
	st.pName.Set(p.Name)
	st.pStatus.Set("已保存")
}

func (a *app) deleteProvider(st *settingsState) {
	if err := a.kernel.DeleteProvider(st.editing.Peek()); err != nil {
		st.pStatus.Set(err.Error())
		return
	}
	st.editing.Set("")
}

// fetchProviderModels lists the models of the provider the editor shows.
func (a *app) fetchProviderModels(st *settingsState) {
	p, key, err := a.formProvider(st)
	if err != nil {
		st.pStatus.Set(err.Error())
		return
	}
	a.fetchModels(st.post, st.pModel, st.modelList, st.fetchingModels, st.pStatus, p, false, key)
}

func (a *app) testProvider(st *settingsState) {
	p, key, err := a.formProvider(st)
	if err == nil && p.Model == "" {
		err = errNoModel
	}
	if err != nil {
		st.pStatus.Set(err.Error())
		return
	}
	st.pStatus.Set("正在测试连接…")
	post := st.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		start := time.Now()
		result, err := a.kernel.TestProvider(ctx, p, key)
		post(func() {
			if err != nil {
				st.pStatus.Set("连接失败：" + err.Error())
				return
			}
			st.pStatus.Set("连接成功 · " + strconv.FormatFloat(time.Since(start).Seconds(), 'f', 1, 64) + "s · 回复：" + firstLine(result.Text))
		})
	}()
}
