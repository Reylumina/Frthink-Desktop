package app

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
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

	look := bodyEditorLookFor(a.bodyTypography(), nil)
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
	if len(boxes) < 2 {
		t.Fatalf("blank-line visible paragraphs = %d, want 2", len(boxes))
	}
	if got := boxes[1].Top - (boxes[0].Top + boxes[0].Height); math.Abs(float64(got-20)) > 0.5 {
		t.Fatalf("blank-line gap = %.2f, want reader gap 20 without an empty row", got)
	}
	if got := a.session.Body.String(); got != "第一段。\n第二段。" {
		t.Fatalf("body paragraphs = %q, want single-newline paragraphs", got)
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

func TestManuscriptEnter(t *testing.T) {
	a, tt := newBookTester(t, 1280, 820)
	s := a.session
	s.Body.Set("第一段。")
	s.Body.SetSelection(s.Body.Len(), s.Body.Len())
	a.pushPage(routeManuscript(s.Project.ID))
	tt.Frame()
	tt.Frame()
	box, ok := manuscriptEditorBounds(tt)
	if !ok {
		t.Fatal("manuscript editor field is missing")
	}
	tt.ClickAt(ui.Point{X: box.X + 30, Y: box.Y + 20})
	tt.Frame()
	s.Body.SetSelection(s.Body.Len(), s.Body.Len())
	tt.Frame()

	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := s.Body.String(); got != "第一段。\n" {
		t.Fatalf("Enter did not open the next paragraph: %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := s.Body.String(); got != "第一段。\n" {
		t.Fatalf("repeated Enter created a blank paragraph: %q", got)
	}
}

func TestManuscriptCrumb(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.router.Push("/manuscript/" + a.session.Project.ID)
	settlePage(tt)

	if got := a.windowCrumb(); got != "正文" {
		t.Fatalf("windowCrumb() = %q, want %q", got, "正文")
	}
}

func TestManuscriptTrimIndent(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.session.Body.Set("第一章\n\u3000\u3000第一段。\n  第二段。")
	a.router.Push("/manuscript/" + a.session.Project.ID)
	settlePage(tt)

	if !tt.HasText("去首行缩进") {
		t.Fatalf("expected 去首行缩进 button when text has leading indent: %q", tt.Texts())
	}
	if err := tt.Click("去首行缩进"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.session.Body.String(); got != "第一章\n第一段。\n第二段。" {
		t.Fatalf("trimmed manuscript = %q", got)
	}
}

// The writer header, the chapter list and the continuation anchor read the window
// length every frame, so the cached value has to follow every text change rather than
// only the first one.
func TestWindowUnitsFollowTheEditorVersion(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("字数")
	s := a.session

	s.Body.Set("雨落在铁皮屋顶上。")
	if got := s.windowUTF16(); got != 9 {
		t.Fatalf("first length = %d", got)
	}
	s.Body.Set("雨停")
	if got := s.windowUTF16(); got != 2 {
		t.Fatalf("after shrinking the text = %d, want 2", got)
	}
	s.Body.Set("雨停了，风也停了。😀")
	if got := s.windowUTF16(); got != 11 {
		t.Fatalf("after a surrogate pair = %d, want 11", got)
	}
	if first, second := s.windowUTF16(), s.windowUTF16(); first != second {
		t.Fatalf("the cached value changed without an edit: %d then %d", first, second)
	}
}

// BenchmarkWindowUnits measures the per-frame cost the sidebar and the writer header
// pay for the window length, against counting it from the text every time.
func BenchmarkWindowUnits(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	a := New(workspace.New(st))
	project, err := st.CreateProject("字数")
	if err != nil {
		b.Fatal(err)
	}
	a.shelf.loadProject(project)
	s := a.session
	s.Body.Set(strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低。\n", 8000))

	b.Run("cached", func(b *testing.B) {
		for b.Loop() {
			if s.windowUTF16() == 0 {
				b.Fatal("empty")
			}
		}
	})
	b.Run("counted", func(b *testing.B) {
		for b.Loop() {
			if models.UTF16Length(s.Body.String()) == 0 {
				b.Fatal("empty")
			}
		}
	})
}
