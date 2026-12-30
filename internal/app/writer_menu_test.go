package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// Closing every writer popover dismisses an open overflow menu too, so a
// toolbar popover opened from a menu action never leaves the three-dot menu
// behind it.
func TestCloseWriterPopoversClearsOverflowMenuKey(t *testing.T) {
	for _, target := range []string{
		"",
		"reply:message-1",
		"msg:message-2",
	} {
		t.Run(target, func(t *testing.T) {
			a := newTestApp(t)
			a.overflowMenuKey.Set(target)
			a.writer.modelMenuOpen.Set(true)
			a.writer.chatStatsOpen.Set(true)
			a.writer.bodyMenuOpen.Set(true)
			a.writer.writerMaterialsOpen.Set(true)
			a.writer.writerMoreOpen.Set(true)
			a.rewrite.open.Set(true)

			a.writer.closeWriterPopovers()

			if got := a.overflowMenuKey.Peek(); got != "" {
				t.Errorf("overflowMenuKey = %q, want empty", got)
			}
			for name, open := range map[string]*ui.Signal[bool]{
				"modelMenuOpen":       a.writer.modelMenuOpen,
				"chatStatsOpen":       a.writer.chatStatsOpen,
				"bodyMenuOpen":        a.writer.bodyMenuOpen,
				"writerMaterialsOpen": a.writer.writerMaterialsOpen,
				"writerMoreOpen":      a.writer.writerMoreOpen,
				"rewriteOpen":         a.rewrite.open,
			} {
				if open.Peek() {
					t.Errorf("%s stayed open", name)
				}
			}
		})
	}
}

// Opening a writer toolbar popover while a reply overflow menu is showing
// dismisses the overflow menu in the same pass.
func TestWriterMenuToolbarPopoverClosesOverflowMenu(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("菜单的书")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一句"),
		models.NewChatMessage(models.RoleAssistant, "雨停了，铁皮屋顶开始反光。"),
	}
	a.router.Replace("/write/" + s.Project.ID)

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()
	hoverText(t, tt, "雨停了，铁皮屋顶开始反光。")
	clickRowMenu(t, tt, "回复操作", 1)
	tt.Frame()
	if !tt.HasText("追加到末尾") {
		t.Fatalf("reply menu did not open: %q", tt.Texts())
	}
	if got := a.overflowMenuKey.Peek(); got != replyMenuKey(s.Payload.Messages[1].ID) {
		t.Fatalf("overflowMenuKey = %q after opening the reply menu", got)
	}

	if err := tt.Click("更多"); err != nil {
		t.Fatalf("click writer toolbar 更多: %v", err)
	}
	tt.Frame()
	if tt.HasText("追加到末尾") {
		t.Fatalf("reply menu stayed open after opening the toolbar popover: %q", tt.Texts())
	}
	if got := a.overflowMenuKey.Peek(); got != "" {
		t.Fatalf("overflowMenuKey = %q after opening the toolbar popover", got)
	}
	if !tt.HasText("写作 Agent：关闭") {
		t.Fatalf("writer toolbar popover did not open: %q", tt.Texts())
	}
}
