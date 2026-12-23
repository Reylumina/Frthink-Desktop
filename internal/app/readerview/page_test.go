package readerview

import (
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
		ProgressPercent:  42,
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

func TestRenderReaderParagraphsAndBodyUpdates(t *testing.T) {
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

	for _, want := range []string{"雾港", "第一章 启航", "第一段正文。", "42%", "2 章 · 1200 字"} {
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

func TestReaderSearchPopover(t *testing.T) {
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

func TestReaderDisplayPopover(t *testing.T) {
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

func TestReaderChapterDrawer(t *testing.T) {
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
	if err := tt.Click("第一章 启航"); err != nil {
		t.Fatalf("select chapter: %v", err)
	}
	tt.Frame()
	if selected.ID != "ch-1" {
		t.Fatalf("selected chapter = %+v, want ch-1", selected)
	}
	assertReactiveClean(t, tt)
}
