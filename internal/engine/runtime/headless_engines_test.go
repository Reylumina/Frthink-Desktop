package runtime

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

func TestRecordDeleteClearRequestSnapshots(t *testing.T) {
	payload := models.NewProjectPayload()
	for range SnapshotLimit + 5 {
		RecordRequestSnapshot(&payload, models.RequestSnapshot{
			ID:                   models.NewID(),
			EstimatedInputTokens: 10,
			Messages:             []models.LLMMessage{models.UserMessage("hi")},
		})
	}
	if len(payload.RequestSnapshots) != SnapshotLimit {
		t.Fatalf("len = %d, want %d", len(payload.RequestSnapshots), SnapshotLimit)
	}
	backing := payload.RequestSnapshots[:cap(payload.RequestSnapshots)]
	for i := len(payload.RequestSnapshots); i < len(backing); i++ {
		if backing[i].ID != "" || backing[i].Messages != nil {
			t.Fatalf("trimmed slot %d retained references", i)
		}
	}

	firstID := payload.RequestSnapshots[0].ID
	if !DeleteRequestSnapshots(&payload, []string{firstID}) {
		t.Fatal("DeleteRequestSnapshots reported no removal")
	}
	if len(payload.RequestSnapshots) != SnapshotLimit-1 {
		t.Fatalf("len after delete = %d, want %d", len(payload.RequestSnapshots), SnapshotLimit-1)
	}
	if !ClearRequestSnapshots(&payload) || len(payload.RequestSnapshots) != 0 {
		t.Fatalf("ClearRequestSnapshots failed: len=%d", len(payload.RequestSnapshots))
	}
}

func TestPruneHistoryAndAssembleChatPrompt(t *testing.T) {
	msgs := []models.LLMMessage{
		models.UserMessage("old-1"),
		models.AssistantMessage("old-2"),
		models.UserMessage("latest"),
	}
	trimmed, dropped, cost := PruneHistory(msgs, 0)
	if len(trimmed) != 1 || dropped != 2 || trimmed[0].Content != "latest" || cost <= 0 {
		t.Fatalf("PruneHistory(0) = (%v, %d, %d)", trimmed, dropped, cost)
	}

	anchor := 3
	body, _, hash, set, err := SelectBodyRange(PromptInputs{
		BodyText:           "甲乙丙丁戊",
		ContinuationAnchor: &anchor,
	})
	if err != nil || body != "甲乙丙" || !set || hash != workspace.AnchorPrefixHash("甲乙丙") {
		t.Fatalf("SelectBodyRange = (%q, %q, %v, %v)", body, hash, set, err)
	}

	out := AssembleChatPrompt(PromptInputs{
		ProjectID:           "p1",
		BodyText:            strings.Repeat("正文", 100),
		BodyPromptSendWhole: true,
		Settings:            models.AppSettings{},
		History: []models.ChatMessage{
			{Role: models.RoleUser, Variants: []string{"第一轮"}},
			{Role: models.RoleAssistant, Variants: []string{"回复一"}},
			{Role: models.RoleUser, Variants: []string{"第二轮"}},
		},
		Budget: Budget{EffectiveInputBudget: 20},
	})
	if len(out.Messages) == 0 || out.OmittedHistory == 0 || out.EstimatedTokens <= 0 {
		t.Fatalf("AssembleChatPrompt unexpected result: msgs=%d omitted=%d est=%d",
			len(out.Messages), out.OmittedHistory, out.EstimatedTokens)
	}
}
