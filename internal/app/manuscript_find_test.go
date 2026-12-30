package app

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
	"frthink/internal/textutil"
)

func TestFindTextMatchesCaseSensitiveAndInsensitive(t *testing.T) {
	text := "Alpha alpha ALPHA 中文alpha"
	runes := []rune(text)
	caseInsensitive := findTextMatches(text, "alpha", false)
	if len(caseInsensitive) != 4 {
		t.Fatalf("case-insensitive matches = %v, want 4", caseInsensitive)
	}
	for _, match := range caseInsensitive {
		if got := string(runes[match.Start:match.End]); !strings.EqualFold(got, "alpha") {
			t.Fatalf("match [%d:%d] = %q, want alpha ignoring case", match.Start, match.End, got)
		}
	}
	caseSensitive := findTextMatches(text, "alpha", true)
	if len(caseSensitive) != 2 {
		t.Fatalf("case-sensitive matches = %v, want 2", caseSensitive)
	}
	for _, match := range caseSensitive {
		if got := string(runes[match.Start:match.End]); got != "alpha" {
			t.Fatalf("case-sensitive match = %q, want alpha", got)
		}
	}

	if matches := findTextMatches("线索一线索二线索", "线索", false); len(matches) != 3 {
		t.Fatalf("Chinese matches = %v, want 3", matches)
	}
	if matches := findTextMatches("aaaa", "aa", false); len(matches) != 2 ||
		matches[0] != (textMatch{Start: 0, End: 2}) || matches[1] != (textMatch{Start: 2, End: 4}) {
		t.Fatalf("non-overlapping matches = %v, want [0:2] [2:4]", matches)
	}
	if matches := findTextMatches("Ärger ärger", "är", false); len(matches) != 2 {
		t.Fatalf("Unicode case-insensitive matches = %v, want 2", matches)
	}
	if matches := findTextMatches("k", "\u212A", false); len(matches) != 1 {
		t.Fatalf("Kelvin sign fold matches = %v, want 1", matches)
	}
	if matches := findTextMatches("alpha", "", false); len(matches) != 0 {
		t.Fatalf("empty query matches = %v, want none", matches)
	}
	if matches := findTextMatches("alpha", "beta", false); len(matches) != 0 {
		t.Fatalf("absent query matches = %v, want none", matches)
	}
}

func TestFindReplaceAllText(t *testing.T) {
	text := "Alpha alpha ALPHA 中文alpha"
	got, count := replaceAllText(text, "alpha", "Beta", false)
	if count != 4 || got != "Beta Beta Beta 中文Beta" {
		t.Fatalf("case-insensitive replace = %q (%d), want %q (4)", got, count, "Beta Beta Beta 中文Beta")
	}
	got, count = replaceAllText(text, "alpha", "beta", true)
	if count != 2 || got != "Alpha beta ALPHA 中文beta" {
		t.Fatalf("case-sensitive replace = %q (%d), want %q (2)", got, count, "Alpha beta ALPHA 中文beta")
	}
	got, count = replaceAllText("ab ab", "ab", "ab!", true)
	if count != 2 || got != "ab! ab!" {
		t.Fatalf("replacement containing query = %q (%d), want %q (2)", got, count, "ab! ab!")
	}
	got, count = replaceAllText("甲 乙 甲", "甲", "", false)
	if count != 2 || got != " 乙 " {
		t.Fatalf("deleting replacement = %q (%d), want %q (2)", got, count, " 乙 ")
	}
	got, count = replaceAllText("没有线索", "目标", "结果", false)
	if count != 0 || got != "没有线索" {
		t.Fatalf("no-match replace = %q (%d), want unchanged", got, count)
	}
	got, count = replaceAllText("原样", "", "结果", false)
	if count != 0 || got != "原样" {
		t.Fatalf("empty-query replace = %q (%d), want unchanged", got, count)
	}
}

func focusManuscriptEditor(t *testing.T, tt *ui.Tester) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTextField, "正文")
	if !ok {
		t.Fatalf("manuscript editor is missing: %q", tt.Texts())
	}
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
}

func focusFindField(t *testing.T, tt *ui.Tester, placeholder string) {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Placeholder == placeholder && info.Bounds.W > 0 {
			tt.ClickAt(info.Bounds.Center())
			tt.Frame()
			return
		}
	}
	t.Fatalf("find field %q is missing: %q", placeholder, tt.Texts())
}

func replaceFieldText(t *testing.T, tt *ui.Tester, placeholder, value string) {
	t.Helper()
	focusFindField(t, tt, placeholder)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(value)
	tt.Frame()
}

func setupManuscriptPage(t *testing.T, text string) (*App, *ui.Tester, string) {
	t.Helper()
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Body.Set(text)
	s.SaveNow(a)
	id := s.Project.ID
	a.pushPage(routeManuscript(id))
	settlePage(tt)
	return a, tt, id
}

func longTwoChapterManuscript() string {
	var text strings.Builder
	text.WriteString("第一章 雨\n")
	for i := range 32 {
		fmt.Fprintf(&text, "第一段第 %02d 行，雨落在长街上。\n", i+1)
	}
	text.WriteString("第二章 风\n")
	for i := range 32 {
		fmt.Fprintf(&text, "第二段第 %02d 行，风从港口吹来。\n", i+1)
	}
	return text.String()
}

func TestManuscriptHeaderAndSaveStatus(t *testing.T) {
	text := "第一章 雨\n雨落在走廊上。"
	a, tt, id := setupManuscriptPage(t, text)
	s := a.session

	if !tt.HasText(s.Project.Title) || !tt.HasText("码字机") ||
		!tt.HasText("第一章 雨") || !tt.HasText("查找") || !tt.HasText("进入阅读") {
		t.Fatalf("manuscript header is incomplete: %q", tt.Texts())
	}
	if !tt.HasText(textutil.FormatCount(manuscriptWordCount(s)) + " 字") {
		t.Fatalf("word count metadata is missing: %q", tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("已保存") {
		t.Fatalf("saved capsule is missing: %q", tt.Texts())
	}

	s.Body.Set(text + "新写的一段。")
	if _, tone := manuscriptSaveStatus(s); tone != kit.StatusWarning {
		t.Fatalf("unsaved status tone = %v, want warning", tone)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("未保存") {
		t.Fatalf("unsaved capsule is missing: %q", tt.Texts())
	}

	s.saving = true
	if _, tone := manuscriptSaveStatus(s); tone != kit.StatusActive {
		t.Fatalf("saving status tone = %v, want active", tone)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("保存中") {
		t.Fatalf("active save capsule is missing: %q", tt.Texts())
	}
	s.saving = false
	s.Body.MarkSaved()
	s.BodyError = ""
	s.BodyWriteError = ""
	if _, tone := manuscriptSaveStatus(s); tone != kit.StatusSuccess {
		t.Fatalf("saved status tone = %v, want success", tone)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("已保存") {
		t.Fatalf("saved capsule did not recover: %q", tt.Texts())
	}

	if err := tt.Click("码字机"); err != nil {
		t.Fatalf("click back to writer: %v", err)
	}
	settlePage(tt)
	if got := a.router.Path(); got != routeWrite(id) {
		t.Fatalf("back button path = %q, want %q", got, routeWrite(id))
	}
}

func TestManuscriptFindNavigationReplaceAndEsc(t *testing.T) {
	text := "第一章 起点\n线索一，线索二，线索三。\n第二章 Alpha alpha ALPHA\n线索四。"
	a, tt, _ := setupManuscriptPage(t, text)
	s := a.session
	state := findStateFor(s)

	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !state.open.Peek() {
		t.Fatal("Ctrl+F did not open the find bar from the page")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if state.open.Peek() {
		t.Fatal("Escape did not close the newly opened find bar")
	}

	focusManuscriptEditor(t, tt)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !state.open.Peek() || !tt.HasText("全部替换") {
		t.Fatalf("Ctrl+F did not open the find bar: open=%v texts=%q", state.open.Peek(), tt.Texts())
	}

	focusFindField(t, tt, "查找…")
	tt.Type("线索")
	tt.Frame()
	if len(state.matches) != 4 || !tt.HasText("第 1 / 4 处") {
		t.Fatalf("find state = %d matches, %q status", len(state.matches), tt.Texts())
	}
	want := findTextMatches(text, "线索", false)[0]
	if anchor, caret := s.Body.Selection(); anchor != want.Start || caret != want.End {
		t.Fatalf("selection = [%d:%d], want [%d:%d]", anchor, caret, want.Start, want.End)
	}

	if err := tt.Click("下一处"); err != nil {
		t.Fatalf("next match: %v", err)
	}
	tt.Frame()
	want = findTextMatches(text, "线索", false)[1]
	if !tt.HasText("第 2 / 4 处") {
		t.Fatalf("next match status missing: %q", tt.Texts())
	}
	if anchor, caret := s.Body.Selection(); anchor != want.Start || caret != want.End {
		t.Fatalf("next selection = [%d:%d], want [%d:%d]", anchor, caret, want.Start, want.End)
	}
	if err := tt.Click("上一处"); err != nil {
		t.Fatalf("previous match: %v", err)
	}
	tt.Frame()
	if !tt.HasText("第 1 / 4 处") {
		t.Fatalf("previous match status missing: %q", tt.Texts())
	}

	replaceFieldText(t, tt, "查找…", "alpha")
	if len(state.matches) != 3 || !tt.HasText("第 1 / 3 处") {
		t.Fatalf("case-insensitive alpha matches = %d, texts = %q", len(state.matches), tt.Texts())
	}
	if err := tt.Click("区分大小写"); err != nil {
		t.Fatalf("toggle case sensitivity: %v", err)
	}
	tt.Frame()
	if !state.caseSensitive.Peek() || len(state.matches) != 1 || !tt.HasText("第 1 / 1 处") {
		t.Fatalf("case-sensitive alpha matches = %d, selected=%v, texts = %q",
			len(state.matches), state.caseSensitive.Peek(), tt.Texts())
	}
	if err := tt.Click("区分大小写"); err != nil {
		t.Fatalf("toggle case sensitivity back: %v", err)
	}
	tt.Frame()
	if state.caseSensitive.Peek() || len(state.matches) != 3 {
		t.Fatalf("case-insensitive alpha matches = %d, selected=%v", len(state.matches), state.caseSensitive.Peek())
	}

	replaceFieldText(t, tt, "查找…", "线索")
	focusFindField(t, tt, "替换为…")
	tt.Type("谜团")
	tt.Frame()
	if err := tt.Click("替换"); err != nil {
		t.Fatalf("replace current match: %v", err)
	}
	tt.Frame()
	updated := s.Body.String()
	if strings.Count(updated, "谜团") != 1 || strings.Count(updated, "线索") != 3 {
		t.Fatalf("replace current produced %q", updated)
	}
	if len(state.matches) != 3 || !tt.HasText("第 1 / 3 处") {
		t.Fatalf("post-replace matches = %d, texts = %q", len(state.matches), tt.Texts())
	}
	next := findTextMatches(updated, "线索", false)[0]
	if anchor, caret := s.Body.Selection(); anchor != next.Start || caret != next.End {
		t.Fatalf("post-replace selection = [%d:%d], want [%d:%d]", anchor, caret, next.Start, next.End)
	}

	replaceFieldText(t, tt, "查找…", "Alpha")
	replaceFieldText(t, tt, "替换为…", "新章")
	if err := tt.Click("全部替换"); err != nil {
		t.Fatalf("replace all: %v", err)
	}
	tt.Frame()
	finalText := s.Body.String()
	if strings.Contains(finalText, "Alpha") || strings.Contains(finalText, "alpha") || strings.Contains(finalText, "ALPHA") {
		t.Fatalf("replace all left alpha variants: %q", finalText)
	}
	if !tt.HasText("已替换 3 处") {
		t.Fatalf("replace-all toast missing: %q", tt.Texts())
	}
	if len(s.Payload.Chapters) != 2 || s.Payload.Chapters[1].Title != "第二章 新章 新章 新章" {
		t.Fatalf("chapter scan after replace = %+v", s.Payload.Chapters)
	}
	if !s.Body.Modified() || s.saveTimer == nil {
		t.Fatalf("replace all did not schedule a save: modified=%v timer=%v", s.Body.Modified(), s.saveTimer)
	}
	if len(state.matches) != 0 || !tt.HasText("无匹配") {
		t.Fatalf("post-replace-all matches = %d, texts = %q", len(state.matches), tt.Texts())
	}

	if button, ok := tt.AccessByRole(ui.RoleButton, "全部替换"); !ok || !button.Disabled {
		t.Fatalf("replace-all button remained enabled with no matches: %+v, %v", button, ok)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if state.open.Peek() || tt.HasText("全部替换") {
		t.Fatalf("Escape did not close the find bar: %v %q", state.open.Peek(), tt.Texts())
	}

	focusManuscriptEditor(t, tt)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !state.open.Peek() {
		t.Fatal("Ctrl+F did not reopen the find bar from the editor")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if state.open.Peek() {
		t.Fatal("Escape from the focused editor did not close the find bar")
	}

	if err := tt.Click("查找"); err != nil {
		t.Fatalf("open find with header button: %v", err)
	}
	tt.Frame()
	if !state.open.Peek() {
		t.Fatal("查找 button did not open the find bar")
	}
	if err := tt.Click("查找"); err != nil {
		t.Fatalf("close find with header button: %v", err)
	}
	tt.Frame()
	if state.open.Peek() {
		t.Fatal("查找 button did not close the find bar")
	}
}

func TestManuscriptEnterReadingAtCurrentChapter(t *testing.T) {
	text := longTwoChapterManuscript()
	a, tt, id := setupManuscriptPage(t, text)
	s := a.session
	if len(s.Payload.Chapters) != 2 {
		t.Fatalf("chapters = %+v", s.Payload.Chapters)
	}
	chapter := s.Payload.Chapters[1]
	offset := runeOffsetOf(t, text, chapter.Title)
	s.Body.SetSelection(offset, offset)
	tt.Frame()
	tt.Frame()
	if current, ok := chapterAtCursor(s); !ok || current.ID != chapter.ID {
		t.Fatalf("cursor chapter before entering reader = %+v (%v), want %q at rune %d", current, ok, chapter.Title, offset)
	}

	if err := tt.Click("进入阅读"); err != nil {
		t.Fatalf("click enter reader: %v", err)
	}
	settlePage(tt)
	if got := a.router.Path(); got != routeRead(id) {
		t.Fatalf("path = %q, want %q", got, routeRead(id))
	}
	if s.Payload.ReaderOffset != chapter.Location {
		first, last := -1, -1
		if s.reader.ReaderList != nil {
			first, last = s.reader.ReaderList.Visible()
		}
		t.Fatalf("ReaderOffset = %d, want chapter location %d (visible=%d,%d)", s.Payload.ReaderOffset, chapter.Location, first, last)
	}
	saved, err := a.ws.Store().LoadPayload(id)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ReaderOffset != chapter.Location {
		t.Fatalf("saved ReaderOffset = %d, want %d", saved.ReaderOffset, chapter.Location)
	}
	current := s.reader.ReaderChapterAt(s.reader.readerTopOffset())
	if current == nil || current.ID != chapter.ID {
		t.Fatalf("reader top chapter = %+v, want %q", current, chapter.Title)
	}
}

func TestReaderEditOpensManuscriptAtCurrentChapter(t *testing.T) {
	text := longTwoChapterManuscript()
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	id := s.Project.ID
	s.Body.Set(text)
	s.SaveNow(a)
	if len(s.Payload.Chapters) != 2 {
		t.Fatalf("chapters = %+v", s.Payload.Chapters)
	}
	chapter := s.Payload.Chapters[1]
	a.router.Replace(routeRead(id))
	settlePage(tt)
	row, ok := tt.AccessByRole(ui.RoleButton, chapter.Title)
	if !ok {
		t.Fatalf("sidebar chapter %q is missing: %q", chapter.Title, tt.Texts())
	}
	tt.ClickAt(row.Bounds.Center())
	tt.Frame()
	tt.Frame()
	if current := s.reader.ReaderChapterAt(s.reader.readerTopOffset()); current == nil || current.ID != chapter.ID {
		first, last := -1, -1
		if s.reader.ReaderList != nil {
			first, last = s.reader.ReaderList.Visible()
		}
		t.Fatalf("reader opened on %+v, want chapter %q (offset=%d visible=%d,%d)",
			current, chapter.Title, s.Payload.ReaderOffset, first, last)
	}

	if err := tt.Click("编辑本章"); err != nil {
		t.Fatalf("click edit chapter: %v", err)
	}
	settlePage(tt)
	if got := a.router.Path(); got != routeManuscript(id) {
		t.Fatalf("path = %q, want %q", got, routeManuscript(id))
	}
	want := runeOffsetOf(t, text, chapter.Title)
	if anchor, caret := s.Body.Selection(); anchor != want || caret != want {
		t.Fatalf("manuscript cursor = [%d:%d], want chapter start at rune %d", anchor, caret, want)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText(chapter.Title) {
		t.Fatalf("manuscript header did not show current chapter %q: %q", chapter.Title, tt.Texts())
	}
}

func runeOffsetOf(t *testing.T, text, part string) int {
	t.Helper()
	before, _, ok := strings.Cut(text, part)
	if !ok {
		t.Fatalf("%q not found in %q", part, text)
	}
	return utf8.RuneCountInString(before)
}

func TestManuscriptBatchEditsUseNamedUndoSteps(t *testing.T) {
	original := "\u3000\u3000第一章 雨\n  线索一。\n\t线索二。\n    线索三。"
	trimmed := "第一章 雨\n线索一。\n线索二。\n线索三。"
	afterOne := strings.Replace(trimmed, "线索", "谜团", 1)
	replaced := strings.ReplaceAll(trimmed, "线索", "谜团")

	a, tt, _ := setupManuscriptPage(t, original)
	s := a.session

	if err := tt.Click("去首行缩进"); err != nil {
		t.Fatalf("trim indent: %v", err)
	}
	tt.Frame()
	if got := s.Body.String(); got != trimmed {
		t.Fatalf("trimmed manuscript = %q, want %q", got, trimmed)
	}
	if got := s.Body.UndoName(); got != "去首行缩进" {
		t.Fatalf("trim undo name = %q, want 去首行缩进", got)
	}
	if !s.Body.Undo() || s.Body.String() != original {
		t.Fatal("one undo did not restore the original indentation")
	}
	if got := s.Body.RedoName(); got != "去首行缩进" {
		t.Fatalf("trim redo name = %q, want 去首行缩进", got)
	}
	if !s.Body.Redo() || s.Body.String() != trimmed {
		t.Fatal("redo did not restore the trimmed manuscript")
	}
	tt.Frame()

	focusManuscriptEditor(t, tt)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	replaceFieldText(t, tt, "查找…", "线索")
	replaceFieldText(t, tt, "替换为…", "谜团")
	if err := tt.Click("替换"); err != nil {
		t.Fatalf("replace current: %v", err)
	}
	tt.Frame()
	if got := s.Body.String(); got != afterOne {
		t.Fatalf("single replacement = %q, want %q", got, afterOne)
	}
	if got := s.Body.UndoName(); got != "替换" {
		t.Fatalf("replace undo name = %q, want 替换", got)
	}
	if !s.Body.Undo() || s.Body.String() != trimmed {
		t.Fatal("one undo did not restore the pre-replace manuscript")
	}
	if got := s.Body.RedoName(); got != "替换" {
		t.Fatalf("replace redo name = %q, want 替换", got)
	}
	if !s.Body.Redo() || s.Body.String() != afterOne {
		t.Fatal("redo did not restore the single replacement")
	}
	tt.Frame()

	if err := tt.Click("全部替换"); err != nil {
		t.Fatalf("replace all: %v", err)
	}
	tt.Frame()
	if got := s.Body.String(); got != replaced {
		t.Fatalf("replace all = %q, want %q", got, replaced)
	}
	if got := s.Body.UndoName(); got != "全部替换" {
		t.Fatalf("replace-all undo name = %q, want 全部替换", got)
	}
	if !s.Body.Undo() || s.Body.String() != afterOne {
		t.Fatal("one undo did not take the whole replace-all batch back")
	}
	if got := s.Body.RedoName(); got != "全部替换" {
		t.Fatalf("replace-all redo name = %q, want 全部替换", got)
	}
	if !s.Body.Redo() || s.Body.String() != replaced {
		t.Fatal("redo did not restore the whole replace-all batch")
	}
}
