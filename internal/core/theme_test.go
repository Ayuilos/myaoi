package core

import (
	"context"
	"errors"
	"testing"
)

func TestBuiltinThemesAndWCAGContrast(t *testing.T) {
	themes := BuiltinThemes()
	if len(themes) != 6 {
		t.Fatalf("len(BuiltinThemes()) = %d, want 6", len(themes))
	}
	wantIDs := []string{"kaki", "cerulean", "matcha", "obsidian", "nord", "rose"}
	for i, id := range wantIDs {
		if themes[i].ID != id {
			t.Fatalf("theme[%d].ID = %q, want %q", i, themes[i].ID, id)
		}
		if !themes[i].Builtin {
			t.Fatalf("theme %q should have Builtin=true", id)
		}
		for _, pair := range []struct {
			name string
			pal  ThemePalette
		}{
			{"light", themes[i].Light},
			{"dark", themes[i].Dark},
		} {
			if r := ContrastRatio(pair.pal.Text, pair.pal.Surface); r < 7.0 {
				t.Errorf("%s/%s text/surface contrast %.2f < 7.0", id, pair.name, r)
			}
			if r := ContrastRatio(pair.pal.TextMuted, pair.pal.Surface); r < 4.4 {
				t.Errorf("%s/%s muted/surface contrast %.2f < 4.4", id, pair.name, r)
			}
			if r := ContrastRatio(pair.pal.AccentText, pair.pal.Accent); r < 4.5 {
				t.Errorf("%s/%s accentText/accent contrast %.2f < 4.5", id, pair.name, r)
			}
		}
	}
}

func TestDeriveThemeFromAccentContrastGuarantees(t *testing.T) {
	// Test extreme edge accents: pure white, pure black, bright yellow, mid cyan, kaki.
	for _, accent := range []string{"#FFFFFF", "#000000", "#FFFF00", "#00E5FF", "#BC5638", "#2E77B8", "3B7A57", "#f0a"} {
		light, dark, err := DeriveThemeFromAccent(accent)
		if err != nil {
			t.Fatalf("DeriveThemeFromAccent(%q) error: %v", accent, err)
		}
		if r := ContrastRatio(light.AccentText, light.Accent); r < 4.5 {
			t.Errorf("accent %q light accent contrast %.2f < 4.5 (%s on %s)", accent, r, light.AccentText, light.Accent)
		}
		if r := ContrastRatio(dark.AccentText, dark.Accent); r < 4.5 {
			t.Errorf("accent %q dark accent contrast %.2f < 4.5 (%s on %s)", accent, r, dark.AccentText, dark.Accent)
		}
		if r := ContrastRatio(dark.Accent, dark.Surface); r < 3.4 {
			t.Errorf("accent %q dark accent/surface contrast %.2f < 3.4", accent, r)
		}
	}
	if _, _, err := DeriveThemeFromAccent("not-a-color"); !errors.Is(err, ErrInvalidHexColor) {
		t.Fatalf("expected ErrInvalidHexColor, got %v", err)
	}
}

func TestConfigAppearanceSanitizeAndCopyIsolation(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ThemePreset = "nonexistent"
	cfg.WindowOpacity = 0.2
	cfg.CornerRadius = 99
	cfg.FontFamily = "  Georgia, evil\nfont  "
	cfg.CustomThemes = []CustomTheme{{ID: "kaki", Name: "Sneaky", Light: ThemePalette{Accent: "#22AA55"}}}
	cfg.sanitize()

	if cfg.ThemePreset != ThemePresetKaki {
		t.Fatalf("ThemePreset = %q, want kaki", cfg.ThemePreset)
	}
	if cfg.WindowOpacity != MinWindowOpacity {
		t.Fatalf("WindowOpacity = %v, want %v", cfg.WindowOpacity, MinWindowOpacity)
	}
	if cfg.CornerRadius != 12 {
		t.Fatalf("CornerRadius = %d, want 12", cfg.CornerRadius)
	}
	if cfg.FontFamily != "Georgia evilfont" {
		t.Fatalf("FontFamily = %q, want sanitized single-line", cfg.FontFamily)
	}
	if len(cfg.CustomThemes) != 1 || cfg.CustomThemes[0].ID == "kaki" {
		t.Fatalf("builtin ID override was not prevented: %+v", cfg.CustomThemes)
	}

	copied := copyConfig(cfg)
	copied.CustomThemes[0].Name = "Mutated"
	if cfg.CustomThemes[0].Name == "Mutated" {
		t.Fatal("copyConfig did not deep-copy CustomThemes")
	}
}

func TestUpdateAppearanceSaveDeleteAndExternalGating(t *testing.T) {
	c, err := NewWithConfig(DefaultConfig(), Options{DisableDiscovery: true, DisableCatalog: true})
	if err != nil {
		t.Fatal(err)
	}

	// ExternalUpdateTheme must fail when ExternalAllowLayout is off.
	preset := ThemePresetCerulean
	if _, err := c.ExternalUpdateTheme(AppearanceUpdate{ThemePreset: &preset}); !errors.Is(err, ErrExternalLayoutDisabled) {
		t.Fatalf("expected ErrExternalLayoutDisabled, got %v", err)
	}

	// Workspace UpdateAppearance works directly.
	glass := GlassMaterialClear
	frost := GlassFrostDense
	opacity := 0.88
	radius := 12
	density := UIDensityRoomy
	font := FontFamilySerif
	width := PanelWidthWide
	motion := MotionStyleMinimal
	tray := TrayIconColor
	if err := c.UpdateAppearance(AppearanceUpdate{
		ThemePreset:    &preset,
		GlassMaterial:  &glass,
		GlassFrost:     &frost,
		WindowOpacity:  &opacity,
		CornerRadius:   &radius,
		UIDensity:      &density,
		FontFamily:     &font,
		PanelWidthMode: &width,
		MotionStyle:    &motion,
		TrayIconStyle:  &tray,
	}); err != nil {
		t.Fatalf("UpdateAppearance: %v", err)
	}
	st := c.ExternalGetTheme()
	if st.Preset != ThemePresetCerulean || st.GlassMaterial != GlassMaterialClear || st.GlassFrost != GlassFrostDense ||
		st.WindowOpacity != 0.88 || st.CornerRadius != 12 || st.UIDensity != UIDensityRoomy ||
		st.FontFamily != FontFamilySerif || st.PanelWidthMode != PanelWidthWide ||
		st.MotionStyle != MotionStyleMinimal || st.TrayIconStyle != TrayIconColor {
		t.Fatalf("unexpected theme state: %+v", st)
	}

	// Save custom theme, activate it, then delete it -> must fall back to kaki.
	l, d, _ := DeriveThemeFromAccent("#2B8A6E")
	saved, err := c.SaveCustomTheme(CustomTheme{Name: "Forest", Light: l, Dark: d})
	if err != nil {
		t.Fatalf("SaveCustomTheme: %v", err)
	}
	if err := c.UpdateAppearance(AppearanceUpdate{ThemePreset: &saved.ID}); err != nil {
		t.Fatalf("activate custom theme: %v", err)
	}
	if got := c.Snapshot().Config.ThemePreset; got != saved.ID {
		t.Fatalf("ThemePreset = %q, want %q", got, saved.ID)
	}
	if err := c.DeleteCustomTheme(saved.ID); err != nil {
		t.Fatalf("DeleteCustomTheme: %v", err)
	}
	if got := c.Snapshot().Config.ThemePreset; got != ThemePresetKaki {
		t.Fatalf("ThemePreset after delete = %q, want kaki", got)
	}

	// Enable ExternalAllowLayout and verify external update succeeds.
	if err := c.SetExternalPermissions(ExternalPermissions{AllowLayout: true}); err != nil {
		t.Fatal(err)
	}
	accent := "#4E68B8"
	updated, err := c.ExternalUpdateTheme(AppearanceUpdate{CustomAccent: &accent})
	if err != nil {
		t.Fatalf("ExternalUpdateTheme: %v", err)
	}
	if updated.Preset != ThemePresetCustom || updated.CustomAccent != "#4E68B8" {
		t.Fatalf("unexpected external theme state: %+v", updated)
	}
}

type themeTestSecrets map[string][]byte

func (m themeTestSecrets) Get(k string) ([]byte, error) { return m[k], nil }
func (m themeTestSecrets) Set(k string, v []byte) error { m[k] = v; return nil }

func TestParseThemeDraftAndDraftTheme(t *testing.T) {
	// Even with intentionally terrible contrast from LLM, ParseThemeDraft must repair it.
	raw := "```json\n" + `{
		"name": "深夜松林",
		"sub": "静谧护眼",
		"accent": "#2D7A56",
		"mode": "dark",
		"glassMaterial": "frosted",
		"glassFrost": "balanced",
		"cornerRadius": 12,
		"fontFamily": "serif",
		"motionStyle": "minimal",
		"light": {"background": "#F0F5F2", "surface": "#FFFFFF", "text": "#EEEEEE"},
		"dark": {"background": "#101914", "surface": "#18241E", "text": "#111111"}
	}` + "\n```"
	draft, err := ParseThemeDraft(raw)
	if err != nil {
		t.Fatalf("ParseThemeDraft: %v", err)
	}
	if draft.Name != "深夜松林" || draft.Mode != "dark" || draft.CornerRadius != 12 || draft.FontFamily != FontFamilySerif || draft.MotionStyle != MotionStyleMinimal {
		t.Fatalf("unexpected draft metadata: %+v", draft)
	}
	if r := ContrastRatio(draft.Theme.Light.Text, draft.Theme.Light.Surface); r < 4.5 {
		t.Fatalf("light text contrast not repaired: %.2f", r)
	}
	if r := ContrastRatio(draft.Theme.Dark.Text, draft.Theme.Dark.Surface); r < 4.5 {
		t.Fatalf("dark text contrast not repaired: %.2f", r)
	}

	cfg := DefaultConfig()
	cfg.Providers[0].Model = "fake-mini"
	c, err := NewWithConfig(cfg, Options{
		DisableDiscovery: true,
		DisableCatalog:   true,
		Secrets:          themeTestSecrets{"provider.openai": []byte("sk-test")},
		Stream: func(_ context.Context, _ ChatRequest, onDelta func(string)) error {
			onDelta(raw)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.DraftTheme(context.Background(), "深夜松林护眼")
	if err != nil {
		t.Fatalf("DraftTheme: %v", err)
	}
	if got.Name != "深夜松林" {
		t.Fatalf("got.Name = %q, want 深夜松林", got.Name)
	}
	if got.Theme.ID != "" {
		t.Fatalf("unsaved draft Theme.ID = %q, want empty", got.Theme.ID)
	}
}

func TestSaveCustomThemeCJKNoOverwriteAndExplicitUpdate(t *testing.T) {
	c, err := NewWithConfig(DefaultConfig(), Options{DisableDiscovery: true, DisableCatalog: true})
	if err != nil {
		t.Fatal(err)
	}
	l1, d1, _ := DeriveThemeFromAccent("#2B8A6E")
	l2, d2, _ := DeriveThemeFromAccent("#3B5998")
	l3, d3, _ := DeriveThemeFromAccent("#8A4F2B")

	s1, err := c.SaveCustomTheme(CustomTheme{Name: "深夜森林", Light: l1, Dark: d1})
	if err != nil {
		t.Fatalf("save 1: %v", err)
	}
	s2, err := c.SaveCustomTheme(CustomTheme{Name: "墨水屏阅读", Light: l2, Dark: d2})
	if err != nil {
		t.Fatalf("save 2: %v", err)
	}
	// Duplicate CJK name without explicit ID must create a 3rd entry with -2 suffix, not overwrite s1.
	s3, err := c.SaveCustomTheme(CustomTheme{Name: "深夜森林", Light: l3, Dark: d3})
	if err != nil {
		t.Fatalf("save 3: %v", err)
	}
	if s1.ID == s2.ID || s1.ID == s3.ID || s2.ID == s3.ID {
		t.Fatalf("expected 3 distinct CJK custom theme IDs, got %q, %q, %q", s1.ID, s2.ID, s3.ID)
	}
	if got := len(c.Snapshot().Config.CustomThemes); got != 3 {
		t.Fatalf("CustomThemes count = %d, want 3", got)
	}

	// Supplying an explicit existing ID updates in place without growing the slice.
	updated, err := c.SaveCustomTheme(CustomTheme{ID: s1.ID, Name: "深夜森林 Pro", Light: l3, Dark: d3})
	if err != nil {
		t.Fatalf("explicit update: %v", err)
	}
	if updated.ID != s1.ID || updated.Name != "深夜森林 Pro" {
		t.Fatalf("explicit update changed ID or failed: %+v", updated)
	}
	if got := len(c.Snapshot().Config.CustomThemes); got != 3 {
		t.Fatalf("CustomThemes count after explicit update = %d, want 3", got)
	}
}

func TestCustomPalettePreviewAndCopyIsolation(t *testing.T) {
	c, err := NewWithConfig(DefaultConfig(), Options{DisableDiscovery: true, DisableCatalog: true})
	if err != nil {
		t.Fatal(err)
	}
	l, d, _ := DeriveThemeFromAccent("#2D7A56")
	l.Background = "#F1F5EE"
	l.Surface = "#FAFDF8"
	d.Background = "#0F1813"
	d.Surface = "#17241D"
	pal := CustomTheme{Name: "松林纸韵", Light: l, Dark: d}
	if err := c.UpdateAppearance(AppearanceUpdate{CustomPalette: &pal}); err != nil {
		t.Fatalf("UpdateAppearance CustomPalette: %v", err)
	}
	snap := c.Snapshot().Config
	active := ResolveActiveTheme(snap)
	if snap.ThemePreset != ThemePresetCustom || active.Light.Background != "#F1F5EE" || active.Dark.Surface != "#17241D" {
		t.Fatalf("CustomPalette not preserved in ResolveActiveTheme: preset=%q active=%+v", snap.ThemePreset, active)
	}
	// Verify copyConfig deep-copies CustomPalette.
	copied := copyConfig(snap)
	copied.CustomPalette.Name = "Mutated"
	if snap.CustomPalette.Name == "Mutated" {
		t.Fatal("copyConfig did not deep-copy CustomPalette")
	}
	// Switching to a built-in preset clears CustomPalette.
	kaki := ThemePresetKaki
	if err := c.UpdateAppearance(AppearanceUpdate{ThemePreset: &kaki}); err != nil {
		t.Fatalf("switch to kaki: %v", err)
	}
	if c.Snapshot().Config.CustomPalette != nil {
		t.Fatalf("CustomPalette should clear on preset switch")
	}
}
