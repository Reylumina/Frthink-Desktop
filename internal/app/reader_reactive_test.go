package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func focusReaderSearchField(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Search && info.Bounds.W > 0 && info.Bounds.H > 0 {
			tt.ClickAt(info.Bounds.Center())
			tt.Frame()
			return
		}
	}
	t.Fatalf("reader search field is missing: %q", tt.Texts())
}

func TestReaderReactiveUpdatesRefreshBodyWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("响应式阅读")
	s := a.session
	lines := []string{"第一章 起航", "第一处线索藏在雨里。"}
	for i := range 36 {
		lines = append(lines, fmt.Sprintf("第 %02d 段，风穿过走廊。", i+1))
	}
	lines = append(lines, "第二章 回响", "第二处线索落在窗边。")
	s.Editor.Set(strings.Join(lines, "\n") + "\n")
	s.Sync(a)
	a.SaveAll()
	a.router.Replace("/read/" + s.Project.ID)

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)

	if builds != 1 {
		t.Fatalf("initial reader view built %d times, want 1", builds)
	}
	if !tt.HasText("第一处线索藏在雨里。") {
		t.Fatalf("reader body did not render: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
	pageRev := a.rev.Peek()

	assertBodyOnlyRefresh := func(name string, before uint64) {
		t.Helper()
		if got := s.readerBodySignal().Peek(); got <= before {
			t.Fatalf("%s did not refresh the reader body signal: %d -> %d", name, before, got)
		}
		if got := a.rev.Peek(); got != pageRev {
			t.Fatalf("%s bumped the page revision: %d -> %d", name, pageRev, got)
		}
		if builds != 1 {
			t.Fatalf("%s rebuilt the view %d times", name, builds)
		}
	}

	if err := tt.Click("搜索正文"); err != nil {
		t.Fatalf("open reader search: %v", err)
	}
	tt.Frame()
	focusReaderSearchField(t, tt)
	bodyRev := s.readerBodySignal().Peek()
	tt.Type("线索")
	tt.Frame()
	if len(s.ReaderMatches) != 2 || s.ReaderMatch != 0 {
		t.Fatalf("reader search matches = %v, selected %d; want 2 matches at 0", s.ReaderMatches, s.ReaderMatch)
	}
	if !tt.HasText("第 1 / 2 处") {
		t.Fatalf("reader search status is missing: %q", tt.Texts())
	}
	assertBodyOnlyRefresh("reader search", bodyRev)

	bodyRev = s.readerBodySignal().Peek()
	if err := tt.Click("下一处"); err != nil {
		t.Fatalf("jump to next reader match: %v", err)
	}
	tt.Frame()
	if s.ReaderMatch != 1 || !tt.HasText("第 2 / 2 处") {
		t.Fatalf("next reader match = %d, texts = %q", s.ReaderMatch, tt.Texts())
	}
	assertBodyOnlyRefresh("next reader match", bodyRev)

	bodyRev = s.readerBodySignal().Peek()
	if err := tt.Click("上一处"); err != nil {
		t.Fatalf("jump to previous reader match: %v", err)
	}
	tt.Frame()
	if s.ReaderMatch != 0 || !tt.HasText("第 1 / 2 处") {
		t.Fatalf("previous reader match = %d, texts = %q", s.ReaderMatch, tt.Texts())
	}
	assertBodyOnlyRefresh("previous reader match", bodyRev)

	focusReaderSearchField(t, tt)
	bodyRev = s.readerBodySignal().Peek()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if query := s.readerQuerySignal().Peek(); query != "" || len(s.ReaderMatches) != 0 || tt.HasText("第 1 / 2 处") {
		t.Fatalf("cleared reader search kept query %q, matches %v, texts %q", query, s.ReaderMatches, tt.Texts())
	}
	assertBodyOnlyRefresh("clear reader search", bodyRev)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.readerShowSearchSignal().Peek() {
		t.Fatal("reader search popover stayed open after clearing and pressing Escape")
	}

	if s.ReaderList == nil {
		t.Fatal("reader paragraph list is not mounted")
	}
	s.ReaderList.ScrollTo(12, style.Start)
	tt.Frame()
	first, _ := s.ReaderList.Visible()
	if first <= 0 {
		t.Fatalf("reader list did not scroll to a later paragraph: first = %d", first)
	}
	bookmarkOffset := s.readerTopOffset()
	if bookmarkOffset <= 0 {
		t.Fatalf("bookmark test offset = %d, want > 0", bookmarkOffset)
	}

	if err := tt.Click("更多阅读操作"); err != nil {
		t.Fatalf("open reader more actions: %v", err)
	}
	tt.Frame()
	bodyRev = s.readerBodySignal().Peek()
	if err := tt.Click("在此处加书签"); err != nil {
		t.Fatalf("set reader bookmark: %v", err)
	}
	tt.Frame()
	if s.Payload.ReaderBookmarkOffset != bookmarkOffset {
		t.Fatalf("reader bookmark offset = %d, want %d", s.Payload.ReaderBookmarkOffset, bookmarkOffset)
	}
	if s.readerShowMoreSignal().Peek() {
		t.Fatal("reader more actions stayed open after setting a bookmark")
	}
	assertBodyOnlyRefresh("set reader bookmark", bodyRev)

	if err := tt.Click("更多阅读操作"); err != nil {
		t.Fatalf("reopen reader more actions: %v", err)
	}
	tt.Frame()
	if !tt.HasText("跳到书签") || !tt.HasText("清除书签") {
		t.Fatalf("bookmark actions are missing: %q", tt.Texts())
	}
	bodyRev = s.readerBodySignal().Peek()
	if err := tt.Click("跳到书签"); err != nil {
		t.Fatalf("jump to reader bookmark: %v", err)
	}
	tt.Frame()
	if s.Payload.ReaderOffset != bookmarkOffset {
		t.Fatalf("reader offset after bookmark jump = %d, want %d", s.Payload.ReaderOffset, bookmarkOffset)
	}
	assertBodyOnlyRefresh("jump to reader bookmark", bodyRev)

	if err := tt.Click("更多阅读操作"); err != nil {
		t.Fatalf("reopen reader more actions for clear: %v", err)
	}
	tt.Frame()
	bodyRev = s.readerBodySignal().Peek()
	if err := tt.Click("清除书签"); err != nil {
		t.Fatalf("clear reader bookmark: %v", err)
	}
	tt.Frame()
	if s.Payload.ReaderBookmarkOffset != 0 {
		t.Fatalf("reader bookmark offset after clear = %d, want 0", s.Payload.ReaderBookmarkOffset)
	}
	assertBodyOnlyRefresh("clear reader bookmark", bodyRev)

	if err := tt.Click("阅读显示"); err != nil {
		t.Fatalf("open reader display settings: %v", err)
	}
	tt.Frame()
	font := models.ReaderFontWenkai
	if a.settings.ReaderFont == font {
		t.Fatalf("reader font already %q before selection", font)
	}
	bodyRev = s.readerBodySignal().Peek()
	if err := tt.Click(font.Title()); err != nil {
		t.Fatalf("select reader font %q: %v", font.Title(), err)
	}
	tt.Frame()
	if a.settings.ReaderFont != font {
		t.Fatalf("reader font = %q, want %q", a.settings.ReaderFont, font)
	}
	if !tt.HasExactText("护眼深色纸张") {
		t.Fatalf("reader display popover closed after selecting a font: %q", tt.Texts())
	}
	if selected, ok := tt.AccessByRole(ui.RoleButton, font.Title()); !ok || !selected.Selected {
		t.Fatalf("selected reader font did not update its active state: %+v, %v", selected, ok)
	}
	assertBodyOnlyRefresh("reader font selection", bodyRev)
	assertReactiveClean(t, tt)
}
