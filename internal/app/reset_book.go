package app

import (
	"encoding/json"
	"fmt"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
	"frthink/internal/core/store"
)

// resetBookState clears a book's archives, plot, rules and chat while keeping the
// manuscript, its chapters and the translation work. iOS offers this from the shelf
// card menu through the open session; here the store half does the work and an open
// book is closed and reopened around it, so the window's state and the files cannot
// disagree.
func (a *App) resetBookState(project models.Project) {
	wasOpen := a.session != nil && a.session.Project.ID == project.ID
	if wasOpen {
		a.CloseProject()
	}
	if err := resetBookStateIn(a.store, project); err != nil {
		a.Error("重置失败：" + err.Error())
		return
	}
	a.RefreshProjects()
	if wasOpen {
		a.OpenProject(project)
	}
	a.Toast("已重置「" + project.Title + "」")
}

// resetBookStateIn clears the payload fields iOS clears and replaces the narrative
// workspace and story graph with their initial values. The manuscript, the chapters,
// the translation source and the segments are left alone.
func resetBookStateIn(st *store.Store, project models.Project) error {
	if err := checkPayloadPresent(st, project); err != nil {
		return fmt.Errorf("读取书项目失败：%w", err)
	}
	payload, err := st.LoadPayload(project.ID)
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
	if err := st.SavePayload(project.ID, payload); err != nil {
		return fmt.Errorf("写入书项目失败：%w", err)
	}
	state, err := json.Marshal(narrative.NewMaterializedState("root"))
	if err != nil {
		return fmt.Errorf("清空剧情线失败：%w", err)
	}
	if err := st.SaveNarrative(project.ID, state); err != nil {
		return fmt.Errorf("清空剧情线失败：%w", err)
	}
	graph := narrative.NewStoryGraph("root", "主线", "初始节点", models.Now())
	graphData, err := json.Marshal(graph.WithoutCheckpoints())
	if err != nil {
		return fmt.Errorf("清空剧情线失败：%w", err)
	}
	if err := st.SaveStoryGraph(project.ID, graphData); err != nil {
		return fmt.Errorf("清空剧情线失败：%w", err)
	}
	// The log still holds the commits of the book this reset cleared; without this
	// the next open would replay them back over the fresh graph.
	if err := st.RemoveStoryGraphWAL(project.ID); err != nil {
		return fmt.Errorf("清空剧情线失败：%w", err)
	}
	return nil
}
