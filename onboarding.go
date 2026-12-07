package main

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	onboardWidth  = 620
	onboardHeight = 560
)

var onboardSteps = []string{"系统权限", "配置模型", "快捷键说明", "完成"}

// onboarding is the state of the first-run guide.
type onboarding struct {
	step                     *ui.Signal[int]
	axGranted, scrGranted    *ui.Signal[bool]
	region                   *ui.Signal[int]
	kind                     *ui.Signal[int]
	key, model, base, status *ui.Signal[string]
	models                   *ui.Signal[[]modelOption]
	account                  *ui.Signal[string]
	loggingIn                *ui.Signal[bool]
	fetching                 *ui.Signal[bool]

	post   func(func())
	openURL func(string)
	cancel context.CancelFunc
}

// regionOrder is the regions of the region picker, in order.
var regionOrder = []string{groupCN, groupGlobal, groupCustom}

// defaultRegion reads the system's language and timezone for the region
// the guide opens with: China's services first for a Chinese user in
// China, the global ones otherwise.
func defaultRegion() int {
	cn := false
	for _, lang := range preferredLanguages() {
		l := strings.ToLower(lang)
		if strings.Contains(l, "-cn") || strings.HasPrefix(l, "zh") {
			cn = true
			break
		}
	}
	if !cn {
		if _, off := time.Now().Zone(); off == 8*3600 {
			if strings.Contains(time.Local.String(), "Shanghai") || strings.Contains(time.Local.String(), "Chongqing") {
				cn = true
			}
		}
	}
	if cn {
		return 0
	}
	return 1
}

// kindsOf are the indexes of providerKinds of a region.
func kindsOf(region int) []int {
	var out []int
	for i, k := range providerKinds {
		if k.Group == regionOrder[region] {
			out = append(out, i)
		}
	}
	return out
}

func newOnboarding(a *app) *onboarding {
	o := &onboarding{
		step: ui.NewSignal(0), axGranted: ui.NewSignal(false), scrGranted: ui.NewSignal(false),
		region: ui.NewSignal(defaultRegion()), kind: ui.NewSignal(0),
		key: ui.NewSignal(""), model: ui.NewSignal(""), base: ui.NewSignal(""), status: ui.NewSignal(""),
		models:    ui.NewSignalFunc[[]modelOption](nil, func(x, y []modelOption) bool { return slices.Equal(x, y) }),
		account:   ui.NewSignal(""),
		loggingIn: ui.NewSignal(false),
		fetching:  ui.NewSignal(false),
	}

	// The provider the user already has, so its kind and region are chosen
	// when the guide re-opens over a half-finished configuration.
	if p, ok := a.cfg.provider(a.cfg.TextProvider); ok {
		if i := slices.IndexFunc(providerKinds, func(k struct{ Kind, Name, BaseURL, Group string }) bool { return k.Kind == p.Kind }); i >= 0 {
			o.kind.Set(i)
			for r := range regionOrder {
				if slices.Contains(kindsOf(r), i) {
					o.region.Set(r)
					break
				}
			}
		}
		o.model.Set(p.Model)
		o.base.Set(p.BaseURL)
	}
	if idxs := kindsOf(o.region.Peek()); !slices.Contains(idxs, o.kind.Peek()) {
		o.kind.Set(idxs[0])
	}
	if runtime.GOOS != "darwin" {
		o.step.Set(1)
	}
	return o
}

func (a *app) showOnboarding() {
	mygo.App.Focus()
	if a.onboardWin != nil {
		a.onboardWin.Show()
		a.onboardWin.Focus()
		return
	}
	o := newOnboarding(a)
	a.onboardWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           "欢迎使用" + appName(),
		Width:           onboardWidth,
		Height:          onboardHeight,
		DisableResize:   true,
		DisableMaximize: true,
		DisableMinimize: true,
		Content:         ui.View(func() { a.onboardingView(o) }),
	})
	a.onboardWin.OnClosed(func() {
		a.onboardWin = nil
		if o.cancel != nil {
			o.cancel()
		}
		if !a.cfg.Onboarded {
			a.updateConfig(func(c *config) { c.Onboarded = true })
		}
	})
	a.onboardWin.Center()
	a.onboardWin.Focus()
}

func (a *app) finishOnboarding() {
	if w := a.onboardWin; w != nil {
		a.onboardWin = nil
		w.Close()
	}
	a.updateConfig(func(c *config) { c.Onboarded = true })
}

var (
	stepDot   = s.Of(s.FontSize(12), s.Padding(3, 10), s.Radius(999), s.TextColor(s.Palette.TextMuted))
	stepOn    = s.Of(stepDot, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	permCard  = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Width(s.Fill), s.Padding(12, 14), s.Radius(10), s.Background(s.Palette.Surface))
	obTitle   = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	obPage    = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 32, 16, 32), s.Gap(12))
	obButtons = s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Width(s.Fill))
	provCard  = s.Of(s.Padding(7, 12), s.Radius(9), s.Gap(1), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1))
	provCardOn = s.Of(provCard, s.BorderColor(s.Palette.Accent), s.BorderWidth(2), s.Background(s.Palette.Accent.Alpha(0.12)))
)

func (a *app) onboardingView(o *onboarding) {
	c := ui.Current()
	o.post, o.openURL = c.Post, c.OpenURL
	applyTheme(a.cfg.Theme)
	// Permissions change in System Settings: look again while the guide is open.
	refresh := func() {
		if runtime.GOOS == "darwin" {
			o.axGranted.Set(a.desk.trusted())
			o.scrGranted.Set(permissionflow.Allowed(permissionflow.ScreenRecording))
		}
	}
	c.Post(refresh)
	ticker := time.NewTicker(time.Second)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				c.Post(refresh)
			}
		}
	}()
	ui.OnCleanup(func() { ticker.Stop(); close(done) })

	ui.Column().Style(obPage).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Justify(s.Center), s.Width(s.Fill)).Children(func() {
			for i, label := range onboardSteps {
				ui.Text(label).Style(s.Dynamic(func() s.Attr {
					if o.step.Get() == i {
						return stepOn
					}
					return stepDot
				}))
			}
		})
		ui.Show(func() bool { return o.step.Get() == 0 }, func() { a.permissionsStep(o) })
		ui.Show(func() bool { return o.step.Get() == 1 }, func() { a.modelStep(o) })
		ui.Show(func() bool { return o.step.Get() == 2 }, func() { a.keysStep(o) })
		ui.Show(func() bool { return o.step.Get() == 3 }, func() { a.doneStep(o) })
	})
}

func (a *app) permissionsStep(o *onboarding) {
	ui.Row().Style(s.Direction(s.Horizontal), s.Gap(14), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(64), s.Height(64), s.Radius(16), s.Background(paleSky), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Image(mascot).Style(s.Width(48), s.Height(48))
		})
		ui.Column().Style(s.Gap(4), s.Grow(1)).Children(func() {
			ui.Text("授予必要的系统权限").Style(obTitle)
			ui.Text("喵译仅在本地读取你的选区文字与框选截图，不会上传或记录你的历史内容。").Style(caption)
		})
	})
	perm := func(title, note string, granted *ui.Signal[bool], p permissionflow.Permission) {
		ui.Row().Style(permCard).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Bold))
				ui.Text(note).Style(caption)
			})
			ui.Show(granted, func() { ui.Text("已授权").Style(badge) }, func() {
				ui.Button("去系统设置授权").Style(smallButton).OnClick(func() {
					go permissionflow.Guide(context.Background(), p, permissionflow.GuideOptions{Name: "Myaoi"})
				})
			})
		})
	}
	perm("辅助功能权限", "用于读取你选中的文字，并把结果替换回原文", o.axGranted, permissionflow.Accessibility)
	perm("屏幕录制权限", "用于截图识别文字", o.scrGranted, permissionflow.ScreenRecording)
	ui.Text("屏幕录制权限授权后，需要退出并重新打开喵译才会生效。").Style(caption)
	ui.Spacer()
	ui.Row().Style(obButtons).Children(func() {
		ui.Spacer()
		ui.Button("稍后配置").OnClick(func() { o.step.Set(1) })
		ui.PrimaryButton("继续").OnClick(func() { o.step.Set(1) })
	})
}

// providerKeyURL is where a key of the kind is made.
func providerKeyURL(kind string) string {
	switch kind {
	case kindWorkbuddy:
		return "https://www.workbuddy.cn/profile/keys"
	case kindDeepseek:
		return "https://platform.deepseek.com/api_keys"
	case kindQwen:
		return "https://bailian.console.aliyun.com/?tab=model#/api-key"
	case kindOpenRouter:
		return "https://openrouter.ai/settings/keys"
	case kindOpenAI:
		return "https://platform.openai.com/api-keys"
	case kindAnthropic:
		return "https://console.anthropic.com/settings/keys"
	case kindGemini:
		return "https://aistudio.google.com/app/apikey"
	}
	return ""
}

// providerBlurb is a line on what signing in to a kind means.
func providerBlurb(kind string) string {
	switch kind {
	case kindWorkbuddy:
		return "登录腾讯 WorkBuddy 账号，使用其内置的 DeepSeek、Kimi、GLM 等模型"
	case kindDeepseek:
		return "在 platform.deepseek.com 申请 API Key"
	case kindQwen:
		return "在阿里云百炼平台申请 API Key"
	case kindOpenRouter:
		return "一个 Key 使用各家模型，含可直接选用的免费模型"
	case kindOpenAI:
		return "在 platform.openai.com 申请 API Key"
	case kindAnthropic:
		return "在 console.anthropic.com 申请 API Key"
	case kindGemini:
		return "在 aistudio.google.com 申请 API Key"
	}
	return "填写一个 OpenAI 兼容接口的地址"
}

func (a *app) modelStep(o *onboarding) {
	ui.Text("配置模型").Style(obTitle)
	ui.Text("喵译使用你自己的 AI 服务，密钥只保存在系统钥匙串中。").Style(caption)
	ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text("地区").Style(caption)
		ui.Segmented(o.region, "中国大陆", "海外", "自定义").Label("地区")
	})
	ui.Watch(o.region.Get, func(r, prev int) {
		if r != prev {
			o.kind.Set(kindsOf(r)[0])
		}
	})
	ui.Dynamic(func() {
		idxs := kindsOf(o.region.Get())
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Wrap(true), s.Width(s.Fill)).Children(func() {
			for _, i := range idxs {
				i := i
				ui.Button(providerKinds[i].Name).Style(s.Dynamic(func() s.Attr {
					if o.kind.Get() == i {
						return provCardOn
					}
					return provCard
				})).OnClick(func() { o.kind.Set(i) })
			}
		})
	})
	// The hint is itself the link to the kind's key page when there is one.
	ui.Dynamic(func() {
		k := providerKinds[o.kind.Get()].Kind
		if u := providerKeyURL(k); u != "" {
			ui.Link(providerBlurb(k), u).Style(s.FontSize(12)).Label(providerBlurb(k))
		} else {
			ui.Text(providerBlurb(k)).Style(caption)
		}
	})

	kind := func() string { return providerKinds[o.kind.Get()].Kind }
	// The sign-in or key of the kind chosen.
	ui.Show(func() bool { return kind() == kindWorkbuddy }, func() { a.wbSignInView(o) })
	ui.Show(func() bool { return kind() == kindOpenRouter }, func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Show(o.loggingIn, func() {
				ui.Text("请在浏览器中完成授权…").Style(statusText)
				ui.Button("取消").Style(smallButton).OnClick(func() {
					if o.cancel != nil {
						o.cancel()
					}
				})
			}, func() {
				ui.Button("一键连接 OpenRouter（推荐）").OnClick(func() { a.onboardingORSignIn(o) })
			})
			ui.Text("或粘贴 Key：").Style(caption)
		})
	})
	ui.Show(func() bool { return kind() != kindWorkbuddy && kind() != kindCustom }, func() {
		ui.TextInput(o.key).Password(true).Placeholder("API Key").Label("API Key").Style(fieldStyle)
	})
	ui.Show(func() bool { return kind() == kindCustom }, func() {
		ui.TextInput(o.base).Placeholder("http://127.0.0.1:11434/v1").Label("接口地址").Style(fieldStyle)
		ui.TextInput(o.key).Password(true).Placeholder("API Key（没有可留空）").Label("API Key").Style(fieldStyle)
	})
	a.modelPicker(o.post, o.model, o.models, o.fetching, o.status, func() provider {
		return a.onboardingProvider(o)
	})
	ui.Text(o.status).Style(statusText)
	ui.Spacer()
	ui.Row().Style(obButtons).Children(func() {
		ui.Button("上一步").OnClick(func() { o.step.Set(0) }).Hidden(runtime.GOOS != "darwin")
		ui.Spacer()
		ui.Button("跳过").OnClick(func() { o.step.Set(2) })
		ui.PrimaryButton("继续").OnClick(func() {
			if err := a.saveOnboardingProvider(o); err != nil {
				o.status.Set(err.Error())
				return
			}
			o.step.Set(2)
		})
	})
}

// wbSignInView is the WorkBuddy sign-in of the guide: the login button or
// the account signed in, and the API key as another way in.
func (a *app) wbSignInView(o *onboarding) {
	ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Show(func() bool { return o.account.Get() != "" }, func() {
			ui.Text(func() string { return "已登录 · " + o.account.Get() }).Style(badge)
		}, func() {
			ui.Show(o.loggingIn, func() {
				ui.Text("请在浏览器中完成登录…").Style(statusText)
				ui.Button("取消").Style(smallButton).OnClick(func() {
					if o.cancel != nil {
						o.cancel()
					}
				})
			}, func() {
				ui.PrimaryButton("登录 WorkBuddy").OnClick(func() { a.onboardingSignIn(o) })
			})
		})
	})
	ui.Link("或者粘贴 API Key（在 workbuddy.cn/profile/keys 创建）→", wbKeysPage).Style(s.FontSize(12)).Label("在 workbuddy.cn 创建 API Key")
	ui.TextInput(o.key).Password(true).Placeholder("API Key（可选，代替登录）").Label("API Key").Style(fieldStyle)
}

// onboardingSignIn runs the browser sign-in of the guide's WorkBuddy
// provider, then lists its models.
// onboardingORSignIn connects OpenRouter in the guide: the browser flow
// fills the key field, which saving the step stores like a typed key.
func (a *app) onboardingORSignIn(o *onboarding) {
	if o.loggingIn.Peek() {
		return
	}
	o.loggingIn.Set(true)
	o.status.Set("")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	o.cancel = cancel
	post, openURL := o.post, o.openURL
	go func() {
		defer cancel()
		key, err := a.runOpenRouterSignIn(ctx, post, openURL)
		post(func() {
			o.loggingIn.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					o.status.Set("连接失败：" + err.Error())
				}
				return
			}
			o.key.Set(key)
			o.status.Set("已连接 OpenRouter，选择模型后继续")
		})
	}()
}

func (a *app) onboardingSignIn(o *onboarding) {
	if o.loggingIn.Peek() {
		return
	}
	o.loggingIn.Set(true)
	o.status.Set("")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	o.cancel = cancel
	post, openURL := o.post, o.openURL
	go func() {
		defer cancel()
		sess, err := a.signInWorkbuddy(ctx, post, openURL)
		post(func() {
			o.loggingIn.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					o.status.Set("登录失败：" + err.Error())
				}
				return
			}
			p := a.onboardingProvider(o)
			if err := a.saveSession(p, sess); err != nil {
				logAuthf("saveSession: %v", err)
				o.status.Set("保存登录信息失败：" + err.Error())
				return
			}
			logAuthf("saveSession: 完成")
			name := sess.Nickname
			if name == "" {
				name = "WorkBuddy 账号"
			}
			o.account.Set(name)
			a.fetchModels(post, o.model, o.models, o.fetching, o.status, p, true)
		})
	}()
}

// onboardingProvider is the provider the guide is configuring, as its
// fields stand.
func (a *app) onboardingProvider(o *onboarding) provider {
	k := providerKinds[o.kind.Peek()]
	base := k.BaseURL
	if k.Kind == kindCustom {
		if b := strings.TrimSpace(o.base.Peek()); b != "" {
			base = b
		}
	}
	return provider{ID: k.Kind, Kind: k.Kind, Name: k.Name, BaseURL: base, Model: strings.TrimSpace(o.model.Peek())}
}

// modelPicker is the model row of the guide and the settings: a manual
// input, a dropdown of the models fetched, and the fetch button.
func (a *app) modelPicker(post func(func()), model *ui.Signal[string], models *ui.Signal[[]modelOption], fetching *ui.Signal[bool], status *ui.Signal[string], p func() provider) {
	ui.Row().Style(settingRow).Children(func() {
		ui.TextInput(model).Placeholder("模型 ID").Label("模型").Style(s.Grow(1))
		ui.Button("获取模型列表").Style(smallButton).Disabled(fetching.Get).OnClick(func() {
			a.fetchModels(post, model, models, fetching, status, p(), false)
		})
	})
	ui.Show(func() bool { return len(models.Get()) > 0 }, func() {
		ui.Select(model, modelIDs(models)).Label("选择模型").Style(s.Width(s.Fill))
	})
}

// modelIDs are the ids of the models fetched. They are the options of the
// model dropdown, which writes its choice back as the model id, so they
// carry no decoration: OpenRouter's free ones are first and end in :free.
func modelIDs(models *ui.Signal[[]modelOption]) func() []string {
	return func() []string {
		out := make([]string, 0, len(models.Get()))
		for _, m := range models.Get() {
			out = append(out, m.ID)
		}
		return out
	}
}

// fetchModels lists the provider's models into the picker, picking a free
// one first where there is one.
func (a *app) fetchModels(post func(func()), model *ui.Signal[string], models *ui.Signal[[]modelOption], fetching *ui.Signal[bool], status *ui.Signal[string], p provider, silent bool) {
	if fetching.Peek() {
		return
	}
	fetching.Set(true)
	if !silent {
		status.Set("正在获取模型列表…")
	}
		go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := a.models(ctx, p)
		post(func() {
			fetching.Set(false)
			if err != nil {
				status.Set("获取模型列表失败：" + err.Error())
				return
			}
			models.Set(list)
			if model.Peek() == "" && len(list) > 0 {
				pick := list[0].ID
				for _, m := range list {
					if m.Free {
						pick = m.ID
						break
					}
				}
				model.Set(pick)
			}
			status.Set("找到 " + itoa(len(list)) + " 个模型")
		})
	}()
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

// saveOnboardingProvider keeps the provider of the guide as the default.
func (a *app) saveOnboardingProvider(o *onboarding) error {
	p := a.onboardingProvider(o)
	if err := validateBaseURL(p.BaseURL); err != nil {
		return err
	}
	key := strings.TrimSpace(o.key.Peek())
	if p.Model == "" {
		return errNoModel
	}
	switch a.authStateSaveable(p, key) {
	case "none":
		if p.Kind == kindWorkbuddy {
			return errors.New("请先登录 WorkBuddy 或填写 API Key")
		}
		return errNoAPIKey
	}
	if id := p.ID; true {
		if cur, ok := a.cfg.provider(a.cfg.TextProvider); ok && cur.Kind == p.Kind {
			p.ID = cur.ID
		} else {
			p.ID = id
		}
	}
	p.Name = a.uniqueName(p.Name, p.ID)
	if key != "" {
		if err := a.secrets.Set(p.secretKey(), []byte(key)); err != nil {
			return err
		}
	}
	return a.updateConfig(func(c *config) {
		if i := slices.IndexFunc(c.Providers, func(x provider) bool { return x.ID == p.ID }); i >= 0 {
			c.Providers[i] = p
		} else {
			c.Providers = append(c.Providers, p)
		}
		c.TextProvider, c.OCRProvider, c.TemplateProvider = p.ID, p.ID, p.ID
	})
}

// authStateSaveable is authState with a key typed but not saved yet.
func (a *app) authStateSaveable(p provider, key string) string {
	if key != "" {
		return "key"
	}
	return a.authState(p)
}

func (a *app) keysStep(o *onboarding) {
	ui.Text("快捷键说明").Style(obTitle)
	ui.Column().Style(group).Children(func() {
		for _, r := range [][2]string{
			{"唤出面板，有选中文字时自动翻译", keysText(a.cfg.PanelShortcut)},
			{"截图识别并翻译", keysText(a.cfg.OCRShortcut)},
			{"在面板里切换翻译 / 重排 / 截图 / 模板", "Tab"},
			{"执行 · 换行", "↵ · ⇧↵"},
			{"用结果替换原来选中的文字", ui.ShortcutText(ui.Cmd, ui.KeyEnter)},
			{"关闭面板", "Esc"},
		} {
			settingRowView(r[0], "", func() { ui.Text(r[1]).Style(badge) })
		}
	})
	ui.Text("快捷键可以在设置 › 通用里修改。").Style(caption)
	ui.Spacer()
	ui.Row().Style(obButtons).Children(func() {
		ui.Button("上一步").OnClick(func() { o.step.Set(1) })
		ui.Spacer()
		ui.Button("试一试").OnClick(func() { a.show() })
		ui.PrimaryButton("继续").OnClick(func() { o.step.Set(3) })
	})
}

func (a *app) doneStep(o *onboarding) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Width(s.Fill)).Children(func() {
		ui.Box().Style(s.Width(120), s.Height(120), s.Radius(28), s.Background(paleSky), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Image(mascot).Style(s.Width(88), s.Height(88))
		})
		ui.Text("一切就绪").Style(obTitle)
		ui.Text("喵译会待在菜单栏里。选中文字，按 " + keysText(a.cfg.PanelShortcut) + " 就能翻译。").Style(caption)
	})
	ui.Row().Style(obButtons).Children(func() {
		ui.Spacer()
		ui.PrimaryButton("开始使用").OnClick(func() {
			a.finishOnboarding()
			a.show()
		})
	})
}
