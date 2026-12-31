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
			manageRemoteTasksCard(p)
		})
	})
}

func manageSummaryCard(p Props) {
	hasTranslated := p.Done > 0
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space5), style.Gap(design.Space4)).Children(func() {
		ui.Text("译文概览").Style(
			style.FontSize(design.TypeHeadingSize),
			style.FontWeight(600),
			kit.TextInk(),
		)
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space6), style.Wrap(true)).Children(func() {
			manageStat("已译段数", fmt.Sprintf("%d", p.Done))
			manageStat("总段数", fmt.Sprintf("%d", p.Total))
			manageStat("原文字数", fmt.Sprintf("%d", p.SourceCharCount))
		})
		kit.HairlineRule()
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
			exportBtn := kit.PrimaryButton("导出纯文本译文").Disabled(!hasTranslated)
			if hasTranslated && p.OnExportText != nil {
				exportBtn.OnClick(p.OnExportText)
			}
			importBtn := kit.SecondaryButton("手动导入译文").Disabled(p.Running)
			if !p.Running && p.OnImportTranslation != nil {
				importBtn.OnClick(p.OnImportTranslation)
			}
		})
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

func manageRemoteTasksCard(p Props) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space5), style.Gap(design.Space3)).Children(func() {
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
		if !p.RemoteConfigured {
			ui.Text("尚未配置远端 PC Core 地址，请前往设置 → PC Core 联动完成配对。").Style(
				style.FontSize(design.TypeSmallSize),
				kit.TextMuted(),
				style.Width(style.Fill),
			)
			if p.OnOpenPCCoreSettings != nil {
				kit.SecondaryButton("前往 PC Core 设置").OnClick(p.OnOpenPCCoreSettings)
			}
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
			canSubmit := len(p.Plan) > 0 && !p.RemoteTaskBusy
			submitBtn := kit.PrimaryButton("提交托管翻译").Disabled(!canSubmit)
			if canSubmit && p.OnSubmitRemoteTask != nil {
				submitBtn.OnClick(p.OnSubmitRemoteTask)
			}
			refreshBtn := kit.SecondaryButton("刷新任务").Disabled(p.RemoteTaskBusy)
			if !p.RemoteTaskBusy && p.OnRefreshRemoteTasks != nil {
				refreshBtn.OnClick(p.OnRefreshRemoteTasks)
			}
		})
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
				manageTaskRow(task, p.RemoteTaskBusy, p.OnPauseRemoteTask, p.OnResumeRemoteTask)
			}
		})
	})
}

func manageTaskRow(task ManageTaskItem, busy bool, onPause, onResume func(string)) {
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
					if onResume != nil {
						onResume(task.ID)
					}
				})
			case "running", "queued", "pending", "starting":
				kit.TextAction("暂停").Disabled(busy).OnClick(func() {
					if onPause != nil {
						onPause(task.ID)
					}
				})
			}
		})
		if task.Error != "" {
			ui.Text(task.Error).Style(style.FontSize(design.TypeCaptionSize), kit.TextDanger(), style.MaxLines(2))
		}
	})
}
