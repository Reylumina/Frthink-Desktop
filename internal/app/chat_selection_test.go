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

// iOS lets the author mark several turns and delete them in one step through
// WriterSelectionBar. Desktop had single-message deletion only, so clearing a
// long mis-sent branch meant one confirmation per turn.
func TestMultiSelectDeletesOnlyTheMarkedTurns(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("多选的书")
	s := a.session
	ids := seedChat(s, "第一条指令", "第一条回复", "第二条指令", "第二条回复")

	a.beginChatSelection(s, ids[0])
	a.toggleChatMessage(ids[1])
	if !a.chatSelection {
		t.Fatal("the menu entry did not open the mode")
	}
	if got := a.selectedChatMessages(s); len(got) != 2 || got[0] != ids[0] || got[1] != ids[1] {
		t.Fatalf("selected = %v", got)
	}

	a.confirmDeleteSelectedMessages(s)
	if !a.confirmOpen.Peek() {
		t.Fatal("deletion ran without asking")
	}
	accept := a.confirmAccept
	a.confirmOpen.Set(false)
	a.confirmAccept = nil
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
	if a.chatSelection || len(a.chatSelected) != 0 {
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

	a.toggleAllChatMessages(s)
	if len(a.chatSelected) != len(ids) || !a.allChatMessagesSelected(s) {
		t.Fatalf("select all left %d marked", len(a.chatSelected))
	}
	a.toggleAllChatMessages(s)
	if len(a.chatSelected) != 0 || a.allChatMessagesSelected(s) {
		t.Fatalf("the second press left %d marked", len(a.chatSelected))
	}
}

// The mode is view state: leaving it must clear the marks, so a later open does
// not inherit a selection the author has forgotten about.
func TestLeavingMultiSelectClearsTheMarks(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("退出多选的书")
	s := a.session
	ids := seedChat(s, "指令", "回复")

	a.beginChatSelection(s, ids[0])
	a.exitChatSelection()
	if a.chatSelection || len(a.chatSelected) != 0 {
		t.Fatal("leaving kept the marks")
	}
	a.beginChatSelection(s, ids[1])
	if len(a.chatSelected) != 1 || !a.chatSelected[ids[1]] {
		t.Fatalf("selection = %v", a.chatSelected)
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

	a.beginChatSelection(s, ids[0])
	tt.Frame()
	if err := tt.Click("全选"); err != nil {
		t.Fatalf("the selection bar is missing: %v", err)
	}
	if err := tt.Click("发送"); err == nil {
		t.Fatal("the composer stayed while selecting")
	}

	a.exitChatSelection()
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("the composer did not come back: %v", err)
	}
}
