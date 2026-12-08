package core

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestHelperProcess is invoked as a subprocess by command-block unit tests so
// command execution tests stay portable across macOS, Linux, and Windows.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("MYAOI_TEST_CMD_HELPER") != "1" {
		return
	}
	mode := os.Getenv("MYAOI_TEST_CMD_MODE")
	data, _ := io.ReadAll(os.Stdin)
	switch mode {
	case "upper":
		fmt.Print(strings.ToUpper(string(data)))
		os.Exit(0)
	case "echo_args":
		fmt.Printf("args=%s|stdin=%s", strings.Join(os.Args[3:], ","), string(data))
		os.Exit(0)
	case "fail":
		fmt.Fprint(os.Stderr, "boom from helper stderr")
		os.Exit(2)
	case "sleep":
		time.Sleep(5 * time.Second)
		os.Exit(0)
	}
	os.Exit(0)
}

func TestMatchFlowsForSourceAndSuggestedFlows(t *testing.T) {
	c := newFlowTestCore(t, func(context.Context, ChatRequest, func(string)) error { return nil }, "")
	f1 := validPromptFlow()
	f1.ID = "custom.vscode"
	f1.Name = "代码解释"
	f1.Trigger = &FlowTrigger{AppIDs: []string{"com.microsoft.VSCode"}, AppNames: []string{"Code"}}
	f2 := validPromptFlow()
	f2.ID = "custom.apple_prefix"
	f2.Name = "苹果文档精读"
	f2.Trigger = &FlowTrigger{AppIDs: []string{"com.apple.*"}}
	f3 := validPromptFlow()
	f3.ID = "custom.disabled"
	f3.Name = "已禁用"
	f3.Enabled = false
	f3.Trigger = &FlowTrigger{AppIDs: []string{"com.microsoft.VSCode"}}
	f4 := copyFlow(BuiltinFlows[0])
	f4.ID = "custom.img_only"
	f4.Name = "预览截图流"
	f4.Builtin = false
	f4.Trigger = &FlowTrigger{AppIDs: []string{"com.apple.Preview"}}

	for _, f := range []Flow{f1, f2, f3, f4} {
		if _, err := c.SaveFlow(f); err != nil {
			t.Fatal(err)
		}
	}

	got := c.SuggestedFlows(SourceContext{AppID: "com.microsoft.vscode", AppName: "Code"}, MediaText)
	if len(got) != 1 || got[0].ID != "custom.vscode" {
		t.Fatalf("vscode matches = %+v", got)
	}

	got = c.SuggestedFlows(SourceContext{AppID: "com.apple.Preview", AppName: "Preview"}, MediaText)
	if len(got) != 1 || got[0].ID != "custom.apple_prefix" {
		t.Fatalf("apple text matches = %+v", got)
	}

	got = c.SuggestedFlows(SourceContext{AppID: "com.apple.Preview", AppName: "Preview"}, MediaImage)
	if len(got) != 1 || got[0].ID != "custom.img_only" {
		t.Fatalf("apple image matches = %+v", got)
	}

	if none := c.SuggestedFlows(SourceContext{}, MediaText); len(none) != 0 {
		t.Errorf("empty source matched %+v", none)
	}
}

func TestHTTPBlockExecutionValidationAndTrustGates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			body, _ := io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
			fmt.Fprintf(w, "method=%s|hdr=%s|body=%s\n", r.Method, r.Header.Get("X-App"), string(body))
		case "/err":
			w.WriteHeader(http.StatusBadGateway)
			fmt.Fprint(w, "upstream down")
		case "/slow":
			time.Sleep(3 * time.Second)
		}
	}))
	defer srv.Close()

	c := newFlowTestCore(t, func(context.Context, ChatRequest, func(string)) error { return nil }, "")
	httpFlow := Flow{
		ID: "custom.webhook", Name: "推送到 Webhook", Input: MediaText, Enabled: true,
		Stages: []FlowStage{{ID: "s1", Steps: []FlowStep{{
			ID: "hook", Name: "HTTP 推送", Block: "http",
			Config: map[string]any{
				"url":     srv.URL + "/ok",
				"method":  "POST",
				"body":    `{"text":"{{prev}}"}`,
				"headers": map[string]any{"X-App": "{{source_app}}"},
			},
		}}}},
	}

	// Workspace MUST reject elevated blocks even after opt-in.
	if err := c.ValidateFlow(httpFlow); err == nil {
		t.Fatal("Workspace.ValidateFlow accepted http block")
	}
	if _, err := c.SaveFlow(httpFlow); err == nil {
		t.Fatal("Workspace.SaveFlow accepted http block")
	}
	// Admin MUST reject while opt-in switch is off.
	if err := c.ValidateFlowAdmin(httpFlow); err == nil {
		t.Fatal("Admin accepted http block before opt-in")
	}
	if _, err := c.SaveFlowAdmin(httpFlow); err == nil {
		t.Fatal("SaveFlowAdmin accepted http block before opt-in")
	}

	// Enable external blocks via Admin.
	if err := c.SetElevatedBlocks(true, false); err != nil {
		t.Fatal(err)
	}
	saved, err := c.SaveFlowAdmin(httpFlow)
	if err != nil {
		t.Fatalf("SaveFlowAdmin failed after opt-in: %v", err)
	}

	// Even when enabled and saved, Workspace.RunFlow MUST reject it!
	if _, err := c.RunFlow(context.Background(), FlowRequest{FlowID: saved.ID, Input: FlowInput{Text: "hi"}}, nil); err == nil {
		t.Fatal("Workspace.RunFlow executed saved http flow")
	}
	if _, err := c.RunFlow(context.Background(), FlowRequest{Inline: &httpFlow, Input: FlowInput{Text: "hi"}}, nil); err == nil {
		t.Fatal("Workspace.RunFlow executed inline http flow")
	}

	// Admin.RunFlowAdmin succeeds.
	res, err := c.RunFlowAdmin(context.Background(), FlowRequest{
		FlowID: saved.ID,
		Input:  FlowInput{Text: "hello", Source: SourceContext{AppName: "Notes"}},
	}, nil)
	if err != nil {
		t.Fatalf("RunFlowAdmin failed: %v", err)
	}
	want := `method=POST|hdr=Notes|body={"text":"hello"}`
	if res.FinalText != want {
		t.Errorf("http output = %q, want %q", res.FinalText, want)
	}

	// Non-2xx returns error.
	errFlow := copyFlow(httpFlow)
	errFlow.Stages[0].Steps[0].Config["url"] = srv.URL + "/err"
	if _, err := c.RunFlowAdmin(context.Background(), FlowRequest{Inline: &errFlow, Input: FlowInput{Text: "x"}}, nil); err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("expected 502 error, got %v", err)
	}

	// Non-HTTP URL scheme rejected.
	badURL := copyFlow(httpFlow)
	badURL.Stages[0].Steps[0].Config["url"] = "file:///etc/passwd"
	if err := c.ValidateFlowAdmin(badURL); err == nil {
		t.Error("file:// URL accepted")
	}

	// Timeout honored.
	slowFlow := copyFlow(httpFlow)
	slowFlow.Stages[0].Steps[0].Config["url"] = srv.URL + "/slow"
	slowFlow.Stages[0].Steps[0].Config["timeout_sec"] = 1
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := c.RunFlowAdmin(ctx, FlowRequest{Inline: &slowFlow, Input: FlowInput{Text: "x"}}, nil); err == nil {
		t.Error("expected timeout error on slow HTTP server")
	}

	// Disabling opt-in immediately blocks saved flow again.
	if err := c.SetElevatedBlocks(false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RunFlowAdmin(context.Background(), FlowRequest{FlowID: saved.ID, Input: FlowInput{Text: "hi"}}, nil); err == nil {
		t.Fatal("RunFlowAdmin succeeded after disabling AllowExternalBlocks")
	}
}

func TestCommandBlockExecutionSecurityAndNoShellExpansion(t *testing.T) {
	c := newFlowTestCore(t, func(context.Context, ChatRequest, func(string)) error { return nil }, "")
	if err := c.SetElevatedBlocks(false, true); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYAOI_TEST_CMD_HELPER", "1")
	t.Setenv("MYAOI_TEST_CMD_MODE", "upper")

	cmdFlow := Flow{
		ID: "custom.cmd", Name: "转大写命令", Input: MediaText, Enabled: true,
		Stages: []FlowStage{{ID: "s1", Steps: []FlowStep{{
			ID: "cmd", Name: "本机命令", Block: "command",
			Config: map[string]any{
				"program": os.Args[0],
				"args":    []string{"-test.run=^TestHelperProcess$", "--"},
			},
		}}}},
	}
	if _, err := c.SaveFlow(cmdFlow); err == nil {
		t.Fatal("Workspace.SaveFlow accepted command block")
	}
	saved, err := c.SaveFlowAdmin(cmdFlow)
	if err != nil {
		t.Fatalf("SaveFlowAdmin failed: %v", err)
	}
	if _, err := c.RunFlow(context.Background(), FlowRequest{FlowID: saved.ID, Input: FlowInput{Text: "hi"}}, nil); err == nil {
		t.Fatal("Workspace.RunFlow executed command flow")
	}

	// Shell metacharacters must pass verbatim (no sh -c expansion).
	res, err := c.RunFlowAdmin(context.Background(), FlowRequest{
		FlowID: saved.ID,
		Input:  FlowInput{Text: "hello $(echo pwned)"},
	}, nil)
	if err != nil {
		t.Fatalf("command execution failed: %v", err)
	}
	if res.FinalText != "HELLO $(ECHO PWNED)" {
		t.Errorf("command output = %q", res.FinalText)
	}

	// Non-zero exit surfaces stderr.
	t.Setenv("MYAOI_TEST_CMD_MODE", "fail")
	if _, err := c.RunFlowAdmin(context.Background(), FlowRequest{FlowID: saved.ID, Input: FlowInput{Text: "x"}}, nil); err == nil || !strings.Contains(err.Error(), "boom from helper stderr") {
		t.Errorf("expected stderr error, got %v", err)
	}

	// AI FlowComposerPrompt must never expose elevated blocks.
	prompt := FlowComposerPrompt(c.Blocks())
	if strings.Contains(prompt, "\n- http ") || strings.Contains(prompt, "\n- command ") {
		t.Errorf("FlowComposerPrompt leaked elevated blocks: %s", prompt)
	}
}

func TestSetExternalAPIAndDeleteProviderPrunesAllowlist(t *testing.T) {
	c := newFlowTestCore(t, func(context.Context, ChatRequest, func(string)) error { return nil }, "")
	p2, err := c.AddDefaultProvider()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetExternalAPI(true, []string{"openai", p2.ID, "nonexistent", "openai"}); err != nil {
		t.Fatal(err)
	}
	cfg := c.Snapshot().Config
	if !cfg.ExternalAPIEnabled || len(cfg.ExternalProviders) != 2 {
		t.Fatalf("external config = %+v", cfg)
	}
	if err := c.DeleteProvider(p2.ID); err != nil {
		t.Fatal(err)
	}
	cfg = c.Snapshot().Config
	if len(cfg.ExternalProviders) != 1 || cfg.ExternalProviders[0] != "openai" {
		t.Errorf("DeleteProvider did not prune ExternalProviders: %v", cfg.ExternalProviders)
	}
}
