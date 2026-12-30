package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// The task strip starts as one row; its step timeline only appears after the
// expand control is pressed, then keeps the recorded steps in view.
func TestAgentTaskTimelineExpands(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	a.settingsCtrl.agentMode = true
	a.session.AgentTask = models.AgentTaskUI{
		ID:       "task-1",
		Status:   "running",
		Visible:  true,
		CanPause: true,
		Phase:    "正文撰写",
		Summary:  "写作 Agent · 测试",
	}
	a.session.recordAgentTaskEvent("running", "准备上下文")
	a.session.recordAgentTaskEvent("running", "正文撰写")
	a.Invalidate()
	tt.Frame()

	if tt.HasText("准备上下文") {
		t.Fatalf("timeline is expanded before its control was pressed: %v", tt.Texts())
	}
	if err := tt.Click("展开任务步骤"); err != nil {
		t.Fatalf("expand control: %v", err)
	}
	tt.Frame()
	if !tt.HasText("准备上下文") || !tt.HasText("正文撰写") {
		t.Fatalf("timeline steps missing: %v", tt.Texts())
	}
}
