package main

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ocrLine is one recognized text line with its normalized bounding box in
// Vision coordinates (origin at bottom-left, Y increasing upward).
type ocrLine struct {
	Text   string
	X      float64
	Y      float64
	Width  float64
	Height float64
}

func ocrIsCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
}

func ocrJoinFragments(left, right string, gapX, avgH float64) string {
	lr, lsz := utf8.DecodeLastRuneInString(left)
	rr, rsz := utf8.DecodeRuneInString(right)
	if lsz > 0 && rsz > 0 && ocrIsCJK(lr) && ocrIsCJK(rr) && gapX < 0.35*avgH {
		return left + right
	}
	return left + " " + right
}

func ocrEndsWithTerminalPunct(s string) bool {
	s = strings.TrimSpace(s)
	for len(s) > 0 {
		r, sz := utf8.DecodeLastRuneInString(s)
		switch r {
		case '”', '’', '"', '\'', '」', '』', '》', '）', ')', ']', '】':
			s = s[:len(s)-sz]
			continue
		case '.', '!', '?', '。', '！', '？', '…':
			return true
		default:
			return false
		}
	}
	return false
}

func ocrIsListItem(s string) bool {
	s = strings.TrimSpace(s)
	for _, pfx := range []string{"- ", "* ", "+ ", "• ", "· ", "▪ ", "◦ "} {
		if strings.HasPrefix(s, pfx) {
			return true
		}
	}
	// Ordered list markers: "1. ", "1) ", "1、", "(1)", "（1）".
	if strings.HasPrefix(s, "(") || strings.HasPrefix(s, "（") {
		_, sz := utf8.DecodeRuneInString(s)
		rest := s[sz:]
		i := 0
		for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		if i > 0 && i < len(rest) {
			r, _ := utf8.DecodeRuneInString(rest[i:])
			if r == ')' || r == '）' {
				return true
			}
		}
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > 0 && i < len(s) {
		rest := s[i:]
		if strings.HasPrefix(rest, ". ") || strings.HasPrefix(rest, ") ") || strings.HasPrefix(rest, "、") {
			return true
		}
	}
	return false
}

// formatOCRLines reconstructs line breaks and paragraph breaks (\n\n) from
// OCR line observations using their normalized bounding-box geometry.
func formatOCRLines(raw []ocrLine) string {
	lines := make([]ocrLine, 0, len(raw))
	for _, l := range raw {
		t := strings.TrimSpace(normalizeLineBreaks(l.Text))
		if t == "" {
			continue
		}
		l.Text = t
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		return ""
	}
	if len(lines) == 1 {
		return lines[0].Text
	}

	// 1. Merge adjacent fragments that lie on the same visual line.
	merged := make([]ocrLine, 0, len(lines))
	merged = append(merged, lines[0])
	for _, cur := range lines[1:] {
		prev := &merged[len(merged)-1]
		prevTop := prev.Y + prev.Height
		curTop := cur.Y + cur.Height
		minH := min(prev.Height, cur.Height)
		avgH := (prev.Height + cur.Height) / 2
		overlapY := min(prevTop, curTop) - max(prev.Y, cur.Y)
		gapX := cur.X - (prev.X + prev.Width)
		if minH > 0 && overlapY >= 0.55*minH && cur.X >= prev.X && gapX >= -0.5*avgH && gapX <= 2.2*avgH {
			prev.Text = ocrJoinFragments(prev.Text, cur.Text, gapX, avgH)
			newLeft := min(prev.X, cur.X)
			newBottom := min(prev.Y, cur.Y)
			newRight := max(prev.X+prev.Width, cur.X+cur.Width)
			newTop := max(prevTop, curTop)
			prev.X, prev.Y = newLeft, newBottom
			prev.Width, prev.Height = newRight-newLeft, newTop-newBottom
			continue
		}
		merged = append(merged, cur)
	}
	if len(merged) == 1 {
		return merged[0].Text
	}

	// 2. Compute horizontal span and typical intra-paragraph vertical gap.
	minLeft := merged[0].X
	maxRight := merged[0].X + merged[0].Width
	for _, l := range merged[1:] {
		if l.X < minLeft {
			minLeft = l.X
		}
		if r := l.X + l.Width; r > maxRight {
			maxRight = r
		}
	}
	blockWidth := maxRight - minLeft

	var gapRatios []float64
	for i := 1; i < len(merged); i++ {
		prev, cur := merged[i-1], merged[i]
		avgH := (prev.Height + cur.Height) / 2
		if avgH <= 0 {
			continue
		}
		curTop := cur.Y + cur.Height
		gapRatio := (prev.Y - curTop) / avgH
		if gapRatio >= 0 && gapRatio <= 1.2 {
			gapRatios = append(gapRatios, gapRatio)
		}
	}
	var normalGapRatio float64
	hasNormalGap := false
	if len(gapRatios) >= 2 {
		slices.Sort(gapRatios)
		normalGapRatio = gapRatios[len(gapRatios)/3]
		hasNormalGap = true
	}

	// 3. Emit text with \n\n at detected paragraph boundaries and \n otherwise.
	var b strings.Builder
	b.WriteString(merged[0].Text)
	for i := 1; i < len(merged); i++ {
		prev, cur := merged[i-1], merged[i]
		avgH := (prev.Height + cur.Height) / 2
		curTop := cur.Y + cur.Height
		paraBreak := false
		if avgH > 0 {
			gapRatio := (prev.Y - curTop) / avgH
			switch {
			case curTop > prev.Y+0.5*avgH:
				// Y jumped upward: new column in a multi-column layout.
				paraBreak = true
			case gapRatio > 0.95:
				// Nearly a full line height or more of blank vertical space.
				paraBreak = true
			case hasNormalGap && gapRatio > max(normalGapRatio*1.45, normalGapRatio+0.28) && gapRatio > 0.50:
				// Noticeably larger than the typical intra-paragraph line spacing.
				paraBreak = true
			case prev.Height > 0 && cur.Height > 0 && (prev.Height/cur.Height >= 1.30 || cur.Height/prev.Height >= 1.30):
				// Heading ↔ body font-size transition.
				paraBreak = true
			case cur.X-prev.X >= 1.1*avgH && prev.X-minLeft <= 0.6*avgH && !ocrIsListItem(cur.Text) &&
				(ocrEndsWithTerminalPunct(prev.Text) || (blockWidth > 0 && (maxRight-(cur.X+cur.Width)) < 0.25*blockWidth)):
				// First-line paragraph indent without extra vertical spacing.
				paraBreak = true
			case blockWidth >= 8*avgH && prev.X-minLeft <= 0.8*avgH && cur.X-minLeft <= 2.5*avgH &&
				prev.Width < blockWidth*0.78 && ocrEndsWithTerminalPunct(prev.Text) &&
				!ocrIsListItem(prev.Text) && !ocrIsListItem(cur.Text):
				// Short terminal-punctuated line ending a paragraph.
				paraBreak = true
			}
		}
		if paraBreak {
			b.WriteString("\n\n")
		} else {
			b.WriteByte('\n')
		}
		b.WriteString(cur.Text)
	}
	return b.String()
}
