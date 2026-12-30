package core

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClassifyBarcodeAllKindsAndSecurityGuards(t *testing.T) {
	box := BarcodeRect{X: 0.1, Y: 0.2, Width: 0.3, Height: 0.3}

	// 1. Standard HTTPS URL
	u := ClassifyBarcode(SymbologyQR, "https://github.com/ayuilos/myaoi/releases/tag/v0.3.7?dl=1", box)
	if u.Kind != BarcodeKindURL || !u.CanOpenSafe || u.CanOpenConfirm || u.Host != "github.com" || u.PunycodeHost != "" {
		t.Fatalf("unexpected HTTPS classification: %+v", u)
	}
	if !strings.HasPrefix(u.PathSummary, "/ayuilos/myaoi") || !strings.HasSuffix(u.PathSummary, "?…") {
		t.Fatalf("unexpected PathSummary: %q", u.PathSummary)
	}

	// 2. Punycode & raw UTF-8 IDN homograph warnings require confirmation (never 1-click safe)
	puny := ClassifyBarcode(SymbologyQR, "https://xn--80ak6aa92e.com/login", box)
	if puny.Kind != BarcodeKindURL || puny.PunycodeHost != "xn--80ak6aa92e.com" || puny.CanOpenSafe || !puny.CanOpenConfirm {
		t.Fatalf("expected PunycodeHost warning + confirm-only: %+v", puny)
	}
	idn := ClassifyBarcode(SymbologyQR, "https://аpple.com/login", box) // Cyrillic 'а' U+0430
	if idn.Kind != BarcodeKindURL || idn.PunycodeHost != "аpple.com" || idn.CanOpenSafe || !idn.CanOpenConfirm {
		t.Fatalf("expected raw UTF-8 IDN homograph warning + confirm-only: %+v", idn)
	}
	// Bidi override U+202E in URL must not be launchable.
	bidi := ClassifyBarcode(SymbologyQR, "https://example.com/\u202emock", box)
	if bidi.CanOpenSafe || bidi.CanOpenConfirm {
		t.Fatalf("bidi control char URL must not be launchable: %+v", bidi)
	}
	// Unencoded space in mailto: must not be launchable.
	mtSpace := ClassifyBarcode(SymbologyQR, "mailto:alice@example.com?subject=hello world", box)
	if mtSpace.CanOpenSafe || mtSpace.CanOpenConfirm {
		t.Fatalf("mailto with unencoded space must not be launchable: %+v", mtSpace)
	}

	// 3. Wi-Fi with ZXing escapes + hidden flag
	wifi := ClassifyBarcode(SymbologyQR, `WIFI:T:WPA;S:Studio\;5G;P:My\:Pass\\123;H:true;;`, box)
	if wifi.Kind != BarcodeKindWiFi || wifi.WiFiSSID != "Studio;5G" || wifi.WiFiPassword != `My:Pass\123` || !wifi.WiFiHidden || wifi.WiFiAuth != "WPA2 / WPA3" {
		t.Fatalf("unexpected Wi-Fi classification: %+v", wifi)
	}
	openWifi := ClassifyBarcode(SymbologyQR, "WIFI:T:nopass;S:Guest;;", box)
	if openWifi.Kind != BarcodeKindWiFi || openWifi.WiFiSSID != "Guest" || openWifi.WiFiPassword != "" || openWifi.WiFiAuth != "Open" {
		t.Fatalf("unexpected Open Wi-Fi classification: %+v", openWifi)
	}

	// 4. 2FA otpauth://
	otp := ClassifyBarcode(SymbologyQR, "otpauth://totp/GitHub:ayuilos@example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub", box)
	if otp.Kind != BarcodeKindOTP || otp.OTPIssuer != "GitHub" || otp.OTPAccount != "ayuilos@example.com" || otp.OTPSecret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("unexpected OTP classification: %+v", otp)
	}

	// 5. vCard & MeCard contacts
	vc := ClassifyBarcode(SymbologyQR, "BEGIN:VCARD\nVERSION:3.0\nFN:Alice Chen\nORG:Myaoi Lab\nTEL:+81-90-1234-5678\nEMAIL:alice@example.com\nEND:VCARD", box)
	if vc.Kind != BarcodeKindContact || vc.ContactName != "Alice Chen" || vc.ContactOrg != "Myaoi Lab" || vc.ContactPhone != "+81-90-1234-5678" || vc.ContactEmail != "alice@example.com" {
		t.Fatalf("unexpected vCard classification: %+v", vc)
	}
	mc := ClassifyBarcode(SymbologyQR, `MECARD:N:Bob\;Lin;ORG:Studio;TEL:13800138000;EMAIL:bob@example.com;;`, box)
	if mc.Kind != BarcodeKindContact || mc.ContactName != "Bob;Lin" || mc.ContactEmail != "bob@example.com" {
		t.Fatalf("unexpected MeCard classification: %+v", mc)
	}

	// 6. mailto / tel action URIs (confirm-only, never 1-click safe)
	mt := ClassifyBarcode(SymbologyQR, "mailto:support@myaoi.ayuilos.me?subject=Hi", box)
	if mt.Kind != BarcodeKindActionURI || mt.CanOpenSafe || !mt.CanOpenConfirm || mt.ContactEmail != "support@myaoi.ayuilos.me" {
		t.Fatalf("unexpected mailto classification: %+v", mt)
	}

	// 7. Custom app URI scheme (confirm-only)
	wx := ClassifyBarcode(SymbologyQR, "weixin://dl/business/?t=8a9c4e", box)
	if wx.Kind != BarcodeKindCustomURI || wx.Scheme != "weixin" || wx.CanOpenSafe || !wx.CanOpenConfirm {
		t.Fatalf("unexpected custom URI classification: %+v", wx)
	}

	// 8. Dangerous URI schemes must NEVER be launchable
	for _, raw := range []string{
		"javascript:alert(1)",
		"file:///etc/passwd",
		"data:text/html,<h1>x</h1>",
		"vbscript:msgbox(1)",
		"smb://attacker.local/share",
		"ms-appinstaller://?source=https://evil.test/a.msix",
		"search-ms:query=passwords",
		"dav://attacker.local/share",
	} {
		d := ClassifyBarcode(SymbologyQR, raw, box)
		if d.CanOpenSafe || d.CanOpenConfirm {
			t.Fatalf("dangerous URI %q must have CanOpenSafe=false && CanOpenConfirm=false, got %+v", raw, d)
		}
	}

	// 9. Opaque tokens vs Natural language prose
	for _, raw := range []string{
		`{"token":"abc123","exp":9999}`,
		"550e8400-e29b-41d4-a716-446655440000",
		"QWxhZGRpbjpvcGVuIHNlc2FtZQ==",
		"9876543210123",
	} {
		op := ClassifyBarcode(SymbologyQR, raw, box)
		if op.Kind != BarcodeKindOpaqueText {
			t.Fatalf("expected OpaqueText for %q, got %s", raw, op.Kind)
		}
	}
	for _, raw := range []string{
		"Welcome to the Tokyo Desktop AI Meetup this Saturday afternoon.",
		"欢迎参加东京桌面端 AI 开发者聚会，请提前签到入场。",
		"東京デスクトップAIミートアップへようこそ。",
	} {
		nat := ClassifyBarcode(SymbologyQR, raw, box)
		if nat.Kind != BarcodeKindNaturalText {
			t.Fatalf("expected NaturalText for %q, got %s", raw, nat.Kind)
		}
	}
}

func TestBarcodeHistoryRedactionAndScreenshotSuppression(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.HistorySaveScreenshots = true
	cfg.Providers = []Provider{{ID: "p1", Kind: KindOpenAI, Name: "Test", BaseURL: "http://127.0.0.1:1", Model: "m1"}}
	cfg.TextProvider, cfg.OCRProvider = "p1", "p1"
	secrets := newMemorySecrets()
	_ = secrets.Set("provider.p1", []byte("sk-test-secret-123456"))

	k, err := OpenDataDir(dir, secrets, Options{
		DataDir: dir,
		Secrets: secrets,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.SetHistorySettings(HistorySettings{SaveScreenshots: true, RetentionDays: 90, MaxEntries: 1000}); err != nil {
		t.Fatal(err)
	}

	wifi := ClassifyBarcode(SymbologyQR, `WIFI:T:WPA;S:Lab-5G;P:Ultra\;SecretPwd99;H:false;;`, BarcodeRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8})
	otp := ClassifyBarcode(SymbologyQR, "otpauth://totp/GitHub:dev@example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub", BarcodeRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8})

	k.RecordBarcodeScan([]Barcode{wifi}, []byte("fake-wifi-png"), SourceContext{Origin: OriginCapture}, 4*time.Millisecond)
	k.RecordBarcodeScan([]Barcode{otp}, []byte("fake-otp-png"), SourceContext{Origin: OriginCapture}, 3*time.Millisecond)

	entries := k.ListHistory(HistoryQuery{Limit: 10})
	if len(entries) < 2 {
		t.Fatalf("expected 2 history entries, got %d", len(entries))
	}
	for _, e := range entries {
		if strings.Contains(e.InputText, "Ultra") || strings.Contains(e.OutputText, "Ultra") ||
			strings.Contains(e.InputText, "JBSWY3DPEHPK3PXP") || strings.Contains(e.OutputText, "JBSWY3DPEHPK3PXP") {
			t.Fatalf("sensitive QR secret leaked into history entry: %+v", e)
		}
		if e.ImageFile != "" {
			t.Fatalf("sensitive QR screenshot must NOT be saved on disk, got ImageFile=%q", e.ImageFile)
		}
	}

	// Verify on-disk JSONL contains zero raw Wi-Fi password or OTP secret, and no PNG files exist.
	histDir := filepath.Join(dir, "history")
	files, _ := os.ReadDir(histDir)
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".jsonl") {
			raw, _ := os.ReadFile(filepath.Join(histDir, f.Name()))
			s := string(raw)
			if strings.Contains(s, "SecretPwd99") || strings.Contains(s, "JBSWY3DPEHPK3PXP") {
				t.Fatalf("raw QR secret leaked to disk jsonl: %s", s)
			}
		}
	}
	if imgs, err := os.ReadDir(filepath.Join(histDir, "images")); err == nil && len(imgs) > 0 {
		t.Fatalf("expected zero saved screenshots for sensitive QR codes, found %d", len(imgs))
	}
}

func TestFlowEnginePureQRShortCircuitNaturalLanguageAndMixedPoster(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Providers = []Provider{{ID: "p1", Kind: KindOpenAI, Name: "Test", BaseURL: "https://api.example.com/v1", Model: "m1"}}
	cfg.TextProvider, cfg.OCRProvider = "p1", "p1"
	secrets := newMemorySecrets()
	_ = secrets.Set("provider.p1", []byte("sk-test-secret-123456"))

	// 1. Pure URL QR under builtin.ocr_translate -> 0 LLM calls, QRShortCircuited=true, even with OCREngine=OCRAI!
	t.Run("pure URL short-circuits locally even under AI OCR", func(t *testing.T) {
		cfgAI := cfg
		cfgAI.OCREngine = OCRAI
		streamCalls := 0
		qrCode := ClassifyBarcode(SymbologyQR, "https://github.com/ayuilos/myaoi", BarcodeRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8})
		k, err := NewWithConfig(cfgAI, Options{
			Secrets: secrets,
			DetectBarcodes: func(context.Context, []byte) ([]Barcode, error) {
				return []Barcode{qrCode}, nil
			},
			Stream: func(_ context.Context, _ ChatRequest, onDelta func(string)) error {
				streamCalls++
				onDelta("should-not-run")
				return nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		res, err := k.RunFlow(context.Background(), FlowRequest{
			FlowID: "builtin.ocr_translate",
			Input:  FlowInput{Image: []byte("qr-png"), TargetLang: "简体中文"},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if streamCalls != 0 {
			t.Fatalf("expected 0 LLM calls for pure URL QR, got %d", streamCalls)
		}
		if !res.QRShortCircuited || res.SentImageToAI || len(res.Codes) != 1 || res.FinalText != "https://github.com/ayuilos/myaoi" {
			t.Fatalf("unexpected short-circuit FlowResult: %+v", res)
		}
		if len(res.Steps) < 2 || !res.Steps[1].Skipped {
			t.Fatalf("expected downstream translate step to be skipped, steps=%+v", res.Steps)
		}
	})

	// 2. Pure natural-language QR -> flows automatically into translation!
	t.Run("pure natural-language QR auto-translates", func(t *testing.T) {
		var seenUser string
		natCode := ClassifyBarcode(SymbologyQR, "Welcome to the Tokyo Desktop AI Meetup this Saturday.", BarcodeRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8})
		k, err := NewWithConfig(cfg, Options{
			Secrets: secrets,
			SystemRichOCR: func(context.Context, []byte) (string, []Barcode, error) {
				return "", []Barcode{natCode}, nil
			},
			Stream: func(_ context.Context, req ChatRequest, onDelta func(string)) error {
				seenUser = req.User
				onDelta("欢迎参加本周六的东京桌面端 AI 聚会。")
				return nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		res, err := k.RunFlow(context.Background(), FlowRequest{
			FlowID: "builtin.ocr_translate",
			Input:  FlowInput{Image: []byte("nat-qr-png"), TargetLang: "简体中文"},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if res.QRShortCircuited {
			t.Fatalf("natural-language QR should NOT short-circuit translation")
		}
		if seenUser != natCode.Payload || res.FinalText != "欢迎参加本周六的东京桌面端 AI 聚会。" || len(res.Codes) != 1 {
			t.Fatalf("unexpected natural-language QR FlowResult: seenUser=%q res=%+v", seenUser, res)
		}
	})

	// 3. Mixed poster (body text + QR code) -> translates ONLY body text, attaches QR in Codes!
	t.Run("mixed poster dual-track preserves clean translation and QR code", func(t *testing.T) {
		var seenUser string
		posterQR := ClassifyBarcode(SymbologyQR, "https://lu.ma/myaoi-tokyo-2027", BarcodeRect{X: 0.72, Y: 0.68, Width: 0.20, Height: 0.24})
		k, err := NewWithConfig(cfg, Options{
			Secrets: secrets,
			SystemRichOCR: func(context.Context, []byte) (string, []Barcode, error) {
				return "Tokyo Desktop AI Meetup 2027", []Barcode{posterQR}, nil
			},
			Stream: func(_ context.Context, req ChatRequest, onDelta func(string)) error {
				seenUser = req.User
				onDelta("2027 东京桌面端 AI 开发者聚会")
				return nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		res, err := k.RunFlow(context.Background(), FlowRequest{
			FlowID: "builtin.ocr_translate",
			Input:  FlowInput{Image: []byte("poster-png"), TargetLang: "简体中文"},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if res.QRShortCircuited {
			t.Fatalf("mixed poster must not short-circuit translation")
		}
		if seenUser != "Tokyo Desktop AI Meetup 2027" || strings.Contains(seenUser, "lu.ma") {
			t.Fatalf("LLM prompt polluted by QR URL: %q", seenUser)
		}
		if res.FinalText != "2027 东京桌面端 AI 开发者聚会" || len(res.Codes) != 1 || res.Codes[0].Host != "lu.ma" {
			t.Fatalf("unexpected mixed poster FlowResult: %+v", res)
		}
	})
}

func TestBarcodeAuditRegressionsPrivacySpanAndNaN(t *testing.T) {
	// F-05: NormalizeBarcodeRect clamps NaN / Inf safely to finite [0..1].
	nr := NormalizeBarcodeRect(BarcodeRect{X: math.NaN(), Y: math.Inf(1), Width: math.Inf(-1), Height: math.NaN()})
	if math.IsNaN(nr.X) || math.IsNaN(nr.Y) || math.IsNaN(nr.Width) || math.IsNaN(nr.Height) ||
		math.IsInf(nr.X, 0) || math.IsInf(nr.Y, 0) || math.IsInf(nr.Width, 0) || math.IsInf(nr.Height, 0) {
		t.Fatalf("NormalizeBarcodeRect leaked non-finite value: %+v", nr)
	}

	// F-03: Multi-byte UTF-8 case-folding prefix before WIFI:, ;; empty fields,
	// whitespace around P:, and inline second WIFI: payload must not panic and must redact all passwords.
	trickyWiFi := "ɐɐɐɐɐɐWIFI:T:WPA;S:Lab;; P :Secret123;; WIFI:S:Lab2;P:Second\\;Pwd;;"
	redactedWiFi := RedactBarcodeSecrets(trickyWiFi)
	if strings.Contains(redactedWiFi, "Secret123") || strings.Contains(redactedWiFi, "Second") {
		t.Fatalf("FindWiFiPasswordSpans missed password in tricky payload: %q", redactedWiFi)
	}
	// Multi-param otpauth:// with data= before secret= must redact BOTH values.
	trickyOTP := "otpauth://totp/GitHub?data=metaVal&secret=JBSWY3DPEHPK3PXP&secret=SECONDSECRET"
	redactedOTP := RedactBarcodeSecrets(trickyOTP)
	if strings.Contains(redactedOTP, "metaVal") || strings.Contains(redactedOTP, "JBSWY3DPEHPK3PXP") || strings.Contains(redactedOTP, "SECONDSECRET") {
		t.Fatalf("FindOTPSecretSpans missed param in multi-param OTP URI: %q", redactedOTP)
	}

	// F-01: Small-area (<36%) Wi-Fi / 2FA QR under OCRAI with customPrompt must NEVER upload to remote cloud AI.
	cfg := DefaultConfig()
	cfg.OCREngine = OCRAI
	cfg.Providers = []Provider{{ID: "p1", Kind: KindOpenAI, Name: "Cloud", BaseURL: "https://api.example.com/v1", Model: "vision-1"}}
	cfg.TextProvider, cfg.OCRProvider = "p1", "p1"
	secrets := newMemorySecrets()
	_ = secrets.Set("provider.p1", []byte("sk-cloud-123456"))

	cloudCalls := 0
	smallWiFi := ClassifyBarcode(SymbologyQR, "WIFI:T:WPA;S:Router;P:NoCloudPwd99;;", BarcodeRect{X: 0.05, Y: 0.05, Width: 0.05, Height: 0.05}) // 0.25% area
	k, err := NewWithConfig(cfg, Options{
		Secrets: secrets,
		DetectBarcodes: func(context.Context, []byte) ([]Barcode, error) {
			return []Barcode{smallWiFi}, nil
		},
		Stream: func(_ context.Context, _ ChatRequest, onDelta func(string)) error {
			cloudCalls++
			onDelta("cloud-response")
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	customOCRFlow := Flow{
		ID: "test.custom_ocr", Name: "Custom OCR", Input: MediaImage, Enabled: true,
		Stages: []FlowStage{{ID: "s1", Steps: []FlowStep{{ID: "ocr", Block: "ocr", Config: map[string]any{"engine": "ai", "prompt": "extract everything"}}}}},
	}
	res, err := k.RunFlow(context.Background(), FlowRequest{
		Inline: &customOCRFlow,
		Input:  FlowInput{Image: []byte("full-desktop-with-small-wifi-qr")},
	}, nil)
	if err != nil {
		t.Fatalf("RunFlow with small sensitive QR failed: %v", err)
	}
	if cloudCalls != 0 || res.SentImageToAI {
		t.Fatalf("sensitive small QR must NEVER upload to cloud AI: cloudCalls=%d SentImageToAI=%v", cloudCalls, res.SentImageToAI)
	}

	// F-09 & F-14: When local system text OCR returns an error after decoding a sensitive QR,
	// preserve the QR code (err == nil) and suppress saving the PNG to history/images/.
	dir := t.TempDir()
	k2, err := OpenDataDir(dir, secrets, Options{
		DataDir: dir,
		Secrets: secrets,
		SystemRichOCR: func(context.Context, []byte) (string, []Barcode, error) {
			return "", []Barcode{smallWiFi}, errors.New("tesseract exited 1")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := k2.SetHistorySettings(HistorySettings{SaveScreenshots: true, RetentionDays: 90, MaxEntries: 1000}); err != nil {
		t.Fatal(err)
	}
	ocrRes, err := k2.RecognizeImageDetail(context.Background(), []byte("fake-sensitive-png"), SourceContext{Origin: OriginCapture})
	if err != nil {
		t.Fatalf("expected decoded barcode to survive system text OCR error, got err=%v", err)
	}
	if len(ocrRes.Codes) != 1 || ocrRes.Codes[0].WiFiSSID != "Router" {
		t.Fatalf("unexpected preserved OCRResult: %+v", ocrRes)
	}
	if imgs, err := os.ReadDir(filepath.Join(dir, "history", "images")); err == nil && len(imgs) > 0 {
		t.Fatalf("sensitive QR PNG must never be written to history/images/, found %d", len(imgs))
	}
}
