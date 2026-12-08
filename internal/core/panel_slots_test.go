package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPanelSlotsDefaultsAndSanitize(t *testing.T) {
	cfg := DefaultConfig()
	if len(cfg.PanelSlots) != 4 {
		t.Fatalf("len(PanelSlots) = %d, want 4", len(cfg.PanelSlots))
	}
	if cfg.PanelSlots[0].FlowID != "builtin.translate" || cfg.PanelSlots[0].InputSource.Kind != InputShared {
		t.Fatalf("slot 0 = %+v", cfg.PanelSlots[0])
	}
	if cfg.PanelSlots[1].FlowID != "builtin.rewrite" || cfg.PanelSlots[1].InputSource.Kind != InputShared {
		t.Fatalf("slot 1 = %+v", cfg.PanelSlots[1])
	}
	if cfg.PanelSlots[2].FlowID != "builtin.ocr_translate" || cfg.PanelSlots[2].InputSource.Kind != InputScreenshot || !cfg.PanelSlots[2].AllowOCRSwap {
		t.Fatalf("slot 2 = %+v", cfg.PanelSlots[2])
	}
	if cfg.PanelSlots[3].Kind != SlotKindLibrary {
		t.Fatalf("slot 3 = %+v", cfg.PanelSlots[3])
	}

	// Legacy config migration without panelSlots propagates OCRFlowID.
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"ocrFlowID":"builtin.ocr_academic"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.PanelSlots) != 4 {
		t.Fatalf("migrated slots = %d, want 4", len(loaded.PanelSlots))
	}
	if loaded.PanelSlots[2].FlowID != "builtin.ocr_academic" {
		t.Fatalf("migrated ocr slot flowID = %q, want builtin.ocr_academic", loaded.PanelSlots[2].FlowID)
	}
}

func TestSetPanelSlotsValidationAndHealing(t *testing.T) {
	dir := t.TempDir()
	c, err := OpenDataDir(dir, newMemorySecrets(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Empty slots rejected.
	if err := c.SetPanelSlots(nil); err == nil {
		t.Fatal("expected error for 0 slots")
	}
	// Exceeding fixed cap (9) rejected.
	tenSlots := make([]PanelSlot, MaxPanelSlotsCap+1)
	for i := range tenSlots {
		tenSlots[i] = PanelSlot{
			ID:          "s_" + string(rune('a'+i)),
			Kind:        SlotKindFlow,
			FlowID:      "builtin.translate",
			InputSource: SlotInputSource{Kind: InputShared},
		}
	}
	if err := c.SetPanelSlots(tenSlots); err == nil {
		t.Fatal("expected error when len(slots) > MaxPanelSlotsCap")
	}
	// Self-reference rejected.
	badSelf := []PanelSlot{{
		ID: "s1", Kind: SlotKindFlow, FlowID: "builtin.translate",
		InputSource: SlotInputSource{Kind: InputSlotOutput, FromSlotID: "s1"},
	}}
	if err := c.SetPanelSlots(badSelf); err == nil {
		t.Fatal("expected error for self-referencing slot")
	}
	// Cycle in slot_input rejected.
	badCycle := []PanelSlot{
		{ID: "s1", Kind: SlotKindFlow, FlowID: "builtin.translate", InputSource: SlotInputSource{Kind: InputSlotInput, FromSlotID: "s2"}},
		{ID: "s2", Kind: SlotKindFlow, FlowID: "builtin.rewrite", InputSource: SlotInputSource{Kind: InputSlotInput, FromSlotID: "s1"}},
	}
	if err := c.SetPanelSlots(badCycle); err == nil {
		t.Fatal("expected error for cyclic slot_input")
	}

	// Valid 1-slot minimal config persists.
	oneSlot := []PanelSlot{{
		ID: "only", Name: "极简翻译", Kind: SlotKindFlow, FlowID: "builtin.translate",
		InputSource: SlotInputSource{Kind: InputShared},
	}}
	if err := c.SetPanelSlots(oneSlot); err != nil {
		t.Fatalf("1-slot SetPanelSlots failed: %v", err)
	}
	snap := c.Snapshot()
	if len(snap.Config.PanelSlots) != 1 || snap.Config.PanelSlots[0].Name != "极简翻译" {
		t.Fatalf("unexpected 1-slot snapshot: %+v", snap.Config.PanelSlots)
	}

	// Valid 9-slot max cap persists.
	if err := c.SetPanelSlots(tenSlots[:MaxPanelSlotsCap]); err != nil {
		t.Fatalf("9-slot SetPanelSlots failed: %v", err)
	}
	if got := len(c.Snapshot().Config.PanelSlots); got != MaxPanelSlotsCap {
		t.Fatalf("len(PanelSlots) = %d, want %d", got, MaxPanelSlotsCap)
	}

	// Valid custom flow slot, then deleting the custom flow heals the slot.
	customFlow, err := c.SaveFlow(Flow{
		ID: "custom.note", Name: "笔记", Input: MediaText, Enabled: true,
		Stages: []FlowStage{{ID: "s1", Steps: []FlowStep{{ID: "p", Block: "prompt", Config: map[string]any{"prompt": "{{prev}}"}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	customSlots := []PanelSlot{
		{ID: "s1", Kind: SlotKindFlow, FlowID: customFlow.ID, InputSource: SlotInputSource{Kind: InputIsolated}},
		{ID: "s2", Kind: SlotKindFlow, FlowID: "builtin.translate", InputSource: SlotInputSource{Kind: InputSlotOutput, FromSlotID: "s1"}},
	}
	if err := c.SetPanelSlots(customSlots); err != nil {
		t.Fatalf("custom slots failed: %v", err)
	}
	if err := c.DeleteFlow(customFlow.ID); err != nil {
		t.Fatal(err)
	}
	healed := c.Snapshot().Config.PanelSlots
	if healed[0].FlowID != "builtin.translate" {
		t.Fatalf("deleted flow slot not healed: %+v", healed[0])
	}
}

func TestBuiltinTranslateRewriteFlowsAndCapabilities(t *testing.T) {
	all := AllFlows(nil, nil)
	tr, ok := flowByIDSlice(all, "builtin.translate")
	if !ok || !FlowUsesRuntimeTargetLang(tr) || FlowUsesRuntimeRewriteStyle(tr) || FlowIsImageInput(tr) {
		t.Fatalf("builtin.translate capabilities wrong: ok=%v tr=%+v", ok, tr)
	}
	rw, ok := flowByIDSlice(all, "builtin.rewrite")
	if !ok || FlowUsesRuntimeTargetLang(rw) || !FlowUsesRuntimeRewriteStyle(rw) || FlowIsImageInput(rw) {
		t.Fatalf("builtin.rewrite capabilities wrong: ok=%v rw=%+v", ok, rw)
	}
	ocr, ok := flowByIDSlice(all, "builtin.ocr_translate")
	if !ok || !FlowUsesRuntimeTargetLang(ocr) || FlowUsesRuntimeRewriteStyle(ocr) || !FlowIsImageInput(ocr) {
		t.Fatalf("builtin.ocr_translate capabilities wrong: ok=%v ocr=%+v", ok, ocr)
	}
	dual, ok := flowByIDSlice(all, "builtin.dual_rewrite")
	if !ok || FlowUsesRuntimeRewriteStyle(dual) {
		t.Fatalf("builtin.dual_rewrite has pinned styles and should not use runtime rewrite dial")
	}

	// Execute builtin.rewrite with runtime RewriteStyle and RewriteInstruction.
	var gotSystems []string
	cfg := DefaultConfig()
	cfg.Providers = []Provider{{ID: "openai", Kind: KindOpenAI, Name: "OpenAI", BaseURL: KindBaseURL(KindOpenAI), Model: "m"}}
	sec := newMemorySecrets()
	_ = sec.Set("provider.openai", []byte("sk"))
	c, err := NewWithConfig(cfg, Options{
		DataDir: t.TempDir(),
		Secrets: sec,
		Stream: func(_ context.Context, r ChatRequest, onDelta func(string)) error {
			gotSystems = append(gotSystems, r.System)
			onDelta("ok")
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	styleIdx := 1 // 更简洁
	if _, err := c.RunFlow(context.Background(), FlowRequest{
		FlowID: "builtin.rewrite",
		Input:  FlowInput{Text: "hello", RewriteStyle: &styleIdx},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RunFlow(context.Background(), FlowRequest{
		FlowID: "builtin.rewrite",
		Input:  FlowInput{Text: "hello", RewriteInstruction: "Turn into haiku"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if len(gotSystems) != 2 || !strings.Contains(gotSystems[0], RewriteStyles[1].Instruction) || !strings.Contains(gotSystems[1], "Turn into haiku") {
		t.Fatalf("unexpected rewrite system prompts: %q", gotSystems)
	}
}
