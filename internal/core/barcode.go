package core

import (
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// BarcodeSymbology constants identify supported 2D matrix code symbologies.
const (
	SymbologyQR         = "qr"
	SymbologyMicroQR    = "micro_qr"
	SymbologyAztec      = "aztec"
	SymbologyDataMatrix = "data_matrix"
)

// BarcodePayloadKind classifies the semantic payload decoded from a 2D code.
type BarcodePayloadKind string

const (
	BarcodeKindURL         BarcodePayloadKind = "url"
	BarcodeKindWiFi        BarcodePayloadKind = "wifi"
	BarcodeKindOTP         BarcodePayloadKind = "otp"
	BarcodeKindContact     BarcodePayloadKind = "contact"
	BarcodeKindActionURI   BarcodePayloadKind = "action_uri"
	BarcodeKindCustomURI   BarcodePayloadKind = "custom_uri"
	BarcodeKindOpaqueText  BarcodePayloadKind = "opaque_text"
	BarcodeKindNaturalText BarcodePayloadKind = "natural_text"
)

// BarcodeRect is a normalized [0..1] bounding box in top-left image coordinates.
type BarcodeRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Barcode describes one decoded 2D matrix code and its structured metadata.
type Barcode struct {
	Symbology      string             `json:"symbology"`
	Payload        string             `json:"payload"`
	Kind           BarcodePayloadKind `json:"kind"`
	Bounds         BarcodeRect        `json:"bounds"`
	Scheme         string             `json:"scheme,omitempty"`
	Host           string             `json:"host,omitempty"`
	PathSummary    string             `json:"pathSummary,omitempty"`
	PunycodeHost   string             `json:"punycodeHost,omitempty"`
	CanOpenSafe    bool               `json:"canOpenSafe,omitempty"`
	CanOpenConfirm bool               `json:"canOpenConfirm,omitempty"`
	WiFiSSID       string             `json:"wifiSSID,omitempty"`
	WiFiAuth       string             `json:"wifiAuth,omitempty"`
	WiFiPassword   string             `json:"wifiPassword,omitempty"`
	WiFiHidden     bool               `json:"wifiHidden,omitempty"`
	OTPIssuer      string             `json:"otpIssuer,omitempty"`
	OTPAccount     string             `json:"otpAccount,omitempty"`
	OTPSecret      string             `json:"otpSecret,omitempty"`
	ContactName    string             `json:"contactName,omitempty"`
	ContactOrg     string             `json:"contactOrg,omitempty"`
	ContactPhone   string             `json:"contactPhone,omitempty"`
	ContactEmail   string             `json:"contactEmail,omitempty"`
}

// OCRResult is the structured output of image recognition, combining OCR text
// with any locally decoded 2D matrix codes.
type OCRResult struct {
	Text          string        `json:"text"`
	Codes         []Barcode     `json:"codes,omitempty"`
	ProviderID    string        `json:"providerID,omitempty"`
	Elapsed       time.Duration `json:"-"`
	SentImageToAI bool          `json:"-"`
}

// SymbologyDisplayName returns a concise human-readable symbology label.
func SymbologyDisplayName(sym string) string {
	switch strings.ToLower(strings.TrimSpace(sym)) {
	case SymbologyMicroQR:
		return "Micro QR"
	case SymbologyAztec:
		return "Aztec"
	case SymbologyDataMatrix:
		return "Data Matrix"
	default:
		return "QR Code"
	}
}

var (
	reBarcodeScheme = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.-]{1,31}):(.*)$`)
	reBarcodeUUID   = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	reBarcodeHex    = regexp.MustCompile(`(?i)^[0-9a-f]{16,}$`)
	reBarcodeBase64 = regexp.MustCompile(`^[A-Za-z0-9+/_=-]{20,}$`)
)

var dangerousURISchemes = map[string]struct{}{
	"javascript":      {},
	"vbscript":        {},
	"data":            {},
	"file":            {},
	"about":           {},
	"blob":            {},
	"chrome":          {},
	"jar":             {},
	"ms-msdt":         {},
	"search-ms":       {},
	"search":          {},
	"smb":             {},
	"afp":             {},
	"nfs":             {},
	"dav":             {},
	"davs":            {},
	"webdav":          {},
	"webdavs":         {},
	"ms-appinstaller": {},
	"ms-officecmd":    {},
	"mhtml":           {},
	"mk":              {},
	"its":             {},
	"ms-its":          {},
	"res":             {},
	"hta":             {},
	"filesystem":      {},
	"view-source":     {},
}

// IsDangerousURIScheme reports whether scheme must never be launched via OS open.
func IsDangerousURIScheme(scheme string) bool {
	_, blocked := dangerousURISchemes[strings.ToLower(strings.TrimSpace(scheme))]
	return blocked
}

// ContainsUnsafeControlOrBidi reports whether s contains ASCII/Unicode control
// characters or Unicode Format/Bidi characters (such as U+202E RLO or ZWJ).
func ContainsUnsafeControlOrBidi(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Cf)
	})
}

// NormalizeBarcodeRect clamps a normalized top-left rectangle into [0..1].
func NormalizeBarcodeRect(r BarcodeRect) BarcodeRect {
	clamp := func(v float64) float64 {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	x0 := clamp(r.X)
	y0 := clamp(r.Y)
	x1 := clamp(r.X + r.Width)
	y1 := clamp(r.Y + r.Height)
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	return BarcodeRect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	n := 0
	for i := range s {
		if n == maxRunes {
			return s[:i] + "…"
		}
		n++
	}
	return s
}

func hostHasPunycode(host string) bool {
	trimmed := strings.TrimSpace(host)
	for _, r := range trimmed {
		if r >= utf8.RuneSelf {
			return true
		}
	}
	for _, label := range strings.Split(strings.ToLower(trimmed), ".") {
		if strings.HasPrefix(label, "xn--") {
			return true
		}
	}
	return false
}

// ClassifyBarcode parses a decoded 2D matrix code payload into structured
// metadata and safety/routing flags without performing any network calls.
func ClassifyBarcode(symbology, payload string, bounds BarcodeRect) Barcode {
	sym := strings.ToLower(strings.TrimSpace(symbology))
	if sym == "" {
		sym = SymbologyQR
	}
	raw := strings.TrimSpace(payload)
	b := Barcode{
		Symbology: sym,
		Payload:   raw,
		Bounds:    NormalizeBarcodeRect(bounds),
		Kind:      BarcodeKindOpaqueText,
	}
	if raw == "" {
		return b
	}

	upper := strings.ToUpper(raw)

	// 1. Wi-Fi configuration (WIFI:T:WPA;S:...;P:...;H:...;;)
	if strings.HasPrefix(upper, "WIFI:") {
		if parseWiFiBarcode(raw, &b) {
			return b
		}
	}

	// 2. vCard / MeCard contact
	if strings.HasPrefix(upper, "BEGIN:VCARD") {
		if parseVCardBarcode(raw, &b) {
			return b
		}
	}
	if strings.HasPrefix(upper, "MECARD:") {
		if parseMeCardBarcode(raw, &b) {
			return b
		}
	}

	// 3. URI schemes (no internal newlines)
	if !strings.ContainsAny(raw, "\r\n") {
		if m := reBarcodeScheme.FindStringSubmatch(raw); len(m) == 3 {
			scheme := strings.ToLower(m[1])
			rest := m[2]
			hasUnsafeURI := strings.ContainsFunc(raw, func(r rune) bool {
				return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.In(r, unicode.Cf)
			})
			switch scheme {
			case "http", "https":
				if !hasUnsafeURI {
					if u, err := url.Parse(raw); err == nil && strings.TrimSpace(u.Hostname()) != "" {
						b.Kind = BarcodeKindURL
						b.Scheme = scheme
						b.Host = u.Hostname()
						pathPart := u.EscapedPath()
						if pathPart == "/" {
							pathPart = ""
						}
						if u.RawQuery != "" {
							pathPart += "?…"
						}
						b.PathSummary = truncateRunes(pathPart, 56)
						if hostHasPunycode(b.Host) {
							b.PunycodeHost = b.Host
							b.CanOpenSafe = false
							b.CanOpenConfirm = true
						} else {
							b.CanOpenSafe = true
						}
						return b
					}
				}
			case "otpauth", "otpauth-migration":
				parseOTPBarcode(raw, scheme, &b)
				return b
			case "mailto", "tel", "sms", "smsto":
				b.Kind = BarcodeKindActionURI
				b.Scheme = scheme
				if !hasUnsafeURI {
					if _, err := url.Parse(raw); err == nil {
						b.CanOpenConfirm = true
					}
				}
				target := rest
				if idx := strings.IndexByte(target, '?'); idx >= 0 {
					target = target[:idx]
				}
				target = strings.TrimPrefix(target, "//")
				if scheme == "mailto" {
					b.ContactEmail = strings.TrimSpace(target)
				} else {
					if scheme == "smsto" {
						if col := strings.IndexByte(target, ':'); col >= 0 {
							target = target[:col]
						}
					}
					b.ContactPhone = strings.TrimSpace(target)
				}
				return b
			default:
				if IsDangerousURIScheme(scheme) {
					b.Kind = BarcodeKindCustomURI
					b.Scheme = scheme
					b.CanOpenSafe = false
					b.CanOpenConfirm = false
					return b
				}
				// Require "//" (standard app deep link like weixin://, alipayqr://, tg://)
				// and valid URI syntax without whitespace/control/bidi characters so prose
				// like "Note: hello world" is never misclassified as a launchable URI.
				if strings.HasPrefix(rest, "//") && !hasUnsafeURI {
					if _, err := url.Parse(raw); err == nil {
						b.Kind = BarcodeKindCustomURI
						b.Scheme = scheme
						b.CanOpenSafe = false
						b.CanOpenConfirm = true
						return b
					}
				}
			}
		}
	}

	// 4. Plain text: distinguish natural-language prose from opaque codes/tokens.
	if isNaturalLanguageBarcodePayload(raw) {
		b.Kind = BarcodeKindNaturalText
	} else {
		b.Kind = BarcodeKindOpaqueText
	}
	return b
}

func parseWiFiBarcode(raw string, b *Barcode) bool {
	if len(raw) < 5 {
		return false
	}
	body := raw[5:]
	fields := splitEscapedSemiFields(body)
	var ssid, auth, pwd string
	hidden := false
	foundAny := false
	for _, f := range fields {
		if f == "" {
			continue
		}
		colon := strings.IndexByte(f, ':')
		if colon <= 0 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(f[:colon]))
		val := unescapeZXingField(f[colon+1:])
		switch key {
		case "S":
			ssid = val
			foundAny = true
		case "T":
			auth = normalizeWiFiAuth(val)
			foundAny = true
		case "P":
			pwd = val
			foundAny = true
		case "H":
			hidden = strings.EqualFold(strings.TrimSpace(val), "true") || strings.TrimSpace(val) == "1"
			foundAny = true
		}
	}
	if !foundAny {
		return false
	}
	if auth == "" {
		if pwd == "" {
			auth = "Open"
		} else {
			auth = "WPA2 / WPA3"
		}
	}
	b.Kind = BarcodeKindWiFi
	b.WiFiSSID = ssid
	b.WiFiAuth = auth
	b.WiFiPassword = pwd
	b.WiFiHidden = hidden
	return true
}

func normalizeWiFiAuth(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "NOPASS", "NONE":
		return "Open"
	case "WPA", "WPA2", "WPA/WPA2":
		return "WPA2 / WPA3"
	case "SAE", "WPA3":
		return "WPA3"
	case "WEP":
		return "WEP"
	default:
		return strings.TrimSpace(raw)
	}
}

func splitEscapedSemiFields(s string) []string {
	var out []string
	var cur strings.Builder
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			cur.WriteByte('\\')
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == ';' {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if escaped {
		cur.WriteByte('\\')
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func unescapeZXingField(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var out strings.Builder
	out.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			next := s[i+1]
			if next == '\\' || next == ';' || next == ',' || next == ':' || next == '"' {
				out.WriteByte(next)
				i++
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return out.String()
}

func parseOTPBarcode(raw, scheme string, b *Barcode) {
	b.Kind = BarcodeKindOTP
	b.Scheme = scheme
	u, err := url.Parse(raw)
	if err != nil {
		return
	}
	q := u.Query()
	if scheme == "otpauth-migration" {
		b.OTPIssuer = "Google Authenticator"
		b.OTPSecret = strings.TrimSpace(q.Get("data"))
		return
	}
	b.OTPSecret = strings.TrimSpace(q.Get("secret"))
	b.OTPIssuer = strings.TrimSpace(q.Get("issuer"))
	label := strings.TrimPrefix(u.Path, "/")
	if dec, err := url.PathUnescape(label); err == nil {
		label = dec
	}
	if idx := strings.IndexByte(label, ':'); idx >= 0 {
		if b.OTPIssuer == "" {
			b.OTPIssuer = strings.TrimSpace(label[:idx])
		}
		b.OTPAccount = strings.TrimSpace(label[idx+1:])
	} else {
		b.OTPAccount = strings.TrimSpace(label)
	}
}

func parseVCardBarcode(raw string, b *Barcode) bool {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var name, org, tel, email string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := strings.ToUpper(line[:colon])
		if semi := strings.IndexByte(key, ';'); semi >= 0 {
			key = key[:semi]
		}
		val := strings.TrimSpace(line[colon+1:])
		if val == "" {
			continue
		}
		switch key {
		case "FN":
			if name == "" {
				name = val
			}
		case "N":
			if name == "" {
				parts := strings.Split(val, ";")
				var clean []string
				for _, p := range parts {
					if p = strings.TrimSpace(p); p != "" {
						clean = append(clean, p)
					}
				}
				name = strings.Join(clean, " ")
			}
		case "ORG":
			if org == "" {
				org = strings.TrimRight(val, ";")
			}
		case "TEL":
			if tel == "" {
				tel = val
			}
		case "EMAIL":
			if email == "" {
				email = val
			}
		}
	}
	if name == "" && org == "" && tel == "" && email == "" {
		return false
	}
	b.Kind = BarcodeKindContact
	b.ContactName = name
	b.ContactOrg = org
	b.ContactPhone = tel
	b.ContactEmail = email
	return true
}

func parseMeCardBarcode(raw string, b *Barcode) bool {
	if len(raw) < 7 {
		return false
	}
	fields := splitEscapedSemiFields(raw[7:])
	var name, org, tel, email string
	for _, f := range fields {
		colon := strings.IndexByte(f, ':')
		if colon <= 0 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(f[:colon]))
		val := strings.TrimSpace(unescapeZXingField(f[colon+1:]))
		if val == "" {
			continue
		}
		switch key {
		case "N":
			if name == "" {
				name = strings.ReplaceAll(val, ",", " ")
			}
		case "ORG":
			if org == "" {
				org = val
			}
		case "TEL":
			if tel == "" {
				tel = val
			}
		case "EMAIL":
			if email == "" {
				email = val
			}
		}
	}
	if name == "" && org == "" && tel == "" && email == "" {
		return false
	}
	b.Kind = BarcodeKindContact
	b.ContactName = name
	b.ContactOrg = org
	b.ContactPhone = tel
	b.ContactEmail = email
	return true
}

func isNaturalLanguageBarcodePayload(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > 4000 {
		return false
	}
	if (strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")) && json.Valid([]byte(s)) {
		return false
	}
	if strings.HasPrefix(s, "-----BEGIN ") {
		return false
	}
	if !strings.ContainsAny(s, " \t\r\n") {
		if reBarcodeUUID.MatchString(s) || reBarcodeHex.MatchString(s) || reBarcodeBase64.MatchString(s) || strings.HasPrefix(s, "eyJ") {
			return false
		}
	}
	var cjkCount, letterCount, digitCount, nonSpaceCount int
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		nonSpaceCount++
		if isCJK(r) {
			cjkCount++
			letterCount++
		} else if unicode.IsLetter(r) {
			letterCount++
		} else if unicode.IsDigit(r) {
			digitCount++
		}
	}
	if nonSpaceCount == 0 {
		return false
	}
	// CJK / Japanese / Korean natural sentence or notice.
	if cjkCount >= 4 && float64(letterCount)/float64(nonSpaceCount) >= 0.55 {
		return true
	}
	// Space-separated alphabetic prose (e.g. English/European notice).
	words := strings.Fields(s)
	if len(words) >= 3 && float64(letterCount)/float64(nonSpaceCount) >= 0.60 && digitCount*2 < letterCount {
		alphaWords := 0
		for _, w := range words {
			hasLetter := false
			for _, r := range w {
				if unicode.IsLetter(r) {
					hasLetter = true
					break
				}
			}
			if hasLetter {
				alphaWords++
			}
		}
		return alphaWords >= 3
	}
	return false
}

// BarcodeContainsSensitiveSecret reports whether any barcode carries a Wi-Fi
// password or 2FA OTP secret that must be redacted in logs and never saved as
// a raw screenshot PNG in history.
func BarcodeContainsSensitiveSecret(codes []Barcode) bool {
	for _, c := range codes {
		if c.Kind == BarcodeKindOTP {
			return true
		}
		if c.Kind == BarcodeKindWiFi && strings.TrimSpace(c.WiFiPassword) != "" {
			return true
		}
	}
	return false
}

// BarcodeTotalAreaRatio returns the clamped sum of normalized barcode areas.
func BarcodeTotalAreaRatio(codes []Barcode) float64 {
	var total float64
	for _, c := range codes {
		r := NormalizeBarcodeRect(c.Bounds)
		total += r.Width * r.Height
	}
	if total > 1 {
		return 1
	}
	return total
}

// JoinBarcodePayloads joins unique non-empty barcode payloads in order.
func JoinBarcodePayloads(codes []Barcode) string {
	var out []string
	seen := make(map[string]bool, len(codes))
	for _, c := range codes {
		p := strings.TrimSpace(c.Payload)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return strings.Join(out, "\n")
}

func hasASCIIPrefixFold(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		a, b := s[i], prefix[i]
		if a >= 'A' && a <= 'Z' {
			a += 'a' - 'A'
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		if a != b {
			return false
		}
	}
	return true
}

func indexASCIIFold(s, sub string) int {
	if len(sub) == 0 {
		return 0
	}
	limit := len(s) - len(sub)
	for i := 0; i <= limit; i++ {
		if hasASCIIPrefixFold(s[i:], sub) {
			return i
		}
	}
	return -1
}

// FindWiFiPasswordSpans locates raw byte ranges [start, end) of non-empty
// Wi-Fi QR password values inside text (handling ZXing \; escapes).
// It scans ASCII bytes directly on text (never slicing by strings.ToUpper offsets)
// so multi-byte UTF-8 case folding cannot shift offsets or panic.
func FindWiFiPasswordSpans(text string) [][2]int {
	var spans [][2]int
	searchFrom := 0
	for searchFrom < len(text) {
		idx := indexASCIIFold(text[searchFrom:], "WIFI:")
		if idx < 0 {
			break
		}
		pos := searchFrom + idx + 5
		endLine := len(text)
		if nl := strings.IndexAny(text[pos:], "\r\n"); nl >= 0 {
			endLine = pos + nl
		}
		// Walk semicolon-separated fields across the entire line (skipping empty
		// segments rather than stopping early on ";;" to match parseWiFiBarcode).
		i := pos
		for i < endLine {
			fieldStart := i
			escaped := false
			for i < endLine {
				ch := text[i]
				if escaped {
					escaped = false
					i++
					continue
				}
				if ch == '\\' {
					escaped = true
					i++
					continue
				}
				if ch == ';' {
					break
				}
				i++
			}
			fieldEnd := i
			// Handle a second inline WIFI: payload after ";; " on the same line.
			trimStart := fieldStart
			for trimStart < fieldEnd && (text[trimStart] == ' ' || text[trimStart] == '\t') {
				trimStart++
			}
			if hasASCIIPrefixFold(text[trimStart:fieldEnd], "WIFI:") {
				fieldStart = trimStart + 5
			}
			if colonRel := strings.IndexByte(text[fieldStart:fieldEnd], ':'); colonRel > 0 {
				key := strings.TrimSpace(text[fieldStart : fieldStart+colonRel])
				if len(key) == 1 && (key[0] == 'P' || key[0] == 'p') {
					valStart := fieldStart + colonRel + 1
					if fieldEnd > valStart {
						spans = append(spans, [2]int{valStart, fieldEnd})
					}
				}
			}
			if i < endLine && text[i] == ';' {
				i++
			}
		}
		searchFrom = endLine
	}
	return spans
}

var (
	reOTPURISpan     = regexp.MustCompile(`(?i)\botpauth(?:-migration)?://[^\s"'<>#]+`)
	reOTPQuerySecret = regexp.MustCompile(`(?i)[?&](?:secret|data)=([^&\s"'<>#]+)`)
)

// FindOTPSecretSpans locates all raw byte ranges [start, end) of otpauth:// secret
// and otpauth-migration:// data query values inside text.
func FindOTPSecretSpans(text string) [][2]int {
	uriMatches := reOTPURISpan.FindAllStringIndex(text, -1)
	if len(uriMatches) == 0 {
		return nil
	}
	var out [][2]int
	for _, um := range uriMatches {
		uStart, uEnd := um[0], um[1]
		sub := text[uStart:uEnd]
		for _, pm := range reOTPQuerySecret.FindAllStringSubmatchIndex(sub, -1) {
			if len(pm) >= 4 && pm[2] >= 0 && pm[3] > pm[2] {
				out = append(out, [2]int{uStart + pm[2], uStart + pm[3]})
			}
		}
	}
	return out
}

func replaceSpansWith(s string, spans [][2]int, replacement string) string {
	if len(spans) == 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	cursor := 0
	for _, sp := range spans {
		if sp[0] < cursor || sp[1] <= sp[0] || sp[1] > len(s) {
			continue
		}
		b.WriteString(s[cursor:sp[0]])
		b.WriteString(replacement)
		cursor = sp[1]
	}
	b.WriteString(s[cursor:])
	return b.String()
}

// RedactBarcodeSecrets masks raw Wi-Fi passwords and 2FA OTP secrets inside s
// for safe display on transient UI surfaces such as the Dynamic Island.
func RedactBarcodeSecrets(s string) string {
	if s == "" {
		return s
	}
	out := replaceSpansWith(s, FindWiFiPasswordSpans(s), "••••••")
	out = replaceSpansWith(out, FindOTPSecretSpans(out), "••••••")
	return out
}
