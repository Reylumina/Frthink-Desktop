package revision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/prompts"
)

func baselinePromptFixture() (Batch, []Sentence, Context) {
	batch := Batch{
		Index: 1, Total: 5,
		Sentences: []Sentence{
			{Index: 2, ID: "S3", Text: "他握紧刀柄。\r\n", Hints: []string{"删掉套话", "保留动作"}},
			{Index: 4, ID: "S5", Text: "待改句子。"},
			{Index: 99, ID: "S6", Text: "没有上文。"},
		},
		PrevNeighbors: []Sentence{{ID: "S2", Text: strings.Repeat("前", 170)}},
		NextNeighbors: []Sentence{{ID: "S7", Text: "下一句"}},
	}
	all := []Sentence{
		{Index: 0, ID: "S1", Text: "第一句"},
		{Index: 1, ID: "S2", Text: "  "},
		{Index: 2, ID: "S3", Text: "他握紧刀柄。"},
		{Index: 3, ID: "S4", Text: "  上一句  "},
	}
	ctx := Context{
		EnabledRules:     []string{"规则一", " 规则一 ", "", "规则二"},
		ImitationExcerpt: "  仿写节选  ",
		CharacterVoices:  []CharacterVoice{{Name: "甲", Voice: "简短"}, {Name: " ", Voice: ""}},
		PrecedingContext: "  前文  ",
		POVNote:          "  第一人称  ",
		Instruction:      "  附加  ",
	}
	return batch, all, ctx
}

func TestBaselinePromptGoldenOutput(t *testing.T) {
	batch, all, ctx := baselinePromptFixture()
	msgs, err := Prompt(batch, all, ModeStructure, ctx, nil)
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Role != "system" || msgs[1].Role != "user" {
		t.Fatalf("messages = %+v", msgs)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "prompt_full.golden.txt"))
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	got := "SYSTEM:\n" + msgs[0].Content + "\nUSER:\n" + msgs[1].Content
	if got != string(data) {
		t.Fatalf("prompt mismatch:\n got: %q\nwant: %q", got, string(data))
	}
}

func TestBaselinePromptBranches(t *testing.T) {
	msgs, err := Prompt(Batch{}, nil, "", Context{}, nil)
	if err != nil {
		t.Fatalf("Prompt defaults: %v", err)
	}
	user := msgs[1].Content
	for _, want := range []string{
		"【模式】优化文体",
		"【启用的审查规则】\n- 保持原意、动作与对白，删除空泛总结和 AI 套话，不强删关键词。\n",
		"【待修改句子｜只允许对这些 ID 输出 ops】\n（本批没有可修改句子）\n",
	} {
		if !strings.Contains(user, want) {
			t.Errorf("default prompt missing %q", want)
		}
	}
	for _, unwanted := range []string{"【批次】", "【只读参考", "【邻接只读", "【附加要求】", "【上文】", "[提示]"} {
		if strings.Contains(user, unwanted) {
			t.Errorf("default prompt unexpectedly contains %q", unwanted)
		}
	}
	pov := prompts.POVResolution{Kind: prompts.POVResolved, RequestedName: "林"}
	msgs, err = Prompt(Batch{}, nil, ModeStyle, Context{}, &pov)
	if err != nil {
		t.Fatalf("Prompt pov: %v", err)
	}
	if !strings.Contains(msgs[1].Content, "视角边界（只读）：【叙事视角与信息边界】\n当前叙事视角人物：林。") {
		t.Errorf("pov note not injected: %q", msgs[1].Content)
	}
	neighborBatch := Batch{
		PrevNeighbors: []Sentence{{ID: "S0", Text: "上一段"}},
		NextNeighbors: []Sentence{{ID: "S1", Text: "下一段"}},
	}
	msgs, err = Prompt(neighborBatch, nil, ModeStyle, Context{}, nil)
	if err != nil {
		t.Fatalf("Prompt neighbors: %v", err)
	}
	for _, want := range []string{
		"【邻接只读｜仅供参考，不得输出修改】\n[只读 S0] 上一段\n[只读 S1] 下一段\n",
	} {
		if !strings.Contains(msgs[1].Content, want) {
			t.Errorf("neighbor prompt missing %q", want)
		}
	}
}

func TestBaselineNormalizeRules(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"nil", nil, []string{}},
		{"blank", []string{"", "   "}, []string{}},
		{"dedupe and trim", []string{"规则一", " 规则一 ", "", "规则二"}, []string{"规则一", "规则二"}},
		{"truncate rune length", []string{strings.Repeat("字", 300)}, []string{strings.Repeat("字", maxRuleRunes)}},
	}
	for _, tc := range cases {
		got := normalizeRules(tc.in)
		if len(got) != len(tc.want) {
			t.Errorf("%s: got %d rules, want %d", tc.name, len(got), len(tc.want))
			continue
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Errorf("%s: rule %d = %q, want %q", tc.name, i, got[i], tc.want[i])
			}
		}
	}
	many := make([]string, 30)
	for i := range many {
		many[i] = "rule-" + string(rune('A'+i))
	}
	if got := normalizeRules(many); len(got) != maxRuleCount {
		t.Errorf("rule count limit = %d, want %d", len(got), maxRuleCount)
	}
	long := make([]string, 10)
	for i := range long {
		long[i] = strings.Repeat(string(rune('一'+i)), maxRuleRunes)
	}
	if got := normalizeRules(long); len(got) != 8 {
		t.Errorf("rule total limit = %d, want 8", len(got))
	}
}
