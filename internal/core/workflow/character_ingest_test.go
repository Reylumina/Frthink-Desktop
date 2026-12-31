package workflow

import (
	"context"
	"errors"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

type toolCallStubClient struct {
	stubLLMClient
	toolCallFn func(ctx context.Context, req llm.Request) ([]models.LLMToolCall, error)
}

func (s *toolCallStubClient) CompleteToolCall(ctx context.Context, req llm.Request) ([]models.LLMToolCall, error) {
	if s.toolCallFn != nil {
		return s.toolCallFn(ctx, req)
	}
	return nil, nil
}

func TestCharacterIngestRequestAndExtract(t *testing.T) {
	req := CharacterIngestRequest("deepseek-flash", "林渊是剑修。", 512)
	if req.Stream || req.Thinking != nil {
		t.Fatalf("unexpected request flags: stream=%v thinking=%v", req.Stream, req.Thinking)
	}
	if req.AttemptID == "" {
		t.Fatal("expected AttemptID to be populated")
	}
	if req.MaxTokens != MinCharacterIngestTokens {
		t.Fatalf("MaxTokens = %d, want %d", req.MaxTokens, MinCharacterIngestTokens)
	}

	client := &toolCallStubClient{
		toolCallFn: func(_ context.Context, req llm.Request) ([]models.LLMToolCall, error) {
			if req.ToolChoiceName != "create_character_card" {
				t.Fatalf("ToolChoiceName = %q", req.ToolChoiceName)
			}
			return []models.LLMToolCall{{
				FunctionName: "create_character_card",
				Arguments:    `{"name":"林渊","identity":"剑修","aliases":["林渊","阿渊"]}`,
			}}, nil
		},
	}
	card, err := ExtractCharacterCard(t.Context(), client, "deepseek-flash", "林渊是剑修。", 8192)
	if err != nil {
		t.Fatal(err)
	}
	if card.Name != "林渊" || card.Identity != "剑修" || len(card.Aliases) != 1 || card.Aliases[0] != "阿渊" {
		t.Fatalf("card = %+v", card)
	}

	emptyClient := &toolCallStubClient{}
	if _, err := ExtractCharacterCard(t.Context(), emptyClient, "m", "c", 1024); err == nil {
		t.Fatal("expected error when tool returns no calls")
	}

	errClient := &toolCallStubClient{
		toolCallFn: func(_ context.Context, _ llm.Request) ([]models.LLMToolCall, error) {
			return nil, errors.New("network down")
		},
	}
	if _, err := ExtractCharacterCard(t.Context(), errClient, "m", "c", 1024); err == nil {
		t.Fatal("expected error from client")
	}
}

func TestMergeCharacterCardWorkflow(t *testing.T) {
	world := models.WorldBook{}
	existing := models.NewCharacterCard("林渊")
	existing.Personality = "冷静"
	existing.CustomEntries = []models.CharacterCardCustomEntry{{ID: "ce1", Title: "外貌", Body: "旧外貌"}}
	world.Characters = []models.CharacterCard{existing}

	incoming := models.NewCharacterCard("林渊")
	incoming.Identity = "剑修"
	incoming.CustomEntries = []models.CharacterCardCustomEntry{
		{ID: "ce-new", Title: "外貌", Body: "新外貌"},
		{ID: "ce-2", Title: "佩剑", Body: "青霜"},
	}
	merged, updated := MergeCharacterCard(&world, incoming)
	if !updated || merged.ID != existing.ID {
		t.Fatalf("updated=%v id=%q want %q", updated, merged.ID, existing.ID)
	}
	if merged.Personality != "冷静" || merged.Identity != "剑修" {
		t.Fatalf("merged = %+v", merged)
	}
	if len(merged.CustomEntries) != 2 || merged.CustomEntries[0].ID != "ce1" || merged.CustomEntries[0].Body != "新外貌" {
		t.Fatalf("custom entries = %+v", merged.CustomEntries)
	}
}
