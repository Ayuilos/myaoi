package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/permissionflow"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const (
	settingsWidth  = 800
	settingsHeight = 540
)

// Tabs of the settings window.
const (
	tabGeneral = iota
	tabPanelSlots
	tabProviders
	tabTemplates
	tabAppearance
	tabShortcuts
	tabAdvanced
	tabAbout
)

func tabLabels() []string {
	return []string{
		locales.SettingsTabGeneral(),
		locales.SettingsTabPanelSlots(),
		locales.SettingsTabProviders(),
		locales.SettingsTabFlows(),
		locales.SettingsTabAppearance(),
		locales.SettingsTabShortcuts(),
		locales.SettingsTabAdvanced(),
		locales.SettingsTabAbout(appName()),
	}
}

var tabIcons = []*ui.SVG{
	iconSliders,
	iconLayoutGrid,
	iconServer,
	iconWorkflow,
	iconPalette,
	iconKeyboard,
	iconShield,
	iconInfo,
}

var (
	sidebar         = s.Of(s.MinWidth(190), s.MaxWidth(240), s.NoShrink(true), s.Height(s.Fill), s.Padding(16, 10), s.Gap(4), s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border))
	sideBrand       = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(4, 8, 14, 8))
	sideItem        = s.Of(s.Width(s.Fill), s.Height(32), s.Justify(s.Start), s.Align(s.Center), s.Gap(8), s.Padding(0, 10), s.Radius(8), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	sideItemOn      = s.Of(sideItem, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.FontWeight(s.Semibold), s.Hover(s.Background(s.Palette.AccentHover), s.TextColor(s.Palette.AccentText)), pillShadow)
	sideDot         = s.Of(s.Width(7), s.Height(7), s.Radius(999), s.Background(s.Palette.Accent), s.NoShrink(true))
	sideDotOn       = s.Of(s.Width(7), s.Height(7), s.Radius(999), s.Background(s.Palette.AccentText), s.NoShrink(true))
	sideDotWarn     = s.Of(s.Width(7), s.Height(7), s.Radius(999), s.Background(s.Palette.Warning), s.NoShrink(true))
	sideTaskPill    = s.Of(s.Padding(1, 6), s.Radius(999), s.FontSize(10), s.FontWeight(s.Semibold), s.Background(s.Palette.Accent.Alpha(0.14)), s.TextColor(s.Palette.Accent), s.NoShrink(true))
	sideTaskPillOn  = s.Of(s.Padding(1, 6), s.Radius(999), s.FontSize(10), s.FontWeight(s.Semibold), s.Background(s.LightDark(kakiDarkInk.Alpha(0.16), kakiDarkInk.Alpha(0.14))), s.TextColor(s.Palette.AccentText), s.NoShrink(true))
	sideBgTaskCard  = s.Of(s.Width(s.Fill), s.Padding(8, 10), s.Radius(10), s.Gap(5), s.Align(s.Start), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Accent.Alpha(0.35)), s.BorderWidth(1), s.Hover(s.Background(s.Palette.SurfaceHover)))
	content         = s.Of(s.Grow(1), s.Height(s.Fill), s.Width(0))
	contentInner    = s.Of(s.Padding(22, 26), s.Gap(14), s.Width(s.Fill))
	pageTitle       = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	sectionTitle    = s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.Margin(6, 0, 0, 0))
	sectionHeadRow  = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Margin(6, 0, 0, 0), s.Width(s.Fill))
	sectionHeadText = s.Of(s.FontSize(13), s.FontWeight(s.Bold))
	dangerHeadText  = s.Of(sectionHeadText, s.TextColor(s.Palette.Danger))
	group               = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Radius(12), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), cardShadow, s.Gap(10))
	cautionGroup        = s.Of(group, s.Background(s.Palette.Warning.Alpha(0.07)), s.BorderColor(s.Palette.Warning.Alpha(0.32)), s.BorderWidth(1))
	ocrEngineWarnBanner = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Width(s.Fill), s.Padding(7, 10), s.Radius(12), s.Background(s.Palette.Warning.Alpha(0.08)), s.BorderColor(s.Palette.Warning.Alpha(0.32)), s.BorderWidth(1))
	dangerZone      = s.Of(s.Width(s.Fill), s.Padding(14, 16), s.Radius(12), s.Background(s.Palette.Danger.Alpha(0.06)), s.BorderColor(s.Palette.Danger.Alpha(0.36)), s.BorderWidth(1), s.Gap(12))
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
	dangerBtnText   = s.Of(smallButton, s.TextColor(s.Palette.Danger), s.BorderColor(s.Palette.Danger.Alpha(0.4)), s.Hover(s.Background(s.Palette.Danger.Alpha(0.08))), s.Pressed(s.Background(s.Palette.Danger.Alpha(0.16))))
	dangerBtnSolid  = s.Of(smallButton, s.Background(s.Palette.Danger), s.BorderColor(s.Transparent), s.TextColor(s.RGB(255, 255, 255)), s.Hover(s.Background(dangerHover), s.TextColor(s.RGB(255, 255, 255))), s.Pressed(s.Background(dangerPressed), s.TextColor(s.RGB(255, 255, 255))))
	statusText      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	cardStyle       = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Radius(11), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), cardShadow, s.Gap(6))
	cardOn          = s.Of(cardStyle, s.BorderColor(s.Palette.Accent), s.BorderWidth(2))
)

// settingsState is the state of the settings window, made as it opens.
type settingsState struct {
	tab         *ui.Signal[int]
	status      *ui.Signal[string]
	statusErr   *ui.Signal[bool]
	loginStatus *ui.Signal[string]

	panelKeys, ocrKeys       *ui.Signal[ui.KeyShortcut]
	trigger, clip, login     *ui.Signal[bool]
	axGranted, scrGranted    *ui.Signal[bool]
	customTargetLangs        *ui.Signal[[]string]
	customTargetEntry        *ui.Signal[string]
	customTargetErr          *ui.Signal[string]
	panelSlots               *ui.Signal[[]core.PanelSlot]
	panelTarget              *ui.Signal[string]
	ocrTarget                *ui.Signal[string]
	panelTargetLabel         *ui.Signal[string]
	ocrTargetLabel           *ui.Signal[string]
	syncingShortcuts         bool
	slotSelected             *ui.Signal[string]
	slotLoadedID             string
	slotDragID               *ui.Signal[string]
	slotDragDX               *ui.Signal[float32]
	slotEls                  map[string]ui.Element
	slotPressID              string
	slotPressStartX          float32
	slotDragAnchorX          float32
	slotDragDirty            bool
	slotName                 *ui.Signal[string]
	slotKind                 *ui.Signal[int]
	slotFlow                 *ui.Signal[string]
	slotOCRSwap              *ui.Signal[bool]
	slotsStatus              *ui.Signal[string]
	slotsStatusErr           *ui.Signal[bool]
	slotConfirmReset         *ui.Signal[bool]
	slotCanUndo              *ui.Signal[bool]
	slotUndoBackup           []core.PanelSlot
	blockEntry               *ui.Signal[string]
	blocklist                *ui.Signal[[]string]
	blockPickerOpen          *ui.Signal[bool]
	blockManualOpen          *ui.Signal[bool]
	blockSearch              *ui.Signal[string]
	discoveredApps           *ui.Signal[[]desktopApp]
	appIconTick              *ui.Signal[int]
	appsLoaded               bool
	histEnabled              *ui.Signal[bool]
	histSaveShot             *ui.Signal[bool]
	histRetDays              *ui.Signal[int]
	histMaxEntries           *ui.Signal[int]
	histCount                *ui.Signal[int]
	histConfirmClear         *ui.Signal[bool]
	histStatus               *ui.Signal[string]
	syncingHistory           bool
	privMaskEnabled          *ui.Signal[bool]
	privMaskSecrets          *ui.Signal[bool]
	privMaskPersonal         *ui.Signal[bool]
	privMaskWords            *ui.Signal[string]
	privMaskAllow            *ui.Signal[string]
	privPreviewOpen          *ui.Signal[bool]
	privPreviewInput         *ui.Signal[string]
	privRulesStatus          *ui.Signal[string]
	privWordsSynced          string
	privAllowSynced          string
	syncingPrivacy           bool
	ocrEngine, theme, fontSz *ui.Signal[int]
	appearanceSubTab         *ui.Signal[int]
	themePreset              *ui.Signal[string]
	customThemes             *ui.Signal[[]core.CustomTheme]
	customAccentHex          *ui.Signal[string]
	customThemeName          *ui.Signal[string]
	themeNotice              *ui.Signal[string]
	themeNoticeErr           *ui.Signal[bool]
	aiThemePrompt            *ui.Signal[string]
	aiThemeBusy              *ui.Signal[bool]
	aiThemeStatus            *ui.Signal[string]
	aiThemeStatusErr         *ui.Signal[bool]
	aiThemeDraft             *ui.Signal[*core.ThemeDraft]
	aiThemeRevertSnap        *core.Config
	aiThemeCancel            context.CancelFunc
	aiThemeGen               int
	glassMatIdx              *ui.Signal[int]
	glassFrostIdx            *ui.Signal[int]
	winOpacity               *ui.Signal[float64]
	fontFamIdx               *ui.Signal[int]
	customFontFam            *ui.Signal[string]
	radiusIdx                *ui.Signal[int]
	densityIdx               *ui.Signal[int]
	panelWidthIdx            *ui.Signal[int]
	motionIdx                *ui.Signal[int]
	trayStyleIdx             *ui.Signal[int]
	syncingAppearance        bool
	diMode                   *ui.Signal[int]
	diAlwaysShow             *ui.Signal[bool]
	diEnabled                *ui.Signal[bool]
	uiChosenLocale           *ui.Signal[string]
	userLocalePacks          *ui.Signal[[]userLocalePackInfo]
	aiLocaleInput            *ui.Signal[string]
	aiLocaleTargetName       *ui.Signal[string]
	aiLocaleBusy             *ui.Signal[bool]
	aiLocaleStatus           *ui.Signal[string]
	aiLocaleStatusErr        *ui.Signal[bool]
	aiLocaleProgress         *ui.Signal[float32]
	restartBannerDismissed   *ui.Signal[bool]
	autoCheckUpdates         *ui.Signal[bool]
	autoDownloadUpdates      *ui.Signal[bool]
	betaUpdates              *ui.Signal[bool]
	availableUpdate          *ui.Signal[string]
	manualCopied             *ui.Signal[bool]

	providers                              *ui.Signal[[]core.ProviderStatus]
	editing                                *ui.Signal[string]
	editingNew                             *ui.Signal[bool]
	pKind                                  *ui.Signal[string]
	pName, pBase, pModel, pKey, pCatalogID *ui.Signal[string]
	origKind, origName, origBase, origMod  *ui.Signal[string]
	origCatalogID                          *ui.Signal[string]
	pHasKey                                *ui.Signal[bool]
	pCatalogOpen                           *ui.Signal[bool]
	pCatalogQuery                          *ui.Signal[string]
	pCatalogHits                           *ui.Signal[[]catalogProvider]
	pCatalogBusy                           *ui.Signal[bool]
	pCatalogStarted                        bool
	localGateways                          *ui.Signal[[]localGateway]
	providersDiscoveryStarted              bool
	modelList                              *ui.Signal[[]modelOption]
	providerModels                         *ui.Signal[map[string][]modelOption]
	pStatus                                *ui.Signal[string]
	pStatusErr                             *ui.Signal[bool]
	providersNotice                        *ui.Signal[string]
	confirmDelete                          *ui.Signal[bool]
	testingProvider                        *ui.Signal[bool]
	pendingSwitchID                        *ui.Signal[string]
	wbAccount                              *ui.Signal[string]
	cgCallbackFallback                     *ui.Signal[bool]
	cgCallbackURL                          *ui.Signal[string]
	cgCallbackCh                           chan string
	loggingIn                              *ui.Signal[bool]
	fetchingModels                         *ui.Signal[bool]
	orConnecting                           *ui.Signal[bool]
	loginCancel                            context.CancelFunc
	orCancel                               context.CancelFunc
	fetchCancel                            context.CancelFunc
	testCancel                             context.CancelFunc
	fetchGen                               int
	testGen                                int
	loginGen                               int
	sceneText, sceneOCR, sceneTpl          *ui.Signal[string]
	sceneTextModel, sceneOCRModel          *ui.Signal[string]
	sceneTplModel                          *ui.Signal[string]
	ttsEngine                              *ui.Signal[int]
	sceneTTS                               *ui.Signal[string]
	sceneTTSModel                          *ui.Signal[string]
	ttsSystemVoice                         *ui.Signal[string]
	ttsAIVoice                             *ui.Signal[string]
	ttsRateIdx                             *ui.Signal[int]
	ttsAutoIdx                             *ui.Signal[int]
	ttsCacheAudio                          *ui.Signal[bool]
	ttsCacheFiles                          *ui.Signal[int]
	ttsCacheBytes                          *ui.Signal[int64]
	ttsPreviewing                          *ui.Signal[bool]
	ttsModels                              *ui.Signal[map[string][]core.TTSModelInfo]
	ttsFetching                            *ui.Signal[string]
	systemVoices                           []systemVoiceInfo
	syncingTTS                             bool
	ocrProtocol                            *ui.Signal[string]
	ocrPullCopied                          *ui.Signal[bool]
	ocrPullCopyGen                         int
	sceneFetching                          *ui.Signal[string]
	sceneStatus                            *ui.Signal[string]
	sceneStatusErr                         *ui.Signal[bool]
	pLoadingEditor                         bool
	syncingScenes                          bool

	tplFilter                    *ui.Signal[int]
	tplQuery                     *ui.Signal[string]
	tplEditing                   *ui.Signal[string]
	tName, tDesc, tPrompt, tProv *ui.Signal[string]
	tBuiltin                     *ui.Signal[bool]
	aiComposeMode, aiPanelOpen   *ui.Signal[bool]
	aiAsk, tryInput, tryOutput   *ui.Signal[string]
	aiBusy, tryBusy              *ui.Signal[bool]
	aiStatus                     *ui.Signal[string]
	aiStatusErr                  *ui.Signal[bool]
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
	extHistMode      *ui.Signal[int]
	extAllowLayout   *ui.Signal[bool]
	extAllowElevated *ui.Signal[bool]
	extAllowDesktop  *ui.Signal[bool]
	syncingExtPerms  bool
	fInput           *ui.Signal[int]
	fStages          *ui.Signal[[]*stageDraft]
	fNextKey         int
	fTriggerOpen     *ui.Signal[bool]
	fTriggerAppIDs   *ui.Signal[string]
	fTriggerAppNames *ui.Signal[string]
	fAllowExtTrigger *ui.Signal[bool]
	draftID          string
	draftGen         int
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
	chosenLoc := ""
	if a.chosenLocale != nil {
		chosenLoc = a.chosenLocale()
	}
	flows := localizeFlows(snap.Flows)
	autoChk := true
	if a.autoChecks != nil {
		autoChk = a.autoChecks()
	}
	autoDl := false
	if a.autoDownloads != nil {
		autoDl = a.autoDownloads()
	}
	availVer := ""
	if a.availableUpdate != nil {
		availVer = a.availableUpdate()
	}
	job := a.snapshotLocaleJob()
	initInput := ""
	if job.Busy && job.Tag != "" {
		initInput = job.Tag
	}
	st := &settingsState{
		tab: ui.NewSignal(tabGeneral), status: ui.NewSignal(""), statusErr: ui.NewSignal(false), loginStatus: ui.NewSignal(""),
		panelKeys: ui.NewSignal(ks(cfg.PanelShortcut)), ocrKeys: ui.NewSignal(ks(cfg.OCRShortcut)),
		panelTarget: ui.NewSignal(cfg.PanelShortcutFlowID), ocrTarget: ui.NewSignal(cfg.OCRShortcutFlowID),
		panelTargetLabel: ui.NewSignal(shortcutTargetDisplayLabel(cfg.PanelShortcutFlowID, flows, cfg.PanelSlots, false)),
		ocrTargetLabel:   ui.NewSignal(shortcutTargetDisplayLabel(cfg.OCRShortcutFlowID, flows, cfg.PanelSlots, true)),
		trigger:          ui.NewSignal(cfg.SelectionTrigger), clip: ui.NewSignal(cfg.ClipboardFallback), login: ui.NewSignal(a.openAtLogin()),
		axGranted: ui.NewSignal(a.desk.trusted()), scrGranted: ui.NewSignal(a.screenAllowed()),
		customTargetLangs: ui.NewSignalFunc(append([]string(nil), cfg.CustomTargetLanguages...), slices.Equal),
		customTargetEntry: ui.NewSignal(""),
		customTargetErr:   ui.NewSignal(""),
		panelSlots:        ui.NewSignalFunc(append([]core.PanelSlot(nil), cfg.PanelSlots...), slices.Equal),
		slotSelected:      ui.NewSignal(""),
		slotDragID:        ui.NewSignal(""),
		slotDragDX:        ui.NewSignal[float32](0),
		slotEls:           map[string]ui.Element{},
		slotName:          ui.NewSignal(""),
		slotKind:          ui.NewSignal(0),
		slotFlow:          ui.NewSignal(""),
		slotOCRSwap:       ui.NewSignal(false),
		slotsStatus:       ui.NewSignal(""),
		slotsStatusErr:    ui.NewSignal(false),
		slotConfirmReset:  ui.NewSignal(false),
		slotCanUndo:       ui.NewSignal(false),
		blockEntry:        ui.NewSignal(""), blocklist: ui.NewSignalFunc(cfg.Blocklist, slices.Equal),
		blockPickerOpen:  ui.NewSignal(false),
		blockManualOpen:  ui.NewSignal(false),
		blockSearch:      ui.NewSignal(""),
		discoveredApps:   ui.NewSignalFunc[[]desktopApp](nil, slices.Equal),
		appIconTick:      ui.NewSignal(0),
		histEnabled:      ui.NewSignal(!cfg.HistoryPaused),
		histSaveShot:     ui.NewSignal(cfg.HistorySaveScreenshots),
		histRetDays:      ui.NewSignal(cfg.HistorySettings().RetentionDays),
		histMaxEntries:   ui.NewSignal(cfg.HistorySettings().MaxEntries),
		histCount:        ui.NewSignal(a.kernel.HistoryStats().TotalAll),
		histConfirmClear: ui.NewSignal(false),
		histStatus:       ui.NewSignal(""),
		privMaskEnabled:  ui.NewSignal(cfg.PrivacyMaskSettings().Enabled),
		privMaskSecrets:  ui.NewSignal(cfg.PrivacyMaskSettings().Secrets),
		privMaskPersonal: ui.NewSignal(cfg.PrivacyMaskSettings().Personal),
		privMaskWords:    ui.NewSignal(strings.Join(cfg.PrivacyMaskSettings().Words, ", ")),
		privMaskAllow:    ui.NewSignal(strings.Join(cfg.PrivacyMaskSettings().Allow, ", ")),
		privPreviewOpen:  ui.NewSignal(false),
		privPreviewInput: ui.NewSignal(""),
		privRulesStatus:  ui.NewSignal(""),
		privWordsSynced:  strings.Join(cfg.PrivacyMaskSettings().Words, ", "),
		privAllowSynced:  strings.Join(cfg.PrivacyMaskSettings().Allow, ", "),
		ocrEngine:        ui.NewSignal(map[bool]int{true: 1, false: 0}[cfg.OCREngine == ocrAI]),
		theme:            ui.NewSignal(cfg.Theme), fontSz: ui.NewSignal(cfg.FontSize),
		appearanceSubTab: ui.NewSignal(map[bool]int{true: 2, false: 0}[job.Busy]),
		themePreset:      ui.NewSignal(cfg.ThemePreset),
		customThemes:     ui.NewSignalFunc(append([]core.CustomTheme(nil), cfg.CustomThemes...), slices.Equal),
		customAccentHex:  ui.NewSignal(func() string {
			if cfg.CustomAccent != "" {
				return cfg.CustomAccent
			}
			return core.ResolveActiveTheme(cfg).Light.Accent
		}()),
		customThemeName:  ui.NewSignal(""),
		themeNotice:      ui.NewSignal(""),
		themeNoticeErr:   ui.NewSignal(false),
		aiThemePrompt:    ui.NewSignal(""),
		aiThemeBusy:      ui.NewSignal(false),
		aiThemeStatus:    ui.NewSignal(""),
		aiThemeStatusErr: ui.NewSignal(false),
		aiThemeDraft:     ui.NewSignal[*core.ThemeDraft](nil),
		glassMatIdx:      ui.NewSignal(glassMaterialIndex(runtime.GOOS, cfg.GlassMaterial)),
		glassFrostIdx:    ui.NewSignal(glassFrostIndex(cfg.GlassFrost)),
		winOpacity:       ui.NewSignal(core.NormalizeWindowOpacity(cfg.WindowOpacity)),
		fontFamIdx:       ui.NewSignal(fontFamilyIndex(cfg.FontFamily)),
		customFontFam:    ui.NewSignal(func() string {
			if fontFamilyIndex(cfg.FontFamily) == 3 {
				return cfg.FontFamily
			}
			return ""
		}()),
		radiusIdx:        ui.NewSignal(cornerRadiusIndex(cfg.CornerRadius)),
		densityIdx:       ui.NewSignal(uiDensityIndex(cfg.UIDensity)),
		panelWidthIdx:    ui.NewSignal(panelWidthIndex(cfg.PanelWidthMode)),
		motionIdx:        ui.NewSignal(motionStyleIndex(cfg.MotionStyle)),
		trayStyleIdx:     ui.NewSignal(trayStyleIndex(cfg.TrayIconStyle)),
		diMode:           ui.NewSignal(dynamicIslandModeIndex(cfg.DynamicIslandMode)),
		diAlwaysShow:     ui.NewSignal(cfg.DynamicIslandAlwaysShow),
		diEnabled:        ui.NewSignal(core.NormalizeDynamicIslandMode(cfg.DynamicIslandMode) != core.DynamicIslandModeOff),
		uiChosenLocale:         ui.NewSignal(chosenLoc),
		userLocalePacks:        ui.NewSignalFunc(listUserLocalePacks(a.dataDir, a.snapshotPendingLocaleRestart()), slices.Equal),
		aiLocaleInput:          ui.NewSignal(initInput),
		aiLocaleTargetName:     ui.NewSignal(job.Name),
		aiLocaleBusy:           ui.NewSignal(job.Busy),
		aiLocaleStatus:         ui.NewSignal(job.Status),
		aiLocaleStatusErr:      ui.NewSignal(job.StatusErr),
		aiLocaleProgress:       ui.NewSignal(localeJobRatio(job)),
		restartBannerDismissed: ui.NewSignal(false),
		autoCheckUpdates:       ui.NewSignal(autoChk),
		autoDownloadUpdates:    ui.NewSignal(autoDl),
		betaUpdates:            ui.NewSignal(cfg.BetaUpdates),
		availableUpdate:        ui.NewSignal(availVer),
		manualCopied:           ui.NewSignal(false),

		providers:     ui.NewSignalFunc(snap.Providers, func(x, y []core.ProviderStatus) bool { return slices.Equal(x, y) }),
		editing:       ui.NewSignal(""),
		editingNew:    ui.NewSignal(false),
		pKind:         ui.NewSignal(""),
		pName:         ui.NewSignal(""),
		pBase:         ui.NewSignal(""),
		pModel:        ui.NewSignal(""),
		pKey:          ui.NewSignal(""),
		pCatalogID:    ui.NewSignal(""),
		origKind:      ui.NewSignal(""),
		origName:      ui.NewSignal(""),
		origBase:      ui.NewSignal(""),
		origMod:       ui.NewSignal(""),
		origCatalogID: ui.NewSignal(""),
		pHasKey:       ui.NewSignal(false),
		pCatalogOpen:  ui.NewSignal(false),
		pCatalogQuery: ui.NewSignal(""),
		pCatalogHits:  ui.NewSignalFunc[[]catalogProvider](nil, nil),
		pCatalogBusy:  ui.NewSignal(false),
		localGateways: ui.NewSignalFunc[[]localGateway](nil, func(x, y []localGateway) bool {
			if len(x) != len(y) {
				return false
			}
			for i := range x {
				if x[i].ID != y[i].ID || x[i].BaseURL != y[i].BaseURL || len(x[i].Models) != len(y[i].Models) {
					return false
				}
			}
			return true
		}),
		modelList:       ui.NewSignalFunc[[]modelOption](nil, slices.Equal),
		providerModels:  ui.NewSignalFunc(map[string][]modelOption{}, nil),
		pStatus:         ui.NewSignal(""),
		pStatusErr:      ui.NewSignal(false),
		providersNotice: ui.NewSignal(""),
		confirmDelete:   ui.NewSignal(false),
		testingProvider: ui.NewSignal(false),
		pendingSwitchID: ui.NewSignal(""),
		wbAccount:          ui.NewSignal(""),
		cgCallbackFallback: ui.NewSignal(false),
		cgCallbackURL:      ui.NewSignal(""),
		loggingIn:          ui.NewSignal(false),
		fetchingModels:  ui.NewSignal(false),
		orConnecting:    ui.NewSignal(false),
		sceneTextModel:  ui.NewSignal(cfg.TextModel),
		sceneOCRModel:   ui.NewSignal(cfg.OCRModel),
		sceneTplModel:   ui.NewSignal(cfg.TemplateModel),
		ttsEngine:       ui.NewSignal(map[bool]int{true: 1, false: 0}[cfg.EffectiveTTSSettings().Engine == core.TTSAI]),
		sceneTTSModel:   ui.NewSignal(cfg.EffectiveTTSSettings().Model),
		ttsRateIdx:      ui.NewSignal(ttsRateToIndex(cfg.EffectiveTTSSettings().Rate)),
		ttsAutoIdx:      ui.NewSignal(ttsAutoToIndex(cfg.EffectiveTTSSettings().AutoSpeak)),
		ttsCacheAudio:   ui.NewSignal(cfg.EffectiveTTSSettings().CacheEnabled()),
		ttsCacheFiles:   ui.NewSignal(a.kernel.TTSCacheStats().Files),
		ttsCacheBytes:   ui.NewSignal(a.kernel.TTSCacheStats().Bytes),
		ttsPreviewing:   ui.NewSignal(a.tts != nil && a.tts.activeTarget() == "settings-preview"),
		ttsModels:       ui.NewSignalFunc(map[string][]core.TTSModelInfo{}, nil),
		ttsFetching:     ui.NewSignal(""),
		ocrProtocol:     ui.NewSignal(string(core.NormalizeOCRProtocol(cfg.OCRProtocol))),
		ocrPullCopied:   ui.NewSignal(false),
		sceneFetching:   ui.NewSignal(""),
		sceneStatus:     ui.NewSignal(""),
		sceneStatusErr:  ui.NewSignal(false),

		tplFilter: ui.NewSignal(0), tplQuery: ui.NewSignal(""), tplEditing: ui.NewSignal(""),
		tName: ui.NewSignal(""), tDesc: ui.NewSignal(""), tPrompt: ui.NewSignal(""), tProv: ui.NewSignal(locales.ProvidersFollowDefault()),
		tBuiltin: ui.NewSignal(false), aiComposeMode: ui.NewSignal(false), aiPanelOpen: ui.NewSignal(false),
		aiAsk: ui.NewSignal(""), tryInput: ui.NewSignal(""), tryOutput: ui.NewSignal(""),
		aiBusy: ui.NewSignal(false), tryBusy: ui.NewSignal(false),
		aiStatus: ui.NewSignal(""), aiStatusErr: ui.NewSignal(false), tStatus: ui.NewSignal(""),
		custom: ui.NewSignalFunc(cfg.Templates, slices.Equal),

		flows:            ui.NewSignalFunc(flows, nil),
		blocks:           ui.NewSignalFunc(append([]core.BlockSpec(nil), snap.Blocks...), nil),
		ocrFlowID:        ui.NewSignal(cfg.OCRFlowID),
		ocrFlowName:      ui.NewSignal(flowNameByID(flows, cfg.OCRFlowID)),
		allowExternal:    ui.NewSignal(cfg.AllowExternalBlocks),
		allowSystem:      ui.NewSignal(cfg.AllowSystemBlocks),
		extEnabled:       ui.NewSignal(cfg.ExternalAPIEnabled),
		extProviders:     ui.NewSignalFunc(append([]string(nil), cfg.ExternalProviders...), slices.Equal),
		extHistMode:      ui.NewSignal(extHistModeToIndex(cfg.ExternalPermissions().HistoryMode)),
		extAllowLayout:   ui.NewSignal(cfg.ExternalAllowLayout),
		extAllowElevated: ui.NewSignal(cfg.ExternalAllowElevatedTrigger),
		extAllowDesktop:  ui.NewSignal(cfg.ExternalAllowDesktop),
		fInput:           ui.NewSignal(0),
		fStages:          ui.NewSignalFunc[[]*stageDraft](nil, nil),
		fTriggerOpen:     ui.NewSignal(false),
		fTriggerAppIDs:   ui.NewSignal(""),
		fTriggerAppNames: ui.NewSignal(""),
		fAllowExtTrigger: ui.NewSignal(false),
		trySteps:         ui.NewSignalFunc[[]stepView](nil, nil),
	}
	name := func(id string) string { p, _ := cfg.Provider(id); return p.Name }
	st.sceneText, st.sceneOCR, st.sceneTpl = ui.NewSignal(name(cfg.TextProvider)), ui.NewSignal(name(cfg.OCRProvider)), ui.NewSignal(name(cfg.TemplateProvider))
	ttsCfg := cfg.EffectiveTTSSettings()
	ttsProvName := name(ttsCfg.Provider)
	if ttsProvName == "" {
		ttsProvName = name(cfg.TextProvider)
	}
	st.sceneTTS = ui.NewSignal(ttsProvName)
	if a.tts != nil {
		st.systemVoices = a.tts.listSystemVoices()
	}
	sysVoiceInit := locales.TtsSystemVoiceAuto()
	aiVoiceInit := ""
	if ttsCfg.Engine == core.TTSAI {
		aiVoiceInit = ttsCfg.Voice
	} else {
		sysVoiceInit = systemVoiceLabelForID(st.systemVoices, ttsCfg.Voice)
	}
	st.ttsSystemVoice = ui.NewSignal(sysVoiceInit)
	st.ttsAIVoice = ui.NewSignal(aiVoiceInit)
	if len(cfg.PanelSlots) > 0 {
		st.selectSlot(cfg.PanelSlots[0].ID)
	}
	st.post = func(fn func()) { fn() }
	return st
}

func (st *settingsState) allTargetLangs() []string {
	return core.AllTargetLanguages(st.customTargetLangs.Get())
}

func (st *settingsState) packByTag(tag string) (userLocalePackInfo, bool) {
	for _, pk := range st.userLocalePacks.Get() {
		if pk.Tag == tag {
			return pk, true
		}
	}
	return userLocalePackInfo{}, false
}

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
		Title:           locales.SettingsWindowTitle(appName()),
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
		st.aiThemeGen++
		if st.aiThemeCancel != nil {
			st.aiThemeCancel()
			st.aiThemeCancel = nil
		}
		if a.tts != nil && a.tts.activeTarget() == "settings-preview" {
			a.stopTTS()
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
	c := ui.Current()
	st.post = c.Post
	st.openURL = c.OpenURL
	applyConfigTheme(a.config())
	if runtime.GOOS == "darwin" {
		refresh := func() {
			st.axGranted.Set(a.desk.trusted())
			st.scrGranted.Set(a.screenAllowed())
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
	}
	if a.onUpdaterChange != nil {
		off := a.onUpdaterChange(func() {
			c.Post(func() {
				if a.autoChecks != nil {
					st.autoCheckUpdates.Set(a.autoChecks())
				}
				if a.autoDownloads != nil {
					st.autoDownloadUpdates.Set(a.autoDownloads())
				}
				if a.availableUpdate != nil {
					st.availableUpdate.Set(a.availableUpdate())
				}
			})
		})
		if off != nil {
			ui.OnCleanup(off)
		}
	}
	offLocaleJob := a.subscribeLocaleJob(func(job aiLocaleJobState, refreshPacks bool) {
		c.Post(func() {
			st.applyLocaleJob(a, job, refreshPacks)
		})
	})
	ui.OnCleanup(offLocaleJob)
	c.Post(func() {
		st.applyLocaleJob(a, a.snapshotLocaleJob(), true)
	})
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if a.settingsWin != nil {
			a.settingsWin.Close()
		}
	})
	for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8} {
		i := i
		ui.Shortcut(ui.Cmd, k, func() { st.tab.Set(i) })
	}
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		switch st.tab.Peek() {
		case tabProviders:
			if st.editing.Peek() != "" && st.isProviderDirtyPeek() {
				a.saveProvider(st)
			}
		case tabTemplates:
			if st.tplEditing.Peek() != "" && !st.tBuiltin.Peek() && !st.aiComposeMode.Peek() {
				a.saveFlow(st)
			}
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyN, func() {
		if st.tab.Peek() == tabTemplates && st.tplEditing.Peek() == "" {
			st.editTemplate(a, newTemplateID)
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(sidebar).Children(func() {
			ui.Row().Style(sideBrand).Children(func() {
				ui.Image(mascot()).Style(s.Width(26), s.Height(26), s.NoShrink(true))
				ui.Text(appName).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
			})
			for i := range len(tabLabels()) {
				i := i
				ui.Button("").Label(func() string { return tabLabels()[i] }).Style(s.Dynamic(func() s.Attr {
					if st.tab.Get() == i {
						return sideItemOn
					}
					return sideItem
				})).Children(func() {
					navIcon(tabIcons[i])
					ui.Text(func() string { return tabLabels()[i] }).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1))
					ui.Show(func() bool { return cmdHeld(c) }, func() {
						ui.Text(ui.ShortcutText(ui.Cmd, ui.Key1+ui.Key(i))).Style(s.Dynamic(func() s.Attr {
							if st.tab.Get() == i {
								return kbdBadgeOnAccent
							}
							return kbdBadge
						}))
					}, func() {
						ui.Show(func() bool {
							busy, badgeTxt, _ := st.tabActivity(i)
							return busy && badgeTxt != ""
						}, func() {
							ui.Text(func() string {
								_, badgeTxt, _ := st.tabActivity(i)
								return badgeTxt
							}).Style(s.Dynamic(func() s.Attr {
								if st.tab.Get() == i {
									return sideTaskPillOn
								}
								return sideTaskPill
							}))
						}, func() {
							ui.Show(func() bool {
								busy, _, attn := st.tabActivity(i)
								return busy || attn
							}, func() {
								ui.Box().Style(s.Dynamic(func() s.Attr {
									busy, _, _ := st.tabActivity(i)
									if st.tab.Get() == i {
										return sideDotOn
									}
									if busy {
										return sideDot
									}
									return sideDotWarn
								}))
							})
						})
					})
				}).OnClick(func() { st.tab.Set(i) })
			}
			ui.Spacer()
			ui.Show(func() bool {
				tab, _, _, _ := st.otherTabActiveTask()
				return tab >= 0
			}, func() {
				ui.Button("").Label(func() string {
					_, title, _, _ := st.otherTabActiveTask()
					return title
				}).Style(sideBgTaskCard).OnClick(func() {
					if tab, _, _, _ := st.otherTabActiveTask(); tab >= 0 {
						st.tab.Set(tab)
						if tab == tabAppearance && st.appearanceSubTab != nil {
							st.appearanceSubTab.Set(2)
						}
					}
				}).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Width(s.Fill)).Children(func() {
							ui.Box().Style(sideDot)
							ui.Text(func() string {
								_, title, _, _ := st.otherTabActiveTask()
								return title
							}).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
							ui.Show(func() bool {
								_, _, _, hasProg := st.otherTabActiveTask()
								return hasProg
							}, func() {
								ui.Text(func() string {
									_, _, pct, _ := st.otherTabActiveTask()
									n := int(pct*100 + 0.5)
									if n <= 0 {
										return "…"
									}
									return strconv.Itoa(n) + "%"
								}).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.NoShrink(true))
							})
						})
						ui.Show(func() bool {
							_, _, _, hasProg := st.otherTabActiveTask()
							return hasProg
						}, func() {
							ui.Row().Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(3), s.Radius(999), s.Background(s.Palette.Border), s.Gap(0)).Children(func() {
								ui.Box().Style(s.Dynamic(func() s.Attr {
									_, _, pct, _ := st.otherTabActiveTask()
									if pct < 0.05 {
										pct = 0.05
									}
									if pct > 1 {
										pct = 1
									}
									return s.Of(s.Height(3), s.Radius(999), s.Background(s.Palette.Accent), s.Grow(pct))
								}))
								ui.Box().Style(s.Dynamic(func() s.Attr {
									_, _, pct, _ := st.otherTabActiveTask()
									if pct < 0.05 {
										pct = 0.05
									}
									rem := 1 - pct
									if rem < 0 {
										rem = 0
									}
									return s.Of(s.Height(3), s.Grow(rem))
								}))
							})
						})
					})
				})
			})
			ui.Show(func() bool { return cmdHeld(c) }, func() {
				ui.Text(func() string {
					return locales.SettingsCmdHintClose(ui.ShortcutText(ui.Cmd, ui.KeyW))
				}).Style(kbdBadge, s.Margin(0, 10, 4, 10))
			})
			ui.Text("v"+version+" · "+platformName()).Style(caption, s.SingleLine(true), s.Padding(0, 10))
		})
		ui.ScrollView().Style(content).Children(func() {
			ui.Column().Style(contentInner).Children(func() {
				ui.Show(func() bool { return st.tab.Get() == tabGeneral }, func() { a.generalTab(st) })
				ui.Show(func() bool { return st.tab.Get() == tabPanelSlots }, func() { a.panelSlotsTab(st) })
				ui.Show(func() bool { return st.tab.Get() == tabProviders }, func() { a.providersTab(st) })
				ui.Show(func() bool { return st.tab.Get() == tabTemplates }, func() { a.templatesTab(st) })
				ui.Show(func() bool { return st.tab.Get() == tabAppearance }, func() { a.appearanceTab(st) })
				ui.Show(func() bool { return st.tab.Get() == tabShortcuts }, func() { a.shortcutsTab(st) })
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
func labeled[V ui.StringValue](label V, field func()) {
	ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
		ui.Text(label).Style(caption)
		field()
	})
}

// settingRowView is a row of a group: a label and a caption, then controls.
func settingRowView[L, N ui.StringValue](label L, note N, controls func()) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Column().Style(rowLabel).Children(func() {
			ui.Text(label)
			if str, ok := any(note).(string); !ok || str != "" {
				ui.Text(note).Style(caption)
			}
		})
		controls()
	})
}

func (a *app) generalTab(st *settingsState) {
	c := ui.Current()
	ui.Text(locales.SettingsTabGeneral).Style(pageTitle)

	ui.Text(locales.GeneralSelectionTitle).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		mouse := desktopSupportsMouseWatch(a.desk)
		note := locales.GeneralSelectionTriggerNote
		if !mouse {
			note = locales.GeneralSelectionTriggerMacOnly
		}
		settingRowView(locales.GeneralSelectionTrigger, note, func() {
			ui.Switch(st.trigger, "").Label(locales.GeneralSelectionTrigger).Disabled(!mouse)
		})
		settingRowView(locales.GeneralClipboardFallback, locales.GeneralClipboardFallbackNote, func() {
			ui.Switch(st.clip, "").Label(locales.GeneralClipboardFallback)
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

	ui.Text(locales.GeneralTargetLangsTitle).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		ui.Text(locales.GeneralTargetLangsNote).Style(caption)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(locales.GeneralTargetLangBuiltinBadge).Style(caption)
			for _, lang := range targetLanguages {
				ui.Text(lang).Style(badge)
			}
		})
		ui.Show(func() bool { return len(st.customTargetLangs.Get()) > 0 }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Width(s.Fill)).Children(func() {
				ui.For(st.customTargetLangs, func(lang string) string { return lang }, func(lang string) {
					ui.Row().Style(tag).Children(func() {
						ui.Text(lang).Style(s.FontSize(12))
						ui.Button("×").Label(func() string { return locales.GeneralTargetLangRemoveLabel(lang) }).Style(linkButton).OnClick(func() {
							a.removeCustomTargetLang(st, lang)
						})
					})
				})
			})
		})
		ui.Row().Style(settingRow).Children(func() {
			ui.TextInput(st.customTargetEntry).Placeholder(locales.GeneralTargetLangPlaceholder).
				OnSubmit(func() { a.addCustomTargetLang(st) }).Label(locales.GeneralTargetLangAddLabel).Style(s.Grow(1))
			ui.Button(locales.GeneralTargetLangAddBtn).Style(smallButton).OnClick(func() { a.addCustomTargetLang(st) })
		})
		ui.Show(func() bool { return st.customTargetErr.Get() != "" }, func() {
			ui.Text(st.customTargetErr).Style(caption, s.TextColor(s.Palette.Danger))
		})
	})

	ui.Text(locales.GeneralOCRTitle).Style(sectionTitle)
	ocrFlowNames := func() []string {
		var ns []string
		for _, f := range imageFlows(st.flows.Get()) {
			ns = append(ns, f.Name)
		}
		return ns
	}
	ui.Column().Style(group).Children(func() {
		sysOCR := desktopSupportsSystemOCR(a.desk)
		note := locales.GeneralOCREngineNote
		if !sysOCR {
			note = locales.GeneralOCREngineNonMacNote
		}
		settingRowView(locales.GeneralOCREngine, note, func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.ocrEngine, locales.GeneralOCREngineSystem(), locales.GeneralOCREngineAI()).Label(locales.GeneralOCREngine).Disabled(!sysOCR)
			})
		})
		settingRowView(locales.GeneralDefaultOCRFlow, locales.GeneralDefaultOCRFlowNote, func() {
			ui.Select(st.ocrFlowName, ocrFlowNames).Label(locales.GeneralDefaultOCRFlow)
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

	if runtime.GOOS == "darwin" {
		ui.Text(locales.GeneralPermissionsTitle).Style(sectionTitle)
		ui.Column().Style(s.Dynamic(func() s.Attr {
			if !st.axGranted.Get() || !st.scrGranted.Get() {
				return cautionGroup
			}
			return group
		})).Children(func() {
			settingRowView(locales.GeneralPermAxTitle, locales.GeneralPermAxNote, func() {
				ui.Show(st.axGranted, func() {
					ui.Text(locales.GeneralPermGranted).Style(badgeAccent)
				}, func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text(locales.GeneralPermNotGranted).Style(badgeWarning)
						ui.Button(locales.PanelAuthorize).Label(locales.GeneralPermGrantAxLabel).Style(smallButton).OnClick(func() {
							a.guidePermission(permissionflow.Accessibility)
						})
					})
				})
			})
			settingRowView(locales.GeneralPermScrTitle, locales.GeneralPermScrNote, func() {
				ui.Show(st.scrGranted, func() {
					ui.Text(locales.GeneralPermGranted).Style(badgeAccent)
				}, func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text(locales.GeneralPermNotGranted).Style(badgeWarning)
						ui.Button(locales.PanelAuthorize).Label(locales.GeneralPermGrantScrLabel).Style(smallButton).OnClick(func() {
							a.guidePermission(permissionflow.ScreenRecording)
						})
					})
				})
			})
			ui.Show(func() bool { return !st.axGranted.Get() || !st.scrGranted.Get() }, func() {
				ui.Text(locales.GeneralPermStaleHint).Style(caption)
			})
		})
	}

	ui.Text(locales.GeneralSystemTitle).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView(locales.GeneralOpenAtLogin, "", func() { ui.Switch(st.login, "").Label(locales.GeneralOpenAtLogin) })
		settingRowView(locales.GeneralMenuBarOnly, locales.GeneralMenuBarOnlyNote, func() { ui.Text(locales.AdvancedEnabledBadge).Style(caption) })
		settingRowView(locales.GeneralOnboarding, locales.GeneralOnboardingNote, func() {
			ui.Button(locales.GeneralOpenOnboarding).Style(smallButton).OnClick(a.showOnboarding)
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
			st.loginStatus.Set(locales.GeneralLoginFailed(err.Error()))
			st.login.Set(!v)
		}
	})
}

func (a *app) addCustomTargetLang(st *settingsState) {
	lang, err := core.ValidateCustomTargetLang(st.customTargetEntry.Peek())
	if err != nil {
		st.customTargetErr.Set(localizeCoreError(err))
		return
	}
	cfg := a.config()
	for _, existing := range cfg.AllTargetLanguages() {
		if strings.EqualFold(existing, lang) {
			st.customTargetErr.Set(locales.GeneralTargetLangDuplicate())
			return
		}
	}
	next := append(append([]string(nil), cfg.CustomTargetLanguages...), lang)
	if err := a.kernel.SetCustomTargetLanguages(next); err != nil {
		st.customTargetErr.Set(localizeCoreError(err))
		return
	}
	st.customTargetEntry.Set("")
	st.customTargetErr.Set("")
}

func (a *app) removeCustomTargetLang(st *settingsState, lang string) {
	cfg := a.config()
	next := slices.DeleteFunc(append([]string(nil), cfg.CustomTargetLanguages...), func(x string) bool { return x == lang })
	if err := a.kernel.SetCustomTargetLanguages(next); err != nil {
		st.customTargetErr.Set(localizeCoreError(err))
		return
	}
	st.customTargetErr.Set("")
}

func (a *app) advancedTab(st *settingsState) {
	ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
		ui.Text(locales.AdvancedTitle).Style(pageTitle)
		ui.Text(locales.AdvancedSubtitle).Style(caption)
	})

	// Tier 1: Privacy / Exclusion (low risk, neutral surface)
	c := ui.Current()
	if !st.appsLoaded {
		st.appsLoaded = true
		a.refreshDiscoveredApps(st, c.Post)
	}

	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text(locales.AdvancedBlocklistTitle).Style(sectionHeadText)
		ui.Text(locales.AdvancedBlocklistBadge).Style(badge)
		ui.Spacer()
		if a.pickAppPaths != nil {
			pickLabel := locales.AdvancedBlocklistPickAppBtn
			if runtime.GOOS == "darwin" {
				pickLabel = locales.AdvancedBlocklistPickFinderBtn
			}
			ui.Button(pickLabel).Style(smallButton).OnClick(func() {
				a.pickBlockedAppsFromFinder(st, c.Post)
			})
		}
		ui.Show(func() bool { return len(st.discoveredApps.Get()) > 0 }, func() {
			ui.Button(func() string {
				if st.blockPickerOpen.Get() {
					return locales.AdvancedBlocklistClosePickerBtn()
				}
				return locales.AdvancedBlocklistAddBtn()
			}).Style(s.Dynamic(func() s.Attr {
				if st.blockPickerOpen.Get() {
					return smallButton
				}
				return primaryBtnStyle
			})).OnClick(func() {
				next := !st.blockPickerOpen.Peek()
				st.blockPickerOpen.Set(next)
				if next {
					a.refreshDiscoveredApps(st, c.Post)
				}
			})
		})
	})
	ui.Column().Style(group).Children(func() {
		ui.Text(locales.AdvancedBlocklistNote).Style(caption)

		// Populated blocked apps list (icon + localized name + Bundle ID + remove).
		ui.Show(func() bool { return len(st.blocklist.Get()) > 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
				ui.For(st.blocklist, func(b string) string { return b }, func(b string) {
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Padding(7, 2), s.Width(s.Fill)).Children(func() {
							a.renderBlocklistAppIcon(st, func() string {
								if da, ok := findDiscoveredApp(st.discoveredApps.Get(), b); ok {
									return da.Path
								}
								return ""
							}, 24)
							ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
								ui.Text(func() string {
									if da, ok := findDiscoveredApp(st.discoveredApps.Get(), b); ok && da.Name != "" {
										return da.Name
									}
									return b
								}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
								ui.Show(func() bool {
									da, ok := findDiscoveredApp(st.discoveredApps.Get(), b)
									return ok && da.ID != "" && !strings.EqualFold(da.Name, da.ID)
								}, func() {
									ui.Text(func() string {
										if da, ok := findDiscoveredApp(st.discoveredApps.Get(), b); ok {
											return da.ID
										}
										return ""
									}).Style(caption, s.SingleLine(true))
								})
							})
							ui.Button(locales.AdvancedBlocklistRemoveBtn).Label(func() string { return locales.GeneralTargetLangRemoveLabel(b) }).Style(linkButton).OnClick(func() {
								a.unblock(st, b)
							})
						})
						ui.Divider()
					})
				})
			})
		})
		ui.Show(func() bool {
			return len(st.blocklist.Get()) == 0 && len(st.discoveredApps.Get()) > 0 && !st.blockPickerOpen.Get()
		}, func() {
			ui.Text(locales.AdvancedBlocklistEmptyNote).Style(caption)
		})

		// Expanded interactive app picker (Stitch Round 10 22a).
		ui.Show(st.blockPickerOpen, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(10), s.Gap(8), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(1)).Children(func() {
				ui.TextInput(st.blockSearch).Placeholder(locales.AdvancedBlocklistSearchPlaceholder).Label(locales.AdvancedBlocklistSearchPlaceholder).Style(fieldStyle)

				// Privacy suggestions strip inside picker.
				ui.Dynamic(func() {
					_ = c.Locale()
					recs := privacySuggestedApps(st.discoveredApps.Get(), st.blocklist.Get())
					if len(recs) == 0 {
						return
					}
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true), s.Width(s.Fill)).Children(func() {
						ui.Text(locales.AdvancedBlocklistPrivacySuggest).Style(caption)
						for _, app := range recs {
							app := app
							ui.Button("+ " + app.Name).Style(chip).OnClick(func() {
								a.blockApp(app)
							})
						}
					})
				})

				// Scrollable grouped app list (Running + Installed).
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(210)).Children(func() {
					ui.Dynamic(func() {
						_ = c.Locale()
						_ = st.appIconTick.Get()
						bl := st.blocklist.Get()
						q := strings.ToLower(strings.TrimSpace(st.blockSearch.Get()))
						var running, installed []desktopApp
						for _, app := range st.discoveredApps.Get() {
							if q != "" && !strings.Contains(strings.ToLower(app.Name), q) && !strings.Contains(strings.ToLower(app.ID), q) {
								continue
							}
							if app.Running {
								running = append(running, app)
							} else {
								installed = append(installed, app)
							}
						}
						if len(running) == 0 && len(installed) == 0 {
							ui.Text(locales.AdvancedBlocklistNoMatch).Style(caption, s.Padding(12, 4))
							return
						}
						renderGroup := func(header string, list []desktopApp) {
							if len(list) == 0 {
								return
							}
							ui.Text(header).Style(caption, s.FontWeight(s.Semibold), s.Padding(4, 2, 2, 2))
							for _, app := range list {
								app := app
								_, blocked := matchBlockedEntry(bl, app)
								ui.Button("").Label(app.Name).Style(s.Of(
									s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
									s.Width(s.Fill), s.Padding(6, 8), s.Radius(8),
									s.Background(s.Transparent), s.BorderWidth(0),
									s.Hover(s.Background(s.Palette.SurfaceHover)),
								)).OnClick(func() {
									a.toggleBlockApp(app)
								}).Children(func() {
									a.renderBlocklistAppIconStatic(app.Path, 22)
									ui.Text(app.Name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.NoWrap(true))
									if app.ID != "" && !strings.EqualFold(app.ID, app.Name) {
										ui.Text(app.ID).Style(caption, s.SingleLine(true), s.MinWidth(0), s.Grow(1))
									} else {
										ui.Spacer()
									}
									if blocked {
										ui.Text(locales.AdvancedBlocklistBlockedBadge).Style(badge)
									} else {
										ui.Text(locales.AdvancedBlocklistAddItemBtn).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.NoShrink(true))
									}
								})
							}
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
							renderGroup(locales.AdvancedBlocklistRunningGroup(len(running)), running)
							renderGroup(locales.AdvancedBlocklistInstalledGroup(), installed)
						})
					})
				})

				// Picker footer bar.
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Width(s.Fill), s.Padding(4, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
					if a.pickAppPaths != nil {
						pickLabel := locales.AdvancedBlocklistPickAppBtn
						if runtime.GOOS == "darwin" {
							pickLabel = locales.AdvancedBlocklistPickFinderBtn
						}
						ui.Button(pickLabel).Style(smallButton).OnClick(func() {
							a.pickBlockedAppsFromFinder(st, c.Post)
						})
					}
					ui.Button(func() string {
						if st.blockManualOpen.Get() {
							return locales.AdvancedBlocklistManualToggle() + " ▾"
						}
						return locales.AdvancedBlocklistManualToggle() + " ▸"
					}).Style(linkButton).OnClick(func() {
						st.blockManualOpen.Set(!st.blockManualOpen.Peek())
					})
					ui.Spacer()
					ui.Button(locales.AdvancedBlocklistClosePickerBtn).Style(smallButton).OnClick(func() {
						st.blockPickerOpen.Set(false)
					})
				})
			})
		})

		// Collapsed footer strip: privacy quick-suggestions + subtle manual input toggle (Stitch Round 10 22b).
		ui.Show(func() bool { return !st.blockPickerOpen.Get() && len(st.discoveredApps.Get()) > 0 }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					_ = c.Locale()
					recs := privacySuggestedApps(st.discoveredApps.Get(), st.blocklist.Get())
					if len(recs) == 0 {
						return
					}
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true), s.Grow(1)).Children(func() {
						ui.Text(locales.AdvancedBlocklistDetectedPrivacy).Style(caption)
						for _, app := range recs {
							app := app
							ui.Button("+ " + app.Name).Style(chip).OnClick(func() {
								a.blockApp(app)
							})
						}
					})
				})
				ui.Spacer()
				ui.Button(func() string {
					if st.blockManualOpen.Get() {
						return locales.AdvancedBlocklistManualToggle() + " ▾"
					}
					return locales.AdvancedBlocklistManualToggle() + " ▸"
				}).Style(linkButton).OnClick(func() {
					st.blockManualOpen.Set(!st.blockManualOpen.Peek())
				})
			})
		})

		// Manual input fallback (always visible when no discovered apps e.g. Windows/Linux/tests,
		// or toggled open via "手动输入 ▸" on macOS).
		ui.Show(func() bool { return st.blockManualOpen.Get() || len(st.discoveredApps.Get()) == 0 }, func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.TextInput(st.blockEntry).Placeholder(locales.AdvancedBlocklistPlaceholder).OnSubmit(func() { a.block(st) }).
					Label(locales.AdvancedBlocklistAddLabel).Style(s.Grow(1))
				ui.Button(locales.AdvancedBlocklistAddBtn).Style(smallButton).OnClick(func() { a.block(st) })
			})
		})
	})

	// Tier 1b: Local History & Logs Policy (user controls screenshot PNG retention & pruning)
	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text(locales.AdvancedHistoryTitle).Style(sectionHeadText)
		ui.Spacer()
		ui.Button(locales.AdvancedHistoryOpenBtn).Style(smallButton).OnClick(func() {
			if a.openHistory != nil {
				a.openHistory()
			}
		})
	})
	ui.Column().Style(group).Children(func() {
		settingRowView(locales.AdvancedHistoryEnable, locales.AdvancedHistoryEnableNote, func() {
			ui.Switch(st.histEnabled, "").Label(locales.AdvancedHistoryEnable)
		})
		ui.Divider()
		settingRowView(locales.AdvancedHistorySaveShot, locales.AdvancedHistorySaveShotNote, func() {
			ui.Switch(st.histSaveShot, "").Label(locales.AdvancedHistorySaveShot)
		})
		ui.Divider()
		a.ttsCacheSettingRow(st)
		ui.Divider()
		ui.Row().Style(settingRow).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Text(locales.AdvancedHistoryRetentionDays).Style(s.FontSize(13))
			})
			intSelect(st.histRetDays, historyRetentionDaysValues, historyRetentionDaysLabel, locales.AdvancedHistoryRetentionDays, s.MinWidth(130), s.FontSize(12))
			ui.Column().Style(s.Padding(0, 0, 0, 12)).Children(func() {
				ui.Text(locales.AdvancedHistoryMaxEntries).Style(s.FontSize(13))
			})
			intSelect(st.histMaxEntries, historyMaxEntriesValues, historyMaxEntriesLabel, locales.AdvancedHistoryMaxEntries, s.MinWidth(120), s.FontSize(12))
		})
		ui.Divider()
		ui.Row().Style(settingRow).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Text(locales.AdvancedHistoryClearTitle).Style(s.FontSize(13))
				ui.Text(func() string {
					if msg := st.histStatus.Get(); msg != "" {
						return msg
					}
					return locales.AdvancedHistoryClearCount(strconv.Itoa(st.histCount.Get()))
				}).Style(caption)
			})
			ui.Show(st.histConfirmClear, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
					ui.Button(locales.AdvancedHistoryClearConfirm).Style(dangerBtnSolid).OnClick(func() {
						_ = a.kernel.ClearHistory("all")
						st.histConfirmClear.Set(false)
						st.histCount.Set(a.kernel.HistoryStats().TotalAll)
						st.histStatus.Set(locales.AdvancedHistoryCleared())
					})
					ui.Button(locales.ProvidersCancel).Style(smallButton).OnClick(func() {
						st.histConfirmClear.Set(false)
					})
				})
			}, func() {
				ui.Button(locales.AdvancedHistoryClearBtn).Style(dangerBtnText).OnClick(func() {
					st.histConfirmClear.Set(true)
					st.histStatus.Set("")
				})
			})
		})
	})
	saveHist := func() {
		if st.syncingHistory {
			return
		}
		hs := core.HistorySettings{
			Paused:          !st.histEnabled.Peek(),
			SaveScreenshots: st.histSaveShot.Peek(),
			RetentionDays:   st.histRetDays.Peek(),
			MaxEntries:      st.histMaxEntries.Peek(),
		}
		if err := a.kernel.SetHistorySettings(hs); err == nil {
			st.histCount.Set(a.kernel.HistoryStats().TotalAll)
		}
	}
	ui.Watch(st.histEnabled.Get, func(_, _ bool) { saveHist() })
	ui.Watch(st.histSaveShot.Get, func(_, _ bool) { saveHist() })
	ui.Watch(st.histRetDays.Get, func(_, _ int) { saveHist() })
	ui.Watch(st.histMaxEntries.Get, func(_, _ int) { saveHist() })

	// Tier 1c: Pre-Send Reversible Privacy Masking (on by default)
	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text(locales.AdvancedPrivacyTitle).Style(sectionHeadText)
		ui.Text(locales.AdvancedPrivacyBadge).Style(s.Of(badge, s.Background(privacyChipBg), s.TextColor(privacyTeal)))
		ui.Spacer()
		ui.Button(func() string {
			if st.privPreviewOpen.Get() {
				return locales.AdvancedPrivacyTryHide()
			}
			return locales.AdvancedPrivacyTryBtn()
		}).Style(smallButton).OnClick(func() {
			st.privPreviewOpen.Set(!st.privPreviewOpen.Peek())
		})
	})
	currentPrivacySettings := func() core.PrivacyMaskSettings {
		return core.PrivacyMaskSettings{
			Enabled:  st.privMaskEnabled.Peek(),
			Secrets:  st.privMaskSecrets.Peek(),
			Personal: st.privMaskPersonal.Peek(),
			Words:    core.ParsePrivacyWordList(st.privMaskWords.Peek()),
			Allow:    core.ParsePrivacyWordList(st.privMaskAllow.Peek()),
		}
	}
	savePrivacyToggles := func() {
		if st.syncingPrivacy {
			return
		}
		pm := a.config().PrivacyMaskSettings()
		pm.Enabled = st.privMaskEnabled.Peek()
		pm.Secrets = st.privMaskSecrets.Peek()
		pm.Personal = st.privMaskPersonal.Peek()
		_ = a.kernel.SetPrivacyMaskSettings(pm)
	}
	savePrivacyRules := func() {
		if st.syncingPrivacy {
			return
		}
		pm := currentPrivacySettings()
		_ = a.kernel.SetPrivacyMaskSettings(pm)
		st.privWordsSynced = st.privMaskWords.Peek()
		st.privAllowSynced = st.privMaskAllow.Peek()
		st.privRulesStatus.Set(locales.AdvancedPrivacyRulesSaved())
	}
	ui.Column().Style(group).Children(func() {
		settingRowView(locales.AdvancedPrivacyEnable, locales.AdvancedPrivacyEnableNote, func() {
			ui.Switch(st.privMaskEnabled, "").Label(locales.AdvancedPrivacyEnable)
		})
		ui.Show(st.privMaskEnabled, func() {
			ui.Divider()
			settingRowView(locales.AdvancedPrivacySecrets, locales.AdvancedPrivacySecretsNote, func() {
				ui.Switch(st.privMaskSecrets, "").Label(locales.AdvancedPrivacySecrets)
			})
			ui.Divider()
			settingRowView(locales.AdvancedPrivacyPersonal, locales.AdvancedPrivacyPersonalNote, func() {
				ui.Switch(st.privMaskPersonal, "").Label(locales.AdvancedPrivacyPersonal)
			})
			ui.Divider()
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text(locales.AdvancedPrivacyWords).Style(s.FontSize(13))
				ui.Text(locales.AdvancedPrivacyWordsNote).Style(caption)
				ui.TextInput(st.privMaskWords).Placeholder(locales.AdvancedPrivacyWordsPlaceholder).
					OnSubmit(savePrivacyRules).Label(locales.AdvancedPrivacyWords).Style(s.Width(s.Fill))
			})
			ui.Divider()
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text(locales.AdvancedPrivacyAllow).Style(s.FontSize(13))
				ui.Text(locales.AdvancedPrivacyAllowNote).Style(caption)
				ui.TextInput(st.privMaskAllow).Placeholder(locales.AdvancedPrivacyAllowPlaceholder).
					OnSubmit(savePrivacyRules).Label(locales.AdvancedPrivacyAllow).Style(s.Width(s.Fill))
			})
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Button(locales.AdvancedPrivacySaveRules).Style(smallButton).OnClick(savePrivacyRules)
				ui.Show(func() bool { return st.privRulesStatus.Get() != "" }, func() {
					ui.Text(st.privRulesStatus).Style(s.FontSize(11), s.TextColor(privacyTeal))
				})
			})
		})
		ui.Show(st.privPreviewOpen, func() {
			ui.Divider()
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.TextInput(st.privPreviewInput).Placeholder(locales.AdvancedPrivacyTryPlaceholder).
					Label(locales.AdvancedPrivacyTryBtn).Style(s.Width(s.Fill))
				ui.Dynamic(func() {
					sample := st.privPreviewInput.Get()
					if strings.TrimSpace(sample) == "" {
						return
					}
					pm := core.PrivacyMaskSettings{
						Enabled:  st.privMaskEnabled.Get(),
						Secrets:  st.privMaskSecrets.Get(),
						Personal: st.privMaskPersonal.Get(),
						Words:    core.ParsePrivacyWordList(st.privMaskWords.Get()),
						Allow:    core.ParsePrivacyWordList(st.privMaskAllow.Get()),
					}
					prev := a.kernel.PreviewPrivacyMask(sample, pm)
					if prev.Count == 0 {
						ui.Text(locales.AdvancedPrivacyTryNone).Style(caption)
						return
					}
					ui.Text(locales.AdvancedPrivacyTryHit(strconv.Itoa(prev.Count))).Style(
						s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(privacyTeal),
					)
					ui.Box().Style(
						s.Padding(8, 10), s.Radius(8), s.Width(s.Fill),
						s.Background(s.Palette.Background),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					).Children(func() {
						ui.Text(prev.Masked).Selectable().Style(s.FontSize(12), s.LineHeight(1.45))
					})
				})
			})
		})
	})
	ui.Watch(st.privMaskEnabled.Get, func(_, _ bool) { savePrivacyToggles() })
	ui.Watch(st.privMaskSecrets.Get, func(_, _ bool) { savePrivacyToggles() })
	ui.Watch(st.privMaskPersonal.Get, func(_, _ bool) { savePrivacyToggles() })
	ui.Watch(st.privMaskWords.Get, func(_, _ string) {
		if !st.syncingPrivacy && st.privRulesStatus.Peek() != "" {
			st.privRulesStatus.Set("")
		}
	})
	ui.Watch(st.privMaskAllow.Get, func(_, _ string) {
		if !st.syncingPrivacy && st.privRulesStatus.Peek() != "" {
			st.privRulesStatus.Set("")
		}
	})

	// Tier 2: Local External CLI / Agent Integration (medium risk, amber caution card)
	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text(locales.AdvancedExternalTitle).Style(sectionHeadText)
		ui.Text(locales.AdvancedExternalBadge).Style(badgeWarning)
	})
	ui.Column().Style(cautionGroup).Children(func() {
		ui.Text(locales.AdvancedExternalNote).Style(caption)
		settingRowView(locales.AdvancedExternalEnable, locales.AdvancedExternalEnableNote, func() {
			ui.Switch(st.extEnabled, "").Label(locales.AdvancedExternalEnable)
		})
		ui.Show(st.extEnabled, func() {
			ui.Divider()
			ui.Text(locales.AdvancedExternalProvidersNote).Style(caption)
			ui.For(st.providers, func(ps core.ProviderStatus) string { return ps.Provider.ID }, func(ps core.ProviderStatus) {
				pid := ps.Provider.ID
				ui.Row().Style(settingRow).Children(func() {
					ui.Column().Style(rowLabel).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text(ps.Provider.Name)
							if core.IsSubscriptionSessionKind(ps.Provider.Kind) {
								ui.Text(locales.AdvancedExternalSubBadge).Style(badgeWarning)
							}
						})
						ui.Text(func() string {
							if ps.Provider.Kind == kindWorkbuddy {
								return locales.AdvancedExternalWBNote()
							}
							if ps.Provider.Kind == kindChatGPT {
								return locales.AdvancedExternalChatGPTNote()
							}
							if ps.Provider.Model == "" {
								return locales.AdvancedExternalNoModel()
							}
							return ps.Provider.Model
						}).Style(caption)
					})
					ui.Button(func() string {
						if slices.Contains(st.extProviders.Get(), pid) {
							return locales.AdvancedExternalAuthorized()
						}
						return locales.AdvancedExternalUnauthorized()
					}).Label(func() string { return locales.AdvancedExternalAuthLabel(ps.Provider.Name) }).Style(s.Dynamic(func() s.Attr {
						if slices.Contains(st.extProviders.Get(), pid) {
							return chipOn
						}
						return smallButton
					})).OnClick(func() { a.toggleExternalProvider(pid) })
				})
			})
			ui.Divider()
			ui.Text(locales.AdvancedExternalPermsTitle).Style(s.FontWeight(s.Bold))
			ui.Text(locales.AdvancedExternalPermsNote).Style(caption)
			settingRowView(locales.AdvancedExternalHistLabel, locales.AdvancedExternalHistNote, func() {
				ui.Dynamic(func() {
					_ = c.Locale()
					ui.Segmented(
						st.extHistMode,
						locales.AdvancedExternalHistOff(),
						locales.AdvancedExternalHistStarred(),
						locales.AdvancedExternalHistAll(),
					).Label(locales.AdvancedExternalHistLabel)
				})
			})
			settingRowView(locales.AdvancedExternalLayoutLabel, locales.AdvancedExternalLayoutNote, func() {
				ui.Switch(st.extAllowLayout, "").Label(locales.AdvancedExternalLayoutLabel)
			})
			settingRowView(locales.AdvancedExternalElevatedLabel, locales.AdvancedExternalElevatedNote, func() {
				ui.Switch(st.extAllowElevated, "").Label(locales.AdvancedExternalElevatedLabel)
			})
			settingRowView(locales.AdvancedExternalDesktopLabel, locales.AdvancedExternalDesktopNote, func() {
				ui.Switch(st.extAllowDesktop, "").Label(locales.AdvancedExternalDesktopLabel)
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
				if !core.IsSubscriptionSessionKind(p.Kind) {
					allowed = append(allowed, p.ID)
				}
			}
		}
		_ = a.kernel.SetExternalAPI(v, allowed)
	})
	ui.Watch(st.extHistMode.Get, func(_, _ int) { a.saveExternalPermissions(st) })
	ui.Watch(st.extAllowLayout.Get, func(_, _ bool) { a.saveExternalPermissions(st) })
	ui.Watch(st.extAllowElevated.Get, func(_, _ bool) { a.saveExternalPermissions(st) })
	ui.Watch(st.extAllowDesktop.Get, func(_, _ bool) { a.saveExternalPermissions(st) })

	// Tier 3: Danger Zone (high risk, GitHub-style light-red container)
	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text(locales.AdvancedDangerTitle).Style(dangerHeadText)
		ui.Text(locales.AdvancedDangerBadge).Style(badgeDanger)
	})
	ui.Column().Style(dangerZone).Children(func() {
		ui.Text(locales.AdvancedDangerNote).Style(caption)

		ui.Row().Style(settingRow).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(locales.AdvancedHTTPTitle).Style(s.FontWeight(s.Bold))
					ui.Text(locales.AdvancedHTTPBadge).Style(badgeWarning)
					ui.Show(st.allowExternal, func() {
						ui.Text(locales.AdvancedEnabledBadge).Style(badgeDanger)
					})
				})
				ui.Text(locales.AdvancedHTTPNote).Style(caption)
			})
			ui.Switch(st.allowExternal, "").Label(locales.AdvancedHTTPTitle)
		})

		ui.Box().Style(dangerDivider)

		ui.Row().Style(settingRow).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(locales.AdvancedCmdTitle).Style(s.FontWeight(s.Bold))
					ui.Text(locales.AdvancedCmdBadge).Style(badgeDanger)
					ui.Show(st.allowSystem, func() {
						ui.Text(locales.AdvancedEnabledBadge).Style(badgeDanger)
					})
				})
				ui.Text(locales.AdvancedCmdNote).Style(caption)
			})
			ui.Switch(st.allowSystem, "").Label(locales.AdvancedCmdTitle)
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
		st.statusErr.Set(true)
		st.status.Set(locales.GeneralShortcutConflict())
		return
	}
	_ = a.kernel.SetShortcuts(pk, ok)
	if errs := a.registerKeys(); len(errs) > 0 {
		st.statusErr.Set(true)
		st.status.Set(locales.GeneralShortcutFailed(strings.Join(errs, "; ")))
		_ = a.kernel.SetShortcuts(a.panelKeys, a.ocrKeys)
		return
	}
	a.updateTray()
	st.statusErr.Set(false)
	st.status.Set(locales.GeneralShortcutUpdated())
}

// sameKeys reports whether two accelerators are the same shortcut.
func sameKeys(x, y string) bool {
	kx, err1 := ui.ParseKeyShortcut(x)
	ky, err2 := ui.ParseKeyShortcut(y)
	return err1 == nil && err2 == nil && kx == ky
}

func (a *app) block(st *settingsState) {
	b := strings.TrimSpace(st.blockEntry.Peek())
	a.blockValue(b)
	st.blockEntry.Set("")
}

func (a *app) blockValue(b string) {
	b = strings.TrimSpace(b)
	if b == "" || slices.ContainsFunc(a.config().Blocklist, func(x string) bool { return strings.EqualFold(x, b) }) {
		return
	}
	apps := append([]string(nil), a.config().Blocklist...)
	apps = append(apps, b)
	_ = a.kernel.SetBlocklist(apps)
}

func (a *app) blockApp(app desktopApp) {
	key := strings.TrimSpace(app.ID)
	if key == "" {
		key = strings.TrimSpace(app.Name)
	}
	a.blockValue(key)
}

func (a *app) toggleBlockApp(app desktopApp) {
	if matched, ok := matchBlockedEntry(a.config().Blocklist, app); ok {
		a.unblock(nil, matched)
		return
	}
	a.blockApp(app)
}

func (a *app) unblock(st *settingsState, b string) {
	apps := slices.DeleteFunc(append([]string(nil), a.config().Blocklist...), func(x string) bool { return x == b })
	_ = a.kernel.SetBlocklist(apps)
}

var privacySensitiveBundleIDs = []string{
	"com.1password.1password",
	"com.agilebits.onepassword7",
	"com.bitwarden.desktop",
	"com.apple.Passwords",
	"com.apple.keychainaccess",
	"com.apple.Terminal",
	"com.googlecode.iterm2",
	"com.mitchellh.ghostty",
	"net.kovidgoyal.kitty",
	"com.github.wez.wezterm",
}

func matchBlockedEntry(bl []string, app desktopApp) (string, bool) {
	for _, b := range bl {
		if app.ID != "" && strings.EqualFold(b, app.ID) {
			return b, true
		}
		if app.Name != "" && strings.EqualFold(b, app.Name) {
			return b, true
		}
	}
	return "", false
}

func findDiscoveredApp(apps []desktopApp, entry string) (desktopApp, bool) {
	for _, app := range apps {
		if app.ID != "" && strings.EqualFold(app.ID, entry) {
			return app, true
		}
	}
	for _, app := range apps {
		if app.Name != "" && strings.EqualFold(app.Name, entry) {
			return app, true
		}
	}
	return desktopApp{}, false
}

func privacySuggestedApps(apps []desktopApp, bl []string) []desktopApp {
	var out []desktopApp
	for _, wantID := range privacySensitiveBundleIDs {
		for _, app := range apps {
			if !strings.EqualFold(app.ID, wantID) {
				continue
			}
			if _, blocked := matchBlockedEntry(bl, app); blocked {
				break
			}
			out = append(out, app)
			break
		}
		if len(out) >= 3 {
			break
		}
	}
	return out
}

func (a *app) cachedAppIcon(path string) *ui.Bitmap {
	if path == "" {
		return nil
	}
	a.appIconMu.RLock()
	defer a.appIconMu.RUnlock()
	return a.appIconCache[path]
}

func (a *app) warmAppIcons(apps []desktopApp, post func(func())) {
	var todo []string
	a.appIconMu.RLock()
	for _, app := range apps {
		if app.Path == "" {
			continue
		}
		if _, exists := a.appIconCache[app.Path]; !exists {
			todo = append(todo, app.Path)
		}
	}
	a.appIconMu.RUnlock()
	if len(todo) == 0 {
		return
	}
	go func() {
		changed := false
		for _, path := range todo {
			pngBytes := desktopAppIconPNG(a.desk, path)
			if len(pngBytes) == 0 {
				continue
			}
			src, err := ui.DecodeBitmap(pngBytes)
			if err != nil {
				continue
			}
			a.appIconMu.Lock()
			if a.appIconCache == nil {
				a.appIconCache = make(map[string]*ui.Bitmap)
			}
			a.appIconCache[path] = src
			a.appIconMu.Unlock()
			changed = true
		}
		if changed && post != nil {
			post(func() {
				if a.settings != nil && a.settings.appIconTick != nil {
					a.settings.appIconTick.Set(a.settings.appIconTick.Peek() + 1)
				}
			})
		}
	}()
}

func (a *app) refreshDiscoveredApps(st *settingsState, post func(func())) {
	go func() {
		apps := listDesktopApps(a.desk)
		if post != nil {
			post(func() {
				st.discoveredApps.Set(apps)
			})
		}
		a.warmAppIcons(apps, post)
	}()
}

func (a *app) pickBlockedAppsFromFinder(st *settingsState, post func(func())) {
	if a.pickAppPaths == nil {
		return
	}
	parent := a.settingsWin
	go func() {
		paths := a.pickAppPaths(parent)
		if len(paths) == 0 {
			return
		}
		var picked []desktopApp
		for _, p := range paths {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if runtime.GOOS == "darwin" && !strings.HasSuffix(strings.ToLower(p), ".app") {
				continue
			}
			if info, ok := inspectDesktopApp(a.desk, p); ok {
				picked = append(picked, info)
			} else if base := strings.TrimSuffix(filepath.Base(p), ".app"); base != "" {
				picked = append(picked, desktopApp{ID: base, Name: base, Path: p})
			}
		}
		if len(picked) == 0 {
			return
		}
		if post != nil {
			post(func() {
				for _, app := range picked {
					a.blockApp(app)
				}
				// Merge newly picked apps into discoveredApps so their name/icon render immediately.
				cur := append([]desktopApp(nil), st.discoveredApps.Peek()...)
				for _, app := range picked {
					if _, exists := findDiscoveredApp(cur, app.ID); !exists {
						cur = append(cur, app)
					}
				}
				st.discoveredApps.Set(cur)
			})
		}
		a.warmAppIcons(picked, post)
	}()
}

func (a *app) renderBlocklistAppIcon(st *settingsState, pathFn func() string, size float32) {
	ui.Dynamic(func() {
		_ = st.appIconTick.Get()
		a.renderBlocklistAppIconStatic(pathFn(), size)
	})
}

func (a *app) renderBlocklistAppIconStatic(path string, size float32) {
	if src := a.cachedAppIcon(path); src != nil {
		ui.Image(src).Style(s.Width(size), s.Height(size), s.Radius(5), s.NoShrink(true))
		return
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(6), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
		ui.Icon(iconAppWindow).Style(s.Width(size*0.58), s.Height(size*0.58), s.TextColor(s.Palette.TextMuted))
	})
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

func extHistModeToIndex(m string) int {
	switch core.NormalizeExternalHistoryMode(m) {
	case core.ExternalHistoryStarred:
		return 1
	case core.ExternalHistoryAll:
		return 2
	default:
		return 0
	}
}

func indexToExtHistMode(idx int) string {
	switch idx {
	case 1:
		return core.ExternalHistoryStarred
	case 2:
		return core.ExternalHistoryAll
	default:
		return core.ExternalHistoryOff
	}
}

func (a *app) saveExternalPermissions(st *settingsState) {
	if st.syncingExtPerms {
		return
	}
	want := core.ExternalPermissions{
		HistoryMode:          indexToExtHistMode(st.extHistMode.Peek()),
		AllowLayout:          st.extAllowLayout.Peek(),
		AllowElevatedTrigger: st.extAllowElevated.Peek(),
		AllowDesktop:         st.extAllowDesktop.Peek(),
	}
	if want == a.config().ExternalPermissions() {
		return
	}
	_ = a.kernel.SetExternalPermissions(want)
}

func dynamicIslandModeIndex(mode string) int {
	switch core.NormalizeDynamicIslandMode(mode) {
	case core.DynamicIslandModeFloating:
		return 1
	case core.DynamicIslandModeNotch:
		return 2
	case core.DynamicIslandModeOff:
		return 3
	default:
		return 0
	}
}

func dynamicIslandModeForIndex(idx int) string {
	switch idx {
	case 1:
		return core.DynamicIslandModeFloating
	case 2:
		return core.DynamicIslandModeNotch
	case 3:
		return core.DynamicIslandModeOff
	default:
		return core.DynamicIslandModeAuto
	}
}

func localizedDynamicIslandModeLabels() []string {
	return []string{
		locales.AppearanceDynamicIslandModeAuto(),
		locales.AppearanceDynamicIslandModeFloating(),
		locales.AppearanceDynamicIslandModeNotch(),
		locales.AppearanceDynamicIslandModeOff(),
	}
}

func isFlowPinnedInSlots(flowID string, flows []core.Flow, slots []core.PanelSlot) bool {
	if flowID == "" {
		return true
	}
	for _, sl := range slots {
		if sl.Kind == core.SlotKindFlow && sl.FlowID == flowID {
			return true
		}
	}
	if flowIsImage(flows, flowID) {
		for _, sl := range slots {
			if sl.InputSource.Kind == core.InputScreenshot && sl.AllowOCRSwap {
				return true
			}
		}
	}
	return false
}

func shortcutTargetDisplayLabel(flowID string, flows []core.Flow, slots []core.PanelSlot, isOCR bool) string {
	if flowID == "" {
		if isOCR {
			return locales.ShortcutsTargetOCRDefault()
		}
		return locales.ShortcutsTargetPanelDefault()
	}
	name := flowNameByID(flows, flowID)
	if name == "" {
		if isOCR {
			return locales.ShortcutsTargetOCRDefault()
		}
		return locales.ShortcutsTargetPanelDefault()
	}
	if isFlowPinnedInSlots(flowID, flows, slots) {
		return name + " · " + locales.ShortcutsBadgePinned()
	}
	return name + " · " + locales.ShortcutsBadgeUnpinned()
}

func shortcutTargetChoices(flows []core.Flow, slots []core.PanelSlot, isOCR bool) ([]string, map[string]string) {
	defaultLbl := locales.ShortcutsTargetPanelDefault()
	if isOCR {
		defaultLbl = locales.ShortcutsTargetOCRDefault()
	}
	labels := []string{defaultLbl}
	byLabel := map[string]string{defaultLbl: ""}
	var pinned, unpinned []core.Flow
	for _, f := range flows {
		if !f.Enabled {
			continue
		}
		if isFlowPinnedInSlots(f.ID, flows, slots) {
			pinned = append(pinned, f)
		} else {
			unpinned = append(unpinned, f)
		}
	}
	addGroup := func(list []core.Flow, suffix string) {
		for _, f := range list {
			lbl := f.Name + " · " + suffix
			if _, exists := byLabel[lbl]; exists {
				lbl = lbl + " (" + f.ID + ")"
			}
			labels = append(labels, lbl)
			byLabel[lbl] = f.ID
		}
	}
	addGroup(pinned, locales.ShortcutsBadgePinned())
	addGroup(unpinned, locales.ShortcutsBadgeUnpinned())
	return labels, byLabel
}

func (a *app) shortcutsTab(st *settingsState) {
	c := ui.Current()
	ui.Text(locales.SettingsTabShortcuts).Style(pageTitle)
	ui.Text(locales.ShortcutsBindingSubtitle).Style(caption)

	ui.Text(locales.ShortcutsBindingTitle).Style(sectionTitle)
	renderShortcutBindingRow := func(titleFn func() string, isOCR bool, targetID *ui.Signal[string], targetLabel *ui.Signal[string], keysSig *ui.Signal[ui.KeyShortcut], recorderLabel func() string) {
		effectiveFlow := func() (core.Flow, bool) {
			fs := st.flows.Get()
			tid := targetID.Get()
			if tid == "" && isOCR {
				tid = st.ocrFlowID.Get()
				if tid == "" {
					tid = core.DefaultConfig().OCRFlowID
				}
			}
			if tid == "" {
				return core.Flow{}, false
			}
			return flowByID(fs, tid)
		}
		isPinned := func() bool {
			tid := targetID.Get()
			fs := st.flows.Get()
			sls := st.panelSlots.Get()
			if tid == "" {
				if !isOCR {
					return true
				}
				oid := st.ocrFlowID.Get()
				if oid == "" {
					oid = core.DefaultConfig().OCRFlowID
				}
				return isFlowPinnedInSlots(oid, fs, sls)
			}
			return isFlowPinnedInSlots(tid, fs, sls)
		}
		isImage := func() bool {
			if f, ok := effectiveFlow(); ok {
				return core.FlowIsImageInput(f)
			}
			return isOCR
		}
		optionsFn := func() []string {
			_ = c.Locale()
			opts, _ := shortcutTargetChoices(st.flows.Get(), st.panelSlots.Get(), isOCR)
			return opts
		}
		ui.Row().Style(settingRow).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(titleFn).Style(s.FontSize(13), s.FontWeight(s.Bold), s.NoShrink(true))
					ui.Select(targetLabel, optionsFn).Label(titleFn).Style(s.MinWidth(180), s.MaxWidth(280), s.FontSize(12))
					ui.Text(func() string {
						if isPinned() {
							return locales.ShortcutsBadgePinned()
						}
						return locales.ShortcutsBadgeUnpinned()
					}).Style(s.Dynamic(func() s.Attr {
						if isPinned() {
							return badge
						}
						return badgeAccent
					}))
					ui.Text(func() string {
						if isImage() {
							return locales.ShortcutsBadgeImage()
						}
						return locales.ShortcutsBadgeText()
					}).Style(badge)
				})
				ui.Text(func() string {
					if !isOCR && targetID.Get() == "" {
						return locales.ShortcutsDescPanelDefault()
					}
					if isImage() {
						if isPinned() {
							return locales.ShortcutsDescImagePinned()
						}
						return locales.ShortcutsDescImageUnpinned()
					}
					if isPinned() {
						return locales.ShortcutsDescTextPinned()
					}
					return locales.ShortcutsDescTextUnpinned()
				}).Style(caption)
			})
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.ShortcutRecorder(keysSig).Label(recorderLabel())
			})
		})
	}

	ui.Column().Style(group).Children(func() {
		renderShortcutBindingRow(locales.ShortcutsSlot1Label, false, st.panelTarget, st.panelTargetLabel, st.panelKeys, locales.ShortcutsSlot1Label)
		ui.Divider()
		renderShortcutBindingRow(locales.ShortcutsSlot2Label, true, st.ocrTarget, st.ocrTargetLabel, st.ocrKeys, locales.ShortcutsSlot2Label)
		ui.Show(func() bool { return st.status.Get() != "" }, func() {
			ui.Text(st.status).Style(caption, s.TextColor(func() s.Color {
				if st.statusErr.Get() {
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}))
		})
	})
	ui.Watch(func() string { return st.panelKeys.Get().Accelerator() }, func(k, prev string) { a.setShortcuts(st) })
	ui.Watch(func() string { return st.ocrKeys.Get().Accelerator() }, func(k, prev string) { a.setShortcuts(st) })
	ui.Watch(st.panelTargetLabel.Get, func(lbl, prev string) {
		if st.syncingShortcuts || lbl == "" {
			return
		}
		_, byLabel := shortcutTargetChoices(st.flows.Peek(), st.panelSlots.Peek(), false)
		fid, ok := byLabel[lbl]
		if !ok || fid == st.panelTarget.Peek() {
			return
		}
		st.panelTarget.Set(fid)
		if err := a.kernel.SetShortcutTargets(fid, st.ocrTarget.Peek()); err != nil {
			st.statusErr.Set(true)
			st.status.Set(err.Error())
		} else {
			st.statusErr.Set(false)
			st.status.Set(locales.GeneralShortcutUpdated())
		}
	})
	ui.Watch(st.ocrTargetLabel.Get, func(lbl, prev string) {
		if st.syncingShortcuts || lbl == "" {
			return
		}
		_, byLabel := shortcutTargetChoices(st.flows.Peek(), st.panelSlots.Peek(), true)
		fid, ok := byLabel[lbl]
		if !ok || fid == st.ocrTarget.Peek() {
			return
		}
		st.ocrTarget.Set(fid)
		if err := a.kernel.SetShortcutTargets(st.panelTarget.Peek(), fid); err != nil {
			st.statusErr.Set(true)
			st.status.Set(err.Error())
		} else {
			st.statusErr.Set(false)
			st.status.Set(locales.GeneralShortcutUpdated())
		}
	})

	type scRow struct {
		label func() string
		keys  func() string
	}
	staticKey := func(s string) func() string { return func() string { return s } }
	renderGroup := func(title func() string, rows []scRow) {
		ui.Text(title).Style(sectionTitle)
		ui.Column().Style(group).Children(func() {
			for _, r := range rows {
				r := r
				settingRowView(r.label, "", func() { ui.Text(r.keys).Style(badge) })
			}
		})
	}

	renderGroup(locales.ShortcutsPanelTitle, []scRow{
		{locales.ShortcutSwitchMode, func() string { return "Tab / ⇧Tab · " + cmdModeRangeText(len(st.panelSlots.Get())) }},
		{locales.ShortcutRun, staticKey("↵")},
		{locales.ShortcutNewline, staticKey("⇧↵")},
		{locales.ShortcutCopyResult, staticKey(ui.ShortcutText(ui.Cmd, ui.KeyC))},
		{locales.ShortcutCopySource, staticKey(ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyC))},
		{locales.ShortcutReplace, staticKey(ui.ShortcutText(ui.Cmd, ui.KeyEnter))},
		{locales.ShortcutRegenerate, staticKey(ui.ShortcutText(ui.Cmd, ui.KeyR))},
		{locales.ShortcutRunNthFlow, staticKey(ui.ShortcutText(ui.Alt, ui.Key1) + "–9")},
		{locales.ShortcutSwitchBranch, staticKey("← / → · " + ui.ShortcutText(ui.Alt, ui.KeyLeft) + " / " + ui.ShortcutText(ui.Alt, ui.KeyRight))},
		{locales.ShortcutOpenSettings, staticKey(ui.ShortcutText(ui.Cmd, ui.KeyComma))},
		{locales.ShortcutClose, staticKey("Esc")},
		{locales.ShortcutQuit, staticKey(ui.ShortcutText(ui.Cmd, ui.KeyQ))},
	})

	renderGroup(locales.ShortcutsFlowListTitle, []scRow{
		{locales.ShortcutSelectFlow, staticKey("↑ / ↓")},
		{locales.ShortcutRunSelectedFlow, staticKey("↵")},
		{locales.ShortcutEditFlow, staticKey(ui.ShortcutText(ui.Cmd, ui.KeyE))},
		{locales.ShortcutNewFlow, staticKey(ui.ShortcutText(ui.Cmd, ui.KeyN))},
	})

	renderGroup(locales.ShortcutsSettingsTitle, []scRow{
		{locales.ShortcutSwitchTab, func() string { return cmdModeRangeText(len(tabLabels())) }},
		{locales.ShortcutSaveEditor, staticKey(ui.ShortcutText(ui.Cmd, ui.KeyS))},
		{locales.ShortcutNewFlow, staticKey(ui.ShortcutText(ui.Cmd, ui.KeyN))},
		{locales.ShortcutCloseWindow, staticKey(ui.ShortcutText(ui.Cmd, ui.KeyW))},
	})
}

func (a *app) applyLocale(st *settingsState, tag string) {
	if a.setLocale != nil {
		a.setLocale(tag)
	}
	st.uiChosenLocale.Set(tag)
}

func (a *app) refreshUserLocalePacks(st *settingsState) {
	st.userLocalePacks.Set(listUserLocalePacks(a.dataDir, a.snapshotPendingLocaleRestart()))
}

func localeJobRatio(job aiLocaleJobState) float32 {
	if job.TotalKeys <= 0 {
		return 0
	}
	r := float32(job.DoneKeys) / float32(job.TotalKeys)
	if r < 0 {
		return 0
	}
	if r > 1 {
		return 1
	}
	return r
}

func (a *app) snapshotLocaleJob() aiLocaleJobState {
	a.localeMu.Lock()
	defer a.localeMu.Unlock()
	return a.localeJob
}

func (a *app) subscribeLocaleJob(fn func(aiLocaleJobState, bool)) func() {
	a.localeMu.Lock()
	if a.localeJobSubs == nil {
		a.localeJobSubs = make(map[int]func(aiLocaleJobState, bool))
	}
	id := a.localeJobNextSub
	a.localeJobNextSub++
	a.localeJobSubs[id] = fn
	a.localeMu.Unlock()
	return func() {
		a.localeMu.Lock()
		delete(a.localeJobSubs, id)
		a.localeMu.Unlock()
	}
}

func (a *app) publishLocaleJob(job aiLocaleJobState, refreshPacks bool) int {
	a.localeMu.Lock()
	a.localeJob = job
	subs := make([]func(aiLocaleJobState, bool), 0, len(a.localeJobSubs))
	for _, fn := range a.localeJobSubs {
		subs = append(subs, fn)
	}
	a.localeMu.Unlock()
	for _, fn := range subs {
		fn(job, refreshPacks)
	}
	return len(subs)
}

func (a *app) consumeLocaleApplyTag() string {
	a.localeMu.Lock()
	defer a.localeMu.Unlock()
	tag := a.localeJob.ApplyTag
	a.localeJob.ApplyTag = ""
	return tag
}

func (a *app) cancelLocaleJob() {
	a.localeMu.Lock()
	cancel := a.localeJobCancel
	a.localeMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (st *settingsState) tabActivity(tab int) (busy bool, badgeText string, attention bool) {
	switch tab {
	case tabProviders:
		busy = st.fetchingModels.Get() || st.sceneFetching.Get() != "" || st.testingProvider.Get() || st.loggingIn.Get() || st.orConnecting.Get()
	case tabTemplates:
		busy = st.aiBusy.Get() || st.tryBusy.Get()
	case tabAppearance:
		if st.aiLocaleBusy.Get() {
			busy = true
			pct := int(st.aiLocaleProgress.Get()*100 + 0.5)
			if pct > 0 {
				badgeText = strconv.Itoa(pct) + "%"
			} else {
				badgeText = "…"
			}
			return
		}
		for _, pk := range st.userLocalePacks.Get() {
			if pk.NeedsRestart {
				attention = true
				break
			}
		}
	case tabAbout:
		attention = st.availableUpdate.Get() != ""
	}
	return
}

func (st *settingsState) otherTabActiveTask() (tab int, title string, pct float32, hasProgress bool) {
	cur := st.tab.Get()
	if cur != tabAppearance && st.aiLocaleBusy.Get() {
		name := strings.TrimSpace(st.aiLocaleTargetName.Get())
		if name == "" {
			name = strings.TrimSpace(st.aiLocaleInput.Get())
		}
		return tabAppearance, locales.SettingsBgTaskLocale(name), st.aiLocaleProgress.Get(), true
	}
	if cur != tabTemplates && (st.aiBusy.Get() || st.tryBusy.Get()) {
		return tabTemplates, locales.SettingsBgTaskFlow(), 0, false
	}
	if cur != tabProviders && (st.loggingIn.Get() || st.orConnecting.Get() || st.testingProvider.Get()) {
		return tabProviders, locales.SettingsBgTaskProvider(), 0, false
	}
	return -1, "", 0, false
}

func (st *settingsState) applyLocaleJob(a *app, job aiLocaleJobState, refreshPacks bool) {
	st.aiLocaleBusy.Set(job.Busy)
	st.aiLocaleTargetName.Set(job.Name)
	st.aiLocaleStatus.Set(job.Status)
	st.aiLocaleStatusErr.Set(job.StatusErr)
	st.aiLocaleProgress.Set(localeJobRatio(job))
	if job.Busy && job.Tag != "" {
		st.aiLocaleInput.Set(job.Tag)
	} else if !job.Busy && job.Completed && !job.StatusErr {
		st.aiLocaleInput.Set("")
	}
	if !job.Busy && job.NeedsRestart {
		st.restartBannerDismissed.Set(false)
	}
	if refreshPacks {
		a.refreshUserLocalePacks(st)
		if applyTag := a.consumeLocaleApplyTag(); applyTag != "" {
			a.applyLocale(st, applyTag)
		} else if a.chosenLocale != nil {
			st.uiChosenLocale.Set(a.chosenLocale())
		}
	}
}

func (a *app) startGenerateLocaleFromInput(st *settingsState) {
	if a.snapshotLocaleJob().Busy {
		return
	}
	tag, _, err := resolveUserLocaleTag(st.aiLocaleInput.Peek())
	if err != nil {
		msg := locales.AppearanceAIGenInvalidTag()
		if errors.Is(err, errBuiltinLocaleTag) {
			msg = locales.AppearanceAIGenBuiltinTag()
		}
		if st != nil {
			st.aiLocaleStatusErr.Set(true)
			st.aiLocaleStatus.Set(msg)
		}
		return
	}
	a.startGenerateLocalePack(st, tag, false)
}

func (a *app) startGenerateLocalePack(st *settingsState, tag string, onlyMissing bool) {
	a.startGenerateLocalePackOpt(st, tag, onlyMissing, false)
}

func (a *app) startGenerateLocalePackAutoApply(tag string) {
	a.startGenerateLocalePackOpt(nil, tag, false, true)
}

func (a *app) startGenerateLocalePackOpt(st *settingsState, tag string, onlyMissing, autoApply bool) {
	a.localeMu.Lock()
	if a.localeJob.Busy {
		a.localeMu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	a.localeJobGen++
	myGen := a.localeJobGen
	a.localeJobCancel = cancel
	name := i18n.Autonym(tag)
	if name == "" {
		name = tag
	}
	initial := aiLocaleJobState{
		Busy:      true,
		Tag:       tag,
		Name:      name,
		Status:    locales.AppearanceAIGenStarting(name, tag),
		StatusErr: false,
	}
	a.localeJob = initial
	a.localeMu.Unlock()

	if st != nil {
		st.applyLocaleJob(a, initial, false)
	}
	a.publishLocaleJob(initial, false)

	entries := locales.SourceEntries()
	items := make([]core.LocaleEntry, len(entries))
	for i, e := range entries {
		items[i] = core.LocaleEntry{
			Key:          e.Key,
			Source:       e.Source,
			Description:  e.Description,
			Placeholders: e.Placeholders,
		}
	}
	var existing map[string]string
	if onlyMissing {
		existing = readUserLocaleCheckpoint(a.dataDir, tag)
	}
	req := core.LocaleGenRequest{
		TargetTag:  tag,
		TargetName: name,
		Entries:    items,
		Existing:   existing,
	}
	clearCancel := func() {
		a.localeMu.Lock()
		if a.localeJobGen == myGen {
			a.localeJobCancel = nil
		}
		a.localeMu.Unlock()
	}
	go func() {
		defer func() {
			cancel()
			clearCancel()
		}()
		loggedCheckpointErr := false
		parseCache := make(map[string]bool, len(entries))
		res, err := a.kernel.GenerateLocalePack(ctx, req, func(pr core.LocaleGenProgress) {
			// Checkpoint completed batches atomically to <tag>.json.partial without
			// touching <tag>.json or locales.Catalog.
			if len(pr.Messages) > 0 {
				if _, cpErr := saveUserLocalePartialCached(a.dataDir, tag, entries, pr.Messages, parseCache); cpErr != nil && !loggedCheckpointErr {
					loggedCheckpointErr = true
					log.Printf("checkpoint locale %s: %v", tag, cpErr)
				}
			}
			a.publishLocaleJob(aiLocaleJobState{
				Busy:         true,
				Tag:          tag,
				Name:         name,
				Batch:        pr.Batch,
				TotalBatches: pr.TotalBatches,
				DoneKeys:     pr.DoneKeys,
				TotalKeys:    pr.TotalKeys,
				Status:       locales.AppearanceAIGenProgress(name, tag, pr.Batch, pr.TotalBatches, pr.DoneKeys, pr.TotalKeys),
			}, false)
		})
		// Clear cancel handle before publishing Busy=false so a rapid next job
		// cannot have its cancel handle clobbered by our defer.
		clearCancel()
		if errors.Is(err, context.Canceled) {
			a.publishLocaleJob(aiLocaleJobState{
				Busy:      false,
				Tag:       tag,
				Name:      name,
				Status:    locales.AppearanceAIGenCanceled(),
				StatusErr: false,
			}, true)
			return
		}
		if err != nil {
			a.publishLocaleJob(aiLocaleJobState{
				Busy:      false,
				Tag:       tag,
				Name:      name,
				Status:    locales.AppearanceAIGenFailed(localizeCoreError(err)),
				StatusErr: true,
			}, true)
			return
		}
		hotLoaded, validCount, saveErr := saveUserLocalePackCached(a.dataDir, tag, entries, res.Messages, parseCache)
		if saveErr != nil {
			a.publishLocaleJob(aiLocaleJobState{
				Busy:      false,
				Tag:       tag,
				Name:      name,
				Status:    locales.AppearanceAIGenFailed(saveErr.Error()),
				StatusErr: true,
			}, true)
			return
		}
		if hotLoaded {
			a.clearLocalePendingRestart(tag)
			// When Settings or Onboarding is open, the subscriber applies ApplyTag
			// immediately on the UI thread. When started from Onboarding with
			// autoApply=true and no subscriber remains, apply it immediately so
			// background completion still switches the app into the requested language.
			subs := a.publishLocaleJob(aiLocaleJobState{
				Busy:      false,
				Tag:       tag,
				Name:      name,
				DoneKeys:  validCount,
				TotalKeys: len(entries),
				Completed: true,
				Status:    locales.AppearanceAIGenDoneLive(name, tag, validCount),
				StatusErr: false,
				ApplyTag:  tag,
			}, true)
			if autoApply && subs == 0 {
				if applyTag := a.consumeLocaleApplyTag(); applyTag != "" && a.setLocale != nil {
					a.setLocale(applyTag)
				}
			}
		} else {
			a.markLocalePendingRestart(tag)
			a.publishLocaleJob(aiLocaleJobState{
				Busy:         false,
				Tag:          tag,
				Name:         name,
				DoneKeys:     validCount,
				TotalKeys:    len(entries),
				Completed:    true,
				NeedsRestart: true,
				Status:       locales.AppearanceAIGenDoneRestart(name, tag, validCount, appName()),
				StatusErr:    false,
			}, true)
		}
	}()
}

func (a *app) deleteLocalePack(st *settingsState, tag string) {
	if a.snapshotLocaleJob().Busy {
		return
	}
	if err := deleteUserLocalePack(a.dataDir, tag); err != nil {
		if st != nil {
			st.aiLocaleStatusErr.Set(true)
			st.aiLocaleStatus.Set(err.Error())
		}
		return
	}
	a.clearLocalePendingRestart(tag)
	if st != nil {
		if st.uiChosenLocale.Peek() == tag {
			a.applyLocale(st, "")
		}
		a.refreshUserLocalePacks(st)
		st.aiLocaleStatusErr.Set(false)
		st.aiLocaleStatus.Set(locales.AppearanceLangDeleted(tag))
	}
}

func (a *app) aboutTab(st *settingsState) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8, 0, 6, 0)).Children(func() {
		ui.Image(mascot()).Style(s.Width(108), s.Height(108))
		ui.Text(appName).Style(s.FontSize(22), s.FontWeight(s.Bold))
		ui.Text(locales.AboutAuthorCredit).Style(caption, s.FontSize(12))
		ui.Text(locales.AppTagline).Style(s.FontSize(13), s.Margin(4, 0, 0, 0))
		ui.Text(locales.AppPrivacyNote).Style(caption)
	})

	ui.Column().Style(
		s.Width(s.Fill), s.Padding(12, 14), s.Radius(10),
		s.Background(s.Palette.Accent.Alpha(0.08)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.26)),
		s.Gap(6),
	).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(iconShield).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(locales.FreeNoticeBadge).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.Grow(1))
			ui.Button(locales.AboutOfficialSiteBtn).Style(smallButton).OnClick(func() {
				if st.openURL != nil {
					st.openURL("https://myaoi.ayuilos.me")
				}
			})
		})
		ui.Text(locales.FreeNoticeFull).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})

	ui.Text(locales.AboutUpdatesSection).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		ui.Row().Style(settingRow).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(func() string { return locales.AboutCurrentVersion(version) }).Style(s.FontWeight(s.Semibold))
					ui.Show(func() bool { return st.availableUpdate.Get() != "" }, func() {
						ui.Text(func() string { return locales.AboutUpdateAvailable(st.availableUpdate.Get()) }).Style(badgeAccent)
					})
				})
			})
			ui.Button("").Label(locales.AboutCheckUpdatesBtn).Style(smallButton, s.Gap(5)).Children(func() {
				btnIcon(iconRefresh)
				ui.Text(locales.AboutCheckUpdatesBtn).Style(s.NoWrap(true), s.MaxLines(1))
			}).OnClick(func() {
				if a.checkUpdates != nil {
					a.checkUpdates()
				}
			})
		})
		settingRowView(locales.AboutAutoCheck, "", func() {
			ui.Switch(st.autoCheckUpdates, "").Label(locales.AboutAutoCheck)
		})
		settingRowView(locales.AboutAutoDownload, "", func() {
			ui.Switch(st.autoDownloadUpdates, "").Label(locales.AboutAutoDownload)
		})
		settingRowView(locales.AboutBetaChannel, locales.AboutBetaChannelNote, func() {
			ui.Switch(st.betaUpdates, "").Label(locales.AboutBetaChannel)
		})
	})
	ui.Watch(st.autoCheckUpdates.Get, func(v, _ bool) {
		if a.setAutoChecks != nil && (a.autoChecks == nil || a.autoChecks() != v) {
			a.setAutoChecks(v)
		}
	})
	ui.Watch(st.autoDownloadUpdates.Get, func(v, _ bool) {
		if a.setAutoDownloads != nil && (a.autoDownloads == nil || a.autoDownloads() != v) {
			a.setAutoDownloads(v)
		}
	})
	ui.Watch(st.betaUpdates.Get, func(v, _ bool) {
		if v != a.config().BetaUpdates {
			_ = a.kernel.SetBetaUpdates(v)
			if a.setPrereleases != nil {
				a.setPrereleases(v)
			}
		}
	})

	ui.Text(locales.AboutDocsSection).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView(locales.AboutAIManualTitle, locales.AboutAIManualNote, func() {
			ui.Button("").Label(locales.AboutCopyManualBtn).Style(s.Dynamic(func() s.Attr {
				if st.manualCopied.Get() {
					return s.Of(copiedStyle, s.Gap(5))
				}
				return s.Of(smallButton, s.Gap(5))
			})).Children(func() {
				ui.Icon(func() *ui.SVG {
					if st.manualCopied.Get() {
						return iconCheck
					}
					return iconCopy
				}).Style(s.Width(13), s.Height(13), s.NoShrink(true))
				ui.Text(func() string {
					if st.manualCopied.Get() {
						return locales.AboutCopiedManualBtn()
					}
					return locales.AboutCopyManualBtn()
				}).Style(s.NoWrap(true), s.MaxLines(1))
			}).OnClick(func() {
				if a.clip != nil {
					_ = a.clip.Write(transfer.TextData(llmsTxt))
				}
				st.manualCopied.Set(true)
				post := st.post
				time.AfterFunc(2*time.Second, func() {
					post(func() { st.manualCopied.Set(false) })
				})
			})
		})
		settingRowView(locales.AboutRepoTitle, locales.AboutRepoNote, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Button(locales.AboutOpenRepoBtn).Style(smallButton).OnClick(func() {
					if st.openURL != nil {
						st.openURL("https://github.com/ayuilos/myaoi")
					}
				})
				ui.Button(locales.AboutReportIssueBtn).Style(smallButton).OnClick(func() {
					if st.openURL != nil {
						st.openURL("https://github.com/ayuilos/myaoi/issues")
					}
				})
			})
		})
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
	if st.customTargetLangs != nil {
		st.customTargetLangs.Set(append([]string(nil), cfg.CustomTargetLanguages...))
	}
	if st.panelSlots != nil {
		st.panelSlots.Set(append([]core.PanelSlot(nil), cfg.PanelSlots...))
		if len(cfg.PanelSlots) > 0 {
			id := st.slotSelected.Peek()
			idx := slices.IndexFunc(cfg.PanelSlots, func(sl core.PanelSlot) bool { return sl.ID == id })
			if idx < 0 {
				st.selectSlot(cfg.PanelSlots[0].ID)
			} else if id == st.slotLoadedID && st.slotOCRSwap != nil && st.slotOCRSwap.Peek() != cfg.PanelSlots[idx].AllowOCRSwap {
				st.slotOCRSwap.Set(cfg.PanelSlots[idx].AllowOCRSwap)
			}
		}
	}
	st.ocrEngine.Set(map[bool]int{true: 1, false: 0}[cfg.OCREngine == ocrAI])
	st.syncingAppearance = true
	st.theme.Set(cfg.Theme)
	st.fontSz.Set(cfg.FontSize)
	if st.themePreset != nil {
		st.themePreset.Set(cfg.ThemePreset)
	}
	if st.customThemes != nil {
		st.customThemes.Set(append([]core.CustomTheme(nil), cfg.CustomThemes...))
	}
	if st.customAccentHex != nil {
		if cfg.CustomAccent != "" {
			st.customAccentHex.Set(cfg.CustomAccent)
		} else {
			st.customAccentHex.Set(core.ResolveActiveTheme(cfg).Light.Accent)
		}
	}
	if st.glassMatIdx != nil {
		st.glassMatIdx.Set(glassMaterialIndex(runtime.GOOS, cfg.GlassMaterial))
	}
	if st.glassFrostIdx != nil {
		st.glassFrostIdx.Set(glassFrostIndex(cfg.GlassFrost))
	}
	if st.winOpacity != nil {
		st.winOpacity.Set(core.NormalizeWindowOpacity(cfg.WindowOpacity))
	}
	if st.fontFamIdx != nil {
		idx := fontFamilyIndex(cfg.FontFamily)
		st.fontFamIdx.Set(idx)
		if idx == 3 && st.customFontFam != nil {
			st.customFontFam.Set(cfg.FontFamily)
		}
	}
	if st.radiusIdx != nil {
		st.radiusIdx.Set(cornerRadiusIndex(cfg.CornerRadius))
	}
	if st.densityIdx != nil {
		st.densityIdx.Set(uiDensityIndex(cfg.UIDensity))
	}
	if st.panelWidthIdx != nil {
		st.panelWidthIdx.Set(panelWidthIndex(cfg.PanelWidthMode))
	}
	if st.motionIdx != nil {
		st.motionIdx.Set(motionStyleIndex(cfg.MotionStyle))
	}
	if st.trayStyleIdx != nil {
		st.trayStyleIdx.Set(trayStyleIndex(cfg.TrayIconStyle))
	}
	if st.diMode != nil {
		st.diMode.Set(dynamicIslandModeIndex(cfg.DynamicIslandMode))
	}
	if st.diAlwaysShow != nil {
		st.diAlwaysShow.Set(cfg.DynamicIslandAlwaysShow)
	}
	if st.diEnabled != nil {
		st.diEnabled.Set(core.NormalizeDynamicIslandMode(cfg.DynamicIslandMode) != core.DynamicIslandModeOff)
	}
	st.syncingAppearance = false
	if st.betaUpdates != nil {
		st.betaUpdates.Set(cfg.BetaUpdates)
	}
	st.providers.Set(append([]core.ProviderStatus(nil), snap.Providers...))
	name := func(id string) string {
		if p, ok := cfg.Provider(id); ok {
			return p.Name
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
	if st.ocrProtocol != nil {
		st.ocrProtocol.Set(string(core.NormalizeOCRProtocol(cfg.OCRProtocol)))
	}
	st.syncingScenes = false
	if st.ttsEngine != nil {
		st.syncingTTS = true
		ttsCfg := cfg.EffectiveTTSSettings()
		st.ttsEngine.Set(map[bool]int{true: 1, false: 0}[ttsCfg.Engine == core.TTSAI])
		ttsProvName := name(ttsCfg.Provider)
		if ttsProvName == "" {
			ttsProvName = name(cfg.TextProvider)
		}
		st.sceneTTS.Set(ttsProvName)
		st.sceneTTSModel.Set(ttsCfg.Model)
		if ttsCfg.Engine == core.TTSAI {
			st.ttsAIVoice.Set(ttsCfg.Voice)
		} else {
			st.ttsSystemVoice.Set(systemVoiceLabelForID(st.systemVoices, ttsCfg.Voice))
		}
		st.ttsRateIdx.Set(ttsRateToIndex(ttsCfg.Rate))
		st.ttsAutoIdx.Set(ttsAutoToIndex(ttsCfg.AutoSpeak))
		if st.ttsCacheAudio != nil {
			st.ttsCacheAudio.Set(ttsCfg.CacheEnabled())
		}
		st.refreshTTSCacheStats(a)
		st.syncingTTS = false
	}
	if st.custom != nil {
		st.custom.Set(append([]template(nil), cfg.Templates...))
	}
	flows := localizeFlows(snap.Flows)
	if st.flows != nil {
		st.flows.Set(flows)
	}
	if st.blocks != nil {
		st.blocks.Set(append([]core.BlockSpec(nil), snap.Blocks...))
	}
	if st.ocrFlowID != nil {
		st.ocrFlowID.Set(cfg.OCRFlowID)
	}
	if st.ocrFlowName != nil {
		if n := flowNameByID(flows, cfg.OCRFlowID); n != "" {
			st.ocrFlowName.Set(n)
		}
	}
	if st.panelTarget != nil && st.ocrTarget != nil {
		st.syncingShortcuts = true
		st.panelTarget.Set(cfg.PanelShortcutFlowID)
		st.ocrTarget.Set(cfg.OCRShortcutFlowID)
		if st.panelTargetLabel != nil {
			st.panelTargetLabel.Set(shortcutTargetDisplayLabel(cfg.PanelShortcutFlowID, flows, cfg.PanelSlots, false))
		}
		if st.ocrTargetLabel != nil {
			st.ocrTargetLabel.Set(shortcutTargetDisplayLabel(cfg.OCRShortcutFlowID, flows, cfg.PanelSlots, true))
		}
		st.syncingShortcuts = false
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
	if st.histEnabled != nil {
		st.syncingHistory = true
		hs := cfg.HistorySettings()
		st.histEnabled.Set(!hs.Paused)
		st.histSaveShot.Set(hs.SaveScreenshots)
		st.histRetDays.Set(hs.RetentionDays)
		st.histMaxEntries.Set(hs.MaxEntries)
		st.histCount.Set(a.kernel.HistoryStats().TotalAll)
		st.syncingHistory = false
	}
	if st.privMaskEnabled != nil {
		st.syncingPrivacy = true
		pm := cfg.PrivacyMaskSettings()
		st.privMaskEnabled.Set(pm.Enabled)
		st.privMaskSecrets.Set(pm.Secrets)
		st.privMaskPersonal.Set(pm.Personal)
		joinedWords := strings.Join(pm.Words, ", ")
		if st.privMaskWords.Peek() == st.privWordsSynced {
			if st.privMaskWords.Peek() != joinedWords {
				st.privMaskWords.Set(joinedWords)
			}
			st.privWordsSynced = joinedWords
		}
		joinedAllow := strings.Join(pm.Allow, ", ")
		if st.privMaskAllow.Peek() == st.privAllowSynced {
			if st.privMaskAllow.Peek() != joinedAllow {
				st.privMaskAllow.Set(joinedAllow)
			}
			st.privAllowSynced = joinedAllow
		}
		st.syncingPrivacy = false
	}
	if st.extProviders != nil {
		st.extProviders.Set(append([]string(nil), cfg.ExternalProviders...))
	}
	if st.extHistMode != nil {
		st.syncingExtPerms = true
		ep := cfg.ExternalPermissions()
		st.extHistMode.Set(extHistModeToIndex(ep.HistoryMode))
		st.extAllowLayout.Set(ep.AllowLayout)
		st.extAllowElevated.Set(ep.AllowElevatedTrigger)
		st.extAllowDesktop.Set(ep.AllowDesktop)
		st.syncingExtPerms = false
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
	for _, opt := range fetched {
		add(opt)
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

func (st *settingsState) knownModelsForScene(pid, which string, tracked bool) []modelOption {
	opts := st.knownModelsForProvider(pid, tracked)
	if which != "ocr" {
		return opts
	}
	var provs []core.ProviderStatus
	if tracked {
		provs = st.providers.Get()
	} else {
		provs = st.providers.Peek()
	}
	seen := make(map[string]bool, len(opts))
	out := make([]modelOption, 0, len(opts)+2)
	for _, o := range opts {
		if core.IsDedicatedOCRModel(o.ID) {
			o.OCR = true
			o.Images = true
		}
		seen[strings.ToLower(o.ID)] = true
		out = append(out, o)
	}
	for _, ps := range provs {
		if ps.Provider.ID == pid {
			for _, rec := range core.RecommendedOCRModels(ps.Provider.Kind, ps.Provider.CatalogID, ps.Provider.BaseURL) {
				key := strings.ToLower(rec.ID)
				if !seen[key] {
					seen[key] = true
					out = append(out, rec)
				}
			}
			break
		}
	}
	rank := func(o modelOption) int {
		switch {
		case o.OCR:
			return 0
		case o.Images:
			return 1
		case o.Free:
			return 2
		default:
			return 3
		}
	}
	slices.SortStableFunc(out, func(a, b modelOption) int {
		return rank(a) - rank(b)
	})
	return out
}

func ocrProtocolLabel(code string) string {
	switch core.NormalizeOCRProtocol(code) {
	case core.OCRProtocolChat:
		return locales.ProvidersOCRProtocolChat()
	case core.OCRProtocolMistral:
		return locales.ProvidersOCRProtocolMistral()
	case core.OCRProtocolZhipuLayout:
		return locales.ProvidersOCRProtocolZhipu()
	case core.OCRProtocolDeepSeek:
		return locales.ProvidersOCRProtocolDeepSeek()
	default:
		return locales.ProvidersOCRProtocolAuto()
	}
}

func ocrProtocolFromLabel(label string) string {
	switch label {
	case locales.ProvidersOCRProtocolChat():
		return string(core.OCRProtocolChat)
	case locales.ProvidersOCRProtocolMistral():
		return string(core.OCRProtocolMistral)
	case locales.ProvidersOCRProtocolZhipu():
		return string(core.OCRProtocolZhipuLayout)
	case locales.ProvidersOCRProtocolDeepSeek():
		return string(core.OCRProtocolDeepSeek)
	default:
		return string(core.OCRProtocolAuto)
	}
}

func ocrProtocolShortLabel(proto core.OCRProtocol) string {
	switch proto {
	case core.OCRProtocolMistral:
		return "/v1/ocr"
	case core.OCRProtocolZhipuLayout:
		return "/layout_parsing"
	case core.OCRProtocolDeepSeek:
		return "/v1/tools/ocr"
	default:
		return "/chat/completions"
	}
}

type localOCRAction struct {
	providerID string
	kind       string
	catalogID  string
	name       string
	baseURL    string
	model      string
	models     []modelOption
}

func isSameLocalEndpoint(p core.Provider, baseURL string) bool {
	if !core.IsOnDeviceLocalProvider(p) {
		return false
	}
	pb := core.NormalizeLocalBaseURL(p.BaseURL)
	tb := core.NormalizeLocalBaseURL(baseURL)
	return pb != "" && pb == tb
}

func localGatewayDetectedMeta(gw localGateway) string {
	if len(gw.Models) == 0 {
		return locales.OnboardLocalDetectedMetaNoCount()
	}
	if core.IsOnDeviceLocalProvider(core.Provider{Kind: gw.Kind, BaseURL: gw.BaseURL}) && core.PickDefaultOCRModel(gw.Models) != "" {
		return locales.OnboardLocalDetectedMetaWithOCR(len(gw.Models))
	}
	return locales.OnboardLocalDetectedMeta(len(gw.Models))
}

func (st *settingsState) detectLocalOCRAction(tracked bool) (localOCRAction, bool) {
	var gws []localGateway
	var provs []core.ProviderStatus
	var cached map[string][]modelOption
	if tracked {
		gws = st.localGateways.Get()
		provs = st.providers.Get()
		cached = st.providerModels.Get()
	} else {
		gws = st.localGateways.Peek()
		provs = st.providers.Peek()
		cached = st.providerModels.Peek()
	}
	if cand, ok := core.FindLocalOCRCandidate(gws); ok {
		act := localOCRAction{
			kind:      cand.Gateway.Kind,
			catalogID: cand.Gateway.CatalogID,
			name:      cand.Gateway.Name,
			baseURL:   cand.Gateway.BaseURL,
			model:     cand.Model,
			models:    append([]modelOption(nil), cand.Gateway.Models...),
		}
		for _, ps := range provs {
			if isSameLocalEndpoint(ps.Provider, cand.Gateway.BaseURL) {
				act.providerID = ps.Provider.ID
				act.name = ps.Provider.Name
				break
			}
		}
		return act, true
	}
	for _, ps := range provs {
		if !core.IsOnDeviceLocalProvider(ps.Provider) {
			continue
		}
		if model := core.PickDefaultOCRModel(cached[ps.Provider.ID]); model != "" {
			return localOCRAction{
				providerID: ps.Provider.ID,
				kind:       ps.Provider.Kind,
				catalogID:  ps.Provider.CatalogID,
				name:       ps.Provider.Name,
				baseURL:    ps.Provider.BaseURL,
				model:      model,
				models:     append([]modelOption(nil), cached[ps.Provider.ID]...),
			}, true
		}
	}
	return localOCRAction{}, false
}

func (a *app) applyLocalOCR(st *settingsState, act localOCRAction) {
	snap := a.kernel.Snapshot()
	cfg := snap.Config
	var prov core.Provider
	found := false
	if act.providerID != "" {
		if p, ok := cfg.ProviderExact(act.providerID); ok && isSameLocalEndpoint(p, act.baseURL) {
			prov = p
			found = true
		}
	}
	if !found {
		for _, ps := range snap.Providers {
			if isSameLocalEndpoint(ps.Provider, act.baseURL) {
				prov = ps.Provider
				found = true
				break
			}
		}
	}
	if !found {
		defaultModel := core.PickDefaultChatModel(act.models)
		if strings.TrimSpace(defaultModel) == "" {
			defaultModel = act.model
		}
		draft := core.Provider{
			ID:        cfg.NewProviderID(act.kind),
			Kind:      act.kind,
			CatalogID: act.catalogID,
			Name:      a.uniqueName(act.name, ""),
			BaseURL:   act.baseURL,
			Model:     defaultModel,
		}
		saved, err := a.kernel.SaveProvider(draft, "")
		if err != nil {
			st.sceneStatusErr.Set(true)
			st.sceneStatus.Set(localizeCoreError(err))
			return
		}
		prov = saved
		if len(act.models) > 0 {
			st.cacheProviderModels(saved.ID, act.models)
		}
		snap = a.kernel.Snapshot()
		cfg = snap.Config
	} else if len(act.models) > 0 {
		st.cacheProviderModels(prov.ID, act.models)
	}

	resolveScene := func(id, model string) core.SceneTarget {
		p, ok := cfg.Provider(id)
		if !ok {
			return core.SceneTarget{ProviderID: prov.ID}
		}
		if p.ID != id {
			model = ""
		}
		return core.SceneTarget{ProviderID: p.ID, Model: model}
	}
	text := resolveScene(cfg.TextProvider, cfg.TextModel)
	ocr := core.SceneTarget{ProviderID: prov.ID, Model: act.model}
	tpl := resolveScene(cfg.TemplateProvider, cfg.TemplateModel)
	if err := a.kernel.SetSceneAssignments(text, ocr, tpl); err != nil {
		st.sceneStatusErr.Set(true)
		st.sceneStatus.Set(localizeCoreError(err))
		return
	}
	switch core.NormalizeOCRProtocol(cfg.OCRProtocol) {
	case core.OCRProtocolMistral, core.OCRProtocolZhipuLayout, core.OCRProtocolDeepSeek:
		if err := a.kernel.SetOCRProtocol(string(core.OCRProtocolAuto)); err != nil {
			st.sceneStatusErr.Set(true)
			st.sceneStatus.Set(localizeCoreError(err))
			return
		}
	}
	if cfg.OCREngine != core.OCRAI {
		if err := a.kernel.SetOCREngine(core.OCRAI); err != nil {
			st.sceneStatusErr.Set(true)
			st.sceneStatus.Set(localizeCoreError(err))
			return
		}
	}
	st.sync(a, a.kernel.Snapshot())
	st.sceneStatusErr.Set(false)
	st.sceneStatus.Set(locales.ProvidersLocalOCRApplied(prov.Name, act.model))
}

func (st *settingsState) isProviderDirtyPeek() bool {
	if st.editing.Peek() == "" {
		return false
	}
	if st.editingNew.Peek() {
		return true
	}
	return kindOfLocalized(st.pKind.Peek()) != kindOfLocalized(st.origKind.Peek()) ||
		strings.TrimSpace(st.pName.Peek()) != strings.TrimSpace(st.origName.Peek()) ||
		strings.TrimSpace(st.pBase.Peek()) != strings.TrimSpace(st.origBase.Peek()) ||
		strings.TrimSpace(st.pModel.Peek()) != strings.TrimSpace(st.origMod.Peek()) ||
		strings.TrimSpace(st.pCatalogID.Peek()) != strings.TrimSpace(st.origCatalogID.Peek()) ||
		strings.TrimSpace(st.pKey.Peek()) != ""
}

const (
	pendingSwitchNew   = "__new__"
	pendingSwitchClose = "__close__"
)

func (a *app) providersTab(st *settingsState) {
	c := ui.Current()
	if !st.providersDiscoveryStarted {
		st.providersDiscoveryStarted = true
		dCtx, dCancel := context.WithTimeout(context.Background(), 2*time.Second)
		discoveryDone := false
		ui.OnCleanup(func() {
			dCancel()
			if !discoveryDone {
				st.providersDiscoveryStarted = false
			}
		})
		post := c.Post
		go func() {
			defer dCancel()
			gws := a.kernel.DiscoverLocalGateways(dCtx)
			if dCtx.Err() != nil {
				return
			}
			post(func() {
				discoveryDone = true
				if len(gws) > 0 {
					st.localGateways.Set(gws)
					existing := st.providers.Peek()
					for _, gw := range gws {
						if len(gw.Models) == 0 {
							continue
						}
						gwBase := core.NormalizeLocalBaseURL(gw.BaseURL)
						for _, ps := range existing {
							if core.NormalizeLocalBaseURL(ps.Provider.BaseURL) == gwBase && gwBase != "" {
								st.cacheProviderModels(ps.Provider.ID, gw.Models)
							}
						}
					}
				}
			})
		}()
	}

	pDirty := ui.NewMemo(func() bool {
		if st.editing.Get() == "" {
			return false
		}
		if st.editingNew.Get() {
			return true
		}
		return kindOfLocalized(st.pKind.Get()) != kindOfLocalized(st.origKind.Get()) ||
			strings.TrimSpace(st.pName.Get()) != strings.TrimSpace(st.origName.Get()) ||
			strings.TrimSpace(st.pBase.Get()) != strings.TrimSpace(st.origBase.Get()) ||
			strings.TrimSpace(st.pModel.Get()) != strings.TrimSpace(st.origMod.Get()) ||
			strings.TrimSpace(st.pCatalogID.Get()) != strings.TrimSpace(st.origCatalogID.Get()) ||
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
		ui.Text(locales.ProvidersTitle).Style(pageTitle, s.Grow(1))
		ui.Button(locales.ProvidersAddBtn).Style(smallButton).OnClick(func() { a.requestAddProvider(st) })
	})

	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text(locales.ProvidersScenesTitle).Style(sectionHeadText)
		ui.Text(locales.ProvidersScenesHint).Style(caption)
	})
	names := func() []string {
		var ns []string
		for _, p := range st.providers.Get() {
			ns = append(ns, p.Provider.Name)
		}
		return ns
	}
	sceneRow := func(label, note func() string, which string, provSig, modelSig *ui.Signal[string]) {
		suggestions := func() []string {
			ps, ok := st.providerByName(provSig.Get())
			if !ok {
				return nil
			}
			opts := st.knownModelsForScene(ps.Provider.ID, which, true)
			out := make([]string, len(opts))
			for i, o := range opts {
				out[i] = o.ID
			}
			return out
		}
		placeholder := func() string {
			if ps, ok := st.providerByName(provSig.Get()); ok && ps.Provider.Model != "" {
				return locales.ProvidersFollowDefaultModel(ps.Provider.Model)
			}
			return locales.ProvidersModelInputPlaceholder()
		}
		saveModel := func() {
			a.saveSceneAssignments(st)
		}
		buildMenu := func(m *ui.Menu) {
			m.Style(s.MaxHeight(260))
			ps, ok := st.providerByNamePeek(provSig.Peek())
			if !ok {
				m.Item(locales.ProvidersNoAvailableProvider()).Disabled(true)
				return
			}
			cur := strings.TrimSpace(modelSig.Peek())
			defItem := m.Item(locales.ProvidersFollowProviderDefault()).Checked(cur == "").OnClick(func() {
				modelSig.Set("")
				a.saveSceneAssignments(st)
			})
			if ps.Provider.Model != "" {
				defItem.Trailing(ps.Provider.Model)
			}
			opts := st.knownModelsForScene(ps.Provider.ID, which, false)
			if len(opts) > 0 {
				m.Separator()
				for _, opt := range opts {
					opt := opt
					it := m.Item(opt.ID).Checked(cur == opt.ID).OnClick(func() {
						modelSig.Set(opt.ID)
						a.saveSceneAssignments(st)
					})
					if opt.OCR {
						it.Trailing(locales.ProvidersTagOCR())
					} else if opt.Images {
						it.Trailing(locales.ProvidersTagVision())
					} else if opt.Free {
						it.Trailing(locales.ProvidersTagFree())
					}
				}
			}
			m.Separator()
			fetching := st.sceneFetching.Peek() == ps.Provider.ID
			fetchLabel := locales.ProvidersFetchModelsMenu()
			if fetching {
				fetchLabel = locales.ProvidersFetchingModels()
			}
			m.Item(fetchLabel).Disabled(fetching).OnClick(func() {
				a.fetchSceneModels(st, ps.Provider.ID)
			})
		}

		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Column().Style(rowLabel).Children(func() {
					ui.Text(label)
					if note != nil {
						ui.Text(note).Style(caption)
					}
				})
				ui.Show(func() bool { return strings.TrimSpace(modelSig.Get()) != "" }, func() {
					ui.Text(locales.ProvidersSceneModelCustom).Style(badgeAccent)
				}, func() {
					ui.Text(locales.ProvidersFollowDefault).Style(badge)
				})
			})
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Select(provSig, names).Label(label).Style(s.Width(148))
				ui.Autocomplete(modelSig, suggestions).Placeholder(placeholder).OnSubmit(saveModel).Label(func() string { return locales.ProvidersSceneModelLabel(label()) }).
					OnFocus(func(in bool) {
						if !in {
							saveModel()
						}
					}).Style(s.Grow(1))
				c := ui.Current()
				ui.Dynamic(func() {
					_ = c.Locale()
					ui.PopoverMenuButton(locales.ProvidersPickBtn(), buildMenu, ui.PopoverMenuButtonOptions{
						Placement: ui.Placement{Align: s.End},
					}).Label(func() string { return locales.ProvidersPickSceneModelLabel(label()) }).Style(smallButton)
				})
			})
		})
	}
	ui.Column().Style(group).Children(func() {
		sceneRow(locales.ProvidersSceneText, nil, "text", st.sceneText, st.sceneTextModel)
		ui.Divider()
		sceneRow(locales.ProvidersSceneOCR, locales.ProvidersSceneOCRNote, "ocr", st.sceneOCR, st.sceneOCRModel)
		ui.Column().Style(s.Gap(4), s.Width(s.Fill), s.Padding(2, 0, 0, 0)).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Text(locales.ProvidersOCRProtocolLabel).Style(caption, s.Grow(1))
				ui.Dynamic(func() {
					_ = c.Locale()
					protoLabel := ui.NewSignal(ocrProtocolLabel(st.ocrProtocol.Peek()))
					quietLabel := ""
					ui.Watch(st.ocrProtocol.Get, func(val, _ string) {
						want := ocrProtocolLabel(val)
						if protoLabel.Peek() != want {
							quietLabel = want
							protoLabel.Set(want)
						}
					})
					ui.Watch(protoLabel.Get, func(lbl, prev string) {
						if lbl == quietLabel {
							quietLabel = ""
							return
						}
						if st.syncingScenes || prev == "" || lbl == prev {
							return
						}
						code := ocrProtocolFromLabel(lbl)
						if code != st.ocrProtocol.Peek() {
							if err := a.kernel.SetOCRProtocol(code); err != nil {
								prevLbl := ocrProtocolLabel(st.ocrProtocol.Peek())
								quietLabel = prevLbl
								protoLabel.Set(prevLbl)
								st.sceneStatusErr.Set(true)
								st.sceneStatus.Set(localizeCoreError(err))
								return
							}
							st.ocrProtocol.Set(code)
							if st.sceneStatusErr.Peek() {
								st.sceneStatusErr.Set(false)
								st.sceneStatus.Set("")
							}
							if code != string(core.OCRProtocolAuto) && a.config().OCREngine != core.OCRAI {
								if err := a.kernel.SetOCREngine(core.OCRAI); err != nil {
									st.sceneStatusErr.Set(true)
									st.sceneStatus.Set(localizeCoreError(err))
								} else {
									st.ocrEngine.Set(1)
									st.sceneStatusErr.Set(false)
									st.sceneStatus.Set(locales.ProvidersOCREngineAutoSwitchedAI())
								}
							}
						}
					})
					ui.Select(protoLabel, []string{
						locales.ProvidersOCRProtocolAuto(),
						locales.ProvidersOCRProtocolChat(),
						locales.ProvidersOCRProtocolMistral(),
						locales.ProvidersOCRProtocolZhipu(),
						locales.ProvidersOCRProtocolDeepSeek(),
					}).Label(locales.ProvidersOCRProtocolLabel).Style(s.Width(280))
				})
			})
			ui.Text(func() string {
				ps, ok := st.providerByName(st.sceneOCR.Get())
				if !ok {
					return ""
				}
				eff := ps.Provider
				if ov := strings.TrimSpace(st.sceneOCRModel.Get()); ov != "" {
					eff.Model = ov
				}
				override := core.NormalizeOCRProtocol(st.ocrProtocol.Get())
				prof := core.ResolveOCRProfile(eff, override)
				if strings.TrimSpace(eff.Model) == "" && prof.Protocol != core.OCRProtocolDeepSeek {
					return locales.ProvidersDefaultModelUnset()
				}
				protoStr := ocrProtocolShortLabel(prof.Protocol)
				var msg string
				if override != core.OCRProtocolAuto {
					if prof.Dedicated {
						msg = locales.ProvidersOCRProfileManualDedicated(prof.Family, protoStr)
					} else {
						msg = locales.ProvidersOCRProfileManualGeneral(protoStr)
					}
				} else if prof.Dedicated {
					msg = locales.ProvidersOCRProfileDedicated(prof.Family, protoStr)
				} else {
					msg = locales.ProvidersOCRProfileGeneral(protoStr)
				}
				if prof.LocalOnDevice {
					msg += locales.ProvidersOCRProfileLocalSuffix()
				}
				return msg
			}).Style(caption)
			ui.Dynamic(func() {
				_ = c.Locale()
				curPS, hasCur := st.providerByName(st.sceneOCR.Get())
				curModel := strings.TrimSpace(st.sceneOCRModel.Get())
				override := core.NormalizeOCRProtocol(st.ocrProtocol.Get())
				engineIdx := st.ocrEngine.Get()
				act, hasAct := st.detectLocalOCRAction(true)
				sysOCR := desktopSupportsSystemOCR(a.desk)

				var curProf core.OCRModelProfile
				effModel := curModel
				if hasCur {
					eff := curPS.Provider
					if curModel != "" {
						eff.Model = curModel
					} else {
						effModel = eff.Model
					}
					curProf = core.ResolveOCRProfile(eff, override)
				}
				alreadyActive := hasCur && curProf.LocalOnDevice && curProf.Dedicated &&
					curProf.Protocol == core.OCRProtocolChat && engineIdx == 1
				showLocalBanner := hasAct && !alreadyActive
				localBannerCoversCurrent := showLocalBanner && hasCur &&
					act.providerID == curPS.Provider.ID &&
					strings.EqualFold(strings.TrimSpace(effModel), strings.TrimSpace(act.model)) &&
					curProf.Protocol == core.OCRProtocolChat
				showEngineBanner := sysOCR && engineIdx != 1 && !localBannerCoversCurrent
				if showEngineBanner || showLocalBanner {
					ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
						if showEngineBanner {
							ui.Row().Style(ocrEngineWarnBanner).Children(func() {
								ui.Icon(iconInfo).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Warning), s.NoShrink(true))
								ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
									ui.Text(locales.ProvidersOCREngineSystemTitle()).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
									ui.Text(locales.ProvidersOCREngineSystemNote()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								})
								ui.PrimaryButton(locales.ProvidersOCREngineSwitchAIBtn).Style(smallButton).OnClick(func() {
									if err := a.kernel.SetOCREngine(core.OCRAI); err != nil {
										st.sceneStatusErr.Set(true)
										st.sceneStatus.Set(localizeCoreError(err))
										return
									}
									st.sync(a, a.kernel.Snapshot())
									st.sceneStatusErr.Set(false)
									st.sceneStatus.Set(locales.ProvidersOCREngineSwitchedAI())
								})
							})
						}
						if showLocalBanner {
							ui.Row().Style(obGatewayBanner).Children(func() {
								ui.Icon(providerIcon(act.kind, act.catalogID)).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent), s.NoShrink(true))
								ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
									ui.Text(locales.ProvidersLocalOCRDetectedTitle(act.name, act.model)).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
									ui.Text(locales.ProvidersLocalOCRDetectedSub()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								})
								ui.PrimaryButton(locales.ProvidersLocalOCRUseBtn).Style(smallButton).OnClick(func() {
									a.applyLocalOCR(st, act)
								})
							})
						}
					})
				}
				if showLocalBanner {
					return
				}
				if !hasAct && hasCur && core.IsOnDeviceLocalProvider(curPS.Provider) && !curProf.Dedicated {
					switch curPS.Provider.Kind {
					case kindOllama:
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true), s.Width(s.Fill)).Children(func() {
							ui.Text(locales.ProvidersLocalOCROllamaHint).Style(caption)
							ui.Button(func() string {
								if st.ocrPullCopied.Get() {
									return locales.ProvidersLocalOCRCopied()
								}
								return locales.ProvidersLocalOCRCopyCmd()
							}).Style(linkButton).OnClick(func() {
								if a.clip != nil {
									_ = a.clip.Write(transfer.TextData("ollama pull glm-ocr"))
								}
								st.ocrPullCopyGen++
								gen := st.ocrPullCopyGen
								st.ocrPullCopied.Set(true)
								post := st.post
								if post != nil {
									time.AfterFunc(2*time.Second, func() {
										post(func() {
											if st.ocrPullCopyGen == gen {
												st.ocrPullCopied.Set(false)
											}
										})
									})
								}
							})
						})
					case kindLMStudio:
						ui.Text(locales.ProvidersLocalOCRLMStudioHint).Style(caption)
					}
				}
			})
		})
		ui.Divider()
		sceneRow(locales.ProvidersSceneTemplate, nil, "template", st.sceneTpl, st.sceneTplModel)
		ui.Divider()
		a.ttsSceneSection(st, names)
		ui.Show(func() bool { return st.sceneStatus.Get() != "" }, func() {
			ui.Text(st.sceneStatus).Style(caption, s.TextColor(func() s.Color {
				if st.sceneStatusErr.Get() {
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}))
		})
	})
	watchScene := func(which string, provSig, modelSig *ui.Signal[string]) {
		ui.Watch(provSig.Get, func(name, prev string) {
			if st.syncingScenes || name == "" || prev == "" || name == prev {
				return
			}
			cfg := a.config()
			var curID string
			switch which {
			case "text":
				curID = cfg.TextProvider
			case "ocr":
				curID = cfg.OCRProvider
			case "template":
				curID = cfg.TemplateProvider
			}
			if cur, ok := cfg.ProviderExact(curID); ok && cur.Name == name {
				return
			}
			// Switching a scene to another provider clears any model override
			// that belonged to the previous provider.
			modelSig.Set("")
			a.saveSceneAssignments(st)
		})
	}
	watchScene("text", st.sceneText, st.sceneTextModel)
	watchScene("ocr", st.sceneOCR, st.sceneOCRModel)
	watchScene("template", st.sceneTpl, st.sceneTplModel)

	ui.Row().Style(sectionHeadRow).Children(func() {
		ui.Text(locales.ProvidersConfiguredTitle).Style(sectionHeadText, s.Grow(1))
		ui.Show(func() bool { return st.providersNotice.Get() != "" }, func() {
			ui.Text(st.providersNotice).Style(caption)
		})
	})

	// Compact local gateway auto-discovery banner (Magpie / Ollama / LM Studio)
	// shown only for gateways not yet configured.
	ui.Dynamic(func() {
		_ = c.Locale()
		gws := st.localGateways.Get()
		if len(gws) == 0 {
			return
		}
		existing := st.providers.Get()
		var missing []localGateway
		for _, gw := range gws {
			already := false
			for _, ps := range existing {
				if core.GatewayMatchesProvider(gw, ps.Provider) {
					already = true
					break
				}
			}
			if !already {
				missing = append(missing, gw)
			}
		}
		if len(missing) == 0 {
			return
		}
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			for _, gw := range missing {
				gw := gw
				ui.Row().Style(obGatewayBanner).Children(func() {
					ui.Icon(providerIcon(gw.Kind, gw.CatalogID)).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent), s.NoShrink(true))
					ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
						ui.Text(locales.OnboardLocalDetectedTitle(gw.Name)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
						ui.Text(localGatewayDetectedMeta(gw)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
					ui.PrimaryButton(locales.OnboardLocalOneClick).Style(smallButton).OnClick(func() {
						a.startNewProviderFromGateway(st, gw)
					})
				})
			}
		})
	})

	// New unsaved provider draft card (only exists in memory until Saved).
	ui.Show(st.editingNew, func() {
		ui.Column().Style(cardOn).Children(func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Grow(1)).Children(func() {
					ui.Icon(func() *ui.SVG {
						return providerIcon(kindOfLocalized(st.pKind.Get()), st.pCatalogID.Get())
					}).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Text), s.NoShrink(true))
					ui.Text(func() string {
						if n := strings.TrimSpace(st.pName.Get()); n != "" {
							return locales.ProvidersNewNamed(n)
						}
						return locales.ProvidersNew()
					}).Style(s.FontWeight(s.Bold))
					ui.Text(locales.ProvidersUnsavedBadge).Style(badgeWarning)
				})
				ui.Button(locales.ProvidersCancel).Label(locales.ProvidersCancelNewLabel).Style(smallButton).OnClick(func() { a.cancelProviderEdit(st) })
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
						ui.Icon(func() *ui.SVG {
							if ps, ok := st.providerStatus(pid); ok {
								return providerIcon(ps.Provider.Kind, ps.Provider.CatalogID)
							}
							return brandIconGeneric
						}).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Text), s.NoShrink(true))
						ui.Text(func() string {
							if ps, ok := st.providerStatus(pid); ok {
								return ps.Provider.Name
							}
							return ""
						}).Style(s.FontWeight(s.Bold))
						ui.Show(func() bool {
							ps, ok := st.providerStatus(pid)
							return ok && st.sceneText.Get() == ps.Provider.Name
						}, func() { ui.Text(locales.ProvidersTagText).Style(badgeAccent) })
						ui.Show(func() bool {
							ps, ok := st.providerStatus(pid)
							return ok && st.sceneOCR.Get() == ps.Provider.Name
						}, func() { ui.Text(locales.ProvidersTagOCR).Style(badgeAccent) })
						ui.Show(func() bool {
							ps, ok := st.providerStatus(pid)
							return ok && st.sceneTpl.Get() == ps.Provider.Name
						}, func() { ui.Text(locales.ProvidersTagCompose).Style(badgeAccent) })
						ui.Show(func() bool {
							ps, ok := st.providerStatus(pid)
							return ok && st.ttsEngine != nil && st.ttsEngine.Get() == 1 && st.sceneTTS.Get() == ps.Provider.Name
						}, func() { ui.Text(locales.ProvidersTagTTS).Style(badgeAccent) })
					})
					ui.Text(func() string {
						if ps, ok := st.providerStatus(pid); ok {
							return localizedKindName(ps.Provider.Kind) + " · " + ps.Provider.BaseURL
						}
						return ""
					}).Style(caption, s.SingleLine(true))
				})
				ui.Text(func() string {
					if ps, ok := st.providerStatus(pid); ok {
						return localizedProviderBadge(ps)
					}
					return ""
				}).Style(badge)
				ui.Button(func() string {
					if isOpen() {
						return locales.ProvidersCollapse()
					}
					return locales.ProvidersConfigure()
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
					return locales.ProvidersDefaultModelUnset()
				}
				return locales.ProvidersDefaultModel(ps.Provider.Model)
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
	cfg := snap.Config
	findID := func(name, fallback string) string {
		for _, p := range snap.Providers {
			if p.Provider.Name == name {
				return p.Provider.ID
			}
		}
		if p, ok := cfg.Provider(fallback); ok {
			return p.ID
		}
		return fallback
	}
	prevOCRProv, prevOCRModel := cfg.OCRProvider, cfg.OCRModel
	text := core.SceneTarget{ProviderID: findID(st.sceneText.Peek(), cfg.TextProvider), Model: strings.TrimSpace(st.sceneTextModel.Peek())}
	ocr := core.SceneTarget{ProviderID: findID(st.sceneOCR.Peek(), cfg.OCRProvider), Model: strings.TrimSpace(st.sceneOCRModel.Peek())}
	tpl := core.SceneTarget{ProviderID: findID(st.sceneTpl.Peek(), cfg.TemplateProvider), Model: strings.TrimSpace(st.sceneTplModel.Peek())}
	if err := a.kernel.SetSceneAssignments(text, ocr, tpl); err != nil {
		st.sync(a, snap)
		st.sceneStatusErr.Set(true)
		st.sceneStatus.Set(localizeCoreError(err))
		return
	}
	if st.sceneStatusErr.Peek() {
		st.sceneStatusErr.Set(false)
		st.sceneStatus.Set("")
	}
	if ocr.ProviderID != prevOCRProv || ocr.Model != prevOCRModel {
		after := a.kernel.Snapshot().Config
		if after.OCREngine != core.OCRAI {
			if effProv, ok := after.SceneProvider("ocr"); ok {
				prof := core.ResolveOCRProfile(effProv, core.NormalizeOCRProtocol(after.OCRProtocol))
				if prof.Dedicated {
					if err := a.kernel.SetOCREngine(core.OCRAI); err != nil {
						st.sceneStatusErr.Set(true)
						st.sceneStatus.Set(localizeCoreError(err))
					} else {
						st.ocrEngine.Set(1)
						st.sceneStatusErr.Set(false)
						st.sceneStatus.Set(locales.ProvidersOCREngineAutoSwitchedAI())
					}
				}
			}
		}
	}
}

var (
	ttsRateValues = []float64{0.75, 1.0, 1.25, 1.5}
	ttsAutoValues = []string{core.TTSAutoOff, core.TTSAutoSource, core.TTSAutoResult}
)

func ttsRateToIndex(rate float64) int {
	best, bestDiff := 1, 10.0
	for i, r := range ttsRateValues {
		d := r - rate
		if d < 0 {
			d = -d
		}
		if d < bestDiff {
			best, bestDiff = i, d
		}
	}
	return best
}

func ttsAutoToIndex(mode string) int {
	switch core.NormalizeTTSAutoSpeak(mode) {
	case core.TTSAutoSource:
		return 1
	case core.TTSAutoResult:
		return 2
	default:
		return 0
	}
}

func systemVoiceLabel(v systemVoiceInfo) string {
	name := strings.TrimSpace(v.Name)
	if name == "" {
		name = strings.TrimSpace(v.ID)
	}
	if lang := strings.TrimSpace(v.Language); lang != "" {
		return name + " (" + lang + ")"
	}
	return name
}

func systemVoiceLabelForID(voices []systemVoiceInfo, id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return locales.TtsSystemVoiceAuto()
	}
	for _, v := range voices {
		if v.ID == id || v.Name == id {
			return systemVoiceLabel(v)
		}
	}
	return locales.TtsSystemVoiceAuto()
}

func systemVoiceIDFromLabel(voices []systemVoiceInfo, label string) string {
	label = strings.TrimSpace(label)
	if label == "" || label == locales.TtsSystemVoiceAuto() {
		return ""
	}
	for _, v := range voices {
		if systemVoiceLabel(v) == label {
			return v.ID
		}
	}
	return ""
}

func (a *app) onSettings(fn func(*settingsState)) {
	if a == nil || fn == nil {
		return
	}
	if pw := a.panelWinAtomic.Load(); pw != nil {
		if pw.IsDestroyed() {
			return
		}
		pw.Update(func() {
			if sw := a.settingsWin; sw != nil && !sw.IsDestroyed() {
				sw.Update(func() {
					if a.settings != nil && a.settingsWin == sw && !sw.IsDestroyed() {
						fn(a.settings)
					}
				})
			}
		})
		return
	}
	if st := a.settings; st != nil && st.post != nil {
		st.post(func() {
			if a.settings == st {
				fn(st)
			}
		})
	}
}

func (st *settingsState) refreshTTSCacheStats(a *app) {
	if st == nil || a == nil || a.kernel == nil {
		return
	}
	stats := a.kernel.TTSCacheStats()
	if st.ttsCacheFiles != nil {
		st.ttsCacheFiles.Set(stats.Files)
	}
	if st.ttsCacheBytes != nil {
		st.ttsCacheBytes.Set(stats.Bytes)
	}
}

func formatCacheByteSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", max(n, 0))
	}
}

func (a *app) ttsCacheSettingRow(st *settingsState) {
	settingRowView(locales.TtsCacheAudioLabel, locales.TtsCacheAudioNote, func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return st.ttsCacheFiles.Get() > 0 }, func() {
				ui.Text(func() string {
					return locales.TtsCacheStatsCount(
						strconv.Itoa(st.ttsCacheFiles.Get()),
						formatCacheByteSize(st.ttsCacheBytes.Get()),
					)
				}).Style(caption, s.NoWrap(true))
				ui.Button(locales.TtsCacheClearBtn).Style(smallButton).OnClick(func() {
					_ = a.kernel.ClearTTSCache()
					st.refreshTTSCacheStats(a)
				})
			})
			ui.Switch(st.ttsCacheAudio, "").Label(locales.TtsCacheAudioLabel)
		})
	})
	cacheMounted := false
	ui.Watch(st.ttsCacheAudio.Get, func(v, prev bool) {
		if !cacheMounted {
			cacheMounted = true
			return
		}
		if st.syncingTTS || st.syncingScenes || v == prev {
			return
		}
		_ = a.kernel.SetTTSCacheEnabled(v)
	})
}

func (a *app) ttsSceneSection(st *settingsState, names func() []string) {
	c := ui.Current()
	isPreviewing := func() bool {
		return st.ttsPreviewing != nil && st.ttsPreviewing.Get()
	}
	sysVoiceOptions := func() []string {
		out := make([]string, 0, len(st.systemVoices)+1)
		out = append(out, locales.TtsSystemVoiceAuto())
		for _, v := range st.systemVoices {
			out = append(out, systemVoiceLabel(v))
		}
		return out
	}
	ttsModelSuggestions := func() []string {
		ps, ok := st.providerByName(st.sceneTTS.Get())
		if !ok {
			return core.RecommendedTTSModels(core.KindOpenAI)
		}
		recs := core.RecommendedTTSModels(ps.Provider.Kind)
		fetched := st.ttsModels.Get()[ps.Provider.ID]
		if len(fetched) == 0 {
			return recs
		}
		seen := make(map[string]bool, len(fetched)+len(recs))
		out := make([]string, 0, len(fetched)+len(recs))
		for _, m := range fetched {
			if m.ID != "" && !seen[m.ID] {
				seen[m.ID] = true
				out = append(out, m.ID)
			}
		}
		for _, id := range recs {
			if id != "" && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		return out
	}
	ttsVoiceSuggestions := func() []string {
		ps, ok := st.providerByName(st.sceneTTS.Get())
		if !ok {
			return core.RecommendedTTSVoices(core.KindOpenAI)
		}
		curModel := strings.TrimSpace(st.sceneTTSModel.Get())
		if curModel == "" {
			if recs := core.RecommendedTTSModels(ps.Provider.Kind); len(recs) > 0 {
				curModel = recs[0]
			}
		}
		for _, m := range st.ttsModels.Get()[ps.Provider.ID] {
			if strings.EqualFold(m.ID, curModel) {
				if m.VoiceExcluded {
					return nil
				}
				return m.Voices
			}
		}
		return core.RecommendedTTSVoicesForModel(ps.Provider.Kind, curModel)
	}
	saveTTS := func() {
		a.saveTTSSettings(st)
	}
	buildTTSMenu := func(m *ui.Menu) {
		m.Style(s.MaxHeight(260))
		ps, ok := st.providerByNamePeek(st.sceneTTS.Peek())
		if !ok {
			m.Item(locales.ProvidersNoAvailableProvider()).Disabled(true)
			return
		}
		cur := strings.TrimSpace(st.sceneTTSModel.Peek())
		recs := core.RecommendedTTSModels(ps.Provider.Kind)
		defItem := m.Item(locales.ProvidersFollowProviderDefault()).Checked(cur == "").OnClick(func() {
			st.sceneTTSModel.Set("")
			st.ttsAIVoice.Set("")
			saveTTS()
		})
		if len(recs) > 0 {
			defItem.Trailing(recs[0])
		}
		fetched := st.ttsModels.Peek()[ps.Provider.ID]
		clearIncompatibleVoice := func(modelID string, voices []string, excluded bool) {
			curVoice := strings.TrimSpace(st.ttsAIVoice.Peek())
			if curVoice == "" {
				return
			}
			if excluded {
				st.ttsAIVoice.Set("")
				return
			}
			if len(voices) > 0 {
				if !slices.Contains(voices, curVoice) {
					st.ttsAIVoice.Set("")
				}
				return
			}
			fallback := core.RecommendedTTSVoicesForModel(ps.Provider.Kind, modelID)
			if len(fallback) == 0 || !slices.Contains(fallback, curVoice) {
				st.ttsAIVoice.Set("")
			}
		}
		if len(fetched) > 0 {
			m.Separator()
			for _, item := range fetched {
				item := item
				it := m.Item(item.ID).Checked(cur == item.ID).OnClick(func() {
					st.sceneTTSModel.Set(item.ID)
					clearIncompatibleVoice(item.ID, item.Voices, item.VoiceExcluded)
					saveTTS()
				})
				if item.Free || strings.HasSuffix(strings.ToLower(item.ID), ":free") {
					it.Trailing(locales.ProvidersTagFree())
				}
			}
		} else if len(recs) > 0 {
			m.Separator()
			for _, id := range recs {
				id := id
				it := m.Item(id).Checked(cur == id).OnClick(func() {
					st.sceneTTSModel.Set(id)
					clearIncompatibleVoice(id, nil, false)
					saveTTS()
				})
				if strings.HasSuffix(strings.ToLower(id), ":free") {
					it.Trailing(locales.ProvidersTagFree())
				}
			}
		}
		m.Separator()
		fetching := st.ttsFetching.Peek() == ps.Provider.ID
		fetchLabel := locales.ProvidersFetchModelsMenu()
		if fetching {
			fetchLabel = locales.ProvidersFetchingModels()
		}
		m.Item(fetchLabel).Disabled(fetching).OnClick(func() {
			a.fetchTTSModels(st, ps.Provider.ID)
		})
	}

	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(settingRow).Children(func() {
			ui.Text(locales.ProvidersSceneTTS).Style(s.Grow(1))
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.ttsEngine, locales.TtsEngineSystem(), locales.TtsEngineAI()).Label(locales.ProvidersSceneTTS)
			})
			ui.Button("").Label(func() string {
				if isPreviewing() {
					return locales.TtsPreviewStopBtn()
				}
				return locales.TtsPreviewBtn()
			}).Style(smallButton, s.Gap(4), s.NoShrink(true)).Children(func() {
				ui.Icon(func() *ui.SVG {
					if isPreviewing() {
						return iconStopSquare
					}
					return iconVolume
				}).Style(s.Width(13), s.Height(13), s.NoShrink(true))
				ui.Text(func() string {
					if isPreviewing() {
						return locales.TtsPreviewStopBtn()
					}
					return locales.TtsPreviewBtn()
				}).Style(s.NoWrap(true), s.MaxLines(1))
			}).OnClick(func() {
				a.togglePreviewSettingsTTS(st)
			})
		})

		ui.Show(func() bool { return st.ttsEngine.Get() == 0 }, func() {
			ui.Select(st.ttsSystemVoice, sysVoiceOptions).Label(locales.TtsVoiceLabel).Style(s.Width(s.Fill))
		}, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Select(st.sceneTTS, names).Label(locales.ProvidersSceneTTS).Style(s.Width(148))
				ui.Autocomplete(st.sceneTTSModel, ttsModelSuggestions).Placeholder(func() string {
					if ps, ok := st.providerByName(st.sceneTTS.Get()); ok {
						if recs := core.RecommendedTTSModels(ps.Provider.Kind); len(recs) > 0 {
							return recs[0]
						}
					}
					return "gpt-4o-mini-tts"
				}).OnSubmit(saveTTS).OnFocus(func(in bool) {
					if !in {
						saveTTS()
					}
				}).Label(locales.ProvidersSceneTTS).Style(s.Grow(1))
				ui.Dynamic(func() {
					_ = c.Locale()
					ui.PopoverMenuButton(locales.ProvidersPickBtn(), buildTTSMenu, ui.PopoverMenuButtonOptions{
						Placement: ui.Placement{Align: s.End},
					}).Label(func() string { return locales.ProvidersPickSceneModelLabel(locales.ProvidersSceneTTS()) }).Style(smallButton)
				})
				ui.Autocomplete(st.ttsAIVoice, ttsVoiceSuggestions).Placeholder(locales.TtsVoiceLabel).OnSubmit(saveTTS).OnFocus(func(in bool) {
					if !in {
						saveTTS()
					}
				}).Label(locales.TtsVoiceLabel).Style(s.Width(116))
			})
			ui.Show(func() bool {
				ps, ok := st.providerByName(st.sceneTTS.Get())
				return ok && !core.ProviderSupportsAITTS(ps.Provider)
			}, func() {
				ui.Text(locales.TtsProviderUnsupportedWarn).Style(caption, s.TextColor(s.Palette.Warning))
			})
		})

		settingRowView(locales.TtsRateLabel, "", func() {
			ui.Segmented(st.ttsRateIdx, "0.75×", "1.0×", "1.25×", "1.5×").Label(locales.TtsRateLabel)
		})
		settingRowView(locales.TtsAutoSpeakLabel, "", func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.ttsAutoIdx, locales.TtsAutoOff(), locales.TtsAutoSource(), locales.TtsAutoResult()).Label(locales.TtsAutoSpeakLabel)
			})
		})
		a.ttsCacheSettingRow(st)
	})

	engMounted := false
	ui.Watch(st.ttsEngine.Get, func(v, prev int) {
		if !engMounted {
			engMounted = true
			return
		}
		if st.syncingTTS || st.syncingScenes || v == prev {
			return
		}
		a.saveTTSSettings(st)
	})
	sysVoiceMounted := false
	ui.Watch(st.ttsSystemVoice.Get, func(v, prev string) {
		if !sysVoiceMounted {
			sysVoiceMounted = true
			return
		}
		if st.syncingTTS || st.syncingScenes || v == "" || v == prev {
			return
		}
		a.saveTTSSettings(st)
	})
	sceneTTSMounted := false
	ui.Watch(st.sceneTTS.Get, func(name, prev string) {
		if !sceneTTSMounted {
			sceneTTSMounted = true
			return
		}
		if st.syncingTTS || st.syncingScenes || name == "" || prev == "" || name == prev {
			return
		}
		st.sceneTTSModel.Set("")
		st.ttsAIVoice.Set("")
		a.saveTTSSettings(st)
	})
	rateMounted := false
	ui.Watch(st.ttsRateIdx.Get, func(v, prev int) {
		if !rateMounted {
			rateMounted = true
			return
		}
		if st.syncingTTS || st.syncingScenes || v == prev {
			return
		}
		a.saveTTSSettings(st)
	})
	autoMounted := false
	ui.Watch(st.ttsAutoIdx.Get, func(v, prev int) {
		if !autoMounted {
			autoMounted = true
			return
		}
		if st.syncingTTS || st.syncingScenes || v == prev {
			return
		}
		a.saveTTSSettings(st)
	})
}

func (a *app) saveTTSSettings(st *settingsState) {
	if st == nil || st.syncingTTS || st.syncingScenes {
		return
	}
	snap := a.kernel.Snapshot()
	cfg := snap.Config
	eng := core.TTSSystem
	if st.ttsEngine.Peek() == 1 {
		eng = core.TTSAI
	}
	provID := cfg.TTSProvider
	if ps, ok := st.providerByNamePeek(st.sceneTTS.Peek()); ok {
		provID = ps.Provider.ID
	}
	voice := ""
	if eng == core.TTSAI {
		voice = strings.TrimSpace(st.ttsAIVoice.Peek())
	} else {
		voice = systemVoiceIDFromLabel(st.systemVoices, st.ttsSystemVoice.Peek())
	}
	rateIdx := min(max(st.ttsRateIdx.Peek(), 0), len(ttsRateValues)-1)
	autoIdx := min(max(st.ttsAutoIdx.Peek(), 0), len(ttsAutoValues)-1)
	if err := a.kernel.SetTTSSettings(core.TTSSettings{
		Engine:        eng,
		Provider:      provID,
		Model:         strings.TrimSpace(st.sceneTTSModel.Peek()),
		Voice:         voice,
		Rate:          ttsRateValues[rateIdx],
		AutoSpeak:     ttsAutoValues[autoIdx],
		CacheDisabled: st.ttsCacheAudio != nil && !st.ttsCacheAudio.Peek(),
	}); err != nil {
		st.sceneStatusErr.Set(true)
		st.sceneStatus.Set(localizeCoreError(err))
		return
	}
	if st.sceneStatusErr.Peek() {
		st.sceneStatusErr.Set(false)
		st.sceneStatus.Set("")
	}
}

func (a *app) togglePreviewSettingsTTS(st *settingsState) {
	if a.tts == nil {
		return
	}
	if a.tts.activeTarget() == "settings-preview" {
		a.stopTTS()
		return
	}
	a.saveTTSSettings(st)
	if err := a.tts.start(context.Background(), speakOptions{
		Target: "settings-preview",
		Text:   locales.TtsPreviewSample(),
	}); err != nil {
		st.sceneStatusErr.Set(true)
		st.sceneStatus.Set(localizeCoreError(err))
	}
}

func (a *app) fetchTTSModels(st *settingsState, providerID string) {
	if providerID == "" || st.ttsFetching.Peek() != "" {
		return
	}
	st.ttsFetching.Set(providerID)
	st.sceneStatusErr.Set(false)
	st.sceneStatus.Set(locales.ProvidersFetchingModels())
	post := st.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := a.kernel.ListTTSModels(ctx, providerID)
		if post == nil {
			return
		}
		post(func() {
			st.ttsFetching.Set("")
			if err != nil {
				st.sceneStatusErr.Set(true)
				st.sceneStatus.Set(locales.ProvidersFetchFailed(localizeCoreError(err)))
				return
			}
			prev := st.ttsModels.Peek()
			next := make(map[string][]core.TTSModelInfo, len(prev)+1)
			for k, v := range prev {
				next[k] = v
			}
			next[providerID] = list
			st.ttsModels.Set(next)
			st.sceneStatusErr.Set(false)
			st.sceneStatus.Set(locales.ProvidersSceneFetched(len(list)))
		})
	}()
}

func (a *app) fetchSceneModels(st *settingsState, providerID string) {
	if providerID == "" || st.sceneFetching.Peek() != "" {
		return
	}
	st.sceneFetching.Set(providerID)
	st.sceneStatusErr.Set(false)
	st.sceneStatus.Set(locales.ProvidersFetchingModels())
	post := st.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := a.kernel.ListModels(ctx, providerID)
		post(func() {
			st.sceneFetching.Set("")
			if err != nil {
				st.sceneStatusErr.Set(true)
				st.sceneStatus.Set(locales.ProvidersFetchFailed(localizeCoreError(err)))
				return
			}
			st.cacheProviderModels(providerID, list)
			st.sceneStatusErr.Set(false)
			st.sceneStatus.Set(locales.ProvidersSceneFetched(len(list)))
		})
	}()
}

func defaultBaseURLForKind(kind string) string {
	if core.IsLocalKind(kind) {
		return core.DefaultLocalBaseURL(kind)
	}
	return kindBaseURL(kind)
}

func (st *settingsState) resetProviderWork() {
	st.loginGen++
	if st.loginCancel != nil {
		st.loginCancel()
		st.loginCancel = nil
	}
	st.loggingIn.Set(false)
	st.cgCallbackFallback.Set(false)
	st.cgCallbackURL.Set("")
	st.cgCallbackCh = nil
	st.fetchGen++
	if st.fetchCancel != nil {
		st.fetchCancel()
		st.fetchCancel = nil
	}
	st.fetchingModels.Set(false)
	st.testGen++
	if st.testCancel != nil {
		st.testCancel()
		st.testCancel = nil
	}
	st.testingProvider.Set(false)
}

func (st *settingsState) editProvider(a *app, id string) {
	snap := a.kernel.Snapshot()
	ps, ok := providerStatusOf(snap, id)
	if !ok {
		return
	}
	st.resetProviderWork()
	p := ps.Provider
	st.editingNew.Set(false)
	st.editing.Set(id)
	kname := localizedKindName(p.Kind)
	st.pKind.Set(kname)
	st.pName.Set(p.Name)
	st.pBase.Set(p.BaseURL)
	st.pModel.Set(p.Model)
	st.pCatalogID.Set(p.CatalogID)
	st.origKind.Set(kname)
	st.origName.Set(p.Name)
	st.origBase.Set(p.BaseURL)
	st.origMod.Set(p.Model)
	st.origCatalogID.Set(p.CatalogID)
	st.pKey.Set("")
	st.pHasKey.Set(ps.HasKey)
	st.modelList.Set(append([]modelOption(nil), st.providerModels.Peek()[id]...))
	st.pStatus.Set("")
	st.pStatusErr.Set(false)
	st.providersNotice.Set("")
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	st.wbAccount.Set(ps.AccountName)
	st.cgCallbackFallback.Set(false)
	st.cgCallbackURL.Set("")
	st.loggingIn.Set(false)
	st.testingProvider.Set(false)
	st.resetCatalogPicker()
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
	st.resetProviderWork()
	draftID := cfg.NewProviderID(kind)
	kname := localizedKindName(kind)
	name := a.uniqueName(kname, draftID)
	base := defaultBaseURLForKind(kind)
	st.editingNew.Set(true)
	st.editing.Set(draftID)
	st.pKind.Set(kname)
	st.pName.Set(name)
	st.pBase.Set(base)
	st.pModel.Set("")
	st.pCatalogID.Set("")
	st.origKind.Set("")
	st.origName.Set("")
	st.origBase.Set("")
	st.origMod.Set("")
	st.origCatalogID.Set("")
	st.pKey.Set("")
	st.pHasKey.Set(false)
	st.modelList.Set(nil)
	st.pStatus.Set("")
	st.pStatusErr.Set(false)
	st.providersNotice.Set("")
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	st.wbAccount.Set("")
	st.loggingIn.Set(false)
	st.testingProvider.Set(false)
	st.resetCatalogPicker()
}

func (a *app) startNewProviderFromGateway(st *settingsState, gw localGateway) {
	st.resetProviderWork()
	cfg := a.config()
	draftID := cfg.NewProviderID(gw.Kind)
	kname := localizedKindName(gw.Kind)
	name := a.uniqueName(gw.Name, draftID)
	st.pLoadingEditor = st.editing.Peek() != "" && st.pKind.Peek() != kname
	st.editingNew.Set(true)
	st.editing.Set(draftID)
	st.pKind.Set(kname)
	st.pName.Set(name)
	st.pBase.Set(gw.BaseURL)
	st.pCatalogID.Set(gw.CatalogID)
	if len(gw.Models) > 0 {
		st.pModel.Set(core.PickDefaultChatModel(gw.Models))
	} else {
		st.pModel.Set("")
	}
	st.origKind.Set("")
	st.origName.Set("")
	st.origBase.Set("")
	st.origMod.Set("")
	st.origCatalogID.Set("")
	st.pKey.Set("")
	st.pHasKey.Set(false)
	st.modelList.Set(append([]modelOption(nil), gw.Models...))
	st.pStatus.Set("")
	st.pStatusErr.Set(false)
	st.providersNotice.Set("")
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	st.wbAccount.Set("")
	st.loggingIn.Set(false)
	st.testingProvider.Set(false)
	st.resetCatalogPicker()
}

// resetCatalogPicker closes the catalog search of the editor and clears it.
func (st *settingsState) resetCatalogPicker() {
	st.pCatalogOpen.Set(false)
	st.pCatalogQuery.Set("")
}

func (a *app) ensureSettingsCatalog(st *settingsState) {
	st.pCatalogHits.Set(a.kernel.SearchCatalogProviders(st.pCatalogQuery.Peek(), 8))
	if st.pCatalogStarted {
		return
	}
	st.pCatalogStarted = true
	st.pCatalogBusy.Set(true)
	post := st.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.kernel.RefreshCatalog(ctx)
		if post == nil {
			return
		}
		post(func() {
			st.pCatalogBusy.Set(false)
			st.pCatalogHits.Set(a.kernel.SearchCatalogProviders(st.pCatalogQuery.Peek(), 8))
		})
	}()
}

// applySettingsCatalogProvider fills the editor from a service of the catalog.
// No model is suggested: whoever picks one knows which they want.
func (a *app) applySettingsCatalogProvider(st *settingsState, cp catalogProvider) {
	st.resetProviderWork()
	prevBase := strings.TrimSpace(st.pBase.Peek())
	st.pCatalogID.Set(cp.ID)
	st.pName.Set(a.uniqueName(cp.Name, st.editing.Peek()))
	st.pBase.Set(cp.API)
	if prevBase != strings.TrimSpace(cp.API) {
		st.modelList.Set(nil)
		st.pModel.Set("")
	}
	st.pStatus.Set("")
	st.pStatusErr.Set(false)
	st.pCatalogOpen.Set(false)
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
	st.resetProviderWork()
	if st.pKind.Peek() != st.origKind.Peek() {
		st.pLoadingEditor = true
	}
	st.pKind.Set(st.origKind.Peek())
	st.pName.Set(st.origName.Peek())
	st.pBase.Set(st.origBase.Peek())
	st.pModel.Set(st.origMod.Peek())
	st.pCatalogID.Set(st.origCatalogID.Peek())
	st.pKey.Set("")
	st.pStatus.Set("")
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	st.pCatalogOpen.Set(false)
}

func (a *app) cancelProviderEdit(st *settingsState) {
	st.resetProviderWork()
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
	st.resetCatalogPicker()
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

// orConnectEditor is the OpenRouter row of the provider editor: one click
// connects the account, filling and keeping the key the flow yields.
func (a *app) orConnectEditor(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Column().Style(rowLabel).Children(func() {
			ui.Text(locales.ProvidersORAccount).Style(s.FontWeight(s.Bold))
			ui.Text(locales.ProvidersORAccountNote).Style(caption)
		})
		ui.Show(st.orConnecting, func() {
			ui.Text(locales.ProvidersBrowserAuthWait).Style(statusText)
			ui.Button(locales.ProvidersCancelAuth).Style(smallButton).OnClick(func() {
				if st.orCancel != nil {
					st.orCancel()
				}
			})
		}, func() {
			ui.Button(locales.ProvidersORConnect).Style(smallButton).OnClick(func() { a.settingsORSignIn(st) })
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
					st.pStatusErr.Set(true)
					st.pStatus.Set(locales.ProvidersConnectFailed(localizeCoreError(err)))
				}
				return
			}
			st.pStatusErr.Set(false)
			if isNew {
				st.pKey.Set(key)
				st.pStatus.Set(locales.ProvidersORConnectedNew())
				return
			}
			st.pHasKey.Set(true)
			st.pStatus.Set(locales.ProvidersORConnected())
		})
	}()
}

// cgSignInEditor is the ChatGPT subscription OAuth sign-in section of the provider editor.
func (a *app) cgSignInEditor(st *settingsState) {
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(settingRow).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Text(locales.ProvidersChatGPTAccount).Style(s.FontWeight(s.Bold))
				ui.Text(func() string {
					if st.wbAccount.Get() != "" {
						return locales.ProvidersSignedInAs(st.wbAccount.Get())
					}
					return locales.ProvidersChatGPTNote()
				}).Style(caption)
			})
			ui.Show(func() bool { return st.wbAccount.Get() != "" }, func() {
				ui.Button(locales.ProvidersSignOut).Style(smallButton).OnClick(func() {
					_ = a.kernel.SignOutChatGPT(st.editing.Peek())
					st.wbAccount.Set("")
				})
			}, func() {
				ui.Show(st.loggingIn, func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text(locales.ProvidersWaitBrowserLogin).Style(statusText)
						ui.Show(func() bool { return !st.cgCallbackFallback.Get() }, func() {
							ui.Button(locales.ProvidersCallbackPasteToggle).Style(linkButton).OnClick(func() {
								st.cgCallbackFallback.Set(true)
							})
						})
						ui.Button(locales.ProvidersCancelLogin).Style(smallButton).OnClick(func() {
							if st.loginCancel != nil {
								st.loginCancel()
							}
						})
					})
				}, func() {
					ui.PrimaryButton(locales.ProvidersSignInChatGPT).Style(smallButton).OnClick(func() { a.settingsChatGPTSignIn(st) })
				})
			})
		})
		ui.Show(func() bool { return st.loggingIn.Get() && st.cgCallbackFallback.Get() }, func() {
			ui.Column().Style(s.Gap(6), s.Width(s.Fill), s.Padding(8, 10), s.Radius(8),
				s.Background(s.Palette.Warning.Alpha(0.08)), s.BorderColor(s.Palette.Warning.Alpha(0.32)), s.BorderWidth(1)).Children(func() {
				ui.Text(locales.ProvidersCallbackFallbackHint).Style(caption, s.TextColor(s.Palette.Warning))
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.TextInput(st.cgCallbackURL).Placeholder(locales.ProvidersCallbackPlaceholder).Label(locales.ProvidersCallbackPasteToggle).Style(s.Grow(1))
					ui.PrimaryButton(locales.ProvidersCallbackSubmit).Style(smallButton).OnClick(func() {
						raw := strings.TrimSpace(st.cgCallbackURL.Peek())
						if raw != "" && st.cgCallbackCh != nil {
							select {
							case st.cgCallbackCh <- raw:
							default:
							}
						}
					})
				})
			})
		})
	})
}

func (a *app) settingsChatGPTSignIn(st *settingsState) {
	if st.loggingIn.Peek() {
		return
	}
	st.loggingIn.Set(true)
	st.cgCallbackFallback.Set(false)
	st.cgCallbackURL.Set("")
	st.pStatus.Set("")
	st.pStatusErr.Set(false)
	st.loginGen++
	gen := st.loginGen
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	st.loginCancel = cancel
	cbCh := make(chan string, 1)
	st.cgCallbackCh = cbCh
	post := st.post
	isNew := st.editingNew.Peek()
	p, _, formErr := a.formProvider(st)
	if formErr == nil && strings.TrimSpace(p.BaseURL) == "" {
		p.BaseURL = core.ChatGPTBackendAPI
	}
	go func() {
		defer cancel()
		var account string
		var err error
		if formErr == nil {
			account, err = a.kernel.SignInChatGPT(ctx, p, core.ChatGPTSignInOptions{
				OpenURL: func(u string) { post(func() { st.openURL(u) }) },
				OnPortBusy: func() {
					post(func() {
						if st.loginGen == gen {
							st.cgCallbackFallback.Set(true)
						}
					})
				},
				ManualCallback: cbCh,
			})
		} else {
			err = formErr
		}
		post(func() {
			if st.loginGen != gen {
				return
			}
			st.loginCancel = nil
			st.loggingIn.Set(false)
			st.cgCallbackFallback.Set(false)
			st.cgCallbackURL.Set("")
			st.cgCallbackCh = nil
			if err != nil {
				if ctx.Err() == nil {
					st.pStatusErr.Set(true)
					st.pStatus.Set(locales.ProvidersSignInFailed(localizeCoreError(err)))
				}
				return
			}
			if isNew {
				if saved, saveErr := a.kernel.SaveProvider(p, ""); saveErr == nil {
					p = saved
					st.editingNew.Set(false)
					st.editing.Set(saved.ID)
					st.origKind.Set(localizedKindName(saved.Kind))
					st.origName.Set(saved.Name)
					st.origBase.Set(saved.BaseURL)
					st.origMod.Set(saved.Model)
				}
			}
			st.wbAccount.Set(account)
			st.pStatusErr.Set(false)
			st.pStatus.Set(locales.ProvidersSignInOK())
			a.fetchProviderModelsWith(st, p, "", true)
		})
	}()
}

// wbSignInEditor is the WorkBuddy sign-in of the provider editor.
func (a *app) wbSignInEditor(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Column().Style(rowLabel).Children(func() {
			ui.Text(locales.ProvidersWBAccount).Style(s.FontWeight(s.Bold))
			ui.Text(func() string {
				if st.wbAccount.Get() != "" {
					return locales.ProvidersSignedInAs(st.wbAccount.Get())
				}
				if st.pHasKey.Get() {
					return locales.ProvidersWBUsingKey()
				}
				return locales.ProvidersWBNote()
			}).Style(caption)
		})
		ui.Show(func() bool { return st.wbAccount.Get() != "" }, func() {
			ui.Button(locales.ProvidersSignOut).Style(smallButton).OnClick(func() {
				_ = a.kernel.SignOutWorkBuddy(st.editing.Peek())
				st.wbAccount.Set("")
			})
		}, func() {
			ui.Show(st.loggingIn, func() {
				ui.Text(locales.ProvidersWaitBrowserLogin).Style(statusText)
				ui.Button(locales.ProvidersCancelLogin).Style(smallButton).OnClick(func() {
					if st.loginCancel != nil {
						st.loginCancel()
					}
				})
			}, func() {
				ui.PrimaryButton(locales.ProvidersSignIn).Style(smallButton).OnClick(func() { a.settingsSignIn(st) })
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
	st.pStatusErr.Set(false)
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
					st.pStatusErr.Set(true)
					st.pStatus.Set(locales.ProvidersSignInFailed(localizeCoreError(err)))
				}
				return
			}
			if isNew {
				if saved, saveErr := a.kernel.SaveProvider(p, ""); saveErr == nil {
					p = saved
					st.editingNew.Set(false)
					st.editing.Set(saved.ID)
					st.origKind.Set(localizedKindName(saved.Kind))
					st.origName.Set(saved.Name)
					st.origBase.Set(saved.BaseURL)
					st.origMod.Set(saved.Model)
				}
			}
			st.wbAccount.Set(account)
			st.pStatusErr.Set(false)
			st.pStatus.Set(locales.ProvidersSignInOK())
			a.fetchProviderModelsWith(st, p, "", true)
		})
	}()
}

func (a *app) providerEditorBody(st *settingsState, pDirty *ui.Memo[bool]) {
	c := ui.Current()
	ui.OnCleanup(st.resetProviderWork)
	kinds := func() []string {
		out := make([]string, 0, len(providerKinds))
		for _, k := range providerKinds {
			out = append(out, localizedKindName(k.Kind))
		}
		return out
	}
	ui.Column().Style(s.Gap(10), s.Width(s.Fill), s.Padding(4, 0, 0, 0)).Children(func() {
		// Dirty-state micro banner with one-click revert.
		ui.Show(func() bool { return pDirty.Get() && !st.editingNew.Get() }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(6, 10), s.Radius(8),
				s.Background(s.Palette.Warning.Alpha(0.08)), s.BorderColor(s.Palette.Warning.Alpha(0.28)), s.BorderWidth(1), s.Width(s.Fill)).Children(func() {
				ui.Text(locales.ProvidersDirtyBanner).Style(caption, s.TextColor(s.Palette.Warning), s.Grow(1))
				ui.Button(locales.ProvidersRevert).Style(linkButton).OnClick(func() { a.revertProviderEdits(st) })
			})
		})

		// Unsaved-changes guard when attempting to switch/close while dirty.
		ui.Show(func() bool { return st.pendingSwitchID.Get() != "" }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(8, 10), s.Radius(8),
				s.Background(s.Palette.Danger.Alpha(0.07)), s.BorderColor(s.Palette.Danger.Alpha(0.30)), s.BorderWidth(1), s.Width(s.Fill)).Children(func() {
				ui.Text(locales.ProvidersDiscardPrompt).Style(caption, s.TextColor(s.Palette.Danger), s.Grow(1))
				ui.Button(locales.ProvidersDiscardBtn).Style(dangerBtnText).OnClick(func() { a.applyPendingSwitch(st) })
				ui.Button(locales.ProvidersKeepEditing).Style(smallButton).OnClick(func() { st.pendingSwitchID.Set("") })
			})
		})

		settingRowView(locales.ProvidersType, "", func() { ui.Select(st.pKind, kinds).Label(locales.ProvidersType) })
		ui.Show(func() bool { return kindOfLocalized(st.pKind.Get()) == kindCustom }, func() {
			catalogProviderPickerView(st.pCatalogOpen, st.pCatalogQuery, st.pCatalogHits, st.pCatalogBusy,
				func() { a.ensureSettingsCatalog(st) },
				func(cp catalogProvider) { a.applySettingsCatalogProvider(st, cp) })
		})
		labeled(locales.ProvidersName, func() {
			ui.TextInput(st.pName).Placeholder(locales.ProvidersName).Label(locales.ProvidersName).Style(fieldStyle)
		})
		ui.Show(func() bool { return kindOfLocalized(st.pKind.Get()) != kindChatGPT }, func() {
			labeled(locales.ProvidersBaseURL, func() {
				ui.TextInput(st.pBase).Placeholder("https://api.openai.com/v1").Label(locales.ProvidersBaseURL).Style(fieldStyle)
			})
		})
		ui.Show(func() bool { return kindOfLocalized(st.pKind.Get()) == kindChatGPT }, func() { a.cgSignInEditor(st) })
		ui.Show(func() bool { return kindOfLocalized(st.pKind.Get()) == kindWorkbuddy }, func() { a.wbSignInEditor(st) })
		ui.Show(func() bool { return kindOfLocalized(st.pKind.Get()) == kindOpenRouter }, func() { a.orConnectEditor(st) })
		ui.Show(func() bool { return kindOfLocalized(st.pKind.Get()) == kindMagpie }, func() {
			ui.Text(locales.OnboardBlurbMagpie).Style(caption)
		})
		ui.Show(func() bool { return kindOfLocalized(st.pKind.Get()) == kindOllama }, func() {
			ui.Text(locales.OnboardBlurbOllama).Style(caption)
		})
		ui.Show(func() bool { return kindOfLocalized(st.pKind.Get()) == kindLMStudio }, func() {
			ui.Text(locales.OnboardBlurbLMStudio).Style(caption)
		})
		ui.Show(func() bool { return kindOfLocalized(st.pKind.Get()) != kindChatGPT }, func() {
			ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
				ui.Text(func() string {
					if !st.editingNew.Get() {
						if ps, ok := st.providerStatus(st.editing.Get()); ok && ps.MaskedKey != "" {
							return locales.ProvidersKeySavedLabel(ps.MaskedKey)
						}
					}
					return "API Key"
				}).Style(caption)
				ui.TextInput(st.pKey).Password(true).Placeholder(func() string {
					if kindOfLocalized(st.pKind.Get()) == kindWorkbuddy {
						return locales.ProvidersKeyWBPlaceholder()
					}
					if core.IsKeylessKind(kindOfLocalized(st.pKind.Get())) {
						return locales.ProvidersKeyOptionalPlaceholder()
					}
					if st.pHasKey.Get() {
						return locales.ProvidersKeySavedPlaceholder()
					}
					return "API Key"
				}).Label("API Key").Style(fieldStyle)
			})
		})
		ui.Dynamic(func() {
			_ = c.Locale()
			if u := providerKeyURL(kindOfLocalized(st.pKind.Get())); u != "" {
				ui.Link(locales.ProvidersKeyLink(), u).Style(s.FontSize(12)).Label(locales.ProvidersKeyLinkLabel())
			}
		})
		ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
			ui.Text(locales.ProvidersDefaultModelCaption).Style(caption)
			ui.Row().Style(settingRow).Children(func() {
				ui.TextInput(st.pModel).Placeholder(locales.ProvidersModelPlaceholder).Label(locales.ProvidersModelLabel).Style(s.Grow(1))
				ui.Button(func() string {
					if st.fetchingModels.Get() {
						return locales.ProvidersFetchingBtn()
					}
					return locales.ProvidersFetchModelsBtn()
				}).Style(smallButton).Disabled(st.fetchingModels.Get).OnClick(func() { a.fetchProviderModels(st) })
			})
			ui.Show(func() bool { return len(st.modelList.Get()) > 0 }, func() {
				ui.Combobox(st.pModel, modelIDs(st.modelList)).Placeholder(locales.ProvidersFilterModelsPlaceholder).Label(locales.ProvidersSelectModelLabel).Style(s.Width(s.Fill))
			})
		})

		ui.Show(func() bool { return st.pStatus.Get() != "" }, func() {
			ui.Text(st.pStatus).Style(statusText, s.TextColor(func() s.Color {
				if st.pStatusErr.Get() {
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}))
		})

		ui.Row().Style(settingRow).Children(func() {
			ui.Show(func() bool { return !st.editingNew.Get() }, func() {
				ui.Show(st.confirmDelete, func() {
					ui.Text(locales.ProvidersConfirmDeletePrompt).Style(caption, s.TextColor(s.Palette.Danger))
					ui.Button(locales.ProvidersConfirmDeleteBtn).Style(dangerBtnSolid).OnClick(func() { a.deleteProvider(st) })
					ui.Button(locales.ProvidersKeepBtn).Style(smallButton).OnClick(func() { st.confirmDelete.Set(false) })
				}, func() {
					ui.Button(locales.ProvidersDeleteBtn).Style(dangerBtnText).Disabled(func() bool { return len(st.providers.Get()) <= 1 }).OnClick(func() { st.confirmDelete.Set(true) })
				})
			})
			ui.Spacer()
			ui.Button(func() string {
				if st.testingProvider.Get() {
					return locales.ProvidersTestingBtn()
				}
				return locales.ProvidersTestBtn()
			}).Style(smallButton).Disabled(st.testingProvider).OnClick(func() { a.testProvider(st) })
			ui.Button(func() string {
				if pDirty.Get() || st.editingNew.Get() {
					return locales.ProvidersCancel()
				}
				return locales.ProvidersClose()
			}).Style(smallButton).OnClick(func() { a.cancelProviderEdit(st) })
			ui.Button("").Label(locales.ProvidersSaveBtn).Style(s.Dynamic(func() s.Attr {
				if pDirty.Get() {
					return s.Of(primaryBtnStyle, s.Gap(4))
				}
				return s.Of(smallButton, s.Gap(4))
			})).Children(func() {
				ui.Text(locales.ProvidersSaveBtn).Style(s.NoWrap(true), s.MaxLines(1))
				ui.Show(func() bool { return cmdHeld(c) && pDirty.Get() }, func() {
					ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyS)).Style(kbdBadgeOnAccent)
				})
			}).Disabled(func() bool { return !pDirty.Get() }).OnClick(func() { a.saveProvider(st) })
		})
	})
	ui.Watch(st.pCatalogQuery.Get, func(q, prev string) {
		if q != prev {
			st.pCatalogHits.Set(a.kernel.SearchCatalogProviders(q, 8))
		}
	})
	ui.Watch(st.pKind.Get, func(k, prev string) {
		if st.pLoadingEditor {
			st.pLoadingEditor = false
			return
		}
		if prev == "" || k == prev {
			return
		}
		st.resetProviderWork()
		prevKind := kindOfLocalized(prev)
		nextKind := kindOfLocalized(k)
		hadCatalog := st.pCatalogID.Peek() != ""
		if nextKind == kindChatGPT {
			st.pBase.Set(core.ChatGPTBackendAPI)
		} else if b := strings.TrimSpace(st.pBase.Peek()); b == "" || b == defaultBaseURLForKind(prevKind) || hadCatalog {
			st.pBase.Set(defaultBaseURLForKind(nextKind))
		}
		if nextKind != kindCustom {
			st.pCatalogID.Set("")
			st.pCatalogOpen.Set(false)
		}
		if n := st.pName.Peek(); n == "" || strings.HasPrefix(n, prev) || hadCatalog {
			st.pName.Set(a.uniqueName(k, st.editing.Peek()))
		}
	})
}

// formProvider returns the provider the editor shows and the unsaved key typed in it.
func (a *app) formProvider(st *settingsState) (provider, string, error) {
	p := provider{
		ID:        st.editing.Peek(),
		Kind:      kindOfLocalized(st.pKind.Peek()),
		CatalogID: strings.TrimSpace(st.pCatalogID.Peek()),
		Name:      strings.TrimSpace(st.pName.Peek()),
		BaseURL:   strings.TrimSpace(st.pBase.Peek()),
		Model:     strings.TrimSpace(st.pModel.Peek()),
	}
	if p.Kind == kindChatGPT {
		p.BaseURL = core.ChatGPTBackendAPI
	}
	if p.Name == "" {
		p.Name = localizedKindName(p.Kind)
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
		st.pStatusErr.Set(true)
		st.pStatus.Set(localizeCoreError(err))
		return
	}
	p, err = a.kernel.SaveProvider(p, key)
	if err != nil {
		st.pStatusErr.Set(true)
		st.pStatus.Set(locales.ProvidersSaveFailed(localizeCoreError(err)))
		return
	}
	if models := st.modelList.Peek(); len(models) > 0 {
		st.cacheProviderModels(p.ID, models)
	}
	st.pKey.Set("")
	st.pHasKey.Set(st.pHasKey.Peek() || key != "")
	st.pName.Set(p.Name)
	st.origKind.Set(localizedKindName(p.Kind))
	st.origName.Set(p.Name)
	st.origBase.Set(p.BaseURL)
	st.origMod.Set(p.Model)
	st.origCatalogID.Set(p.CatalogID)
	st.editingNew.Set(false)
	st.editing.Set("")
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	st.pStatus.Set("")
	st.pStatusErr.Set(false)
	st.resetCatalogPicker()
	st.providersNotice.Set(locales.ProvidersSavedNotice(p.Name))
}

func (a *app) deleteProvider(st *settingsState) {
	name := st.origName.Peek()
	if err := a.kernel.DeleteProvider(st.editing.Peek()); err != nil {
		st.pStatusErr.Set(true)
		st.pStatus.Set(localizeCoreError(err))
		st.confirmDelete.Set(false)
		return
	}
	st.editing.Set("")
	st.editingNew.Set(false)
	st.confirmDelete.Set(false)
	st.pendingSwitchID.Set("")
	st.resetCatalogPicker()
	if name != "" {
		st.providersNotice.Set(locales.ProvidersDeletedNotice(name))
	}
}

// fetchProviderModels lists the models of the provider the editor shows.
func (a *app) fetchProviderModels(st *settingsState) {
	p, key, err := a.formProvider(st)
	if err != nil {
		st.pStatusErr.Set(true)
		st.pStatus.Set(localizeCoreError(err))
		return
	}
	a.fetchProviderModelsWith(st, p, key, false)
}

func (a *app) fetchProviderModelsWith(st *settingsState, p provider, key string, silent bool) {
	if st.fetchingModels.Peek() {
		return
	}
	if st.fetchCancel != nil {
		st.fetchCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	st.fetchCancel = cancel
	st.fetchGen++
	gen := st.fetchGen
	st.fetchingModels.Set(true)
	if !silent {
		st.pStatusErr.Set(false)
		st.pStatus.Set(locales.ProvidersFetchingModels())
	}
	post := st.post
	go func() {
		defer cancel()
		list, err := a.kernel.ListDraftModels(ctx, p, key)
		post(func() {
			if gen != st.fetchGen {
				return
			}
			st.fetchCancel = nil
			st.fetchingModels.Set(false)
			if err != nil {
				st.pStatusErr.Set(true)
				st.pStatus.Set(locales.ProvidersFetchFailed(localizeCoreError(err)))
				return
			}
			st.modelList.Set(list)
			st.cacheProviderModels(p.ID, list)
			if st.pModel.Peek() == "" && len(list) > 0 {
				if pick := core.PickDefaultChatModel(list); pick != "" {
					st.pModel.Set(pick)
				}
			}
			st.pStatusErr.Set(false)
			st.pStatus.Set(locales.ProvidersModelsFound(len(list)))
		})
	}()
}

func (a *app) testProvider(st *settingsState) {
	if st.testingProvider.Peek() {
		return
	}
	p, key, err := a.formProvider(st)
	if err != nil {
		st.pStatusErr.Set(true)
		st.pStatus.Set(localizeCoreError(err))
		return
	}
	if st.testCancel != nil {
		st.testCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	st.testCancel = cancel
	st.testGen++
	gen := st.testGen
	st.testingProvider.Set(true)
	st.pStatusErr.Set(false)
	st.pStatus.Set(locales.ProvidersTestingStatus())
	post := st.post
	go func() {
		defer cancel()
		start := time.Now()
		result, err := a.kernel.TestProvider(ctx, p, key)
		post(func() {
			if gen != st.testGen {
				return
			}
			st.testCancel = nil
			st.testingProvider.Set(false)
			if err != nil {
				st.pStatusErr.Set(true)
				st.pStatus.Set(locales.ProvidersConnectFailed(localizeCoreError(err)))
				return
			}
			st.pStatusErr.Set(false)
			st.pStatus.Set(locales.ProvidersTestOK(strconv.FormatFloat(time.Since(start).Seconds(), 'f', 1, 64), firstLine(result.Text)))
		})
	}()
}
