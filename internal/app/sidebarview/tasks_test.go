package sidebarview

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/taskrun"
)

func TestTaskSummaryLabel(t *testing.T) {
	if got := TaskSummaryLabel(taskrun.Summary{}); got != "" {
		t.Fatalf("expected empty label when no tasks, got %q", got)
	}
	if got := TaskSummaryLabel(taskrun.Summary{
		Entries: []taskrun.Entry{{Kind: taskrun.KindRewrite, Label: "改写", Status: taskrun.StatusRunning}},
		Active:  1,
	}); got != "后台任务 1" {
		t.Fatalf("expected running badge, got %q", got)
	}
	if got := TaskSummaryLabel(taskrun.Summary{
		Entries:  []taskrun.Entry{{Kind: taskrun.KindRewrite, Label: "改写", Status: taskrun.StatusFailed}},
		Failed:   1,
		Finished: 1,
	}); got != "任务异常 1" {
		t.Fatalf("expected failed badge, got %q", got)
	}
	if got := TaskSummaryLabel(taskrun.Summary{
		Entries:  []taskrun.Entry{{Kind: taskrun.KindRewrite, Label: "改写", Status: taskrun.StatusCompleted}},
		Finished: 1,
	}); got != "后台任务" {
		t.Fatalf("expected idle/completed badge, got %q", got)
	}
}

func TestRenderTasksPopoverAndReactiveUpdates(t *testing.T) {
	rev := ui.NewSignal[uint64](0)
	open := ui.NewSignal(false)
	summary := taskrun.Summary{
		Entries: []taskrun.Entry{
			{
				Kind:    taskrun.KindTranslation,
				Label:   "全文翻译",
				Status:  taskrun.StatusRunning,
				Done:    3,
				Total:   10,
				Message: "正在翻译",
			},
			{
				Kind:   taskrun.KindRewrite,
				Label:  "改写选中正文",
				Status: taskrun.StatusFailed,
				Err:    "网络超时",
			},
		},
		Active:   1,
		Failed:   1,
		Finished: 1,
	}

	tt := ui.NewTester(func() {
		RenderTasks(TasksProps{
			Rev:  rev,
			Load: func() taskrun.Summary { return summary },
			Open: open,
		})
	}, 320, 480)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !slices.Contains(tt.Texts(), "后台任务 1") {
		t.Fatalf("expected badge text, got %q", tt.Texts())
	}

	// Open the popover and verify task details render.
	open.Set(true)
	tt.Frame()
	texts := tt.Texts()
	for _, want := range []string{"全文翻译", "3/10", "进行中", "正在翻译", "改写选中正文", "失败", "网络超时"} {
		if !slices.Contains(texts, want) {
			t.Fatalf("expected popover text %q, got %q", want, texts)
		}
	}

	// Progress tick updates inner indicator and list without closing popover.
	summary.Entries[0].Done = 7
	summary.Entries[0].Message = "即将完成"
	rev.Set(1)
	tt.Frame()
	if !open.Peek() {
		t.Fatal("expected popover to stay open across progress ticks")
	}
	texts = tt.Texts()
	for _, want := range []string{"7/10", "即将完成"} {
		if !slices.Contains(texts, want) {
			t.Fatalf("expected updated popover text %q, got %q", want, texts)
		}
	}
}

func TestRenderTasksEmptyStateAndActions(t *testing.T) {
	emptyOpen := ui.NewSignal(true)
	ttEmpty := ui.NewTester(func() {
		RenderTasks(TasksProps{Open: emptyOpen})
	}, 320, 320)
	t.Cleanup(ttEmpty.Close)
	ttEmpty.Frame()
	if !ttEmpty.HasText("暂无后台任务") {
		t.Fatalf("expected empty state text, got %q", ttEmpty.Texts())
	}

	var canceledKind taskrun.Kind
	var canceledRun uint64
	var cleared bool
	open := ui.NewSignal(true)
	summary := taskrun.Summary{
		Entries: []taskrun.Entry{
			{
				Kind:      taskrun.KindDistillation,
				Run:       7,
				Label:     "重型蒸馏",
				Status:    taskrun.StatusRunning,
				CanCancel: true,
			},
			{
				Kind:   taskrun.KindRewrite,
				Run:    3,
				Label:  "改写选中正文",
				Status: taskrun.StatusCompleted,
			},
		},
		Active:   1,
		Finished: 1,
	}
	tt := ui.NewTester(func() {
		RenderTasks(TasksProps{
			Load: func() taskrun.Summary { return summary },
			Open: open,
			OnCancel: func(kind taskrun.Kind, run uint64) {
				canceledKind = kind
				canceledRun = run
			},
			OnClearFinished: func() {
				cleared = true
			},
		})
	}, 360, 400)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("停止"); err != nil {
		t.Fatalf("click stop: %v", err)
	}
	if canceledKind != taskrun.KindDistillation || canceledRun != 7 {
		t.Fatalf("canceled = (%q, %d), want (%q, 7)", canceledKind, canceledRun, taskrun.KindDistillation)
	}
	if err := tt.Click("清空已完成"); err != nil {
		t.Fatalf("click clear finished: %v", err)
	}
	if !cleared {
		t.Fatal("expected OnClearFinished to be called")
	}
}
