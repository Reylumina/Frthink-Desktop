package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestBuildStoryChoiceMessagesCarriesState(t *testing.T) {
	state := NewMaterializedState("n1")
	state.DirectiveLedger.AppendVerbatim("禁止主角提前撤退", GlobalScope(), nil, "d1", models.Now())
	state.Threads["t1"] = ProspectiveThread{
		ID: "t1", Goal: "交出半封密信", ActivationCue: "城门关闭", State: ThreadReady,
	}
	page := NewEntityPage("c1", EntityCharacter, "某人")
	state.EntityPages["c1"] = page
	state.ActiveFacts["c1\x1flocation"] = WorldFactEvent{
		ID: "f1", EntityID: "c1", Attribute: "location", Value: "某门",
	}
	state.Pyramid.RecentSceneCards = []string{"雨夜城门"}
	messages := BuildStoryChoiceMessages(state, StoryChoiceContext{}, "城门绞盘吱呀作响。", 3)
	if len(messages) != 2 {
		t.Fatalf("messages = %+v", messages)
	}
	text := messages[0].Content + "\n" + messages[1].Content
	for _, want := range []string{"禁止主角提前撤退", "交出半封密信", "location=某门", "雨夜城门", "城门绞盘"} {
		if !strings.Contains(text, want) {
			t.Fatalf("prompt missing %q: %s", want, text)
		}
	}
	if !strings.Contains(messages[0].Content, "3 个") {
		t.Fatalf("count missing: %s", messages[0].Content)
	}
}

func TestParseStoryChoices(t *testing.T) {
	raw := "说明\n```json\n{\"choices\":[" +
		`{"title":"截停城门","direction":"某人扣住绞盘","tension_hook":"守卒示警","involved_entity_ids":["c1","c2"]},` +
		`{"title":"截停城门","direction":"重复标题被丢弃"},` +
		`{"title":"交出密信","direction":"某人把信交给旧友","risk":"旧友可能是内应","involvedEntityIDs":["c1"]}` +
		"]}\n```"
	choices, err := ParseStoryChoices(raw, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(choices) != 2 || choices[0].Title != "截停城门" || choices[1].TensionHook != "旧友可能是内应" {
		t.Fatalf("choices = %+v", choices)
	}
	if len(choices[0].InvolvedEntityIDs) != 2 || choices[1].InvolvedEntityIDs[0] != "c1" {
		t.Fatalf("entities = %+v", choices)
	}
	if choices[0].ID == choices[1].ID || !strings.HasPrefix(choices[0].ID, "choice_1_") {
		t.Fatalf("ids = %q %q", choices[0].ID, choices[1].ID)
	}
	if choices[0].RenderInstruction() != "截停城门：某人扣住绞盘（守卒示警）" {
		t.Fatalf("instruction = %q", choices[0].RenderInstruction())
	}
}

func TestParseStoryChoicesRejectsEmpty(t *testing.T) {
	if _, err := ParseStoryChoices(`{"choices":[]}`, 3); err == nil {
		t.Fatal("empty choices accepted")
	}
	if _, err := ParseStoryChoices("no json", 3); err == nil {
		t.Fatal("missing JSON accepted")
	}
}

// The choice request carries the author's baseline, the recent exchanges and the
// point-of-view blind spots, in that order, because iOS sends the same three things
// and a branch must not break the rules or leak what the character cannot know.
func TestStoryChoiceMessagesCarryTheAuthorContext(t *testing.T) {
	state := NewMaterializedState("n1")
	page := NewEntityPage("c1", EntityCharacter, "某人")
	state.EntityPages["c1"] = page
	state.EpistemicBeliefs["b1"] = EpistemicBelief{
		ID: "b1", CharacterID: "c1", Topic: "密信来源", BelievedTruth: "信是旧友寄来的",
	}
	state.EpistemicBeliefs["b2"] = EpistemicBelief{
		ID: "b2", CharacterID: "c1", Topic: "城防内应", BelievedTruth: "守将通敌", KnowsSecret: true,
	}
	context := StoryChoiceContext{
		CreativeBaseline: []string{"冷硬现实主义，不写解释性段落。", "# 语气\n短句为主。"},
		RecentDialogue: []models.ChatMessage{
			models.NewChatMessage(models.RoleUser, "让这一场收得更冷"),
			models.NewChatMessage(models.RoleAssistant, "雨停之前不要给答案"),
		},
		POVCharacterID: "c1",
	}
	messages := BuildStoryChoiceMessages(state, context, "城门绞盘吱呀作响。", 3)
	text := messages[1].Content
	baseline := strings.Index(text, "【作者创作基准（必须优先遵守）】")
	intent := strings.Index(text, "【近期创作意图】")
	blind := strings.Index(text, "【当前视角（POV：某人）信息盲区（禁止选项提前泄密）】")
	tail := strings.Index(text, "【当前正文末尾】")
	if baseline < 0 || intent < 0 || blind < 0 || tail < 0 {
		t.Fatalf("a section is missing: %s", text)
	}
	if baseline >= intent || intent >= blind || blind >= tail {
		t.Fatalf("sections are out of order: %s", text)
	}
	if strings.Contains(text, "守将通敌") {
		t.Fatalf("a known secret leaked into the blind spots: %s", text)
	}
	if !strings.Contains(text, "作者指令：让这一场收得更冷") {
		t.Fatalf("the author's last instruction is missing: %s", text)
	}
}

// An empty manuscript still gets a section, so the model is not asked to continue
// nothing.
func TestStoryChoiceMessagesPlaceholderForAnEmptyTail(t *testing.T) {
	state := NewMaterializedState("n1")
	messages := BuildStoryChoiceMessages(state, StoryChoiceContext{}, "   ", 3)
	if !strings.Contains(messages[1].Content, "【当前正文末尾】\n（暂无正文）") {
		t.Fatalf("placeholder missing: %s", messages[1].Content)
	}
}
