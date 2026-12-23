package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// writerMorePanel holds the low-frequency header actions on compact windows.
// The primary actions (body controls, POV, rewrite, story choices) stay in the
// header so a PC user does not need a menu for the current task.
func (a *App) writerMorePanel(s *Session, panel ui.Element) {
	// The items name themselves, so the panel needs no heading: the widest
	// label plus the row's own inset is the width, not a title's column.
	panel = stylePopover(panel, 132, Space2)
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
			item := func(label string, fn func()) {
				textAction(label).Style(
					style.Width(style.Fill),
					style.Height(ControlHeight),
					style.FontSize(TypeSmallSize),
				).OnClick(func() {
					writeSignal(a, a.writerMoreOpen, false)
					fn()
				})
			}
			item("提示词回看", func() {
				a.pushPage("/prompts/" + s.Project.ID)
			})
			agentLabel := "写作 Agent：关闭"
			if a.agentMode {
				agentLabel = "写作 Agent：开启"
			}
			item(agentLabel, func() {
				a.agentMode = !a.agentMode
				a.Toast(map[bool]string{true: "已启用写作 Agent 模式", false: "已切换为标准对话模式"}[a.agentMode])
				a.Invalidate()
			})
			divider()
			if s.BodyWindow != nil {
				textAction("加载更早").Style(
					style.Width(style.Fill),
					style.Height(ControlHeight),
					style.FontSize(TypeSmallSize),
				).Disabled(s.BodyWindow.StartPage == 0 || s.bodyExpandRunning).OnClick(func() {
					writeSignal(a, a.writerMoreOpen, false)
					s.LoadEarlierPage(a)
				})
			}
			if s.Payload.LastBodyAppendUndo != nil {
				item("撤销插入", func() {
					s.UndoInsert(a)
					a.Invalidate()
				})
			}
			if s.Payload.LastBodyAppendRedo != nil {
				item("重做插入", func() {
					s.RedoInsert(a)
					a.Invalidate()
				})
			}
			textAction("清空聊天记录").Style(
				style.Width(style.Fill),
				style.Height(ControlHeight),
				style.FontSize(TypeSmallSize),
			).Disabled(s.Streaming).OnClick(func() {
				writeSignal(a, a.writerMoreOpen, false)
				a.askConfirm("清空聊天记录？", "正文、章节与译文都不受影响。", true, func() {
					s.ClearConversation(a)
					a.Toast("已清空聊天记录")
				})
			})
			item("导出书项目", func() {
				a.ExportCurrentProject()
			})
			item("关闭书项目", func() {
				a.CloseProject()
			})
		})
	})
}
