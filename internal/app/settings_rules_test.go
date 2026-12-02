package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWritingSettingsShowsSummaryAndRules(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.router.Replace("/materials")
	settlePage(tt)
	for _, label := range []string{
		"采纳正文后自动更新世界与伏笔",
		"换场时自动收起前场上下文",
		"对话总结",
		"自动总结",
		"高级任务模板",
		"长期规则摘要",
	} {
		if !tt.HasText(label) {
			t.Fatalf("writing settings is missing %q: %q", label, tt.Texts())
		}
	}
	if tt.HasText("触发阈值") {
		t.Fatalf("the threshold showed while the summary is off: %q", tt.Texts())
	}
	a.settings.AutoConversationSummary = true
	tt.Frame()
	if !tt.HasText("触发阈值") || !tt.HasText("95%") {
		t.Fatalf("summary card texts = %q", tt.Texts())
	}
}

func TestRulesPageEditsAndRestores(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	projectID := a.session.Project.ID
	a.router.Push("/materials/rules")
	settlePage(tt)
	if !tt.HasText("当前摘要") || !tt.HasText("编辑摘要") || !tt.HasText("恢复上一版") {
		t.Fatalf("rules page texts = %q", tt.Texts())
	}
	if !a.saveRulesText(projectID, "第一条规则：少用副词。") {
		t.Fatal("the first summary was not saved")
	}
	tt.Frame()
	if a.session.Payload.World.LongTermRules != "第一条规则：少用副词。" {
		t.Fatalf("rules = %q", a.session.Payload.World.LongTermRules)
	}
	if !tt.HasText("第一条规则：少用副词。") {
		t.Fatalf("the rules page did not show the saved text: %q", tt.Texts())
	}
	if !a.saveRulesText(projectID, "第二条规则：环境描写不超过两句。") {
		t.Fatal("the second summary was not saved")
	}
	if len(a.session.Payload.World.SummaryPreviousRevisions) != 1 {
		t.Fatalf("revisions = %+v", a.session.Payload.World.SummaryPreviousRevisions)
	}
	a.restoreRulesRevision(projectID)
	if a.session.Payload.World.LongTermRules != "第一条规则：少用副词。" {
		t.Fatalf("restored rules = %q", a.session.Payload.World.LongTermRules)
	}
}

func TestRulesSummarySavesForAClosedBook(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("开着的书")
	other, err := a.store.CreateProject("合上的书")
	if err != nil {
		t.Fatal(err)
	}
	a.RefreshProjects()
	if !a.saveRulesText(other.ID, "只写短句，不用长段。") {
		t.Fatal("a closed book rejected the summary")
	}
	payload, err := a.store.LoadPayload(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if payload.World.LongTermRules != "只写短句，不用长段。" {
		t.Fatalf("stored rules = %q", payload.World.LongTermRules)
	}
	tt := ui.NewTester(a.View, 1280, 820)
	a.rulesProjectID = other.ID
	a.router.Push("/materials/rules")
	settlePage(tt)
	if !tt.HasText("只写短句，不用长段。") {
		t.Fatalf("rules page texts = %q", tt.Texts())
	}
}
