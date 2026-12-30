package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// Pressing 回复操作 while its menu is open closes it. A press that only
// re-opens the menu leaves the author clicking twice, which is the defect
// this test pins.
func TestReplyMenuClosesWhenItsTriggerIsPressedAgain(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("菜单的书")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一句"),
		models.NewChatMessage(models.RoleAssistant, "雨停了，铁皮屋顶开始反光。"),
	}
	a.router.Replace("/write/" + s.Project.ID)

	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	hoverText(t, tt, "雨停了，铁皮屋顶开始反光。")
	clickRowMenu(t, tt, "回复操作", 1)
	tt.Frame()
	if !tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu did not open: %v", tt.Texts())
	}

	clickRowMenu(t, tt, "回复操作", 1)
	tt.Frame()
	if tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu stayed open after a second press: %v", tt.Texts())
	}
}

// Choosing an item closes the menu. A menu that stays after 复制 asks the
// author for a second press to dismiss it, which is the defect this test
// pins.
func TestReplyMenuClosesAfterAnItemIsChosen(t *testing.T) {
	original := writeClipboard
	writeClipboard = func(string) error { return nil }
	t.Cleanup(func() { writeClipboard = original })

	a := newTestApp(t)
	a.NewProject("菜单的书")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一句"),
		models.NewChatMessage(models.RoleAssistant, "雨停了，铁皮屋顶开始反光。"),
	}
	a.router.Replace("/write/" + s.Project.ID)

	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	hoverText(t, tt, "雨停了，铁皮屋顶开始反光。")
	clickRowMenu(t, tt, "回复操作", 1)
	tt.Frame()
	if !tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu did not open: %v", tt.Texts())
	}
	if err := tt.Click("追加到末尾"); err != nil {
		t.Fatalf("the reply menu has no append item: %v", err)
	}
	tt.Frame()
	if tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu stayed open after 追加到末尾: %v", tt.Texts())
	}
}

// Escape closes the menu through MyGo's popup machinery, which writes the
// closed state into the open flag only after Popup returns.
func TestReplyMenuClosesOnEscape(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("菜单的书")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一句"),
		models.NewChatMessage(models.RoleAssistant, "雨停了，铁皮屋顶开始反光。"),
	}
	a.router.Replace("/write/" + s.Project.ID)

	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	hoverText(t, tt, "雨停了，铁皮屋顶开始反光。")
	clickRowMenu(t, tt, "回复操作", 1)
	tt.Frame()
	if !tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu did not open: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu stayed open after Escape: %v", tt.Texts())
	}
}

// A press outside the menu closes it without leaving the reply menu key set.
func TestReplyMenuClosesOnOutsidePress(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("菜单的书")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一句"),
		models.NewChatMessage(models.RoleAssistant, "雨停了，铁皮屋顶开始反光。"),
	}
	a.router.Replace("/write/" + s.Project.ID)

	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	hoverText(t, tt, "雨停了，铁皮屋顶开始反光。")
	clickRowMenu(t, tt, "回复操作", 1)
	tt.Frame()
	if !tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu did not open: %v", tt.Texts())
	}
	rect, ok := tt.Find("雨停了，铁皮屋顶开始反光。")
	if !ok {
		t.Fatalf("the reply line vanished: %v", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	tt.Frame()
	if tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu stayed open after an outside press: %v", tt.Texts())
	}
}

// Leaving a book drops the reply menu with the rest of the book's transient
// state, so returning to it does not show a menu nobody opened.
func TestResetProjectTransientClearsReplyMenu(t *testing.T) {
	for _, key := range []string{replyMenuKey("message-1"), "msg:message-1"} {
		a := newTestApp(t)
		a.overflowMenuKey.Set(key)
		a.shelf.resetProjectTransient(models.Project{ID: "another-book"})
		if got := a.overflowMenuKey.Peek(); got != "" {
			t.Fatalf("overflowMenuKey after %q = %q", key, got)
		}
	}
}
