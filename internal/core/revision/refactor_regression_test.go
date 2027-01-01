package revision

import (
	"reflect"
	"testing"
)

func TestSplitQuotesAndHintsRegression(t *testing.T) {
	sentences := Split("第一句。第二句！\n『对白』结束。尾巴")
	wantTexts := []string{"第一句。", "第二句！\n", "『对白』结束。", "尾巴"}
	if len(sentences) != len(wantTexts) {
		t.Fatalf("split count = %d, want %d", len(sentences), len(wantTexts))
	}
	for i, want := range wantTexts {
		if sentences[i].Text != want || sentences[i].ID != "S"+string(rune('1'+i)) {
			t.Fatalf("sentence %d = %+v, want text %q", i, sentences[i], want)
		}
	}
	if !sentences[1].EndsWithNewline {
		t.Fatalf("sentence 1 should end with newline: %+v", sentences[1])
	}
	if !sentences[2].HasDialogue || !reflect.DeepEqual(sentences[2].DialogueFragments, []string{"『对白』"}) {
		t.Fatalf("dialogue metadata = %+v", sentences[2])
	}
	if Split("   ") != nil {
		t.Fatalf("whitespace-only text should produce no sentences")
	}

	spans, markers := scanQuotes("don't \"引号\" '单引号' “双引”")
	wantQuotes := []string{`"引号"`, "'单引号'", "“双引”"}
	if len(spans) != len(wantQuotes) {
		t.Fatalf("quote count = %d, want %d", len(spans), len(wantQuotes))
	}
	for i, want := range wantQuotes {
		if spans[i].Text != want {
			t.Fatalf("quote %d = %q, want %q", i, spans[i].Text, want)
		}
	}
	if markers != "'" {
		t.Fatalf("quote markers = %q, want apostrophe", markers)
	}
}

func TestPackRegression(t *testing.T) {
	sentences := Split("第一句。第二句。")
	plan := Pack(sentences, Budget{AvailableInputTokens: 10000, AvailableOutputTokens: 10000})
	if len(plan.Batches) != 1 {
		t.Fatalf("roomy batch count = %d", len(plan.Batches))
	}
	if len(plan.Batches[0].Sentences) != 2 || plan.OversizedCount != 0 {
		t.Fatalf("roomy pack plan = %+v", plan)
	}
	tight := Pack(sentences, Budget{})
	if len(tight.Batches) != 0 || tight.OversizedCount != 2 {
		t.Fatalf("tight pack plan = %+v", tight)
	}
	for _, batch := range tight.Oversized {
		if !batch.Oversized || batch.OversizedReason != ReasonPromptExceedsInputBudget {
			t.Fatalf("oversized batch = %+v", batch)
		}
	}
}

func TestValidateCombinationGuardRegression(t *testing.T) {
	all := Split("第一句。第二句。第三句。")
	kept, issues := ValidateCombination(all, []Op{
		{Action: ActionDelete, SentenceID: "S1"},
		{Action: ActionDelete, SentenceID: "S2"},
	}, nil)
	if len(kept) != 0 {
		t.Fatalf("kept ops = %v, want none", kept)
	}
	if len(issues) != 2 {
		t.Fatalf("issues = %+v, want two", issues)
	}
	if issues[0].Code != "excessive_deletion" || issues[0].SentenceID != "S1" {
		t.Fatalf("combination result = %v, %+v", kept, issues)
	}
	if issues[1].Code != "excessive_deletion" || issues[1].SentenceID != "S2" {
		t.Fatalf("combination second issue = %+v", issues[1])
	}
	blankKept, blankIssues := ValidateCombination(Split("第一句。"), []Op{
		{Action: ActionDelete, SentenceID: "S1"},
	}, nil)
	if len(blankKept) != 0 || len(blankIssues) != 1 {
		t.Fatalf("blank result = %v, %+v", blankKept, blankIssues)
	}
	if blankIssues[0].Code != "blank_version" || blankIssues[0].SentenceID != "S1" {
		t.Fatalf("blank issue = %+v", blankIssues[0])
	}
}
