package main

import (
	"runtime"
	"testing"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo/ui"
)

func TestCaptureHUDViewRendersCleanly(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	hud := newCaptureHUD(h.a)
	flows := []core.Flow{
		{ID: "builtin_ocr_translate", Name: "截图翻译"},
		{ID: "ocr_only", Name: "仅提文字"},
		{ID: "code_explain", Name: "解释代码"},
	}
	hud.activeFlowID.Set("builtin_ocr_translate")
	hud.flows.Set(flows)

	tt := ui.NewTester(hud.hudView, captureHUDWidth, captureHUDHeight)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()
	wants := []string{"喵译 · 截图识别", "拖拽框选区域", "截图翻译", "仅提文字", "解释代码", "Esc"}
	if runtime.GOOS == "darwin" {
		wants = append(wants, "Space")
	}
	for _, want := range wants {
		if !tt.HasText(want) {
			t.Errorf("HUD missing %q in %q", want, tt.Texts())
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("HUD has untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("HUD has static effects: %v", se)
	}

	ft := ui.NewTester(hud.frameView, 1280, 800)
	ft.Frame()
	if u := ft.Untracked(); len(u) > 0 {
		t.Errorf("frameView has untracked signal reads: %v", u)
	}
	if se := ft.StaticEffects(); len(se) > 0 {
		t.Errorf("frameView has static effects: %v", se)
	}
}
