package prompts_test

import (
	"testing"

	"frthink/internal/core/prompts"
)

func TestClassifySourceBaseline(t *testing.T) {
	tests := []struct {
		source   string
		category prompts.PromptCategory
		scope    prompts.PromptScope
	}{
		{source: "task:writing-pov", category: prompts.CategoryAgentPrompt, scope: prompts.ScopeCurrentTurn},
		{source: "preset:global", category: prompts.CategoryPreset, scope: prompts.ScopeGlobal},
		{source: "rules:ai-flavor", category: prompts.CategoryAIFlavorRules, scope: prompts.ScopeGlobal},
		{source: "body:authoritative", category: prompts.CategoryAuthoritativeBody, scope: prompts.ScopeProject},
		{source: "summary:conversation:abc", category: prompts.CategoryChatHistory, scope: prompts.ScopeProject},
		{source: "assistant:project:1", category: prompts.CategoryAgentPrompt, scope: prompts.ScopeProject},
		{source: "skill:style:1", category: prompts.CategorySkill, scope: prompts.ScopeProject},
		{source: "skill:1", category: prompts.CategorySkill, scope: prompts.ScopeGlobal},
		{source: "corpus:lib:e1", category: prompts.CategoryWorldbook, scope: prompts.ScopeGlobal},
		{source: "worldbook:w1", category: prompts.CategoryWorldbook, scope: prompts.ScopeProject},
		{source: "character/c1", category: prompts.CategoryCharacter, scope: prompts.ScopeProject},
		{source: "narrative/n1", category: prompts.CategoryWorldbook, scope: prompts.ScopeProject},
		{source: "task:character-extraction:hash:1", category: prompts.CategoryAgentPrompt, scope: prompts.ScopeCurrentTurn},
		{source: "unknown", category: "", scope: prompts.ScopeUnknown},
	}
	for _, testCase := range tests {
		category, scope := prompts.ClassifySource(testCase.source)
		if category != testCase.category || scope != testCase.scope {
			t.Fatalf("ClassifySource(%q) = (%q, %q), want (%q, %q)",
				testCase.source, category, scope, testCase.category, testCase.scope)
		}
	}
}

func TestStyleSkillBlockDetailsBaseline(t *testing.T) {
	block := prompts.StyleSkillBlock(prompts.StyleSkillInput{
		ID:            "s1",
		Name:          "简练",
		Prompt:        " 短句 ",
		AvoidPatterns: []string{" 但是 ", ""},
		Examples: []prompts.StyleExample{
			{Plain: " 平 ", Text: " 文 ", Features: []string{" 短 ", ""}},
			{Title: "题", Text: "文2", Note: " 注 "},
		},
	})
	wantBody := "【目标文风】\n短句\n避免：但是\n以下范例仅供表达参考，严禁带入人名、物品或情节。\n" +
		"普通表达：平\n应用文风后：文（短）\n普通表达：题\n应用文风后：文2（注）\n" +
		"保护事实、人物关系、事件顺序、叙述视角与对白意图。刻意重复、短句、省略若属目标文风，不得仅因通用去AI味规则删除。"
	if block.Key != "skill:style:s1" || block.Title != "文风：简练" || block.Body != wantBody {
		t.Fatalf("StyleSkillBlock() = %+v, want body %q", block, wantBody)
	}
}
