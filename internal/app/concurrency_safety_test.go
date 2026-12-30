package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
)

func TestTakeSnapshotDeepCopiesNestedSlices(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("深拷贝测试")
	s := a.session

	msg := models.NewChatMessage(models.RoleAssistant, "v0")
	msg.VariantReasonings = []string{"r0"}
	s.Payload.Messages = []models.ChatMessage{msg}
	s.Payload.DeletedChatMessageIDs = []string{"del-1"}
	s.Payload.InterruptedMessageIDs = []string{"int-1"}
	s.Payload.LocalSourceDocuments = []models.LocalSourceDocument{{ID: "doc-1", Name: "设定"}}
	s.Payload.RequestSnapshots = []models.RequestSnapshot{{
		ID:        "req-1",
		SourceIDs: []string{"src-1"},
		Messages:  []models.LLMMessage{models.UserMessage("hi")},
	}}
	s.Payload.BodyAppendReceipts = []models.BodyAppendReceipt{{ID: "rec-1", Text: "append"}}
	anchor, boundary := 12, 34
	s.Payload.ContinuationAnchor = &anchor
	s.Payload.SceneBoundaryOffset = &boundary
	s.Payload.LastBodyAppendUndo = &models.BodyAppendReceipt{ID: "rec-1", Text: "append"}
	s.Payload.OnlineDistillationCheckpoint = &models.OnlineDistillationCheckpoint{SourceHash: "hash", Start: 12}

	card := models.NewCharacterCard("林渊")
	card.Aliases = []string{"阿渊"}
	card.Memories = []models.CharacterMemory{{ID: "m1", Content: "初遇"}}
	card.CustomEntries = []models.CharacterCardCustomEntry{{ID: "ce1", Title: "武器", Body: "长剑"}}
	s.Payload.World.Characters = []models.CharacterCard{card}
	ev := models.NewEventCard("入城")
	ev.Characters = []string{"林渊"}
	s.Payload.World.Events = []models.EventCard{ev}
	s.Payload.World.WorldbookEntries = []models.WorldbookEntry{{ID: "wb1", Title: "灵脉", Keys: []string{"灵气"}}}
	s.Payload.World.CharacterGroups = []models.CharacterGroup{{ID: "g1", Name: "主角团", Enabled: true}}

	snap := s.takeSnapshot(true)

	// Mutate every slice and nested slice in the live session payload.
	s.Payload.Messages[0].Variants[0] = "mutated"
	s.Payload.Messages[0].VariantReasonings[0] = "mutated-r"
	s.Payload.DeletedChatMessageIDs[0] = "mutated"
	s.Payload.InterruptedMessageIDs[0] = "mutated"
	s.Payload.LocalSourceDocuments[0].Name = "mutated"
	s.Payload.RequestSnapshots[0].SourceIDs[0] = "mutated"
	s.Payload.RequestSnapshots[0].Messages[0].Content = "mutated"
	s.Payload.BodyAppendReceipts[0].Text = "mutated"
	*s.Payload.ContinuationAnchor = 99
	*s.Payload.SceneBoundaryOffset = 99
	s.Payload.LastBodyAppendUndo.Text = "mutated"
	s.Payload.OnlineDistillationCheckpoint.Start = 99
	s.Payload.World.Characters[0].Aliases[0] = "mutated"
	s.Payload.World.Characters[0].Memories[0].Content = "mutated"
	s.Payload.World.Characters[0].CustomEntries[0].Body = "mutated"
	s.Payload.World.Events[0].Characters[0] = "mutated"
	s.Payload.World.WorldbookEntries[0].Keys[0] = "mutated"
	s.Payload.World.CharacterGroups[0].Name = "mutated"

	if snap.Payload.Messages[0].Variants[0] != "v0" ||
		snap.Payload.Messages[0].VariantReasonings[0] != "r0" ||
		snap.Payload.DeletedChatMessageIDs[0] != "del-1" ||
		snap.Payload.InterruptedMessageIDs[0] != "int-1" ||
		snap.Payload.LocalSourceDocuments[0].Name != "设定" ||
		snap.Payload.RequestSnapshots[0].SourceIDs[0] != "src-1" ||
		snap.Payload.RequestSnapshots[0].Messages[0].Content != "hi" ||
		snap.Payload.BodyAppendReceipts[0].Text != "append" ||
		*snap.Payload.ContinuationAnchor != 12 ||
		*snap.Payload.SceneBoundaryOffset != 34 ||
		snap.Payload.LastBodyAppendUndo == s.Payload.LastBodyAppendUndo ||
		snap.Payload.LastBodyAppendUndo.Text != "append" ||
		snap.Payload.OnlineDistillationCheckpoint == s.Payload.OnlineDistillationCheckpoint ||
		snap.Payload.OnlineDistillationCheckpoint.Start != 12 ||
		snap.Payload.World.Characters[0].Aliases[0] != "阿渊" ||
		snap.Payload.World.Characters[0].Memories[0].Content != "初遇" ||
		snap.Payload.World.Characters[0].CustomEntries[0].Body != "长剑" ||
		snap.Payload.World.Events[0].Characters[0] != "林渊" ||
		snap.Payload.World.WorldbookEntries[0].Keys[0] != "灵气" ||
		snap.Payload.World.CharacterGroups[0].Name != "主角团" {
		t.Fatalf("snapshot was mutated by live payload edits: %+v", snap.Payload)
	}
}

func TestCloseProjectAndResetTransientClearAsyncFlagsAndModals(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("项目A")

	var rulesCancelled, ingestCancelled atomic.Bool
	a.rules.task.Begin(func() { rulesCancelled.Store(true) })
	a.world.ingestTask.Begin(func() { ingestCancelled.Store(true) })
	a.confirm.open.Set(true)
	a.confirm.accept = func() {}

	a.CloseProject()

	if a.rules.task.Active() || a.world.ingestTask.Active() {
		t.Fatalf("async flags still true after CloseProject: rules=%v ingest=%v", a.rules.task.Active(), a.world.ingestTask.Active())
	}
	if !rulesCancelled.Load() || !ingestCancelled.Load() {
		t.Fatalf("cancel funcs not called: rules=%v ingest=%v", rulesCancelled.Load(), ingestCancelled.Load())
	}
	if a.confirm.open.Peek() || a.confirm.accept != nil {
		t.Fatalf("stale confirm dialog not cleared: open=%v accept=%v", a.confirm.open.Peek(), a.confirm.accept != nil)
	}
}

func TestClearConversationStopsStreamAndClearsWithdrawn(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("对话清理")
	s := a.session

	var streamCancelled atomic.Bool
	s.Streaming = true
	s.StreamingMessageID = "m1"
	s.StreamCancel = func() { streamCancelled.Store(true) }
	s.Payload.Messages = []models.ChatMessage{models.NewChatMessage(models.RoleUser, "hi")}
	a.writer.withdrawn = &withdrawnTurns{projectID: s.Project.ID, index: 0}

	s.ClearConversation(a)

	if s.Streaming {
		t.Fatal("expected Streaming to be false after ClearConversation")
	}
	if !streamCancelled.Load() {
		t.Fatal("expected StreamCancel to be called")
	}
	if a.writer.withdrawn != nil {
		t.Fatal("expected withdrawn to be cleared")
	}
	if len(s.Payload.Messages) != 0 {
		t.Fatalf("expected messages cleared, got %d", len(s.Payload.Messages))
	}
}

func TestDeleteMessageClearsStaleWithdrawn(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("撤回状态")
	s := a.session
	m1 := models.NewChatMessage(models.RoleUser, "第一句")
	m2 := models.NewChatMessage(models.RoleAssistant, "回复")
	s.Payload.Messages = []models.ChatMessage{m1, m2}
	a.writer.withdrawn = &withdrawnTurns{projectID: s.Project.ID, index: 1}

	s.DeleteMessage(a, m2.ID)
	if a.writer.withdrawn != nil {
		t.Fatal("expected DeleteMessage to clear withdrawn")
	}
}

func TestPromptBodyConflictResolutionAbortsOnPagedLoadBodyError(t *testing.T) {
	root := t.TempDir()
	st, err := store.New(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := New(workspace.New(st))
	t.Cleanup(func() { a.Close() })
	a.NewProject("分页冲突")
	projectID := a.session.Project.ID
	if err := a.ws.Store().SaveBody(projectID, "原有正文内容", nil); err != nil {
		t.Fatal(err)
	}
	// Close the project so confirmBodyConflict takes the offline/store path.
	a.CloseProject()

	// Corrupt body.meta.json so HasBodyPages is true but LoadBody returns an error.
	metaPath := filepath.Join(root, "projects", projectID, "body.meta.json")
	if err := os.WriteFile(metaPath, []byte("{corrupt-json"), 0o600); err != nil {
		t.Fatal(err)
	}

	recovery := models.BodyRecoveryPoint{
		BaseVersion: 1,
		LocalText:   "原有正文内容",
		Remote:      &models.BodyConflictBranch{Version: 2, Text: "远端片段"},
	}
	a.pcCoreCtrl.confirmBodyConflict(projectID, recovery)
	if !a.confirm.open.Peek() || a.confirm.accept == nil {
		t.Fatal("expected confirmation dialog to open")
	}
	accept := a.confirm.accept
	a.confirm.open.Set(false)
	a.confirm.accept = nil
	accept()

	if !strings.Contains(a.lastError, "写入远端冲突片段失败") {
		t.Fatalf("expected LoadBody error to be reported, got %q", a.lastError)
	}
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "{corrupt-json" {
		t.Fatal("expected corrupt paged body meta not to be overwritten on LoadBody error")
	}

	// Also verify confirmBodyConflict does not clobber an already-open confirm dialog.
	existingCalled := false
	a.confirm.open.Set(true)
	a.confirm.specSignal().Set(confirmSpec{title: "已有弹窗"})
	a.confirm.accept = func() { existingCalled = true }
	a.pcCoreCtrl.confirmBodyConflict(projectID, recovery)
	if got := a.confirm.specSignal().Peek().title; got != "已有弹窗" {
		t.Fatalf("existing confirm dialog was clobbered: %q", got)
	}
	a.confirm.accept()
	if !existingCalled {
		t.Fatal("existing confirmAccept was replaced")
	}
}

func TestWindowShortcutsIgnoredWhenModalOpen(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("弹窗快捷键")
	id := a.session.Project.ID
	a.router.Replace("/write/" + id)

	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	a.confirm.open.Set(true)
	a.confirm.specSignal().Set(confirmSpec{title: "确认"})
	tt.Frame()

	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if got := a.router.Path(); got != "/write/"+id {
		t.Fatalf("Cmd+2 navigated while confirm modal open: %q", got)
	}

	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if got := a.router.Path(); got != "/write/"+id {
		t.Fatalf("Cmd+Comma navigated while confirm modal open: %q", got)
	}
}

func TestPCCoreDistillDoesNotFallbackOnCancelledAndRetriesTransientPollErrors(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/distillation/sources":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "src-1"})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/distillation/jobs":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "job-1", "state": "running", "stage": 1,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/distillation/jobs/job-1":
			n := polls.Add(1)
			if n <= 2 {
				http.Error(w, "transient", http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "job-1", "state": "completed", "stage": 2,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/distillation/jobs/job-1/patch":
			_ = json.NewEncoder(w).Encode(models.VerifiedPatch{
				SchemaVersion: models.DistillationPatchSchemaVersion,
				Characters:    []models.CharacterPatch{{ID: "c1", Name: "沈清", AppendOnly: true}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := pccore.NewDistillClient(strings.TrimPrefix(srv.URL, "http://"), "token")
	patch, err := client.Run(t.Context(), "正文", &models.DistillationBaseline{SourceID: "b1"}, nil)
	if err != nil {
		t.Fatalf("expected transient poll errors to recover, got %v", err)
	}
	if len(patch.Characters) != 1 || patch.Characters[0].Name != "沈清" {
		t.Fatalf("unexpected patch: %+v", patch)
	}

	// Verify server-reported "cancelled" returns pccore.ErrJobCancelled.
	cancelSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/distillation/sources" {
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "src-2"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "job-2", "state": "cancelled"})
	}))
	defer cancelSrv.Close()
	cancelClient := pccore.NewDistillClient(strings.TrimPrefix(cancelSrv.URL, "http://"), "token")
	_, err = cancelClient.Run(t.Context(), "正文", &models.DistillationBaseline{SourceID: "b1"}, nil)
	if !errors.Is(err, pccore.ErrJobCancelled) {
		t.Fatalf("expected pccore.ErrJobCancelled, got %v", err)
	}
}
