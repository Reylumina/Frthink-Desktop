package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// The other places that show author-written text carry the same risk as the title: a
// synopsis or a chapter heading can be any length, and an uncapped label turns into a
// paragraph that pushes the row it sits in down the page. Each is measured by height,
// because a label fills its column and width proves nothing.
func TestLongAuthorTextStaysInsideItsRow(t *testing.T) {
	a := newTestApp(t)
	long := strings.Repeat("雨夜某城里的第十七个不眠之夜", 8)
	a.NewProject("长文本")
	s := a.session

	// The shelf card carries the title on two lines and nothing else: the synopsis
	// moved to the book-info dialog when the shelf became a grid of covers, where a
	// paragraph under every cover made the rows unequal.
	s.Project.Synopsis = long
	if err := a.ws.Store().SaveProject(s.Project); err != nil {
		t.Fatal(err)
	}
	if err := a.ws.Store().SavePayload(s.Project.ID, s.Payload); err != nil {
		t.Fatal(err)
	}
	a.shelf.RefreshProjects()
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if _, ok := tt.Find(long); ok {
		t.Fatalf("the shelf card renders the whole synopsis")
	}
	if rect, ok := tt.Find("长文本"); !ok {
		t.Fatalf("the shelf title is not rendered: %q", tt.Texts())
	} else if rect.H > 56 {
		// Two lines at the small size: a third line would mean the cap was lost.
		t.Fatalf("the shelf title occupies %0.1f DIP of height", rect.H)
	}
	if tt.HasText("编辑信息") {
		t.Fatalf("the shelf offers an action row again")
	}

	// The reader sidebar lists chapter headings on one line each, so a long heading has to
	// occupy the same row height as a short one instead of wrapping into a paragraph.
	s.Body.Set("第一章 雨夜\n正文一段。\n第二章 " + strings.Repeat("雨夜某城", 8) + "\n又一段。\n")
	s.Payload.Chapters = models.ScanChapters(s.Body.String())
	a.router.Replace("/read/" + s.Project.ID)
	tt.Frame()
	if len(s.Payload.Chapters) != 2 {
		t.Fatalf("chapters = %+v", s.Payload.Chapters)
	}
	short, shortOK := tt.Find(s.Payload.Chapters[0].Title)
	longRow, longOK := tt.Find(s.Payload.Chapters[1].Title)
	if !shortOK || !longOK {
		t.Fatalf("the chapter headings are not rendered: %q", tt.Texts())
	}
	if longRow.H > short.H {
		t.Fatalf("the long heading is %.1f DIP against %.1f DIP for a short one", longRow.H, short.H)
	}
}

// A title the author typed can be far longer than any layout expects. The shelf card
// caps it at two lines; without the cap the raw string would wrap into a paragraph and
// push the rows below it out of the window. The label fills its column, so the height
// is what tells a capped title from an uncapped one.
func TestLongTitlesStayInsideTheirRow(t *testing.T) {
	a := newTestApp(t)
	long := strings.Repeat("雨夜某城里的第十七个不眠之夜", 8)
	a.NewProject(long)
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	rect, ok := tt.Find(long)
	if !ok {
		t.Fatalf("the title is not rendered: %q", tt.Texts())
	}
	// Two capped lines at 16 DIP with normal body leading are roughly 50 DIP. The
	// raw string would need about eight lines, so anything above 72 means the cap
	// is gone.
	if rect.H > 72 {
		t.Fatalf("a long title occupies %0.1f DIP of height", rect.H)
	}
	if rect.H <= 0 {
		t.Fatalf("the title has no height, so the measurement is meaningless")
	}

	// The writing desk header keeps it to one line so the header actions stay in
	// place; a second line would push them below the fold on a narrow window.
	a.shelf.OpenProject(a.session.Project)
	tt.Frame()
	if header, ok := tt.Find(long); ok && header.H > 32 {
		t.Fatalf("the header title wraps to %0.1f DIP", header.H)
	}
}
