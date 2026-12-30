package main

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// desktop is what the app reaches of the desktop around it, which each
// platform implements (desktop_darwin.go, desktop_windows.go,
// desktop_linux.go) and tests fake.
type desktop interface {
	// selectedText returns the text selected in the app the user is in,
	// without changing anything:
	//   - (nonEmpty, nil): selection read directly from OS/accessibility.
	//   - ("", nil): OS/accessibility confirmed the focused control has no
	//     selection (skip clipboard fallback).
	//   - ("", errSelectionUnavailable) or any error: selection could not be
	//     read via OS/accessibility (may fall back to Cmd/Ctrl+C).
	selectedText() (string, error)
	// pressCopy and pressPaste press Cmd/Ctrl+C and +V in that app.
	pressCopy() error
	pressPaste() error
	frontmostApp() appInfo
	// trusted reports whether the system lets the app read selections and
	// press keys (Accessibility on macOS).
	trusted() bool
	// captureRegion lets the user select an area of the screen and
	// returns it as a PNG, or errCaptureCanceled.
	captureRegion(ctx context.Context) ([]byte, error)
	// recognizeText returns the text in a PNG, or errors.ErrUnsupported
	// where the system cannot, for an AI model to read it instead.
	recognizeText(ctx context.Context, png []byte) (string, error)
	// watchMouse calls fn on the main thread as the user presses the left
	// mouse button in another app ("press") and as they end a drag or a
	// double press ("select"); touch-capable desktops may also emit
	// "touch-press" and "touch-select"; errors.ErrUnsupported where it cannot.
	watchMouse(fn func(gesture string)) (stop func(), err error)
}

var (
	errCaptureCanceled      = errors.New("capture canceled")
	errSelectionUnavailable = errors.New("selection unavailable")
	errNoCaptureTool        = errors.New("没有找到截图工具：请安装 spectacle、gnome-screenshot、flameshot、maim 或 grim + slurp")
)

// clipboardCounter is an optional interface implemented by desktops or
// clipboards that can report a monotonic clipboard change counter without
// reading or clearing clipboard payloads.
type clipboardCounter interface {
	clipboardChangeCount() (int64, bool)
}

// warmer is an optional interface implemented by desktops that benefit from
// background pre-loading of platform libraries at startup.
type warmer interface {
	warmUp()
}

// displayCapturer is an optional interface implemented by desktops that can
// snapshot one display rectangle into a lossless PNG for Myaoi's frozen-screen
// interactive region capture overlay.
type displayCapturer interface {
	captureDisplay(ctx context.Context, bounds mygo.Rectangle) ([]byte, error)
}

// displayInfoCapturer is an optional richer display capture interface that
// receives the full mygo.Display descriptor (ID / HMONITOR / scale factor).
type displayInfoCapturer interface {
	captureDisplayInfo(ctx context.Context, d mygo.Display) ([]byte, error)
}

// mouseWatchCapability is an optional interface reporting whether the current
// desktop session supports global mouse selection watching (划词悬浮).
type mouseWatchCapability interface {
	supportsMouseWatch() bool
}

// systemOCRCapability is an optional interface reporting whether the current
// desktop has a usable local/system OCR engine.
type systemOCRCapability interface {
	supportsSystemOCR() bool
}

// barcodeDetector is an optional interface implemented by desktops that have a
// native OS 2D barcode detector (such as macOS Vision VNDetectBarcodesRequest).
type barcodeDetector interface {
	detectBarcodes(ctx context.Context, png []byte) ([]core.Barcode, error)
}

// richOCRRecognizer is an optional interface implemented by desktops that can
// run text OCR and 2D barcode detection together and strip OCR noise inside
// barcode bounding boxes.
type richOCRRecognizer interface {
	recognizeRich(ctx context.Context, png []byte) (string, []core.Barcode, error)
}

func detectDesktopBarcodes(ctx context.Context, d desktop, png []byte) ([]core.Barcode, error) {
	if len(png) == 0 {
		return nil, nil
	}
	if bd, ok := d.(barcodeDetector); ok {
		return bd.detectBarcodes(ctx, png)
	}
	return decodeBarcodesPureGo(png)
}

func recognizeDesktopRich(ctx context.Context, d desktop, png []byte) (string, []core.Barcode, error) {
	if len(png) == 0 {
		return "", nil, errors.ErrUnsupported
	}
	if rr, ok := d.(richOCRRecognizer); ok {
		return rr.recognizeRich(ctx, png)
	}
	codes, _ := detectDesktopBarcodes(ctx, d, png)
	text, err := d.recognizeText(ctx, png)
	return text, codes, err
}

func desktopSupportsMouseWatch(d desktop) bool {
	if c, ok := d.(mouseWatchCapability); ok {
		return c.supportsMouseWatch()
	}
	return false
}

func desktopSupportsSystemOCR(d desktop) bool {
	if c, ok := d.(systemOCRCapability); ok {
		return c.supportsSystemOCR()
	}
	return false
}

// screenCaptureAccessChecker is an optional interface implemented by desktops
// that can preflight OS screen-recording permission before attempting silent
// full-display capture (falling back to the interactive picker when denied).
type screenCaptureAccessChecker interface {
	hasScreenCaptureAccess() bool
}

// richSelectionReader is an optional richer selection interface that also
// reports whether the Accessibility result came from a web/document element
// (such as AXWebArea, AXGroup, AXStaticText, or a DOM AXTextArea) whose
// AXSelectedText is known to strip paragraph breaks and should be upgraded via
// Cmd+C when clipboard fallback is allowed.
type richSelectionReader interface {
	selectedTextDetail() (text string, preferClipboard bool, err error)
}

// selectionAnchorReader is an optional interface implemented by desktops
// that can locate the focused Accessibility text selection on screen (for
// example on touchscreens where the mouse cursor does not follow fingers).
type selectionAnchorReader interface {
	selectionAnchorPoint() (mygo.Point, bool)
}

// externalTouchWatcher is an optional interface implemented by desktops
// where direct touches in another app do not automatically deliver window
// blur events to floating non-activating panels.
type externalTouchWatcher interface {
	watchExternalTouch(onExternalTouch func()) (stop func(), err error)
}

// touchPanMode describes how a direct-touch 1-finger pan gesture inside a
// native MyGo window should be handled on touchscreens (e.g. macOS 26+).
type touchPanMode uint8

const (
	touchPanScroll touchPanMode = iota
	touchPanPassthrough
	touchPanDragWindow
)

// touchWindowPolicy customizes direct-touch 1-finger pan handling for a
// specific window (such as the floating panel or onboarding guide).
type touchWindowPolicy struct {
	classify    func(x, y, dx, dy float64) touchPanMode
	onDragStart func()
}

// normalizeLineBreaks converts platform and Unicode line/paragraph separators
// (\r\n, bare \r, U+2028, U+2029) into standard '\n' so MyGo text layout,
// LLM prompts, and pipelines preserve every line and paragraph break.
func normalizeLineBreaks(s string) string {
	if !strings.ContainsAny(s, "\r\u2028\u2029") {
		return s
	}
	return strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n").Replace(s)
}

// desktopApp describes a locally running or installed desktop application
// surfaced in the interactive blocklist picker.
type desktopApp struct {
	ID      string // canonical bundle ID on macOS (e.g. "com.apple.Terminal")
	Name    string // localized display name (e.g. "终端")
	Path    string // .app bundle path
	Running bool
}

// appEnumerator is an optional interface implemented by desktops that can
// enumerate running/installed applications and extract their icons.
type appEnumerator interface {
	listApps() []desktopApp
	inspectAppBundle(path string) (desktopApp, bool)
	appIconPNG(path string) []byte
}

func listDesktopApps(d desktop) []desktopApp {
	if e, ok := d.(appEnumerator); ok {
		return e.listApps()
	}
	return nil
}

func inspectDesktopApp(d desktop, path string) (desktopApp, bool) {
	if e, ok := d.(appEnumerator); ok {
		return e.inspectAppBundle(path)
	}
	return desktopApp{}, false
}

func desktopAppIconPNG(d desktop, path string) []byte {
	if e, ok := d.(appEnumerator); ok {
		return e.appIconPNG(path)
	}
	return nil
}

func clipboardCount(d desktop, cb clipboard) (int64, bool) {
	if c, ok := d.(clipboardCounter); ok {
		if n, ok := c.clipboardChangeCount(); ok {
			return n, true
		}
	}
	if c, ok := cb.(clipboardCounter); ok {
		if n, ok := c.clipboardChangeCount(); ok {
			return n, true
		}
	}
	return 0, false
}

// clipboard is the system clipboard (systemClipboard).
type clipboard interface {
	Read(formats ...transfer.Format) (transfer.Data, error)
	Write(data transfer.Data) error
	ReadText() string
}

// systemClipboard is mygo.Clipboard as a clipboard.
type systemClipboard struct{}

func (systemClipboard) Read(formats ...transfer.Format) (transfer.Data, error) {
	return mygo.Clipboard.Read(formats...)
}
func (systemClipboard) Write(data transfer.Data) error { return mygo.Clipboard.Write(data) }
func (systemClipboard) ReadText() string               { return mygo.Clipboard.ReadText() }

// snapshotClipboard saves the current clipboard contents when readable,
// falling back to plain text if another representation cannot be read.
func snapshotClipboard(cb clipboard) (transfer.Data, bool) {
	if saved, err := cb.Read(); err == nil {
		return saved, true
	}
	if saved, err := cb.Read(transfer.Text); err == nil {
		return saved, true
	}
	return transfer.Data{}, false
}

// copySelection presses Cmd/Ctrl+C in the app the user is in and returns
// what it copies, then puts back what the clipboard held.
func copySelection(ctx context.Context, d desktop, cb clipboard) (string, error) {
	saved, hasSaved := snapshotClipboard(cb)
	if before, ok := clipboardCount(d, cb); ok {
		if err := d.pressCopy(); err != nil {
			return "", err
		}
		for range 60 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(5 * time.Millisecond):
			}
			if cur, ok := clipboardCount(d, cb); ok && cur != before {
				t := cb.ReadText()
				if hasSaved {
					_ = cb.Write(saved)
				}
				return t, nil
			}
		}
		return "", nil
	}
	if hasSaved || cb.ReadText() != "" {
		if err := cb.Write(transfer.Data{}); err != nil {
			return "", err
		}
	}
	if hasSaved {
		defer cb.Write(saved)
	}
	if err := d.pressCopy(); err != nil {
		return "", err
	}
	for range 60 {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
		if t := cb.ReadText(); t != "" {
			return t, nil
		}
	}
	return "", nil
}

// selectionClipboardMatchesAX reports whether clipText (obtained from a
// synthetic Cmd/Ctrl+C upgrade intended to preserve paragraph breaks) refers
// to the same selection as axText rather than stale or unrelated content (for
// example if Cmd+C hit Myaoi's own panel or an unfocused pane).
func selectionClipboardMatchesAX(axText, clipText string) bool {
	if strings.TrimSpace(clipText) == "" {
		return false
	}
	stripSpace := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, s)
	}
	nsAX := stripSpace(axText)
	nsClip := stripSpace(clipText)
	if nsClip == "" {
		return false
	}
	if nsAX == "" {
		return true
	}
	if nsClip == nsAX || strings.Contains(nsClip, nsAX) || strings.Contains(nsAX, nsClip) {
		return true
	}
	alnum := func(s string) []rune {
		out := make([]rune, 0, len(s))
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				out = append(out, unicode.ToLower(r))
			}
		}
		return out
	}
	rAX, rClip := alnum(axText), alnum(clipText)
	if len(rAX) == 0 || len(rClip) == 0 {
		return false
	}
	sAX, sClip := string(rAX), string(rClip)
	if sClip == sAX || strings.Contains(sClip, sAX) || strings.Contains(sAX, sClip) {
		return true
	}
	if min(len(rAX), len(rClip)) < 4 {
		return false
	}
	gramsAX := make(map[string]struct{}, len(rAX)-3)
	for i := 0; i <= len(rAX)-4; i++ {
		gramsAX[string(rAX[i:i+4])] = struct{}{}
	}
	gramsClip := make(map[string]struct{}, len(rClip)-3)
	matches := 0
	for i := 0; i <= len(rClip)-4; i++ {
		g := string(rClip[i : i+4])
		if _, seen := gramsClip[g]; seen {
			continue
		}
		gramsClip[g] = struct{}{}
		if _, ok := gramsAX[g]; ok {
			matches++
		}
	}
	denom := min(len(gramsAX), len(gramsClip))
	return denom > 0 && float64(matches)/float64(denom) >= 0.5
}

// readSelection returns the text selected in the app the user is in, by
// asking the system and, if allowed and AX could not determine the selection
// (or came from a rich web/document element whose AXSelectedText drops
// paragraph breaks), by copying it.
func readSelection(ctx context.Context, d desktop, cb clipboard, useClipboard bool) string {
	if r, ok := d.(richSelectionReader); ok {
		axText, preferClipboard, err := r.selectedTextDetail()
		if err == nil {
			if strings.TrimSpace(axText) == "" {
				return ""
			}
			if preferClipboard && useClipboard && d.trusted() {
				if clipText, cerr := copySelection(ctx, d, cb); cerr == nil &&
					strings.TrimSpace(clipText) != "" &&
					selectionClipboardMatchesAX(axText, clipText) {
					return normalizeLineBreaks(clipText)
				}
			}
			return normalizeLineBreaks(axText)
		}
	} else if t, err := d.selectedText(); err == nil {
		return normalizeLineBreaks(t)
	}
	if !useClipboard || !d.trusted() {
		return ""
	}
	t, _ := copySelection(ctx, d, cb)
	return normalizeLineBreaks(t)
}

// pasteText replaces the selection of the app the user is in with text,
// through the clipboard, which it then puts back.
func pasteText(d desktop, cb clipboard, text string) error {
	saved, hasSaved := snapshotClipboard(cb)
	if err := cb.Write(transfer.TextData(text)); err != nil {
		return err
	}
	time.Sleep(40 * time.Millisecond)
	if err := d.pressPaste(); err != nil {
		if hasSaved {
			cb.Write(saved)
		}
		return err
	}
	// The app reads the clipboard as it handles the key.
	time.Sleep(400 * time.Millisecond)
	if !hasSaved {
		return nil
	}
	return cb.Write(saved)
}

// notchGeometry describes a display's top hardware camera notch (when present)
// and menu-bar thickness in logical display DIPs.
type notchGeometry struct {
	HasNotch      bool
	NotchX        int
	NotchWidth    int
	NotchHeight   int
	MenuBarHeight int
}

// topWindowInfo is a platform-neutral snapshot of an on-screen window used to
// detect whether a third-party Dynamic Island / notch utility occupies the top
// notch area.
type topWindowInfo struct {
	PID       int32
	BundleID  string
	OwnerName string
	Layer     int64
	Alpha     float64
	X, Y      int
	Width     int
	Height    int
}

// notchConflict reports whether another app's floating notch window occupies
// the display's hardware notch hot-zone and where its bottom edge sits.
type notchConflict struct {
	Occupied bool
	BottomY  int
	Owner    string
}

var knownNotchAppTokens = []string{
	"alcove",
	"boringnotch",
	"boring.notch",
	"theboringnotch",
	"boring notch",
	"notchnook",
	"dynamiclake",
	"mediamate",
	"atoll",
	"peninsula",
	"dropnotch",
	"notchdrop",
	"klack",
	"dynamicnotch",
	"topnotch",
	"notchbar",
	"notchbox",
}

func isKnownNotchApp(bundleID, ownerName string) bool {
	b := strings.ToLower(strings.TrimSpace(bundleID))
	n := strings.ToLower(strings.TrimSpace(ownerName))
	for _, tok := range knownNotchAppTokens {
		if (b != "" && strings.Contains(b, tok)) || (n != "" && strings.Contains(n, tok)) {
			return true
		}
	}
	return false
}

var systemMenuBarOwners = []string{
	"window server",
	"windowserver",
	"dock",
	"systemuiserver",
	"control center",
	"controlcenter",
	"windowmanager",
	"spotlight",
	"wallpaper",
	"loginwindow",
	"finder",
	"notification center",
	"notificationcenter",
	"universalaccessauthwarn",
}

func isSystemMenuBarOwner(bundleID, ownerName string) bool {
	b := strings.ToLower(strings.TrimSpace(bundleID))
	if strings.HasPrefix(b, "com.apple.") {
		return true
	}
	n := strings.ToLower(strings.TrimSpace(ownerName))
	for _, sys := range systemMenuBarOwners {
		if n == sys {
			return true
		}
	}
	return false
}

// computeNotchConflict checks whether any third-party floating/menu-bar window
// overlaps the physical notch hot-zone on display. Pure and unit-testable.
func computeNotchConflict(display mygo.Display, geom notchGeometry, myPID int32, windows []topWindowInfo) notchConflict {
	if !geom.HasNotch || display.Bounds.Width <= 0 || display.Bounds.Height <= 0 {
		return notchConflict{}
	}
	dispLeft := display.Bounds.X
	dispRight := display.Bounds.X + display.Bounds.Width
	dispTop := display.Bounds.Y
	notchH := max(geom.NotchHeight, 34)
	zoneLeft := geom.NotchX - 40
	zoneRight := geom.NotchX + geom.NotchWidth + 40
	maxWidth := min(int(float64(display.Bounds.Width)*0.65), 760)
	const maxHeight = 420

	var out notchConflict
	for _, w := range windows {
		if myPID != 0 && w.PID == myPID {
			continue
		}
		if ownApp(appInfo{ID: w.BundleID, Name: w.OwnerName}) {
			continue
		}
		if w.Alpha <= 0.01 || w.Width < 40 || w.Height < 16 {
			continue
		}
		if isSystemMenuBarOwner(w.BundleID, w.OwnerName) {
			continue
		}
		known := isKnownNotchApp(w.BundleID, w.OwnerName)
		if known {
			if w.Layer < 3 || w.Layer > 1005 {
				continue
			}
		} else {
			if w.Layer < 24 || w.Layer > 1005 {
				continue
			}
		}
		if w.Width > maxWidth || w.Height > maxHeight {
			continue
		}
		wRight := w.X + w.Width
		if wRight <= dispLeft || w.X >= dispRight {
			continue
		}
		if wRight <= zoneLeft || w.X >= zoneRight {
			continue
		}
		if w.Y < dispTop-6 || w.Y > dispTop+notchH+12 {
			continue
		}
		bottom := min(w.Y+w.Height, dispTop+maxHeight)
		if !out.Occupied || bottom > out.BottomY {
			out.Occupied = true
			out.BottomY = bottom
			out.Owner = w.OwnerName
			if out.Owner == "" {
				out.Owner = w.BundleID
			}
		}
	}
	return out
}
