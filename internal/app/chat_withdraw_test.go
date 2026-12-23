package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// iOS keeps the composer draft inside the payload and puts it back when the pane
// appears, so a half-typed instruction survives closing the book. Desktop kept it in
// memory only, which lost the text on the next open.
func TestTheComposerDraftSurvivesClosingTheBook(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("草稿的书")
	project := a.session.Project
	draft := "让沈默说出他真正在找的东西。"
	a.session.setDraft(draft)
	a.session.Sync(a)
	a.SaveSession()
	a.CloseProject()

	payload, err := a.store.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if payload.ComposerDraft != draft {
		t.Fatalf("the payload holds %q", payload.ComposerDraft)
	}

	a.OpenProject(project)
	if a.session == nil {
		t.Fatalf("the book did not open: %q", a.lastError)
	}
	if got := a.session.draftText(); got != draft {
		t.Fatalf("the composer came back as %q", got)
	}
}

// Sending clears the draft, and the cleared draft is what gets saved.
func TestSendingClearsTheStoredDraft(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("发出去的书")
	project := a.session.Project
	a.session.setDraft("先写一句")
	a.session.Sync(a)
	a.session.setDraft("")
	a.session.Sync(a)
	a.SaveSession()

	payload, err := a.store.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if payload.ComposerDraft != "" {
		t.Fatalf("the payload kept %q", payload.ComposerDraft)
	}
}

// A withdrawn instruction goes back into the composer, so the author can edit it
// instead of retyping it; giving up the withdrawal restores what the composer held.
func TestWithdrawingAUserMessageRefillsTheComposer(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("撤回的书")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "先让雨停下来"),
		models.NewChatMessage(models.RoleAssistant, "雨停了，铁皮屋顶开始反光。"),
		models.NewChatMessage(models.RoleUser, "再让某人开口"),
		models.NewChatMessage(models.RoleAssistant, "某人说：灯该换了。"),
	}
	s.setDraft("我本来写了一半的话")
	s.Sync(a)

	a.withdrawMessage(s, s.Payload.Messages[0].ID)
	if len(s.Payload.Messages) != 0 {
		t.Fatalf("the withdrawal left %d messages", len(s.Payload.Messages))
	}
	if got := s.draftText(); got != "先让雨停下来" {
		t.Fatalf("the composer holds %q", got)
	}

	a.undoWithdraw(s)
	if len(s.Payload.Messages) != 4 {
		t.Fatalf("the undo left %d messages", len(s.Payload.Messages))
	}
	if s.Payload.Messages[0].Content() != "先让雨停下来" || s.Payload.Messages[3].Content() != "某人说：灯该换了。" {
		t.Fatalf("the messages came back as %+v", s.Payload.Messages)
	}
	if got := s.draftText(); got != "我本来写了一半的话" {
		t.Fatalf("the composer came back as %q", got)
	}
}

// Withdrawing from a later turn keeps the earlier ones, and the undo puts the
// withdrawn stretch back at its index rather than at the end.
func TestWithdrawingKeepsTheEarlierTurns(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("中段撤回")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "第一句"),
		models.NewChatMessage(models.RoleAssistant, "第一段的回复"),
		models.NewChatMessage(models.RoleUser, "第二句"),
		models.NewChatMessage(models.RoleAssistant, "第二段的回复"),
	}
	a.withdrawMessage(s, s.Payload.Messages[2].ID)
	if len(s.Payload.Messages) != 2 {
		t.Fatalf("the withdrawal left %d messages", len(s.Payload.Messages))
	}
	a.undoWithdraw(s)
	if len(s.Payload.Messages) != 4 || s.Payload.Messages[2].Content() != "第二句" {
		t.Fatalf("the undo produced %+v", s.Payload.Messages)
	}
}

// A withdraw is offered back above the composer, which is the desktop form of the iOS
// undo prompt. The row's 撤回 sits in the message's ⋯ menu rather than on the bubble.
func TestTheChatOffersTheWithdrawalBack(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("撤回的界面")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "先让雨停下来"),
		models.NewChatMessage(models.RoleAssistant, "雨停了。"),
	}
	a.router.Replace("/write/" + s.Project.ID)
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	hoverText(t, tt, "先让雨停下来")
	clickRowMenu(t, tt, "消息操作", 1)
	tt.Frame()
	if err := tt.Click("撤回"); err != nil {
		t.Fatalf("the message menu has no withdraw item: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已撤回一段对话") {
		t.Fatalf("no undo row: %v", tt.Texts())
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatalf("the undo row has no action: %v", err)
	}
	tt.Frame()
	if len(s.Payload.Messages) != 2 {
		t.Fatalf("the undo left %d messages", len(s.Payload.Messages))
	}
	if tt.HasText("已撤回一段对话") {
		t.Fatalf("the undo row stayed after the undo")
	}
}

// Keeping only the shown variant is what iOS calls 清理历史版本: the regenerations of a
// reply are otherwise carried forever.
func TestKeepingOnlyTheShownVariant(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("多版本")
	s := a.session
	message := models.NewChatMessage(models.RoleAssistant, "第一个版本")
	message.Variants = []string{"第一个版本", "第二个版本", "第三个版本"}
	message.SelectedVariant = 1
	s.Payload.Messages = []models.ChatMessage{models.NewChatMessage(models.RoleUser, "写一段"), message}
	messageID := s.Payload.Messages[1].ID

	s.KeepOnlySelectedVariant(messageID)
	kept := s.Payload.Messages[1]
	if len(kept.Variants) != 1 {
		t.Fatalf("the message kept %d variants", len(kept.Variants))
	}
	if kept.Content() != "第二个版本" {
		t.Fatalf("the kept variant is %q", kept.Content())
	}
	if kept.SelectedVariant != 0 {
		t.Fatalf("the selection is %d", kept.SelectedVariant)
	}
}
