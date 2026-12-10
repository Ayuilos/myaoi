package main

import (
	"bytes"
	"errors"
	"image/png"
	"strings"
	"testing"
	"unicode"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo/ui"
)

func TestParseKWinShotMetaAndDecodePixels(t *testing.T) {
	out := `({'format': <uint32 16>, 'height': <uint32 2>, 'scale': <1.5>, 'stride': <uint32 12>, 'type': <'raw'>, 'width': <uint32 2>},)`
	meta, err := parseKWinShotMeta(out)
	if err != nil {
		t.Fatalf("parseKWinShotMeta: %v", err)
	}
	if meta.Format != 16 || meta.Width != 2 || meta.Height != 2 || meta.Stride != 12 || meta.Scale != 1.5 {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	// 2x2 RGBX8888 with 4-byte row padding (stride=12).
	raw := make([]byte, 24)
	// Row 0, pixel (0,0): R=10, G=20, B=30
	raw[0], raw[1], raw[2], raw[3] = 10, 20, 30, 0
	// Row 1, pixel (1,1): R=200, G=150, B=100
	raw[16], raw[17], raw[18], raw[19] = 200, 150, 100, 0

	pngBytes, err := decodeKWinRawPixels(raw, meta)
	if err != nil {
		t.Fatalf("decodeKWinRawPixels(RGBX8888): %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 2 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}
	r, g, b, a := img.At(0, 0).RGBA()
	if r>>8 != 10 || g>>8 != 20 || b>>8 != 30 || a>>8 != 255 {
		t.Fatalf("pixel (0,0) = (%d,%d,%d,%d), want (10,20,30,255)", r>>8, g>>8, b>>8, a>>8)
	}
	r, g, b, a = img.At(1, 1).RGBA()
	if r>>8 != 200 || g>>8 != 150 || b>>8 != 100 || a>>8 != 255 {
		t.Fatalf("pixel (1,1) = (%d,%d,%d,%d), want (200,150,100,255)", r>>8, g>>8, b>>8, a>>8)
	}

	// Format 4 (RGB32 / little-endian BGRX)
	bgra := []byte{
		30, 20, 10, 0, // B=30, G=20, R=10
	}
	pngBytes, err = decodeKWinRawPixels(bgra, kwinShotMeta{Format: 4, Width: 1, Height: 1, Stride: 4})
	if err != nil {
		t.Fatalf("decodeKWinRawPixels(RGB32): %v", err)
	}
	img, err = png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode RGB32: %v", err)
	}
	r, g, b, a = img.At(0, 0).RGBA()
	if r>>8 != 10 || g>>8 != 20 || b>>8 != 30 || a>>8 != 255 {
		t.Fatalf("RGB32 pixel = (%d,%d,%d,%d), want (10,20,30,255)", r>>8, g>>8, b>>8, a>>8)
	}
}

func TestEncodeBGRA32ToPNG(t *testing.T) {
	// 2x1 top-down BGRA
	bgra := []byte{
		50, 100, 150, 0,
		10, 20, 30, 255,
	}
	out, err := encodeBGRA32ToPNG(bgra, 2, 1)
	if err != nil {
		t.Fatalf("encodeBGRA32ToPNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	r, g, b, a := img.At(0, 0).RGBA()
	if r>>8 != 150 || g>>8 != 100 || b>>8 != 50 || a>>8 != 255 {
		t.Fatalf("pixel 0 = (%d,%d,%d,%d), want (150,100,50,255)", r>>8, g>>8, b>>8, a>>8)
	}
}

func TestParseTesseractTSVAndParagraphs(t *testing.T) {
	tsv := strings.Join([]string{
		"level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext",
		"5\t1\t1\t1\t1\t1\t40\t40\t60\t24\t95\tFirst",
		"5\t1\t1\t1\t1\t2\t110\t40\t120\t24\t95\tparagraph.",
		"5\t1\t1\t1\t2\t1\t40\t72\t80\t24\t95\tSecond",
		"5\t1\t1\t1\t2\t2\t130\t72\t50\t24\t95\tline.",
		"5\t1\t2\t1\t1\t1\t40\t160\t40\t24\t95\t中文",
		"5\t1\t2\t1\t1\t2\t82\t160\t40\t24\t95\t测试",
	}, "\n")
	lines := parseTesseractTSV([]byte(tsv), 800, 400)
	if len(lines) != 3 {
		t.Fatalf("len(lines) = %d, want 3", len(lines))
	}
	got := formatOCRLines(lines)
	if !strings.Contains(got, "First paragraph.\nSecond line.") {
		t.Fatalf("expected wrapped line break in paragraph 1, got %q", got)
	}
	if !strings.Contains(got, "\n\n中文测试") {
		t.Fatalf("expected paragraph break and CJK tight join, got %q", got)
	}
}

func TestParseWindowsOCRJSON(t *testing.T) {
	// Include UTF-8 BOM as PowerShell may emit it.
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{
		"width": 800,
		"height": 400,
		"lines": [
			{"text": "Hello world", "x": 40, "y": 40, "w": 200, "h": 24},
			{"text": "Next paragraph", "x": 40, "y": 140, "w": 220, "h": 24}
		]
	}`)...)
	lines, err := parseWindowsOCRJSON(raw)
	if err != nil {
		t.Fatalf("parseWindowsOCRJSON: %v", err)
	}
	got := formatOCRLines(lines)
	if got != "Hello world\n\nNext paragraph" {
		t.Fatalf("got %q, want %q", got, "Hello world\n\nNext paragraph")
	}
}

func TestParseDesktopEntry(t *testing.T) {
	content := `[Desktop Entry]
Type=Application
Name=Firefox Web Browser
StartupWMClass=firefox
Exec=env MOZ_ENABLE_WAYLAND=1 /usr/lib/firefox/firefox %u
Icon=firefox
Categories=Network;WebBrowser;
`
	app, icon, bin, ok := parseDesktopEntry(content, "/usr/share/applications/firefox.desktop")
	if !ok {
		t.Fatal("expected parseDesktopEntry to succeed")
	}
	if app.ID != "firefox" || app.Name != "Firefox Web Browser" || icon != "firefox" || bin != "firefox" {
		t.Fatalf("unexpected parsed desktop entry: app=%+v icon=%q bin=%q", app, icon, bin)
	}

	hidden := "[Desktop Entry]\nType=Application\nName=Helper\nNoDisplay=true\n"
	if _, _, _, ok := parseDesktopEntry(hidden, "/usr/share/applications/helper.desktop"); ok {
		t.Fatal("expected NoDisplay=true desktop entry to be skipped")
	}
}

func TestLocalizeCoreErrorEnglishAndChinese(t *testing.T) {
	tt := ui.NewTester(func() {}, 100, 100)
	t.Cleanup(func() { tt.SetLocale("") })
	hasHan := func(s string) bool {
		for _, r := range s {
			if unicode.Is(unicode.Han, r) {
				return true
			}
		}
		return false
	}

	tt.SetLocale("")
	tt.SetLocale("en")
	cases := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "stage wraps connection error",
			err:  &core.StageError{Stage: 2, Err: errors.New("dial tcp 100.64.0.3:3425: connection refused")},
			want: "Pipeline stage 2 failed: dial tcp 100.64.0.3:3425: connection refused",
		},
		{
			name: "stage wraps no api key",
			err:  &core.StageError{Stage: 2, Err: core.ErrNoAPIKey},
			want: "Pipeline stage 2 failed: Add an API Key",
		},
		{
			name: "save api key wraps vault error",
			err:  &core.SaveAPIKeyError{Err: &core.VaultKeyError{Err: errors.New("secret not found")}},
			want: "Failed to save API Key: Vault master key unavailable: secret not found",
		},
		{
			name: "workbuddy expired",
			err:  core.ErrWBExpired,
			want: "WorkBuddy session expired",
		},
		{
			name: "linux no capture tool",
			err:  errNoCaptureTool,
			want: "No screenshot tool found",
		},
	}
	for _, tc := range cases {
		got := localizeCoreError(tc.err)
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s (en): got %q, want substring %q", tc.name, got, tc.want)
		}
		if hasHan(got) {
			t.Errorf("%s (en): unexpected CJK characters in English error %q", tc.name, got)
		}
	}

	tt.SetLocale("zh-Hans")
	zhStage := localizeCoreError(&core.StageError{Stage: 2, Err: errors.New("HTTP 401")})
	if zhStage != "流水线第 2 阶段全部失败：HTTP 401" {
		t.Errorf("zh-Hans stage err = %q", zhStage)
	}
}

func TestParseKWinLoadScriptID(t *testing.T) {
	cases := []struct {
		in     string
		wantID int
		wantOK bool
	}{
		{"(0,)", 0, true},
		{"(int32 4,)", 4, true},
		{"( 12, )", 12, true},
		{"(-1,)", 0, false},
		{"(int32 -1,)", 0, false},
		{"error: no such method", 0, false},
		{"", 0, false},
	}
	for _, tc := range cases {
		id, ok := parseKWinLoadScriptID(tc.in)
		if id != tc.wantID || ok != tc.wantOK {
			t.Errorf("parseKWinLoadScriptID(%q) = (%d, %v), want (%d, %v)", tc.in, id, ok, tc.wantID, tc.wantOK)
		}
	}
}

func TestParseKWinActivePayload(t *testing.T) {
	tok := "myaoi_active_12345"
	cls, desk, res, ok := parseKWinActivePayload(`   string "myaoi_active_12345:google-chrome|google-chrome|chrome"`, tok)
	if !ok || cls != "google-chrome" || desk != "google-chrome" || res != "chrome" {
		t.Fatalf("chrome payload = (%q, %q, %q, %v)", cls, desk, res, ok)
	}

	cls, desk, res, ok = parseKWinActivePayload(`   string "myaoi_active_12345:My%20App|com.example.App|my%7Capp"`, tok)
	if !ok || cls != "My App" || desk != "com.example.App" || res != "my|app" {
		t.Fatalf("encoded payload = (%q, %q, %q, %v)", cls, desk, res, ok)
	}

	cls, desk, res, ok = parseKWinActivePayload(`   string "myaoi_active_12345:"`, tok)
	if !ok || cls != "" || desk != "" || res != "" {
		t.Fatalf("empty active window = (%q, %q, %q, %v)", cls, desk, res, ok)
	}

	if _, _, _, ok := parseKWinActivePayload(`   string "other_token:foo|bar|baz"`, tok); ok {
		t.Fatalf("expected non-matching token to return ok=false")
	}
}

func TestMatchDesktopApp(t *testing.T) {
	entries := []desktopIndexEntry{
		{ID: "google-chrome", Name: "Google Chrome", Stem: "google-chrome", ExecBin: "google-chrome"},
		{ID: "konsole", Name: "Konsole", Stem: "org.kde.konsole", ExecBin: "konsole"},
		{ID: "com.example.Writer", Name: "Example Writer", Stem: "com.example.Writer", ExecBin: "writer-bin"},
	}

	if app, ok := matchDesktopApp(entries, "google-chrome", "google-chrome", "chrome"); !ok || app.ID != "google-chrome" || app.Name != "Google Chrome" {
		t.Fatalf("chrome match = (%+v, %v)", app, ok)
	}
	if app, ok := matchDesktopApp(entries, "konsole", "org.kde.konsole", "konsole"); !ok || app.ID != "konsole" || app.Name != "Konsole" {
		t.Fatalf("konsole match = (%+v, %v)", app, ok)
	}
	if app, ok := matchDesktopApp(entries, "org.kde.konsole.desktop"); !ok || app.ID != "konsole" || app.Name != "Konsole" {
		t.Fatalf("stem+.desktop match = (%+v, %v)", app, ok)
	}
	if app, ok := matchDesktopApp(entries, "writer-bin"); !ok || app.ID != "com.example.Writer" || app.Name != "Example Writer" {
		t.Fatalf("execBin match = (%+v, %v)", app, ok)
	}
	if app, ok := matchDesktopApp(entries, "unknown-app"); ok || app.ID != "" {
		t.Fatalf("expected unmatched app, got (%+v, %v)", app, ok)
	}
}
