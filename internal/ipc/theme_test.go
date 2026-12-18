package ipc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/ayuilos/myaoi/internal/core"
)

type themeTestMemSecrets map[string][]byte

func (m themeTestMemSecrets) Get(k string) ([]byte, error) { return m[k], nil }
func (m themeTestMemSecrets) Set(k string, v []byte) error { m[k] = v; return nil }

func TestIPCThemeEndpointsAndPermissionGating(t *testing.T) {
	cfg := core.DefaultConfig()
	cfg.Providers[0].Model = "fake-mini"
	cfg.ExternalAPIEnabled = true
	cfg.ExternalProviders = []string{"openai"}

	c, err := core.NewWithConfig(cfg, core.Options{
		DisableDiscovery: true,
		DisableCatalog:   true,
		Secrets:          themeTestMemSecrets{"provider.openai": []byte("sk-test")},
		Stream: func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
			onDelta(`{"name":"星海深蓝","sub":"冷调","accent":"#2B6CB0","mode":"dark","glassMaterial":"clear","cornerRadius":12,"fontFamily":"serif","motionStyle":"minimal"}`)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("/tmp", "myaoi-ipc-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "myaoi.sock")
	srv := NewServer(c, sock)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	cli := NewClient(sock)
	ctx := context.Background()

	// Read-only GET /v1/theme works.
	st, err := cli.GetTheme(ctx)
	if err != nil {
		t.Fatalf("GetTheme: %v", err)
	}
	if st.Preset != core.ThemePresetKaki || len(st.BuiltinThemes) != 6 {
		t.Fatalf("unexpected initial theme state: %+v", st)
	}

	// Mutating while ExternalAllowLayout=false must fail (including empty POST /v1/theme).
	preset := core.ThemePresetMatcha
	if _, err := cli.MutateTheme(ctx, ThemeMutateReq{}); err == nil {
		t.Fatal("expected error for empty POST /v1/theme when ExternalAllowLayout is disabled")
	}
	if _, err := cli.MutateTheme(ctx, ThemeMutateReq{Update: &core.AppearanceUpdate{ThemePreset: &preset}}); err == nil {
		t.Fatal("expected error when ExternalAllowLayout is disabled")
	}
	if _, err := cli.DraftTheme(ctx, DraftThemeReq{Prompt: "深海蓝"}); err == nil {
		t.Fatal("expected draft error when ExternalAllowLayout is disabled")
	}

	// Enable ExternalAllowLayout and test set + draft + apply + save + delete.
	if err := c.SetExternalPermissions(core.ExternalPermissions{AllowLayout: true}); err != nil {
		t.Fatal(err)
	}
	glass := core.GlassMaterialClear
	updated, err := cli.MutateTheme(ctx, ThemeMutateReq{Update: &core.AppearanceUpdate{ThemePreset: &preset, GlassMaterial: &glass}})
	if err != nil {
		t.Fatalf("MutateTheme: %v", err)
	}
	if updated.Preset != core.ThemePresetMatcha || updated.GlassMaterial != core.GlassMaterialClear {
		t.Fatalf("unexpected updated theme: %+v", updated)
	}

	// Apply without SaveAs must preserve full AI Light & Dark palettes in ActiveTheme.
	previewResp, err := cli.DraftTheme(ctx, DraftThemeReq{Prompt: "星海深蓝", Apply: true})
	if err != nil {
		t.Fatalf("DraftTheme apply-only: %v", err)
	}
	if !previewResp.Applied || previewResp.SavedID != "" || previewResp.State.ActiveTheme.Dark.Accent != previewResp.Draft.Theme.Dark.Accent {
		t.Fatalf("apply-only DraftTheme did not preserve full AI palette: %+v", previewResp)
	}

	// SaveAs with >40-rune CJK name must still return exact SavedID.
	longName := strings.Repeat("星海深蓝夜读", 9) // 54 runes > 40-rune cap
	resp, err := cli.DraftTheme(ctx, DraftThemeReq{Prompt: "星海深蓝", Apply: true, SaveAs: longName})
	if err != nil {
		t.Fatalf("DraftTheme: %v", err)
	}
	if !resp.Applied || !strings.HasPrefix(resp.SavedID, "custom.") || resp.State.Mode != "dark" || resp.State.CornerRadius != 12 || resp.State.Preset != resp.SavedID {
		t.Fatalf("unexpected DraftThemeResp: %+v", resp)
	}

	afterDel, err := cli.MutateTheme(ctx, ThemeMutateReq{DeleteThemeID: resp.SavedID})
	if err != nil {
		t.Fatalf("DeleteThemeID: %v", err)
	}
	if afterDel.Preset != core.ThemePresetKaki || len(afterDel.CustomThemes) != 0 {
		t.Fatalf("unexpected state after delete: %+v", afterDel)
	}
}
