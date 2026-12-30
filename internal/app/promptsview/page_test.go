package promptsview

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
)

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Fatalf("untracked signal reads: %v", reads)
	}
	if effects := tt.StaticEffects(); len(effects) > 0 {
		t.Fatalf("static effects: %v", effects)
	}
}

func TestEmptyState(t *testing.T) {
	selected := ui.NewSignal(0)
	backs := 0
	tt := ui.NewTester(func() {
		Render(Props{
			Selected:     selected,
			ContentWidth: 1120,
			UIFont:       design.FontFamily,
			OnBack:       func() { backs++ },
		})
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"提示词回看", "0 次请求", "返回创作", "还没有请求记录", "发送对话后保存完整提示词。"} {
		if !tt.HasText(want) {
			t.Fatalf("empty state is missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("返回创作"); err != nil {
		t.Fatalf("click back: %v", err)
	}
	if backs != 1 {
		t.Fatalf("OnBack calls = %d, want 1", backs)
	}
	assertReactiveClean(t, tt)
}

func TestSelectingSnapshotUpdatesDetailReactively(t *testing.T) {
	firstAt := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	secondAt := time.Date(2026, 12, 23, 10, 30, 0, 0, time.UTC)
	snapshots := []models.RequestSnapshot{
		{
			ID: "snap-a", CreatedAt: models.Date{Time: firstAt}, ModelID: "model-a",
			SourceIDs:            []string{"worldbook/雾港"},
			Messages:             []models.LLMMessage{{Role: "system", Content: "系统提示"}, {Role: "user", Content: "第一条提示"}},
			EstimatedInputTokens: 100, InputBudgetTokens: 30000,
		},
		{
			ID: "snap-b", CreatedAt: models.Date{Time: secondAt}, ModelID: "model-b",
			OmittedHistoryMessages: 2,
			Messages:               []models.LLMMessage{{Role: "user", Content: "第二条提示"}},
			EstimatedInputTokens:   200, InputBudgetTokens: 30000,
		},
	}
	selected := ui.NewSignal(0)
	selects := 0
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		Render(Props{
			Snapshots: snapshots,
			Selected:  selected,
			OnSelect: func(index int) {
				selects++
				selected.Set(index)
			},
			ContentWidth: 1120,
			UIFont:       design.FontFamily,
		})
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("第一条提示") || tt.HasText("第二条提示") {
		t.Fatalf("initial detail texts = %q", tt.Texts())
	}
	if !tt.HasText("来源：世界书 · 雾港") {
		t.Fatalf("source label missing: %q", tt.Texts())
	}

	firstLabel := firstAt.Format("01-02 15:04") + " " + "model-a"
	secondLabel := secondAt.Format("01-02 15:04") + " " + "model-b"
	from := len(tt.Remakes())
	if err := tt.Click(secondLabel); err != nil {
		t.Fatalf("click second snapshot: %v", err)
	}
	tt.Frame()

	if selects != 1 || selected.Peek() != 1 {
		t.Fatalf("selection = %d (%d calls), want 1", selected.Peek(), selects)
	}
	if !tt.HasText("第二条提示") || tt.HasText("第一条提示") {
		t.Fatalf("detail did not follow selection: %q", tt.Texts())
	}
	if !tt.HasText("为了放进上下文，省略了 2 条历史消息") {
		t.Fatalf("omitted-history note missing: %q", tt.Texts())
	}
	if old, ok := tt.AccessByRole(ui.RoleButton, firstLabel); !ok || old.Selected {
		t.Fatalf("previous snapshot row stayed selected: %+v, %v", old, ok)
	}
	if cur, ok := tt.AccessByRole(ui.RoleButton, secondLabel); !ok || !cur.Selected {
		t.Fatalf("selected snapshot row did not highlight: %+v, %v", cur, ok)
	}
	if builds != 1 {
		t.Fatalf("selecting a snapshot rebuilt the view %d times", builds)
	}
	if len(tt.Remakes()) <= from {
		t.Fatal("switching snapshots did not remake the reactive detail")
	}
	assertReactiveClean(t, tt)
}

func TestPipelinePanelAndPOVBadge(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	expanded := ui.NewSignal(false)
	var resetCalls int
	tt := ui.NewTester(func() {
		Render(Props{
			Snapshots: []models.RequestSnapshot{
				{
					ID:                   "snap-pov",
					CreatedAt:            models.Date{Time: now},
					ModelID:              "model-pov",
					SourceIDs:            []string{"preset:global", "task:writing-pov"},
					Messages:             []models.LLMMessage{{Role: "system", Content: "系统"}},
					EstimatedInputTokens: 120,
					InputBudgetTokens:    10000,
				},
			},
			Selected:          ui.NewSignal(0),
			PipelineExpanded:  expanded,
			OnResetCategories: func() { resetCalls++ },
			ContentWidth:      1120,
			UIFont:            design.FontFamily,
		})
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("叙事视角锁定 · 本轮") {
		t.Fatalf("expected POV badge, texts = %q", tt.Texts())
	}
	if !tt.HasText("编译管线与分类（405）") || !tt.HasText("已收起") {
		t.Fatalf("expected collapsed pipeline header, texts = %q", tt.Texts())
	}
	if err := tt.Click("编译管线与分类（405）"); err != nil {
		t.Fatalf("expand pipeline: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已展开") || !tt.HasText("AI 味审查规则") || !tt.HasText("全局预设") {
		t.Fatalf("expected expanded 9-category controls, texts = %q", tt.Texts())
	}
	if err := tt.Click("恢复默认"); err != nil {
		t.Fatalf("click reset: %v", err)
	}
	if resetCalls != 1 {
		t.Fatalf("OnResetCategories calls = %d, want 1", resetCalls)
	}
	assertReactiveClean(t, tt)
}
