package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/narrative"
)

// The audit window is the last three thousand characters, which is what the iOS workflow
// reads, and a shorter manuscript is read whole.
func TestTheAuditWindowIsTheTail(t *testing.T) {
	short := "他走进码头。"
	if got := manuscriptTail(short, narrative.ConsistencyTailCodePoints); got != short {
		t.Fatalf("a short manuscript was cut: %q", got)
	}
	long := strings.Repeat("雨", 4000) + "结尾"
	got := manuscriptTail(long, narrative.ConsistencyTailCodePoints)
	if runes := []rune(got); len(runes) != narrative.ConsistencyTailCodePoints {
		t.Fatalf("window is %d code points", len(runes))
	}
	if !strings.HasSuffix(got, "结尾") {
		t.Fatalf("the window did not keep the end: %q", got[len(got)-8:])
	}
}

// The page shows the audit's issues with their evidence, so a contradiction is readable
// without opening another window.
func TestTheNarrativePageShowsAuditIssues(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("一致性审校")
	a.consistencyStatus = "一致性审校完成：发现 1 处潜在矛盾。"
	a.consistencyIssues = []narrative.ConsistencyIssue{{
		Category:           "人物认知与记忆",
		Severity:           "高",
		FactQuote:          "某人不知账册被换",
		ContradictionQuote: "「账册早就换过了。」",
		Reason:             "他还不知道这件事",
	}}
	a.router.Push("/narrative/" + a.session.Project.ID)
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	for _, want := range []string{"一致性审校", "高", "人物认知与记忆", "正文：「账册早就换过了。」", "依据：某人不知账册被换", "他还不知道这件事", "发现 1 处潜在矛盾"} {
		if !tt.HasText(want) {
			t.Fatalf("the audit is missing %q: %v", want, tt.Texts())
		}
	}
}

// Stopping an audit drops its result, so a late answer cannot replace a newer run.
func TestAStoppedAuditIsDropped(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("一致性审校")
	a.consistencyBusy = true
	a.consistencyRun = 2
	stale := a.consistencyRun - 1
	a.finishConsistency(stale, []narrative.ConsistencyIssue{{Severity: "高", Reason: "旧结果"}}, "旧结果")
	if len(a.consistencyIssues) != 0 {
		t.Fatalf("a superseded run installed its issues: %+v", a.consistencyIssues)
	}
	a.finishConsistency(a.consistencyRun, nil, "一致性审校通过：未发现明显前后矛盾。")
	if a.consistencyBusy {
		t.Fatal("the audit stayed busy after its result")
	}
	if !strings.Contains(a.consistencyStatus, "通过") {
		t.Fatalf("status = %q", a.consistencyStatus)
	}
}
