package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestPreviewUsesReaderTypography(t *testing.T) {
	a := newTestApp(t)
	a.settings.ReaderDisplayFontSize = 18
	a.settings.ReaderDisplayLineHeight = 1.7
	a.settings.ReaderDisplayParagraphGap = 20
	a.settings.ReaderFont = models.ReaderFontSerif
	tt := newAppTester(t, a, 1600, 900)
	defer tt.Close()
	newBook(t, tt)
	tt.Frame()

	look := bodyEditorLookFor(a.readerTypography(), nil)
	if look.font != a.readerFontFamily() {
		t.Fatalf("preview font = %q, want reader font %q", look.font, a.readerFontFamily())
	}
	if look.size != 18 || look.lineHeight != 1.7 || look.paragraphGap != 20 {
		t.Fatalf("preview look = %+v, want reader 18 / 1.7 / 20", look)
	}

	a.session.Body.Set("第一段。\n第二段。")
	tt.Frame()
	tt.Frame()
	boxes := a.session.Body.VisibleParagraphs()
	if len(boxes) < 2 {
		t.Fatalf("visible paragraphs = %d, want 2", len(boxes))
	}
	if got := boxes[0].Height; math.Abs(float64(got-18*1.7)) > 0.5 {
		t.Fatalf("line box height = %.2f, want 30.6", got)
	}
	if got := boxes[1].Top - (boxes[0].Top + boxes[0].Height); math.Abs(float64(got-20)) > 0.5 {
		t.Fatalf("paragraph gap = %.2f, want reader gap 20", got)
	}

	a.session.Body.Set("第一段。\n\n第二段。")
	tt.Frame()
	tt.Frame()
	boxes = a.session.Body.VisibleParagraphs()
	if len(boxes) < 3 {
		t.Fatalf("blank-line visible paragraphs = %d, want 3", len(boxes))
	}
	if got := boxes[2].Top - (boxes[0].Top + boxes[0].Height); math.Abs(float64(got-18*1.7)) > 0.5 {
		t.Fatalf("blank-line gap = %.2f, want only the blank row 30.6", got)
	}
}

func TestManuscriptSpansIndentAndHeadings(t *testing.T) {
	indented := styleManuscriptSpans([]ui.Span{{Text: "正文"}}, 32)
	if len(indented) != 2 || indented[0].Text != "正" || indented[1].Text != "文" {
		t.Fatalf("indented spans = %+v, want first rune split", indented)
	}
	if got := style.Resolve(indented[0].Style).Padding().Left; got != 32 {
		t.Fatalf("first rune left padding = %.1f, want 32", got)
	}
	for name, spans := range map[string][]ui.Span{
		"existing indent": {{Text: "  正文"}},
		"markdown line":   {{Text: "- 列表项"}},
	} {
		if got := styleManuscriptSpans(spans, 32); len(got) != 1 {
			t.Fatalf("%s was indented again: %+v", name, got)
		}
	}
	heading := styleManuscriptSpans([]ui.Span{{Text: "第一章 夜航"}}, 32)
	if len(heading) != 1 {
		t.Fatalf("chapter heading was split for indentation: %+v", heading)
	}
	resolved := style.Resolve(heading[0].Style)
	if resolved.FontSize() != ChapterTitleSize || resolved.FontWeight() != 600 {
		t.Fatalf("chapter heading = %.1f / %d, want %.1f / 600",
			resolved.FontSize(), resolved.FontWeight(), ChapterTitleSize)
	}
}
