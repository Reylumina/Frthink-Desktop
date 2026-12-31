package revision

import (
	"slices"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

func TestSplitAssignsStableIDsAndSafetyMetadata(t *testing.T) {
	text := "他推开铁门。\n“别动！”她喊道。\n仓库里放着12箱货。这一切都在命运的齿轮里。"
	sents := Split(text)
	if len(sents) != 5 {
		t.Fatalf("expected 5 sentences, got %d: %#v", len(sents), sents)
	}
	for i, wantID := range []string{"S1", "S2", "S3", "S4", "S5"} {
		if sents[i].ID != wantID {
			t.Fatalf("sentence %d: got ID %q, want %q", i, sents[i].ID, wantID)
		}
	}
	if !sents[0].EndsWithNewline {
		t.Fatal("expected S1 to end with newline")
	}
	if !sents[1].HasDialogue || len(sents[1].DialogueFragments) != 1 || sents[1].DialogueFragments[0] != "“别动！”" {
		t.Fatalf("expected dialogue metadata on S2, got %#v", sents[1])
	}
	if !slices.Equal(sents[3].Numbers, []string{"12"}) {
		t.Fatalf("expected fact number [12] on S4, got %v", sents[3].Numbers)
	}
	if !slices.ContainsFunc(sents[4].Hints, func(h string) bool { return strings.Contains(h, "疑似总结/升华") }) {
		t.Fatalf("expected summary hint on S5, got %v", sents[4].Hints)
	}
}

func TestPackTokenBudgetAndOversizedReasons(t *testing.T) {
	text := "第一句很短。\n第二句也很短。\n第三句还是短句。"
	sents := Split(text)

	// Normal budget fits all sentences and attaches neighbors when split.
	normalBudget := NewBudget(16000, 4096, ModeStyle, Context{})
	plan := Pack(sents, normalBudget)
	if len(plan.Batches) == 0 || plan.OversizedCount != 0 {
		t.Fatalf("expected valid batch plan without oversized sentences, got %#v", plan)
	}

	// Prompt exceeds input budget.
	tinyIn := Budget{
		MaxInputTokens:        1024,
		MaxOutputTokens:       4096,
		FixedPromptTokens:     1200,
		OutputReserveTokens:   96,
		AvailableInputTokens:  -176,
		AvailableOutputTokens: 4000,
	}
	p1 := Pack(sents[:1], tinyIn)
	if p1.OversizedCount != 1 || p1.Oversized[0].OversizedReason != ReasonPromptExceedsInputBudget {
		t.Fatalf("got oversized %#v, want %q", p1.Oversized, ReasonPromptExceedsInputBudget)
	}

	// Single sentence exceeds available input budget.
	smallIn := Budget{
		MaxInputTokens:        1024,
		MaxOutputTokens:       4096,
		FixedPromptTokens:     1000,
		OutputReserveTokens:   96,
		AvailableInputTokens:  24,
		AvailableOutputTokens: 4000,
	}
	p2 := Pack(sents[:1], smallIn)
	if p2.OversizedCount != 1 || p2.Oversized[0].OversizedReason != ReasonSentenceExceedsInput {
		t.Fatalf("got oversized %#v, want %q", p2.Oversized, ReasonSentenceExceedsInput)
	}

	// Single sentence exceeds available output budget.
	smallOut := Budget{
		MaxInputTokens:        16000,
		MaxOutputTokens:       1024,
		FixedPromptTokens:     500,
		OutputReserveTokens:   96,
		AvailableInputTokens:  15500,
		AvailableOutputTokens: 10,
	}
	p3 := Pack(sents[:1], smallOut)
	if p3.OversizedCount != 1 || p3.Oversized[0].OversizedReason != ReasonSentenceExceedsOutput {
		t.Fatalf("got oversized %#v, want %q", p3.Oversized, ReasonSentenceExceedsOutput)
	}
}

func TestPromptStrictDedicatedMessagesAndPOV(t *testing.T) {
	sents := Split("他推开铁门。屋里一片漆黑。风吹灭了桌上的蜡烛。")
	batch := Batch{
		Index:         0,
		Total:         2,
		Sentences:     []Sentence{sents[1]},
		PrevNeighbors: []Sentence{sents[0]},
		NextNeighbors: []Sentence{sents[2]},
	}
	card := models.CharacterCard{Name: "林默"}
	pov := prompts.POVResolution{Kind: prompts.POVResolved, RequestedName: "林默", Character: &card}
	msgs, err := Prompt(batch, sents, ModeStructure, Context{
		EnabledRules: []string{"删除空泛总结"},
	}, &pov)
	if err != nil {
		t.Fatalf("Prompt err = %v", err)
	}
	if len(msgs) != 2 || msgs[0].Role != "system" || msgs[1].Role != "user" {
		t.Fatalf("unexpected message roles: %#v", msgs)
	}
	if msgs[0].Content != SystemPrompt {
		t.Fatalf("system prompt mismatch")
	}
	for _, want := range []string{"【批次】第 1/2 批", "【邻接只读", "[只读 S1]", "[只读 S3]", "[上文] 他推开铁门。", "林默", "删除空泛总结"} {
		if !strings.Contains(msgs[1].Content, want) {
			t.Fatalf("user prompt missing %q", want)
		}
	}
}

func TestParseAliasesAndHardValidation(t *testing.T) {
	sents := Split("他不由得握紧了刀柄。他看着她说：“你走吧。”门外停着3辆黑车。这一切都在命运的齿轮里。")

	// Fence stripping, think block stripping, aliases, uppercase ID normalization.
	raw := "<think>思考中</think>\n```json\n" + `{
		"ops": [
			{"sentenceId": "s1", "action": "rewrite", "text": "他握紧了刀柄。", "why": "去套话"},
			{"id": "s4", "op": "删除", "reason": "空泛升华"}
		]
	}` + "\n```"
	ops, issues, err := Parse(raw, sents, nil)
	if err != nil {
		t.Fatalf("Parse err = %v, issues=%#v", err, issues)
	}
	if len(ops) != 2 {
		t.Fatalf("expected 2 valid ops, got %#v", ops)
	}
	if ops[0].SentenceID != "S1" || ops[0].Action != ActionReplace || ops[0].Replacement != "他握紧了刀柄。" {
		t.Fatalf("unexpected op[0]: %#v", ops[0])
	}
	if ops[1].SentenceID != "S4" || ops[1].Action != ActionDelete {
		t.Fatalf("unexpected op[1]: %#v", ops[1])
	}

	revised, diff := Apply(sents, ops)
	if strings.Contains(revised, "不由得") || strings.Contains(revised, "命运的齿轮") {
		t.Fatalf("revised text still contains edited parts: %q", revised)
	}
	if len(diff) != 2 {
		t.Fatalf("expected 2 diff entries, got %d", len(diff))
	}
}

func TestValidateHardSafetyRules(t *testing.T) {
	sents := Split("这是一段用来测试有效文字损失保护以及超量删除守卫的非常长旁白句子。她说：“别回头。”仓库里有5个铁箱。")

	cases := []struct {
		name     string
		json     string
		allowed  map[string]struct{}
		wantCode string
	}{
		{
			name:     "unknown sentence",
			json:     `{"ops":[{"id":"S99","op":"delete"}]}`,
			wantCode: "unknown_sentence",
		},
		{
			name:     "out of range read-only",
			json:     `{"ops":[{"id":"S2","op":"delete"}]}`,
			allowed:  map[string]struct{}{"S1": {}},
			wantCode: "out_of_range",
		},
		{
			name:     "empty replacement",
			json:     `{"ops":[{"id":"S1","op":"replace","replacement":"   "}]}`,
			wantCode: "empty_replacement",
		},
		{
			name:     "noop replacement",
			json:     `{"ops":[{"id":"S1","op":"replace","replacement":"这是一段用来测试有效文字损失保护以及超量删除守卫的非常长旁白句子。"}]}`,
			wantCode: "noop_replacement",
		},
		{
			name:     "multiline replacement",
			json:     `{"ops":[{"id":"S1","op":"replace","replacement":"第一行\n第二行"}]}`,
			wantCode: "replacement_multiline",
		},
		{
			name:     "content loss",
			json:     `{"ops":[{"id":"S1","op":"replace","replacement":"好。"}]}`,
			wantCode: "content_loss",
		},
		{
			name:     "dialogue delete protected",
			json:     `{"ops":[{"id":"S2","op":"delete"}]}`,
			wantCode: "dialogue_protected",
		},
		{
			name:     "dialogue mutation",
			json:     `{"ops":[{"id":"S2","op":"replace","replacement":"她说：“快跑。”"}]}`,
			wantCode: "dialogue_changed",
		},
		{
			name:     "number delete protected",
			json:     `{"ops":[{"id":"S3","op":"delete"}]}`,
			wantCode: "number_protected",
		},
		{
			name:     "number mutation",
			json:     `{"ops":[{"id":"S3","op":"replace","replacement":"仓库里有6个铁箱。"}]}`,
			wantCode: "number_changed",
		},
		{
			name:     "excessive deletion over 60 percent",
			json:     `{"ops":[{"id":"S1","op":"delete"}]}`,
			wantCode: "excessive_deletion",
		},
		{
			name:     "replacement too long",
			json:     `{"ops":[{"id":"S1","op":"replace","replacement":"` + strings.Repeat("字", 80) + `。"}]}`,
			wantCode: "replacement_too_long",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ops, issues, _ := Parse(tc.json, sents, tc.allowed)
			if len(ops) != 0 {
				t.Fatalf("expected 0 ops, got %#v", ops)
			}
			if !slices.ContainsFunc(issues, func(i Issue) bool { return i.Code == tc.wantCode }) {
				t.Fatalf("expected issue code %q, got %#v", tc.wantCode, issues)
			}
		})
	}
}

func TestValidateDuplicatesAndConflicts(t *testing.T) {
	sents := Split("第一句测试文字。第二句测试文字。第三句测试文字。")

	// Same ID + same op keeps first and records duplicate_sentence.
	dupJSON := `{"ops":[
		{"id":"S1","op":"replace","replacement":"第一句改写。"},
		{"id":"S1","op":"replace","replacement":"第一句改写。"}
	]}`
	ops, issues, err := Parse(dupJSON, sents, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(ops) != 1 || ops[0].SentenceID != "S1" {
		t.Fatalf("expected 1 kept op, got %#v", ops)
	}
	if !slices.ContainsFunc(issues, func(i Issue) bool { return i.Code == "duplicate_sentence" }) {
		t.Fatalf("expected duplicate_sentence issue, got %#v", issues)
	}

	// Same ID + conflicting op drops all ops for that sentence.
	conflictJSON := `{"ops":[
		{"id":"S1","op":"replace","replacement":"第一句甲。"},
		{"id":"S1","op":"replace","replacement":"第一句乙。"}
	]}`
	ops2, issues2, _ := Parse(conflictJSON, sents, nil)
	if len(ops2) != 0 {
		t.Fatalf("expected 0 ops on conflict, got %#v", ops2)
	}
	if !slices.ContainsFunc(issues2, func(i Issue) bool { return i.Code == "duplicate_conflict" }) {
		t.Fatalf("expected duplicate_conflict issue, got %#v", issues2)
	}
	if notice := FormatNotice(issues2); !strings.Contains(notice, "1 句建议冲突，已保留原文") {
		t.Fatalf("unexpected notice: %q", notice)
	}
}

func TestValidateCombinationCrossBatchDeletionCap(t *testing.T) {
	sents := Split("第一句大约十个字内容。第二句大约十个字内容。第三句大约十个字内容。第四句大约十个字内容。")
	merged := []Op{
		{Action: ActionDelete, SentenceID: sents[0].ID},
		{Action: ActionDelete, SentenceID: sents[1].ID},
		{Action: ActionDelete, SentenceID: sents[2].ID}, // 75% > 60%
		{Action: ActionReplace, SentenceID: sents[3].ID, Replacement: "第四句精修后的内容。"},
	}
	kept, issues := ValidateCombination(sents, merged, nil)
	if len(kept) != 1 || kept[0].Action != ActionReplace || kept[0].SentenceID != sents[3].ID {
		t.Fatalf("expected only replace op kept after excessive_deletion, got %#v", kept)
	}
	if !slices.ContainsFunc(issues, func(i Issue) bool { return i.Code == "excessive_deletion" }) {
		t.Fatalf("expected excessive_deletion issue, got %#v", issues)
	}
}
