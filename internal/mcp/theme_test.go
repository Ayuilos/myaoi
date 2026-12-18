package mcp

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

type mcpThemeMemSecrets map[string][]byte

func (m mcpThemeMemSecrets) Get(k string) ([]byte, error) { return m[k], nil }
func (m mcpThemeMemSecrets) Set(k string, v []byte) error { m[k] = v; return nil }

func TestMCPThemeResourceAndTool(t *testing.T) {
	cfg := core.DefaultConfig()
	cfg.Providers[0].Model = "fake-mini"
	cfg.ExternalAPIEnabled = true
	cfg.ExternalAllowLayout = true
	cfg.ExternalProviders = []string{"openai"}

	c, err := core.NewWithConfig(cfg, core.Options{
		DisableDiscovery: true,
		DisableCatalog:   true,
		Secrets:          mcpThemeMemSecrets{"provider.openai": []byte("sk-test")},
		Stream: func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
			onDelta(`{"name":"竹影清风","accent":"#2F7A59","mode":"light","fontFamily":"serif"}`)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("/tmp", "myaoi-mcp-*")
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

	mcpSrv := NewServer(ipc.NewClient(sock), "test")
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"myaoi://theme"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"myaoi_configure_theme","arguments":{"preset":"nord","mode":"dark","glass_material":"frosted","corner_radius":4}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"myaoi_configure_theme","arguments":{"prompt":"竹影清风","apply":true,"save_as":"竹影清风"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := mcpSrv.Serve(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d responses, want 5:\n%s", len(lines), out.String())
	}
	byID := map[string]map[string]any{}
	for _, line := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("unmarshal response %q: %v", line, err)
		}
		rawID, _ := json.Marshal(m["id"])
		byID[string(rawID)] = m
	}

	if !strings.Contains(out.String(), "myaoi://theme") {
		t.Fatalf("resources/list missing myaoi://theme")
	}
	if !strings.Contains(out.String(), "myaoi_configure_theme") {
		t.Fatalf("tools/list missing myaoi_configure_theme")
	}
	if byID["2"]["error"] != nil {
		t.Fatalf("resources/read myaoi://theme error: %v", byID["2"]["error"])
	}
	if byID["4"]["error"] != nil {
		t.Fatalf("tools/call myaoi_configure_theme error: %v", byID["4"]["error"])
	}
	if byID["5"]["error"] != nil {
		t.Fatalf("tools/call myaoi_configure_theme prompt error: %v", byID["5"]["error"])
	}
	st := c.ExternalGetTheme()
	if len(st.CustomThemes) != 1 || st.CustomThemes[0].Name != "竹影清风" || st.FontFamily != core.FontFamilySerif {
		t.Fatalf("unexpected final theme state: %+v", st)
	}

	// When ExternalAllowLayout is disabled, resources/read on myaoi://theme and myaoi://layout must be rejected.
	if err := c.SetExternalPermissions(core.ExternalPermissions{AllowLayout: false}); err != nil {
		t.Fatal(err)
	}
	var deniedOut bytes.Buffer
	deniedIn := strings.Join([]string{
		`{"jsonrpc":"2.0","id":10,"method":"resources/read","params":{"uri":"myaoi://theme"}}`,
		`{"jsonrpc":"2.0","id":11,"method":"resources/read","params":{"uri":"myaoi://layout"}}`,
	}, "\n") + "\n"
	if err := mcpSrv.Serve(context.Background(), strings.NewReader(deniedIn), &deniedOut); err != nil {
		t.Fatalf("Serve denied: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(deniedOut.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("unmarshal denied response %q: %v", line, err)
		}
		if m["error"] == nil {
			t.Fatalf("expected error reading restricted resource when AllowLayout=false: %s", line)
		}
	}
}
