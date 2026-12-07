// Command myaoi is 喵译 (Myaoi by Miffan): a panel summoned from anywhere
// with a shortcut, which translates, rewrites and reads text with AI.
package main

import (
	"context"
	_ "embed"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	// The app's language catalogs, which register themselves.
	_ "github.com/ayuilos/myaoi/locales"
)

const version = "0.1.0"

//go:embed resources/tray-template.png
var trayTemplatePNG []byte

//go:embed resources/tray-color.png
var trayColorPNG []byte

type app struct {
	cfg        config
	configPath          string
	copyItem            *mygo.MenuItem
	panelBeforeSettings bool
	secrets    secretStore
	desk       desktop
	clip       clipboard
	client     *http.Client
	stream     func(context.Context, chatRequest, func(string)) error
	models     func(ctx context.Context, p provider) ([]modelOption, error)

	panel       *panel
	panelWin    *mygo.Window
	settingsWin *mygo.Window
	settings    *settingsState
	onboardWin  *mygo.Window
	trigger     *trigger
	tray        *mygo.Tray

	// panelKeys and ocrKeys are the global shortcuts registered.
	panelKeys, ocrKeys string
	quitting           bool
	stopMouse          func()
	captureCancel      context.CancelFunc

	// Seams, which tests replace.
	hide         func()
	show         func()
	visible      func() bool
	openSettings func(tab int, template string)
	registerKeys func() []string
	loginState   func() bool
	afterConfig  func()
	setLogin     func(bool) error
}

func newApp(cfg config, secrets secretStore, d desktop, cb clipboard) *app {
	client := &http.Client{}
	a := &app{
		cfg:     cfg,
		secrets: secrets,
		desk:    d,
		clip:    cb,
		client:  client,
		stream: func(ctx context.Context, r chatRequest, onDelta func(string)) error {
			return streamChat(ctx, client, r, onDelta)
		},
	}
	a.models = func(ctx context.Context, p provider) ([]modelOption, error) {
		return fetchProviderModels(ctx, client, a, p)
	}
	a.panel = newPanel(cfg)
	a.panel.sync(a, cfg)
	a.hide = func() { a.panelWin.Hide() }
	a.show = a.showPanel
	// A panel left behind another app shows again rather than hides.
	a.visible = func() bool { return a.panelWin.IsVisible() && a.panelWin.IsFocused() }
	a.openSettings = func(tab int, template string) {
		a.panelBeforeSettings = a.visible()
		a.hide()
		a.showSettingsWith(tab, template)
	}
	a.registerKeys = a.registerShortcuts
	a.loginState = mygo.App.OpenAtLogin
	a.afterConfig = a.configChanged
	a.setLogin = mygo.App.SetOpenAtLogin
	a.copyItem = a.newCopyItem()
	return a
}

// keysText writes an accelerator as the platform does: "⌥M" on a Mac.
func keysText(accel string) string {
	if k, err := ui.ParseKeyShortcut(accel); err == nil && !k.IsZero() {
		return k.String()
	}
	return accel
}

// updateConfig changes the config with fn, saves it and brings the app in
// line with it.
func (a *app) updateConfig(fn func(c *config)) error {
	c := a.cfg
	c.Providers = append([]provider(nil), c.Providers...)
	c.Templates = append([]template(nil), c.Templates...)
	c.Blocklist = append([]string(nil), c.Blocklist...)
	fn(&c)
	a.cfg = c
	var err error
	if a.configPath != "" {
		if err = saveConfig(a.configPath, c); err != nil {
			log.Print("config: ", err)
		}
	}
	a.afterConfig()
	return err
}

// configChanged brings the windows, the tray and the mouse watch in line
// with the config.
func (a *app) configChanged() {
	cfg := a.cfg
	if a.panelWin != nil {
		a.panelWin.Update(func() { a.panel.sync(a, cfg) })
	}
	for _, w := range []*mygo.Window{a.panelWin, a.settingsWin, a.onboardWin} {
		if w != nil {
			w.Update(func() {
				// A window may close before its update runs.
				if !w.IsDestroyed() {
					applyTheme(cfg.Theme)
				}
			})
		}
	}
	a.setUpMouse()
	a.updateTray()
}

// showPanel centers the panel on the display with the pointer, a third down.
func (a *app) showPanel() {
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	w, h := a.panelWin.Size()
	a.panelWin.SetPosition(d.WorkArea.X+(d.WorkArea.Width-w)/2, d.WorkArea.Y+(d.WorkArea.Height-h)/4)
	a.panelWin.Show()
	a.panelWin.Focus()
	a.panelWin.Update(a.panel.focus)
}

// ownApp reports whether app is Myaoi itself.
func ownApp(app appInfo) bool {
	return strings.HasPrefix(app.ID, "me.ayuilos.myaoi") || strings.EqualFold(app.Name, "Myaoi")
}

// summon toggles the panel: shown with the text selected in the app the
// user is in, which it then translates.
func (a *app) summon() {
	if a.visible() {
		a.hide()
		return
	}
	app := a.desk.frontmostApp()
	if ownApp(app) || a.cfg.blocked(app) {
		a.show()
		return
	}
	useClipboard := a.cfg.ClipboardFallback
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
		defer cancel()
		text := readSelection(ctx, a.desk, a.clip, useClipboard)
		a.onPanel(func() {
			if strings.TrimSpace(text) != "" {
				if text != a.panel.input.Peek() {
					a.panel.loadSelection(text, true)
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

// onPanel runs fn on the main thread with the panel's context current.
func (a *app) onPanel(fn func()) {
	if a.panelWin != nil {
		a.panelWin.Update(fn)
	} else {
		a.panel.post(fn)
	}
}

// startCapture lets the user select an area of the screen, reads its text
// and translates it in the panel.
func (a *app) startCapture() {
	if a.captureCancel != nil {
		a.captureCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.captureCancel = cancel
	wasVisible := a.visible()
	a.hide()
	go func() {
		// Let the panel go before the screen is captured.
		time.Sleep(150 * time.Millisecond)
		img, err := a.desk.captureRegion(ctx)
		if err != nil {
			a.onPanel(func() {
				if err != errCaptureCanceled {
					a.panel.setMode(modeOCR)
					a.panel.err.Set("截图失败：" + err.Error())
					a.show()
				} else if wasVisible {
					a.show()
				}
			})
			return
		}
		a.onPanel(func() {
			a.panel.startOCR()
			a.show()
		})
		text, err := a.recognize(ctx, img)
		a.onPanel(func() {
			a.panel.busy.Set(false)
			a.panel.status.Set("")
			switch {
			case err != nil:
				a.panel.err.Set("识别失败：" + err.Error())
			case strings.TrimSpace(text) == "":
				a.panel.err.Set("没有在截图里找到文字")
			default:
				a.panel.loadSelection(text, false)
				a.run()
			}
		})
	}()
}

// recognize reads the text of a screenshot, with the system or a model.
func (a *app) recognize(ctx context.Context, img []byte) (string, error) {
	if a.cfg.OCREngine != ocrAI {
		text, err := a.desk.recognizeText(ctx, img)
		if err == nil || !isUnsupported(err) {
			return text, err
		}
	}
	req, err := a.request(ctx, a.cfg.OCRProvider)
	if err != nil {
		return "", err
	}
	req.User, req.Image = ocrPrompt, img
	var b strings.Builder
	err = a.stream(ctx, req, func(d string) { b.WriteString(d) })
	return strings.TrimSpace(b.String()), err
}

// registerShortcuts registers the global shortcuts of the config, keeping
// those registered before for any that fail.
func (a *app) registerShortcuts() (errs []string) {
	for _, s := range []struct {
		want string
		have *string
		fn   func()
	}{{a.cfg.PanelShortcut, &a.panelKeys, a.summon}, {a.cfg.OCRShortcut, &a.ocrKeys, a.startCapture}} {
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
	a.panelWin = mygo.NewWindow(mygo.WindowOptions{
		Title:         appName(),
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		Vibrancy:      mygo.VibrancyGlass,
		CornerRadius:  16,
		Width:         panelWidth,
		Height:        panelHeight,
		DisableResize: true,
		Content:       ui.View(a.panelView),
	})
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
	a.setUpMouse()
	a.setUpTray()
	if !a.cfg.Onboarded || !a.hasUsableProvider() {
		a.showOnboarding()
	} else if !mygo.App.WasOpenedAtLogin() {
		a.show()
	}
}

// hasUsableProvider reports whether the provider translating can answer a
// request: authenticated and named a model. The guide opens while there is
// none, as the app can do nothing without one.
func (a *app) hasUsableProvider() bool {
	p, ok := a.cfg.provider(a.cfg.TextProvider)
	return ok && a.usable(p)
}

// setUpMouse watches the mouse for the selection trigger while it is on.
func (a *app) setUpMouse() {
	on := a.cfg.SelectionTrigger && a.trigger != nil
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
	edit := &mygo.MenuItem{Label: "编辑", Submenu: []*mygo.MenuItem{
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
	return &mygo.MenuItem{Label: "复制", Accelerator: "CmdOrCtrl+C", Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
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

func (a *app) trayMenu() *mygo.Menu {
	label := "未配置模型"
	if p, ok := a.cfg.provider(a.cfg.TextProvider); ok {
		label = p.label()
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: appName() + " · 就绪", Disabled: true},
		mygo.Separator(),
		{Label: "打开翻译面板", Accelerator: a.panelKeys, Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
		{Label: "截图识别并翻译", Accelerator: a.ocrKeys, Click: func(*mygo.MenuItem, *mygo.Window) { a.startCapture() }},
		{Label: "划词悬浮小图标", Type: mygo.MenuItemCheckbox, Checked: a.cfg.SelectionTrigger,
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				a.updateConfig(func(c *config) { c.SelectionTrigger = it.Checked })
			}},
		mygo.Separator(),
		{Label: "当前模型：" + label, Disabled: true},
		{Label: "偏好设置…", Accelerator: "CmdOrCtrl+Comma", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings(tabGeneral) }},
		{Label: "关于" + appName(), Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings(tabAbout) }},
		mygo.Separator(),
		{Label: "退出" + appName(), Accelerator: "CmdOrCtrl+Q", Role: mygo.RoleQuit},
	})
}

func (a *app) setUpTray() {
	icon := trayColorPNG
	if runtime.GOOS == "darwin" {
		icon = trayTemplatePNG
	}
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: icon, IconIsTemplate: true, ToolTip: appName()})
	if err != nil {
		log.Print("no tray icon: ", err)
		return
	}
	a.tray.SetMenu(a.trayMenu())
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.tray.Destroy() })
}

func (a *app) updateTray() {
	if a.tray != nil {
		a.tray.SetMenu(a.trayMenu())
	}
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.SetName("Myaoi")
	cfg, configPath := defaultConfig(), ""
	migrated := false
	if dir, err := mygo.App.Path(mygo.PathUserData); err != nil {
		log.Print("user data: ", err)
	} else {
		// Sign-in diagnostics land next to the config, so a stuck login
		// has something to show.
		if f, err := os.OpenFile(filepath.Join(dir, "auth-debug.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
			authLog = f
		}
		configPath = filepath.Join(dir, "config.json")
		if cfg, migrated, err = loadConfig(configPath); err != nil {
			log.Print("config: ", err)
		}
	}
	if migrated {
		migrateKey(mygo.Secrets)
		cfg.Onboarded = true
	}
	// Secrets live in one sealed vault; the credential store holds only
	// its key, so the system asks the user once, not once per item.
	secrets := secretStore(mygo.Secrets)
	if configPath != "" {
		v := newVault(mygo.Secrets, vaultFile(configPath))
		migrateSecretsToVault(v, mygo.Secrets, cfg)
		secrets = v
	}
	a := newApp(cfg, secrets, newDesktop(), systemClipboard{})
	a.configPath = configPath
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) { a.show() })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
