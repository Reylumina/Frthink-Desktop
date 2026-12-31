package prompts

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestLLMMessagesContextModes(t *testing.T) {
	history := []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "原问题"),
		models.NewChatMessage(models.RoleAssistant, "原回答"),
		models.NewChatMessage(models.RoleUser, "暂时排除"),
	}
	history[0].ContextMode = models.MessageContextSummaryOnly
	history[0].PrunedSummary = "前情事实"
	history[1].SetReasoning("思考", 0)
	history[2].ContextMode = models.MessageContextExcluded
	out := LLMMessages(history, models.ReasoningContextAll)
	if len(out) != 2 {
		t.Fatalf("messages = %d", len(out))
	}
	if out[0].Content != "[前情摘要：前情事实]" || out[0].Role != "user" {
		t.Fatalf("summary = %+v", out[0])
	}
	if out[1].Content != "原回答" || out[1].ReasoningContent != "思考" {
		t.Fatalf("normal = %+v", out[1])
	}
}

func TestCharacterBlockDropsEmptyFieldsAndSupports405Rules(t *testing.T) {
	card := models.CharacterCard{
		ID:                    "c1",
		Name:                  "林见",
		Voice:                 "低声",
		VoiceSamples:          []string{"别回头。", "", "走快点。"},
		Goals:                 "活下去",
		Aliases:               []string{"阿见", "林队长"},
		PersonalMemory:        "不应输出",
		RelationshipAttitudes: "不应输出",
		CustomEntries:         []models.CharacterCardCustomEntry{{Title: "武器", Body: "短刀"}},
	}
	block := CharacterBlock(card)
	for _, want := range []string{
		"# 林见",
		"说话方式：低声",
		"对白示例：别回头。",
		"对白示例：走快点。",
		"目标：活下去",
		"别名：阿见、林队长",
		"武器：短刀",
	} {
		if !strings.Contains(block, want) {
			t.Fatalf("missing %q in block:\n%s", want, block)
		}
	}
	for _, unwanted := range []string{"身份：", "人物记忆", "对其他人物的印象与态度", "不应输出"} {
		if strings.Contains(block, unwanted) {
			t.Fatalf("unexpected %q in block:\n%s", unwanted, block)
		}
	}

	trimmed := CharacterBlockForAnchor(card, true)
	for _, unwanted := range []string{"目标：", "别名：", "武器："} {
		if strings.Contains(trimmed, unwanted) {
			t.Fatalf("anchor-trimmed block kept %q:\n%s", unwanted, trimmed)
		}
	}

	emptyFields := CharacterBlock(models.CharacterCard{Name: "无名"})
	if emptyFields != "# 无名\n（仅保留姓名与视角身份）" {
		t.Fatalf("emptyFields = %q", emptyFields)
	}
	if got := CharacterBlock(models.CharacterCard{}); got != "" {
		t.Fatalf("empty card should be skipped, got %q", got)
	}
}

func TestWritingBlockOrder(t *testing.T) {
	world := models.NewWorldBook()
	world.StyleTemplate = "仿写模板正文"
	world.PlotOutline = "全书方向梗概"
	world.Events = []models.EventCard{models.NewEventCard("开场")}
	world.WorldbookEntries = []models.WorldbookEntry{
		{ID: "w1", Title: "城", Body: "某城", Enabled: true},
		{ID: "w-skip", Title: "演绎剧本", Body: "应跳过", Enabled: true},
	}
	world.Characters = []models.CharacterCard{{ID: "c1", Name: "林见", Enabled: new(true)}}
	world.LongTermRules = "保持第一人称。"
	world.SummarySourceHash = (models.SummaryKey{}).SourceHash([]string{"user:m1:hash"})
	world.SummarySourceMessageKeys = []string{"user:m1:hash"}

	settings := models.NewSettings()
	settings.GlobalPreset = "全局预设正文"
	settings.AIFlavorRules = "少用套话"
	settings.Skills = []models.Skill{{ID: "s1", Name: "技能一", Content: "内容", Enabled: true}}
	settings.UniverseEntries = []models.UniverseEntry{{ID: "u1", Title: "宇宙", Body: "共享", Kind: models.UniverseWorldbook, Enabled: true}}
	settings.EnabledUniverseEntryIDs = []string{"u1"}

	assembly := From(world, "正文", "补充", settings, "p1", []string{"u1"}, TailBodyRange(2))
	assembly.StyleSkill = &StyleSkillInput{ID: "st1", Name: "冷峻", Prompt: "短句"}
	assembly.ContinuationAnchor = "上一轮回复末尾"
	blocks := WritingBlocks(assembly)
	keys := make([]string, 0, len(blocks))
	for _, block := range blocks {
		keys = append(keys, block.Key)
	}
	want := []string{
		"preset:global", "skill:s1", "preference:style", "universe:u1",
		"task:writing-pov", "skill:style:st1", "character:c1", "worldbook:w1",
		"body:authoritative", "task:continuation-anchor", "world:imitation-template",
		assembly.SummaryBlockKey(), "world:plot-outline",
	}
	if strings.Join(keys, "|") != strings.Join(want, "|") {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	if !strings.Contains(assembly.PlotOutline, "【整篇梗概·仅供方向参考】") || !strings.Contains(assembly.PlotOutline, "【已记录事件·事实优先】") {
		t.Fatalf("plot outline not merged: %q", assembly.PlotOutline)
	}
	bodyIdx := -1
	for i, b := range blocks {
		if b.Key == "body:authoritative" {
			bodyIdx = i
			break
		}
	}
	if bodyIdx < 0 || !strings.Contains(blocks[bodyIdx].Title, "末尾 2 字") {
		t.Fatalf("body range title = %q", blocks[bodyIdx].Title)
	}
	sourceIDs := assembly.SourceIDs()
	if strings.Join(keys, "|") != strings.Join(sourceIDs, "|") {
		t.Fatalf("WritingBlocks keys %v != SourceIDs %v", keys, sourceIDs)
	}
}

func TestRenderSinglePass(t *testing.T) {
	got := Render("{{a}} and {{b}}", map[string]string{
		"a": "{{b}}",
		"b": "done",
	})
	if got != "{{b}} and done" {
		t.Fatalf("Render = %q, want %q", got, "{{b}} and done")
	}
}

func TestWritingMessagesPutBodyBeforeImitation(t *testing.T) {
	world := models.NewWorldBook()
	world.StyleTemplate = "仿写模板正文"
	assembly := From(world, "正文", "", models.NewSettings(), "p1", nil, FullBodyRange())
	messages := WritingMessages(assembly, []models.LLMMessage{models.UserMessage("写下去")}, "", nil)
	if len(messages) < 3 {
		t.Fatalf("messages = %d", len(messages))
	}
	bodyIndex, imitationIndex := -1, -1
	for i, message := range messages {
		if strings.Contains(message.Content, "【当前书稿正文") {
			bodyIndex = i
		}
		if strings.Contains(message.Content, "仿写模板：") {
			imitationIndex = i
		}
	}
	if bodyIndex < 0 || imitationIndex < 0 || bodyIndex >= imitationIndex {
		t.Fatalf("body index %d, imitation index %d", bodyIndex, imitationIndex)
	}
	if messages[len(messages)-1].Content != "写下去" {
		t.Fatalf("last message = %q", messages[len(messages)-1].Content)
	}
}

// The recentTwo policy keeps the reasoning of the last two assistant turns, and
// with a single turn that means that one, so a short conversation replays its
// reasoning instead of dropping it.
func TestRecentTwoReasoningKeepsTheOnlyAssistantTurn(t *testing.T) {
	single := []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "问题"),
		models.NewChatMessage(models.RoleAssistant, "回答"),
	}
	single[1].SetReasoning("唯一一段思考", 0)
	out := LLMMessages(single, models.ReasoningContextRecentTwo)
	if len(out) != 2 {
		t.Fatalf("messages = %d, want 2", len(out))
	}
	if out[1].ReasoningContent != "唯一一段思考" {
		t.Fatalf("reasoning = %q, want the only assistant turn's reasoning", out[1].ReasoningContent)
	}

	// With three assistant turns the oldest drops its reasoning and the two newest
	// keep theirs.
	history := []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "问题"),
		models.NewChatMessage(models.RoleAssistant, "回答"),
		models.NewChatMessage(models.RoleUser, "再问"),
		models.NewChatMessage(models.RoleAssistant, "再答"),
		models.NewChatMessage(models.RoleUser, "三问"),
		models.NewChatMessage(models.RoleAssistant, "三答"),
	}
	for i, reasoning := range map[int]string{1: "第一段思考", 3: "第二段思考", 5: "第三段思考"} {
		history[i].SetReasoning(reasoning, 0)
	}
	out = LLMMessages(history, models.ReasoningContextRecentTwo)
	if out[1].ReasoningContent != "" {
		t.Fatalf("the oldest turn kept its reasoning: %q", out[1].ReasoningContent)
	}
	for _, index := range []int{3, 5} {
		if out[index].ReasoningContent == "" {
			t.Fatalf("turn %d lost its reasoning under recentTwo", index)
		}
	}
}
