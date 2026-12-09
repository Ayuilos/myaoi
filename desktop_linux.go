//go:build linux && !android

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

type linuxDesktop struct{ wayland bool }

func newDesktop() desktop { return linuxDesktop{wayland: os.Getenv("WAYLAND_DISPLAY") != ""} }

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

func (linuxDesktop) trusted() bool { return true }

// selectedText reads the primary selection, which the system keeps as the
// text the user selects.
func (d linuxDesktop) selectedText() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	var out []byte
	var err error
	if d.wayland {
		out, err = run(ctx, []string{"wl-paste", "--primary", "--no-newline"})
	} else {
		out, err = run(ctx, []string{"xclip", "-o", "-selection", "primary"}, []string{"xsel", "-o", "-p"})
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
		_, err := run(ctx, []string{"wtype", "-M", "ctrl", key, "-m", "ctrl"}, []string{"ydotool", "key", "29:1", code + ":1", code + ":0", "29:0"})
		return err
	}
	_, err := run(ctx, []string{"xdotool", "key", "--clearmodifiers", "ctrl+" + key})
	return err
}

func (d linuxDesktop) pressCopy() error  { return d.press("c") }
func (d linuxDesktop) pressPaste() error { return d.press("v") }

func (d linuxDesktop) frontmostApp() appInfo {
	if d.wayland {
		return appInfo{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	out, err := run(ctx, []string{"xdotool", "getactivewindow", "getwindowclassname"})
	if err != nil {
		return appInfo{}
	}
	name := strings.TrimSpace(string(out))
	return appInfo{ID: name, Name: name}
}

// captureRegion runs the first screenshot tool installed that lets the
// user select an area.
func (d linuxDesktop) captureRegion(ctx context.Context) ([]byte, error) {
	dir, err := os.MkdirTemp("", "myaoi-capture")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "capture.png")
	if d.wayland {
		if _, err := exec.LookPath("slurp"); err == nil {
			area, err := run(ctx, []string{"slurp"})
			if err != nil || len(bytes.TrimSpace(area)) == 0 {
				return nil, errCaptureCanceled
			}
			return run(ctx, []string{"grim", "-g", strings.TrimSpace(string(area)), "-"})
		}
	}
	out, err := run(ctx,
		[]string{"gnome-screenshot", "-a", "-f", path},
		[]string{"spectacle", "-r", "-b", "-n", "-o", path},
		[]string{"flameshot", "gui", "-r"},
		[]string{"maim", "-s", path},
		[]string{"scrot", "-s", "-o", path},
	)
	if errors.Is(err, errors.ErrUnsupported) {
		return nil, errors.New("没有找到截图工具：请安装 gnome-screenshot、spectacle、flameshot、maim 或 grim + slurp")
	}
	if len(out) > 8 && bytes.HasPrefix(out, []byte("\x89PNG")) {
		return out, nil
	}
	data, rerr := os.ReadFile(path)
	if rerr != nil || len(data) == 0 {
		return nil, errCaptureCanceled
	}
	return data, nil
}

func (linuxDesktop) recognizeText(context.Context, []byte) (string, error) {
	return "", errors.ErrUnsupported
}

func (linuxDesktop) watchMouse(func(string)) (func(), error) { return nil, errors.ErrUnsupported }

func elevateCaptureOverlayWindow(*mygo.Window, mygo.Rectangle) {}

func displayTopSafeInset(int64) int { return 0 }
