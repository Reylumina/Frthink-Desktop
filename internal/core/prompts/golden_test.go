package prompts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// writerFixture builds a book with every slot the writer prompt has: a preset, a
// skill, shared worlds, flavor rules, a corpus entry, worldbook entries, characters,
// events, a long-term rules summary and a body. It is deliberately small in content
// and complete in structure, so the golden below changes only when the assembly does.
func writerFixture() (PromptAssembly, []models.LLMMessage, string) {
	world := models.NewWorldBook()
	world.WorldbookEntries = []models.WorldbookEntry{
		{ID: "w1", Title: "某城", Body: "雨总在黄昏后落下。", Enabled: true},
		{ID: "w2", Title: "停用词条", Body: "不该出现。", Enabled: false},
	}
	world.Characters = []models.CharacterCard{
		models.NewCharacterCard("某人"),
	}
	world.Characters[0].Identity = "守夜人"
	world.Characters[0].Personality = "寡言"
	world.Characters[0].Goals = "守住灯"
	world.Characters[0].Boundaries = "不欠人情"
	world.Characters[0].Aliases = []string{"老某"}
	world.Events = []models.EventCard{{ID: "e1", Title: "雨夜城门", Scene: "城门", Cause: "守将起疑", Development: "绞盘被扣下", Consequence: "某人无法关门"}}
	world.StyleTemplate = "克制，留白"
	world.LongTermRules = "长期规则：不写解释性段落。"

	settings := models.NewSettings()
	settings.GlobalPreset = "冷硬现实主义"
	settings.AIFlavorRules = "少用成语"
	settings.Skills = []models.Skill{{ID: "s1", Name: "语气", Content: "短句为主", Enabled: true}}
	settings.UniverseEntries = []models.UniverseEntry{
		{ID: "u1", Title: "北境", Body: "常年落雪", Enabled: true},
	}
	settings.CorpusEnabled = true
	settings.CorpusLibraries = []models.CorpusLibrary{{
		ID: "l1", Name: "浓雾对白", Enabled: true,
		Entries: []models.CorpusEntry{{ID: "x1", Title: "短句", Category: "对白", Text: "雾散之后只剩一道白。"}},
	}}

	assembly := From(world, "雨落在铁皮屋顶上。", "本书补充：保持短句。", settings, "p1", []string{"u1"}, TailBodyRange(200))
	history := []models.LLMMessage{models.UserMessage("上一轮的问题"), models.AssistantMessage("上一轮的回答")}
	return assembly, history, "接着写，别解释。"
}

// The writer prompt is the contract with the model: the block order, the headings and
// the separators decide what the model reads. Pinning it means a refactor cannot
// quietly reorder or drop a slot, and a deliberate change shows up as a reviewed diff
// of testdata/writer-prompt.golden instead of a behavior nobody notices.
func TestWriterPromptMatchesItsGolden(t *testing.T) {
	assembly, history, instruction := writerFixture()
	messages := WritingMessages(assembly, history, instruction, nil)
	var rendered strings.Builder
	for i, message := range messages {
		rendered.WriteString("\nMESSAGE " + string(rune('0'+i)) + " " + message.Role + "\n")
		rendered.WriteString(message.Content)
		rendered.WriteString("\n")
	}

	path := filepath.Join("testdata", "writer-prompt.golden")
	golden, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if writeErr := os.MkdirAll(filepath.Dir(path), 0o755); writeErr != nil {
			t.Fatal(writeErr)
		}
		if writeErr := os.WriteFile(path, []byte(rendered.String()), 0o644); writeErr != nil {
			t.Fatal(writeErr)
		}
		t.Fatalf("the golden did not exist; it is now written for review. Read %s and run the test again", path)
	}
	if string(golden) != rendered.String() {
		t.Fatalf("the writer prompt changed.\nWant:\n%s\n\nGot:\n%s", string(golden), rendered.String())
	}
}

// The system prompt carries one heading per slot and no empty ones, which is what
// makes the golden readable: an empty slot must vanish rather than leave a stray
// heading.
func TestSystemPromptSkipsEmptySlots(t *testing.T) {
	empty := PromptAssembly{}
	prompt := SystemPrompt(WritingBlocks(empty))
	if strings.Contains(prompt, "# \n") || strings.Contains(prompt, "\n\n\n") {
		t.Fatalf("empty blocks left gaps:\n%s", prompt)
	}
}
