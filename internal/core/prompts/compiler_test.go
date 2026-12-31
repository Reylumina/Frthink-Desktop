package prompts

import (
	"fmt"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestAllowsSourceAllPurposes(t *testing.T) {
	cases := []struct {
		purpose RequestPurpose
		key     string
		want    bool
	}{
		// Director
		{PurposeDirector, "director:rules", true},
		{PurposeDirector, "facts:global", true},
		{PurposeDirector, "script:current", true},
		{PurposeDirector, "scene:hall", true},
		{PurposeDirector, "relations:pair", true},
		{PurposeDirector, "history:public:1", true},
		{PurposeDirector, "candidates:list", true},
		{PurposeDirector, "topics:active", true},
		{PurposeDirector, "task:director", true},
		{PurposeDirector, "builtin:director", true},
		{PurposeDirector, "npc:self", false},
		{PurposeDirector, "body:authoritative", false},

		// NPC (strict isolation)
		{PurposeNPC, "npc:self", true},
		{PurposeNPC, "npc:self:profile", true},
		{PurposeNPC, "perception:room", true},
		{PurposeNPC, "facts:known:c1", true},
		{PurposeNPC, "phone:self:inbox", true},
		{PurposeNPC, "topics:self:1", true},
		{PurposeNPC, "task:npc-turn", true},
		{PurposeNPC, "director:plan", false},
		{PurposeNPC, "writing:style", false},
		{PurposeNPC, "draft:next", false},
		{PurposeNPC, "facts:global", false},
		{PurposeNPC, "facts:global:secret", false},
		{PurposeNPC, "future:twist", false},
		{PurposeNPC, "npc-private:other", false},
		{PurposeNPC, "body:authoritative", false},

		// Translation & BubbleRevision
		{PurposeTranslation, "task:translate", true},
		{PurposeTranslation, "builtin:system", true},
		{PurposeTranslation, "translation:source", true},
		{PurposeTranslation, "revision:draft", true},
		{PurposeTranslation, "character:c1", false},
		{PurposeBubbleRevision, "task:revise", true},
		{PurposeBubbleRevision, "revision:bubble", true},
		{PurposeBubbleRevision, "preset:global", false},

		// Writing
		{PurposeWriting, "preset:global", true},
		{PurposeWriting, "character:c1", true},
		{PurposeWriting, "rules:ai-flavor", true},
		{PurposeWriting, "body:authoritative", true},
		{PurposeWriting, "task:writing-pov", true},
		{PurposeWriting, "director:plan", false},
		{PurposeWriting, "npc:self", false},
		{PurposeWriting, "facts:known:c1", false},
		{PurposeWriting, "phone:self:inbox", false},

		// Auxiliary purposes
		{PurposeUserMessageSummary, "task:summary", true},
		{PurposeUserMessageSummary, "summary:long-term", true},
		{PurposeUserMessageSummary, "setting:global", true},
		{PurposeUserMessageSummary, "director:plan", false},
		{PurposeCorpusCollection, "corpus:lib:1", true},
		{PurposeCorpusCollection, "builtin:corpus", true},
		{PurposeCorpusCollection, "npc:self", false},
		{PurposeWorldDistillation, "world:plot-outline", true},
		{PurposeWorldDistillation, "character:c1", true},
		{PurposeWorldDistillation, "body:authoritative", true},
		{PurposeWorldDistillation, "phone:self:1", false},

		// Empty / unknown
		{PurposeWriting, "   ", false},
		{RequestPurpose("UNKNOWN"), "task:anything", false},
	}

	for _, tc := range cases {
		if got := AllowsSource(tc.purpose, tc.key); got != tc.want {
			t.Errorf("AllowsSource(%q, %q) = %v, want %v", tc.purpose, tc.key, got, tc.want)
		}
	}
}

func TestFilterBlocksPreferencesAndIsolation(t *testing.T) {
	input := []PromptBlock{
		{Key: "assistant:project:p1", Category: CategoryAgentPrompt, Title: "助手"},
		{Key: "preset:global", Category: CategoryPreset, Title: "预设"},
		{Key: "rules:ai-flavor", Category: CategoryAIFlavorRules, Title: "审查"},
		{Key: "skill:s1", Category: CategorySkill, Title: "技能"},
		{Key: "director:secret", Category: CategoryAgentPrompt, Title: "导演"},
		{Key: "body:authoritative", Category: CategoryAuthoritativeBody, Title: "正文"},
	}
	snapshot := append([]PromptBlock(nil), input...)

	got := FilterBlocks(input, CompileOptions{
		Purpose:                 PurposeWriting,
		ExcludeProjectAssistant: true,
		BlockPreferences: []BlockPreference{
			{Category: CategorySkill, Enabled: false, Order: 1},
			{Category: CategoryAIFlavorRules, Enabled: true, Order: 0},
			{Category: CategoryPreset, Enabled: true, Order: 2},
		},
	})

	keys := make([]string, 0, len(got))
	for _, b := range got {
		keys = append(keys, b.Key)
	}
	want := "rules:ai-flavor|preset:global|body:authoritative"
	if strings.Join(keys, "|") != want {
		t.Fatalf("keys = %s, want %s", strings.Join(keys, "|"), want)
	}
	for i := range input {
		if input[i].Key != snapshot[i].Key {
			t.Fatalf("input slice was mutated at %d", i)
		}
	}
}

func TestValidateDedicatedMessages(t *testing.T) {
	valid := []models.LLMMessage{
		models.SystemMessage("SYS"),
		models.UserMessage("DATA"),
	}
	for _, purpose := range []RequestPurpose{PurposeTranslation, PurposeBubbleRevision, PurposeDirector, PurposeNPC} {
		if err := ValidateDedicatedMessages(purpose, valid, "SYS"); err != nil {
			t.Fatalf("%s rejected valid messages: %v", purpose, err)
		}
		if err := ValidateDedicatedMessages(purpose, valid, "OTHER"); err == nil {
			t.Fatalf("%s accepted mismatched expectedSystem", purpose)
		}
		if err := ValidateDedicatedMessages(purpose, []models.LLMMessage{models.UserMessage("only")}, ""); err == nil || !strings.Contains(err.Error(), "专用请求只允许任务指令和本次资料") {
			t.Fatalf("%s wrong error for length=1: %v", purpose, err)
		}
		if err := ValidateDedicatedMessages(purpose, []models.LLMMessage{models.UserMessage("u"), models.AssistantMessage("a")}, ""); err == nil || !strings.Contains(err.Error(), "专用请求只允许任务指令和本次资料") {
			t.Fatalf("%s wrong error for bad roles: %v", purpose, err)
		}
	}
	if err := ValidateDedicatedMessages(PurposeWriting, []models.LLMMessage{models.UserMessage("only")}, "SYS"); err == nil || !strings.Contains(err.Error(), "该任务必须通过提示词编译器组装") {
		t.Fatalf("non-dedicated purpose should fail with compiler error, got: %v", err)
	}
	for _, purpose := range []RequestPurpose{PurposeTranslation, PurposeBubbleRevision, PurposeDirector, PurposeNPC} {
		blankSys := []models.LLMMessage{models.SystemMessage("   "), models.UserMessage("DATA")}
		if err := ValidateDedicatedMessages(purpose, blankSys, ""); err == nil || !strings.Contains(err.Error(), "专用请求只允许任务指令和本次资料") {
			t.Fatalf("%s accepted blank system message: %v", purpose, err)
		}
		blankUser := []models.LLMMessage{models.SystemMessage("SYS"), models.UserMessage("\t\n")}
		if err := ValidateDedicatedMessages(purpose, blankUser, ""); err == nil || !strings.Contains(err.Error(), "专用请求只允许任务指令和本次资料") {
			t.Fatalf("%s accepted blank user message: %v", purpose, err)
		}
	}
}

func TestParseNarrativePOV(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"请以林见的视角继续写", "林见"},
		{"从现在开始切换到陈默视角，写他进门", "陈默"},
		{"他冷笑说「用林见的视角看吧」，其实继续推进剧情", ""},
		{"不要用林见的视角，改用苏晚的视角描写", "苏晚"},
		{"不要用林见的视角", ""},
		{"先用林见视角，但接下来改为全知视角推进", ""},
		{"解除视角限制，恢复自由叙述", ""},
		{"视角：阿青", "阿青"},
		{"正常续写这一段", ""},
	}
	for _, tc := range cases {
		if got := ParseNarrativePOV(tc.text); got != tc.want {
			t.Errorf("ParseNarrativePOV(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestResolveNarrativePOVAndBlock(t *testing.T) {
	active := []models.CharacterCard{
		{ID: "c1", Name: "林见", Aliases: []string{"阿见"}},
		{ID: "c2", Name: "陈默", Aliases: []string{"小默"}},
		{ID: "c3", Name: "苏墨", Aliases: []string{"小默"}},
	}

	none := ResolveNarrativePOV("", active)
	if none.Kind != POVNone {
		t.Fatalf("none = %+v", none)
	}
	resolved := ResolveNarrativePOV("阿见", active)
	if resolved.Kind != POVResolved || resolved.Character == nil || resolved.Character.ID != "c1" {
		t.Fatalf("resolved = %+v", resolved)
	}
	ambiguous := ResolveNarrativePOV("小默", active)
	if ambiguous.Kind != POVAmbiguous {
		t.Fatalf("ambiguous = %+v", ambiguous)
	}
	unresolved := ResolveNarrativePOV("无名氏", active)
	if unresolved.Kind != POVUnresolved {
		t.Fatalf("unresolved = %+v", unresolved)
	}

	for _, tc := range []struct {
		res  POVResolution
		want string
	}{
		{none, "未指定单一角色限知视角"},
		{resolved, "当前叙事视角人物：林见。"},
		{ambiguous, "视角人物名称存在同名/别名歧义"},
		{unresolved, "指令指定的视角人物无法在当前启用人物中唯一解析"},
	} {
		block := WritingPOVBlock(tc.res)
		if block.Key != "task:writing-pov" || block.Category != CategoryAgentPrompt || block.Scope != ScopeCurrentTurn || block.Title != "叙事视角与信息边界" || !block.Locked {
			t.Fatalf("unexpected block metadata: %+v", block)
		}
		if !strings.Contains(block.Body, tc.want) {
			t.Fatalf("block body %q missing %q", block.Body, tc.want)
		}
		if !strings.Contains(block.Body, "【叙事视角与信息边界】") {
			t.Fatalf("block body missing header: %q", block.Body)
		}
	}
}

func TestStyleSkillBlockCapsExamplesAtFive(t *testing.T) {
	examples := make([]StyleExample, 0, 7)
	for i := 1; i <= 7; i++ {
		examples = append(examples, StyleExample{
			Title: fmt.Sprintf("段落%d", i),
			Text:  fmt.Sprintf("示例正文%d", i),
			Note:  "克制留白",
		})
	}
	block := StyleSkillBlock(StyleSkillInput{
		ID:            "noir",
		Name:          "冷硬派",
		Prompt:        "短句为主。",
		AvoidPatterns: []string{"过度形容", "感叹号堆砌"},
		Examples:      examples,
	})
	if block.Key != "skill:style:noir" || block.Category != CategorySkill || block.Scope != ScopeProject || block.Title != "文风：冷硬派" {
		t.Fatalf("unexpected metadata: %+v", block)
	}
	if !strings.Contains(block.Body, "【目标文风】") || !strings.Contains(block.Body, "避免：过度形容；感叹号堆砌") {
		t.Fatalf("missing 405 style skill headers: %s", block.Body)
	}
	if !strings.Contains(block.Body, "普通表达：段落5\n应用文风后：示例正文5（克制留白）") {
		t.Fatalf("missing 5th example: %s", block.Body)
	}
	if strings.Contains(block.Body, "示例正文6") || strings.Contains(block.Body, "示例正文7") {
		t.Fatalf("examples were not capped at 5: %s", block.Body)
	}
}

func TestFromUsesCompositeSettingsAndEffectiveProfiles(t *testing.T) {
	settings := models.NewSettings()
	settings.GlobalPreset = "legacy-preset"
	settings.GlobalPresetItems = []models.GlobalPresetItem{
		{ID: "gp1", Title: "A", Content: "合规守则", Enabled: true},
		{ID: "gp2", Title: "B", Content: "停用项", Enabled: false},
		{ID: "gp3", Title: "C", Content: "文风总纲", Enabled: true},
	}
	settings.AIFlavorRules = "legacy-rule"
	settings.AIFlavorRuleItems = []models.AIFlavorRule{
		{ID: "r1", Text: "少用仿佛", Enabled: true, Kind: "rule"},
		{ID: "r2", Text: "停用规则", Enabled: false, Kind: "rule"},
	}
	settings.Skills = nil
	settings.SkillProfiles = []models.SkillProfile{
		{ID: "sp1", Name: "节奏", Prompt: "快慢交替", Enabled: true},
		{ID: "sp2", Name: "停用", Prompt: "不应出现", Enabled: false},
	}

	assembly := From(models.NewWorldBook(), "正文", "", settings, "p1", nil, FullBodyRange())
	if assembly.GlobalPreset != "合规守则\n\n文风总纲" {
		t.Fatalf("GlobalPreset = %q", assembly.GlobalPreset)
	}
	if assembly.AIFlavorRules != "少用仿佛" {
		t.Fatalf("AIFlavorRules = %q", assembly.AIFlavorRules)
	}
	if len(assembly.Skills) != 1 || assembly.Skills[0].ID != "sp1" {
		t.Fatalf("Skills = %+v", assembly.Skills)
	}

	blocks := WritingBlocks(assembly)
	foundFlavor := false
	for _, b := range blocks {
		if b.Key == "preference:style" {
			foundFlavor = true
			if b.Category != CategoryAIFlavorRules || b.Scope != ScopeGlobal || b.Title != "AI 味审查规则" {
				t.Fatalf("preference:style metadata = %+v", b)
			}
			if !strings.HasPrefix(b.Body, "AI 味审查规则（写作时严格遵守）：\n") {
				t.Fatalf("preference:style body prefix mismatch: %q", b.Body)
			}
		}
	}
	if !foundFlavor {
		t.Fatalf("missing preference:style block")
	}
}
