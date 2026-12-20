package app

import (
	"github.com/egoist/mygo/ui"
)

// writerMorePanel holds the low-frequency header actions on compact windows.
// The primary actions (body controls, POV, rewrite, story choices) stay in the
// header so a PC user does not need a menu for the current task.
func (a *App) writerMorePanel(c *ui.Context, s *Session, panel ui.Element) {
	// The items name themselves, so the panel needs no heading: the widest
	// label plus the row's own inset is the width, not a title's column.
	panel = stylePopover(c, panel, 132, Space2)
	panel.Children(func() {
		ui.Column(c).FillWidth().Gap(1).Children(func() {
			item := func(label string) bool {
				return textAction(c, label).FillWidth().Height(ControlHeight).FontSize(TypeSmallSize).Clicked()
			}
			if item("提示词回看") {
				a.writerMoreOpen = false
				a.pushPage("/prompts/" + s.Project.ID)
			}
			agentLabel := "写作 Agent：关闭"
			if a.agentMode {
				agentLabel = "写作 Agent：开启"
			}
			if item(agentLabel) {
				a.agentMode = !a.agentMode
				a.writerMoreOpen = false
				a.Toast(map[bool]string{true: "已启用写作 Agent 模式", false: "已切换为标准对话模式"}[a.agentMode])
			}
			divider(c)
			if s.BodyWindow != nil {
				if load := textAction(c, "加载更早").FillWidth().Height(ControlHeight).FontSize(TypeSmallSize).
					Disabled(s.BodyWindow.StartPage == 0 || s.bodyExpandRunning); load.Clicked() {
					a.writerMoreOpen = false
					s.LoadEarlierPage(a)
				}
			}
			if s.Payload.LastBodyAppendUndo != nil && item("撤销插入") {
				a.writerMoreOpen = false
				s.UndoInsert(a)
			}
			if s.Payload.LastBodyAppendRedo != nil && item("重做插入") {
				a.writerMoreOpen = false
				s.RedoInsert(a)
			}
			if clearBtn := textAction(c, "清空聊天记录").FillWidth().Height(ControlHeight).FontSize(TypeSmallSize).
				Disabled(s.Streaming); clearBtn.Clicked() {
				a.writerMoreOpen = false
				a.askConfirm("清空聊天记录？", "正文、章节与译文都不受影响。", true, func() {
					s.ClearConversation(a)
					a.Toast("已清空聊天记录")
				})
			}
			if item("导出书项目") {
				a.writerMoreOpen = false
				a.ExportCurrentProject()
			}
			if item("关闭书项目") {
				a.writerMoreOpen = false
				a.CloseProject()
			}
		})
	})
}
