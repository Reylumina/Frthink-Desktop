package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestSidebarChapterJumpSyncsReaderOffset(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	body := "第一章 初遇\n\n"
	for i := 0; i < 45; i++ {
		body += "雨落在石阶上，夜色慢慢沉下来。\n\n"
	}
	body += "第二章 离别\n\n"
	for i := 0; i < 30; i++ {
		body += "风从港口吹来，灯塔在雾里闪烁。\n\n"
	}
	a.session.Editor.Set(body)
	a.session.Payload.Chapters = models.ScanChapters(body)
	if len(a.session.Payload.Chapters) != 2 {
		t.Fatalf("chapters = %+v", a.session.Payload.Chapters)
	}
	tt.Frame()
	if tt.HasText("目录") {
		t.Fatalf("writer route should not display sidebar chapter TOC")
	}

	a.router.Push("/read/" + a.session.Project.ID)
	tt.Frame()
	if !tt.HasText("目录") {
		t.Fatalf("reader route should display sidebar chapter TOC")
	}

	if err := tt.Click("第二章 离别"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	want := a.session.Payload.Chapters[1].Location
	if a.session.Payload.ReaderOffset < want-32 || a.session.Payload.ReaderOffset > want {
		t.Fatalf("ReaderOffset = %d, want near %d", a.session.Payload.ReaderOffset, want)
	}
	if !tt.HasText("风从港口吹来，灯塔在雾里闪烁。") {
		t.Fatalf("reader viewport did not jump to chapter 2 content: %q", tt.Texts())
	}
	if a.router.Path() != "/read/"+a.session.Project.ID {
		t.Fatalf("route = %q, want /read/%s", a.router.Path(), a.session.Project.ID)
	}
}
