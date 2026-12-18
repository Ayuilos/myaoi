package main

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	themeCardStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(8, 10), s.Radius(10), s.Grow(1), s.Width(0),
		s.Background(s.Palette.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)),
		s.Cursor(s.CursorPointer),
	)
	themeCardActiveStyle = s.Of(
		themeCardStyle,
		s.Background(s.Palette.Accent.Alpha(0.10)),
		s.BorderWidth(1.5), s.BorderColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.14)), s.BorderColor(s.Palette.Accent)),
	)
)

func localizedPresetName(id, fallback string) string {
	switch id {
	case core.ThemePresetKaki:
		return locales.AppearancePresetKakiName()
	case core.ThemePresetCerulean:
		return locales.AppearancePresetCeruleanName()
	case core.ThemePresetMatcha:
		return locales.AppearancePresetMatchaName()
	case core.ThemePresetObsidian:
		return locales.AppearancePresetObsidianName()
	case core.ThemePresetNord:
		return locales.AppearancePresetNordName()
	case core.ThemePresetRose:
		return locales.AppearancePresetRoseName()
	default:
		return fallback
	}
}

func localizedPresetSub(id, fallback string) string {
	switch id {
	case core.ThemePresetKaki:
		return locales.AppearancePresetKakiSub()
	case core.ThemePresetCerulean:
		return locales.AppearancePresetCeruleanSub()
	case core.ThemePresetMatcha:
		return locales.AppearancePresetMatchaSub()
	case core.ThemePresetObsidian:
		return locales.AppearancePresetObsidianSub()
	case core.ThemePresetNord:
		return locales.AppearancePresetNordSub()
	case core.ThemePresetRose:
		return locales.AppearancePresetRoseSub()
	default:
		if fallback != "" {
			return fallback
		}
		return locales.AppearanceCustomBadge()
	}
}

func glassMaterialIndex(goos, mat string) int {
	m := core.NormalizeGlassMaterial(mat)
	if goos == "windows" {
		switch m {
		case core.GlassMaterialMica:
			return 1
		case core.GlassMaterialSolid:
			return 2
		default:
			return 0 // acrylic / frosted
		}
	}
	switch m {
	case core.GlassMaterialClear:
		return 1
	case core.GlassMaterialSolid:
		return 2
	default:
		return 0 // frosted
	}
}

func glassMaterialForIndex(goos string, idx int) string {
	if goos == "windows" {
		switch idx {
		case 1:
			return core.GlassMaterialMica
		case 2:
			return core.GlassMaterialSolid
		default:
			return core.GlassMaterialAcrylic
		}
	}
	switch idx {
	case 1:
		return core.GlassMaterialClear
	case 2:
		return core.GlassMaterialSolid
	default:
		return core.GlassMaterialFrosted
	}
}

func localizedGlassMaterialLabels() []string {
	if runtime.GOOS == "windows" {
		return []string{
			locales.AppearanceGlassAcrylic(),
			locales.AppearanceGlassMica(),
			locales.AppearanceGlassSolid(),
		}
	}
	return []string{
		locales.AppearanceGlassFrosted(),
		locales.AppearanceGlassClear(),
		locales.AppearanceGlassSolid(),
	}
}

func glassFrostIndex(frost string) int {
	switch core.NormalizeGlassFrost(frost) {
	case core.GlassFrostClear:
		return 0
	case core.GlassFrostDense:
		return 2
	default:
		return 1
	}
}

func glassFrostForIndex(idx int) string {
	switch idx {
	case 0:
		return core.GlassFrostClear
	case 2:
		return core.GlassFrostDense
	default:
		return core.GlassFrostBalanced
	}
}

func fontFamilyIndex(fam string) int {
	switch core.NormalizeFontFamily(fam) {
	case core.FontFamilySans:
		return 0
	case core.FontFamilySerif:
		return 1
	case core.FontFamilyMono:
		return 2
	default:
		return 3
	}
}

func fontFamilyForIndex(idx int, custom string) string {
	switch idx {
	case 0:
		return core.FontFamilySans
	case 1:
		return core.FontFamilySerif
	case 2:
		return core.FontFamilyMono
	default:
		if strings.TrimSpace(custom) == "" {
			return core.FontFamilySans
		}
		return core.NormalizeFontFamily(custom)
	}
}

func cornerRadiusIndex(r int) int {
	switch core.NormalizeCornerRadius(r) {
	case 4:
		return 0
	case 12:
		return 2
	default:
		return 1
	}
}

func cornerRadiusForIndex(idx int) int {
	switch idx {
	case 0:
		return 4
	case 2:
		return 12
	default:
		return 8
	}
}

func uiDensityIndex(d string) int {
	switch core.NormalizeUIDensity(d) {
	case core.UIDensityCompact:
		return 0
	case core.UIDensityRoomy:
		return 2
	default:
		return 1
	}
}

func uiDensityForIndex(idx int) string {
	switch idx {
	case 0:
		return core.UIDensityCompact
	case 2:
		return core.UIDensityRoomy
	default:
		return core.UIDensityStandard
	}
}

func panelWidthIndex(w string) int {
	switch core.NormalizePanelWidthMode(w) {
	case core.PanelWidthCompact:
		return 0
	case core.PanelWidthWide:
		return 2
	default:
		return 1
	}
}

func panelWidthModeForIndex(idx int) string {
	switch idx {
	case 0:
		return core.PanelWidthCompact
	case 2:
		return core.PanelWidthWide
	default:
		return core.PanelWidthStandard
	}
}

func motionStyleIndex(m string) int {
	switch core.NormalizeMotionStyle(m) {
	case core.MotionStyleMinimal:
		return 1
	case core.MotionStyleOff:
		return 2
	default:
		return 0
	}
}

func motionStyleForIndex(idx int) string {
	switch idx {
	case 1:
		return core.MotionStyleMinimal
	case 2:
		return core.MotionStyleOff
	default:
		return core.MotionStyleSilk
	}
}

func trayStyleIndex(t string) int {
	if core.NormalizeTrayIconStyle(t) == core.TrayIconColor {
		return 1
	}
	return 0
}

func trayStyleForIndex(idx int) string {
	if idx == 1 {
		return core.TrayIconColor
	}
	return core.TrayIconTemplate
}

func (st *settingsState) customThemeByID(id string) (core.CustomTheme, bool) {
	for _, ct := range st.customThemes.Get() {
		if ct.ID == id {
			return ct, true
		}
	}
	return core.CustomTheme{}, false
}

func (a *app) updateAppearanceAndRefresh(st *settingsState, upd core.AppearanceUpdate) error {
	if err := a.kernel.UpdateAppearance(upd); err != nil {
		return err
	}
	if st != nil && st.post != nil {
		st.post(func() { applyConfigTheme(a.config()) })
	}
	return nil
}

func (a *app) applyCustomAccent(st *settingsState) {
	hex, ok := core.NormalizeHexColor(st.customAccentHex.Peek())
	if !ok {
		st.themeNotice.Set(localizeCoreError(core.ErrInvalidHexColor))
		st.themeNoticeErr.Set(true)
		return
	}
	st.customAccentHex.Set(hex)
	st.themeNotice.Set("")
	st.themeNoticeErr.Set(false)
	if err := a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{CustomAccent: &hex}); err != nil {
		st.themeNotice.Set(localizeCoreError(err))
		st.themeNoticeErr.Set(true)
	}
}

func (a *app) saveCurrentCustomTheme(st *settingsState) {
	hex, ok := core.NormalizeHexColor(st.customAccentHex.Peek())
	if !ok {
		st.themeNotice.Set(localizeCoreError(core.ErrInvalidHexColor))
		st.themeNoticeErr.Set(true)
		return
	}
	l, d, err := core.DeriveThemeFromAccent(hex)
	if err != nil {
		st.themeNotice.Set(localizeCoreError(err))
		st.themeNoticeErr.Set(true)
		return
	}
	name := strings.TrimSpace(st.customThemeName.Peek())
	if name == "" {
		name = hex
	}
	saved, err := a.kernel.SaveCustomTheme(core.CustomTheme{
		Name:  name,
		Sub:   locales.AppearanceCustomBadge(),
		Light: l,
		Dark:  d,
	})
	if err != nil {
		st.themeNotice.Set(localizeCoreError(err))
		st.themeNoticeErr.Set(true)
		return
	}
	_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{ThemePreset: &saved.ID})
	st.customThemeName.Set("")
	st.themeNotice.Set(locales.AppearanceThemeSavedNotice(saved.Name))
	st.themeNoticeErr.Set(false)
}

func (a *app) cancelDraftTheme(st *settingsState) {
	st.aiThemeGen++
	if st.aiThemeCancel != nil {
		st.aiThemeCancel()
		st.aiThemeCancel = nil
	}
	st.aiThemeBusy.Set(false)
	st.aiThemeStatus.Set("")
	st.aiThemeStatusErr.Set(false)
}

func (a *app) startDraftTheme(st *settingsState) {
	prompt := strings.TrimSpace(st.aiThemePrompt.Peek())
	if prompt == "" {
		return
	}
	if st.aiThemeCancel != nil {
		st.aiThemeCancel()
	}
	st.aiThemeGen++
	gen := st.aiThemeGen
	ctx, cancel := context.WithCancel(context.Background())
	st.aiThemeCancel = cancel
	st.aiThemeBusy.Set(true)
	st.aiThemeStatus.Set(locales.AppearanceAIDraftingStatus())
	st.aiThemeStatusErr.Set(false)

	post := st.post
	go func() {
		draft, err := a.kernel.DraftTheme(ctx, prompt)
		post(func() {
			if a.settings != st || st.aiThemeGen != gen || ctx.Err() != nil {
				return
			}
			st.aiThemeBusy.Set(false)
			st.aiThemeCancel = nil
			if err != nil {
				st.aiThemeStatus.Set(localizeCoreError(err))
				st.aiThemeStatusErr.Set(true)
				return
			}
			// Capture snapshot for 1-click Revert before applying AI preview.
			if st.aiThemeRevertSnap == nil {
				cur := a.config()
				st.aiThemeRevertSnap = &cur
			}
			dCopy := draft
			st.aiThemeDraft.Set(&dCopy)

			upd := core.AppearanceUpdate{}
			pal := draft.Theme
			upd.CustomPalette = &pal
			if draft.Mode != "" {
				if idx, ok := core.ParseThemeMode(draft.Mode); ok {
					upd.Theme = &idx
				}
			}
			if draft.GlassMaterial != "" {
				gm := draft.GlassMaterial
				upd.GlassMaterial = &gm
			}
			if draft.GlassFrost != "" {
				gf := draft.GlassFrost
				upd.GlassFrost = &gf
			}
			if draft.CornerRadius > 0 {
				cr := draft.CornerRadius
				upd.CornerRadius = &cr
			}
			if draft.UIDensity != "" {
				ud := draft.UIDensity
				upd.UIDensity = &ud
			}
			if draft.FontFamily != "" {
				ff := draft.FontFamily
				upd.FontFamily = &ff
			}
			if draft.MotionStyle != "" {
				ms := draft.MotionStyle
				upd.MotionStyle = &ms
			}
			if err := a.updateAppearanceAndRefresh(st, upd); err != nil {
				st.aiThemeStatus.Set(localizeCoreError(err))
				st.aiThemeStatusErr.Set(true)
				return
			}
			st.aiThemeStatus.Set(locales.AppearanceAIAppliedStatus(draft.Name))
			st.aiThemeStatusErr.Set(false)
		})
	}()
}

func (a *app) revertAIThemeDraft(st *settingsState) {
	snap := st.aiThemeRevertSnap
	if snap == nil {
		return
	}
	st.aiThemeRevertSnap = nil
	st.aiThemeDraft.Set(nil)
	t, p, acc := snap.Theme, snap.ThemePreset, snap.CustomAccent
	gm, gf, op := snap.GlassMaterial, snap.GlassFrost, snap.WindowOpacity
	cr, ud, ff, ms := snap.CornerRadius, snap.UIDensity, snap.FontFamily, snap.MotionStyle
	var pal *core.CustomTheme
	if snap.CustomPalette != nil {
		cp := *snap.CustomPalette
		pal = &cp
	}
	_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{
		Theme:         &t,
		ThemePreset:   &p,
		CustomAccent:  &acc,
		CustomPalette: pal,
		GlassMaterial: &gm,
		GlassFrost:    &gf,
		WindowOpacity: &op,
		CornerRadius:  &cr,
		UIDensity:     &ud,
		FontFamily:    &ff,
		MotionStyle:   &ms,
	})
	st.aiThemeStatus.Set(locales.AppearanceAIRevertedStatus())
	st.aiThemeStatusErr.Set(false)
}

func (a *app) saveAIThemeDraft(st *settingsState) {
	draft := st.aiThemeDraft.Peek()
	if draft == nil {
		return
	}
	saved, err := a.kernel.SaveCustomTheme(draft.Theme)
	if err != nil {
		st.aiThemeStatus.Set(localizeCoreError(err))
		st.aiThemeStatusErr.Set(true)
		return
	}
	_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{ThemePreset: &saved.ID})
	st.aiThemeRevertSnap = nil
	st.aiThemeDraft.Set(nil)
	st.aiThemeStatus.Set(locales.AppearanceThemeSavedNotice(saved.Name))
	st.aiThemeStatusErr.Set(false)
}

func (a *app) appearanceTab(st *settingsState) {
	c := ui.Current()
	packTags := ui.NewMemoFunc(func() []string {
		pks := st.userLocalePacks.Get()
		out := make([]string, len(pks))
		for i, pk := range pks {
			out[i] = pk.Tag
		}
		return out
	}, slices.Equal)
	customThemeIDs := ui.NewMemoFunc(func() []string {
		cts := st.customThemes.Get()
		out := make([]string, len(cts))
		for i, ct := range cts {
			out[i] = ct.ID
		}
		return out
	}, slices.Equal)

	// Header row with 3-segment sub-tab bar (Theme & Glass | Typography & Motion | Interface Language)
	ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Gap(12), s.Margin(0, 0, 4, 0)).Children(func() {
		ui.Text(locales.AppearanceTitle).Style(pageTitle, s.Margin(0), s.Grow(1))
		ui.Dynamic(func() {
			_ = c.Locale()
			ui.Segmented(st.appearanceSubTab,
				locales.AppearanceSubTabTheme(),
				locales.AppearanceSubTabTypo(),
				locales.AppearanceSubTabLang(),
			).Label(locales.AppearanceTitle)
		})
	})

	// Keep locale-restart banner visible across all sub-tabs whenever needed.
	ui.Show(func() bool {
		if st.restartBannerDismissed.Get() {
			return false
		}
		for _, pk := range st.userLocalePacks.Get() {
			if pk.NeedsRestart {
				return true
			}
		}
		return false
	}, func() {
		ui.Row().Style(cautionGroup, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(func() string { return locales.AppearanceRestartBannerPrompt(appName()) }).Style(caption, s.TextColor(s.Palette.Text), s.Grow(1))
			ui.Button(locales.AppearanceRestartLaterBtn).Style(smallButton).OnClick(func() {
				st.restartBannerDismissed.Set(true)
			})
			ui.PrimaryButton(locales.AppearanceRestartNowBtn).Style(smallButton).OnClick(func() {
				if a.relaunch != nil {
					a.relaunch()
				}
			})
		})
	})

	// Reactive watchers (registered once for the lifetime of appearanceTab).
	ui.Watch(st.theme.Get, func(v, _ int) {
		if st.syncingAppearance || v == a.config().Theme {
			return
		}
		_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{Theme: &v})
	})
	ui.Watch(st.fontSz.Get, func(v, _ int) {
		if st.syncingAppearance || v == a.config().FontSize {
			return
		}
		_ = a.kernel.UpdateAppearance(core.AppearanceUpdate{FontSize: &v})
	})
	ui.Watch(st.glassMatIdx.Get, func(v, _ int) {
		if st.syncingAppearance || v == glassMaterialIndex(runtime.GOOS, a.config().GlassMaterial) {
			return
		}
		mat := glassMaterialForIndex(runtime.GOOS, v)
		if mat != core.NormalizeGlassMaterial(a.config().GlassMaterial) {
			_ = a.kernel.UpdateAppearance(core.AppearanceUpdate{GlassMaterial: &mat})
		}
	})
	ui.Watch(st.glassFrostIdx.Get, func(v, _ int) {
		if st.syncingAppearance {
			return
		}
		frost := glassFrostForIndex(v)
		if frost != core.NormalizeGlassFrost(a.config().GlassFrost) {
			_ = a.kernel.UpdateAppearance(core.AppearanceUpdate{GlassFrost: &frost})
		}
	})
	ui.Watch(st.winOpacity.Get, func(v, _ float64) {
		if st.syncingAppearance {
			return
		}
		norm := core.NormalizeWindowOpacity(v)
		if math.Abs(norm-core.NormalizeWindowOpacity(a.config().WindowOpacity)) >= 0.005 {
			_ = a.kernel.UpdateAppearance(core.AppearanceUpdate{WindowOpacity: &norm})
		}
	})
	ui.Watch(st.fontFamIdx.Get, func(v, _ int) {
		if st.syncingAppearance || v == 3 {
			return
		}
		fam := fontFamilyForIndex(v, "")
		if fam != core.NormalizeFontFamily(a.config().FontFamily) {
			_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{FontFamily: &fam})
		}
	})
	ui.Watch(st.radiusIdx.Get, func(v, _ int) {
		if st.syncingAppearance {
			return
		}
		r := cornerRadiusForIndex(v)
		if r != core.NormalizeCornerRadius(a.config().CornerRadius) {
			_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{CornerRadius: &r})
		}
	})
	ui.Watch(st.densityIdx.Get, func(v, _ int) {
		if st.syncingAppearance {
			return
		}
		d := uiDensityForIndex(v)
		if d != core.NormalizeUIDensity(a.config().UIDensity) {
			_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{UIDensity: &d})
		}
	})
	ui.Watch(st.panelWidthIdx.Get, func(v, _ int) {
		if st.syncingAppearance {
			return
		}
		w := panelWidthModeForIndex(v)
		if w != core.NormalizePanelWidthMode(a.config().PanelWidthMode) {
			_ = a.kernel.UpdateAppearance(core.AppearanceUpdate{PanelWidthMode: &w})
		}
	})
	ui.Watch(st.motionIdx.Get, func(v, _ int) {
		if st.syncingAppearance {
			return
		}
		m := motionStyleForIndex(v)
		if m != core.NormalizeMotionStyle(a.config().MotionStyle) {
			_ = a.kernel.UpdateAppearance(core.AppearanceUpdate{MotionStyle: &m})
		}
	})
	ui.Watch(st.trayStyleIdx.Get, func(v, _ int) {
		if st.syncingAppearance {
			return
		}
		ts := trayStyleForIndex(v)
		if ts != core.NormalizeTrayIconStyle(a.config().TrayIconStyle) {
			_ = a.kernel.UpdateAppearance(core.AppearanceUpdate{TrayIconStyle: &ts})
		}
	})
	if runtime.GOOS == "darwin" {
		ui.Watch(st.diMode.Get, func(v, _ int) {
			if st.syncingAppearance {
				return
			}
			nextMode := dynamicIslandModeForIndex(v)
			cfg := a.config()
			if nextMode != core.NormalizeDynamicIslandMode(cfg.DynamicIslandMode) {
				if err := a.kernel.SetDynamicIsland(nextMode, cfg.DynamicIslandAlwaysShow); err != nil {
					st.diMode.Set(dynamicIslandModeIndex(cfg.DynamicIslandMode))
				}
			}
		})
		ui.Watch(st.diAlwaysShow.Get, func(v, _ bool) {
			if st.syncingAppearance {
				return
			}
			cfg := a.config()
			if v != cfg.DynamicIslandAlwaysShow {
				if err := a.kernel.SetDynamicIsland(core.NormalizeDynamicIslandMode(cfg.DynamicIslandMode), v); err != nil {
					st.diAlwaysShow.Set(cfg.DynamicIslandAlwaysShow)
				}
			}
		})
	} else if runtime.GOOS == "windows" {
		ui.Watch(st.diEnabled.Get, func(v, _ bool) {
			if st.syncingAppearance {
				return
			}
			cfg := a.config()
			curOn := core.NormalizeDynamicIslandMode(cfg.DynamicIslandMode) != core.DynamicIslandModeOff
			if v == curOn {
				return
			}
			mode := core.DynamicIslandModeOff
			if v {
				mode = core.DynamicIslandModeAuto
			}
			if err := a.kernel.SetDynamicIsland(mode, cfg.DynamicIslandAlwaysShow); err != nil {
				st.diEnabled.Set(curOn)
			}
		})
		ui.Watch(st.diAlwaysShow.Get, func(v, _ bool) {
			if st.syncingAppearance {
				return
			}
			cfg := a.config()
			if v != cfg.DynamicIslandAlwaysShow {
				if err := a.kernel.SetDynamicIsland(core.NormalizeDynamicIslandMode(cfg.DynamicIslandMode), v); err != nil {
					st.diAlwaysShow.Set(cfg.DynamicIslandAlwaysShow)
				}
			}
		})
	}

	// Sub-tab 0: Theme & Frosted Glass
	ui.Show(func() bool { return st.appearanceSubTab.Get() == 0 }, func() {
		a.appearanceThemeSubTab(st, customThemeIDs)
	})

	// Sub-tab 1: Typography, Geometry, Motion & Desktop Chrome
	ui.Show(func() bool { return st.appearanceSubTab.Get() == 1 }, func() {
		a.appearanceTypoMotionSubTab(st)
	})

	// Sub-tab 2: Interface Language & AI Language Pack Generator
	ui.Show(func() bool { return st.appearanceSubTab.Get() == 2 }, func() {
		a.appearanceLanguageSubTab(st, packTags)
	})
}

func renderThemeSwatch(lightBg, darkBg, accent string) {
	ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Width(28), s.Height(22), s.Radius(6), s.Overflow(s.Clip), s.NoShrink(true),
		s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
	).Children(func() {
		ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.Background(s.Hex(lightBg)))
		ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.Background(s.Hex(darkBg)))
		ui.Box().Style(
			s.Position(s.Absolute), s.Width(10), s.Height(10), s.Radius(999),
			s.Background(s.Hex(accent)), s.BorderWidth(1.5), s.BorderColor(s.RGB(255, 255, 255)),
		)
	})
}

func (a *app) appearanceThemeSubTab(st *settingsState, customThemeIDs *ui.Memo[[]string]) {
	c := ui.Current()
	ui.Text(locales.AppearanceThemePaletteSection).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView(locales.AppearanceTheme, "", func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.theme, localizedThemeLabels()...).Label(locales.AppearanceTheme)
			})
		})
		ui.Divider()

		// 6 built-in paired theme presets in 2 rows of 3 cards.
		builtins := core.BuiltinThemes()
		for row := 0; row < len(builtins); row += 3 {
			end := min(row+3, len(builtins))
			ui.Row().Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8)).Children(func() {
				for _, bt := range builtins[row:end] {
					bt := bt
					ui.Button("").Label(func() string { return localizedPresetName(bt.ID, bt.Name) }).Style(s.Dynamic(func() s.Attr {
						if st.themePreset.Get() == bt.ID {
							return themeCardActiveStyle
						}
						return themeCardStyle
					})).Children(func() {
						renderThemeSwatch(bt.Light.Background, bt.Dark.Background, bt.Light.Accent)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
							ui.Text(func() string { return localizedPresetName(bt.ID, bt.Name) }).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true))
							ui.Text(func() string { return localizedPresetSub(bt.ID, bt.Sub) }).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
					}).OnClick(func() {
						id := bt.ID
						st.customAccentHex.Set(bt.Light.Accent)
						st.themeNotice.Set("")
						st.themeNoticeErr.Set(false)
						_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{ThemePreset: &id})
					})
				}
			})
		}

		// Saved custom user themes (if any).
		ui.Show(func() bool { return len(customThemeIDs.Get()) > 0 }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.For(customThemeIDs, func(id string) string { return id }, func(id string) {
					ui.Row().Style(s.Dynamic(func() s.Attr {
						base := s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
							s.Padding(6, 8), s.Radius(9), s.NoShrink(true),
							s.Background(s.Palette.Background),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border),
						)
						if st.themePreset.Get() == id {
							return s.Of(base, s.Background(s.Palette.Accent.Alpha(0.10)), s.BorderWidth(1.5), s.BorderColor(s.Palette.Accent))
						}
						return base
					})).Children(func() {
						ui.Button("").Label(func() string {
							if ct, ok := st.customThemeByID(id); ok {
								return ct.Name
							}
							return id
						}).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(0), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.MinHeight(0)).Children(func() {
							ui.Box().Style(s.Dynamic(func() s.Attr {
								col := s.Palette.Accent
								if ct, ok := st.customThemeByID(id); ok {
									col = s.Hex(ct.Light.Accent)
								}
								return s.Of(s.Width(12), s.Height(12), s.Radius(999), s.Background(col), s.NoShrink(true))
							}))
							ui.Text(func() string {
								if ct, ok := st.customThemeByID(id); ok {
									return ct.Name
								}
								return id
							}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.NoWrap(true))
						}).OnClick(func() {
							pid := id
							_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{ThemePreset: &pid})
						})
						ui.Button("×").Label(func() string {
							name := id
							if ct, ok := st.customThemeByID(id); ok {
								name = ct.Name
							}
							return locales.AppearanceDeleteThemeLabel(name)
						}).Style(linkButton, s.TextColor(s.Palette.TextMuted)).OnClick(func() {
							_ = a.kernel.DeleteCustomTheme(id)
							applyConfigTheme(a.config())
						})
					})
				})
			})
		})

		ui.Divider()

		// Custom Accent hex input + Save as Theme
		ui.Row().Style(settingRow, s.Gap(8)).Children(func() {
			ui.Text(locales.AppearanceCustomAccentLabel).Style(s.FontSize(13), s.NoShrink(true))
			ui.Box().Style(s.Dynamic(func() s.Attr {
				col := s.Palette.Accent
				if hex, ok := core.NormalizeHexColor(st.customAccentHex.Get()); ok {
					col = s.Hex(hex)
				}
				return s.Of(s.Width(20), s.Height(20), s.Radius(6), s.Background(col), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong), s.NoShrink(true))
			}))
			ui.TextInput(st.customAccentHex).Placeholder(locales.AppearanceCustomAccentPlaceholder).
				OnSubmit(func() { a.applyCustomAccent(st) }).
				Label(locales.AppearanceCustomAccentLabel).
				Style(s.Width(96), s.Font("monospace"))
			ui.Button(locales.AppearanceApplyAccentBtn).Style(smallButton).OnClick(func() {
				a.applyCustomAccent(st)
			})
			ui.TextInput(st.customThemeName).Placeholder(locales.AppearanceSaveThemeNamePlaceholder).
				OnSubmit(func() { a.saveCurrentCustomTheme(st) }).
				Label(locales.AppearanceSaveThemeNamePlaceholder).
				Style(s.Grow(1))
			ui.Button(locales.AppearanceSaveThemeBtn).Style(smallButton).OnClick(func() {
				a.saveCurrentCustomTheme(st)
			})
		})
		ui.Show(func() bool { return st.themeNotice.Get() != "" }, func() {
			ui.Text(st.themeNotice).Style(caption, s.TextColor(func() s.Color {
				if st.themeNoticeErr.Get() {
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}))
		})
	})

	// AI Theme Studio
	ui.Text(locales.AppearanceAIComposerSection).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		ui.Text(locales.AppearanceAIComposerNote).Style(caption)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Width(s.Fill)).Children(func() {
			chips := []struct {
				label  func() string
				prompt func() string
			}{
				{locales.AppearanceAIChipForest, locales.AppearanceAIChipForestPrompt},
				{locales.AppearanceAIChipEink, locales.AppearanceAIChipEinkPrompt},
				{locales.AppearanceAIChipGlass, locales.AppearanceAIChipGlassPrompt},
				{locales.AppearanceAIChipKyoto, locales.AppearanceAIChipKyotoPrompt},
			}
			for _, ch := range chips {
				ch := ch
				ui.Button(ch.label).Style(chip).Disabled(st.aiThemeBusy).OnClick(func() {
					st.aiThemePrompt.Set(ch.prompt())
				})
			}
		})
		ui.Row().Style(settingRow).Children(func() {
			ui.TextInput(st.aiThemePrompt).Placeholder(locales.AppearanceAIPromptPlaceholder).
				OnSubmit(func() { a.startDraftTheme(st) }).
				Label(locales.AppearanceAIComposerSection).
				Disabled(st.aiThemeBusy).
				Style(s.Grow(1))
			ui.Show(st.aiThemeBusy, func() {
				ui.Button(locales.AppearanceAICancelBtn).Style(smallButton).OnClick(func() {
					a.cancelDraftTheme(st)
				})
			}, func() {
				ui.PrimaryButton(locales.AppearanceAIGenerateBtn).Style(smallButton).OnClick(func() {
					a.startDraftTheme(st)
				})
			})
		})
		ui.Show(func() bool { return st.aiThemeStatus.Get() != "" || st.aiThemeDraft.Get() != nil }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Text(st.aiThemeStatus).Style(caption, s.Grow(1), s.TextColor(func() s.Color {
					if st.aiThemeStatusErr.Get() {
						return s.Palette.Danger
					}
					return s.Palette.TextMuted
				}))
				ui.Show(func() bool { return st.aiThemeDraft.Get() != nil }, func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.NoShrink(true)).Children(func() {
						ui.Button(locales.AppearanceAIRevertBtn).Style(smallButton).OnClick(func() {
							a.revertAIThemeDraft(st)
						})
						ui.PrimaryButton(locales.AppearanceAISaveBtn).Style(smallButton).OnClick(func() {
							a.saveAIThemeDraft(st)
						})
					})
				})
			})
		})
	})

	// Frosted Glass & Translucency
	ui.Text(locales.AppearanceGlassSection).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView(locales.AppearanceGlassMaterial, locales.AppearanceGlassMaterialNote, func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.glassMatIdx, localizedGlassMaterialLabels()...).Label(locales.AppearanceGlassMaterial)
			})
		})
		ui.Divider()
		settingRowView(locales.AppearanceGlassFrost, locales.AppearanceGlassFrostNote, func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.glassFrostIdx,
					locales.AppearanceFrostClear(),
					locales.AppearanceFrostBalanced(),
					locales.AppearanceFrostDense(),
				).Label(locales.AppearanceGlassFrost)
			})
		})
		ui.Divider()
		settingRowView(locales.AppearanceWindowOpacity, locales.AppearanceWindowOpacityNote, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
				ui.Slider(st.winOpacity, 0.75, 1.0).Label(locales.AppearanceWindowOpacity).Style(s.Width(130))
				ui.Text(func() string {
					return fmt.Sprintf("%d%%", int(math.Round(st.winOpacity.Get()*100)))
				}).Style(caption, s.Font("monospace"), s.Width(38), s.NoShrink(true))
			})
		})
	})
}

func (a *app) appearanceTypoMotionSubTab(st *settingsState) {
	c := ui.Current()
	ui.Text(locales.AppearanceTypographySection).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView(locales.AppearanceFontFamily, locales.AppearanceFontFamilyNote, func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.fontFamIdx,
					locales.AppearanceFontSans(),
					locales.AppearanceFontSerif(),
					locales.AppearanceFontMono(),
					locales.AppearanceFontCustom(),
				).Label(locales.AppearanceFontFamily)
			})
		})
		ui.Show(func() bool { return st.fontFamIdx.Get() == 3 }, func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.TextInput(st.customFontFam).Placeholder(locales.AppearanceFontCustomPlaceholder).
					OnSubmit(func() {
						fam := core.NormalizeFontFamily(st.customFontFam.Peek())
						_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{FontFamily: &fam})
					}).Label(locales.AppearanceFontCustom).Style(s.Grow(1))
				ui.Button(locales.AppearanceFontCustomApplyBtn).Style(smallButton).OnClick(func() {
					fam := core.NormalizeFontFamily(st.customFontFam.Peek())
					_ = a.updateAppearanceAndRefresh(st, core.AppearanceUpdate{FontFamily: &fam})
				})
			})
		})
		ui.Divider()
		settingRowView(locales.AppearanceFontSize, locales.AppearanceFontSizeNote, func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.fontSz, localizedFontSizeLabels()...).Label(locales.AppearanceFontSize)
			})
		})
	})

	ui.Text(locales.AppearanceGeometrySection).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView(locales.AppearanceCornerRadius, "", func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.radiusIdx,
					locales.AppearanceRadiusSharp(),
					locales.AppearanceRadiusBalanced(),
					locales.AppearanceRadiusSoft(),
				).Label(locales.AppearanceCornerRadius)
			})
		})
		ui.Divider()
		settingRowView(locales.AppearanceUIDensity, "", func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.densityIdx,
					locales.AppearanceDensityCompact(),
					locales.AppearanceDensityStandard(),
					locales.AppearanceDensityRoomy(),
				).Label(locales.AppearanceUIDensity)
			})
		})
		ui.Divider()
		settingRowView(locales.AppearancePanelWidth, locales.AppearancePanelWidthNote, func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.panelWidthIdx,
					locales.AppearanceWidthCompact(),
					locales.AppearanceWidthStandard(),
					locales.AppearanceWidthWide(),
				).Label(locales.AppearancePanelWidth)
			})
		})
	})

	ui.Text(locales.AppearanceMotionDesktopSection).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView(locales.AppearanceMotionStyle, locales.AppearanceMotionStyleNote, func() {
			ui.Dynamic(func() {
				_ = c.Locale()
				ui.Segmented(st.motionIdx,
					locales.AppearanceMotionSilk(),
					locales.AppearanceMotionMinimal(),
					locales.AppearanceMotionOff(),
				).Label(locales.AppearanceMotionStyle)
			})
		})
		if runtime.GOOS == "darwin" {
			ui.Divider()
			settingRowView(locales.AppearanceTrayIconStyle, locales.AppearanceTrayIconStyleNote, func() {
				ui.Dynamic(func() {
					_ = c.Locale()
					ui.Segmented(st.trayStyleIdx,
						locales.AppearanceTrayTemplate(),
						locales.AppearanceTrayColor(),
					).Label(locales.AppearanceTrayIconStyle)
				})
			})
		}
	})

	if runtime.GOOS == "darwin" {
		ui.Text(locales.AppearanceDynamicIslandSection).Style(sectionTitle)
		ui.Column().Style(group).Children(func() {
			settingRowView(locales.AppearanceDynamicIslandMode, locales.AppearanceDynamicIslandModeNote, func() {
				ui.Dynamic(func() {
					_ = c.Locale()
					ui.Segmented(st.diMode, localizedDynamicIslandModeLabels()...).Label(locales.AppearanceDynamicIslandMode)
				})
			})
			ui.Show(func() bool { return st.diMode.Get() != 3 }, func() {
				settingRowView(locales.AppearanceDynamicIslandAlwaysShow, locales.AppearanceDynamicIslandAlwaysShowNote, func() {
					ui.Switch(st.diAlwaysShow, "").Label(locales.AppearanceDynamicIslandAlwaysShow)
				})
			})
		})
	} else if runtime.GOOS == "windows" {
		ui.Text(locales.AppearanceDynamicIslandSection).Style(sectionTitle)
		ui.Column().Style(group).Children(func() {
			settingRowView(locales.AppearanceDynamicIslandEnable, locales.AppearanceDynamicIslandEnableNote, func() {
				ui.Switch(st.diEnabled, "").Label(locales.AppearanceDynamicIslandEnable)
			})
			ui.Show(st.diEnabled.Get, func() {
				settingRowView(locales.AppearanceDynamicIslandAlwaysShow, locales.AppearanceDynamicIslandAlwaysShowNote, func() {
					ui.Switch(st.diAlwaysShow, "").Label(locales.AppearanceDynamicIslandAlwaysShow)
				})
			})
		})
	}
}

func (a *app) appearanceLanguageSubTab(st *settingsState, packTags *ui.Memo[[]string]) {
	// Interface Language section
	ui.Text(locales.AppearanceLangSection).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		settingRowView(locales.AppearanceLangFollowSystem, locales.AppearanceLangFollowSystemNote, func() {
			ui.Show(func() bool { return st.uiChosenLocale.Get() == "" }, func() {
				ui.Text(locales.AppearanceLangActive).Style(badgeAccent)
			}, func() {
				ui.Button(locales.AppearanceLangUse).Label(func() string { return locales.AppearanceLangUse() + " system" }).Style(smallButton).OnClick(func() {
					a.applyLocale(st, "")
				})
			})
		})
		for _, tag := range []string{"zh-Hans", "zh-Hant", "en"} {
			tag := tag
			autonym := i18n.Autonym(tag)
			if autonym == "" {
				autonym = tag
			}
			ui.Divider()
			ui.Row().Style(settingRow).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Grow(1)).Children(func() {
					ui.Text(autonym)
					ui.Text(tag).Style(badge)
					ui.Text(locales.AppearanceLangBuiltin).Style(badge)
				})
				ui.Show(func() bool { return st.uiChosenLocale.Get() == tag }, func() {
					ui.Text(locales.AppearanceLangActive).Style(badgeAccent)
				}, func() {
					ui.Button(locales.AppearanceLangUse).Label(func() string { return locales.AppearanceLangUse() + " " + tag }).Style(smallButton).OnClick(func() {
						a.applyLocale(st, tag)
					})
				})
			})
		}
		ui.For(packTags, func(tag string) string { return tag }, func(tag string) {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Divider()
				ui.Row().Style(settingRow).Children(func() {
					ui.Column().Style(rowLabel).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.Text(func() string {
								if pk, ok := st.packByTag(tag); ok {
									return pk.Name
								}
								return tag
							})
							ui.Text(tag).Style(badge)
							ui.Text(locales.AppearanceLangAIBadge).Style(badge)
							ui.Show(func() bool {
								pk, ok := st.packByTag(tag)
								return ok && pk.NeedsRestart
							}, func() {
								ui.Text(locales.AppearanceLangRestartBadge).Style(badgeWarning)
							})
						})
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.Text(func() string {
								if pk, ok := st.packByTag(tag); ok {
									return locales.AppearanceLangCoverage(pk.Translated, pk.Total)
								}
								return ""
							}).Style(caption)
							ui.Show(func() bool {
								pk, ok := st.packByTag(tag)
								return ok && pk.Missing > 0
							}, func() {
								ui.Text(func() string {
									if pk, ok := st.packByTag(tag); ok {
										return locales.AppearanceLangMissing(pk.Missing)
									}
									return ""
								}).Style(badgeWarning)
							})
						})
					})
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Show(func() bool {
							pk, ok := st.packByTag(tag)
							return ok && pk.Loaded
						}, func() {
							ui.Show(func() bool { return st.uiChosenLocale.Get() == tag }, func() {
								ui.Text(locales.AppearanceLangActive).Style(badgeAccent)
							}, func() {
								ui.Button(locales.AppearanceLangUse).Label(func() string { return locales.AppearanceLangUse() + " " + tag }).Style(smallButton).OnClick(func() {
									a.applyLocale(st, tag)
								})
							})
						})
						ui.Show(func() bool {
							pk, ok := st.packByTag(tag)
							return ok && pk.NeedsRestart
						}, func() {
							ui.Button(locales.AppearanceRestartNowBtn).Label(func() string { return locales.AppearanceRestartNowBtn() + " " + tag }).Style(primaryBtnStyle).OnClick(func() {
								if a.relaunch != nil {
									a.relaunch()
								}
							})
						})
						ui.Show(func() bool {
							pk, ok := st.packByTag(tag)
							return ok && pk.Missing > 0
						}, func() {
							ui.Button(locales.AppearanceLangFillMissing).Label(func() string { return locales.AppearanceLangFillMissing() + " " + tag }).Style(smallButton).Disabled(st.aiLocaleBusy).OnClick(func() {
								a.startGenerateLocalePack(st, tag, true)
							})
						})
						ui.Button(locales.AppearanceLangRegenerate).Label(func() string { return locales.AppearanceLangRegenerate() + " " + tag }).Style(smallButton).Disabled(st.aiLocaleBusy).OnClick(func() {
							a.startGenerateLocalePack(st, tag, false)
						})
						ui.Button(locales.AppearanceLangDelete).Label(func() string { return locales.AppearanceLangDelete() + " " + tag }).Style(dangerBtnText).Disabled(st.aiLocaleBusy).OnClick(func() {
							a.deleteLocalePack(st, tag)
						})
					})
				})
			})
		})
	})

	// AI Interface Language Generator section
	ui.Text(locales.AppearanceAIGenSection).Style(sectionTitle)
	ui.Column().Style(group).Children(func() {
		ui.Text(locales.AppearanceAIGenNote).Style(caption)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Width(s.Fill)).Children(func() {
			for _, pr := range localePresets {
				pr := pr
				ui.Button(pr.Label).Style(chip).Disabled(st.aiLocaleBusy).OnClick(func() {
					st.aiLocaleInput.Set(pr.Tag)
				})
			}
		})
		ui.Row().Style(settingRow).Children(func() {
			ui.TextInput(st.aiLocaleInput).Placeholder(locales.AppearanceAIGenPlaceholder).
				OnSubmit(func() { a.startGenerateLocaleFromInput(st) }).
				Label(locales.AppearanceAIGenInputLabel).Disabled(st.aiLocaleBusy).Style(s.Grow(1))
			ui.Show(st.aiLocaleBusy, func() {
				ui.Button(locales.AppearanceAIGenCancel).Style(smallButton).OnClick(func() {
					a.cancelLocaleJob()
				})
			}, func() {
				ui.PrimaryButton(locales.AppearanceAIGenStart).Style(smallButton).OnClick(func() {
					a.startGenerateLocaleFromInput(st)
				})
			})
		})
		ui.Show(st.aiLocaleBusy, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(5), s.Radius(999), s.Background(s.Palette.Border), s.Gap(0)).Children(func() {
				ui.Box().Style(s.Dynamic(func() s.Attr {
					pct := st.aiLocaleProgress.Get()
					if pct < 0.04 {
						pct = 0.04
					}
					if pct > 1 {
						pct = 1
					}
					return s.Of(s.Height(5), s.Radius(999), s.Background(s.Palette.Accent), s.Grow(pct))
				}))
				ui.Box().Style(s.Dynamic(func() s.Attr {
					pct := st.aiLocaleProgress.Get()
					if pct < 0.04 {
						pct = 0.04
					}
					rem := 1 - pct
					if rem < 0 {
						rem = 0
					}
					return s.Of(s.Height(5), s.Grow(rem))
				}))
			})
		})
		ui.Show(func() bool { return st.aiLocaleStatus.Get() != "" }, func() {
			ui.Text(st.aiLocaleStatus).Style(caption, s.TextColor(func() s.Color {
				if st.aiLocaleStatusErr.Get() {
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}))
		})
	})
}
