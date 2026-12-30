package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// seedChat fills the transcript with the given turns and returns their ids in
// order, so a test can name the ones it marks without counting indices.
func seedChat(s *Session, contents ...string) []string {
	s.Payload.Messages = nil
	ids := make([]string, 0, len(contents))
	for i, content := range contents {
		role := models.RoleUser
		if i%2 == 1 {
			role = models.RoleAssistant
		}
		message := models.NewChatMessage(role, content)
		s.Payload.Messages = append(s.Payload.Messages, message)
		ids = append(ids, message.ID)
	}
	return ids
}

func chatSelectionLen(a *App) int {
	if a.writer.chatSelected == nil {
		return 0
	}
	return a.writer.chatSelected.PeekLen()
}

// Multi-select lets the author mark several turns and delete them in one step.
// Single-message deletion alone meant clearing a long mis-sent branch required one
// confirmation per turn.
func TestMultiSelectDeletesOnlyTheMarkedTurns(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("多选的书")
	s := a.session
	ids := seedChat(s, "第一条指令", "第一条回复", "第二条指令", "第二条回复")

	a.writer.beginChatSelection(s, ids[0])
	a.writer.toggleChatMessage(ids[1])
	if !a.writer.chatSelection {
		t.Fatal("the menu entry did not open the mode")
	}
	if got := a.writer.selectedChatMessages(s); len(got) != 2 || got[0] != ids[0] || got[1] != ids[1] {
		t.Fatalf("selected = %v", got)
	}

	a.writer.confirmDeleteSelected(s)
	if !a.confirm.open.Peek() {
		t.Fatal("deletion ran without asking")
	}
	accept := a.confirm.accept
	a.confirm.open.Set(false)
	a.confirm.accept = nil
	accept()

	if len(s.Payload.Messages) != 2 {
		t.Fatalf("messages = %d", len(s.Payload.Messages))
	}
	if s.Payload.Messages[0].ID != ids[2] || s.Payload.Messages[1].ID != ids[3] {
		t.Fatalf("the wrong turns survived: %s %s", s.Payload.Messages[0].ID, s.Payload.Messages[1].ID)
	}
	for _, id := range ids[:2] {
		if !slices.Contains(s.Payload.DeletedChatMessageIDs, id) {
			t.Fatalf("%s was not recorded as deleted", id)
		}
	}
	if a.writer.chatSelection || chatSelectionLen(a) != 0 {
		t.Fatal("the mode stayed open after deleting")
	}
}

// Select-all is a toggle: it marks every turn, and pressing it again while all
// are marked clears the set instead of re-marking it.
func TestSelectAllTogglesTheWholeTranscript(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("全选的书")
	s := a.session
	ids := seedChat(s, "一", "二", "三", "四")

	a.writer.toggleAllChatMessages(s)
	if chatSelectionLen(a) != len(ids) || !a.writer.allChatMessagesSelected(s) {
		t.Fatalf("select all left %d marked", chatSelectionLen(a))
	}
	a.writer.toggleAllChatMessages(s)
	if chatSelectionLen(a) != 0 || a.writer.allChatMessagesSelected(s) {
		t.Fatalf("the second press left %d marked", chatSelectionLen(a))
	}
}

// The mode is view state: leaving it must clear the marks, so a later open does
// not inherit a selection the author has forgotten about.
func TestLeavingMultiSelectClearsTheMarks(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("退出多选的书")
	s := a.session
	ids := seedChat(s, "指令", "回复")

	a.writer.beginChatSelection(s, ids[0])
	a.writer.exitChatSelection()
	if a.writer.chatSelection || chatSelectionLen(a) != 0 {
		t.Fatal("leaving kept the marks")
	}
	a.writer.beginChatSelection(s, ids[1])
	if chatSelectionLen(a) != 1 || !a.writer.chatSelected.PeekHas(ids[1]) {
		t.Fatalf("selection = %v", a.writer.chatSelected.PeekKeys())
	}
}

// The selection bar takes the composer's place while the mode is on, and the
// composer comes back when it ends: the transcript must never offer both a send
// button and a delete bar at once.
func TestSelectionBarReplacesTheComposer(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	ids := seedChat(s, "第一条指令", "第一条回复")
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("the composer is missing before selecting: %v", err)
	}

	a.writer.beginChatSelection(s, ids[0])
	tt.Frame()
	if err := tt.Click("全选"); err != nil {
		t.Fatalf("the selection bar is missing: %v", err)
	}
	if err := tt.Click("发送"); err == nil {
		t.Fatal("the composer stayed while selecting")
	}

	a.writer.exitChatSelection()
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("the composer did not come back: %v", err)
	}
}

// selectionBoxes returns the visible check boxes in transcript order.
func selectionBoxes(tt *ui.Tester) []ui.AccessInfo {
	boxes := make([]ui.AccessInfo, 0, 4)
	for _, info := range tt.AccessAll() {
		if info.Name == "选择这条消息" && info.Bounds.W > 0 && info.Bounds.H > 0 {
			boxes = append(boxes, info)
		}
	}
	slices.SortFunc(boxes, func(a, b ui.AccessInfo) int {
		switch {
		case a.Bounds.Y < b.Bounds.Y:
			return -1
		case a.Bounds.Y > b.Bounds.Y:
			return 1
		default:
			return 0
		}
	})
	return boxes
}

// Toggling a turn's check box or the select-all action updates the selection
// bar and the check boxes in place: no page invalidation, no untracked reads
// and no static effects.
func TestChatSelectionTogglesReactivelyWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	ids := seedChat(s, "第一条指令", "第一条回复", "第二条指令")

	a.writer.beginChatSelection(s, ids[0])
	tt.Frame()
	if !tt.HasExactText("已选 1 条") || !tt.HasExactText("全选") {
		t.Fatalf("initial selection bar = %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	rev := a.rev.Peek()
	from := len(tt.Remakes())

	clickCheckbox := func(index int) {
		t.Helper()
		boxes := selectionBoxes(tt)
		if len(boxes) != len(ids) {
			t.Fatalf("check boxes = %d, want %d", len(boxes), len(ids))
		}
		info := boxes[index]
		tt.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
		tt.Frame()
	}

	clickCheckbox(1)
	if !a.writer.chatSelected.PeekHas(ids[1]) || a.writer.chatSelected.PeekLen() != 2 {
		t.Fatalf("selection after checking the second turn = %v", a.writer.chatSelected.PeekKeys())
	}
	if !tt.HasExactText("已选 2 条") {
		t.Fatalf("count did not update in place: %q", tt.Texts())
	}
	if a.rev.Peek() != rev {
		t.Fatalf("toggling a check box bumped rev from %d to %d", rev, a.rev.Peek())
	}
	if remakes := remakesSince(tt, from); len(remakes) != 0 {
		t.Fatalf("toggling a check box remade %v", remakeLocations(remakes))
	}
	assertReactiveClean(t, tt)

	if err := tt.Click("全选"); err != nil {
		t.Fatalf("select all: %v", err)
	}
	tt.Frame()
	if a.writer.chatSelected.PeekLen() != len(ids) || !tt.HasExactText("已选 3 条") || !tt.HasExactText("取消全选") {
		t.Fatalf("select all did not update in place: %q", tt.Texts())
	}
	if a.rev.Peek() != rev {
		t.Fatalf("select all bumped rev from %d to %d", rev, a.rev.Peek())
	}
	if remakes := remakesSince(tt, from); len(remakes) != 0 {
		t.Fatalf("select all remade %v", remakeLocations(remakes))
	}
	assertReactiveClean(t, tt)

	if err := tt.Click("取消全选"); err != nil {
		t.Fatalf("clear all: %v", err)
	}
	tt.Frame()
	if a.writer.chatSelected.PeekLen() != 0 || !tt.HasExactText("已选 0 条") || !tt.HasExactText("全选") {
		t.Fatalf("clear all did not update in place: %q", tt.Texts())
	}
	if a.rev.Peek() != rev {
		t.Fatalf("clear all bumped rev from %d to %d", rev, a.rev.Peek())
	}
	if remakes := remakesSince(tt, from); len(remakes) != 0 {
		t.Fatalf("clear all remade %v", remakeLocations(remakes))
	}
	assertReactiveClean(t, tt)

	// With nothing marked the delete button stays inert; selecting all turns it
	// on without rebuilding the bar.
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("disabled delete button: %v", err)
	}
	tt.Frame()
	if a.confirm.open.Peek() {
		t.Fatal("the delete button opened a confirmation with nothing selected")
	}
	if err := tt.Click("全选"); err != nil {
		t.Fatalf("select all again: %v", err)
	}
	tt.Frame()
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("delete selected: %v", err)
	}
	tt.Frame()
	if !a.confirm.open.Peek() || !tt.HasText("删除 3 条消息？") {
		t.Fatalf("delete confirmation = %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}
