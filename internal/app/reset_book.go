package app

import (
	"fmt"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

// resetBookState clears a book's archives, plot, rules and chat while keeping the
// manuscript, its chapters and the translation work. The shelf card menu offers this
// through the open session; here the store half does the work and an open book is
// closed and reopened around it, so the window's state and the files cannot disagree.
func (a *App) resetBookState(project models.Project) {
	wasOpen := a.session != nil && a.session.Project.ID == project.ID
	if wasOpen {
		a.shelf.CloseProject()
	}
	if err := resetBookStateIn(a.ws, project); err != nil {
		a.Error("重置失败：" + err.Error())
		return
	}
	a.shelf.RefreshProjects()
	if wasOpen {
		a.shelf.OpenProject(project)
	}
	a.Toast("已重置「" + project.Title + "」")
}

// resetBookStateIn clears the chat, draft, snapshot, anchor and receipt state in the
// payload and replaces the world book with its initial values. The manuscript, the
// chapters, the translation source and the segments are left alone.
func resetBookStateIn(ws *workspace.Service, project models.Project) error {
	if err := ws.CheckPayloadPresent(project.ID); err != nil {
		return fmt.Errorf("读取书项目失败：%w", err)
	}
	payload, err := ws.LoadPayload(project.ID)
	if err != nil {
		return fmt.Errorf("读取书项目失败：%w", err)
	}
	payload.World = models.NewWorldBook()
	payload.Messages = []models.ChatMessage{}
	payload.DeletedChatMessageIDs = []string{}
	payload.ComposerDraft = ""
	payload.RequestSnapshots = []models.RequestSnapshot{}
	payload.ContinuationAnchor = nil
	payload.SceneBoundaryOffset = nil
	payload.BodyAppendReceipts = []models.BodyAppendReceipt{}
	payload.LastBodyAppendUndo = nil
	payload.LastBodyAppendRedo = nil
	payload.GeneratingMessageID = nil
	payload.InterruptedMessageIDs = nil
	payload.AssistantSupplement = ""
	payload.ReaderOffset = 0
	payload.ReaderBookmarkOffset = 0
	payload.Normalize()
	if err := ws.SavePayload(project.ID, payload); err != nil {
		return fmt.Errorf("写入书项目失败：%w", err)
	}
	return nil
}
