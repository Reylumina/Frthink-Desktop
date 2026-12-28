package app

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func chapterTOCSearchField(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Search && info.Bounds.W > 0 && info.Bounds.H > 0 {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func sidebarChapterTitle(index int) string {
	return fmt.Sprintf("第%d章 章节%02d", index, index)
}

func sidebarChapterBody(count, tailLines int) string {
	var body strings.Builder
	for i := 1; i <= count; i++ {
		fmt.Fprintf(&body, "%s\n\n", sidebarChapterTitle(i))
		lines := 2
		if i == count {
			lines += tailLines
		}
		for j := range lines {
			fmt.Fprintf(&body, "雨落在第 %d 章的第 %d 段石阶上，夜色慢慢沉下来。\n\n", i, j+1)
		}
	}
	return body.String()
}

func TestSidebarChapterJumpSyncsReaderOffset(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	body := "第一章 初遇\n\n"
	for range 45 {
		body += "雨落在石阶上，夜色慢慢沉下来。\n\n"
	}
	body += "第二章 离别\n\n"
	for range 30 {
		body += "风从港口吹来，灯塔在雾里闪烁。\n\n"
	}
	a.session.Body.Set(body)
	a.session.Payload.Chapters = models.ScanChapters(body)
	if len(a.session.Payload.Chapters) != 2 {
		t.Fatalf("chapters = %+v", a.session.Payload.Chapters)
	}
	tt.Frame()
	if tt.HasText("目录") {
		t.Fatalf("writer route should not display sidebar chapter TOC")
	}
	if _, ok := chapterTOCSearchField(tt); ok {
		t.Fatal("two chapters should not display the chapter search field")
	}

	a.router.Push("/manuscript/" + a.session.Project.ID)
	settlePage(tt)
	if !tt.HasText("目录") || !tt.HasText("2 章") {
		t.Fatalf("manuscript route should display sidebar chapter TOC: %q", tt.Texts())
	}
	if current, ok := tt.AccessByRole(ui.RoleButton, "第二章 离别"); !ok || !current.Selected {
		t.Fatalf("manuscript starting chapter is not highlighted at latest chapter: %+v, %v", current, ok)
	}
	if err := tt.Click("第一章 初遇"); err != nil {
		t.Fatalf("select earlier chapter: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if got, want := a.session.Body.Cursor(), utf8.RuneCountInString(body[:strings.Index(body, "第一章 初遇")]); got != want {
		t.Fatalf("editor cursor = %d, want chapter offset %d", got, want)
	}
	if err := tt.Click("第二章 离别"); err != nil {
		t.Fatalf("select manuscript chapter: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if got, want := a.session.Body.Cursor(), utf8.RuneCountInString(body[:strings.Index(body, "第二章 离别")]); got != want {
		t.Fatalf("editor cursor = %d, want chapter offset %d", got, want)
	}
	if a.router.Path() != "/manuscript/"+a.session.Project.ID {
		t.Fatalf("route = %q, want manuscript route", a.router.Path())
	}
	if current, ok := tt.AccessByRole(ui.RoleButton, "第二章 离别"); !ok || !current.Selected {
		t.Fatalf("manuscript chapter was not marked active after jump: %+v, %v", current, ok)
	}

	a.session.Payload.ReaderOffset = 0
	a.router.Push("/read/" + a.session.Project.ID)
	settlePage(tt)
	if !tt.HasText("目录") {
		t.Fatalf("reader route should display sidebar chapter TOC")
	}

	if err := tt.Click("第二章 离别"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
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
	if current, ok := tt.AccessByRole(ui.RoleButton, "第二章 离别"); !ok || !current.Selected {
		t.Fatalf("reader chapter was not marked active after jump: %+v, %v", current, ok)
	}
}

func TestSidebarChapterListAutoScrollsAndFilters(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	body := sidebarChapterBody(30, 40)
	s := a.session
	s.Body.Set(body)
	s.Payload.Chapters = models.ScanChapters(body)
	if len(s.Payload.Chapters) != 30 {
		t.Fatalf("chapters = %d, want 30", len(s.Payload.Chapters))
	}
	a.router.Push("/read/" + s.Project.ID)
	settlePage(tt)

	if !tt.HasText("30 章") {
		t.Fatalf("chapter count missing: %q", tt.Texts())
	}
	if _, ok := chapterTOCSearchField(tt); !ok {
		t.Fatal("more than six chapters should display the chapter search field")
	}
	firstTitle := sidebarChapterTitle(1)
	lastTitle := sidebarChapterTitle(30)
	if current, ok := tt.AccessByRole(ui.RoleButton, firstTitle); !ok || !current.Selected {
		t.Fatalf("first chapter is not initially highlighted: %+v, %v", current, ok)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, lastTitle); ok {
		t.Fatalf("last chapter was mounted before scrolling: %q", lastTitle)
	}
	if s.ReaderList == nil {
		t.Fatal("reader paragraph list is not mounted")
	}

	paragraphs := models.SplitParagraphs(body)
	target := -1
	for i, paragraph := range paragraphs {
		if paragraph.UTF16 >= s.Payload.Chapters[29].Location {
			target = i
			break
		}
	}
	if target < 0 {
		t.Fatal("could not find the last chapter paragraph")
	}
	s.ReaderList.ScrollTo(target, style.Start)
	tt.Frame()
	tt.Frame()
	if current, ok := tt.AccessByRole(ui.RoleButton, lastTitle); !ok || !current.Selected {
		t.Fatalf("chapter list did not keep the active chapter in view: %+v, %v", current, ok)
	}

	field, ok := chapterTOCSearchField(tt)
	if !ok {
		t.Fatal("chapter search field disappeared")
	}
	tt.ClickAt(field.Bounds.Center())
	tt.Frame()
	tt.Type("章节30")
	tt.Frame()
	if current, ok := tt.AccessByRole(ui.RoleButton, lastTitle); !ok || !current.Selected {
		t.Fatalf("filtered chapter is missing or not highlighted: %+v, %v", current, ok)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, sidebarChapterTitle(29)); ok {
		t.Fatal("a non-matching chapter remained visible after filtering")
	}
}

func TestSidebarManuscriptEarlierChapterShowsToast(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	s := a.session
	body := "第二章 当前页\n\n当前页正文。\n"
	s.Body.Set(body)
	s.Payload.Chapters = []models.Chapter{
		{ID: "early", Title: "第一章 早页", Location: 0},
		{ID: "loaded", Title: "第二章 当前页", Location: 100},
	}
	s.BodyWindow = &BodyWindow{StartPage: 1, StartUTF16: 100}
	a.router.Push("/manuscript/" + s.Project.ID)
	settlePage(tt)

	if !tt.HasText("正文自第 2 页") {
		t.Fatalf("paged manuscript hint missing: %q", tt.Texts())
	}
	if current, ok := tt.AccessByRole(ui.RoleButton, "第二章 当前页"); !ok || !current.Selected {
		t.Fatalf("loaded chapter is not active: %+v, %v", current, ok)
	}
	end := s.Body.Len()
	s.Body.SetSelection(end, end)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("第一章 早页"); err != nil {
		t.Fatalf("click earlier chapter: %v", err)
	}
	tt.Frame()
	if !tt.HasText("更早的正文页不存在") {
		t.Fatalf("earlier page toast missing: %q", tt.Texts())
	}
	if got := s.Body.Cursor(); got != end {
		t.Fatalf("cursor moved to %d for unloaded chapter, want %d", got, end)
	}
}

func TestSidebarChapterLongTitleStaysClearOfCount(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	s := a.session
	s.Body.Set("正文内容\n")
	title := "第一章 " + strings.Repeat("很长的章节标题", 8)
	s.Payload.Chapters = []models.Chapter{
		{ID: "long", Title: title, Location: 0},
		{ID: "next", Title: "第二章 尾声", Location: 9876},
	}
	a.router.Push("/manuscript/" + s.Project.ID)
	settlePage(tt)

	titleRect, ok := tt.Find(title)
	if !ok {
		t.Fatalf("long chapter title is missing: %q", tt.Texts())
	}
	countRect, ok := tt.Find("9876")
	if !ok {
		t.Fatalf("chapter count is missing: %q", tt.Texts())
	}
	if titleRect.H > 40 {
		t.Fatalf("long chapter title wrapped to height %.1f", titleRect.H)
	}
	if countRect.X+countRect.W > SidebarWidthWide+0.5 {
		t.Fatalf("chapter count extends past the rail: %+v", countRect)
	}
}
