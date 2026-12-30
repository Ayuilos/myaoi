package main

import (
	"strings"
	"testing"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo/ui"
)

func TestPanelPureQRURLCardAndEnterAction(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt

	var opened []string
	h.a.panel.openURL = func(u string) { opened = append(opened, u) }

	urlCode := core.ClassifyBarcode(core.SymbologyQR, "https://github.com/ayuilos/myaoi/releases/tag/v0.3.7", core.BarcodeRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8})
	h.a.presentDirectQRInPanel("", "builtin.ocr_translate", []byte("crop-png"), urlCode, true)
	tt.Frame()

	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "github.com") || !strings.Contains(joined, urlCode.Payload) {
		t.Fatalf("expected Pure-QR URL card content, got texts: %v", tt.Texts())
	}
	if !strings.Contains(joined, locales.PanelQRBadgeLocal()) {
		t.Fatalf("expected offline local badge, got texts: %v", tt.Texts())
	}
	if got := len(h.requests()); got != 0 {
		t.Fatalf("Pure-QR URL must make 0 LLM requests, got %d", got)
	}

	// Copy Link button copies URL.
	tt.SetClipboard("")
	if err := tt.Click(locales.PanelQRCopyLinkBtn()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.Clipboard() != urlCode.Payload {
		t.Fatalf("Copy Link copied %q, want %q", tt.Clipboard(), urlCode.Payload)
	}

	// Clicking Open Link opens URL.
	if err := tt.Click(locales.PanelQROpenLinkBtn()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(opened) != 1 || opened[0] != urlCode.Payload {
		t.Fatalf("expected Open Link to launch URL once, opened=%v", opened)
	}

	// Pressing Enter also opens safe http/https link.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(opened) != 2 {
		t.Fatalf("expected Enter to trigger Open Link, opened=%v", opened)
	}
}

func TestPanelPureQRWiFiMaskingRevealAndHideReset(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt

	wifi := core.ClassifyBarcode(core.SymbologyQR, "WIFI:T:WPA;S:Myaoi-Studio-5G;P:TopSecret#2027;;", core.BarcodeRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8})
	h.a.presentDirectQRInPanel("", "builtin.ocr_translate", []byte("wifi-png"), wifi, true)
	tt.Frame()

	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "Myaoi-Studio-5G") || !strings.Contains(joined, "••••••••••••") {
		t.Fatalf("expected masked Wi-Fi card, got texts: %v", tt.Texts())
	}
	if strings.Contains(joined, "TopSecret#2027") {
		t.Fatalf("Wi-Fi password must be masked by default, got texts: %v", tt.Texts())
	}

	// Toggle reveal to show plaintext password.
	if err := tt.Click(locales.PanelQRShowSecretBtn()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "TopSecret#2027") {
		t.Fatalf("expected revealed Wi-Fi password after clicking Show, got texts: %v", tt.Texts())
	}

	// Copy Password copies the raw password.
	tt.SetClipboard("")
	if err := tt.Click(locales.PanelQRCopyPwdBtn()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.Clipboard() != "TopSecret#2027" {
		t.Fatalf("Copy Password copied %q, want TopSecret#2027", tt.Clipboard())
	}

	// Hiding the panel must reset secret reveal back to masked.
	h.a.panel.qrRevealSecret.Set(false)
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), "\n"), "TopSecret#2027") {
		t.Fatalf("expected password masked again after reset")
	}
}

func TestPanelPureQRCustomURITwoStepConfirmAndDangerousSchemeBlock(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt

	var opened []string
	h.a.panel.openURL = func(u string) { opened = append(opened, u) }

	wx := core.ClassifyBarcode(core.SymbologyQR, "weixin://dl/business/?t=8a9c4e", core.BarcodeRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8})
	h.a.presentDirectQRInPanel("", "builtin.ocr_translate", []byte("wx-png"), wx, true)
	tt.Frame()

	// Enter must copy, NEVER auto-launch custom URI scheme.
	tt.SetClipboard("")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(opened) != 0 {
		t.Fatalf("Enter must NOT auto-launch custom URI scheme, opened=%v", opened)
	}
	if tt.Clipboard() != wx.Payload {
		t.Fatalf("Enter should copy custom URI payload, got %q", tt.Clipboard())
	}

	// Step 1: Click "仍要唤起…" -> reveals inline confirmation, does NOT launch yet.
	if err := tt.Click(locales.PanelQRLaunchAnywayBtn()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(opened) != 0 {
		t.Fatalf("first click must not launch custom scheme, opened=%v", opened)
	}
	confirmLbl := locales.PanelQRConfirmLaunchBtn("weixin://")
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), confirmLbl) {
		t.Fatalf("expected 2-step confirm button %q, got texts: %v", confirmLbl, tt.Texts())
	}

	// Esc cancels confirmation without hiding.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if h.a.panel.qrConfirmScheme.Peek() != "" {
		t.Fatalf("Esc should clear pending custom-scheme confirmation")
	}

	// Confirm launch opens custom URI on second click.
	if err := tt.Click(locales.PanelQRLaunchAnywayBtn()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(confirmLbl); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(opened) != 1 || opened[0] != wx.Payload {
		t.Fatalf("expected confirmed custom URI launch, opened=%v", opened)
	}

	// Dangerous schemes must NEVER launch even if confirmedCustom=true.
	js := core.ClassifyBarcode(core.SymbologyQR, "javascript:alert(1)", core.BarcodeRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8})
	if h.a.openBarcodeURI(js, true) || len(opened) != 1 {
		t.Fatalf("javascript: URI must be strictly blocked, opened=%v", opened)
	}
}

func TestPanelMixedPosterDualTrackStripAndMultiQRSwitch(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt

	qr1 := core.ClassifyBarcode(core.SymbologyQR, "https://lu.ma/myaoi-tokyo-2027", core.BarcodeRect{X: 0.70, Y: 0.65, Width: 0.22, Height: 0.25})
	qr2 := core.ClassifyBarcode(core.SymbologyQR, "WIFI:T:WPA;S:Event-WiFi;P:Tokyo2027;;", core.BarcodeRect{X: 0.40, Y: 0.65, Width: 0.22, Height: 0.25})

	sl, _, ok := h.a.panel.findScreenshotSlot()
	if !ok {
		t.Fatal("expected screenshot slot")
	}
	h.a.panel.activateSlotState(sl.ID, false)
	h.a.panel.input.Set("Tokyo Desktop AI Meetup 2027")
	h.a.panel.updateOutput(h.a.panel.keyPeek(), func(output) output {
		return output{
			label: "译文",
			text:  "2027 东京桌面端 AI 开发者聚会",
			codes: []core.Barcode{qr1, qr2},
		}
	})
	tt.Frame()

	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "2027 东京桌面端 AI 开发者聚会") || !strings.Contains(joined, locales.PanelQRDetectedTag()) || !strings.Contains(joined, "lu.ma") {
		t.Fatalf("expected translation + companion QR strip, got texts: %v", tt.Texts())
	}

	// Switch to 2nd QR (Wi-Fi) via "1 / 2 ▾" pill, then open details card and press Esc to return.
	if err := tt.Click("1 / 2 ▾"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "Event-WiFi") {
		t.Fatalf("expected 2nd QR Event-WiFi after switching, got texts: %v", tt.Texts())
	}
	if err := tt.Click(locales.PanelQRViewCardBtn()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !h.a.panel.qrInspectOverlay.Peek() || !strings.Contains(strings.Join(tt.Texts(), "\n"), locales.PanelQRBackToTranslationBtn()) {
		t.Fatalf("expected QR inspect overlay card, got texts: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if h.a.panel.qrInspectOverlay.Peek() {
		t.Fatalf("Esc should exit QR inspect overlay back to translation")
	}
}

func TestPanelQRAuditRegressionsTranslateKeyIDNHideAndEphemeral(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets(key, "sk-test"))
	tt := h.tt

	// 1. F-04: Raw UTF-8 IDN homograph requires 2-step confirmation (never 1-click / Enter open).
	var opened []string
	h.a.panel.openURL = func(u string) { opened = append(opened, u) }
	idn := core.ClassifyBarcode(core.SymbologyQR, "https://аpple.com/login", core.BarcodeRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8})
	h.a.presentDirectQRInPanel("", "builtin.ocr_translate", []byte("idn-png"), idn, true)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(opened) != 0 {
		t.Fatalf("Enter must NOT auto-open raw UTF-8 IDN homograph URL, opened=%v", opened)
	}
	if h.a.openBarcodeURI(idn, false) || len(opened) != 0 {
		t.Fatalf("first openBarcodeURI on IDN must require confirmation")
	}
	if !h.a.openBarcodeURI(idn, true) || len(opened) != 1 {
		t.Fatalf("confirmed openBarcodeURI on IDN should open once, opened=%v", opened)
	}

	// 2. F-06: 1-stage OCR flow (builtin.ocr) Translate Text button writes to p.key(),
	// keeps QR companion strip, and does NOT revert to QR card on subsequent target switch / rerun.
	textQR := core.ClassifyBarcode(core.SymbologyQR, "ORDER-998877-TOKYO", core.BarcodeRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8})
	h.a.presentDirectQRInPanel("", "builtin.ocr", []byte("opaque-qr-png"), textQR, true)
	tt.Frame()
	if err := tt.Click(locales.PanelQRTranslateTextBtn()); err != nil {
		t.Fatal(err)
	}
	h.idle()
	tt.Frame()
	if h.a.panel.qrShortCircuited.Peek() {
		t.Fatalf("expected Translate Text under 1-stage builtin.ocr to exit Pure-QR card on active key")
	}
	if got := h.a.panel.result.Peek(); got == "" || got == textQR.Payload {
		t.Fatalf("expected translated output on active p.key() under builtin.ocr, got %q", got)
	}
	if len(h.a.panel.codes.Peek()) != 1 {
		t.Fatalf("expected QR companion strip metadata preserved after Translate Text, codes=%+v", h.a.panel.codes.Peek())
	}
	if h.a.panel.lastOCRText != "" {
		t.Fatalf("expected lastOCRText cleared after Translate Text so rerun translates instead of re-decoding, got %q", h.a.panel.lastOCRText)
	}

	// 3. F-10: Changing target language resets qrRevealSecret / qrInspectOverlay; hide resets qrInspectOverlay.
	h.a.panel.qrRevealSecret.Set(true)
	h.a.panel.qrInspectOverlay.Set(true)
	h.a.panel.target.Set("English")
	tt.Frame()
	if h.a.panel.qrRevealSecret.Peek() || h.a.panel.qrInspectOverlay.Peek() {
		t.Fatalf("expected key change via target switch to reset qrRevealSecret & qrInspectOverlay")
	}
	h.a.panel.qrInspectOverlay.Set(true)
	h.a.panel.resetQROnHide()
	if h.a.panel.qrInspectOverlay.Peek() {
		t.Fatalf("expected resetQROnHide to clear qrInspectOverlay")
	}

	// 4. F-06: presentDirectQRInPanel on ephemeralSlotID must NOT corrupt p.activeSlotID.
	prevActive := h.a.panel.activeSlotID.Peek()
	h.a.panel.enterEphemeralQuiet("builtin.ocr_translate", "⌥⇧M")
	h.a.presentDirectQRInPanel(ephemeralSlotID, "builtin.ocr_translate", []byte("ep-png"), idn, false)
	if h.a.panel.activeSlotID.Peek() != prevActive {
		t.Fatalf("ephemeral presentDirectQRInPanel corrupted activeSlotID: got %q want %q", h.a.panel.activeSlotID.Peek(), prevActive)
	}
	h.a.panel.clearEphemeral()
}
