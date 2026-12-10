package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// kwinShotMeta holds metadata returned by org.kde.KWin.ScreenShot2.
type kwinShotMeta struct {
	Format uint32
	Width  int
	Height int
	Stride int
	Scale  float64
}

var (
	reKWinFormat = regexp.MustCompile(`'format':\s*<(?:uint32\s+)?(\d+)>`)
	reKWinWidth  = regexp.MustCompile(`'width':\s*<(?:uint32\s+)?(\d+)>`)
	reKWinHeight = regexp.MustCompile(`'height':\s*<(?:uint32\s+)?(\d+)>`)
	reKWinStride = regexp.MustCompile(`'stride':\s*<(?:uint32\s+)?(\d+)>`)
	reKWinScale  = regexp.MustCompile(`'scale':\s*<([0-9.]+)>`)
)

// parseKWinShotMeta parses the gdbus stdout dictionary returned by
// org.kde.KWin.ScreenShot2.CaptureArea / CaptureWorkspace.
func parseKWinShotMeta(gdbusOut string) (kwinShotMeta, error) {
	var m kwinShotMeta
	parseUint := func(re *regexp.Regexp) (int, bool) {
		sub := re.FindStringSubmatch(gdbusOut)
		if len(sub) < 2 {
			return 0, false
		}
		v, err := strconv.Atoi(sub[1])
		if err != nil {
			return 0, false
		}
		return v, true
	}
	fmtVal, okF := parseUint(reKWinFormat)
	w, okW := parseUint(reKWinWidth)
	h, okH := parseUint(reKWinHeight)
	if !okF || !okW || !okH || w <= 0 || h <= 0 {
		return m, fmt.Errorf("invalid kwin screenshot metadata: %q", strings.TrimSpace(gdbusOut))
	}
	m.Format = uint32(fmtVal)
	m.Width = w
	m.Height = h
	if stride, ok := parseUint(reKWinStride); ok && stride > 0 {
		m.Stride = stride
	}
	if sub := reKWinScale.FindStringSubmatch(gdbusOut); len(sub) >= 2 {
		if sc, err := strconv.ParseFloat(sub[1], 64); err == nil && sc > 0 {
			m.Scale = sc
		}
	}
	if m.Scale == 0 {
		m.Scale = 1
	}
	return m, nil
}

// decodeKWinRawPixels decodes a raw pixel stream from KWin ScreenShot2
// (Qt6 QImage::Format) into an opaque PNG.
func decodeKWinRawPixels(raw []byte, meta kwinShotMeta) ([]byte, error) {
	if meta.Width <= 0 || meta.Height <= 0 {
		return nil, errors.New("invalid screenshot dimensions")
	}
	bpp := 4
	switch meta.Format {
	case 4, 5, 6, 16, 17, 18:
		bpp = 4
	case 13, 29:
		bpp = 3
	default:
		return nil, fmt.Errorf("unsupported kwin pixel format %d", meta.Format)
	}
	stride := meta.Stride
	if stride <= 0 {
		stride = meta.Width * bpp
	}
	if stride < meta.Width*bpp {
		return nil, fmt.Errorf("invalid kwin stride %d for width %d", stride, meta.Width)
	}
	need := stride * meta.Height
	if len(raw) < need {
		return nil, fmt.Errorf("short kwin pixel buffer: got %d, want %d", len(raw), need)
	}

	img := image.NewNRGBA(image.Rect(0, 0, meta.Width, meta.Height))
	for y := range meta.Height {
		srcRow := raw[y*stride : y*stride+meta.Width*bpp]
		dstRow := img.Pix[y*img.Stride : y*img.Stride+meta.Width*4]
		switch meta.Format {
		case 16, 17, 18: // Format_RGBX8888, Format_RGBA8888, Format_RGBA8888_Premultiplied
			for x := range meta.Width {
				si, di := x*4, x*4
				dstRow[di] = srcRow[si]
				dstRow[di+1] = srcRow[si+1]
				dstRow[di+2] = srcRow[si+2]
				dstRow[di+3] = 0xff
			}
		case 4, 5, 6: // Format_RGB32, Format_ARGB32, Format_ARGB32_Premultiplied (little-endian BGRA)
			for x := range meta.Width {
				si, di := x*4, x*4
				dstRow[di] = srcRow[si+2]
				dstRow[di+1] = srcRow[si+1]
				dstRow[di+2] = srcRow[si]
				dstRow[di+3] = 0xff
			}
		case 13: // Format_RGB888
			for x := range meta.Width {
				si, di := x*3, x*4
				dstRow[di] = srcRow[si]
				dstRow[di+1] = srcRow[si+1]
				dstRow[di+2] = srcRow[si+2]
				dstRow[di+3] = 0xff
			}
		case 29: // Format_BGR888
			for x := range meta.Width {
				si, di := x*3, x*4
				dstRow[di] = srcRow[si+2]
				dstRow[di+1] = srcRow[si+1]
				dstRow[di+2] = srcRow[si]
				dstRow[di+3] = 0xff
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// encodeBGRA32ToPNG converts a top-down 32bpp BGRA buffer (e.g. from Win32
// GetDIBits with negative biHeight) into an opaque PNG.
func encodeBGRA32ToPNG(bgra []byte, width, height int) ([]byte, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("invalid image dimensions")
	}
	need := width * height * 4
	if len(bgra) < need {
		return nil, fmt.Errorf("short BGRA buffer: got %d, want %d", len(bgra), need)
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < need; i += 4 {
		img.Pix[i] = bgra[i+2]
		img.Pix[i+1] = bgra[i+1]
		img.Pix[i+2] = bgra[i]
		img.Pix[i+3] = 0xff
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// parseTesseractTSV parses `tesseract ... tsv` output and returns normalized
// bottom-up ocrLines suitable for formatOCRLines.
func parseTesseractTSV(tsv []byte, imgW, imgH int) []ocrLine {
	if imgW <= 0 || imgH <= 0 || len(tsv) == 0 {
		return nil
	}
	type lineKey struct {
		page, block, par, line int
	}
	type wordItem struct {
		left, top, w, h int
		text            string
	}
	order := make([]lineKey, 0)
	groups := make(map[lineKey][]wordItem)

	lines := strings.Split(normalizeLineBreaks(string(tsv)), "\n")
	for i, raw := range lines {
		if i == 0 || strings.TrimSpace(raw) == "" {
			continue // header or empty
		}
		cols := strings.Split(raw, "\t")
		if len(cols) < 12 {
			continue
		}
		if cols[0] != "5" { // level 5 = word
			continue
		}
		text := strings.TrimSpace(cols[11])
		if text == "" {
			continue
		}
		page, _ := strconv.Atoi(cols[1])
		block, _ := strconv.Atoi(cols[2])
		par, _ := strconv.Atoi(cols[3])
		lineNum, _ := strconv.Atoi(cols[4])
		left, _ := strconv.Atoi(cols[6])
		top, _ := strconv.Atoi(cols[7])
		w, _ := strconv.Atoi(cols[8])
		h, _ := strconv.Atoi(cols[9])
		if w <= 0 || h <= 0 {
			continue
		}
		k := lineKey{page: page, block: block, par: par, line: lineNum}
		if _, exists := groups[k]; !exists {
			order = append(order, k)
		}
		groups[k] = append(groups[k], wordItem{left: left, top: top, w: w, h: h, text: text})
	}
	if len(order) == 0 {
		return nil
	}

	fw, fh := float64(imgW), float64(imgH)
	out := make([]ocrLine, 0, len(order))
	for _, k := range order {
		words := groups[k]
		if len(words) == 0 {
			continue
		}
		sort.SliceStable(words, func(i, j int) bool { return words[i].left < words[j].left })
		minL, minT := words[0].left, words[0].top
		maxR, maxB := words[0].left+words[0].w, words[0].top+words[0].h
		text := words[0].text
		prevRight := words[0].left + words[0].w
		prevH := words[0].h
		for _, wd := range words[1:] {
			gapX := float64(wd.left - prevRight)
			avgH := float64(prevH+wd.h) / 2
			text = ocrJoinFragments(text, wd.text, gapX, avgH)
			if wd.left < minL {
				minL = wd.left
			}
			if wd.top < minT {
				minT = wd.top
			}
			if r := wd.left + wd.w; r > maxR {
				maxR = r
			}
			if b := wd.top + wd.h; b > maxB {
				maxB = b
			}
			prevRight = wd.left + wd.w
			prevH = wd.h
		}
		out = append(out, ocrLine{
			Text:   text,
			X:      float64(minL) / fw,
			Y:      1.0 - float64(maxB)/fh,
			Width:  float64(maxR-minL) / fw,
			Height: float64(maxB-minT) / fh,
		})
	}
	return out
}

type windowsOCRPayload struct {
	Width  int              `json:"width"`
	Height int              `json:"height"`
	Lines  []windowsOCRLine `json:"lines"`
}

type windowsOCRLine struct {
	Text string  `json:"text"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

// parseWindowsOCRJSON parses JSON emitted by Windows.Media.Ocr into normalized
// bottom-up ocrLines suitable for formatOCRLines.
func parseWindowsOCRJSON(data []byte) ([]ocrLine, error) {
	trimmed := bytes.TrimSpace(data)
	// Strip optional UTF-8 BOM emitted by Windows PowerShell.
	trimmed = bytes.TrimPrefix(trimmed, []byte{0xEF, 0xBB, 0xBF})
	if len(trimmed) == 0 {
		return nil, nil
	}
	var payload windowsOCRPayload
	if err := json.Unmarshal(trimmed, &payload); err != nil {
		return nil, err
	}
	if payload.Width <= 0 || payload.Height <= 0 || len(payload.Lines) == 0 {
		return nil, nil
	}
	fw, fh := float64(payload.Width), float64(payload.Height)
	out := make([]ocrLine, 0, len(payload.Lines))
	for _, l := range payload.Lines {
		t := strings.TrimSpace(l.Text)
		if t == "" {
			continue
		}
		out = append(out, ocrLine{
			Text:   t,
			X:      l.X / fw,
			Y:      1.0 - (l.Y+l.H)/fh,
			Width:  l.W / fw,
			Height: l.H / fh,
		})
	}
	return out, nil
}

// parseDesktopEntry parses an XDG .desktop file's [Desktop Entry] section.
func parseDesktopEntry(content, path string) (app desktopApp, iconName string, execBin string, ok bool) {
	inEntry := false
	var typ, name, wmClass, execLine string
	var noDisplay, hidden bool

	for _, rawLine := range strings.Split(normalizeLineBreaks(content), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if inEntry {
				break
			}
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if !inEntry {
			continue
		}
		k, v, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "Type":
			typ = v
		case "Name":
			if name == "" {
				name = v
			}
		case "StartupWMClass":
			wmClass = v
		case "Icon":
			iconName = v
		case "Exec":
			execLine = v
		case "NoDisplay":
			noDisplay = strings.EqualFold(v, "true")
		case "Hidden":
			hidden = strings.EqualFold(v, "true")
		}
	}
	if typ != "Application" || noDisplay || hidden {
		return desktopApp{}, "", "", false
	}
	stem := strings.TrimSuffix(filepath.Base(path), ".desktop")
	id := wmClass
	if id == "" {
		id = stem
	}
	if name == "" {
		name = id
	}
	if id == "" {
		return desktopApp{}, "", "", false
	}
	execBin = extractDesktopExecBinary(execLine)
	return desktopApp{
		ID:   id,
		Name: name,
		Path: path,
	}, iconName, execBin, true
}

func extractDesktopExecBinary(execLine string) string {
	s := strings.TrimSpace(execLine)
	if s == "" {
		return ""
	}
	// Strip leading env assignments like "env FOO=1 /usr/bin/app %U".
	fields := strings.Fields(s)
	for _, f := range fields {
		f = strings.Trim(f, `"'`)
		if f == "" || f == "env" || strings.Contains(f, "=") {
			continue
		}
		return filepath.Base(f)
	}
	return ""
}

var reKWinScriptID = regexp.MustCompile(`(?:^|[(,\s])(-?\d+)(?:[,)\s]|$)`)

// parseKWinLoadScriptID extracts the non-negative script ID returned by
// `gdbus call ... org.kde.kwin.Scripting.loadScript` (e.g. `(0,)` or `(int32 3,)`).
func parseKWinLoadScriptID(out string) (int, bool) {
	m := reKWinScriptID.FindStringSubmatch(out)
	if len(m) < 2 {
		return 0, false
	}
	id, err := strconv.Atoi(m[1])
	if err != nil || id < 0 {
		return 0, false
	}
	return id, true
}

// parseKWinActivePayload parses a dbus-monitor line carrying our KWinProbe
// Active callback payload (`"<token>:<resourceClass>|<desktopFileName>|<resourceName>"`).
func parseKWinActivePayload(line, token string) (resourceClass, desktopFileName, resourceName string, ok bool) {
	if token == "" {
		return "", "", "", false
	}
	needle := `"` + token + `:`
	idx := strings.Index(line, needle)
	if idx < 0 {
		return "", "", "", false
	}
	rest := line[idx+len(needle):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return "", "", "", false
	}
	payload := rest[:end]
	if payload == "" {
		return "", "", "", true
	}
	parts := strings.SplitN(payload, "|", 3)
	decode := func(s string) string {
		if u, err := url.PathUnescape(s); err == nil {
			return strings.TrimSpace(u)
		}
		return strings.TrimSpace(s)
	}
	if len(parts) >= 1 {
		resourceClass = decode(parts[0])
	}
	if len(parts) >= 2 {
		desktopFileName = decode(parts[1])
	}
	if len(parts) >= 3 {
		resourceName = decode(parts[2])
	}
	return resourceClass, desktopFileName, resourceName, true
}

type desktopIndexEntry struct {
	ID      string
	Name    string
	Stem    string
	ExecBin string
}

// matchDesktopApp reconciles compositor window identifiers against indexed XDG
// .desktop entries so frontmostApp() returns the same canonical ID and display
// Name used by listApps() and Config.Blocklist.
func matchDesktopApp(entries []desktopIndexEntry, candidates ...string) (appInfo, bool) {
	for _, raw := range candidates {
		c := strings.ToLower(strings.TrimSpace(raw))
		if c == "" {
			continue
		}
		cNoExt := strings.TrimSuffix(c, ".desktop")
		for _, e := range entries {
			if e.ID != "" && (strings.EqualFold(e.ID, c) || strings.EqualFold(e.ID, cNoExt)) {
				return appInfo{ID: e.ID, Name: e.Name}, true
			}
		}
		for _, e := range entries {
			if e.Stem != "" && (strings.EqualFold(e.Stem, c) || strings.EqualFold(e.Stem, cNoExt)) {
				return appInfo{ID: e.ID, Name: e.Name}, true
			}
		}
		for _, e := range entries {
			if e.ExecBin != "" && (strings.EqualFold(e.ExecBin, c) || strings.EqualFold(e.ExecBin, cNoExt)) {
				return appInfo{ID: e.ID, Name: e.Name}, true
			}
		}
	}
	return appInfo{}, false
}
