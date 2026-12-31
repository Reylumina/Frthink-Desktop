package writerview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestWritingPlanStripAndDialogRender(t *testing.T) {
	advanced := false
	opened := false
	toggled := false
	switched := ""

	plan := &models.WritingPlan{
		ID:               "p1",
		Title:            "雨夜追踪计划",
		Goal:             "完成追逐",
		TotalTargetWords: 6000,
		ActiveStageIndex: 0,
		Enabled:          true,
		Stages: []models.WritingPlanStage{
			{ID: "s1", Title: "起笔", Outline: "开场追逐", WordSharePercent: 40, Status: models.WritingPlanStageActive},
			{ID: "s2", Title: "收束", Outline: "停在门口", WordSharePercent: 60, Status: models.WritingPlanStagePending},
		},
	}

	tt := ui.NewTester(func() {
		RenderWritingPlanStrip(WritingPlanStripProps{
			Plan:            plan,
			BodyChars:       1234,
			OnAdvance:       func() { advanced = true },
			OnToggleEnabled: func() { toggled = true },
			OnOpenDialog:    func() { opened = true },
		})
	}, 900, 120)
	tt.Frame()

	for _, want := range []string{"雨夜追踪计划", "第 1/2 阶段 · 起笔", "续写位置 · 正文第 1234 字后", "推进下一段", "停用", "编辑细纲"} {
		if !tt.HasText(want) {
			t.Fatalf("strip missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("推进下一段"); err != nil {
		t.Fatalf("click advance: %v", err)
	}
	if !advanced {
		t.Fatal("expected OnAdvance fired")
	}
	if err := tt.Click("停用"); err != nil {
		t.Fatalf("click toggle: %v", err)
	}
	if !toggled {
		t.Fatal("expected OnToggleEnabled fired")
	}
	if err := tt.Click("编辑细纲"); err != nil {
		t.Fatalf("click edit: %v", err)
	}
	if !opened {
		t.Fatal("expected OnOpenDialog fired")
	}
	tt.Close()

	// Completed plan offers quick switch to next uncompleted plan.
	done := *models.ClonePlan(plan)
	done.SetActiveStage(len(done.Stages))
	next := models.WritingPlan{
		ID:     "p2",
		Title:  "第二章计划",
		Stages: []models.WritingPlanStage{{ID: "n1", Title: "起"}, {ID: "n2", Title: "合"}},
	}
	tt2 := ui.NewTester(func() {
		RenderWritingPlanStrip(WritingPlanStripProps{
			Plan:         &done,
			SavedPlans:   []models.WritingPlan{done, next},
			BodyChars:    2000,
			OnSelectPlan: func(id string) { switched = id },
		})
	}, 900, 120)
	t.Cleanup(tt2.Close)
	tt2.Frame()

	if !tt2.HasText("写作计划 · 已完成") {
		t.Fatalf("missing completed label; texts=%q", tt2.Texts())
	}
	if err := tt2.Click("衔接下一计划 · 第二章计划"); err != nil {
		t.Fatalf("click next plan: %v", err)
	}
	if switched != "p2" {
		t.Fatalf("switched = %q, want p2", switched)
	}

	// Dialog renders stage list and triggers callbacks.
	goalSig := ui.NewSignal("完成追逐")
	wordsSig := ui.NewSignal("6000")
	revSig := ui.NewSignal("")
	genCalled := false
	tt3 := ui.NewTester(func() {
		RenderWritingPlanDialog(ui.Column(), WritingPlanDialogProps{
			Active:          plan,
			SavedPlans:      []models.WritingPlan{*plan},
			GoalSig:         goalSig,
			TargetWordsSig:  wordsSig,
			RevisionNoteSig: revSig,
			OnGenerate: func(goal string, words int) {
				genCalled = goal == "完成追逐" && words == 12000
			},
		})
	}, 720, 720)
	t.Cleanup(tt3.Close)
	tt3.Frame()
	if err := tt3.Click("1.2万"); err != nil {
		t.Fatalf("click preset: %v", err)
	}
	if err := tt3.Click("生成写作计划"); err != nil {
		t.Fatalf("click generate: %v", err)
	}
	if !genCalled {
		t.Fatal("expected OnGenerate with preset 12000")
	}

	// Stage editing actions (add/delete when > 2 stages).
	var addedPlan, deletedPlan string
	deletedIdx := -1
	threeStage := *models.ClonePlan(plan)
	threeStage.Stages = append(threeStage.Stages, models.WritingPlanStage{
		ID: "s3", Title: "尾声", WordSharePercent: 20, Status: models.WritingPlanStagePending,
	})
	tt4 := ui.NewTester(func() {
		RenderWritingPlanDialog(ui.Column(), WritingPlanDialogProps{
			Active:             &threeStage,
			SavedPlans:         []models.WritingPlan{threeStage},
			OnAddStage:         func(id string) { addedPlan = id },
			OnDeleteStage:      func(id string, idx int) { deletedPlan, deletedIdx = id, idx },
			OnUpdateStageTitle: func(string, int, string) {},
			OnUpdateStageShare: func(string, int, int) {},
		})
	}, 720, 720)
	t.Cleanup(tt4.Close)
	tt4.Frame()
	if err := tt4.Click("添加阶段"); err != nil {
		t.Fatalf("click add stage: %v", err)
	}
	if addedPlan != "p1" {
		t.Fatalf("addedPlan = %q, want p1", addedPlan)
	}
	if err := tt4.Click("删除"); err != nil {
		t.Fatalf("click delete stage: %v", err)
	}
	if deletedPlan != "p1" || deletedIdx != 0 {
		t.Fatalf("deleted = (%q, %d), want (p1, 0)", deletedPlan, deletedIdx)
	}
}
