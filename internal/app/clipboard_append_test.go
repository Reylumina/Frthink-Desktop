package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// 复制 hands the reply to the system clipboard. The write is swapped out because a
// headless run has no clipboard, so the test checks the text that would be written and
// the feedback the author sees.
func TestCopyingAReplyWritesTheClipboard(t *testing.T) {
	var copied string
	original := writeClipboard
	writeClipboard = func(text string) error {
		copied = text
		return nil
	}
	t.Cleanup(func() { writeClipboard = original })

	a := newTestApp(t)
	a.NewProject("复制的书")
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
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("the reply menu has no copy item: %v", err)
	}
	if copied != "雨停了，铁皮屋顶开始反光。" {
		t.Fatalf("the clipboard received %q", copied)
	}
	waitFor(t, "the copy toast", func() bool {
		tt.Frame()
		return tt.HasText("已复制")
	})
}

// clickRowMenu clicks the n-th button with this label. A chat page carries one row menu
// per turn, so a test that wants the reply's menu says which one it means.
func clickRowMenu(t *testing.T, tt *ui.Tester, label string, n int) {
	t.Helper()
	found := 0
	for _, info := range tt.AccessAll() {
		if info.Name != label {
			continue
		}
		found++
		if found != n {
			continue
		}
		center := info.Bounds
		tt.ClickAt(ui.Point{X: center.X + center.W/2, Y: center.Y + center.H/2})
		return
	}
	t.Fatalf("the page shows %d of %q, wanted #%d", found, label, n)
}

// A clipboard write that fails reports it instead of claiming success.
func TestCopyingReportsAClipboardFailure(t *testing.T) {
	original := writeClipboard
	writeClipboard = func(text string) error { return errors.New("剪贴板被占用") }
	t.Cleanup(func() { writeClipboard = original })

	a := newTestApp(t)
	a.copyMessageText("一段回复")
	if !strings.Contains(a.lastError, "复制失败") {
		t.Fatalf("lastError = %q", a.lastError)
	}
}

// 追加到末尾 puts the reply after the last character and keeps the receipt that makes
// the append undoable, which is what iOS appendToManuscript does.
func TestAppendingAReplyGoesToTheEnd(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("追加的书")
	s := a.session
	s.Editor.Set("第一段。")
	message := models.NewChatMessage(models.RoleAssistant, "第二段。")

	s.AppendToManuscript(a, message)
	if got := s.Editor.String(); got != "第一段。\n\n第二段。" {
		t.Fatalf("the manuscript became %q", got)
	}
	if s.Payload.LastBodyAppendUndo == nil || s.Payload.LastBodyAppendUndo.Text != "\n\n第二段。" {
		t.Fatalf("the receipt is %+v", s.Payload.LastBodyAppendUndo)
	}

	s.UndoInsert(a)
	if got := s.Editor.String(); got != "第一段。" {
		t.Fatalf("the undo left %q", got)
	}
}

// An empty reply has nothing to append, and the manuscript stays as it was.
func TestAppendingAnEmptyReplyDoesNothing(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("空的追加")
	s := a.session
	s.Editor.Set("第一段。")
	s.AppendToManuscript(a, models.NewChatMessage(models.RoleAssistant, "   "))
	if got := s.Editor.String(); got != "第一段。" {
		t.Fatalf("the manuscript became %q", got)
	}
	if s.Payload.LastBodyAppendUndo != nil {
		t.Fatalf("an empty append recorded a receipt")
	}
}

// hoverText puts the pointer on a line of text and redraws. A turn's secondary
// actions appear only under the pointer, so a test that reaches for one has to
// hover the turn first, the way a person does.
func hoverText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	rect, ok := tt.Find(text)
	if !ok {
		t.Fatalf("no line %q on the page: %v", text, tt.Texts())
	}
	tt.MoveTo(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	tt.Frame()
}
