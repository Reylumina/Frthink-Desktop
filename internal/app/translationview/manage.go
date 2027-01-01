package translationview

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// Tab selects between the segment workbench and translation management view.
type Tab string

// Translation workbench tabs.
const (
	TabSegment Tab = "segment"
	TabManage  Tab = "manage"
)

// ManageTaskItem is a plain view-model entry for one managed remote translation task.
type ManageTaskItem struct {
	ID        string
	Model     string
	Status    string
	Completed int
	Total     int
	Error     string
}

func renderManageView(p Props) {
	band := style.Length(min(p.PageWidth-design.Space8, 920))
	if p.Narrow {
		band = style.Fill
	}
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		col := ui.Column().Style(
			style.Width(band),
			style.AlignSelf(style.Center),
			style.Padding(design.Space4, design.Space4, design.Space6, design.Space4),
			style.Gap(design.Space4),
		)
		col.Children(func() {
			manageSummaryCard(p)
			manageBubbleTranslationsCard(p)
			manageRemoteTasksCard(p)
		})
	})
}

func manageSummaryCard(p Props) {
	hasTranslated := p.Done > 0 || (p.ManualMode && p.ManualCount > 0)
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space5), style.Gap(design.Space4)).Children(func() {
		ui.Text("译文概览").Style(
			style.FontSize(design.TypeHeadingSize),
			style.FontWeight(600),
			kit.TextInk(),
		)
		manageStatsRow(p)
		ui.Textf("已缓存气泡译文：%d 条", p.BubbleCount).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextMuted(),
			style.FontFeatures("tnum"),
		)
		kit.HairlineRule()
		manageSourceRow(p)
		kit.HairlineRule()
		manageExportRow(p, hasTranslated)
	})
}

func manageStatsRow(p Props) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space6), style.Wrap(true)).Children(func() {
		manageStat("已译段数", fmt.Sprintf("%d", p.Done))
		manageStat("总段数", fmt.Sprintf("%d", p.Total))
		manageStat("原文字数", fmt.Sprintf("%d", p.SourceCharCount))
		manageStat("AI 译文段", fmt.Sprintf("%d", p.AICount))
		manageStat("手动导入段", fmt.Sprintf("%d", p.ManualCount))
	})
}

func manageSourceRow(p Props) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center), style.Wrap(true)).Children(func() {
		ui.Text("当前译文来源").Style(style.FontSize(design.TypeSmallSize), kit.TextMuted())
		aiBtn := manageModeButton("使用 AI 译文", !p.ManualMode)
		aiBtn.OnClick(func() {
			if p.ManualMode {
				p.ManageOps.SetManualMode(false)
			}
		})
		manualBtn := manageModeButton("使用手动导入译文", p.ManualMode)
		manualBtn.Disabled(p.ManualCount == 0 && !p.ManualMode)
		manualBtn.OnClick(func() {
			if !p.ManualMode {
				p.ManageOps.SetManualMode(true)
			}
		})
	})
}

func manageModeButton(label string, primary bool) ui.Element {
	if primary {
		return kit.PrimaryButton(label)
	}
	return kit.SecondaryButton(label)
}

func manageExportRow(p Props, hasTranslated bool) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
		exportBtn := kit.PrimaryButton("导出纯文本译文").Disabled(!hasTranslated)
		if hasTranslated {
			exportBtn.OnClick(p.ManageOps.ExportText)
		}
		importBtn := kit.SecondaryButton("手动导入译文").Disabled(p.Running)
		if !p.Running {
			importBtn.OnClick(p.ManageOps.ImportTranslation)
		}
	})
}

func manageStat(label, value string) {
	ui.Column().Style(style.Gap(2)).Children(func() {
		ui.Text(label).Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())
		ui.Text(value).Style(
			style.FontSize(design.TypeHeadingSize),
			style.FontWeight(600),
			kit.TextInk(),
			style.FontFeatures("tnum"),
		)
	})
}

func manageBubbleTranslationsCard(p Props) {
	if len(p.BubbleTranslations) == 0 {
		return
	}
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space5), style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("气泡译文").Style(
				style.FontSize(design.TypeHeadingSize),
				style.FontWeight(600),
				kit.TextInk(),
				style.Grow(1),
			)
			kit.StatusBadge(fmt.Sprintf("%d 条", len(p.BubbleTranslations)), kit.StatusNeutral)
		})
		kit.HairlineRule()
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
			for i, item := range p.BubbleTranslations {
				if i > 0 {
					kit.HairlineRule()
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
						ui.Text(item.Label).Style(
							style.FontSize(design.TypeSmallSize),
							style.FontWeight(500),
							kit.TextInk(),
							style.Grow(1),
							style.SingleLine(true),
						)
						kit.DangerAction("删除").OnClick(func() {
							p.ManageOps.DeleteBubbleTranslation(item.ID)
						})
					})
					ui.Text(item.Text).Style(
						style.FontSize(design.TypeCaptionSize),
						style.LineHeight(design.TypeBodyLine),
						kit.TextMuted(),
						style.Width(style.Fill),
						style.MaxLines(2),
					)
				})
			}
		})
	})
}

func manageRemoteTasksCard(p Props) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space5), style.Gap(design.Space3)).Children(func() {
		manageRemoteTasksHeader(p)
		if !p.RemoteConfigured {
			manageRemoteUnconfigured(p)
			return
		}
		manageRemoteActions(p)
		manageRemoteTaskList(p)
	})
}

func manageRemoteTasksHeader(p Props) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text("托管翻译任务").Style(
			style.FontSize(design.TypeHeadingSize),
			style.FontWeight(600),
			kit.TextInk(),
			style.Grow(1),
		)
		if p.RemoteTaskStatus != "" {
			kit.StatusBadge(p.RemoteTaskStatus, kit.StatusNeutral)
		}
	})
}

func manageRemoteUnconfigured(p Props) {
	ui.Text("尚未配置远端 PC Core 地址，请前往设置 → PC Core 联动完成配对。").Style(
		style.FontSize(design.TypeSmallSize),
		kit.TextMuted(),
		style.Width(style.Fill),
	)
	kit.SecondaryButton("前往 PC Core 设置").OnClick(p.ManageOps.OpenPCCoreSettings)
}

func manageRemoteActions(p Props) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
		canSubmit := len(p.Plan) > 0 && !p.RemoteTaskBusy
		submitBtn := kit.PrimaryButton("提交托管翻译").Disabled(!canSubmit)
		if canSubmit {
			submitBtn.OnClick(p.ManageOps.SubmitRemoteTask)
		}
		refreshBtn := kit.SecondaryButton("刷新任务").Disabled(p.RemoteTaskBusy)
		if !p.RemoteTaskBusy {
			refreshBtn.OnClick(p.ManageOps.RefreshRemoteTasks)
		}
	})
}

func manageRemoteTaskList(p Props) {
	if p.RemoteTaskError != "" {
		ui.Text(p.RemoteTaskError).Style(style.FontSize(design.TypeCaptionSize), kit.TextDanger())
	}
	if len(p.RemoteTasks) == 0 {
		ui.Text("暂无托管翻译任务。").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
		return
	}
	kit.HairlineRule()
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		for _, task := range p.RemoteTasks {
			manageTaskRow(task, p.RemoteTaskBusy, p.ManageOps)
		}
	})
}

func manageTaskRow(task ManageTaskItem, busy bool, actions ManageActions) {
	shortID := task.ID
	if len(shortID) > 10 {
		shortID = shortID[:10]
	}
	status := strings.ToLower(strings.TrimSpace(task.Status))
	tone := kit.StatusNeutral
	switch status {
	case "completed", "done":
		tone = kit.StatusSuccess
	case "failed", "error":
		tone = kit.StatusDanger
	case "paused":
		tone = kit.StatusWarning
	}
	label := strings.TrimSpace(task.Status)
	if label == "" {
		label = "unknown"
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text(shortID).Style(style.FontSize(design.TypeSmallSize), kit.TextInk(), style.FontFeatures("tnum"))
			kit.StatusBadge(label, tone)
			ui.Textf("%d/%d", task.Completed, task.Total).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextMuted(),
				style.FontFeatures("tnum"),
				style.Grow(1),
			)
			switch status {
			case "paused":
				kit.TextAction("继续").Disabled(busy).OnClick(func() {
					actions.ResumeRemoteTask(task.ID)
				})
			case "running", "queued", "pending", "starting":
				kit.TextAction("暂停").Disabled(busy).OnClick(func() {
					actions.PauseRemoteTask(task.ID)
				})
			}
			kit.TextAction("删除").OnClick(func() {
				actions.DeleteRemoteTask(task.ID)
			})
		})
		if task.Error != "" {
			ui.Text(task.Error).Style(style.FontSize(design.TypeCaptionSize), kit.TextDanger(), style.MaxLines(2))
		}
	})
}
