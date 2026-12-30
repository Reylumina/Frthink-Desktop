package app

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

func TestInsertAtCursor(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Body.Set("Hello world")
	s.Body.SetSelection(5, 5)
	s.Insert(a, models.NewChatMessage(models.RoleAssistant, " there"))
	if got := s.Body.String(); got != "Hello there world" {
		t.Fatalf("manuscript = %q", got)
	}
	if got := s.Body.Cursor(); got != len("Hello there") {
		t.Fatalf("cursor = %d", got)
	}
	if len(s.Payload.BodyAppendReceipts) != 1 || s.Payload.BodyAppendReceipts[0].Location != 5 {
		t.Fatalf("receipts = %+v", s.Payload.BodyAppendReceipts)
	}
	if s.Payload.LastBodyAppendUndo == nil {
		t.Fatal("undo receipt missing")
	}
	s.UndoInsert(a)
	if got := s.Body.String(); got != "Hello world" {
		t.Fatalf("after undo = %q", got)
	}
	if s.Payload.LastBodyAppendRedo == nil {
		t.Fatal("redo receipt missing")
	}
	s.RedoInsert(a)
	if got := s.Body.String(); got != "Hello there world" {
		t.Fatalf("after redo = %q", got)
	}
	if got := s.Body.Cursor(); got != len("Hello there") {
		t.Fatalf("redo cursor = %d", got)
	}
}

func TestRewriteSelectionUsesRuneOffsets(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("边界")
	s := a.session
	text := "a🙂b"
	s.Body.Set(text)
	// The second rune is the complete emoji, including its surrogate pair.
	s.Body.SetSelection(1, 2)

	a.rewrite.begin(s)

	if !a.rewrite.open.Peek() {
		t.Fatalf("rewrite did not open: %q", a.pendingToasts)
	}
	if a.rewrite.selected != "🙂" {
		t.Fatalf("rewriteSelected = %q, want the complete emoji", a.rewrite.selected)
	}
}

func TestUTF16ConversionFloorsInsideSurrogate(t *testing.T) {
	text := "a🙂b"
	if got := runeOffsetForUTF16(text, -3); got != 0 {
		t.Fatalf("negative offset = %d, want 0", got)
	}
	if got := runeOffsetForUTF16(text, 2); got != 1 {
		t.Fatalf("mid-surrogate offset = %d, want 1", got)
	}
	if got := runeOffsetForUTF16(text, 3); got != 2 {
		t.Fatalf("after surrogate offset = %d, want 2", got)
	}
	if got := runeOffsetForUTF16(text, 99); got != 3 {
		t.Fatalf("past-end offset = %d, want 3", got)
	}
	if got := utf16PrefixLength(text, 2); got != 3 {
		t.Fatalf("prefix units = %d, want 3", got)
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
	s.Body.Set("hello world")
	s.Body.SetSelection(0, 5)
	a.rewrite.begin(s)
	if a.rewrite.selected != "hello" {
		t.Fatalf("selected = %q", a.rewrite.selected)
	}
	a.rewrite.instruction = "更简洁"
	messages := a.rewrite.messages(s)
	if len(messages) != 2 || !strings.Contains(messages[1].Content, "【待改写片段】\nhello") || !strings.Contains(messages[1].Content, "更简洁") {
		t.Fatalf("messages = %+v", messages)
	}
	a.rewrite.result = "hi"
	a.rewrite.apply(s)
	if got := s.Body.String(); got != "hi world" {
		t.Fatalf("manuscript = %q", got)
	}
	if got := s.Body.Cursor(); got != 2 {
		t.Fatalf("cursor = %d", got)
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
	if !tt.HasText("关闭书项目") || !tt.HasText("提示词回看") {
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

func TestWriterProviderSetupOpensProviderSettings(t *testing.T) {
	a, tt := newBookTester(t, 1280, 820)
	a.router.Replace(settingsRoute(settingsTabAppearance))
	a.showWriterPage()
	tt.Frame()
	if err := tt.Click("模型与思考"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("打开设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/settings" || a.settingsCtrl.currentSettingsTab() != settingsTabProviders || !tt.HasText("服务地址") {
		t.Fatalf("settings destination = %q / tab %d / texts %q", a.router.Path(), a.settingsCtrl.currentSettingsTab(), tt.Texts())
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
	tt.RightClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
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
	if len(a.shelf.visibleProjects(false)) != 1 {
		t.Fatalf("Escape ran an item: %d projects left", len(a.shelf.visibleProjects(false)))
	}

	rightClickShelfCard(t, tt, "雨夜手记")
	// End reaches the last item, the trash action, past the separator.
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := len(a.shelf.visibleProjects(false)); got != 0 {
		t.Fatalf("Enter did not trash the book: %d projects left", got)
	}
	if !tt.HasText("已移入回收站") {
		t.Fatalf("no toast after the menu item ran: %q", tt.Texts())
	}
}

func TestToastStackingAndDismiss(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.Toast("第一条")
	a.Toast("第二条")
	a.Toast("第三条")
	a.Toast("第四条")
	tt.Frame()

	closeButtons := func() int {
		return len(byRole(tt, ui.RoleButton, "关闭提示"))
	}
	if got := closeButtons(); got != toastStackLimit {
		t.Fatalf("visible toasts = %d, want %d", got, toastStackLimit)
	}
	if tt.HasText("第一条") {
		t.Fatalf("oldest toast should have been evicted: %q", tt.Texts())
	}
	for _, want := range []string{"第二条", "第三条", "第四条"} {
		if !tt.HasText(want) {
			t.Fatalf("missing stacked toast %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("关闭提示"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// MyGo keeps hidden older toasts waiting: dismissing a newer one reveals
	// the older toast while the stack stays capped at three.
	if got := closeButtons(); got != toastStackLimit {
		t.Fatalf("visible toasts after dismiss = %d, want %d", got, toastStackLimit)
	}
	if tt.HasText("第二条") {
		t.Fatalf("the dismissed toast stayed visible: %q", tt.Texts())
	}
	if !tt.HasText("第一条") || !tt.HasText("第三条") || !tt.HasText("第四条") {
		t.Fatalf("remaining toasts = %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 10, Y: 10})
	tt.Frame()
	tt.Advance(4 * time.Second)
	if got := closeButtons(); got != 0 {
		t.Fatalf("toasts stayed visible after their timeout: %d", got)
	}
}

func TestChapterRuneOffsetsRespectBodyWindow(t *testing.T) {
	prefix := "第一章 开始\n雨落。\n"
	text := "第二章 之后\n🙂 继续"
	s := &Session{Payload: models.NewProjectPayload()}
	s.Payload.Chapters = []models.Chapter{
		{Location: 0},
		{Location: models.UTF16Length(prefix)},
	}
	s.BodyWindow = &workspace.BodyWindow{StartUTF16: models.UTF16Length(prefix)}

	offsets := s.chapterRuneOffsetsFor(text)
	if len(offsets) != 2 || offsets[0] != -1 || offsets[1] != 0 {
		t.Fatalf("offsets = %v, want [-1 0]", offsets)
	}
}

func TestChapterRuneOffsetsUseUTF16Locations(t *testing.T) {
	text := "第一章 开始\n雨落。\n第二章 之后\n🙂 继续"
	before, _, ok := strings.Cut(text, "第二章")
	if !ok {
		t.Fatal("chapter heading not found")
	}
	want := utf8.RuneCountInString(before)
	s := &Session{Payload: models.NewProjectPayload()}
	s.Payload.Chapters = []models.Chapter{
		{Location: 0},
		{Location: models.UTF16Length(before)},
	}

	offsets := s.chapterRuneOffsetsFor(text)
	if len(offsets) != 2 || offsets[0] != 0 || offsets[1] != want {
		t.Fatalf("offsets = %v, want [0 %d]", offsets, want)
	}
	if again := s.chapterRuneOffsetsFor(text); len(again) != 2 || again[1] != want {
		t.Fatalf("cached offsets = %v", again)
	}
}

func TestWriterMoreDisablesClearConversationWhileStreaming(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一句"),
	}
	s.Streaming = true
	tt.Frame()

	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("清空聊天记录") {
		t.Fatalf("more menu missing 清空聊天记录: %q", tt.Texts())
	}
	_ = tt.Click("清空聊天记录")
	tt.Frame()
	if a.confirm.open.Peek() {
		t.Fatal("清空聊天记录 should be disabled while streaming")
	}
}
