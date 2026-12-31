package app

import (
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

func TestCharacterCardFromToolCall(t *testing.T) {
	call := models.LLMToolCall{
		FunctionName: "create_character_card",
		Arguments: `{
			"name": " 林渊 ",
			"identity": "剑修",
			"personality": "冷静",
			"voice": "低沉",
			"goals": "复仇",
			"boundaries": "不伤无辜",
			"personal_memory": "幼年失散",
			"relationship_attitudes": "对苏晚信任",
			"aliases": ["阿渊", " ", ""],
			"custom_entries": [
				{"name": "外貌", "content": "左眉有疤"},
				{"name": "", "content": "忽略"}
			]
		}`,
	}
	card, err := workflow.CharacterCardFromToolCall(call)
	if err != nil {
		t.Fatal(err)
	}
	if card.Name != "林渊" || card.Identity != "剑修" || card.PersonalMemory != "幼年失散" {
		t.Fatalf("card = %+v", card)
	}
	if len(card.Aliases) != 1 || card.Aliases[0] != "阿渊" {
		t.Fatalf("aliases = %+v", card.Aliases)
	}
	if len(card.CustomEntries) != 1 ||
		card.CustomEntries[0].Title != "外貌" ||
		card.CustomEntries[0].Body != "左眉有疤" {
		t.Fatalf("custom entries = %+v", card.CustomEntries)
	}
}

func TestCharacterCardRejectsMissingName(t *testing.T) {
	_, err := workflow.CharacterCardFromToolCall(models.LLMToolCall{
		FunctionName: "create_character_card",
		Arguments:    `{"name":"  "}`,
	})
	if err == nil {
		t.Fatal("empty name was accepted")
	}
}

func TestMergeCharacterCardUpdatesByName(t *testing.T) {
	world := models.WorldBook{}
	existing := models.NewCharacterCard("林渊")
	existing.Identity = "旧身份"
	existing.GroupID = "group-1"
	disabled := new(false)
	existing.Enabled = disabled
	existing.Memories = []models.CharacterMemory{{ID: "m1", Content: "旧记忆"}}
	world.Characters = []models.CharacterCard{existing}

	card := models.NewCharacterCard("林渊")
	card.Identity = "新身份"
	merged, updated := workflow.MergeCharacterCard(&world, card)
	if !updated {
		t.Fatal("same-name card was appended instead of updated")
	}
	if len(world.Characters) != 1 {
		t.Fatalf("characters = %d", len(world.Characters))
	}
	got := world.Characters[0]
	if got.ID != existing.ID || got.Identity != "新身份" ||
		got.GroupID != "group-1" || got.Enabled != disabled ||
		len(got.Memories) != 1 || got.Memories[0].Content != "旧记忆" {
		t.Fatalf("merged card = %+v", got)
	}
	if merged.ID != existing.ID {
		t.Fatalf("returned id = %q", merged.ID)
	}
}

func TestMergeCharacterCardAppendsNewName(t *testing.T) {
	world := models.WorldBook{}
	_, updated := workflow.MergeCharacterCard(&world, models.NewCharacterCard("苏晚"))
	if updated || len(world.Characters) != 1 {
		t.Fatalf("world characters = %+v", world.Characters)
	}
}

// A card that arrives under an alias updates the canonical card instead of
// creating a second one.
func TestMergeCharacterCardMatchesAnAlias(t *testing.T) {
	world := models.WorldBook{}
	existing := models.NewCharacterCard("林渊")
	existing.Aliases = []string{"阿渊"}
	world.Characters = []models.CharacterCard{existing}

	incoming := models.NewCharacterCard(" 阿渊 ")
	incoming.Identity = "剑修"
	merged, updated := workflow.MergeCharacterCard(&world, incoming)
	if !updated || len(world.Characters) != 1 {
		t.Fatalf("characters = %+v", world.Characters)
	}
	if got := world.Characters[0]; got.Name != "林渊" || got.Identity != "剑修" {
		t.Fatalf("merged card = %+v", got)
	}
	if merged.Name != "林渊" {
		t.Fatalf("returned name = %q", merged.Name)
	}
}

// An extraction that omits a field keeps the text the author already had.
func TestMergeCharacterCardKeepsFieldsTheModelOmitted(t *testing.T) {
	world := models.WorldBook{}
	existing := models.NewCharacterCard("林渊")
	existing.Personality = "冷静"
	existing.Voice = "低沉"
	world.Characters = []models.CharacterCard{existing}

	incoming := models.NewCharacterCard("林渊")
	incoming.Identity = "剑修"
	workflow.MergeCharacterCard(&world, incoming)
	got := world.Characters[0]
	if got.Identity != "剑修" || got.Personality != "冷静" || got.Voice != "低沉" {
		t.Fatalf("merged card = %+v", got)
	}
}

// Aliases are trimmed, deduplicated and never repeat the canonical name.
func TestCharacterCardAliasesDropNameAndDuplicates(t *testing.T) {
	card, err := workflow.CharacterCardFromToolCall(models.LLMToolCall{
		FunctionName: "create_character_card",
		Arguments:    `{"name":"林渊","aliases":["林渊","阿渊"," 阿渊 ",""]}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(card.Aliases) != 1 || card.Aliases[0] != "阿渊" {
		t.Fatalf("aliases = %+v", card.Aliases)
	}
}

func TestCharacterIngestRequestOmitsInitialThinkingAndUsesProviderBudget(t *testing.T) {
	req := workflow.CharacterIngestRequest("deepseek-flash", "林渊是剑修。", 8192)
	if req.Stream {
		t.Fatal("expected non-streaming request")
	}
	if req.Thinking != nil {
		t.Fatalf("Thinking = %v, want nil on initial request", *req.Thinking)
	}
	if req.AttemptID == "" {
		t.Fatal("expected non-empty AttemptID for thinking-disabled retry")
	}
	if req.MaxTokens != 8192 {
		t.Fatalf("MaxTokens = %d, want 8192", req.MaxTokens)
	}
	if !req.FailOnLength {
		t.Fatal("expected FailOnLength to be enabled")
	}
	if req.ToolChoiceName != "create_character_card" || len(req.Tools) != 1 {
		t.Fatalf("tool choice = %q, tools = %d", req.ToolChoiceName, len(req.Tools))
	}

	small := workflow.CharacterIngestRequest("deepseek-flash", "林渊是剑修。", 512)
	if small.MaxTokens != workflow.MinCharacterIngestTokens {
		t.Fatalf("small MaxTokens = %d, want %d", small.MaxTokens, workflow.MinCharacterIngestTokens)
	}
}
