package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// 回退到此 cuts the conversation back to the instruction that produced a reply and puts
// that instruction back in the composer, which is what iOS performRollback does.
func TestRollingBackPutsTheInstructionBack(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("回退的书")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "第一句"),
		models.NewChatMessage(models.RoleAssistant, "第一段的回复"),
		models.NewChatMessage(models.RoleUser, "第二句"),
		models.NewChatMessage(models.RoleAssistant, "第二段的回复"),
	}
	a.rollbackTo(s, s.Payload.Messages[3].ID)

	if len(s.Payload.Messages) != 2 {
		t.Fatalf("the rollback left %d messages", len(s.Payload.Messages))
	}
	if got := s.draftText(); got != "第二句" {
		t.Fatalf("the composer holds %q", got)
	}
	if s.Payload.ComposerDraft != "第二句" {
		t.Fatalf("the payload holds %q", s.Payload.ComposerDraft)
	}
	a.undoWithdraw(s)
	if len(s.Payload.Messages) != 4 {
		t.Fatalf("the undo left %d messages", len(s.Payload.Messages))
	}
}

// Rolling back to the first reply leaves nothing earlier, so the composer keeps what it
// had and the toast says the bubble and what followed it are gone.
func TestRollingBackWithoutAnEarlierInstruction(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("无指令回退")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleAssistant, "直接给了一段"),
		models.NewChatMessage(models.RoleUser, "再来一句"),
	}
	s.setDraft("我写了一半")
	a.rollbackTo(s, s.Payload.Messages[0].ID)

	if len(s.Payload.Messages) != 0 {
		t.Fatalf("the rollback left %d messages", len(s.Payload.Messages))
	}
	if got := s.draftText(); got != "我写了一半" {
		t.Fatalf("the composer became %q", got)
	}
}

// 删除当前版本 removes the variant on screen and keeps the others; the old code removed
// the whole bubble, which lost the regenerations the author wanted to compare.
func TestDeletingTheShownVariantKeepsTheOthers(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("多版本删除")
	s := a.session
	message := models.NewChatMessage(models.RoleAssistant, "第一个版本")
	message.Variants = []string{"第一个版本", "第二个版本"}
	message.SelectedVariant = 0
	s.Payload.Messages = []models.ChatMessage{models.NewChatMessage(models.RoleUser, "写一段"), message}
	messageID := s.Payload.Messages[1].ID

	s.DeleteSelectedVariant(a, messageID)
	if len(s.Payload.Messages) != 2 {
		t.Fatalf("the message was removed: %d messages", len(s.Payload.Messages))
	}
	kept := s.Payload.Messages[1]
	if len(kept.Variants) != 1 || kept.Content() != "第二个版本" {
		t.Fatalf("the variants became %+v", kept.Variants)
	}

	s.DeleteSelectedVariant(a, messageID)
	if len(s.Payload.Messages) != 1 {
		t.Fatalf("the last variant did not take the bubble with it: %d messages", len(s.Payload.Messages))
	}
}

// 清空聊天记录 leaves the manuscript and the translation work alone.
func TestClearingTheConversationKeepsTheBook(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("清空对话")
	s := a.session
	s.Editor.Set("正文还在。")
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "第一句"),
		models.NewChatMessage(models.RoleAssistant, "第一段的回复"),
	}
	a.SaveAll()

	s.ClearConversation(a)
	if len(s.Payload.Messages) != 0 {
		t.Fatalf("the conversation kept %d messages", len(s.Payload.Messages))
	}
	a.SaveAll()
	payload, err := a.store.LoadPayload(s.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Manuscript != "正文还在。" {
		t.Fatalf("the manuscript became %q", payload.Manuscript)
	}
	if len(payload.Messages) != 0 {
		t.Fatalf("the stored conversation kept %d messages", len(payload.Messages))
	}
}

// The 更多 menu reaches the reset behind a confirmation, so a click cannot lose the
// conversation by accident.
func TestMoreMenuClearsChat(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("菜单清空")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{models.NewChatMessage(models.RoleUser, "说一句")}
	a.router.Replace("/write/" + s.Project.ID)

	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("the writer has no more menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("清空聊天记录"); err != nil {
		t.Fatalf("the more menu has no clear item: %v", err)
	}
	waitFor(t, "the confirmation", func() bool {
		tt.Frame()
		return a.confirmOpen.Peek()
	})
	if len(s.Payload.Messages) != 1 {
		t.Fatalf("the confirmation did not wait: %d messages", len(s.Payload.Messages))
	}
	tt.Frame()
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("the confirmation has no accept action: %v", err)
	}
	waitFor(t, "the cleared conversation", func() bool { return len(s.Payload.Messages) == 0 })
}
