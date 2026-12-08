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
	tabAdvanced
	tabAbout
)

func tabLabels() []string {
	return []string{"通用", "服务商与模型", "流水线与模板", "外观", "高级", "关于" + appName()}
}

var (
	sidebar         = s.Of(s.Width(190), s.NoShrink(true), s.Height(s.Fill), s.Padding(16, 10), s.Gap(4), s.Background(s.Palette.Surface))
	sideBrand       = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(4, 8, 14, 8))
	sideItem        = s.Of(s.Width(s.Fill), s.Justify(s.Start), s.Padding(7, 10), s.Radius(8), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover)))
	sideItemOn      = s.Of(sideItem, s.Background(s.Palette.Accent.Alpha(0.16)), s.TextColor(s.Palette.Accent), s.Hover(s.Background(s.Palette.Accent.Alpha(0.2))))
	content         = s.Of(s.Grow(1), s.Height(s.Fill), s.Width(0))
	contentInner    = s.Of(s.Padding(22, 26), s.Gap(14), s.Width(s.Fill))
	pageTitle       = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	sectionTitle    = s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.Margin(6, 0, 0, 0))
	sectionHeadRow  = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Margin(6, 0, 0, 0), s.Width(s.Fill))
	sectionHeadText = s.Of(s.FontSize(13), s.FontWeight(s.Bold))
	dangerHeadText  = s.Of(sectionHeadText, s.TextColor(s.Palette.Danger))
	group           = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Radius(10), s.Background(s.Palette.Surface), s.Gap(10))
	cautionGroup    = s.Of(group, s.Background(s.Palette.Warning.Alpha(0.07)), s.BorderColor(s.Palette.Warning.Alpha(0.32)), s.BorderWidth(1))
	dangerZone      = s.Of(s.Width(s.Fill), s.Padding(14, 16), s.Radius(10), s.Background(s.Palette.Danger.Alpha(0.06)), s.BorderColor(s.Palette.Danger.Alpha(0.36)), s.BorderWidth(1), s.Gap(12))
	dangerDivider   = s.Of(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Danger.Alpha(0.20)))
	badgeWarning    = s.Of(badge, s.Background(s.Palette.Warning.Alpha(0.16)), s.TextColor(s.Palette.Warning))
	badgeDanger     = s.Of(badge, s.Background(s.Palette.Danger.Alpha(0.16)), s.TextColor(s.Palette.Danger))
	settingRow      = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Width(s.Fill))
	rowLabel        = s.Of(s.Grow(1), s.Gap(2))
	caption         = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	fieldStyle      = s.Width(s.Fill)
	tag             = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.Padding(2, 4, 2, 10), s.Radius(999), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(1))
	smallButton     = s.Of(s.FontSize(12))
	primaryBtnStyle = s.Of(smallButton, s.Background(s.Palette.Accent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.AccentText), s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)))
	dangerBtnText   = s.Of(smallButton, s.TextColor(s.Palette.Danger), s.BorderColor(s.Palette.Danger.Alpha(0.4)), s.Hover(s.Background(s.Palette.Danger.Alpha(0.08))))
	dangerBtnSolid  = s.Of(smallButton, s.Background(s.Palette.Danger), s.BorderColor(s.Transparent), s.TextColor(s.RGB(255, 255, 255)))
	statusText      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	cardStyle       = s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Radius(10), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Gap(6))
	cardOn          = s.Of(cardStyle, s.BorderColor(s.Palette.Accent), s.BorderWidth(2))
)

// settingsState is the state of the settings window, made as it opens.
type settingsState struct {
	tab         *ui.Signal[int]
	status      *ui.Signal[string]
	loginStatus *ui.Signal[string]

	panelKeys, ocrKeys       *ui.Signal[ui.KeyShortcut]
	trigger, clip, login     *ui.Signal[bool]
	blockEntry               *ui.Signal[string]
	blocklist                *ui.Signal[[]string]
	ocrEngine, theme, fontSz *ui.Signal[int]

	providers                              *ui.Signal[[]core.ProviderStatus]
	editing                                *ui.Signal[string]
	editingNew                             *ui.Signal[bool]
	pKind                                  *ui.Signal[string]
	pName, pBase, pModel, pKey             *ui.Signal[string]
	origKind, origName, origBase, origMod  *ui.Signal[string]
	pHasKey                                *ui.Signal[bool]
	modelList                              *ui.Signal[[]modelOption]
	providerModels                         *ui.Signal[map[string][]modelOption]
	pStatus                                *ui.Signal[string]
	providersNotice                        *ui.Signal[string]
	confirmDelete                          *ui.Signal[bool]
	testingProvider                        *ui.Signal[bool]
	pendingSwitchID                        *ui.Signal[string]
	wbAccount                              *ui.Signal[string]
	loggingIn                              *ui.Signal[bool]
	fetchingModels                         *ui.Signal[bool]
	orConnecting                           *ui.Signal[bool]
	loginCancel                            context.CancelFunc
	orCancel                               context.CancelFunc
	sceneText, sceneOCR, sceneTpl          *ui.Signal[string]
	sceneTextModel, sceneOCRModel          *ui.Signal[string]
	sceneTplModel                          *ui.Signal[string]
	sceneFetching                          *ui.Signal[string]
	sceneStatus                            *ui.Signal[string]
	pLoadingEditor                         bool
	syncingScenes                          bool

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
		tab: ui.NewSignal(tabGeneral), status: ui.NewSignal(""), loginStatus: ui.NewSignal(""),
		panelKeys: ui.NewSignal(ks(cfg.PanelShortcut)), ocrKeys: ui.NewSignal(ks(cfg.OCRShortcut)),
		trigger: ui.NewSignal(cfg.SelectionTrigger), clip: ui.NewSignal(cfg.ClipboardFallback), login: ui.NewSignal(a.openAtLogin()),
		blockEntry: ui.NewSignal(""), blocklist: ui.NewSignalFunc(cfg.Blocklist, slices.Equal),
		ocrEngine: ui.NewSignal(map[bool]int{true: 1, false: 0}[cfg.OCREngine == ocrAI]),
		theme:     ui.NewSignal(cfg.Theme), fontSz: ui.NewSignal(cfg.FontSize),

		providers:       ui.NewSignalFunc(snap.Providers, func(x, y []core.ProviderStatus) bool { return slices.Equal(x, y) }),
		editing:         ui.NewSignal(""),
		editingNew:      ui.NewSignal(false),
		pKind:           ui.NewSignal(""),
		pName:           ui.NewSignal(""),
		pBase:           ui.NewSignal(""),
		pModel:          ui.NewSignal(""),
		pKey:            ui.NewSignal(""),
		origKind:        ui.NewSignal(""),
		origName:        ui.NewSignal(""),
		origBase:        ui.NewSignal(""),
		origMod:         ui.NewSignal(""),
		pHasKey:         ui.NewSignal(false),
		modelList:       ui.NewSignalFunc[[]modelOption](nil, slices.Equal),
		providerModels:  ui.NewSignalFunc(map[string][]modelOption{}, nil),
		pStatus:         ui.NewSignal(""),
		providersNotice: ui.NewSignal(""),
		confirmDelete:   ui.NewSignal(false),
		testingProvider: ui.NewSignal(false),
		pendingSwitchID: ui.NewSignal(""),
		wbAccount:       ui.NewSignal(""),
		loggingIn:       ui.NewSignal(false),
		fetchingModels:  ui.NewSignal(false),
		orConnecting:    ui.NewSignal(false),
		sceneTextModel:  ui.NewSignal(cfg.TextModel),
		sceneOCRModel:   ui.NewSignal(cfg.OCRModel),
		sceneTplModel:   ui.NewSignal(cfg.TemplateModel),
		sceneFetching:   ui.NewSignal(""),
		sceneStatus:     ui.NewSignal(""),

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
				ui.Show(func() bool { return st.tab.Get() == tabAdvanced }, func() { a.advancedTab(st) })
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
		ui.Show(func() bool { return st.status.Get() != "" }, func() {
			ui.Text(st.status).Style(caption, s.TextColor(func() s.Color {
				msg := st.status.Get()
				if strings.Contains(msg, "失败") || strings.Contains(msg, "不能相同") {
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}))
		})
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

	ui.Text("系统行为").Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView("登录时自动启动", "", func() { ui.Switch(st.login, "").Label("登录时自动启动") })
		settingRowView("常驻菜单栏", "不显示程序坞图标，从菜单栏或快捷键打开", func() { ui.Text("已开启").Style(caption) })
		settingRowView("首次引导", "重新查看权限、模型和快捷键说明", func() {
			ui.Button("打开引导").Style(smallButton).OnClick(a.showOnboarding)
		})
		ui.Show(func() bool { return st.loginStatus.Get() != "" }, func() {
			ui.Text(st.loginStatus).Style(caption, s.TextColor(s.Palette.Danger))
		})
	})
	ui.Watch(st.login.Get, func(v, prev bool) {
		if v == a.openAtLogin() {
			return
		}
		st.loginStatus.Set("")
		if err := a.setLogin(v); err != nil {
			st.loginStatus.Set("登录时启动设置失败：" + err.Error())
			st.login.Set(!v)
		}
	})
}

func (a *app) advancedTab(st *settingsState) {
	ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
		ui.Text("高级").Style(pageTitle)
		ui.Text("隐私排除、本机外部接口与高风险流水线权限管理。默认遵循最小权限原则。").Style(caption)
	})

	// Tier 1: Privacy / Exclusion (low risk, neutral surface)
	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text("应用黑名单").Style(sectionHeadText)
		ui.Text("隐私保护").Style(badge)
	})
	ui.Column().Style(group).Children(func() {
		ui.Text("在这些应用里按快捷键不读取选区，也不显示划词图标。填写应用名或 Bundle ID。").Style(caption)
		ui.Show(func() bool { return len(st.blocklist.Get()) > 0 }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Width(s.Fill)).Children(func() {
				ui.For(st.blocklist, func(b string) string { return b }, func(b string) {
					ui.Row().Style(tag).Children(func() {
						ui.Text(b).Style(s.FontSize(12))
						ui.Button("×").Label("移除 " + b).Style(linkButton).OnClick(func() { a.unblock(st, b) })
					})
				})
			})
		})
		ui.Row().Style(settingRow).Children(func() {
			ui.TextInput(st.blockEntry).Placeholder("例如 Terminal 或 com.apple.Terminal").OnSubmit(func() { a.block(st) }).
				Label("添加应用").Style(s.Grow(1))
			ui.Button("+ 添加应用").Style(smallButton).OnClick(func() { a.block(st) })
		})
	})

	// Tier 2: Local External CLI / Agent Integration (medium risk, amber caution card)
	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text("外部 CLI / Agent 集成").Style(sectionHeadText)
		ui.Text("中风险 · 本机接口").Style(badgeWarning)
	})
	ui.Column().Style(cautionGroup).Children(func() {
		ui.Text("通过仅限当前用户的 Unix Socket（myaoi.sock · 0600 权限）对外开放安全工作面，绝不暴露密钥、历史或高阶命令模块。").Style(caption)
		settingRowView("允许本机 CLI / Agent 调用", "开启后可使用 myaoi cli 或 myaoi mcp 连接运行中的喵译", func() {
			ui.Switch(st.extEnabled, "").Label("允许本机 CLI / Agent 调用")
		})
		ui.Show(st.extEnabled, func() {
			ui.Divider()
			ui.Text("授权可用于外部调用的服务商（默认不勾选 WorkBuddy 以防风控）").Style(caption)
			ui.For(st.providers, func(ps core.ProviderStatus) string { return ps.Provider.ID }, func(ps core.ProviderStatus) {
				pid := ps.Provider.ID
				note := ps.Provider.Model
				if note == "" {
					note = "未选择默认模型"
				}
				if ps.Provider.Kind == kindWorkbuddy {
					note = "WorkBuddy 默认不勾选，避免触发风控"
				}
				ui.Row().Style(settingRow).Children(func() {
					ui.Column().Style(rowLabel).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text(ps.Provider.Name)
							if ps.Provider.Kind == kindWorkbuddy {
								ui.Text("风控提示").Style(badgeWarning)
							}
						})
						ui.Text(note).Style(caption)
					})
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

	// Tier 3: Danger Zone (high risk, GitHub-style light-red container)
	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text("Danger Zone · 危险区域").Style(dangerHeadText)
		ui.Text("高风险 · 谨慎开启").Style(badgeDanger)
	})
	ui.Column().Style(dangerZone).Children(func() {
		ui.Text("以下高阶模块允许流水线向外部发送数据或直接执行本机程序，默认关闭。仅限本人在原生面板与设置页中主动编排，外部 CLI / Agent 与 AI 自动编排永远不可调用。").Style(caption)

		ui.Row().Style(settingRow).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text("允许外部 HTTP 模块").Style(s.FontWeight(s.Bold))
					ui.Text("中高风险 · 数据外发").Style(badgeWarning)
					ui.Show(st.allowExternal, func() {
						ui.Text("已开启").Style(badgeDanger)
					})
				})
				ui.Text("允许流水线向外部 Webhook 或 HTTP 接口发送选区内容与处理结果，存在数据外传与外部副作用风险。").Style(caption)
			})
			ui.Switch(st.allowExternal, "").Label("允许外部 HTTP 模块")
		})

		ui.Box().Style(dangerDivider)

		ui.Row().Style(settingRow).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text("允许本机命令模块").Style(s.FontWeight(s.Bold))
					ui.Text("高危 · 本机执行").Style(badgeDanger)
					ui.Show(st.allowSystem, func() {
						ui.Text("已开启").Style(badgeDanger)
					})
				})
				ui.Text("允许流水线直接执行本机 CLI 可执行程序（stdin 进、stdout 出，不经 shell），拥有当前用户权限，错误配置可能修改本机文件或状态。").Style(caption)
			})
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
			{"切换结果分支", "← / → · " + ui.ShortcutText(ui.Alt, ui.KeyLeft) + " / " + ui.ShortcutText(ui.Alt, ui.KeyRight)}, {"关闭", "Esc"},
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
	st.syncingScenes = true
	st.sceneText.Set(name(cfg.TextProvider))
	st.sceneOCR.Set(name(cfg.OCRProvider))
	st.sceneTpl.Set(name(cfg.TemplateProvider))
	st.sceneTextModel.Set(cfg.TextModel)
	st.sceneOCRModel.Set(cfg.OCRModel)
	st.sceneTplModel.Set(cfg.TemplateModel)
	st.syncingScenes = false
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

	if id := st.editing.Peek(); id != "" && !st.editingNew.Peek() {
		if ps, ok := providerStatusOf(snap, id); ok {
			st.pHasKey.Set(ps.HasKey)
			st.wbAccount.Set(ps.AccountName)
		} else {
			// The editor's subject is gone. Close the editor shell, while
			// drafts for providers that still exist remain untouched.
			st.editing.Set("")
			st.confirmDelete.Set(false)
			st.pendingSwitchID.Set("")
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

func (st *settingsState) providerStatus(id string) (core.ProviderStatus, bool) {
	for _, ps := range st.providers.Get() {
		if ps.Provider.ID == id {
			return ps, true
		}
	}
	return core.ProviderStatus{}, false
}

func (st *settingsState) providerByName(name string) (core.ProviderStatus, bool) {
	for _, ps := range st.providers.Get() {
		if ps.Provider.Name == name {
			return ps, true
		}
	}
	return core.ProviderStatus{}, false
}

func (st *settingsState) providerByNamePeek(name string) (core.ProviderStatus, bool) {
	for _, ps := range st.providers.Peek() {
		if ps.Provider.Name == name {
			return ps, true
		}
	}
	return core.ProviderStatus{}, false
}

func (st *settingsState) cacheProviderModels(id string, list []modelOption) {
	if id == "" {
		return
	}
	st.providerModels.Update(func(m map[string][]modelOption) map[string][]modelOption {
		next := make(map[string][]modelOption, len(m)+1)
		for k, v := range m {
			next[k] = v
		}
		next[id] = append([]modelOption(nil), list...)
		return next
	})
}

func (st *settingsState) knownModelsForProvider(pid string, tracked bool) []modelOption {
	var fetched []modelOption
	var provs []core.ProviderStatus
	var textP, ocrP, tplP, textM, ocrM, tplM string
	if tracked {
		fetched = st.providerModels.Get()[pid]
		provs = st.providers.Get()
		textP, ocrP, tplP = st.sceneText.Get(), st.sceneOCR.Get(), st.sceneTpl.Get()
		textM, ocrM, tplM = st.sceneTextModel.Get(), st.sceneOCRModel.Get(), st.sceneTplModel.Get()
	} else {
		fetched = st.providerModels.Peek()[pid]
		provs = st.providers.Peek()
		textP, ocrP, tplP = st.sceneText.Peek(), st.sceneOCR.Peek(), st.sceneTpl.Peek()
		textM, ocrM, tplM = st.sceneTextModel.Peek(), st.sceneOCRModel.Peek(), st.sceneTplModel.Peek()
	}
	seen := map[string]bool{}
	var out []modelOption
	add := func(opt modelOption) {
		opt.ID = strings.TrimSpace(opt.ID)
		if opt.ID == "" || seen[opt.ID] {
			return
		}
		seen[opt.ID] = true
		out = append(out, opt)
	}
	provName := ""
	for _, ps := range provs {
		if ps.Provider.ID == pid {
			provName = ps.Provider.Name
			if ps.Provider.Model != "" {
				add(modelOption{ID: ps.Provider.Model, Label: ps.Provider.Model})
			}
			break
		}
	}
	for _, opt := range fetched {
		add(opt)
	}
	if provName != "" {
		if textP == provName && textM != "" {
			add(modelOption{ID: textM, Label: textM})
		}
		if ocrP == provName && ocrM != "" {
			add(modelOption{ID: ocrM, Label: ocrM})
		}
		if tplP == provName && tplM != "" {
			add(modelOption{ID: tplM, Label: tplM})
		}
	}
	return out
}

func (st *settingsState) isProviderDirtyPeek() bool {
	if st.editing.Peek() == "" {
		return false
	}
	if st.editingNew.Peek() {
		return true
	}
	return st.pKind.Peek() != st.origKind.Peek() ||
		strings.TrimSpace(st.pName.Peek()) != strings.TrimSpace(st.origName.Peek()) ||
		strings.TrimSpace(st.pBase.Peek()) != strings.TrimSpace(st.origBase.Peek()) ||
		strings.TrimSpace(st.pModel.Peek()) != strings.TrimSpace(st.origMod.Peek()) ||
		strings.TrimSpace(st.pKey.Peek()) != ""
}

const (
	pendingSwitchNew   = "__new__"
	pendingSwitchClose = "__close__"
)

func (a *app) providersTab(st *settingsState) {
	pDirty := ui.NewMemo(func() bool {
		if st.editing.Get() == "" {
			return false
		}
		if st.editingNew.Get() {
			return true
		}
		return st.pKind.Get() != st.origKind.Get() ||
			strings.TrimSpace(st.pName.Get()) != strings.TrimSpace(st.origName.Get()) ||
			strings.TrimSpace(st.pBase.Get()) != strings.TrimSpace(st.origBase.Get()) ||
			strings.TrimSpace(st.pModel.Get()) != strings.TrimSpace(st.origMod.Get()) ||
			strings.TrimSpace(st.pKey.Get()) != ""
	})
	providerIDs := ui.NewMemoFunc(func() []string {
		ps := st.providers.Get()
		ids := make([]string, len(ps))
		for i, p := range ps {
			ids[i] = p.Provider.ID
		}
		return ids
	}, slices.Equal)

	ui.Row().Style(settingRow).Children(func() {
		ui.Text("服务商与模型").Style(pageTitle, s.Grow(1))
		ui.Button("+ 添加服务商").Style(smallButton).OnClick(func() { a.requestAddProvider(st) })
	})

	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text("默认场景分配").Style(sectionHeadText)
		ui.Text("可为不同场景指定同一服务商下的不同模型").Style(caption)
	})
	names := func() []string {
		var ns []string
		for _, p := range st.providers.Get() {
			ns = append(ns, p.Provider.Name)
		}
		return ns
	}
	sceneRow := func(label, note, which string, provSig, modelSig *ui.Signal[string]) {
		suggestions := func() []string {
			ps, ok := st.providerByName(provSig.Get())
			if !ok {
				return nil
			}
			opts := st.knownModelsForProvider(ps.Provider.ID, true)
			out := make([]string, len(opts))
			for i, o := range opts {
				out[i] = o.ID
			}
			return out
		}
		placeholder := func() string {
			if ps, ok := st.providerByName(provSig.Get()); ok && ps.Provider.Model != "" {
				return "跟随默认（" + ps.Provider.Model + "）"
			}
			return "输入或选择模型 ID"
		}
		saveModel := func() {
			a.saveSceneAssignments(st)
		}
		buildMenu := func(m *ui.Menu) {
			m.Style(s.MaxHeight(260))
			ps, ok := st.providerByNamePeek(provSig.Peek())
			if !ok {
				m.Item("暂无可用服务商").Disabled(true)
				return
			}
			cur := strings.TrimSpace(modelSig.Peek())
			defItem := m.Item("跟随服务商默认").Checked(cur == "").OnClick(func() {
				modelSig.Set("")
				a.saveSceneAssignments(st)
			})
			if ps.Provider.Model != "" {
				defItem.Trailing(ps.Provider.Model)
			}
			opts := st.knownModelsForProvider(ps.Provider.ID, false)
			if len(opts) > 0 {
				m.Separator()
				for _, opt := range opts {
					opt := opt
					it := m.Item(opt.ID).Checked(cur == opt.ID).OnClick(func() {
						modelSig.Set(opt.ID)
						a.saveSceneAssignments(st)
					})
					if opt.Images {
						it.Trailing("识图")
					} else if opt.Free {
						it.Trailing("免费")
					}
				}
			}
			m.Separator()
			fetching := st.sceneFetching.Peek() == ps.Provider.ID
			fetchLabel := "↻ 获取模型列表"
			if fetching {
				fetchLabel = "正在获取模型列表…"
			}
			m.Item(fetchLabel).Disabled(fetching).OnClick(func() {
				a.fetchSceneModels(st, ps.Provider.ID)
			})
		}

		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Column().Style(rowLabel).Children(func() {
					ui.Text(label)
					if note != "" {
						ui.Text(note).Style(caption)
					}
				})
				ui.Show(func() bool { return strings.TrimSpace(modelSig.Get()) != "" }, func() {
					ui.Text("已指定模型").Style(badgeAccent)
				}, func() {
					ui.Text("跟随默认").Style(badge)
				})
			})
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Select(provSig, names).Label(label).Style(s.Width(148))
				ui.Autocomplete(modelSig, suggestions).Placeholder(placeholder).OnSubmit(saveModel).Label(label + " 模型").
					OnFocus(func(in bool) {
						if !in {
							saveModel()
						}
					}).Style(s.Grow(1))
				ui.PopoverMenuButton("选择", buildMenu, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.End},
				}).Label("选择" + label + "模型").Style(smallButton)
			})
		})
	}
	ui.Column().Style(group).Children(func() {
		sceneRow("文本翻译 & 改写", "", "text", st.sceneText, st.sceneTextModel)
		ui.Divider()
		sceneRow("截图 OCR 识别", "使用 AI 识图时，需要支持图片输入的模型", "ocr", st.sceneOCR, st.sceneOCRModel)
		ui.Divider()
		sceneRow("AI 辅助编排流水线与模板", "", "template", st.sceneTpl, st.sceneTplModel)
		ui.Show(func() bool { return st.sceneStatus.Get() != "" }, func() {
			ui.Text(st.sceneStatus).Style(caption, s.TextColor(func() s.Color {
				if strings.Contains(st.sceneStatus.Get(), "失败") {
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}))
		})
	})
	watchScene := func(provSig, modelSig *ui.Signal[string]) {
		ui.Watch(provSig.Get, func(name, prev string) {
			if st.syncingScenes || prev == "" || name == prev {
				return
			}
			// Switching a scene to another provider clears any model override
			// that belonged to the previous provider.
			modelSig.Set("")
			a.saveSceneAssignments(st)
		})
	}
	watchScene(st.sceneText, st.sceneTextModel)
	watchScene(st.sceneOCR, st.sceneOCRModel)
	watchScene(st.sceneTpl, st.sceneTplModel)

	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text("已配置服务商").Style(sectionHeadText, s.Grow(1))
		ui.Show(func() bool { return st.providersNotice.Get() != "" }, func() {
			ui.Text(st.providersNotice).Style(caption)
		})
	})

	// New unsaved provider draft card (only exists in memory until Saved).
	ui.Show(st.editingNew, func() {
		ui.Column().Style(cardOn).Children(func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Grow(1)).Children(func() {
					ui.Text(func() string {
						if n := strings.TrimSpace(st.pName.Get()); n != "" {
							return "新建服务商 · " + n
						}
						return "新建服务商"
					}).Style(s.FontWeight(s.Bold))
					ui.Text("未保存").Style(badgeWarning)
				})
				ui.Button("取消").Label("取消新建服务商").Style(smallButton).OnClick(func() { a.cancelProviderEdit(st) })
			})
			ui.Divider()
			a.providerEditorBody(st, pDirty)
		})
	})

	// Saved provider cards with inline accordion editor.
	ui.For(providerIDs, func(id string) string { return id }, func(pid string) {
		isOpen := func() bool { return st.editing.Get() == pid && !st.editingNew.Get() }
		ui.Column().Style(s.Dynamic(func() s.Attr {
			if isOpen() {
				return cardOn
			}
			return cardStyle
		})).Children(func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Column().Style(rowLabel).Children(func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Text(func() string {
							if ps, ok := st.providerStatus(pid); ok {
								return ps.Provider.Name
							}
							return ""
						}).Style(s.FontWeight(s.Bold))
						ui.Show(func() bool {
							ps, ok := st.providerStatus(pid)
							return ok && st.sceneText.Get() == ps.Provider.Name
						}, func() { ui.Text("文本").Style(badgeAccent) })
						ui.Show(func() bool {
							ps, ok := st.providerStatus(pid)
							return ok && st.sceneOCR.Get() == ps.Provider.Name
						}, func() { ui.Text("识图").Style(badgeAccent) })
						ui.Show(func() bool {
							ps, ok := st.providerStatus(pid)
							return ok && st.sceneTpl.Get() == ps.Provider.Name
						}, func() { ui.Text("编排").Style(badgeAccent) })
					})
					ui.Text(func() string {
						if ps, ok := st.providerStatus(pid); ok {
							return kindName(ps.Provider.Kind) + " · " + ps.Provider.BaseURL
						}
						return ""
					}).Style(caption, s.SingleLine(true))
				})
				ui.Text(func() string {
					if ps, ok := st.providerStatus(pid); ok {
						return ps.BadgeText
					}
					return ""
				}).Style(badge)
				ui.Button(func() string {
					if isOpen() {
						return "收起"
					}
					return "配置"
				}).Style(smallButton).OnClick(func() {
					if st.editing.Peek() == pid && !st.editingNew.Peek() {
						a.requestCloseProviderEditor(st)
					} else {
						a.requestEditProvider(st, pid)
					}
				})
			})
			ui.Text(func() string {
				ps, ok := st.providerStatus(pid)
				if !ok || ps.Provider.Model == "" {
					return "默认模型：未选择"
				}
				return "默认模型：" + ps.Provider.Model
			}).Style(caption, s.TextColor(func() s.Color {
				if ps, ok := st.providerStatus(pid); ok && ps.Provider.Model == "" {
					return s.Palette.Warning
				}
				return s.Palette.TextMuted
			}))
			ui.Show(isOpen, func() {
				ui.Divider()
				a.providerEditorBody(st, pDirty)
			})
		})
	})
}

func (a *app) saveSceneAssignments(st *settingsState) {
	snap := a.kernel.Snapshot()
	findID := func(name, fallback string) string {
		for _, p := range snap.Providers {
			if p.Provider.Name == name {
				return p.Provider.ID
			}
		}
		return fallback
	}
	cfg := snap.Config
	text := core.SceneTarget{ProviderID: findID(st.sceneText.Peek(), cfg.TextProvider), Model: strings.TrimSpace(st.sceneTextModel.Peek())}
	ocr := core.SceneTarget{ProviderID: findID(st.sceneOCR.Peek(), cfg.OCRProvider), Model: strings.TrimSpace(st.sceneOCRModel.Peek())}
	tpl := core.SceneTarget{ProviderID: findID(st.sceneTpl.Peek(), cfg.TemplateProvider), Model: strings.TrimSpace(st.sceneTplModel.Peek())}
	_ = a.kernel.SetSceneAssignments(text, ocr, tpl)
}

func (a *app) fetchSceneModels(st *settingsState, providerID string) {
	if providerID == "" || st.sceneFetching.Peek() != "" {
		return
	}
	st.sceneFetching.Set(providerID)
	st.sceneStatus.Set("正在获取模型列表…")
	post := st.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := a.kernel.ListModels(ctx, providerID)
		post(func() {
			st.sceneFetching.Set("")
			if err != nil {
				st.sceneStatus.Set("获取模型列表失败：" + err.Error())
				return
			}
			st.cacheProviderModels(providerID, list)
			st.sceneStatus.Set("已获取 " + strconv.Itoa(len(list)) + " 个可用模型，可从下拉菜单选择")
		})
	}()
}

func (st *settingsState) editProvider(a *app, id string) {
	snap := a.kernel.Snapshot()
	ps, ok := providerStatusOf(snap, id)
	if !ok {
		return
	}
	p := ps.Provider
	st.editingNew.Set(false)
	st.editing.Set(id)
	kname := kindName(p.Kind)
	st.pKind.Set(kname)
	st.pName.Set(p.Name)
	st.pBase.Set(p.BaseURL)
	st.pModel.Set(p.Model)
	st.origKind.Set(kname)
	st.origName.Set(p.Name)
	st.origBase.Set(p.BaseURL)
	st.origMod.Set(p.Model)
	st.pKey.Set("")
	st.pHasKey.Set(ps.HasKey)
	st.modelList.Set(append([]modelOption(nil), st.providerModels.Peek()[id]...))
	st.pStatus.Set("")
	st.providersNotice.Set("")
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	st.wbAccount.Set(ps.AccountName)
	st.loggingIn.Set(false)
	st.testingProvider.Set(false)
}

func (a *app) startNewProvider(st *settingsState) {
	cfg := a.config()
	kind := kindOpenAI
	for _, k := range providerKinds {
		if !slices.ContainsFunc(cfg.Providers, func(p provider) bool { return p.Kind == k.Kind }) {
			kind = k.Kind
			break
		}
	}
	draftID := cfg.NewProviderID(kind)
	kname := kindName(kind)
	name := a.uniqueName(kname, draftID)
	base := kindBaseURL(kind)
	st.editingNew.Set(true)
	st.editing.Set(draftID)
	st.pKind.Set(kname)
	st.pName.Set(name)
	st.pBase.Set(base)
	st.pModel.Set("")
	st.origKind.Set("")
	st.origName.Set("")
	st.origBase.Set("")
	st.origMod.Set("")
	st.pKey.Set("")
	st.pHasKey.Set(false)
	st.modelList.Set(nil)
	st.pStatus.Set("")
	st.providersNotice.Set("")
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	st.wbAccount.Set("")
	st.loggingIn.Set(false)
	st.testingProvider.Set(false)
}

func (a *app) requestEditProvider(st *settingsState, id string) {
	if st.editing.Peek() != "" && st.isProviderDirtyPeek() {
		st.pendingSwitchID.Set(id)
		return
	}
	st.editProvider(a, id)
}

func (a *app) requestAddProvider(st *settingsState) {
	if st.editingNew.Peek() {
		return
	}
	if st.editing.Peek() != "" && st.isProviderDirtyPeek() {
		st.pendingSwitchID.Set(pendingSwitchNew)
		return
	}
	a.startNewProvider(st)
}

func (a *app) requestCloseProviderEditor(st *settingsState) {
	if st.isProviderDirtyPeek() {
		st.pendingSwitchID.Set(pendingSwitchClose)
		return
	}
	a.cancelProviderEdit(st)
}

func (a *app) applyPendingSwitch(st *settingsState) {
	target := st.pendingSwitchID.Peek()
	st.pendingSwitchID.Set("")
	switch target {
	case "", pendingSwitchClose:
		a.cancelProviderEdit(st)
	case pendingSwitchNew:
		a.startNewProvider(st)
	default:
		st.editProvider(a, target)
	}
}

func (a *app) revertProviderEdits(st *settingsState) {
	if st.editingNew.Peek() {
		a.cancelProviderEdit(st)
		return
	}
	st.pLoadingEditor = true
	st.pKind.Set(st.origKind.Peek())
	st.pName.Set(st.origName.Peek())
	st.pBase.Set(st.origBase.Peek())
	st.pModel.Set(st.origMod.Peek())
	st.pKey.Set("")
	st.pStatus.Set("")
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
}

func (a *app) cancelProviderEdit(st *settingsState) {
	if st.loginCancel != nil {
		st.loginCancel()
	}
	if st.orCancel != nil {
		st.orCancel()
	}
	st.editing.Set("")
	st.editingNew.Set(false)
	st.pKey.Set("")
	st.pStatus.Set("")
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	st.loggingIn.Set(false)
	st.orConnecting.Set(false)
	st.testingProvider.Set(false)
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
			ui.Button("取消授权").Style(smallButton).OnClick(func() {
				if st.orCancel != nil {
					st.orCancel()
				}
			})
		}, func() {
			ui.Button("一键连接 OpenRouter").Style(smallButton).OnClick(func() { a.settingsORSignIn(st) })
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
	isNew := st.editingNew.Peek()
	providerID := st.editing.Peek()
	if isNew {
		providerID = ""
	}
	go func() {
		defer cancel()
		key, err := a.kernel.ConnectOpenRouter(ctx, providerID, func(u string) { post(func() { openURL(u) }) })
		post(func() {
			st.orConnecting.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					st.pStatus.Set("连接失败：" + err.Error())
				}
				return
			}
			if isNew {
				st.pKey.Set(key)
				st.pStatus.Set("已连接 OpenRouter，选择默认模型后点击保存")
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
				ui.Button("取消登录").Style(smallButton).OnClick(func() {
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
	isNew := st.editingNew.Peek()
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
			if isNew {
				if saved, saveErr := a.kernel.SaveProvider(p, ""); saveErr == nil {
					p = saved
					st.editingNew.Set(false)
					st.editing.Set(saved.ID)
					st.origKind.Set(kindName(saved.Kind))
					st.origName.Set(saved.Name)
					st.origBase.Set(saved.BaseURL)
					st.origMod.Set(saved.Model)
				}
			}
			st.wbAccount.Set(account)
			st.pStatus.Set("登录成功")
			a.fetchProviderModelsWith(st, p, "", true)
		})
	}()
}

func (a *app) providerEditorBody(st *settingsState, pDirty *ui.Memo[bool]) {
	var kinds []string
	for _, k := range providerKinds {
		kinds = append(kinds, k.Name)
	}
	ui.Column().Style(s.Gap(10), s.Width(s.Fill), s.Padding(4, 0, 0, 0)).Children(func() {
		// Dirty-state micro banner with one-click revert.
		ui.Show(func() bool { return pDirty.Get() && !st.editingNew.Get() }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(6, 10), s.Radius(8),
				s.Background(s.Palette.Warning.Alpha(0.08)), s.BorderColor(s.Palette.Warning.Alpha(0.28)), s.BorderWidth(1), s.Width(s.Fill)).Children(func() {
				ui.Text("有未保存的修改").Style(caption, s.TextColor(s.Palette.Warning), s.Grow(1))
				ui.Button("还原修改").Style(linkButton).OnClick(func() { a.revertProviderEdits(st) })
			})
		})

		// Unsaved-changes guard when attempting to switch/close while dirty.
		ui.Show(func() bool { return st.pendingSwitchID.Get() != "" }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(8, 10), s.Radius(8),
				s.Background(s.Palette.Danger.Alpha(0.07)), s.BorderColor(s.Palette.Danger.Alpha(0.30)), s.BorderWidth(1), s.Width(s.Fill)).Children(func() {
				ui.Text("当前修改尚未保存，确定放弃？").Style(caption, s.TextColor(s.Palette.Danger), s.Grow(1))
				ui.Button("放弃修改").Style(dangerBtnText).OnClick(func() { a.applyPendingSwitch(st) })
				ui.Button("继续编辑").Style(smallButton).OnClick(func() { st.pendingSwitchID.Set("") })
			})
		})

		settingRowView("类型", "", func() { ui.Select(st.pKind, kinds).Label("类型") })
		labeled("名称", func() { ui.TextInput(st.pName).Placeholder("名称").Label("名称").Style(fieldStyle) })
		labeled("接口地址", func() {
			ui.TextInput(st.pBase).Placeholder("https://api.openai.com/v1").Label("接口地址").Style(fieldStyle)
		})
		ui.Show(func() bool { return kindOf(st.pKind.Get()) == kindWorkbuddy }, func() { a.wbSignInEditor(st) })
		ui.Show(func() bool { return kindOf(st.pKind.Get()) == kindOpenRouter }, func() { a.orConnectEditor(st) })
		ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
			ui.Text(func() string {
				if !st.editingNew.Get() {
					if ps, ok := st.providerStatus(st.editing.Get()); ok && ps.MaskedKey != "" {
						return "API Key · 已保存 " + ps.MaskedKey
					}
				}
				return "API Key"
			}).Style(caption)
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
		ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
			ui.Text("默认模型（未为场景单独指定模型时使用）").Style(caption)
			ui.Row().Style(settingRow).Children(func() {
				ui.TextInput(st.pModel).Placeholder("模型 ID").Label("模型").Style(s.Grow(1))
				ui.Button(func() string {
					if st.fetchingModels.Get() {
						return "获取中…"
					}
					return "获取模型列表"
				}).Style(smallButton).Disabled(st.fetchingModels.Get).OnClick(func() { a.fetchProviderModels(st) })
			})
			ui.Show(func() bool { return len(st.modelList.Get()) > 0 }, func() {
				ui.Combobox(st.pModel, modelIDs(st.modelList)).Placeholder("输入关键词筛选模型…").Label("选择模型").Style(s.Width(s.Fill))
			})
		})

		ui.Show(func() bool { return st.pStatus.Get() != "" }, func() {
			ui.Text(st.pStatus).Style(statusText, s.TextColor(func() s.Color {
				msg := st.pStatus.Get()
				if strings.Contains(msg, "失败") || strings.Contains(msg, "错误") || strings.Contains(msg, "不能为空") || strings.Contains(msg, "开头") || strings.Contains(msg, "没有选择模型") {
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}))
		})

		ui.Row().Style(settingRow).Children(func() {
			ui.Show(func() bool { return !st.editingNew.Get() }, func() {
				ui.Show(st.confirmDelete, func() {
					ui.Text("确认删除？").Style(caption, s.TextColor(s.Palette.Danger))
					ui.Button("确认删除").Style(dangerBtnSolid).OnClick(func() { a.deleteProvider(st) })
					ui.Button("保留").Style(smallButton).OnClick(func() { st.confirmDelete.Set(false) })
				}, func() {
					ui.Button("删除").Style(dangerBtnText).Disabled(func() bool { return len(st.providers.Get()) <= 1 }).OnClick(func() { st.confirmDelete.Set(true) })
				})
			})
			ui.Spacer()
			ui.Button(func() string {
				if st.testingProvider.Get() {
					return "测试中…"
				}
				return "测试连接"
			}).Style(smallButton).Disabled(st.testingProvider).OnClick(func() { a.testProvider(st) })
			ui.Button(func() string {
				if pDirty.Get() || st.editingNew.Get() {
					return "取消"
				}
				return "关闭"
			}).Style(smallButton).OnClick(func() { a.cancelProviderEdit(st) })
			ui.Button("保存").Style(s.Dynamic(func() s.Attr {
				if pDirty.Get() {
					return primaryBtnStyle
				}
				return smallButton
			})).Disabled(func() bool { return !pDirty.Get() }).OnClick(func() { a.saveProvider(st) })
		})
	})
	ui.Watch(st.pKind.Get, func(k, prev string) {
		if st.pLoadingEditor {
			st.pLoadingEditor = false
			return
		}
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
	if models := st.modelList.Peek(); len(models) > 0 {
		st.cacheProviderModels(p.ID, models)
	}
	st.pKey.Set("")
	st.pHasKey.Set(st.pHasKey.Peek() || key != "")
	st.pName.Set(p.Name)
	st.origKind.Set(kindName(p.Kind))
	st.origName.Set(p.Name)
	st.origBase.Set(p.BaseURL)
	st.origMod.Set(p.Model)
	st.editingNew.Set(false)
	st.editing.Set("")
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	st.pStatus.Set("")
	st.providersNotice.Set("已保存「" + p.Name + "」")
}

func (a *app) deleteProvider(st *settingsState) {
	name := st.origName.Peek()
	if err := a.kernel.DeleteProvider(st.editing.Peek()); err != nil {
		st.pStatus.Set(err.Error())
		st.confirmDelete.Set(false)
		return
	}
	st.editing.Set("")
	st.editingNew.Set(false)
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	if name != "" {
		st.providersNotice.Set("已删除「" + name + "」")
	}
}

// fetchProviderModels lists the models of the provider the editor shows.
func (a *app) fetchProviderModels(st *settingsState) {
	p, key, err := a.formProvider(st)
	if err != nil {
		st.pStatus.Set(err.Error())
		return
	}
	a.fetchProviderModelsWith(st, p, key, false)
}

func (a *app) fetchProviderModelsWith(st *settingsState, p provider, key string, silent bool) {
	if st.fetchingModels.Peek() {
		return
	}
	st.fetchingModels.Set(true)
	if !silent {
		st.pStatus.Set("正在获取模型列表…")
	}
	post := st.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := a.kernel.ListDraftModels(ctx, p, key)
		post(func() {
			st.fetchingModels.Set(false)
			if err != nil {
				st.pStatus.Set("获取模型列表失败：" + err.Error())
				return
			}
			st.modelList.Set(list)
			st.cacheProviderModels(p.ID, list)
			if st.pModel.Peek() == "" && len(list) > 0 {
				pick := list[0].ID
				for _, m := range list {
					if m.Free {
						pick = m.ID
						break
					}
				}
				st.pModel.Set(pick)
			}
			st.pStatus.Set("找到 " + itoa(len(list)) + " 个模型")
		})
	}()
}

func (a *app) testProvider(st *settingsState) {
	if st.testingProvider.Peek() {
		return
	}
	p, key, err := a.formProvider(st)
	if err == nil && p.Model == "" {
		err = errNoModel
	}
	if err != nil {
		st.pStatus.Set(err.Error())
		return
	}
	st.testingProvider.Set(true)
	st.pStatus.Set("正在测试连接…")
	post := st.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		start := time.Now()
		result, err := a.kernel.TestProvider(ctx, p, key)
		post(func() {
			st.testingProvider.Set(false)
			if err != nil {
				st.pStatus.Set("连接失败：" + err.Error())
				return
			}
			st.pStatus.Set("连接成功 · " + strconv.FormatFloat(time.Since(start).Seconds(), 'f', 1, 64) + "s · 回复：" + firstLine(result.Text))
		})
	}()
}
