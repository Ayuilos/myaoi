//go:build linux && !android

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
)

type linuxDesktop struct{ wayland bool }

func newDesktop() desktop {
	wayland := os.Getenv("WAYLAND_DISPLAY") != "" || strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland")
	if backend := os.Getenv("GDK_BACKEND"); backend == "x11" {
		wayland = false
	}
	return linuxDesktop{wayland: wayland}
}

// run runs the first of cmds whose program is installed, and returns its
// output.
func run(ctx context.Context, cmds ...[]string) ([]byte, error) {
	for _, c := range cmds {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		var out bytes.Buffer
		cmd := exec.CommandContext(ctx, c[0], c[1:]...)
		cmd.Stdout = &out
		err := cmd.Run()
		return out.Bytes(), err
	}
	return nil, errors.ErrUnsupported
}

// runFirstSuccess tries each installed command in order and returns the first
// one that exits 0.
func runFirstSuccess(ctx context.Context, cmds ...[]string) ([]byte, error) {
	var lastErr error
	ranAny := false
	for _, c := range cmds {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		ranAny = true
		var out bytes.Buffer
		cmd := exec.CommandContext(ctx, c[0], c[1:]...)
		cmd.Stdout = &out
		if err := cmd.Run(); err == nil {
			return out.Bytes(), nil
		} else {
			lastErr = err
		}
	}
	if !ranAny {
		return nil, errors.ErrUnsupported
	}
	return nil, lastErr
}

func (linuxDesktop) trusted() bool { return true }

// selectedText reads the primary selection, which the system keeps as the
// text the user selects.
func (d linuxDesktop) selectedText() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	var out []byte
	var err error
	if d.wayland {
		out, err = runFirstSuccess(ctx, []string{"wl-paste", "--primary", "--no-newline"})
	} else {
		out, err = runFirstSuccess(ctx, []string{"xclip", "-o", "-selection", "primary"}, []string{"xsel", "-o", "-p"})
	}
	if err != nil {
		return "", err
	}
	text := string(out)
	if strings.TrimSpace(text) == "" {
		return "", errSelectionUnavailable
	}
	return text, nil
}

func (d linuxDesktop) press(key string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if d.wayland {
		code := map[string]string{"c": "46", "v": "47"}[key]
		_, err := runFirstSuccess(ctx,
			[]string{"wtype", "-M", "ctrl", key, "-m", "ctrl"},
			[]string{"ydotool", "key", "29:1", code + ":1", code + ":0", "29:0"},
		)
		if err == nil {
			return nil
		}
		if _, lookErr := exec.LookPath("dotool"); lookErr == nil {
			cmd := exec.CommandContext(ctx, "dotool")
			cmd.Stdin = strings.NewReader("key ctrl+" + key + "\n")
			if derr := cmd.Run(); derr == nil {
				return nil
			}
		}
		return err
	}
	_, err := runFirstSuccess(ctx, []string{"xdotool", "key", "--clearmodifiers", "ctrl+" + key})
	return err
}

func (d linuxDesktop) pressCopy() error  { return d.press("c") }
func (d linuxDesktop) pressPaste() error { return d.press("v") }

func (d linuxDesktop) frontmostApp() appInfo {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if d.wayland {
		if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" {
			if out, err := run(ctx, []string{"hyprctl", "activewindow", "-j"}); err == nil {
				var win struct {
					Class        string `json:"class"`
					InitialClass string `json:"initialClass"`
					Title        string `json:"title"`
				}
				if json.Unmarshal(out, &win) == nil {
					if app := resolveLinuxAppInfo(win.Class, win.InitialClass); app.ID != "" {
						return app
					}
				}
			}
		}
		if os.Getenv("SWAYSOCK") != "" {
			if out, err := run(ctx, []string{"swaymsg", "-t", "get_tree"}); err == nil {
				if id := parseSwayFocusedApp(out); id != "" {
					return resolveLinuxAppInfo(id)
				}
			}
		}
		if os.Getenv("NIRI_SOCKET") != "" {
			if out, err := run(ctx, []string{"niri", "msg", "-j", "focused-window"}); err == nil {
				var win struct {
					AppID string `json:"app_id"`
					Title string `json:"title"`
				}
				if json.Unmarshal(out, &win) == nil && strings.TrimSpace(win.AppID) != "" {
					return resolveLinuxAppInfo(win.AppID)
				}
			}
		}
		if isKDEDesktop() || hasKWinScreenShot2(ctx) {
			if cands, ok := kwinActiveWindow(ctx); ok {
				return resolveLinuxAppInfo(cands...)
			}
		}
		if out, err := run(ctx, []string{"kdotool", "getactivewindow", "getwindowclassname"}); err == nil {
			if id := strings.TrimSpace(string(out)); id != "" {
				return resolveLinuxAppInfo(id)
			}
		}
		return appInfo{}
	}
	if out, err := run(ctx, []string{"xdotool", "getactivewindow", "getwindowclassname"}); err == nil {
		if name := strings.TrimSpace(string(out)); name != "" {
			return resolveLinuxAppInfo(name)
		}
	}
	if out, err := run(ctx, []string{"xprop", "-root", "_NET_ACTIVE_WINDOW"}); err == nil {
		fields := strings.Fields(string(out))
		if len(fields) > 0 {
			wid := fields[len(fields)-1]
			if strings.HasPrefix(wid, "0x") && wid != "0x0" {
				if clsOut, err := run(ctx, []string{"xprop", "-id", wid, "WM_CLASS"}); err == nil {
					if cls := parseXPropWMClass(string(clsOut)); cls != "" {
						return resolveLinuxAppInfo(cls)
					}
				}
			}
		}
	}
	return appInfo{}
}

var (
	desktopIdxMu   sync.Mutex
	desktopIdxAt   time.Time
	desktopIdxList []desktopIndexEntry
)

func loadDesktopIndex() []desktopIndexEntry {
	desktopIdxMu.Lock()
	defer desktopIdxMu.Unlock()
	if len(desktopIdxList) > 0 && time.Since(desktopIdxAt) < 30*time.Second {
		return desktopIdxList
	}
	var list []desktopIndexEntry
	seen := make(map[string]bool)
	for _, dir := range xdgAppDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".desktop") {
				continue
			}
			full := filepath.Join(dir, ent.Name())
			raw, err := os.ReadFile(full)
			if err != nil {
				continue
			}
			item, _, execBin, ok := parseDesktopEntry(string(raw), full)
			if !ok {
				continue
			}
			stem := strings.TrimSuffix(ent.Name(), ".desktop")
			key := strings.ToLower(item.ID + "\x00" + stem)
			if seen[key] {
				continue
			}
			seen[key] = true
			list = append(list, desktopIndexEntry{
				ID:      item.ID,
				Name:    item.Name,
				Stem:    stem,
				ExecBin: execBin,
			})
		}
	}
	desktopIdxList = list
	desktopIdxAt = time.Now()
	return desktopIdxList
}

func resolveLinuxAppInfo(candidates ...string) appInfo {
	if app, ok := matchDesktopApp(loadDesktopIndex(), candidates...); ok {
		return app
	}
	for _, c := range candidates {
		id := strings.TrimSuffix(strings.TrimSpace(c), ".desktop")
		if id != "" {
			return appInfo{ID: id, Name: id}
		}
	}
	return appInfo{}
}

// kwinActiveWindow queries KDE KWin's active window over session D-Bus using
// KWin Scripting + callDBus back to a short-lived dbus-monitor listener.
// Works on both KDE Plasma 6 (workspace.activeWindow) and Plasma 5
// (workspace.activeClient) without requiring third-party tools like kdotool.
func kwinActiveWindow(ctx context.Context) ([]string, bool) {
	if _, err := exec.LookPath("gdbus"); err != nil {
		return nil, false
	}
	if _, err := exec.LookPath("dbus-monitor"); err != nil {
		return nil, false
	}

	const iface = "me.ayuilos.myaoi.KWinProbe"
	tok := fmt.Sprintf("myaoi_active_%d", time.Now().UnixNano())

	monCtx, monCancel := context.WithCancel(ctx)
	defer monCancel()

	filter := "type='method_call',interface='" + iface + "'"
	var monCmd *exec.Cmd
	if stdbuf, err := exec.LookPath("stdbuf"); err == nil {
		monCmd = exec.CommandContext(monCtx, stdbuf, "-oL", "dbus-monitor", "--session", filter)
	} else {
		monCmd = exec.CommandContext(monCtx, "dbus-monitor", "--session", filter)
	}
	monOut, err := monCmd.StdoutPipe()
	if err != nil {
		return nil, false
	}
	if err := monCmd.Start(); err != nil {
		return nil, false
	}
	defer func() {
		monCancel()
		_ = monCmd.Wait()
	}()

	lineCh := make(chan string, 64)
	go func() {
		defer close(lineCh)
		sc := bufio.NewScanner(monOut)
		for sc.Scan() {
			select {
			case lineCh <- sc.Text():
			case <-monCtx.Done():
				return
			}
		}
	}()

	// Wait for dbus-monitor to acquire its unique bus name and enter monitor mode.
	dest := ""
	expectDest := false
	var readyTimer *time.Timer
	var readyCh <-chan time.Time
	defer func() {
		if readyTimer != nil {
			readyTimer.Stop()
		}
	}()
WaitMonitor:
	for {
		select {
		case <-ctx.Done():
			return nil, false
		case <-readyCh:
			break WaitMonitor
		case line, ok := <-lineCh:
			if !ok {
				return nil, false
			}
			if expectDest {
				expectDest = false
				if i := strings.IndexByte(line, '"'); i >= 0 {
					if j := strings.IndexByte(line[i+1:], '"'); j > 0 {
						dest = line[i+1 : i+1+j]
						readyTimer = time.NewTimer(35 * time.Millisecond)
						readyCh = readyTimer.C
					}
				}
				continue
			}
			if dest == "" && strings.Contains(line, "member=NameAcquired") {
				expectDest = true
				continue
			}
			if dest != "" && strings.Contains(line, "member=NameLost") {
				break WaitMonitor
			}
		}
	}
	if dest == "" {
		return nil, false
	}

	js := fmt.Sprintf(`var w = (typeof workspace.activeWindow !== "undefined" ? workspace.activeWindow : workspace.activeClient);
var payload = w ? [w.resourceClass || "", w.desktopFileName || "", w.resourceName || ""].map(function(s){ return encodeURIComponent(String(s)); }).join("|") : "";
callDBus(%q, "/probe", %q, "Active", %q + payload);
`, dest, iface, tok+":")

	f, err := os.CreateTemp("", "myaoi-kwin-*.js")
	if err != nil {
		return nil, false
	}
	scriptPath := f.Name()
	loadAttempted := false
	defer func() {
		if !loadAttempted {
			_ = os.Remove(scriptPath)
			return
		}
		// Unload and remove the temporary KWin script asynchronously so hotkey
		// summon never blocks waiting for KWin teardown, and always unload even
		// if loadScript timed out or ID parsing failed.
		go func(path, plugin string) {
			uCtx, uCancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			defer uCancel()
			_ = exec.CommandContext(uCtx, "gdbus", "call", "--session",
				"--dest", "org.kde.KWin",
				"--object-path", "/Scripting",
				"--method", "org.kde.kwin.Scripting.unloadScript",
				plugin,
			).Run()
			_ = os.Remove(path)
		}(scriptPath, tok)
	}()
	if _, err := f.WriteString(js); err != nil {
		f.Close()
		return nil, false
	}
	if err := f.Close(); err != nil {
		return nil, false
	}

	loadAttempted = true
	loadOut, err := exec.CommandContext(ctx, "gdbus", "call", "--session",
		"--dest", "org.kde.KWin",
		"--object-path", "/Scripting",
		"--method", "org.kde.kwin.Scripting.loadScript",
		scriptPath, tok,
	).Output()
	if err != nil {
		return nil, false
	}
	sid, ok := parseKWinLoadScriptID(string(loadOut))
	if !ok {
		return nil, false
	}

	// Plasma 6 runs scripts at /Scripting/Script<id>; Plasma 5 uses /<id>.
	runErr := exec.CommandContext(ctx, "gdbus", "call", "--session",
		"--dest", "org.kde.KWin",
		"--object-path", fmt.Sprintf("/Scripting/Script%d", sid),
		"--method", "org.kde.kwin.Script.run",
	).Run()
	if runErr != nil {
		runErr = exec.CommandContext(ctx, "gdbus", "call", "--session",
			"--dest", "org.kde.KWin",
			"--object-path", fmt.Sprintf("/%d", sid),
			"--method", "org.kde.kwin.Script.run",
		).Run()
	}
	if runErr != nil {
		return nil, false
	}

	for {
		select {
		case <-ctx.Done():
			return nil, false
		case line, ok := <-lineCh:
			if !ok {
				return nil, false
			}
			if cls, desk, res, matched := parseKWinActivePayload(line, tok); matched {
				return []string{cls, desk, res}, true
			}
		}
	}
}

func parseSwayFocusedApp(treeJSON []byte) string {
	type swayNode struct {
		Focused          bool       `json:"focused"`
		AppID            string     `json:"app_id"`
		WindowProperties struct {
			Class string `json:"class"`
		} `json:"window_properties"`
		Nodes         []swayNode `json:"nodes"`
		FloatingNodes []swayNode `json:"floating_nodes"`
	}
	var root swayNode
	if json.Unmarshal(treeJSON, &root) != nil {
		return ""
	}
	var walk func(n *swayNode) string
	walk = func(n *swayNode) string {
		if n.Focused {
			if s := strings.TrimSpace(n.AppID); s != "" {
				return s
			}
			return strings.TrimSpace(n.WindowProperties.Class)
		}
		for i := range n.Nodes {
			if s := walk(&n.Nodes[i]); s != "" {
				return s
			}
		}
		for i := range n.FloatingNodes {
			if s := walk(&n.FloatingNodes[i]); s != "" {
				return s
			}
		}
		return ""
	}
	return walk(&root)
}

func parseXPropWMClass(out string) string {
	// Format: WM_CLASS(STRING) = "instance", "Class"
	_, rhs, ok := strings.Cut(out, "=")
	if !ok {
		return ""
	}
	parts := strings.Split(rhs, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		s := strings.Trim(strings.TrimSpace(parts[i]), `"`)
		if s != "" {
			return s
		}
	}
	return ""
}

// captureDisplayInfo captures one display rectangle into a lossless PNG for
// Myaoi's frozen-screen interactive region capture overlay.
func (d linuxDesktop) captureDisplayInfo(ctx context.Context, disp mygo.Display) ([]byte, error) {
	return d.captureDisplay(ctx, disp.Bounds)
}

func (d linuxDesktop) captureDisplay(ctx context.Context, bounds mygo.Rectangle) ([]byte, error) {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return nil, errors.New("invalid display bounds")
	}
	var lastErr error
	if d.wayland {
		// 1. KDE KWin Wayland native D-Bus ScreenShot2 (instant, zero flicker, no popup).
		if isKDEDesktop() || hasKWinScreenShot2(ctx) {
			if data, err := captureKWinArea(ctx, bounds); err == nil && isPNG(data) {
				return data, nil
			} else if err != nil {
				lastErr = err
			}
		}
		// 2. wlroots compositors (Hyprland, Sway, River, Niri): grim -g.
		if _, err := exec.LookPath("grim"); err == nil {
			geom := fmt.Sprintf("%d,%d %dx%d", bounds.X, bounds.Y, bounds.Width, bounds.Height)
			var out bytes.Buffer
			cmd := exec.CommandContext(ctx, "grim", "-g", geom, "-")
			cmd.Stdout = &out
			if err := cmd.Run(); err == nil && isPNG(out.Bytes()) {
				return out.Bytes(), nil
			} else if err != nil {
				lastErr = err
			}
		}
		// GNOME Wayland restricts org.gnome.Shell.Screenshot to whitelisted
		// callers; return ErrUnsupported so captureOverlay falls back cleanly
		// to the fullscreen top HUD + interactive xdg-desktop-portal picker.
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.ErrUnsupported
	}

	// X11 backends: maim, ImageMagick import, scrot.
	geom := fmt.Sprintf("%dx%d+%d+%d", bounds.Width, bounds.Height, bounds.X, bounds.Y)
	if out, err := runFirstSuccess(ctx,
		[]string{"maim", "-g", geom, "-u"},
		[]string{"import", "-window", "root", "-crop", geom, "+repage", "png:-"},
	); err == nil && isPNG(out) {
		return out, nil
	} else if err != nil {
		lastErr = err
	}
	if _, err := exec.LookPath("scrot"); err == nil {
		dir, derr := os.MkdirTemp("", "myaoi-freeze")
		if derr == nil {
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, "screen.png")
			area := fmt.Sprintf("%d,%d,%d,%d", bounds.X, bounds.Y, bounds.Width, bounds.Height)
			if err := exec.CommandContext(ctx, "scrot", "-a", area, "-o", path).Run(); err == nil {
				if data, rerr := os.ReadFile(path); rerr == nil && isPNG(data) {
					return data, nil
				}
			}
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.ErrUnsupported
}

func isPNG(b []byte) bool {
	return len(b) > 8 && bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n"))
}

func isKDEDesktop() bool {
	return strings.Contains(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), "KDE") ||
		strings.Contains(strings.ToUpper(os.Getenv("DESKTOP_SESSION")), "PLASMA")
}

var (
	kwinProbeOnce sync.Once
	kwinAvailable bool
)

func hasKWinScreenShot2(ctx context.Context) bool {
	kwinProbeOnce.Do(func() {
		if _, err := exec.LookPath("gdbus"); err != nil {
			return
		}
		cctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
		defer cancel()
		cmd := exec.CommandContext(cctx, "gdbus", "introspect", "--session",
			"--dest", "org.kde.KWin",
			"--object-path", "/org/kde/KWin/ScreenShot2",
			"--only-properties",
		)
		kwinAvailable = cmd.Run() == nil
	})
	return kwinAvailable
}

// captureKWinArea calls org.kde.KWin.ScreenShot2.CaptureArea over session
// D-Bus using gdbus and an inherited OS pipe (fd 3), draining the pipe
// concurrently so large 1440p/4K raw frames never block on the pipe buffer.
func captureKWinArea(ctx context.Context, bounds mygo.Rectangle) ([]byte, error) {
	if _, err := exec.LookPath("gdbus"); err != nil {
		return nil, err
	}
	rPipe, wPipe, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer rPipe.Close()

	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "gdbus", "call", "--session",
		"--dest", "org.kde.KWin",
		"--object-path", "/org/kde/KWin/ScreenShot2",
		"--method", "org.kde.KWin.ScreenShot2.CaptureArea",
		strconv.Itoa(bounds.X),
		strconv.Itoa(bounds.Y),
		strconv.Itoa(bounds.Width),
		strconv.Itoa(bounds.Height),
		"{'native-resolution': <true>}",
		"3",
	)
	cmd.ExtraFiles = []*os.File{wPipe}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		wPipe.Close()
		return nil, err
	}
	// Close parent's write end immediately so EOF propagates once KWin closes its dup.
	wPipe.Close()

	type readRes struct {
		data []byte
		err  error
	}
	readCh := make(chan readRes, 1)
	go func() {
		data, rerr := io.ReadAll(rPipe)
		readCh <- readRes{data: data, err: rerr}
	}()

	waitErr := cmd.Wait()
	var res readRes
	select {
	case res = <-readCh:
	case <-cctx.Done():
		_ = rPipe.Close()
		return nil, cctx.Err()
	}
	if waitErr != nil {
		return nil, fmt.Errorf("kwin CaptureArea: %w (%s)", waitErr, strings.TrimSpace(stderr.String()))
	}
	if res.err != nil {
		return nil, res.err
	}
	meta, err := parseKWinShotMeta(stdout.String())
	if err != nil {
		return nil, err
	}
	return decodeKWinRawPixels(res.data, meta)
}

// captureRegion runs the first working interactive screenshot tool as fallback
// when frozen-screen overlay capture is unavailable.
func (d linuxDesktop) captureRegion(ctx context.Context) ([]byte, error) {
	dir, err := os.MkdirTemp("", "myaoi-capture")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "capture.png")
	if d.wayland {
		if _, err := exec.LookPath("slurp"); err == nil {
			if _, gerr := exec.LookPath("grim"); gerr == nil {
				area, err := run(ctx, []string{"slurp"})
				if err != nil || len(bytes.TrimSpace(area)) == 0 {
					return nil, errCaptureCanceled
				}
				if out, gerr := run(ctx, []string{"grim", "-g", strings.TrimSpace(string(area)), "-"}); gerr == nil && isPNG(out) {
					return out, nil
				}
				// grim failed (e.g. KWin/GNOME lacks wlr-screencopy): fall through.
			}
		}
	}
	candidates := [][]string{
		{"spectacle", "-r", "-b", "-n", "-o", path},
		{"gnome-screenshot", "-a", "-f", path},
		{"flameshot", "gui", "-r"},
		{"maim", "-s", path},
		{"scrot", "-s", "-o", path},
	}
	ranAny := false
	for _, c := range candidates {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		ranAny = true
		_ = os.Remove(path)
		var out bytes.Buffer
		cmd := exec.CommandContext(ctx, c[0], c[1:]...)
		cmd.Stdout = &out
		runErr := cmd.Run()
		if isPNG(out.Bytes()) {
			return out.Bytes(), nil
		}
		if data, rerr := os.ReadFile(path); rerr == nil && isPNG(data) {
			return data, nil
		}
		if ctx.Err() != nil {
			return nil, errCaptureCanceled
		}
		if runErr == nil {
			// Tool exited cleanly with no image: user canceled selection.
			return nil, errCaptureCanceled
		}
		// Non-zero exit with no image: tool failed (e.g. wrong compositor), try next candidate.
	}
	if data, err := capturePortalInteractive(ctx); err == nil && isPNG(data) {
		return data, nil
	} else if errors.Is(err, errCaptureCanceled) {
		return nil, errCaptureCanceled
	}
	if !ranAny {
		return nil, errNoCaptureTool
	}
	return nil, errCaptureCanceled
}

var rePortalURI = regexp.MustCompile(`'uri':\s*<'([^']+)'>`)

// capturePortalInteractive invokes org.freedesktop.portal.Screenshot.Screenshot
// with interactive=true via gdbus as a universal Wayland fallback.
func capturePortalInteractive(ctx context.Context) ([]byte, error) {
	if _, err := exec.LookPath("gdbus"); err != nil {
		return nil, err
	}
	token := fmt.Sprintf("myaoi_%d", time.Now().UnixNano())
	monCtx, monCancel := context.WithTimeout(ctx, 2*time.Minute)
	defer monCancel()
	var monCmd *exec.Cmd
	if stdbuf, serr := exec.LookPath("stdbuf"); serr == nil {
		monCmd = exec.CommandContext(monCtx, stdbuf, "-oL", "gdbus", "monitor", "--session",
			"--dest", "org.freedesktop.portal.Desktop",
		)
	} else {
		monCmd = exec.CommandContext(monCtx, "gdbus", "monitor", "--session",
			"--dest", "org.freedesktop.portal.Desktop",
		)
	}
	monOut, err := monCmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := monCmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		monCancel()
		_ = monCmd.Wait()
	}()

	callCmd := exec.CommandContext(monCtx, "gdbus", "call", "--session",
		"--dest", "org.freedesktop.portal.Desktop",
		"--object-path", "/org/freedesktop/portal/desktop",
		"--method", "org.freedesktop.portal.Screenshot.Screenshot",
		"",
		fmt.Sprintf("{'handle_token': <'%s'>, 'interactive': <true>, 'modal': <true>}", token),
	)
	callOut, err := callCmd.CombinedOutput()
	if err != nil {
		return nil, err
	}
	// Extract returned request handle path "(objectpath '/org/freedesktop/portal/desktop/request/...',)"
	handlePath := ""
	if i := strings.Index(string(callOut), "'/org/freedesktop/portal/desktop/request/"); i >= 0 {
		rest := string(callOut)[i+1:]
		if j := strings.IndexByte(rest, '\''); j > 0 {
			handlePath = rest[:j]
		}
	}
	if handlePath == "" {
		return nil, errors.New("portal screenshot returned no handle")
	}

	buf := make([]byte, 4096)
	var acc strings.Builder
	for {
		n, rerr := monOut.Read(buf)
		if n > 0 {
			acc.Write(buf[:n])
			text := acc.String()
			if idx := strings.Index(text, handlePath+": org.freedesktop.portal.Request.Response"); idx >= 0 {
				line := text[idx:]
				if nl := strings.IndexByte(line, '\n'); nl >= 0 {
					line = line[:nl]
					if strings.Contains(line, "(uint32 0,") {
						if m := rePortalURI.FindStringSubmatch(line); len(m) >= 2 {
							u, uerr := url.Parse(m[1])
							if uerr == nil && u.Scheme == "file" {
								data, derr := os.ReadFile(u.Path)
								_ = os.Remove(u.Path)
								return data, derr
							}
						}
						return nil, errors.New("portal screenshot missing uri")
					}
					return nil, errCaptureCanceled
				}
			}
		}
		if rerr != nil {
			return nil, errCaptureCanceled
		}
	}
}

// Local System OCR via Tesseract CLI.
var (
	tessOnce  sync.Once
	tessBin   string
	tessLangs string
)

func detectTesseract() (string, string) {
	tessOnce.Do(func() {
		bin, err := exec.LookPath("tesseract")
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, bin, "--list-langs").CombinedOutput()
		if err != nil {
			return
		}
		avail := make(map[string]bool)
		var firstOther string
		for _, line := range strings.Split(normalizeLineBreaks(string(out)), "\n") {
			l := strings.TrimSpace(line)
			if l == "" || strings.HasPrefix(l, "List of ") || strings.Contains(l, " ") || l == "osd" {
				continue
			}
			avail[l] = true
			if firstOther == "" {
				firstOther = l
			}
		}
		preferred := []string{"chi_sim", "eng", "jpn", "chi_tra", "kor"}
		var chosen []string
		for _, p := range preferred {
			if avail[p] {
				chosen = append(chosen, p)
			}
		}
		if len(chosen) == 0 && firstOther != "" {
			chosen = append(chosen, firstOther)
		}
		if len(chosen) == 0 {
			return
		}
		tessBin = bin
		tessLangs = strings.Join(chosen, "+")
	})
	return tessBin, tessLangs
}

func (linuxDesktop) supportsSystemOCR() bool {
	bin, langs := detectTesseract()
	return bin != "" && langs != ""
}

func (linuxDesktop) detectBarcodes(_ context.Context, pngBytes []byte) ([]core.Barcode, error) {
	return decodeBarcodesPureGo(pngBytes)
}

func (linuxDesktop) recognizeRich(ctx context.Context, pngBytes []byte) (string, []core.Barcode, error) {
	if len(pngBytes) == 0 {
		return "", nil, errors.ErrUnsupported
	}
	codes, _ := decodeBarcodesPureGo(pngBytes)
	bin, langs := detectTesseract()
	if bin == "" || langs == "" {
		if len(codes) > 0 {
			return "", codes, nil
		}
		return "", nil, errors.ErrUnsupported
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		if len(codes) > 0 {
			return "", codes, nil
		}
		return "", nil, errors.ErrUnsupported
	}
	cmd := exec.CommandContext(ctx, bin, "stdin", "stdout", "-l", langs, "--psm", "3", "tsv")
	cmd.Stdin = bytes.NewReader(pngBytes)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", codes, fmt.Errorf("tesseract: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	lines := parseTesseractTSV(stdout.Bytes(), cfg.Width, cfg.Height)
	lines = filterOCRLinesOutsideBarcodes(lines, codes)
	if len(lines) == 0 {
		return "", codes, nil
	}
	return formatOCRLines(lines), codes, nil
}

func (d linuxDesktop) recognizeText(ctx context.Context, pngBytes []byte) (string, error) {
	text, codes, err := d.recognizeRich(ctx, pngBytes)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) != "" {
		return text, nil
	}
	return core.JoinBarcodePayloads(codes), nil
}

// X11 pure-Go global mouse watcher (selection trigger).
var (
	x11Once             sync.Once
	x11Available        bool
	x11OpenDisplay      func(name uintptr) uintptr
	x11DefaultRootWin   func(display uintptr) uintptr
	x11CloseDisplay     func(display uintptr) int32
	x11QueryPointer     func(display, w uintptr, rootRet, childRet *uintptr, rootX, rootY, winX, winY *int32, mask *uint32) int32
)

func loadX11() bool {
	x11Once.Do(func() {
		lib, err := purego.Dlopen("libX11.so.6", purego.RTLD_LAZY)
		if err != nil || lib == 0 {
			return
		}
		bind := func(fn any, sym string) bool {
			p, err := purego.Dlsym(lib, sym)
			if err != nil || p == 0 {
				return false
			}
			purego.RegisterFunc(fn, p)
			return true
		}
		x11Available = bind(&x11OpenDisplay, "XOpenDisplay") &&
			bind(&x11DefaultRootWin, "XDefaultRootWindow") &&
			bind(&x11CloseDisplay, "XCloseDisplay") &&
			bind(&x11QueryPointer, "XQueryPointer")
	})
	return x11Available
}

func (d linuxDesktop) supportsMouseWatch() bool {
	if d.wayland {
		return false
	}
	return loadX11()
}

func (d linuxDesktop) watchMouse(fn func(gesture string)) (func(), error) {
	if d.wayland || !loadX11() {
		return nil, errors.ErrUnsupported
	}
	dpy := x11OpenDisplay(0)
	if dpy == 0 {
		return nil, errors.ErrUnsupported
	}
	root := x11DefaultRootWin(dpy)
	evCh := make(chan string, 32)
	stopCh := make(chan struct{})
	stopDispatch := make(chan struct{})
	doneCh := make(chan struct{})
	var stopOnce sync.Once

	// Dispatch mouse events to the UI main thread from a separate goroutine so
	// the X11 polling loop never blocks on RunOnMain (preventing main-thread
	// deadlock in stop() and preventing dropped button-release edges).
	go func() {
		for {
			select {
			case <-stopDispatch:
				return
			case g := <-evCh:
				gesture := g
				mygo.RunOnMain(func() { fn(gesture) })
			}
		}
	}()

	go func() {
		defer close(doneCh)
		defer x11CloseDisplay(dpy)
		const button1Mask uint32 = 1 << 8
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()

		var wasDown bool
		var downX, downY int32
		var lastUpTime time.Time
		var lastUpX, lastUpY int32
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
			}
			var rWin, cWin uintptr
			var rx, ry, wx, wy int32
			var mask uint32
			if x11QueryPointer(dpy, root, &rWin, &cWin, &rx, &ry, &wx, &wy, &mask) == 0 {
				continue
			}
			down := mask&button1Mask != 0
			if down && !wasDown {
				wasDown = true
				downX, downY = rx, ry
				select {
				case evCh <- "press":
				default:
				}
			} else if !down && wasDown {
				wasDown = false
				now := time.Now()
				dragDist := math.Hypot(float64(rx-downX), float64(ry-downY))
				dblClick := !lastUpTime.IsZero() && now.Sub(lastUpTime) <= 450*time.Millisecond &&
					math.Hypot(float64(rx-lastUpX), float64(ry-lastUpY)) <= 8
				lastUpTime = now
				lastUpX, lastUpY = rx, ry
				if dragDist > 6 || dblClick {
					select {
					case evCh <- "select":
					default:
					}
				}
			}
		}
	}()

	return func() {
		stopOnce.Do(func() {
			close(stopDispatch)
			close(stopCh)
			<-doneCh
		})
	}, nil
}

// App enumeration and icon extraction for the interactive blocklist picker.
func runningLinuxProcessNames() map[string]bool {
	out := make(map[string]bool)
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return out
	}
	myPID := strconv.Itoa(os.Getpid())
	for _, ent := range entries {
		if !ent.IsDir() || ent.Name() == myPID {
			continue
		}
		if _, err := strconv.Atoi(ent.Name()); err != nil {
			continue
		}
		if b, err := os.ReadFile(filepath.Join("/proc", ent.Name(), "comm")); err == nil {
			if name := strings.ToLower(strings.TrimSpace(string(b))); name != "" {
				out[name] = true
			}
		}
		if b, err := os.ReadFile(filepath.Join("/proc", ent.Name(), "cmdline")); err == nil && len(b) > 0 {
			first, _, _ := bytes.Cut(b, []byte{0})
			if bin := strings.ToLower(filepath.Base(string(first))); bin != "" {
				out[bin] = true
			}
		}
	}
	return out
}

func xdgAppDirs() []string {
	var dirs []string
	if xdgData := os.Getenv("XDG_DATA_HOME"); xdgData != "" {
		dirs = append(dirs, filepath.Join(xdgData, "applications"))
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local", "share", "applications"),
			filepath.Join(home, ".local", "share", "flatpak", "exports", "share", "applications"),
		)
	}
	dirs = append(dirs,
		"/usr/local/share/applications",
		"/usr/share/applications",
		"/var/lib/flatpak/exports/share/applications",
	)
	return dirs
}

func (linuxDesktop) listApps() []desktopApp {
	running := runningLinuxProcessNames()
	byKey := make(map[string]desktopApp)
	for _, dir := range xdgAppDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".desktop") {
				continue
			}
			full := filepath.Join(dir, ent.Name())
			raw, err := os.ReadFile(full)
			if err != nil {
				continue
			}
			item, _, execBin, ok := parseDesktopEntry(string(raw), full)
			if !ok {
				continue
			}
			if strings.EqualFold(item.ID, "myaoi") || strings.EqualFold(item.ID, "me.ayuilos.myaoi") ||
				strings.EqualFold(execBin, "myaoi") {
				continue
			}
			if execBin != "" && running[strings.ToLower(execBin)] {
				item.Running = true
			} else if running[strings.ToLower(item.ID)] {
				item.Running = true
			}
			key := strings.ToLower(item.ID)
			if prev, exists := byKey[key]; exists {
				if item.Running {
					prev.Running = true
					byKey[key] = prev
				}
				continue
			}
			byKey[key] = item
		}
	}
	out := make([]desktopApp, 0, len(byKey))
	for _, item := range byKey {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Running != out[j].Running {
			return out[i].Running
		}
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return strings.ToLower(out[i].ID) < strings.ToLower(out[j].ID)
	})
	return out
}

func (linuxDesktop) inspectAppBundle(path string) (desktopApp, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return desktopApp{}, false
	}
	if strings.HasSuffix(strings.ToLower(path), ".desktop") {
		raw, err := os.ReadFile(path)
		if err != nil {
			return desktopApp{}, false
		}
		item, _, _, ok := parseDesktopEntry(string(raw), path)
		return item, ok
	}
	base := filepath.Base(path)
	if base == "" || base == "." || base == "/" {
		return desktopApp{}, false
	}
	return desktopApp{ID: base, Name: base, Path: path}, true
}

func (linuxDesktop) appIconPNG(path string) []byte {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	iconName := ""
	if strings.HasSuffix(strings.ToLower(path), ".desktop") {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		_, iconName, _, _ = parseDesktopEntry(string(raw), path)
	} else {
		iconName = filepath.Base(path)
	}
	if iconName == "" {
		return nil
	}
	if filepath.IsAbs(iconName) {
		if data, err := os.ReadFile(iconName); err == nil && isPNG(data) {
			return data
		}
		return nil
	}
	home, _ := os.UserHomeDir()
	sizes := []string{"48x48", "64x64", "128x128", "32x32", "256x256"}
	roots := []string{"/usr/share/icons/hicolor", "/usr/local/share/icons/hicolor"}
	if home != "" {
		roots = append([]string{filepath.Join(home, ".local", "share", "icons", "hicolor")}, roots...)
	}
	candidates := make([]string, 0, len(roots)*len(sizes)+2)
	for _, r := range roots {
		for _, sz := range sizes {
			candidates = append(candidates, filepath.Join(r, sz, "apps", iconName+".png"))
		}
	}
	candidates = append(candidates,
		filepath.Join("/usr/share/pixmaps", iconName+".png"),
		filepath.Join("/usr/share/icons", iconName+".png"),
	)
	for _, p := range candidates {
		if data, err := os.ReadFile(p); err == nil && isPNG(data) {
			return data
		}
	}
	return nil
}

// Overlay window elevation on Linux (Wayland layer-shell or GTK4 fullscreen-on-monitor).
var (
	gtkOverlayOnce        sync.Once
	gtkLayerIsWindow      func(win uintptr) bool
	gtkLayerSetExclZone   func(win uintptr, zone int32)
	gdkDisplayGetDefault  func() uintptr
	gdkDisplayGetMonitors func(dpy uintptr) uintptr
	gListModelGetItem     func(model uintptr, pos uint32) uintptr
	gObjectUnref          func(obj uintptr)
	gtkWinFullOnMonitor   func(win uintptr, monitor uintptr)
)

func loadGTKOverlaySymbols() {
	gtkOverlayOnce.Do(func() {
		// Linux glibc RTLD_NOLOAD = 0x4: never load gtk4-layer-shell after GTK init.
		const rtldNoLoad = 0x4
		if lib, err := purego.Dlopen("libgtk4-layer-shell.so.0", purego.RTLD_LAZY|rtldNoLoad); err == nil && lib != 0 {
			if p, err := purego.Dlsym(lib, "gtk_layer_is_layer_window"); err == nil && p != 0 {
				purego.RegisterFunc(&gtkLayerIsWindow, p)
			}
			if p, err := purego.Dlsym(lib, "gtk_layer_set_exclusive_zone"); err == nil && p != 0 {
				purego.RegisterFunc(&gtkLayerSetExclZone, p)
			}
		}
		if lib, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY); err == nil && lib != 0 {
			bind := func(fn any, sym string) {
				if p, err := purego.Dlsym(lib, sym); err == nil && p != 0 {
					purego.RegisterFunc(fn, p)
				}
			}
			bind(&gdkDisplayGetDefault, "gdk_display_get_default")
			bind(&gdkDisplayGetMonitors, "gdk_display_get_monitors")
			bind(&gListModelGetItem, "g_list_model_get_item")
			bind(&gObjectUnref, "g_object_unref")
			bind(&gtkWinFullOnMonitor, "gtk_window_fullscreen_on_monitor")
		}
	})
}

func elevateCaptureOverlayWindow(win *mygo.Window, display mygo.Display) {
	if win == nil || win.IsDestroyed() {
		return
	}
	loadGTKOverlaySymbols()
	usedNative := false
	isLayer := false
	mygo.RunOnMain(func() {
		if win.IsDestroyed() {
			return
		}
		h := win.NativeHandle()
		if h == 0 {
			return
		}
		// If MyGo initialized a Wayland layer-shell surface, keep layer positioning
		// and set exclusive_zone=-1 so it covers Plasma/Waybar panels.
		if gtkLayerIsWindow != nil && gtkLayerIsWindow(h) {
			if gtkLayerSetExclZone != nil {
				gtkLayerSetExclZone(h, -1)
			}
			isLayer = true
			usedNative = true
			return
		}
		// Without gtk4-layer-shell (standard KDE/GNOME/Arch installs), fullscreen
		// the overlay on the target monitor so Wayland spans it edge-to-edge and
		// places the HUD pill at the top instead of centering a floating bar.
		// Note: display.ID matches MyGo's GDK monitor list index (mygo/internal/linux/system.go).
		if gdkDisplayGetDefault != nil && gdkDisplayGetMonitors != nil &&
			gListModelGetItem != nil && gtkWinFullOnMonitor != nil && display.ID >= 0 {
			if dpy := gdkDisplayGetDefault(); dpy != 0 {
				// gdk_display_get_monitors is (transfer none) — owned by GdkDisplay;
				// NEVER unref mons. Only mon from g_list_model_get_item is (transfer full).
				if mons := gdkDisplayGetMonitors(dpy); mons != 0 {
					if mon := gListModelGetItem(mons, uint32(display.ID)); mon != 0 {
						gtkWinFullOnMonitor(h, mon)
						if gObjectUnref != nil {
							gObjectUnref(mon)
						}
						usedNative = true
						return
					}
				}
			}
		}
	})
	if isLayer && display.Bounds.Width > 0 && display.Bounds.Height > 0 {
		win.SetBounds(display.Bounds)
	}
	if !usedNative {
		win.SetFullScreen(true)
	}
}

func displayTopSafeInset(int64) int { return 0 }

func displayNotchGeometry(d mygo.Display) notchGeometry {
	return notchGeometry{MenuBarHeight: max(0, d.WorkArea.Y-d.Bounds.Y)}
}

func listTopWindows() []topWindowInfo { return nil }

func configureDynamicIslandWindow(*mygo.Window, mygo.Rectangle) {}

func raiseDynamicIslandWindow(*mygo.Window) {}

func setDynamicIslandInputRegion(win *mygo.Window, rects []mygo.Rectangle) {
	if win != nil && !win.IsDestroyed() {
		win.SetInputRegion(rects)
	}
}

func isRecentDirectTouch() bool { return false }

func registerTouchWindowPolicy(*mygo.Window, touchWindowPolicy) func() { return func() {} }

func activatePanelWindow(*mygo.Window) {}

func yieldPanelKeyFocus(*mygo.Window) {}

// Keep unused imports referenced cleanly if needed.
var (
	_ = slices.Contains[[]string, string]
	_ = unsafe.Pointer(nil)
)
