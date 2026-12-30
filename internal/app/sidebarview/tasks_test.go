package sidebarview

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTaskSummaryLabel(t *testing.T) {
	if got := TaskSummaryLabel(TasksProps{}); got != "" {
		t.Fatalf("expected empty label when no tasks, got %q", got)
	}
	if got := TaskSummaryLabel(TasksProps{
		Items:       []TaskItem{{Kind: "rewrite", Label: "改写", Status: "running"}},
		ActiveCount: 1,
	}); got != "后台任务 1" {
		t.Fatalf("expected running badge, got %q", got)
	}
	if got := TaskSummaryLabel(TasksProps{
		Items:       []TaskItem{{Kind: "rewrite", Label: "改写", Status: "failed"}},
		FailedCount: 1,
	}); got != "任务异常 1" {
		t.Fatalf("expected failed badge, got %q", got)
	}
	if got := TaskSummaryLabel(TasksProps{
		Items: []TaskItem{{Kind: "rewrite", Label: "改写", Status: "completed"}},
	}); got != "后台任务" {
		t.Fatalf("expected idle/completed badge, got %q", got)
	}
}

func TestRenderTasksPopover(t *testing.T) {
	open := ui.NewSignal(false)
	props := TasksProps{
		Items: []TaskItem{
			{
				Kind:    "translation",
				Label:   "全文翻译",
				Status:  "running",
				Done:    3,
				Total:   10,
				Message: "正在翻译",
			},
			{
				Kind:   "rewrite",
				Label:  "改写选中正文",
				Status: "failed",
				Err:    "网络超时",
			},
		},
		ActiveCount: 1,
		FailedCount: 1,
		Open:        open,
	}

	tt := ui.NewTester(func() {
		RenderTasks(props)
	}, 320, 480)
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
}
