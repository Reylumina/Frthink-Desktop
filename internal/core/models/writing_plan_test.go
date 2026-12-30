package models

import (
	"testing"
	"time"
)

func TestNormalizeWritingPlanStagesBoundsAndSum(t *testing.T) {
	// Empty pads to 2 stages summing to 100.
	empty := NormalizeWritingPlanStages(nil)
	if len(empty) != WritingPlanMinStages {
		t.Fatalf("empty len = %d, want %d", len(empty), WritingPlanMinStages)
	}
	if sum := sumShares(empty); sum != 100 {
		t.Fatalf("empty sum = %d, want 100", sum)
	}

	// Single stage pads to 2.
	one := NormalizeWritingPlanStages([]WritingPlanStage{{Title: "开篇", Outline: "引入", WordSharePercent: 95}})
	if len(one) != 2 {
		t.Fatalf("one len = %d, want 2", len(one))
	}
	if one[0].WordSharePercent > WritingPlanMaxShare || one[1].WordSharePercent < WritingPlanMinShare {
		t.Fatalf("clamping failed: %+v", one)
	}
	if sum := sumShares(one); sum != 100 {
		t.Fatalf("one sum = %d, want 100", sum)
	}

	// Over 20 stages truncated to 20.
	many := make([]WritingPlanStage, 25)
	for i := range many {
		many[i] = WritingPlanStage{Title: "S", Outline: "O", WordSharePercent: 10}
	}
	norm := NormalizeWritingPlanStages(many)
	if len(norm) != WritingPlanMaxStages {
		t.Fatalf("many len = %d, want %d", len(norm), WritingPlanMaxStages)
	}
	if sum := sumShares(norm); sum != 100 {
		t.Fatalf("many sum = %d, want 100", sum)
	}
	for i, s := range norm {
		if s.WordSharePercent < WritingPlanMinShare || s.WordSharePercent > WritingPlanMaxShare {
			t.Fatalf("stage %d share out of bounds: %d", i, s.WordSharePercent)
		}
	}
}

func TestWritingPlanAdvanceAndStatusSync(t *testing.T) {
	plan := WritingPlan{
		ID:               "p1",
		Title:            "第一章计划",
		TotalTargetWords: 6000,
		Stages: []WritingPlanStage{
			{ID: "s1", Title: "起", Outline: "起笔", WordSharePercent: 25},
			{ID: "s2", Title: "承", Outline: "展开", WordSharePercent: 25},
			{ID: "s3", Title: "转", Outline: "冲突", WordSharePercent: 25},
			{ID: "s4", Title: "合", Outline: "收束", WordSharePercent: 25},
		},
		Enabled: true,
	}
	plan.SetActiveStage(0)
	if cur := plan.CurrentStage(); cur == nil || cur.ID != "s1" || cur.Status != WritingPlanStageActive {
		t.Fatalf("expected s1 active, got %+v", cur)
	}
	if !plan.AdvanceStage() || plan.ActiveStageIndex != 1 {
		t.Fatalf("expected advance to 1, got %d", plan.ActiveStageIndex)
	}
	if plan.Stages[0].Status != WritingPlanStageDone || plan.Stages[1].Status != WritingPlanStageActive || plan.Stages[2].Status != WritingPlanStagePending {
		t.Fatalf("unexpected statuses after advance: %+v", plan.Stages)
	}
	plan.SetActiveStage(4)
	if !plan.IsCompleted() || plan.CurrentStage() != nil {
		t.Fatalf("expected completed plan at index 4")
	}
	if plan.AdvanceStage() {
		t.Fatalf("expected AdvanceStage false when completed")
	}
}

func TestActiveWritingPlanAndSingleEnabled(t *testing.T) {
	legacy := &WritingPlan{ID: "legacy", Title: "旧计划", Enabled: true}
	p := ProjectPayload{WritingPlan: legacy}
	if active := p.ActiveWritingPlan(); active == nil || active.ID != "legacy" {
		t.Fatalf("expected legacy active plan, got %+v", active)
	}
	p.WritingPlans = []WritingPlan{
		{ID: "a", Enabled: true},
		{ID: "b", Enabled: true},
		{ID: "c", Enabled: false},
	}
	if active := p.ActiveWritingPlan(); active == nil || active.ID != "b" {
		t.Fatalf("expected last enabled plan b, got %+v", active)
	}
	enforced := EnforceSingleEnabledWritingPlan(p.WritingPlans, nil)
	if enforced[0].Enabled || !enforced[1].Enabled || enforced[2].Enabled {
		t.Fatalf("expected only b enabled, got %+v", enforced)
	}
}

func TestLatestCompletedOtherPlan(t *testing.T) {
	now := time.Now()
	plans := []WritingPlan{
		{ID: "old", Title: "旧", Stages: []WritingPlanStage{{Title: "a"}, {Title: "b"}}, ActiveStageIndex: 2, UpdatedAt: Date{Time: now.Add(-2 * time.Hour)}},
		{ID: "new", Title: "新", Stages: []WritingPlanStage{{Title: "a"}, {Title: "b"}}, ActiveStageIndex: 2, UpdatedAt: Date{Time: now}},
		{ID: "open", Title: "未完", Stages: []WritingPlanStage{{Title: "a"}, {Title: "b"}}, ActiveStageIndex: 1, UpdatedAt: Date{Time: now.Add(time.Hour)}},
	}
	if got := LatestCompletedOtherPlan(plans, "new"); got == nil || got.ID != "old" {
		t.Fatalf("exclude new -> got %+v, want old", got)
	}
	if got := LatestCompletedOtherPlan(plans, ""); got == nil || got.ID != "new" {
		t.Fatalf("no exclude -> got %+v, want new", got)
	}
}

func TestCloneProjectPayloadWritingPlansAndDraft(t *testing.T) {
	src := NewProjectPayload()
	src.WritingPlan = &WritingPlan{ID: "p1", Stages: []WritingPlanStage{{ID: "s1", Title: "起"}}}
	src.WritingPlans = []WritingPlan{{ID: "p1", Stages: []WritingPlanStage{{ID: "s1", Title: "起"}}}}
	msg := NewChatMessage(RoleAssistant, "ok")
	msg.WritingPlanDraft = &WritingPlan{ID: "d1", Stages: []WritingPlanStage{{ID: "ds1", Title: "草稿"}}}
	src.Messages = []ChatMessage{msg}

	cloned := CloneProjectPayload(src)
	cloned.WritingPlan.Stages[0].Title = "mutated"
	cloned.WritingPlans[0].Stages[0].Title = "mutated"
	cloned.Messages[0].WritingPlanDraft.Stages[0].Title = "mutated"

	if src.WritingPlan.Stages[0].Title != "起" || src.WritingPlans[0].Stages[0].Title != "起" || src.Messages[0].WritingPlanDraft.Stages[0].Title != "草稿" {
		t.Fatal("mutation leaked through CloneProjectPayload")
	}
}

func sumShares(stages []WritingPlanStage) int {
	total := 0
	for _, s := range stages {
		total += s.WordSharePercent
	}
	return total
}
