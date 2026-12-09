package main

import "testing"

func TestFormatOCRLinesEmptyAndSingle(t *testing.T) {
	if got := formatOCRLines(nil); got != "" {
		t.Fatalf("nil = %q, want empty", got)
	}
	if got := formatOCRLines([]ocrLine{{Text: "  \n  "}}); got != "" {
		t.Fatalf("blank = %q, want empty", got)
	}
	if got := formatOCRLines([]ocrLine{{Text: "  Hello world  ", X: 0.1, Y: 0.5, Width: 0.5, Height: 0.05}}); got != "Hello world" {
		t.Fatalf("single = %q, want Hello world", got)
	}
}

func TestFormatOCRLinesSingleParagraphNoSpuriousBreak(t *testing.T) {
	// 3 wrapped lines with uniform intra-paragraph spacing (gap = 0.02, h = 0.05 -> gapRatio = 0.4).
	lines := []ocrLine{
		{Text: "First wrapped line of a single", X: 0.1, Y: 0.80, Width: 0.80, Height: 0.05},
		{Text: "paragraph with uniform line", X: 0.1, Y: 0.73, Width: 0.79, Height: 0.05},
		{Text: "spacing throughout.", X: 0.1, Y: 0.66, Width: 0.45, Height: 0.05},
	}
	want := "First wrapped line of a single\nparagraph with uniform line\nspacing throughout."
	if got := formatOCRLines(lines); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatOCRLinesMultiParagraphByVerticalGap(t *testing.T) {
	// Intra-paragraph gap = 0.02 (0.4*h), inter-paragraph gap = 0.06 (1.2*h).
	lines := []ocrLine{
		{Text: "Paragraph one first line", X: 0.1, Y: 0.85, Width: 0.78, Height: 0.05},
		{Text: "and second line ends here.", X: 0.1, Y: 0.78, Width: 0.60, Height: 0.05},
		{Text: "Paragraph two starts after", X: 0.1, Y: 0.67, Width: 0.77, Height: 0.05},
		{Text: "a noticeable vertical gap.", X: 0.1, Y: 0.60, Width: 0.58, Height: 0.05},
		{Text: "Paragraph three stands alone.", X: 0.1, Y: 0.49, Width: 0.65, Height: 0.05},
	}
	want := "Paragraph one first line\nand second line ends here.\n\nParagraph two starts after\na noticeable vertical gap.\n\nParagraph three stands alone."
	if got := formatOCRLines(lines); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatOCRLinesFirstLineIndentParagraph(t *testing.T) {
	// Uniform vertical spacing (0.4*h), but paragraph 2 has a 2-char indent.
	lines := []ocrLine{
		{Text: "这是第一段的开头部分内容", X: 0.10, Y: 0.80, Width: 0.80, Height: 0.05},
		{Text: "继续第一段的完整文字内容。", X: 0.10, Y: 0.73, Width: 0.79, Height: 0.05},
		{Text: "这是第二段首行缩进的内容", X: 0.20, Y: 0.66, Width: 0.70, Height: 0.05},
		{Text: "继续第二段的后续文字。", X: 0.10, Y: 0.59, Width: 0.60, Height: 0.05},
	}
	want := "这是第一段的开头部分内容\n继续第一段的完整文字内容。\n\n这是第二段首行缩进的内容\n继续第二段的后续文字。"
	if got := formatOCRLines(lines); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatOCRLinesShortTerminalLineParagraphBreak(t *testing.T) {
	// Tight uniform spacing (0.4*h), no indent, but P1's last line is noticeably short and ends with "。".
	lines := []ocrLine{
		{Text: "第一段第一行铺满整个版面宽度的文字内容", X: 0.10, Y: 0.80, Width: 0.80, Height: 0.05},
		{Text: "这里结束。", X: 0.10, Y: 0.73, Width: 0.22, Height: 0.05},
		{Text: "第二段重新开始铺满整行宽度的文字内容。", X: 0.10, Y: 0.66, Width: 0.80, Height: 0.05},
	}
	want := "第一段第一行铺满整个版面宽度的文字内容\n这里结束。\n\n第二段重新开始铺满整行宽度的文字内容。"
	if got := formatOCRLines(lines); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatOCRLinesHeadingAndBody(t *testing.T) {
	// Larger font height (0.08 vs 0.045) triggers a paragraph break between heading and body.
	lines := []ocrLine{
		{Text: "Chapter One", X: 0.10, Y: 0.82, Width: 0.35, Height: 0.08},
		{Text: "Body text starts immediately below", X: 0.10, Y: 0.75, Width: 0.78, Height: 0.045},
		{Text: "and wraps to the second line.", X: 0.10, Y: 0.685, Width: 0.60, Height: 0.045},
	}
	want := "Chapter One\n\nBody text starts immediately below\nand wraps to the second line."
	if got := formatOCRLines(lines); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatOCRLinesMergesSameLineFragments(t *testing.T) {
	lines := []ocrLine{
		{Text: "Hello", X: 0.10, Y: 0.80, Width: 0.18, Height: 0.05},
		{Text: "world!", X: 0.30, Y: 0.80, Width: 0.20, Height: 0.05},
		{Text: "你好", X: 0.10, Y: 0.73, Width: 0.12, Height: 0.05},
		{Text: "世界", X: 0.225, Y: 0.73, Width: 0.12, Height: 0.05},
	}
	want := "Hello world!\n你好世界"
	if got := formatOCRLines(lines); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatOCRLinesTwoColumnJump(t *testing.T) {
	// Column 1 goes down, then Column 2 jumps back up to the top.
	lines := []ocrLine{
		{Text: "Left column line one", X: 0.05, Y: 0.80, Width: 0.40, Height: 0.05},
		{Text: "Left column line two", X: 0.05, Y: 0.73, Width: 0.40, Height: 0.05},
		{Text: "Right column line one", X: 0.55, Y: 0.80, Width: 0.40, Height: 0.05},
		{Text: "Right column line two", X: 0.55, Y: 0.73, Width: 0.40, Height: 0.05},
	}
	want := "Left column line one\nLeft column line two\n\nRight column line one\nRight column line two"
	if got := formatOCRLines(lines); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatOCRLinesListItemsStaySingleSpaced(t *testing.T) {
	lines := []ocrLine{
		{Text: "- First item.", X: 0.10, Y: 0.80, Width: 0.30, Height: 0.05},
		{Text: "- Second item.", X: 0.10, Y: 0.73, Width: 0.32, Height: 0.05},
		{Text: "- Third item.", X: 0.10, Y: 0.66, Width: 0.28, Height: 0.05},
	}
	want := "- First item.\n- Second item.\n- Third item."
	if got := formatOCRLines(lines); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}
