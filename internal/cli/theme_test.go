package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/internal/ipc"
)

type cliThemeMemSecrets map[string][]byte

func (m cliThemeMemSecrets) Get(k string) ([]byte, error) { return m[k], nil }
func (m cliThemeMemSecrets) Set(k string, v []byte) error { m[k] = v; return nil }

func TestCLIThemeCommands(t *testing.T) {
	if !IsSubcommand("theme") {
		t.Fatal("theme should be a recognized subcommand")
	}
	cfg := core.DefaultConfig()
	cfg.Providers[0].Model = "fake-mini"
	cfg.ExternalAPIEnabled = true
	cfg.ExternalAllowLayout = true
	cfg.ExternalProviders = []string{"openai"}

	c, err := core.NewWithConfig(cfg, core.Options{
		DisableDiscovery: true,
		DisableCatalog:   true,
		Secrets:          cliThemeMemSecrets{"provider.openai": []byte("sk-test")},
		Stream: func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
			onDelta(`{"name":"秋枫暖橙","accent":"#C95B32","mode":"light","glassFrost":"dense","motionStyle":"minimal"}`)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("/tmp", "myaoi-cli-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "myaoi.sock")
	srv := ipc.NewServer(c, sock)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	run := func(args ...string) (string, string, int) {
		var out, errBuf bytes.Buffer
		full := append([]string{"cli"}, args...)
		full = append(full, "--socket", sock)
		code := Run(context.Background(), full, strings.NewReader(""), &out, &errBuf, "test")
		return out.String(), errBuf.String(), code
	}

	out, errOut, code := run("theme", "list")
	if code != 0 || !strings.Contains(out, "cerulean") {
		t.Fatalf("theme list failed: code=%d out=%q err=%q", code, out, errOut)
	}

	out, errOut, code = run("theme", "set", "--preset", "cerulean", "--mode", "dark", "--glass", "clear", "--frost", "clear", "--opacity", "0.9", "--radius", "12", "--density", "compact", "--font", "serif", "--font-size", "18", "--panel-width", "wide", "--motion", "minimal", "--tray", "color", "--json")
	if code != 0 {
		t.Fatalf("theme set failed: code=%d err=%q", code, errOut)
	}
	var st core.ExternalThemeState
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("unmarshal theme set JSON: %v", err)
	}
	if st.Preset != "cerulean" || st.Mode != "dark" || st.GlassMaterial != "clear" || st.FontSizePx != 18 || st.PanelWidthMode != "wide" || st.TrayIconStyle != "color" {
		t.Fatalf("unexpected theme set state: %+v", st)
	}

	out, errOut, code = run("theme", "draft", "--apply", "--save", "秋枫暖橙", "--json", "秋枫暖橙微光")
	if code != 0 {
		t.Fatalf("theme draft failed: code=%d err=%q", code, errOut)
	}
	var dr ipc.DraftThemeResp
	if err := json.Unmarshal([]byte(out), &dr); err != nil {
		t.Fatalf("unmarshal theme draft JSON: %v", err)
	}
	if !dr.Applied || dr.SavedID == "" {
		t.Fatalf("unexpected draft resp: %+v", dr)
	}

	_, errOut, code = run("theme", "delete", dr.SavedID)
	if code != 0 {
		t.Fatalf("theme delete failed: code=%d err=%q", code, errOut)
	}

	// Zero-flag theme set, negative opacity, and --radius 0 must return clear errors instead of being silently dropped.
	if _, _, code = run("theme", "set"); code == 0 {
		t.Fatal("expected usage error for zero-flag theme set")
	}
	if _, _, code = run("theme", "set", "--opacity", "-0.5"); code == 0 {
		t.Fatal("expected error for negative --opacity")
	}
	if _, _, code = run("theme", "set", "--radius", "0"); code == 0 {
		t.Fatal("expected error for --radius 0")
	}
	out, errOut, code = run("theme", "set", "--radius", "4", "--json")
	if code != 0 {
		t.Fatalf("theme set --radius 4 failed: code=%d err=%q", code, errOut)
	}
	var stSharp core.ExternalThemeState
	if err := json.Unmarshal([]byte(out), &stSharp); err != nil {
		t.Fatalf("unmarshal --radius 4 JSON: %v", err)
	}
	if stSharp.CornerRadius != 4 {
		t.Fatalf("CornerRadius after --radius 4 = %d, want 4", stSharp.CornerRadius)
	}
}
