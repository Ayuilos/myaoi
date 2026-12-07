package main

import (
	"context"
	"errors"
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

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
	return []string{"通用", "服务商与模型", "提示词模板", "外观", "关于" + appName()}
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

	providers                     *ui.Signal[[]provider]
	editing                       *ui.Signal[string]
	pKind                         *ui.Signal[string]
	pName, pBase, pModel, pKey    *ui.Signal[string]
	pHasKey                       *ui.Signal[bool]
	modelList                     *ui.Signal[[]modelOption]
	pStatus                       *ui.Signal[string]
	keyGen                        *ui.Signal[int]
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

	post    func(func())
	openURL func(string)
}

const newTemplateID = "new"

func newSettingsState(a *app) *settingsState {
	cfg := a.cfg
	ks := func(accel string) ui.KeyShortcut { k, _ := ui.ParseKeyShortcut(accel); return k }
	st := &settingsState{
		tab: ui.NewSignal(tabGeneral), status: ui.NewSignal(""),
		panelKeys: ui.NewSignal(ks(cfg.PanelShortcut)), ocrKeys: ui.NewSignal(ks(cfg.OCRShortcut)),
		trigger: ui.NewSignal(cfg.SelectionTrigger), clip: ui.NewSignal(cfg.ClipboardFallback), login: ui.NewSignal(a.openAtLogin()),
		blockEntry: ui.NewSignal(""), blocklist: ui.NewSignalFunc(cfg.Blocklist, slices.Equal),
		ocrEngine: ui.NewSignal(map[bool]int{true: 1, false: 0}[cfg.OCREngine == ocrAI]),
		theme:     ui.NewSignal(cfg.Theme), fontSz: ui.NewSignal(cfg.FontSize),

		providers: ui.NewSignalFunc(cfg.Providers, slices.Equal), editing: ui.NewSignal(""),
		pKind: ui.NewSignal(""), pName: ui.NewSignal(""), pBase: ui.NewSignal(""), pModel: ui.NewSignal(""), pKey: ui.NewSignal(""),
		pHasKey: ui.NewSignal(false), modelList: ui.NewSignalFunc[[]modelOption](nil, slices.Equal), pStatus: ui.NewSignal(""), keyGen: ui.NewSignal(0),
		wbAccount: ui.NewSignal(""), loggingIn: ui.NewSignal(false), fetchingModels: ui.NewSignal(false), orConnecting: ui.NewSignal(false),

		tplFilter: ui.NewSignal(0), tplQuery: ui.NewSignal(""), tplEditing: ui.NewSignal(""),
		tName: ui.NewSignal(""), tDesc: ui.NewSignal(""), tPrompt: ui.NewSignal(""), tProv: ui.NewSignal(followDefault),
		tBuiltin: ui.NewSignal(false), aiAsk: ui.NewSignal(""), tryInput: ui.NewSignal(""), tryOutput: ui.NewSignal(""),
		aiBusy: ui.NewSignal(false), tryBusy: ui.NewSignal(false), tStatus: ui.NewSignal(""),
	}
	name := func(id string) string { p, _ := cfg.provider(id); return p.Name }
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
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           appName() + " 设置",
		Width:           settingsWidth,
		Height:          settingsHeight,
		MinWidth:        settingsWidth,
		MinHeight:       420,
		DisableMaximize: true,
		Content: ui.View(func() {
			a.settingsView()
			st.open(a, tab, id)
		}),
	})
	a.settingsWin.OnClosed(func() {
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
	applyTheme(a.cfg.Theme)
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if a.settingsWin != nil {
			a.settingsWin.Close()
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(sidebar).Children(func() {
			ui.Row().Style(sideBrand).Children(func() {
				ui.Image(mascot).Style(s.Width(26), s.Height(26))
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
		if v != a.cfg.SelectionTrigger {
			a.updateConfig(func(c *config) { c.SelectionTrigger = v })
		}
	})
	ui.Watch(st.clip.Get, func(v, _ bool) {
		if v != a.cfg.ClipboardFallback {
			a.updateConfig(func(c *config) { c.ClipboardFallback = v })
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
	ui.Column().Style(group).Children(func() {
		mac := runtime.GOOS == "darwin"
		note := "AI 识图使用「服务商与模型」里为截图识别指定的模型"
		if !mac {
			note = "本平台使用 AI 识图，需要支持图片输入的模型"
		}
		settingRowView("识别引擎", note, func() {
			ui.Segmented(st.ocrEngine, "系统识别（本机）", "AI 识图").Label("识别引擎").Disabled(!mac)
		})
	})
	ui.Watch(st.ocrEngine.Get, func(v, _ int) {
		e := ocrSystem
		if v == 1 {
			e = ocrAI
		}
		if e != a.cfg.OCREngine {
			a.updateConfig(func(c *config) { c.OCREngine = e })
		}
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
	if sameKeys(pk, a.cfg.PanelShortcut) && sameKeys(ok, a.cfg.OCRShortcut) {
		return
	}
	if pk != "" && pk == ok {
		st.status.Set("两个快捷键不能相同")
		return
	}
	a.updateConfig(func(c *config) { c.PanelShortcut, c.OCRShortcut = pk, ok })
	if errs := a.registerKeys(); len(errs) > 0 {
		st.status.Set("快捷键注册失败，可能已被其他应用占用：" + strings.Join(errs, "；"))
		a.updateConfig(func(c *config) { c.PanelShortcut, c.OCRShortcut = a.panelKeys, a.ocrKeys })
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
	if b == "" || slices.ContainsFunc(a.cfg.Blocklist, func(x string) bool { return strings.EqualFold(x, b) }) {
		st.blockEntry.Set("")
		return
	}
	a.updateConfig(func(c *config) { c.Blocklist = append(c.Blocklist, b) })
	st.blocklist.Set(a.cfg.Blocklist)
	st.blockEntry.Set("")
}

func (a *app) unblock(st *settingsState, b string) {
	a.updateConfig(func(c *config) { c.Blocklist = slices.DeleteFunc(c.Blocklist, func(x string) bool { return x == b }) })
	st.blocklist.Set(a.cfg.Blocklist)
}

func (a *app) appearanceTab(st *settingsState) {
	ui.Text("外观").Style(pageTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView("主题模式", "", func() { ui.Segmented(st.theme, themeLabels...).Label("主题模式") })
		settingRowView("结果字号", "面板里译文和改写结果的字号", func() { ui.Segmented(st.fontSz, fontSizeLabels...).Label("结果字号") })
	})
	ui.Watch(st.theme.Get, func(v, _ int) {
		if v != a.cfg.Theme {
			a.updateConfig(func(c *config) { c.Theme = v })
			applyTheme(v)
		}
	})
	ui.Watch(st.fontSz.Get, func(v, _ int) {
		if v != a.cfg.FontSize {
			a.updateConfig(func(c *config) { c.FontSize = v })
		}
	})
	ui.Text("快捷键参考").Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		for _, r := range [][2]string{
			{"唤出面板", keysText(a.cfg.PanelShortcut)}, {"截图识别", keysText(a.cfg.OCRShortcut)},
			{"切换模式", "Tab · " + ui.ShortcutText(ui.Cmd, ui.Key1) + "–4"}, {"执行", "↵"}, {"换行", "⇧↵"},
			{"复制结果", ui.ShortcutText(ui.Cmd, ui.KeyC)}, {"替换原文", ui.ShortcutText(ui.Cmd, ui.KeyEnter)},
			{"重新生成", ui.ShortcutText(ui.Cmd, ui.KeyR)}, {"使用第 n 个模板", ui.ShortcutText(ui.Alt, ui.Key1) + "–9"}, {"关闭", "Esc"},
		} {
			settingRowView(r[0], "", func() { ui.Text(r[1]).Style(badge) })
		}
	})
}

func (a *app) aboutTab(st *settingsState) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(20, 0)).Children(func() {
		ui.Box().Style(s.Width(160), s.Height(160), s.Radius(36), s.Background(paleSky), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Image(mascot).Style(s.Width(116), s.Height(116))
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

func (a *app) providersTab(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Text("服务商与模型").Style(pageTitle, s.Grow(1))
		ui.Button("+ 添加服务商").Style(smallButton).OnClick(func() { a.addProvider(st) })
	})
	ui.Text("默认场景分配").Style(sectionTitle)
	names := func() []string {
		var ns []string
		for _, p := range st.providers.Get() {
			ns = append(ns, p.Name)
		}
		return ns
	}
	ui.Column().Style(group).Children(func() {
		settingRowView("文本翻译 & 改写", "", func() { ui.Select(st.sceneText, names).Label("文本翻译 & 改写") })
		settingRowView("截图 OCR 识别", "使用 AI 识图时，需要支持图片输入的模型", func() { ui.Select(st.sceneOCR, names).Label("截图 OCR 识别") })
		settingRowView("AI 辅助生成模板", "", func() { ui.Select(st.sceneTpl, names).Label("AI 辅助生成模板") })
	})
	for _, sc := range []struct {
		sig *ui.Signal[string]
		set func(c *config, id string)
	}{
		{st.sceneText, func(c *config, id string) { c.TextProvider = id }},
		{st.sceneOCR, func(c *config, id string) { c.OCRProvider = id }},
		{st.sceneTpl, func(c *config, id string) { c.TemplateProvider = id }},
	} {
		ui.Watch(sc.sig.Get, func(name, prev string) {
			if prev == "" || name == prev {
				return
			}
			if i := slices.IndexFunc(a.cfg.Providers, func(p provider) bool { return p.Name == name }); i >= 0 {
				id := a.cfg.Providers[i].ID
				a.updateConfig(func(c *config) { sc.set(c, id) })
			}
		})
	}

	ui.Text("已配置服务商").Style(sectionTitle)
	ui.For(st.providers, func(p provider) string { return p.ID }, func(p provider) {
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
				ui.Text(func() string { st.keyGen.Get(); return a.keyState(p) }).Style(badge)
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

// keyState says whether the provider has its key or sign-in.
func (a *app) keyState(p provider) string {
	if p.Kind == kindWorkbuddy {
		if s := a.loadSession(p); s != nil {
			if s.Nickname != "" {
				return "已登录 · " + s.Nickname
			}
			return "已登录"
		}
		if k, err := a.secrets.Get(p.secretKey()); err == nil && len(k) > 0 {
			return "已保存密钥 " + maskKey(string(k))
		}
		return "未登录"
	}
	if k, err := a.secrets.Get(p.secretKey()); err == nil && len(k) > 0 {
		return "已保存密钥 " + maskKey(string(k))
	}
	if p.Kind == kindCustom {
		return "无需密钥"
	}
	return "未填写密钥"
}

func maskKey(k string) string {
	if len(k) <= 8 {
		return "••••"
	}
	return k[:3] + "••••" + k[len(k)-4:]
}

func (st *settingsState) editProvider(a *app, id string) {
	p, ok := a.cfg.provider(id)
	if !ok || p.ID != id {
		return
	}
	st.editing.Set(id)
	st.pKind.Set(kindName(p.Kind))
	st.pName.Set(p.Name)
	st.pBase.Set(p.BaseURL)
	st.pModel.Set(p.Model)
	st.pKey.Set("")
	k, err := a.secrets.Get(p.secretKey())
	st.pHasKey.Set(err == nil && len(k) > 0)
	st.modelList.Set(nil)
	st.pStatus.Set("")
	st.wbAccount.Set("")
	if s := a.loadSession(p); s != nil {
		st.wbAccount.Set(s.Nickname)
	}
	st.loggingIn.Set(false)
}

func (a *app) addProvider(st *settingsState) {
	kind := kindOpenAI
	for _, k := range providerKinds {
		if !slices.ContainsFunc(a.cfg.Providers, func(p provider) bool { return p.Kind == k.Kind }) {
			kind = k.Kind
			break
		}
	}
	p := provider{ID: a.cfg.newProviderID(kind), Kind: kind, Name: a.uniqueName(kindName(kind), ""), BaseURL: kindBaseURL(kind)}
	a.updateConfig(func(c *config) { c.Providers = append(c.Providers, p) })
	st.providers.Set(a.cfg.Providers)
	st.editProvider(a, p.ID)
}

// uniqueName returns name, numbered if another provider than id has it.
func (a *app) uniqueName(name, id string) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(a.cfg.Providers, func(p provider) bool { return p.ID != id && p.Name == n })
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

// settingsORSignIn connects OpenRouter in the settings: the key the flow
// yields is kept right away, as the account it came from is the point.
func (a *app) settingsORSignIn(st *settingsState) {
	if st.orConnecting.Peek() {
		return
	}
	st.orConnecting.Set(true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	st.orCancel = cancel
	post, openURL := st.post, st.openURL
	go func() {
		defer cancel()
		key, err := a.runOpenRouterSignIn(ctx, post, openURL)
		post(func() {
			st.orConnecting.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					st.pStatus.Set("连接失败：" + err.Error())
				}
				return
			}
			if err := a.secrets.Set((provider{ID: st.editing.Peek()}).secretKey(), []byte(key)); err != nil {
				st.pStatus.Set("密钥保存失败：" + err.Error())
				return
			}
			st.keyGen.Set(st.keyGen.Peek() + 1)
			st.pHasKey.Set(true)
			st.pStatus.Set("已连接 OpenRouter")
		})
	}()
}

// wbSignInEditor is the WorkBuddy sign-in of the provider editor: the
// account signed in with a sign-out, or the login button.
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
				p, ok := a.cfg.provider(st.editing.Peek())
				if ok {
					a.dropSession(p)
				}
				st.wbAccount.Set("")
				st.keyGen.Update(func(n int) int { return n + 1 })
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
	go func() {
		defer cancel()
		sess, err := a.signInWorkbuddy(ctx, post, st.openURL)
		post(func() {
			st.loggingIn.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					st.pStatus.Set("登录失败：" + err.Error())
				}
				return
			}
			p, _, err2 := a.formProvider(st)
			if err2 != nil {
				st.pStatus.Set(err2.Error())
				return
			}
			if err := a.saveSession(p, sess); err != nil {
				st.pStatus.Set("保存登录信息失败：" + err.Error())
				return
			}
			st.wbAccount.Set(sess.Nickname)
			st.keyGen.Update(func(n int) int { return n + 1 })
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

func validateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("接口地址需要以 https:// 或 http:// 开头")
	}
	return nil
}

// formProvider returns the provider the editor shows and the key to use:
// the one typed, else the one kept.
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
	key := strings.TrimSpace(st.pKey.Peek())
	if key == "" {
		if k, err := a.secrets.Get(p.secretKey()); err == nil {
			key = string(k)
		}
	}
	return p, key, nil
}

func (a *app) saveProvider(st *settingsState) {
	p, _, err := a.formProvider(st)
	if err != nil {
		st.pStatus.Set(err.Error())
		return
	}
	if k := strings.TrimSpace(st.pKey.Peek()); k != "" {
		if err := a.secrets.Set(p.secretKey(), []byte(k)); err != nil {
			st.pStatus.Set("保存 API Key 失败：" + err.Error())
			return
		}
		st.pKey.Set("")
		st.pHasKey.Set(true)
		st.keyGen.Update(func(n int) int { return n + 1 })
	}
	old, _ := a.cfg.provider(p.ID)
	if err := a.updateConfig(func(c *config) {
		if i := slices.IndexFunc(c.Providers, func(x provider) bool { return x.ID == p.ID }); i >= 0 {
			c.Providers[i] = p
		}
	}); err != nil {
		st.pStatus.Set("保存失败：" + err.Error())
		return
	}
	st.providers.Set(a.cfg.Providers)
	st.pName.Set(p.Name)
	for _, sig := range []*ui.Signal[string]{st.sceneText, st.sceneOCR, st.sceneTpl} {
		if sig.Peek() == old.Name {
			sig.Set(p.Name)
		}
	}
	st.pStatus.Set("已保存")
}

func (a *app) deleteProvider(st *settingsState) {
	id := st.editing.Peek()
	if len(a.cfg.Providers) <= 1 {
		return
	}
	p, _ := a.cfg.provider(id)
	a.secrets.Set(p.secretKey(), nil)
	a.updateConfig(func(c *config) {
		c.Providers = slices.DeleteFunc(c.Providers, func(x provider) bool { return x.ID == id })
		first := c.Providers[0].ID
		for _, sc := range []*string{&c.TextProvider, &c.OCRProvider, &c.TemplateProvider} {
			if *sc == id {
				*sc = first
			}
		}
		for i := range c.Templates {
			if c.Templates[i].Provider == id {
				c.Templates[i].Provider = ""
			}
		}
	})
	st.providers.Set(a.cfg.Providers)
	st.editing.Set("")
	name := func(id string) string { p, _ := a.cfg.provider(id); return p.Name }
	st.sceneText.Set(name(a.cfg.TextProvider))
	st.sceneOCR.Set(name(a.cfg.OCRProvider))
	st.sceneTpl.Set(name(a.cfg.TemplateProvider))
}

// fetchProviderModels lists the models of the provider the editor shows.
func (a *app) fetchProviderModels(st *settingsState) {
	p, _, err := a.formProvider(st)
	if err != nil {
		st.pStatus.Set(err.Error())
		return
	}
	a.fetchModels(st.post, st.pModel, st.modelList, st.fetchingModels, st.pStatus, p, false)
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
		_ = key
		var b strings.Builder
		start := time.Now()
		req, err := a.prepareRequest(ctx, p)
		if err == nil {
			if k := strings.TrimSpace(st.pKey.Peek()); k != "" && p.Kind != kindWorkbuddy {
				req.APIKey = k
			}
			req.User = "Reply with the single word OK."
			err = a.stream(ctx, req, func(d string) { b.WriteString(d) })
		}
		post(func() {
			if err != nil {
				st.pStatus.Set("连接失败：" + err.Error())
				return
			}
			st.pStatus.Set("连接成功 · " + strconv.FormatFloat(time.Since(start).Seconds(), 'f', 1, 64) + "s · 回复：" + firstLine(b.String()))
		})
	}()
}
