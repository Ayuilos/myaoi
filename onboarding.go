package main

import (
	"context"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	onboardWidth  = 620
	onboardHeight = 560
)

func onboardSteps() []string {
	return []string{locales.OnboardStepPermissions(), locales.OnboardStepModel(), locales.OnboardStepShortcuts(), locales.OnboardStepDone()}
}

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

	post    func(func())
	openURL func(string)
	cancel  context.CancelFunc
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
	if p, ok := a.config().Provider(a.config().TextProvider); ok {
		if i := slices.IndexFunc(providerKinds, func(k core.ProviderKind) bool { return k.Kind == p.Kind }); i >= 0 {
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
		Title:           locales.OnboardWindowTitle(appName()),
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
		if !a.config().Onboarded {
			_ = a.kernel.SetOnboarded(true)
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
	_ = a.kernel.SetOnboarded(true)
}

var (
	stepDot    = s.Of(s.FontSize(12), s.Padding(3, 10), s.Radius(999), s.TextColor(s.Palette.TextMuted))
	stepOn     = s.Of(stepDot, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	permCard   = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Width(s.Fill), s.Padding(12, 14), s.Radius(10), s.Background(s.Palette.Surface))
	obTitle    = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	obPage     = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 32, 16, 32), s.Gap(12))
	obButtons  = s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Width(s.Fill))
	provCard   = s.Of(s.Padding(7, 12), s.Radius(9), s.Gap(1), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1))
	provCardOn = s.Of(provCard, s.BorderColor(s.Palette.Accent), s.BorderWidth(2), s.Background(s.Palette.Accent.Alpha(0.12)))
)

func (a *app) onboardingView(o *onboarding) {
	c := ui.Current()
	o.post, o.openURL = c.Post, c.OpenURL
	applyTheme(a.config().Theme)
	// Permissions change in System Settings: look again while the guide is open.
	refresh := func() {
		if runtime.GOOS == "darwin" {
			o.axGranted.Set(a.desk.trusted())
			o.scrGranted.Set(a.screenAllowed())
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
			for i := range len(onboardSteps()) {
				i := i
				ui.Text(func() string { return onboardSteps()[i] }).Style(s.Dynamic(func() s.Attr {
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
			ui.Image(mascot()).Style(s.Width(48), s.Height(48))
		})
		ui.Column().Style(s.Gap(4), s.Grow(1)).Children(func() {
			ui.Text(locales.OnboardPermTitle).Style(obTitle)
			ui.Text(func() string { return locales.OnboardPermDesc(appName()) }).Style(caption)
		})
	})
	perm := func(title, note func() string, granted *ui.Signal[bool], p permissionflow.Permission) {
		ui.Row().Style(permCard).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Bold))
				ui.Text(note).Style(caption)
			})
			ui.Show(granted, func() { ui.Text(locales.GeneralPermGranted).Style(badge) }, func() {
				ui.Button(locales.OnboardPermBtn).Style(smallButton).OnClick(func() {
					a.guidePermission(p)
				})
			})
		})
	}
	perm(locales.GeneralPermAxTitle, locales.GeneralPermAxNote, o.axGranted, permissionflow.Accessibility)
	perm(locales.GeneralPermScrTitle, locales.GeneralPermScrNote, o.scrGranted, permissionflow.ScreenRecording)
	ui.Text(func() string { return locales.OnboardPermScrRestart(appName()) }).Style(caption)
	ui.Spacer()
	ui.Row().Style(obButtons).Children(func() {
		ui.Spacer()
		ui.Button(locales.OnboardLater).OnClick(func() { o.step.Set(1) })
		ui.PrimaryButton(locales.OnboardContinue).OnClick(func() { o.step.Set(1) })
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
		return locales.OnboardBlurbWorkbuddy()
	case kindDeepseek:
		return locales.OnboardBlurbDeepseek()
	case kindQwen:
		return locales.OnboardBlurbQwen()
	case kindOpenRouter:
		return locales.OnboardBlurbOpenRouter()
	case kindOpenAI:
		return locales.OnboardBlurbOpenAI()
	case kindAnthropic:
		return locales.OnboardBlurbAnthropic()
	case kindGemini:
		return locales.OnboardBlurbGemini()
	}
	return locales.OnboardBlurbCustom()
}

func (a *app) modelStep(o *onboarding) {
	c := ui.Current()
	ui.Text(locales.OnboardStepModel).Style(obTitle)
	ui.Text(func() string { return locales.OnboardModelDesc(appName()) }).Style(caption)
	ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(locales.OnboardRegion).Style(caption)
		ui.Dynamic(func() {
			_ = c.Locale()
			ui.Segmented(o.region, locales.GroupCN(), locales.GroupGlobal(), locales.GroupCustom()).Label(locales.OnboardRegion())
		})
	})
	ui.Watch(o.region.Get, func(r, prev int) {
		if r != prev {
			o.kind.Set(kindsOf(r)[0])
		}
	})
	ui.Dynamic(func() {
		_ = c.Locale()
		idxs := kindsOf(o.region.Get())
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Wrap(true), s.Width(s.Fill)).Children(func() {
			for _, i := range idxs {
				i := i
				ui.Button(localizedKindName(providerKinds[i].Kind)).Style(s.Dynamic(func() s.Attr {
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
		_ = c.Locale()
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
				ui.Text(locales.ProvidersBrowserAuthWait).Style(statusText)
				ui.Button(locales.ProvidersCancel).Style(smallButton).OnClick(func() {
					if o.cancel != nil {
						o.cancel()
					}
				})
			}, func() {
				ui.Button(locales.ProvidersORConnectRec).OnClick(func() { a.onboardingORSignIn(o) })
			})
			ui.Text(locales.OnboardOrPasteKey).Style(caption)
		})
	})
	ui.Show(func() bool { return kind() != kindWorkbuddy && kind() != kindCustom }, func() {
		ui.TextInput(o.key).Password(true).Placeholder("API Key").Label("API Key").Style(fieldStyle)
	})
	ui.Show(func() bool { return kind() == kindCustom }, func() {
		ui.TextInput(o.base).Placeholder("http://127.0.0.1:11434/v1").Label(locales.ProvidersBaseURL()).Style(fieldStyle)
		ui.TextInput(o.key).Password(true).Placeholder(locales.ProvidersKeyOptionalPlaceholder).Label("API Key").Style(fieldStyle)
	})
	a.modelPicker(o.post, o.model, o.models, o.fetching, o.status, func() provider {
		return a.onboardingProvider(o)
	}, func() string { return strings.TrimSpace(o.key.Peek()) })
	ui.Text(o.status).Style(statusText)
	ui.Spacer()
	ui.Row().Style(obButtons).Children(func() {
		ui.Button(locales.OnboardPrev).OnClick(func() { o.step.Set(0) }).Hidden(runtime.GOOS != "darwin")
		ui.Spacer()
		ui.Button(locales.OnboardSkip).OnClick(func() { o.step.Set(2) })
		ui.PrimaryButton(locales.OnboardContinue).OnClick(func() {
			if err := a.saveOnboardingProvider(o); err != nil {
				o.status.Set(localizeCoreError(err))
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
			ui.Text(func() string { return locales.ProvidersSignedInAs(o.account.Get()) }).Style(badge)
		}, func() {
			ui.Show(o.loggingIn, func() {
				ui.Text(locales.ProvidersWaitBrowserLogin).Style(statusText)
				ui.Button(locales.ProvidersCancel).Style(smallButton).OnClick(func() {
					if o.cancel != nil {
						o.cancel()
					}
				})
			}, func() {
				ui.PrimaryButton(locales.ProvidersSignInWB).OnClick(func() { a.onboardingSignIn(o) })
			})
		})
	})
	ui.Link(locales.OnboardWBKeyLink(), wbKeysPage).Style(s.FontSize(12)).Label(locales.OnboardWBKeyLinkLabel())
	ui.TextInput(o.key).Password(true).Placeholder(locales.OnboardWBKeyPlaceholder).Label("API Key").Style(fieldStyle)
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
		key, err := a.kernel.ConnectOpenRouter(ctx, "", func(u string) { post(func() { openURL(u) }) })
		post(func() {
			o.loggingIn.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					o.status.Set(locales.ProvidersConnectFailed(localizeCoreError(err)))
				}
				return
			}
			o.key.Set(key)
			o.status.Set(locales.OnboardORConnected())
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
	provider := a.onboardingProvider(o)
	go func() {
		defer cancel()
		account, err := a.kernel.SignInWorkBuddy(ctx, provider, func(u string) { post(func() { openURL(u) }) })
		post(func() {
			o.loggingIn.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					o.status.Set(locales.ProvidersSignInFailed(localizeCoreError(err)))
				}
				return
			}
			name := account
			if name == "" {
				name = locales.ProvidersWBDefaultAccount()
			}
			o.account.Set(name)
			a.fetchModels(post, o.model, o.models, o.fetching, o.status, provider, true)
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
func (a *app) modelPicker(post func(func()), model *ui.Signal[string], models *ui.Signal[[]modelOption], fetching *ui.Signal[bool], status *ui.Signal[string], p func() provider, key func() string) {
	ui.Row().Style(settingRow).Children(func() {
		ui.TextInput(model).Placeholder(locales.ProvidersModelPlaceholder).Label(locales.ProvidersModelLabel()).Style(s.Grow(1))
		ui.Button(locales.ProvidersFetchModelsBtn).Style(smallButton).Disabled(fetching.Get).OnClick(func() {
			a.fetchModels(post, model, models, fetching, status, p(), false, key())
		})
	})
	ui.Show(func() bool { return len(models.Get()) > 0 }, func() {
		ui.Select(model, modelIDs(models)).Label(locales.ProvidersSelectModelLabel()).Style(s.Width(s.Fill))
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
func (a *app) fetchModels(post func(func()), model *ui.Signal[string], models *ui.Signal[[]modelOption], fetching *ui.Signal[bool], status *ui.Signal[string], p provider, silent bool, keys ...string) {
	if fetching.Peek() {
		return
	}
	fetching.Set(true)
	if !silent {
		status.Set(locales.ProvidersFetchingModels())
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		key := ""
		if len(keys) > 0 {
			key = keys[0]
		}
		list, err := a.kernel.ListDraftModels(ctx, p, key)
		post(func() {
			fetching.Set(false)
			if err != nil {
				status.Set(locales.ProvidersFetchFailed(localizeCoreError(err)))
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
			status.Set(locales.ProvidersModelsFound(len(list)))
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
	_, err := a.kernel.SaveOnboardingProvider(p, strings.TrimSpace(o.key.Peek()))
	return err
}

func (a *app) keysStep(o *onboarding) {
	ui.Text(locales.OnboardKeysTitle).Style(obTitle)
	cfg := a.config()
	flows := localizeFlows(core.AllFlows(cfg.Flows, cfg.Templates))
	panelLabel := locales.OnboardKeySummon()
	if cfg.PanelShortcutFlowID != "" {
		if n := flowNameByID(flows, cfg.PanelShortcutFlowID); n != "" {
			panelLabel = n
		}
	}
	ocrLabel := locales.TrayScreenshotOCR()
	if cfg.OCRShortcutFlowID != "" {
		if n := flowNameByID(flows, cfg.OCRShortcutFlowID); n != "" {
			ocrLabel = n
		}
	}
	slotCount := len(cfg.PanelSlots)
	if slotCount == 0 {
		slotCount = len(core.DefaultPanelSlots())
	}
	ui.Column().Style(group).Children(func() {
		for _, r := range [][2]string{
			{panelLabel, keysText(cfg.PanelShortcut)},
			{ocrLabel, keysText(cfg.OCRShortcut)},
			{locales.OnboardKeySwitch(), "Tab · " + cmdModeRangeText(slotCount)},
			{locales.OnboardKeyRunNewline(), "↵ · ⇧↵"},
			{locales.OnboardKeyReplace(), ui.ShortcutText(ui.Cmd, ui.KeyEnter)},
			{locales.OnboardKeyClose(), "Esc"},
		} {
			settingRowView(r[0], "", func() { ui.Text(r[1]).Style(badge) })
		}
	})
	ui.Text(locales.OnboardKeysHint).Style(caption)
	ui.Spacer()
	ui.Row().Style(obButtons).Children(func() {
		ui.Button(locales.OnboardPrev).OnClick(func() { o.step.Set(1) })
		ui.Spacer()
		ui.Button(locales.OnboardTryIt).OnClick(func() { a.show() })
		ui.PrimaryButton(locales.OnboardContinue).OnClick(func() { o.step.Set(3) })
	})
}

func (a *app) doneStep(o *onboarding) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Width(s.Fill)).Children(func() {
		ui.Box().Style(s.Width(120), s.Height(120), s.Radius(28), s.Background(paleSky), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Image(mascot()).Style(s.Width(88), s.Height(88))
		})
		ui.Text(locales.OnboardDoneTitle).Style(obTitle)
		ui.Text(func() string { return locales.OnboardDoneDesc(appName(), keysText(a.config().PanelShortcut)) }).Style(caption)
	})
	ui.Row().Style(obButtons).Children(func() {
		ui.Spacer()
		ui.PrimaryButton(locales.OnboardStartUsing).OnClick(func() {
			a.finishOnboarding()
			a.show()
		})
	})
}
