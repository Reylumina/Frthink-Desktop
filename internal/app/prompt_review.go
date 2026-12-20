package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// promptReviewPage shows the exact messages stored before each request.
// prompt_review.go renders the prompt inspection page for the last request snapshot.
func (a *App) promptReviewPage(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开提示词…").TextColor(deskPalette(c.Theme()).InkMuted)
		})
		return
	}
	p := deskPalette(c.Theme())
	snapshots := s.Payload.RequestSnapshots
	a.clampPromptIndex(len(snapshots))

	ui.Column(c).Fill().Children(func() {
		// The masthead sits on the paper and in the content band, like every other desk
		// page; the old full-width white band made this the only page whose header had a
		// different material from its body.
		ui.Column(c).FillWidth().Children(func() {
			ui.Column(c).Width(a.contentWidth(c)).AlignSelf(ui.Center).Padding(Space6, 0, Space4, 0).Children(func() {
				a.masthead(c, "提示词回看", fmt.Sprintf("%d 次请求", len(snapshots)), func() {
					if secondaryButton(c, "返回创作").Clicked() {
						a.goBack("/write/" + id)
					}
				})
			})
		})
		divider(c)
		if len(snapshots) == 0 {
			ui.Column(c).Grow(1).Center().Gap(Space3).Children(func() {
				ui.Box(c).Size(48, 48).Radius(RadiusPill).Background(p.Sheet).
					Border(1, p.Rule).Center().Children(func() {
					ui.Icon(c, iconBook).Size(20, 20).TextColor(p.Accent)
				})
				ui.Text(c, "还没有请求记录").FontSize(TypeHeadingSize).FontWeight(600)
				ui.Text(c, "发送对话后保存完整提示词。").
					TextColor(p.InkMuted).FontSize(TypeCaptionSize)
			})
			return
		}
		band := ui.Column(c).Grow(1).Width(a.contentWidth(c)).AlignSelf(ui.Center).Padding(Space5, 0, Space5, 0)
		if isNarrow(c) {
			band.Children(func() {
				a.promptList(c, snapshots, true)
				a.promptDetail(c, snapshots[a.selectedPrompt], true)
			})
			return
		}
		band.Children(func() {
			ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
				a.promptList(c, snapshots, false)
				a.promptDetail(c, snapshots[a.selectedPrompt], false)
			})
		})
	})
}

func (a *App) clampPromptIndex(length int) {
	if a.selectedPrompt < 0 || a.selectedPrompt >= length {
		a.selectedPrompt = 0
	}
}

// promptList is the request index. Each row carries the time, the model and how
// much of the input budget it used, because those three decide which request an
// author wants to open.
func (a *App) promptList(c *ui.Context, snapshots []models.RequestSnapshot, compact bool) {
	p := deskPalette(c.Theme())
	column := kit.ApplySurfaceBevel(
		ui.Column(c).Gap(Space3).Background(p.Sheet).Padding(Space4).Radius(RadiusSheet).Clip(),
		p,
	)
	column = kit.ElevateCard(column, p, c.Theme().Dark)
	if compact {
		column.FillWidth().Height(150)
	} else {
		column.Width(280).FillHeight()
	}
	column.Children(func() {
		sectionLabel(c, "请求")
		a.promptSnapshots.Selected = nil
		a.promptSnapshots.Key = func(i int) any { return snapshots[i].ID }
		a.promptSnapshots.Label = func(i int) string {
			return snapshots[i].CreatedAt.Format("01-02 15:04") + " " + snapshots[i].ModelID
		}
		list := ui.List(c, &a.promptSnapshots, len(snapshots), func(i int) {
			snap := snapshots[i]
			row := libraryRow(c, libraryEntry{
				Label:    snap.CreatedAt.Format("01-02 15:04") + " " + snap.ModelID,
				Title:    snap.CreatedAt.Format("01-02 15:04"),
				Detail:   fmt.Sprintf("%s · 约 %d / %d token", snap.ModelID, snap.EstimatedInputTokens, snap.InputBudgetTokens),
				Selected: i == a.selectedPrompt,
			})
			if row.Clicked() {
				a.selectedPrompt = i
			}
		}).Scrollbars(false).Grow(1)
		if list.Changed() {
			a.clampPromptIndex(len(snapshots))
		}
	})
}

func (a *App) promptDetail(c *ui.Context, snap models.RequestSnapshot, narrow bool) {
	p := deskPalette(c.Theme())
	width := a.contentWidth(c)
	if !narrow {
		// The list keeps its 280 DIP index and one gutter; the detail takes the rest of
		// the band and stops at a readable measure.
		width -= 280 + Space4
	}
	if width < 260 {
		width = 260
	}
	if width > 820 {
		width = 820
	}
	ui.Column(c).Width(width).Grow(1).MinHeight(0).Padding(Space5).Gap(Space2).Children(func() {
		ui.Text(c, snap.ModelID).FontSize(TypeHeadingSize).FontWeight(600)
		ui.Text(c, fmt.Sprintf("创建于 %s · 上下文窗口 %d token · 输出预留 %d token",
			snap.CreatedAt.Format("2006-01-02 15:04"), snap.ModelContextWindowTokens, snap.OutputReserveTokens)).
			TextColor(p.InkMuted).FontSize(TypeCaptionSize).FontFeatures("tnum")
		if len(snap.SourceIDs) > 0 {
			sources := make([]string, 0, len(snap.SourceIDs))
			for _, source := range snap.SourceIDs {
				sources = append(sources, promptSourceLabel(source))
			}
			ui.Text(c, "来源："+strings.Join(sources, " · ")).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		}
		if snap.OmittedHistoryMessages > 0 {
			ui.Text(c, fmt.Sprintf("为了放进上下文，省略了 %d 条历史消息", snap.OmittedHistoryMessages)).
				TextColor(p.Warning).FontSize(TypeCaptionSize)
		}
		ui.Row(c).Gap(Space3).AlignItems(ui.Center).Children(func() {
			if textAction(c, "删除这条").Clicked() {
				if s := a.session; s != nil {
					s.deleteRequestSnapshots(a, []string{snap.ID})
					a.Toast("已删除这条记录")
				}
			}
			if textAction(c, "清空记录").Clicked() {
				if s := a.session; s != nil {
					a.askConfirm("清空请求记录？", "只清理回看记录，之后的请求不受影响。", true, func() {
						s.clearRequestSnapshots(a)
						a.selectedPrompt = 0
						a.Toast("已清空请求记录")
					})
				}
			}
		})
		divider(c)
		if len(snap.Messages) == 0 {
			return
		}
		if a.promptMessagesFor != snap.ID {
			a.promptMessages = ui.ListState{}
			a.promptMessagesFor = snap.ID
		}
		a.promptMessages.Key = func(i int) any {
			return promptMessageKey{snapID: snap.ID, index: i}
		}
		a.promptMessages.Label = func(i int) string {
			return fmt.Sprintf("%d · %s", i+1, promptRoleLabel(snap.Messages[i].Role))
		}
		ui.List(c, &a.promptMessages, len(snap.Messages), func(i int) {
			message := snap.Messages[i]
			role := promptRoleLabel(message.Role)
			ui.Row(c).FillWidth().Padding(0, 0, Space2, 0).Children(func() {
				ui.Column(c).FillWidth().Padding(Space3, Space3).Gap(Space2).Radius(RadiusControl).Background(p.Sheet).
					Border(1, p.Rule).Children(func() {
					ui.Text(c, fmt.Sprintf("%d · %s", i+1, role)).TextColor(p.InkMuted).
						FontSize(TypeCaptionSize).FontWeight(600)
					ui.Text(c, message.Content).FontSize(TypeSmallSize).LineHeight(TypeSmallLine)
				})
			})
		}).Scrollbars(false).Grow(1).MinHeight(0)
	})
}

type promptMessageKey struct {
	snapID string
	index  int
}

func promptRoleLabel(role string) string {
	switch role {
	case "system":
		return "系统"
	case "assistant":
		return "码字机"
	case "tool":
		return "工具"
	default:
		return "作者"
	}
}

func promptSourceLabel(source string) string {
	kind, name, ok := strings.Cut(source, "/")
	if !ok {
		return source
	}
	switch kind {
	case "worldbook":
		return "世界书 · " + name
	case "narrative":
		return "剧情线 · " + name
	case "character":
		return "人物 · " + name
	case "corpus":
		return "语料 · " + name
	default:
		return source
	}
}
