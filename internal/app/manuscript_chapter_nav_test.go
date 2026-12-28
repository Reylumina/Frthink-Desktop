package app

import (
	"fmt"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func chapterNavigationBook() string {
	var b strings.Builder
	for chapter := 1; chapter <= 3; chapter++ {
		fmt.Fprintf(&b, "第%d章 章节标题\n\n", chapter)
		for paragraph := 1; paragraph <= 24; paragraph++ {
			fmt.Fprintf(&b, "第%d章第%d段，这里是一段足够长从而需要换行显示的正文，用来验证右侧预览会真正滚动到目标章节。\n\n", chapter, paragraph)
		}
	}
	return b.String()
}

func TestPreviewChapterButtonsMoveTheManuscript(t *testing.T) {
	a, tt := newBookTester(t, 1600, 900)
	s := a.session
	text := chapterNavigationBook()
	a.applyManuscript(s, text, models.ScanChapters(text))
	tt.Frame()
	tt.Frame()

	if got := currentChapterIndexForScroll(s); got != 2 {
		t.Fatalf("initial chapter = %d, want 2", got)
	}
	if err := tt.Click("上一章"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := currentChapterIndexForScroll(s); got != 1 {
		t.Fatalf("chapter after 上一章 = %d, want 1; cursor=%d visible=%+v", got, s.Body.Cursor(), s.Body.VisibleParagraphs())
	}
	if !tt.HasText("第 2/3 章") {
		t.Fatalf("chapter label did not update: %q", tt.Texts())
	}

	if err := tt.Click("下一章"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := currentChapterIndexForScroll(s); got != 2 {
		t.Fatalf("chapter after 下一章 = %d, want 2; cursor=%d visible=%+v", got, s.Body.Cursor(), s.Body.VisibleParagraphs())
	}
}
