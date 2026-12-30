package core

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// PrivacyMaskSettings controls Myaoi's pre-send reversible privacy masker.
// By default Enabled, Secrets, and Personal are all true.
type PrivacyMaskSettings struct {
	Enabled  bool
	Secrets  bool
	Personal bool
	Words    []string
	Allow    []string
}

// PrivacyMaskItem describes one distinct sensitive value masked in a session.
// Original is strictly in-memory (json:"-") so it never serializes to disk.
type PrivacyMaskItem struct {
	Kind        string `json:"kind"`
	Placeholder string `json:"placeholder"`
	Preview     string `json:"preview,omitempty"`
	Original    string `json:"-"`
	CanAllow    bool   `json:"-"` // false for Vault secrets and PEM private keys
}

// PrivacyMaskPreview is the offline dry-run result shown in Settings › Advanced.
type PrivacyMaskPreview struct {
	Masked string
	Count  int
	Kinds  []string
	Items  []PrivacyMaskItem
}

// RedactedSpan represents one segment of text split around {{KIND_N}} placeholders.
type RedactedSpan struct {
	Text        string
	IsRedacted  bool
	Kind        string
	Index       string
	Placeholder string
}

const privacyMaskPromptNote = "Preserve all privacy placeholders formatted like {{KIND_N}} verbatim in your output without translating, altering, or removing them."

type maskSpan struct {
	start    int
	end      int
	kind     string
	kindRank int // higher wins when merging overlapping spans (secrets > PII > custom words)
	noAllow  bool
}

var (
	rePMPrivateKey         = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----[\s\S]+?-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	rePMPEMBegin           = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	rePMPEMHeaderLine      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*:\s+.*$`)
	rePMPEMBodyLine        = regexp.MustCompile(`^(?:[A-Za-z0-9+/=_-]{4,}|=[A-Za-z0-9+/]{4})$`)
	rePMAPIKeyPrefix       = regexp.MustCompile(`\b(?:sk-(?:proj-|svcacct-|ant-(?:api03|oat01|admin01)-|or-v1-|live-|test-)?[A-Za-z0-9_\-]{12,}|sk_(?:live|test)_[A-Za-z0-9]{12,}|pk_(?:live|test)_[A-Za-z0-9]{16,}|rk_(?:live|test)_[A-Za-z0-9]{16,}|whsec_[A-Za-z0-9_\-]{16,}|AIza[0-9A-Za-z\-_]{20,}|ya29\.[0-9A-Za-z\-_]{20,}|(?:AKIA|ASIA)[0-9A-Z]{16})\b`)
	rePMTokenPrefix        = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_\-]{16,}|npm_[A-Za-z0-9]{20,}|xox[baprs]-[0-9A-Za-z\-]{10,}|hf_[A-Za-z0-9]{20,})\b`)
	rePMJWT                = regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]{10,}\.eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\b`)
	rePMAuthHeader         = regexp.MustCompile(`(?i)(?:authorization|proxy-authorization)\s*:\s*(?:bearer|basic|token|api[-_]?key)\s+([^\s"',;]{8,})`)
	rePMBearer             = regexp.MustCompile(`(?i)\bbearer\s+([A-Za-z0-9._\-~+/]{12,}=*)`)
	rePMSecretAssignQuoted = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_])[A-Za-z0-9_]*?(api[-_]?key|secret(?:[-_]?access)?[-_]?key|access[-_]?token|refresh[-_]?token|client[-_]?secret|private[-_]?key|password|passwd|pwd)["']?\s*[:=]\s*(?:"([^"\r\n]{6,})"|'([^'\r\n]{6,})')`)
	rePMSecretAssign       = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_])[A-Za-z0-9_]*?(api[-_]?key|secret(?:[-_]?access)?[-_]?key|access[-_]?token|refresh[-_]?token|client[-_]?secret|private[-_]?key|password|passwd|pwd)["']?\s*[:=]\s*["']?([^\s"',\]]{6,})`)
	rePMProsePasswordEN    = regexp.MustCompile(`(?i)\b(?:password|passwd|passphrase)\s+(?:is\s+|as\s+)?["']?([^\s"',\]]{6,})["']?`)
	rePMProsePasswordZH    = regexp.MustCompile(`(?:密码|口令)\s*(?:为|是|：|:)\s*["'「『]?([A-Za-z0-9!@#$%^&*_\-+=.?~/()]{6,})`)
	rePMURLPassword        = regexp.MustCompile(`(?i)\b(?:postgres(?:ql)?|mysql|mariadb|mongodb(?:\+srv)?|redis|rediss|amqp|amqps|mssql|ftp|sftp|https?)://[^/\s:@]+:([^\s/]{3,})@[A-Za-z0-9.\-\[\]:]+`)
	rePMFuncCall           = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*\([^\r\n]*\)$`)
	rePMSSHRemotePath      = regexp.MustCompile(`^(?:~|[A-Za-z0-9_.~-]+/)`)
	rePMVersionCtx         = regexp.MustCompile(`(?i)\b(?:version|ver\.?|release|build|section|chapter|clause|article|table|figure|fig\.?)\b`)

	rePMEmail         = regexp.MustCompile(`\b([A-Za-z0-9._%+\-]+)@([A-Za-z0-9.\-]+\.[A-Za-z]{2,24})\b`)
	rePMCNMobile      = regexp.MustCompile(`(?:\+?86[\s\-]?)?1[3-9]\d[\s\-]?\d{4}[\s\-]?\d{4}`)
	rePMIntlPhone     = regexp.MustCompile(`\+[1-9]\d{0,2}[\s\-](?:\(?\d{2,4}\)?[\s\-])?\d{3,4}[\s\-]\d{3,4}`)
	rePMCNIDCard      = regexp.MustCompile(`[1-9]\d{5}(?:19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])\d{3}[\dXx]`)
	rePMBankCard      = regexp.MustCompile(`3[47]\d{2}[\s\-]?\d{6}[\s\-]?\d{5}|[2-6]\d{3}(?:[\s\-]?\d{4}){2,3}(?:[\s\-]?\d{1,3})?`)
	rePMUSSSN         = regexp.MustCompile(`\d{3}-\d{2}-\d{4}`)
	rePMIPv4          = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	rePMCNAddress     = regexp.MustCompile(`(?:(?:北京|天津|上海|重庆|河北|山西|辽宁|吉林|黑龙江|江苏|浙江|安徽|福建|江西|山东|河南|湖北|湖南|广东|海南|四川|贵州|云南|陕西|甘肃|青海|台湾|内蒙古|广西|西藏|宁夏|新疆|香港|澳门|深圳|广州|杭州|成都|南京|武汉|西安|苏州|长沙|青岛|厦门|大连|宁波|无锡|合肥|郑州|福州|济南|昆明|沈阳|哈尔滨|长春|石家庄|太原|南昌|贵阳|南宁|海口|兰州|银川|西宁|呼和浩特|乌鲁木齐|拉萨|珠海|佛山|东莞|中山|惠州)(?:省|市|自治区|特别行政区)?)(?:\p{Han}{1,8}(?:市|区|县|镇|乡|街道|新区|开发区))*[\p{Han}A-Za-z0-9\-]{1,24}(?:大街|大道|路|街|巷|弄|胡同|道|园区|社区|村|广场|大厦|中心|小区|花园|公寓|写字楼)(?:[\p{Han}A-Za-z0-9\-]{0,20}(?:号院?|号楼|栋|幢|座|单元|层|楼|室|房|铺))+`)
	rePMLabeledNameZH = regexp.MustCompile(`(?:姓名|联系人|收件人|持卡人|法人|客户姓名)\s*(?:为|是|：|:)\s*([\p{Han}]{2,4}|[A-Z][a-z]+(?:\s+[A-Z][a-z]+){0,2})`)
	rePMLabeledNameEN = regexp.MustCompile(`(?i:\b(?:full\s+name|contact\s+name|recipient|cardholder|name))\s*[:=]\s*([A-Z][a-z]+(?:\s+[A-Z][a-z]+){0,2})`)
	rePlaceholderID   = regexp.MustCompile(`\{\{([A-Z0-9_]+)_(\d+)\}\}`)
	reTolerantPH      = regexp.MustCompile(`(?i)(?:\{\{|｛｛)\s*([A-Za-z0-9_]+)_(\d+)\s*(?:\}\}|｝｝)`)
)

var pmIgnoredSecretValues = map[string]struct{}{
	"your_api_key": {}, "your-api-key": {}, "api_key_here": {}, "your_token": {},
	"changeme": {}, "change_me": {}, "example": {}, "placeholder": {},
	"password": {}, "passwd": {}, "secret": {}, "token": {},
	"xxxxxx": {}, "******": {}, "true": {}, "false": {}, "null": {}, "none": {}, "empty": {},
}

var pmCodeExprPrefixes = []string{
	"os.", "env.", "process.", "settings.", "config.", "cfg.", "req.", "ctx.", "self.", "this.", "vault.",
}

func kindSecurityRank(kind string) int {
	switch kind {
	case "PRIVATE_KEY":
		return 100
	case "API_KEY":
		return 95
	case "TOKEN":
		return 90
	case "PASSWORD":
		return 85
	case "ID_CARD":
		return 75
	case "BANK_CARD":
		return 72
	case "EMAIL":
		return 70
	case "IP":
		return 69
	case "PHONE":
		return 68
	case "ADDRESS":
		return 66
	case "NAME":
		return 62
	case "WORD":
		return 60
	default:
		return 50
	}
}

func isSecretPrivacyKind(kind string) bool {
	switch kind {
	case "API_KEY", "TOKEN", "PASSWORD", "PRIVATE_KEY":
		return true
	default:
		return false
	}
}

func isPlaceholderSecretValue(v string) bool {
	trimmed := strings.Trim(v, `"'`)
	low := strings.ToLower(trimmed)
	if _, ok := pmIgnoredSecretValues[low]; ok {
		return true
	}
	if strings.HasPrefix(low, "{{") && strings.HasSuffix(low, "}}") {
		return true
	}
	if strings.HasPrefix(low, "<") && strings.HasSuffix(low, ">") {
		return true
	}
	if strings.HasPrefix(low, "${") && strings.HasSuffix(low, "}") {
		return true
	}
	if rePMFuncCall.MatchString(trimmed) {
		return true
	}
	for _, pref := range pmCodeExprPrefixes {
		if strings.HasPrefix(low, pref) {
			return true
		}
	}
	if len(low) > 0 {
		first := low[0]
		allSame := true
		for i := 1; i < len(low); i++ {
			if low[i] != first {
				allSame = false
				break
			}
		}
		if allSame {
			return true
		}
	}
	return false
}

func isLikelyRealSKKey(v string) bool {
	// Structured prefixes are always treated as real keys.
	for _, pref := range []string{"sk-proj-", "sk-svcacct-", "sk-ant-", "sk-or-v1-", "sk-live-", "sk-test-", "sk_live_", "sk_test_"} {
		if strings.HasPrefix(v, pref) {
			return true
		}
	}
	if !strings.HasPrefix(v, "sk-") {
		return true
	}
	// Bare sk-... keys require at least one digit or uppercase letter so pure
	// lowercase kebab-case CSS classes like "sk-loading-spinner-container" do not match.
	tail := v[3:]
	for i := 0; i < len(tail); i++ {
		b := tail[i]
		if (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') {
			return true
		}
	}
	return false
}

func trimTrailingSentencePunct(v string) (string, int) {
	origLen := len(v)
	for len(v) > 0 {
		r, sz := utf8.DecodeLastRuneInString(v)
		switch r {
		case '.', ',', ';', ']', '"', '\'', '。', '，', '；', '）', '」', '』':
			v = v[:len(v)-sz]
		case ')':
			// Only trim trailing ')' if it is unmatched (not part of Pa(ss)w0rd!).
			if strings.Count(v, ")") > strings.Count(v, "(") {
				v = v[:len(v)-sz]
			} else {
				return v, origLen - len(v)
			}
		default:
			return v, origLen - len(v)
		}
	}
	return v, origLen - len(v)
}

func findTruncatedPEMSpans(text string, fullPEMs [][]int) [][]int {
	begins := rePMPEMBegin.FindAllStringIndex(text, -1)
	if len(begins) == 0 {
		return nil
	}
	var out [][]int
	for _, b := range begins {
		covered := false
		for _, fp := range fullPEMs {
			if b[0] >= fp[0] && b[0] < fp[1] {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		// Consume header lines (e.g. Proc-Type, DEK-Info, Version), optional blank
		// separator line(s) between headers and armored body, and base64 body lines.
		end := b[1]
		pos := b[1]
		seenBody := false
		for pos < len(text) {
			nl := strings.IndexByte(text[pos:], '\n')
			var lineEnd int
			if nl < 0 {
				lineEnd = len(text)
			} else {
				lineEnd = pos + nl + 1
			}
			line := strings.TrimRight(text[pos:lineEnd], "\r\n")
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				if seenBody {
					// Blank line after armored body ends the truncated block.
					break
				}
				// Blank line right after BEGIN or PEM/PGP headers separates headers from body.
				pos = lineEnd
				continue
			}
			if !seenBody && rePMPEMHeaderLine.MatchString(trimmed) {
				end = pos + len(line)
				pos = lineEnd
				continue
			}
			if rePMPEMBodyLine.MatchString(trimmed) {
				seenBody = true
				end = pos + len(line)
				pos = lineEnd
				continue
			}
			break
		}
		out = append(out, []int{b[0], end})
	}
	return out
}

func isUnlikelyChineseName(name string) bool {
	for _, stop := range []string{"我们", "你们", "他们", "她们", "大家", "同事", "客户", "本人", "自己", "公司", "部门", "人员", "先生", "女士", "经理", "老师"} {
		if strings.Contains(name, stop) {
			return true
		}
	}
	return false
}

func isLikelyProsePassword(v string) bool {
	if len(v) < 6 || isPlaceholderSecretValue(v) {
		return false
	}
	hasLower, hasUpper, hasDigit, hasSym := false, false, false, false
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c >= 'a' && c <= 'z':
			hasLower = true
		case c >= 'A' && c <= 'Z':
			hasUpper = true
		case c >= '0' && c <= '9':
			hasDigit = true
		case strings.ContainsRune("!@#$%^&*_-+=.?~", rune(c)):
			hasSym = true
		}
	}
	classes := 0
	for _, ok := range []bool{hasLower, hasUpper, hasDigit, hasSym} {
		if ok {
			classes++
		}
	}
	return (hasDigit || hasSym) && classes >= 2
}

func validChineseIDCardDateOnly(id string) bool {
	if len(id) != 18 {
		return false
	}
	prov, err0 := strconv.Atoi(id[0:2])
	year, err1 := strconv.Atoi(id[6:10])
	month, err2 := strconv.Atoi(id[10:12])
	day, err3 := strconv.Atoi(id[12:14])
	if err0 != nil || err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	if prov < 11 || prov > 82 || year < 1900 || year > 2099 {
		return false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return t.Year() == year && int(t.Month()) == month && t.Day() == day
}

func hasIDCardContext(text string, start int) bool {
	lo := max(0, start-24)
	for lo < start && !utf8.RuneStart(text[lo]) {
		lo++
	}
	ctx := strings.ToLower(text[lo:start])
	for _, kw := range []string{"身份证", "证件号", "身份号", "id card", "id number", "national id"} {
		if strings.Contains(ctx, kw) {
			return true
		}
	}
	return false
}

func hasBankCardContext(text string, start, end int) bool {
	lo := max(0, start-24)
	for lo < start && !utf8.RuneStart(text[lo]) {
		lo++
	}
	hi := min(len(text), end+28)
	for hi < len(text) && !utf8.RuneStart(text[hi]) {
		hi++
	}
	win := strings.ToLower(text[lo:start] + " " + text[end:hi])
	for _, kw := range []string{"银行", "卡号", "储蓄卡", "信用卡", "借记卡", "尾号", "账户", "账号", "bank", "card", "account", "iban", "debit", "credit"} {
		if strings.Contains(win, kw) {
			return true
		}
	}
	return false
}

func validMaskIPv4(text string, start, end int) bool {
	if start > 0 {
		prev := text[start-1]
		if prev == 'v' || prev == 'V' || prev == '.' || isASCIIDigit(prev) {
			return false
		}
		// Reject User-Agent / product versions like Chrome/120.0.0.0 while keeping URLs like http://192.168.1.1.
		if prev == '/' && !(start >= 3 && text[start-3:start] == "://") {
			return false
		}
	}
	if end+1 < len(text) && text[end] == '.' && isASCIIDigit(text[end+1]) {
		return false
	}
	ip := text[start:end]
	parts := strings.Split(ip, ".")
	if len(parts) != 4 {
		return false
	}
	var oct [4]int
	for i, p := range parts {
		if len(p) == 0 || (len(p) > 1 && p[0] == '0') {
			return false
		}
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 || v > 255 {
			return false
		}
		oct[i] = v
	}
	// Skip unspecified, loopback, broadcast/multicast, and well-known public DNS.
	if oct[0] == 0 || oct[0] == 127 || oct[0] >= 224 {
		return false
	}
	switch ip {
	case "1.1.1.1", "1.0.0.1", "8.8.8.8", "8.8.4.4", "9.9.9.9":
		return false
	}
	// Always mask RFC1918 private IPs and CGNAT/Tailscale (100.64.0.0/10).
	if oct[0] == 10 ||
		(oct[0] == 172 && oct[1] >= 16 && oct[1] <= 31) ||
		(oct[0] == 192 && oct[1] == 168) ||
		(oct[0] == 100 && oct[1] >= 64 && oct[1] <= 127) {
		return true
	}
	// For public IPv4s, reject software version / document section contexts using word boundaries
	// (so "server 47.113.147.165" is never confused with "ver ").
	lo := max(0, start-20)
	for lo < start && !utf8.RuneStart(text[lo]) {
		lo++
	}
	pref := strings.ToLower(text[lo:start])
	if rePMVersionCtx.MatchString(pref) {
		return false
	}
	if oct[0] >= 11 {
		return true
	}
	for _, kw := range []string{"ip", "host", "server", "ssh", "://", "@", "地址", "服务器", "节点"} {
		if strings.Contains(pref, kw) {
			return true
		}
	}
	return false
}

func validChineseAddress(s string) bool {
	if utf8.RuneCountInString(s) < 8 {
		return false
	}
	hasAdmin := strings.ContainsAny(s, "省市区县")
	hasStreet := strings.ContainsAny(s, "路街道巷弄村") ||
		strings.Contains(s, "胡同") || strings.Contains(s, "大厦") ||
		strings.Contains(s, "小区") || strings.Contains(s, "广场") ||
		strings.Contains(s, "园区") || strings.Contains(s, "中心") ||
		strings.Contains(s, "花园") || strings.Contains(s, "公寓")
	hasNumber := strings.ContainsAny(s, "号室层楼栋幢座铺") || strings.Contains(s, "单元")
	return hasAdmin && hasStreet && hasNumber
}

func allSameByte(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] != s[0] {
			return false
		}
	}
	return true
}

func isASCIIWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func hasNonWordBoundaries(s string, start, end int) bool {
	if start > 0 && isASCIIWordByte(s[start-1]) {
		return false
	}
	if end < len(s) && isASCIIWordByte(s[end]) {
		return false
	}
	return true
}

// hasNonNumberBoundaries rejects matches embedded in words, numbers, or
// version/decimal strings (e.g. 1.13800138000 or 13800138000.5), while
// permitting trailing sentence-ending periods (e.g. "Call 13800138000.").
func hasNonNumberBoundaries(s string, start, end int) bool {
	if !hasNonWordBoundaries(s, start, end) {
		return false
	}
	if start > 1 && s[start-1] == '.' && isASCIIDigit(s[start-2]) {
		return false
	}
	if end+1 < len(s) && s[end] == '.' && isASCIIDigit(s[end+1]) {
		return false
	}
	return true
}

func hasNonDashWordBoundaries(s string, start, end int) bool {
	if !hasNonNumberBoundaries(s, start, end) {
		return false
	}
	if start > 0 && s[start-1] == '-' {
		return false
	}
	if end < len(s) && s[end] == '-' {
		return false
	}
	return true
}

func asciiLowerBytes(s string) string {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	return string(b)
}

func digitsOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// validChineseIDCard validates an 18-digit PRC Resident ID card using the
// GB 11643-1999 ISO 7064 MOD 11-2 checksum and calendar date verification.
func validChineseIDCard(id string) bool {
	if len(id) != 18 {
		return false
	}
	year, err1 := strconv.Atoi(id[6:10])
	month, err2 := strconv.Atoi(id[10:12])
	day, err3 := strconv.Atoi(id[12:14])
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return false
	}
	weights := [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	checkChars := "10X98765432"
	sum := 0
	for i := range 17 {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
		sum += int(id[i]-'0') * weights[i]
	}
	want := checkChars[sum%11]
	got := id[17]
	if got == 'x' {
		got = 'X'
	}
	return got == want
}

// validLuhn checks a 13-19 digit bank/credit card number with the Luhn algorithm.
func validLuhn(digits string) bool {
	if len(digits) < 13 || len(digits) > 19 {
		return false
	}
	allSame := true
	for i := 1; i < len(digits); i++ {
		if digits[i] != digits[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return false
	}
	sum := 0
	double := false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if d < 0 || d > 9 {
			return false
		}
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

func validUSSSN(s string) bool {
	if len(s) != 11 || s[3] != '-' || s[6] != '-' {
		return false
	}
	area, err1 := strconv.Atoi(s[0:3])
	group, err2 := strconv.Atoi(s[4:6])
	serial, err3 := strconv.Atoi(s[7:11])
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	if area == 0 || area == 666 || area >= 900 || group == 0 || serial == 0 {
		return false
	}
	return true
}

func isPureASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func privacyItemPreview(kind, orig string) string {
	orig = strings.TrimSpace(orig)
	switch kind {
	case "PRIVATE_KEY":
		return "-----BEGIN … PRIVATE KEY-----"
	case "API_KEY", "TOKEN", "PASSWORD":
		if len(orig) >= 14 {
			return orig[:7] + "•••" + orig[len(orig)-3:]
		}
		if len(orig) >= 6 {
			return orig[:2] + "••••" + orig[len(orig)-1:]
		}
		return "••••••"
	case "PHONE":
		if len(orig) >= 11 {
			return orig[:3] + "****" + orig[len(orig)-4:]
		}
		return orig
	case "ID_CARD", "BANK_CARD":
		if len(orig) >= 10 {
			return orig[:4] + "••••" + orig[len(orig)-4:]
		}
		return "••••••"
	case "IP":
		if parts := strings.Split(orig, "."); len(parts) == 4 {
			return parts[0] + "." + parts[1] + ".*." + parts[3]
		}
		return "•••"
	case "ADDRESS":
		runes := []rune(orig)
		if len(runes) >= 9 {
			return string(runes[:4]) + "•••" + string(runes[len(runes)-3:])
		}
		return "•••"
	case "NAME":
		runes := []rune(orig)
		if len(runes) >= 2 {
			if isPureASCII(orig) {
				return string(runes[:1]) + "***"
			}
			return string(runes[:1]) + "*"
		}
		return "*"
	default:
		runes := []rune(orig)
		if len(runes) > 32 {
			return string(runes[:29]) + "…"
		}
		return orig
	}
}

type privacyMaskSession struct {
	settings     PrivacyMaskSettings
	knownSecrets []string
	words        []string
	allowSet     map[string]struct{}

	valToPH  map[string]string
	phToVal  map[string]string
	keyToVal map[string]string // uppercase "KIND_N" -> original value for tolerant unmask
	counts   map[string]int
	items    []PrivacyMaskItem
	existing map[string]struct{}
}

func newPrivacyMaskSession(settings PrivacyMaskSettings, knownSecrets []string) *privacyMaskSession {
	allowSet := make(map[string]struct{}, len(settings.Allow))
	for _, a := range settings.Allow {
		if t := strings.TrimSpace(a); t != "" {
			allowSet[strings.ToLower(t)] = struct{}{}
		}
	}
	words := make([]string, 0, len(settings.Words))
	seenW := map[string]struct{}{}
	for _, w := range settings.Words {
		w = strings.TrimSpace(w)
		if w == "" {
			continue
		}
		low := strings.ToLower(w)
		if _, ok := seenW[low]; ok {
			continue
		}
		seenW[low] = struct{}{}
		words = append(words, w)
	}
	slices.SortFunc(words, func(a, b string) int {
		if c := cmp.Compare(len(b), len(a)); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})
	return &privacyMaskSession{
		settings:     settings,
		knownSecrets: prepareKnownSecrets(knownSecrets),
		words:        words,
		allowSet:     allowSet,
		valToPH:      map[string]string{},
		phToVal:      map[string]string{},
		keyToVal:     map[string]string{},
		counts:       map[string]int{},
		existing:     map[string]struct{}{},
	}
}

func (s *privacyMaskSession) isAllowed(val string, noAllow bool) bool {
	if noAllow || len(s.allowSet) == 0 {
		return false
	}
	_, ok := s.allowSet[strings.ToLower(strings.TrimSpace(val))]
	return ok
}

// Preseed registers existing Original -> Placeholder mappings from a live
// engine session so history persistence reuses the exact same placeholder IDs.
func (s *privacyMaskSession) Preseed(items []PrivacyMaskItem) {
	for _, it := range items {
		if it.Original == "" || it.Placeholder == "" || it.Kind == "" {
			continue
		}
		if _, exists := s.valToPH[it.Original]; exists {
			continue
		}
		s.valToPH[it.Original] = it.Placeholder
		s.phToVal[it.Placeholder] = it.Original
		if m := rePlaceholderID.FindStringSubmatch(it.Placeholder); len(m) == 3 {
			key := strings.ToUpper(m[1] + "_" + m[2])
			s.keyToVal[key] = it.Original
			if n, err := strconv.Atoi(m[2]); err == nil && n > s.counts[m[1]] {
				s.counts[m[1]] = n
			}
		}
		s.items = append(s.items, it)
	}
}

func (s *privacyMaskSession) placeholderFor(kind, val string, noAllow bool) string {
	if ph, ok := s.valToPH[val]; ok {
		return ph
	}
	for {
		s.counts[kind]++
		key := fmt.Sprintf("%s_%d", kind, s.counts[kind])
		ph := "{{" + key + "}}"
		if _, taken := s.existing[ph]; taken {
			continue
		}
		if _, used := s.phToVal[ph]; used {
			continue
		}
		s.valToPH[val] = ph
		s.phToVal[ph] = val
		s.keyToVal[strings.ToUpper(key)] = val
		s.items = append(s.items, PrivacyMaskItem{
			Kind:        kind,
			Placeholder: ph,
			Preview:     privacyItemPreview(kind, val),
			Original:    val,
			CanAllow:    !noAllow && !isSecretPrivacyKind(kind),
		})
		return ph
	}
}

// Mask replaces all detected sensitive spans in text with deterministic
// reversible placeholders and returns the masked text and the total distinct
// sensitive items tracked by this session.
func (s *privacyMaskSession) Mask(text string) (string, int) {
	if !s.settings.Enabled || text == "" {
		return text, s.Count()
	}
	if !s.settings.Secrets && !s.settings.Personal && len(s.words) == 0 {
		return text, s.Count()
	}

	// Register pre-existing placeholders (normalized across case/spaces/fullwidth
	// braces) so user templates like {{ email_1 }} are never clobbered.
	for _, m := range reTolerantPH.FindAllStringSubmatch(text, -1) {
		if len(m) >= 3 {
			norm := "{{" + strings.ToUpper(m[1]+"_"+m[2]) + "}}"
			s.existing[norm] = struct{}{}
		}
	}

	var spans []maskSpan
	var allowedRanges [][2]int
	add := func(start, end int, kind string, noAllow bool) {
		if start < 0 || end <= start || end > len(text) {
			return
		}
		if isSecretPrivacyKind(kind) {
			noAllow = true
		}
		val := text[start:end]
		if s.isAllowed(val, noAllow) {
			allowedRanges = append(allowedRanges, [2]int{start, end})
			return
		}
		spans = append(spans, maskSpan{
			start:    start,
			end:      end,
			kind:     kind,
			kindRank: kindSecurityRank(kind),
			noAllow:  noAllow,
		})
	}

	// 1. Custom masked words.
	if len(s.words) > 0 {
		asciiLowerText := asciiLowerBytes(text)
		for _, w := range s.words {
			ascii := isPureASCII(w)
			needle := w
			hay := text
			if ascii {
				needle = asciiLowerBytes(w)
				hay = asciiLowerText
			}
			for off := 0; off < len(hay); {
				idx := strings.Index(hay[off:], needle)
				if idx < 0 {
					break
				}
				st := off + idx
				en := st + len(needle)
				if !ascii || hasNonWordBoundaries(text, st, en) {
					add(st, en, "WORD", false)
				}
				off = st + max(1, len(needle))
			}
		}
	}

	// 2. Secrets (Vault secrets, PEM/PGP blocks, API keys, tokens, JWT, headers, assignments, URLs).
	if s.settings.Secrets {
		for _, secret := range s.knownSecrets {
			for off := 0; off < len(text); {
				idx := strings.Index(text[off:], secret)
				if idx < 0 {
					break
				}
				st := off + idx
				en := st + len(secret)
				add(st, en, "API_KEY", true)
				off = en
			}
		}
		fullPEMs := rePMPrivateKey.FindAllStringIndex(text, -1)
		for _, m := range fullPEMs {
			add(m[0], m[1], "PRIVATE_KEY", true)
		}
		for _, m := range findTruncatedPEMSpans(text, fullPEMs) {
			add(m[0], m[1], "PRIVATE_KEY", true)
		}
		for _, m := range rePMAPIKeyPrefix.FindAllStringIndex(text, -1) {
			if isLikelyRealSKKey(text[m[0]:m[1]]) {
				add(m[0], m[1], "API_KEY", false)
			}
		}
		for _, m := range rePMTokenPrefix.FindAllStringIndex(text, -1) {
			add(m[0], m[1], "TOKEN", false)
		}
		for _, m := range rePMJWT.FindAllStringIndex(text, -1) {
			add(m[0], m[1], "TOKEN", false)
		}
		for _, m := range rePMAuthHeader.FindAllStringSubmatchIndex(text, -1) {
			if len(m) >= 4 && m[2] >= 0 && !isPlaceholderSecretValue(text[m[2]:m[3]]) {
				add(m[2], m[3], "TOKEN", false)
			}
		}
		for _, m := range rePMBearer.FindAllStringSubmatchIndex(text, -1) {
			if len(m) >= 4 && m[2] >= 0 && !isPlaceholderSecretValue(text[m[2]:m[3]]) {
				add(m[2], m[3], "TOKEN", false)
			}
		}
		for _, sp := range FindWiFiPasswordSpans(text) {
			add(sp[0], sp[1], "PASSWORD", true)
		}
		for _, sp := range FindOTPSecretSpans(text) {
			add(sp[0], sp[1], "TOKEN", true)
		}
		for _, m := range rePMURLPassword.FindAllStringSubmatchIndex(text, -1) {
			if len(m) >= 4 && m[2] >= 0 && !isPlaceholderSecretValue(text[m[2]:m[3]]) {
				add(m[2], m[3], "PASSWORD", false)
			}
		}
		secretAssignKind := func(keyName string) string {
			k := strings.ToLower(keyName)
			if strings.Contains(k, "pass") || k == "pwd" {
				return "PASSWORD"
			}
			if strings.Contains(k, "token") {
				return "TOKEN"
			}
			return "API_KEY"
		}
		isPwdPath := func(keyName, val string) bool {
			if !strings.EqualFold(keyName, "pwd") {
				return false
			}
			return strings.HasPrefix(val, "/") || strings.HasPrefix(val, "./") || strings.HasPrefix(val, "~/")
		}
		for _, m := range rePMSecretAssignQuoted.FindAllStringSubmatchIndex(text, -1) {
			if len(m) < 8 {
				continue
			}
			valStart, valEnd := m[4], m[5]
			if valStart < 0 {
				valStart, valEnd = m[6], m[7]
			}
			if valStart < 0 {
				continue
			}
			val := text[valStart:valEnd]
			keyName := text[m[2]:m[3]]
			if isPlaceholderSecretValue(val) || isPwdPath(keyName, val) {
				continue
			}
			add(valStart, valEnd, secretAssignKind(keyName), true)
		}
		for _, m := range rePMSecretAssign.FindAllStringSubmatchIndex(text, -1) {
			if len(m) >= 6 && m[4] >= 0 {
				valStart, valEnd := m[4], m[5]
				val := text[valStart:valEnd]
				if isPlaceholderSecretValue(val) {
					continue
				}
				// Trim trailing JSON object closing brace '}' and unmatched sentence punct.
				for valEnd > valStart && text[valEnd-1] == '}' {
					valEnd--
				}
				val, trimmed := trimTrailingSentencePunct(text[valStart:valEnd])
				valEnd -= trimmed
				keyName := text[m[2]:m[3]]
				if len(val) < 6 || isPlaceholderSecretValue(val) || isPwdPath(keyName, val) {
					continue
				}
				add(valStart, valEnd, secretAssignKind(keyName), true)
			}
		}
		for _, m := range rePMProsePasswordEN.FindAllStringSubmatchIndex(text, -1) {
			if len(m) >= 4 && m[2] >= 0 {
				val, trimmed := trimTrailingSentencePunct(text[m[2]:m[3]])
				if isLikelyProsePassword(val) {
					add(m[2], m[3]-trimmed, "PASSWORD", false)
				}
			}
		}
		for _, m := range rePMProsePasswordZH.FindAllStringSubmatchIndex(text, -1) {
			if len(m) >= 4 && m[2] >= 0 {
				val, trimmed := trimTrailingSentencePunct(text[m[2]:m[3]])
				if len(val) >= 6 && !isPlaceholderSecretValue(val) {
					add(m[2], m[3]-trimmed, "PASSWORD", false)
				}
			}
		}
	}

	// 3. Personal Data / PII (with strict anti-false-positive validators).
	if s.settings.Personal {
		for _, m := range rePMEmail.FindAllStringSubmatchIndex(text, -1) {
			if len(m) < 6 {
				continue
			}
			localPart := strings.ToLower(text[m[2]:m[3]])
			// Skip SSH git remotes like git@github.com:org/repo (only when ':' is followed by a remote path).
			if localPart == "git" || (m[1] < len(text) && text[m[1]] == ':' && rePMSSHRemotePath.MatchString(text[m[1]+1:])) {
				continue
			}
			add(m[0], m[1], "EMAIL", false)
		}
		for _, m := range rePMCNIDCard.FindAllStringIndex(text, -1) {
			val := text[m[0]:m[1]]
			if hasNonNumberBoundaries(text, m[0], m[1]) &&
				(validChineseIDCard(val) || (validChineseIDCardDateOnly(val) && hasIDCardContext(text, m[0]))) {
				add(m[0], m[1], "ID_CARD", false)
			}
		}
		for _, m := range rePMBankCard.FindAllStringIndex(text, -1) {
			if !hasNonNumberBoundaries(text, m[0], m[1]) {
				continue
			}
			d := digitsOnly(text[m[0]:m[1]])
			if validLuhn(d) || (len(d) >= 16 && len(d) <= 19 && !allSameByte(d) && hasBankCardContext(text, m[0], m[1])) {
				add(m[0], m[1], "BANK_CARD", false)
			}
		}
		for _, m := range rePMUSSSN.FindAllStringIndex(text, -1) {
			if hasNonDashWordBoundaries(text, m[0], m[1]) && validUSSSN(text[m[0]:m[1]]) {
				add(m[0], m[1], "ID_CARD", false)
			}
		}
		for _, m := range rePMCNMobile.FindAllStringIndex(text, -1) {
			if hasNonNumberBoundaries(text, m[0], m[1]) {
				add(m[0], m[1], "PHONE", false)
			}
		}
		for _, m := range rePMIntlPhone.FindAllStringIndex(text, -1) {
			if hasNonNumberBoundaries(text, m[0], m[1]) {
				d := digitsOnly(text[m[0]:m[1]])
				if len(d) >= 10 && len(d) <= 15 {
					add(m[0], m[1], "PHONE", false)
				}
			}
		}
		for _, m := range rePMIPv4.FindAllStringIndex(text, -1) {
			if validMaskIPv4(text, m[0], m[1]) {
				add(m[0], m[1], "IP", false)
			}
		}
		for _, m := range rePMCNAddress.FindAllStringIndex(text, -1) {
			if validChineseAddress(text[m[0]:m[1]]) {
				add(m[0], m[1], "ADDRESS", false)
			}
		}
		for _, m := range rePMLabeledNameZH.FindAllStringSubmatchIndex(text, -1) {
			if len(m) >= 4 && m[2] >= 0 {
				name := text[m[2]:m[3]]
				if !isUnlikelyChineseName(name) {
					add(m[2], m[3], "NAME", false)
				}
			}
		}
		for _, m := range rePMLabeledNameEN.FindAllStringSubmatchIndex(text, -1) {
			if len(m) >= 4 && m[2] >= 0 {
				add(m[2], m[3], "NAME", false)
			}
		}
	}

	// Drop custom WORD spans that fall entirely inside an explicitly allowlisted
	// range (e.g. allowlisting john@acme.com protects "acme" inside it).
	if len(allowedRanges) > 0 && len(spans) > 0 {
		filtered := spans[:0]
		for _, sp := range spans {
			if sp.kind == "WORD" {
				insideAllowed := false
				for _, ar := range allowedRanges {
					if sp.start >= ar[0] && sp.end <= ar[1] {
						insideAllowed = true
						break
					}
				}
				if insideAllowed {
					continue
				}
			}
			filtered = append(filtered, sp)
		}
		spans = filtered
	}

	if len(spans) == 0 {
		return text, s.Count()
	}

	// Merge overlapping spans into their union so a shorter custom word or
	// substring inside a secret/email/PEM NEVER leaks the rest of the secret.
	slices.SortFunc(spans, func(a, b maskSpan) int {
		if c := cmp.Compare(a.start, b.start); c != 0 {
			return c
		}
		return cmp.Compare(b.end, a.end)
	})
	merged := make([]maskSpan, 0, len(spans))
	for _, sp := range spans {
		if len(merged) == 0 || sp.start >= merged[len(merged)-1].end {
			merged = append(merged, sp)
			continue
		}
		last := &merged[len(merged)-1]
		if sp.end > last.end {
			last.end = sp.end
		}
		if sp.kindRank > last.kindRank {
			last.kind = sp.kind
			last.kindRank = sp.kindRank
		}
		if sp.noAllow {
			last.noAllow = true
		}
	}

	var b strings.Builder
	b.Grow(len(text))
	pos := 0
	for _, sp := range merged {
		if sp.start < pos {
			continue
		}
		b.WriteString(text[pos:sp.start])
		ph := s.placeholderFor(sp.kind, text[sp.start:sp.end], sp.noAllow)
		b.WriteString(ph)
		pos = sp.end
	}
	b.WriteString(text[pos:])
	return b.String(), s.Count()
}

func (s *privacyMaskSession) Count() int { return len(s.items) }

func (s *privacyMaskSession) Items() []PrivacyMaskItem {
	if len(s.items) == 0 {
		return nil
	}
	return append([]PrivacyMaskItem(nil), s.items...)
}

func (s *privacyMaskSession) KindCounts() map[string]int {
	if len(s.items) == 0 {
		return nil
	}
	out := make(map[string]int)
	for _, it := range s.items {
		out[it.Kind]++
	}
	return out
}

func (s *privacyMaskSession) Kinds() []string {
	if len(s.items) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(s.items))
	for _, h := range s.items {
		if _, ok := seen[h.Kind]; !ok {
			seen[h.Kind] = struct{}{}
			out = append(out, h.Kind)
		}
	}
	return out
}

func replaceTolerantPlaceholders(text string, keyToVal map[string]string) string {
	if len(keyToVal) == 0 {
		return text
	}
	if !strings.Contains(text, "{{") && !strings.Contains(text, "｛｛") {
		return text
	}
	return reTolerantPH.ReplaceAllStringFunc(text, func(match string) string {
		sub := reTolerantPH.FindStringSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		key := strings.ToUpper(sub[1] + "_" + sub[2])
		if orig, ok := keyToVal[key]; ok {
			return orig
		}
		return match
	})
}

// Unmask replaces all session placeholders (including tolerant whitespace,
// case, or fullwidth-brace variants) back to their original values.
func (s *privacyMaskSession) Unmask(text string) string {
	if len(s.phToVal) == 0 {
		return text
	}
	if strings.Contains(text, "{{") {
		for ph, orig := range s.phToVal {
			if strings.Contains(text, ph) {
				text = strings.ReplaceAll(text, ph, orig)
			}
		}
	}
	return replaceTolerantPlaceholders(text, s.keyToVal)
}

// privacyStreamUnmasker incrementally restores placeholders across streamed
// LLM text deltas without dropping characters, splitting UTF-8 sequences, or
// double-restoring already-unmasked original values.
type privacyStreamUnmasker struct {
	phToVal  map[string]string
	keyToVal map[string]string
	maxLen   int
	pending  string
}

func (s *privacyMaskSession) NewStreamUnmasker() *privacyStreamUnmasker {
	m := make(map[string]string, len(s.phToVal))
	km := make(map[string]string, len(s.keyToVal))
	maxLen := 0
	for ph, val := range s.phToVal {
		m[ph] = val
		// Allow extra bytes for tolerant spaces and 3-byte UTF-8 fullwidth braces.
		if len(ph)+16 > maxLen {
			maxLen = len(ph) + 16
		}
	}
	for k, val := range s.keyToVal {
		km[k] = val
	}
	return &privacyStreamUnmasker{phToVal: m, keyToVal: km, maxLen: maxLen}
}

func (u *privacyStreamUnmasker) replaceComplete(s string) string {
	if len(u.phToVal) == 0 {
		return s
	}
	if strings.Contains(s, "{{") {
		for ph, val := range u.phToVal {
			if strings.Contains(s, ph) {
				s = strings.ReplaceAll(s, ph, val)
			}
		}
	}
	return replaceTolerantPlaceholders(s, u.keyToVal)
}

func (u *privacyStreamUnmasker) couldBePlaceholderPrefix(tail string) bool {
	if tail == "" {
		return false
	}
	if tail == "{" || tail == "｛" {
		return true
	}
	// Normalize fullwidth braces and inner whitespace for tolerant prefix detection.
	norm := strings.ReplaceAll(tail, "｛", "{")
	norm = strings.ReplaceAll(norm, "｝", "}")
	if !strings.HasPrefix(norm, "{{") {
		return false
	}
	rest := strings.TrimLeft(norm[2:], " \t")
	if rest == "" {
		return true
	}
	upRest := strings.ToUpper(rest)
	for k := range u.keyToVal {
		full := k + "}}"
		if len(upRest) < len(full) && strings.HasPrefix(full, upRest) {
			return true
		}
		if strings.HasPrefix(upRest, k) {
			after := strings.TrimLeft(upRest[len(k):], " \t")
			if after == "" || after == "}" {
				return true
			}
		}
	}
	return false
}

// Write ingests one streamed delta and returns the safe prefix ready to emit
// immediately, holding only a possible partial placeholder suffix until the
// next chunk or Flush.
func (u *privacyStreamUnmasker) Write(delta string) string {
	if len(u.phToVal) == 0 {
		return delta
	}
	u.pending += delta
	u.pending = u.replaceComplete(u.pending)

	searchFrom := max(0, len(u.pending)-(u.maxLen-1))
	// Ensure searchFrom starts on a UTF-8 rune boundary.
	for searchFrom < len(u.pending) && !utf8.RuneStart(u.pending[searchFrom]) {
		searchFrom++
	}
	holdAt := len(u.pending)
	// Hold any incomplete trailing UTF-8 sequence (e.g. 1st/2nd byte of '｛')
	// until the remaining bytes arrive.
	for back := 1; back <= 3 && back <= len(u.pending); back++ {
		k := len(u.pending) - back
		if utf8.RuneStart(u.pending[k]) {
			if !utf8.FullRuneInString(u.pending[k:]) {
				holdAt = k
			}
			break
		}
	}
	for i := searchFrom; i < holdAt; {
		r, sz := utf8.DecodeRuneInString(u.pending[i:holdAt])
		if (r == '{' || r == '｛') && u.couldBePlaceholderPrefix(u.pending[i:holdAt]) {
			holdAt = i
			break
		}
		i += sz
	}
	emit := u.pending[:holdAt]
	u.pending = u.pending[holdAt:]
	return emit
}

// Flush emits any remaining buffered tail after the stream finishes.
func (u *privacyStreamUnmasker) Flush() string {
	if u.pending == "" {
		return ""
	}
	out := u.replaceComplete(u.pending)
	u.pending = ""
	return out
}

// PreviewPrivacyMask runs an offline dry-run of the privacy masker for UI preview.
func PreviewPrivacyMask(text string, settings PrivacyMaskSettings, knownSecrets []string) PrivacyMaskPreview {
	sess := newPrivacyMaskSession(settings, knownSecrets)
	masked, count := sess.Mask(text)
	return PrivacyMaskPreview{
		Masked: masked,
		Count:  count,
		Kinds:  sess.Kinds(),
		Items:  sess.Items(),
	}
}

// ContainsRedactedPlaceholder reports whether text contains any {{KIND_N}} marker.
func ContainsRedactedPlaceholder(text string) bool {
	return strings.Contains(text, "{{") && rePlaceholderID.MatchString(text)
}

// ParseRedactedSpans splits text into alternating plain and redacted placeholder spans.
func ParseRedactedSpans(text string) []RedactedSpan {
	if !strings.Contains(text, "{{") {
		if text == "" {
			return nil
		}
		return []RedactedSpan{{Text: text}}
	}
	matches := rePlaceholderID.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return []RedactedSpan{{Text: text}}
	}
	out := make([]RedactedSpan, 0, len(matches)*2+1)
	pos := 0
	for _, m := range matches {
		if m[0] > pos {
			out = append(out, RedactedSpan{Text: text[pos:m[0]]})
		}
		out = append(out, RedactedSpan{
			Text:        text[m[0]:m[1]],
			IsRedacted:  true,
			Kind:        text[m[2]:m[3]],
			Index:       text[m[4]:m[5]],
			Placeholder: text[m[0]:m[1]],
		})
		pos = m[1]
	}
	if pos < len(text) {
		out = append(out, RedactedSpan{Text: text[pos:]})
	}
	return out
}

// ExtractRedactedKindCounts counts distinct placeholders by kind across texts.
func ExtractRedactedKindCounts(texts ...string) (int, map[string]int) {
	seen := map[string]string{} // placeholder -> kind
	for _, t := range texts {
		if !strings.Contains(t, "{{") {
			continue
		}
		for _, m := range rePlaceholderID.FindAllStringSubmatch(t, -1) {
			if len(m) >= 3 {
				seen[m[0]] = m[1]
			}
		}
	}
	if len(seen) == 0 {
		return 0, nil
	}
	kinds := map[string]int{}
	for _, k := range seen {
		kinds[k]++
	}
	return len(seen), kinds
}

// MergePrivacyMaskItems deduplicates items across steps by Original value
// (falling back to Placeholder when Original is empty).
func MergePrivacyMaskItems(lists ...[]PrivacyMaskItem) []PrivacyMaskItem {
	seen := map[string]struct{}{}
	var out []PrivacyMaskItem
	for _, list := range lists {
		for _, it := range list {
			key := it.Original
			if key == "" {
				key = it.Placeholder
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, it)
		}
	}
	return out
}

// ParsePrivacyWordList splits a comma- or newline-separated word list into
// trimmed, deduplicated entries.
func ParsePrivacyWordList(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == '\n' || r == '\r' || r == ';' || r == '；'
	})
	return sanitizePrivacyWords(parts)
}

func sanitizePrivacyWords(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, min(len(in), 200))
	for _, raw := range in {
		w := strings.TrimSpace(raw)
		if w == "" {
			continue
		}
		clean := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, w)
		clean = strings.TrimSpace(clean)
		if clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
		if len(out) >= 200 {
			break
		}
	}
	return out
}
