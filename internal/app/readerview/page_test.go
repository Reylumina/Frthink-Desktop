package readerview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
)

func assertReactiveClean(t *testing.T, tester *ui.Tester) {
	t.Helper()
	if reads := tester.Untracked(); len(reads) > 0 {
		t.Fatalf("untracked signal reads: %v", reads)
	}
	if effects := tester.StaticEffects(); len(effects) > 0 {
		t.Fatalf("static effects: %v", effects)
	}
}

func chapterDrawerSearchField(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Search && info.Bounds.W > 0 && info.Bounds.H > 0 {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func testTypography() Typography {
	return Typography{
		Font:         models.ReaderFontSystemDefault,
		FontFamily:   design.FontFamily,
		FontSize:     17,
		LineHeight:   1.7,
		ParagraphGap: 12,
	}
}

func testProps(paragraphs []models.Paragraph) Props {
	bodyRev := ui.NewSignal[uint64](0)
	fontRev := ui.NewSignal[uint64](0)
	query := ui.NewSignal("")
	searchOpen := ui.NewSignal(false)
	displayOpen := ui.NewSignal(false)
	moreOpen := ui.NewSignal(false)
	chapters := []models.Chapter{
		{ID: "ch-1", Title: "第一章 启航", Location: 0},
		{ID: "ch-2", Title: "第二章 回响", Location: 1},
	}
	typography := testTypography()
	return Props{
		Title:            "雾港",
		Meta:             "第一章 启航 · 1200 字",
		UIFont:           design.FontFamily,
		Chapters:         chapters,
		CurrentChapterID: "ch-1",
		ChapterLabel:     "第一章 启航",
		Progress:         42,
		WordCount:        1200,
		ShowTOCButton:    true,
		ReaderBandWidth:  720,
		BodyRev:          bodyRev,
		FontRev:          fontRev,
		Query:            query,
		SearchOpen:       searchOpen,
		DisplayOpen:      displayOpen,
		MoreOpen:         moreOpen,
		Typography:       func() Typography { return typography },
		TextWidth:        func() float32 { return 640 },
		ParagraphCount:   func() int { return len(paragraphs) },
		ParagraphAt:      func(i int) (models.Paragraph, bool) { return paragraphs[i], true },
		ParagraphUTF16:   func(i int) int { return paragraphs[i].UTF16 },
		ChapterAt: func(offset int) *models.Chapter {
			for i := range chapters {
				if chapters[i].Location == offset {
					return &chapters[i]
				}
			}
			return nil
		},
		MatchCount:    func() int { return 0 },
		MatchPosition: func() int { return 0 },
		MatchAt:       func(int) int { return -1 },
		HasBookmark:   func() bool { return false },
	}
}

func TestRenderParagraphsAndBodyUpdates(t *testing.T) {
	paragraphs := []models.Paragraph{
		{Text: "第一章 启航", UTF16: 0},
		{Text: "第一段正文。", UTF16: 7},
	}
	props := testProps(paragraphs)
	props.ParagraphCount = func() int { return len(paragraphs) }
	props.ParagraphAt = func(i int) (models.Paragraph, bool) { return paragraphs[i], true }
	props.ParagraphUTF16 = func(i int) int { return paragraphs[i].UTF16 }
	var mounted *ui.ListElement[int, int]
	props.OnListReady = func(list *ui.ListElement[int, int]) { mounted = list }
	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"雾港", "第一章 启航", "第一段正文。", "42.0%", "2 章 · 1200 字"} {
		if !tt.HasText(want) {
			t.Fatalf("reader is missing %q: %q", want, tt.Texts())
		}
	}
	if mounted == nil {
		t.Fatal("reader paragraph list was not mounted")
	}

	paragraphs = append(paragraphs, models.Paragraph{Text: "第二段正文。", UTF16: 30})
	props.BodyRev.Set(1)
	tt.Frame()
	if !tt.HasText("第二段正文。") {
		t.Fatalf("reader body did not follow BodyRev: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestSearchPopover(t *testing.T) {
	paragraphs := []models.Paragraph{
		{Text: "雨落在走廊上。", UTF16: 0},
		{Text: "另有一处线索。", UTF16: 10},
		{Text: "第二处线索。", UTF16: 20},
	}
	props := testProps(paragraphs)
	matches := []int{}
	position := 0
	props.MatchCount = func() int { return len(matches) }
	props.MatchPosition = func() int { return position }
	props.MatchAt = func(i int) int {
		if i < 0 || i >= len(matches) {
			return -1
		}
		return matches[i]
	}
	props.OnSearchQueryChange = func(query string) {
		if query == "" {
			matches = nil
		} else {
			matches = []int{1, 2}
		}
		position = 0
		props.BodyRev.Set(props.BodyRev.Peek() + 1)
	}
	props.OnNextMatch = func() {
		if len(matches) > 0 {
			position = (position + 1) % len(matches)
		}
		props.BodyRev.Set(props.BodyRev.Peek() + 1)
	}
	props.OnPreviousMatch = func() {
		if len(matches) > 0 {
			position = (position + len(matches) - 1) % len(matches)
		}
		props.BodyRev.Set(props.BodyRev.Peek() + 1)
	}

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("搜索正文"); err != nil {
		t.Fatalf("open reader search: %v", err)
	}
	tt.Frame()
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Search && info.Bounds.W > 0 {
			tt.ClickAt(info.Bounds.Center())
			tt.Frame()
			break
		}
	}
	tt.Type("线索")
	tt.Frame()
	if !tt.HasText("第 1 / 2 处") {
		t.Fatalf("search status missing: %q", tt.Texts())
	}
	if err := tt.Click("下一处"); err != nil {
		t.Fatalf("jump to next match: %v", err)
	}
	tt.Frame()
	if !tt.HasText("第 2 / 2 处") {
		t.Fatalf("next match status missing: %q", tt.Texts())
	}
	if err := tt.Click("上一处"); err != nil {
		t.Fatalf("jump to previous match: %v", err)
	}
	tt.Frame()
	if !tt.HasText("第 1 / 2 处") {
		t.Fatalf("previous match status missing: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestDisplayPopover(t *testing.T) {
	props := testProps([]models.Paragraph{{Text: "正文。", UTF16: 0}})
	typography := testTypography()
	fontRev := props.FontRev
	props.Typography = func() Typography { return typography }
	var chosen models.ReaderFontChoice
	props.OnSelectReaderFont = func(choice models.ReaderFontChoice) {
		chosen = choice
		typography.Font = choice
		typography.FontFamily = fontFamilyFor(choice)
		fontRev.Set(fontRev.Peek() + 1)
	}
	darkPage := false
	props.OnDarkPageChange = func(enabled bool) { darkPage = enabled }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("阅读显示"); err != nil {
		t.Fatalf("open display popover: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"阅读显示", "字体", "阅读字号", "阅读行距", "阅读段距", "护眼深色纸张"} {
		if !tt.HasText(want) {
			t.Fatalf("display popover is missing %q: %q", want, tt.Texts())
		}
	}
	font := models.ReaderFontWenkai
	if err := tt.Click(font.Title()); err != nil {
		t.Fatalf("select reader font: %v", err)
	}
	tt.Frame()
	if chosen != font {
		t.Fatalf("chosen reader font = %q, want %q", chosen, font)
	}
	if selected, ok := tt.AccessByRole(ui.RoleButton, font.Title()); !ok || !selected.Selected {
		t.Fatalf("selected font is not highlighted: %+v, %v", selected, ok)
	}
	if err := tt.Click("护眼深色纸张"); err != nil {
		t.Fatalf("toggle dark page: %v", err)
	}
	tt.Frame()
	if !darkPage {
		t.Fatal("dark page toggle did not invoke its callback")
	}
	assertReactiveClean(t, tt)
}

func TestChapterDrawer(t *testing.T) {
	props := testProps([]models.Paragraph{{Text: "正文。", UTF16: 0}})
	props.InlineChapters = true
	props.CurrentChapterID = "ch-2"
	var selected models.Chapter
	props.OnSelectChapter = func(chapter models.Chapter) { selected = chapter }

	tt := ui.NewTester(func() { Render(props) }, 800, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"目录", "2 章", "第一章 启航", "第二章 回响"} {
		if !tt.HasText(want) {
			t.Fatalf("chapter drawer is missing %q: %q", want, tt.Texts())
		}
	}
	if current, ok := tt.AccessByRole(ui.RoleButton, "第二章 回响"); !ok || !current.Selected {
		t.Fatalf("current chapter is not highlighted: %+v, %v", current, ok)
	}
	if _, ok := chapterDrawerSearchField(tt); ok {
		t.Fatal("two chapters should not display the chapter search field")
	}
	if err := tt.Click("第一章 启航"); err != nil {
		t.Fatalf("select chapter: %v", err)
	}
	tt.Frame()
	if selected.ID != "ch-1" {
		t.Fatalf("selected chapter = %+v, want ch-1", selected)
	}
	assertReactiveClean(t, tt)
}

func TestChapterDrawerSearchAndLongTitle(t *testing.T) {
	chapters := make([]models.Chapter, 8)
	for i := range chapters {
		chapters[i] = models.Chapter{
			ID:       fmt.Sprintf("ch-%d", i+1),
			Title:    fmt.Sprintf("第%d章 章节", i+1),
			Location: i * 100,
		}
	}
	longTitle := "第八章 " + strings.Repeat("很长的章节标题", 8)
	chapters[7].Title = longTitle
	props := testProps([]models.Paragraph{{Text: "正文。", UTF16: 0}})
	props.Chapters = chapters
	props.InlineChapters = true
	props.CurrentChapterID = "ch-8"
	var selected models.Chapter
	props.OnSelectChapter = func(chapter models.Chapter) { selected = chapter }

	tt := ui.NewTester(func() { Render(props) }, 800, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("8 章") {
		t.Fatalf("chapter count missing: %q", tt.Texts())
	}
	field, ok := chapterDrawerSearchField(tt)
	if !ok {
		t.Fatalf("more than six chapters should display the chapter search field: %q", tt.Texts())
	}
	if current, ok := tt.AccessByRole(ui.RoleButton, longTitle); !ok || !current.Selected {
		t.Fatalf("current chapter is not highlighted: %+v, %v", current, ok)
	}
	titleRect, ok := tt.Find(longTitle)
	if !ok {
		t.Fatalf("long chapter title is missing: %q", tt.Texts())
	}
	if titleRect.H > 40 {
		t.Fatalf("long chapter title wrapped to height %.1f", titleRect.H)
	}

	tt.ClickAt(field.Bounds.Center())
	tt.Frame()
	tt.Type("第八章")
	tt.Frame()
	if current, ok := tt.AccessByRole(ui.RoleButton, longTitle); !ok || !current.Selected {
		t.Fatalf("filtered current chapter is missing or not highlighted: %+v, %v", current, ok)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "第一章 章节"); ok {
		t.Fatal("a non-matching chapter remained visible after filtering")
	}
	if err := tt.Click(longTitle); err != nil {
		t.Fatalf("select filtered chapter: %v", err)
	}
	tt.Frame()
	if selected.ID != "ch-8" {
		t.Fatalf("selected chapter = %+v, want ch-8", selected)
	}

	field, ok = chapterDrawerSearchField(tt)
	if !ok {
		t.Fatal("chapter search field disappeared after selecting a chapter")
	}
	tt.ClickAt(field.Bounds.Center())
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Type("不存在")
	tt.Frame()
	if !tt.HasText("没有匹配的章节") {
		t.Fatalf("empty chapter search state missing: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestKeyboardShortcutsAndEditAction(t *testing.T) {
	props := testProps([]models.Paragraph{{Text: "正文。", UTF16: 0}})
	edits, previous, next, back := 0, 0, 0, 0
	props.OnEdit = func() { edits++ }
	props.OnPreviousChapter = func() { previous++ }
	props.OnNextChapter = func() { next++ }
	props.OnBack = func() { back++ }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("编辑本章"); err != nil {
		t.Fatalf("click edit chapter: %v", err)
	}
	tt.Frame()
	if edits != 1 {
		t.Fatalf("edit action ran %d times, want 1", edits)
	}

	tt.Key(0, ui.KeyBracketRight)
	tt.Frame()
	if next != 1 {
		t.Fatalf("] moved %d chapters forward, want 1", next)
	}
	tt.Key(0, ui.KeyBracketLeft)
	tt.Frame()
	if previous != 1 {
		t.Fatalf("[ moved %d chapters backward, want 1", previous)
	}

	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !props.SearchOpen.Peek() {
		t.Fatal("Ctrl+F did not open the reader search popover")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if props.SearchOpen.Peek() || back != 0 {
		t.Fatalf("Escape with search open left open=%v back=%d", props.SearchOpen.Peek(), back)
	}

	props.DisplayOpen.Set(true)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if props.DisplayOpen.Peek() || back != 0 {
		t.Fatalf("Escape with display open left open=%v back=%d", props.DisplayOpen.Peek(), back)
	}

	props.MoreOpen.Set(true)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if props.MoreOpen.Peek() || back != 0 {
		t.Fatalf("Escape with more open left open=%v back=%d", props.MoreOpen.Peek(), back)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if back != 1 {
		t.Fatalf("Escape with no popover called back %d times, want 1", back)
	}

	translated := testProps([]models.Paragraph{{Text: "Body.", UTF16: 0}})
	translated.TranslationMode = true
	translated.TranslatedParagraphs = func() []models.Paragraph {
		return []models.Paragraph{{Text: "第一段译文。", UTF16: 0}, {Text: "第二段译文。", UTF16: 6}}
	}
	translatedTT := ui.NewTester(func() { Render(translated) }, 1280, 820)
	t.Cleanup(translatedTT.Close)
	translatedTT.Frame()
	translatedTT.Key(ui.Cmd, ui.KeyF)
	translatedTT.Frame()
	if !translated.SearchOpen.Peek() {
		t.Fatal("Ctrl+F did not open search in translation mode")
	}
	if !translatedTT.HasText("上一段") || !translatedTT.HasText("下一段") {
		t.Fatalf("translation mode missing paragraph step buttons: %q", translatedTT.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestChapterNavButtons(t *testing.T) {
	props := testProps([]models.Paragraph{{Text: "正文。", UTF16: 0}})
	props.CanPreviousChapter = false
	props.CanNextChapter = true
	prevClicks, nextClicks := 0, 0
	props.OnPreviousChapter = func() { prevClicks++ }
	props.OnNextChapter = func() { nextClicks++ }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	prevBtn, ok := tt.AccessByRole(ui.RoleButton, "上一章")
	if !ok || !prevBtn.Disabled {
		t.Fatalf("expected disabled 上一章 button: %+v, %v", prevBtn, ok)
	}
	nextBtn, ok := tt.AccessByRole(ui.RoleButton, "下一章")
	if !ok || nextBtn.Disabled {
		t.Fatalf("expected enabled 下一章 button: %+v, %v", nextBtn, ok)
	}
	if err := tt.Click("下一章"); err != nil {
		t.Fatalf("click next chapter: %v", err)
	}
	tt.Frame()
	if nextClicks != 1 || prevClicks != 0 {
		t.Fatalf("clicks prev=%d next=%d, want 0/1", prevClicks, nextClicks)
	}
	assertReactiveClean(t, tt)
}

func TestMultiBookmarksPopover(t *testing.T) {
	bookmarks := []models.ReaderBookmark{
		{ID: "bm-1", Offset: 12, Label: "第一章 启航"},
		{ID: "bm-2", Offset: 48, Label: "第二章 回响"},
	}
	var jumped, deleted string
	props := testProps([]models.Paragraph{{Text: "正文。", UTF16: 0}})
	props.Bookmarks = func() []models.ReaderBookmark { return bookmarks }
	props.HasBookmark = func() bool { return len(bookmarks) > 0 }
	props.OnJumpBookmarkItem = func(bm models.ReaderBookmark) { jumped = bm.ID }
	props.OnDeleteBookmarkItem = func(bm models.ReaderBookmark) {
		deleted = bm.ID
		filtered := bookmarks[:0]
		for _, item := range bookmarks {
			if item.ID != bm.ID {
				filtered = append(filtered, item)
			}
		}
		bookmarks = filtered
		props.BodyRev.Set(props.BodyRev.Peek() + 1)
	}

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("更多阅读操作"); err != nil {
		t.Fatalf("open more popover: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"在此处加书签", "第一章 启航", "第二章 回响", "跳到书签", "清除书签"} {
		if !tt.HasText(want) {
			t.Fatalf("bookmark popover missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("删除书签 第一章 启航"); err != nil {
		t.Fatalf("delete first bookmark: %v", err)
	}
	tt.Frame()
	if deleted != "bm-1" {
		t.Fatalf("deleted = %q, want bm-1", deleted)
	}
	if err := tt.Click("第二章 回响"); err != nil {
		t.Fatalf("jump to second bookmark: %v", err)
	}
	tt.Frame()
	if jumped != "bm-2" {
		t.Fatalf("jumped = %q, want bm-2", jumped)
	}
	assertReactiveClean(t, tt)
}

func TestParagraphStepAndContinuationAnchor(t *testing.T) {
	props := testProps([]models.Paragraph{
		{Text: "第一段。", UTF16: 0},
		{Text: "第二段。", UTF16: 5},
	})
	props.HasContinuationAnchor = true
	var prevPara, nextPara, jumpedAnchor int
	props.OnPreviousParagraph = func() { prevPara++ }
	props.OnNextParagraph = func() { nextPara++ }
	props.OnJumpContinuationAnchor = func() { jumpedAnchor++ }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"上一段", "下一段", "跳到续写锚点"} {
		if !tt.HasText(want) {
			t.Fatalf("reader missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("上一段"); err != nil {
		t.Fatalf("click prev paragraph: %v", err)
	}
	if err := tt.Click("下一段"); err != nil {
		t.Fatalf("click next paragraph: %v", err)
	}
	if err := tt.Click("跳到续写锚点"); err != nil {
		t.Fatalf("click jump continuation anchor: %v", err)
	}
	if prevPara != 1 || nextPara != 1 || jumpedAnchor != 1 {
		t.Fatalf("callbacks prev=%d next=%d anchor=%d, want 1/1/1", prevPara, nextPara, jumpedAnchor)
	}

	if err := tt.Click("更多阅读操作"); err != nil {
		t.Fatalf("open more popover: %v", err)
	}
	tt.Frame()
	if !tt.HasText("跳到续写锚点") {
		t.Fatalf("more popover missing continuation anchor action: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestConvertChineseQuotes(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{`无引号`, `无引号`},
		{`"你好"`, `“你好”`},
		{`'世界'`, `‘世界’`},
		{`"他说'你好'。"`, `“他说‘你好’。”`},
		{`don't "stop"`, `don't “stop”`},
	}
	for _, tc := range cases {
		if got := convertChineseQuotes(tc.in); got != tc.want {
			t.Errorf("convertChineseQuotes(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTranslationDisplayToggles(t *testing.T) {
	props := testProps([]models.Paragraph{{Text: "Original.", UTF16: 0}})
	props.TranslationMode = true
	props.TranslationTypeset = true
	props.TranslationChineseQuotes = false
	props.TranslatedParagraphs = func() []models.Paragraph {
		return []models.Paragraph{{Text: `他说"你好"。`, UTF16: 0}}
	}
	var typesetChanged, quotesChanged bool
	var typesetVal, quotesVal bool
	props.OnTranslationTypesetChange = func(v bool) {
		typesetChanged = true
		typesetVal = v
	}
	props.OnTranslationChineseQuotesChange = func(v bool) {
		quotesChanged = true
		quotesVal = v
	}

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasExactText("\u3000\u3000他说\"你好\"。") {
		t.Fatalf("expected indented straight-quote translation, got: %q", tt.Texts())
	}
	if err := tt.Click("阅读显示"); err != nil {
		t.Fatalf("open display popover: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"译文首行缩进排版", "中文弯引号转换"} {
		if !tt.HasText(want) {
			t.Fatalf("translation display popover missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("译文首行缩进排版"); err != nil {
		t.Fatalf("toggle typeset: %v", err)
	}
	tt.Frame()
	if !typesetChanged || typesetVal {
		t.Fatalf("typeset toggle got changed=%v val=%v, want true/false", typesetChanged, typesetVal)
	}
	if err := tt.Click("中文弯引号转换"); err != nil {
		t.Fatalf("toggle chinese quotes: %v", err)
	}
	tt.Frame()
	if !quotesChanged || !quotesVal {
		t.Fatalf("quotes toggle got changed=%v val=%v, want true/true", quotesChanged, quotesVal)
	}
	assertReactiveClean(t, tt)

	// Re-render with typeset off and Chinese quotes on.
	props2 := testProps([]models.Paragraph{{Text: "Original.", UTF16: 0}})
	props2.TranslationMode = true
	props2.TranslationTypeset = false
	props2.TranslationChineseQuotes = true
	props2.TranslatedParagraphs = props.TranslatedParagraphs
	tt2 := ui.NewTester(func() { Render(props2) }, 1280, 820)
	t.Cleanup(tt2.Close)
	tt2.Frame()
	if !tt2.HasExactText("他说“你好”。") {
		t.Fatalf("expected unindented curly-quote translation, got: %q", tt2.Texts())
	}
	assertReactiveClean(t, tt2)
}

func TestTranslationBookmarkJump(t *testing.T) {
	props := testProps([]models.Paragraph{{Text: "Original.", UTF16: 0}})
	props.TranslationMode = true
	props.TranslatedParagraphs = func() []models.Paragraph {
		return []models.Paragraph{
			{Text: "第一段译文。", UTF16: 0},
			{Text: "第二段译文。", UTF16: 7},
		}
	}
	bm := []models.ReaderBookmark{{ID: "translation-bookmark", Offset: 1, Label: "第二段译文。"}}
	props.HasBookmark = func() bool { return len(bm) > 0 }
	props.Bookmarks = func() []models.ReaderBookmark { return bm }
	var setCalled, jumpCalled, clearCalled int
	props.OnSetBookmark = func() { setCalled++ }
	props.OnJumpBookmark = func() { jumpCalled++ }
	props.OnClearBookmark = func() { clearCalled++ }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("更多阅读操作"); err != nil {
		t.Fatalf("open more popover: %v", err)
	}
	tt.Frame()
	if err := tt.Click("在此处加书签"); err != nil {
		t.Fatalf("click set bookmark: %v", err)
	}
	tt.Frame()
	if err := tt.Click("更多阅读操作"); err != nil {
		t.Fatalf("reopen more popover: %v", err)
	}
	tt.Frame()
	if err := tt.Click("跳到书签"); err != nil {
		t.Fatalf("click jump bookmark: %v", err)
	}
	tt.Frame()
	if err := tt.Click("更多阅读操作"); err != nil {
		t.Fatalf("reopen more popover for clear: %v", err)
	}
	tt.Frame()
	if err := tt.Click("清除书签"); err != nil {
		t.Fatalf("click clear bookmark: %v", err)
	}
	tt.Frame()
	if setCalled != 1 || jumpCalled != 1 || clearCalled != 1 {
		t.Fatalf("callbacks set=%d jump=%d clear=%d, want 1/1/1", setCalled, jumpCalled, clearCalled)
	}
	assertReactiveClean(t, tt)
}
