package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

func TestInsertAtCursor(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Editor.Set("Hello world")
	s.EditorState.SetSelections(editor.Selection{Anchor: 5, Head: 5})
	s.Insert(a, models.NewChatMessage(models.RoleAssistant, " there"))
	if got := s.Editor.String(); got != "Hello there world" {
		t.Fatalf("manuscript = %q", got)
	}
	if got := s.EditorState.Cursor(); got != len("Hello there") {
		t.Fatalf("cursor = %d", got)
	}
	if len(s.Payload.BodyAppendReceipts) != 1 || s.Payload.BodyAppendReceipts[0].Location != 5 {
		t.Fatalf("receipts = %+v", s.Payload.BodyAppendReceipts)
	}
	receipt := s.Payload.LastBodyAppendUndo
	if receipt == nil || receipt.GraphNodeID == "" || s.NarrativeGraph.HeadNodeID != receipt.GraphNodeID {
		t.Fatalf("graph commit = %+v head=%s", receipt, s.NarrativeGraph.HeadNodeID)
	}
	graphNode := receipt.GraphNodeID
	s.UndoInsert(a)
	if got := s.Editor.String(); got != "Hello world" {
		t.Fatalf("after undo = %q", got)
	}
	if _, ok := s.NarrativeGraph.Nodes[graphNode]; ok {
		t.Fatal("commit node survived undo")
	}
	if s.Payload.LastBodyAppendRedo == nil {
		t.Fatal("redo receipt missing")
	}
	s.RedoInsert(a)
	if got := s.Editor.String(); got != "Hello there world" {
		t.Fatalf("after redo = %q", got)
	}
	if _, ok := s.NarrativeGraph.Nodes[graphNode]; !ok || s.NarrativeGraph.HeadNodeID != graphNode {
		t.Fatalf("commit node not restored: head=%s", s.NarrativeGraph.HeadNodeID)
	}
	if got := s.EditorState.Cursor(); got != len("Hello there") {
		t.Fatalf("redo cursor = %d", got)
	}
}

func TestWriterPOVPanelSetsCharacter(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.NarrativeState.EntityPages["c1"] = narrative.NewEntityPage("c1", narrative.EntityCharacter, "某人")
	tt.Frame()
	if err := tt.Click("视角"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("某人"); err != nil {
		t.Fatal(err)
	}
	if s.NarrativeState.ActivePOVCharacterID == nil || *s.NarrativeState.ActivePOVCharacterID != "c1" {
		t.Fatalf("pov = %v", s.NarrativeState.ActivePOVCharacterID)
	}
}

func TestWriterMaterialsPanel(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	if err := tt.Click("资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("写作资料") || !tt.HasText("正文发送范围") {
		t.Fatalf("materials = %q", tt.Texts())
	}
}

func TestSceneBoundaryAtCursor(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Editor.Set("0123456789")
	s.EditorState.SetSelections(editor.Selection{Anchor: 4, Head: 4})
	tt.Frame()
	if err := tt.Click("范围"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("从光标起"); err != nil {
		t.Fatal(err)
	}
	if s.Payload.SceneBoundaryOffset == nil || *s.Payload.SceneBoundaryOffset != 4 {
		t.Fatalf("boundary = %v", s.Payload.SceneBoundaryOffset)
	}
}

func TestUTF16Suffix(t *testing.T) {
	if got := utf16Suffix("a🙂b", 1); got != "🙂b" {
		t.Fatalf("suffix = %q", got)
	}
	if got := utf16Suffix("a🙂b", 3); got != "b" {
		t.Fatalf("suffix after surrogate = %q", got)
	}
}

func TestRewriteAppliesToSelection(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Editor.Set("hello world")
	s.EditorState.SetSelections(editor.Selection{Anchor: 0, Head: 5})
	a.beginRewrite(s)
	if a.rewriteSelected != "hello" {
		t.Fatalf("selected = %q", a.rewriteSelected)
	}
	a.rewriteInstruction = "更简洁"
	messages := a.rewriteMessages(s)
	if len(messages) != 2 || !strings.Contains(messages[1].Content, "【待改写片段】\nhello") || !strings.Contains(messages[1].Content, "更简洁") {
		t.Fatalf("messages = %+v", messages)
	}
	a.rewriteResult = "hi"
	a.applyRewrite(s)
	if got := s.Editor.String(); got != "hi world" {
		t.Fatalf("manuscript = %q", got)
	}
	if got := s.EditorState.Cursor(); got != 2 {
		t.Fatalf("cursor = %d", got)
	}
}

func TestPruneMessageReplacesOutgoingContent(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Payload.Messages = []models.ChatMessage{models.NewChatMessage(models.RoleUser, "原始问题")}
	tt.Frame()
	a.beginPrune(s, s.Payload.Messages[0].ID)
	if !a.pruneOpen {
		t.Fatal("prune dialog did not open")
	}
	a.pruneDraft = "客观前情"
	a.savePrune(s)
	if a.pruneOpen || s.Payload.Messages[0].ContextMode != models.MessageContextSummaryOnly {
		t.Fatalf("message = %+v open=%v", s.Payload.Messages[0], a.pruneOpen)
	}
	if s.Payload.Messages[0].PrunedSummary != "客观前情" {
		t.Fatalf("summary = %q", s.Payload.Messages[0].PrunedSummary)
	}
}

func TestSyncChunkEndPrefersParagraphBreak(t *testing.T) {
	runes := []rune("aaaa\nbbbb\ncccc")
	end := syncChunkEnd(runes, 0, 9)
	if end != 10 {
		t.Fatalf("end = %d, want 10", end)
	}
	if end = syncChunkEnd(runes, 0, 100); end != len(runes) {
		t.Fatalf("end = %d", end)
	}
}

func TestAutoConsolidateAfterSync(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.NarrativeState.Pyramid.RecentSceneCards = []string{"一", "二", "三", "四", "五", "六"}
	a.autoConsolidateAfterSync(s)
	if len(s.NarrativeState.Pyramid.RecentSceneCards) != 0 || len(s.NarrativeState.Pyramid.ClosedPlotlines) == 0 {
		t.Fatalf("pyramid = %+v", s.NarrativeState.Pyramid)
	}
}

func TestWriterCompactHeaderHasMoreMenu(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 820)
	newBook(t, tt)
	tt.Frame()
	if !tt.HasText("更多") {
		t.Fatalf("compact header = %q", tt.Texts())
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("关闭书项目") || !tt.HasText("提示词回看") || !tt.HasText("行文观感") {
		t.Fatalf("more menu = %q", tt.Texts())
	}
}

func TestRailAndFocusShortcuts(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if tt.HasText("书架") {
		t.Fatalf("rail still visible: %q", tt.Texts())
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	if tt.HasText("码字机") {
		t.Fatalf("chat still visible in focus mode: %q", tt.Texts())
	}
}

func TestCommandPaletteOpensAndNavigates(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !tt.HasText("打开设置") || !tt.HasText("打开当前创作") {
		t.Fatalf("palette = %q", tt.Texts())
	}
	if err := tt.Click("打开设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/settings" {
		t.Fatalf("path = %q", a.router.Path())
	}
}

func TestLibraryCardContextMenu(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	a.router.Push("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	rightClickShelfCard(t, tt, "雨夜手记")
	if !tt.HasText("移到回收站") || !tt.HasText("编辑信息") {
		t.Fatalf("menu = %q", tt.Texts())
	}
}

// rightClickShelfCard opens the card's menu where the card is, rather than at a
// coordinate that only happens to land on a shelf of the right width. The card
// names itself to assistive technology, so the sidebar row with the same title
// is not mistaken for it.
func rightClickShelfCard(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	info, ok := shelfCardAccess(tt, title)
	if !ok {
		t.Fatalf("the card %q is not on the shelf: %q", title, tt.Texts())
	}
	rect := info.Bounds
	tt.RightClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
}

// shelfCardAccess finds the shelf card by name. The sidebar row above it carries
// the same title, and while a menu owns the input the card itself may be hidden
// from the accessibility tree, so a match inside the sidebar is skipped.
func shelfCardAccess(tt *ui.Tester, title string) (ui.AccessInfo, bool) {
	var best ui.AccessInfo
	found := false
	for _, info := range tt.AccessAll() {
		if info.Name != title {
			continue
		}
		if info.Bounds.X+info.Bounds.W <= SidebarWidthWide+1 {
			continue
		}
		if !found || info.Bounds.Y > best.Bounds.Y {
			best, found = info, true
		}
	}
	return best, found
}

// TestLibraryContextMenuFromKeyboard covers the drawn menu's keyboard path on
// the app's own menu content: arrows move the highlighted item, Escape closes
// without acting, and Enter runs the item the highlight reached.
func TestLibraryContextMenuFromKeyboard(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	a.router.Push("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	rightClickShelfCard(t, tt, "雨夜手记")
	if !tt.HasText("移到回收站") {
		t.Fatalf("menu did not open: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.Focused("继续写") {
		t.Fatalf("the first arrow left no item highlighted: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("移到回收站") {
		t.Fatalf("Escape left the menu open: %q", tt.Texts())
	}
	if len(a.visibleProjects(false)) != 1 {
		t.Fatalf("Escape ran an item: %d projects left", len(a.visibleProjects(false)))
	}

	rightClickShelfCard(t, tt, "雨夜手记")
	// End reaches the last item, the trash action, past the separator.
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := len(a.visibleProjects(false)); got != 0 {
		t.Fatalf("Enter did not trash the book: %d projects left", got)
	}
	if !a.toastShown("已移入回收站") {
		t.Fatalf("no toast after the menu item ran: %q", tt.Texts())
	}
}

// toastShown reports whether the toast currently carries want.
func (a *App) toastShown(want string) bool { return a.toast == want }

func TestChapterByteOffsetsRespectBodyWindow(t *testing.T) {
	prefix := "第一章 开始\n\n雨落。\n\n"
	text := "第二章 之后\n\n🙂 继续"
	s := &Session{Payload: models.NewProjectPayload()}
	s.Payload.Chapters = []models.Chapter{
		{Location: 0},
		{Location: models.UTF16Length(prefix)},
	}
	s.BodyWindow = &BodyWindow{StartUTF16: models.UTF16Length(prefix)}

	offsets := s.chapterByteOffsetsFor(text)
	if len(offsets) != 2 || offsets[0] != -1 || offsets[1] != 0 {
		t.Fatalf("offsets = %v, want [-1 0]", offsets)
	}
}

func TestChapterByteOffsetsUseUTF16Locations(t *testing.T) {
	text := "第一章 开始\n\n雨落。\n\n第二章 之后\n\n🙂 继续"
	start := strings.Index(text, "第二章")
	s := &Session{Payload: models.NewProjectPayload()}
	s.Payload.Chapters = []models.Chapter{
		{Location: 0},
		{Location: models.UTF16Length(text[:start])},
	}

	offsets := s.chapterByteOffsetsFor(text)
	if len(offsets) != 2 || offsets[0] != 0 || offsets[1] != start {
		t.Fatalf("offsets = %v, want [0 %d]", offsets, start)
	}
	if again := s.chapterByteOffsetsFor(text); len(again) != 2 || again[1] != start {
		t.Fatalf("cached offsets = %v", again)
	}
}
