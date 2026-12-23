package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// promptReviewPage shows the exact messages stored before each request.
// prompt_review.go renders the prompt inspection page for the last request snapshot.
func (a *App) promptReviewPage(id string) {
	c := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("正在打开提示词…").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	snapshots := s.Payload.RequestSnapshots
	a.clampPromptIndex(len(snapshots))
	selSig := a.selectedPromptSignal()
	detail := func(narrow bool) {
		ui.Dynamic(func() {
			index := selSig.Get()
			if index < 0 || index >= len(snapshots) {
				index = 0
			}
			a.promptDetail(snapshots[index], narrow)
		})
	}

	ui.Column().Style(fillAreaStyle).Children(func() {
		// The masthead sits on the paper and in the content band, like every other desk
		// page; the old full-width white band made this the only page whose header had a
		// different material from its body.
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			ui.Column().Style(
				style.Width(a.contentWidth()),
				style.AlignSelf(style.Center),
				style.Padding(Space6, 0, Space4, 0),
			).Children(func() {
				a.masthead("提示词回看", fmt.Sprintf("%d 次请求", len(snapshots)), func() {
					secondaryButton("返回创作").OnClick(func() {
						a.goBack("/write/" + id)
					})
				})
			})
		})
		divider()
		if len(snapshots) == 0 {
			ui.Column().Style(
				style.Grow(1),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Gap(Space3),
			).Children(func() {
				ui.Box().Style(
					style.Width(48),
					style.Height(48),
					style.Radius(RadiusPill),
					style.Align(style.Center),
					style.Justify(style.Center),
					deskStyle(c, func(p palette) style.Attr {
						return style.Of(
							style.Background(p.Sheet),
							style.BorderWidth(1),
							style.BorderColor(p.Rule),
						)
					}),
				).Children(func() {
					ui.Icon(iconBook).Style(
						style.Width(20),
						style.Height(20),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
					)
				})
				ui.Text("还没有请求记录").Style(style.FontSize(TypeHeadingSize), style.FontWeight(600))
				ui.Text("发送对话后保存完整提示词。").Style(
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					style.FontSize(TypeCaptionSize),
				)
			})
			return
		}
		band := ui.Column().Style(
			style.Grow(1),
			style.Width(a.contentWidth()),
			style.AlignSelf(style.Center),
			style.Padding(Space5, 0, Space5, 0),
		)
		if isNarrow() {
			band.Children(func() {
				a.promptList(snapshots, true, selSig)
				detail(true)
			})
			return
		}
		band.Children(func() {
			ui.Row().Style(style.Grow(1), style.Align(style.Stretch)).Children(func() {
				a.promptList(snapshots, false, selSig)
				detail(false)
			})
		})
	})
}

func (a *App) clampPromptIndex(length int) {
	if a.selectedPrompt < 0 || a.selectedPrompt >= length {
		a.setSelectedPrompt(0)
	}
}

func (a *App) selectedPromptSignal() *ui.Signal[int] {
	if a.selectedPromptSig == nil || a.selectedPromptSig.Peek() != a.selectedPrompt {
		a.selectedPromptSig = ui.NewSignal(a.selectedPrompt)
	}
	return a.selectedPromptSig
}

func (a *App) setSelectedPrompt(index int) {
	a.selectedPrompt = index
	if a.selectedPromptSig == nil {
		a.selectedPromptSig = ui.NewSignal(index)
	} else if a.selectedPromptSig.Peek() != index {
		a.selectedPromptSig.Set(index)
	}
}

// promptList is the request index. Each row carries the time, the model and how
// much of the input budget it used, because those three decide which request an
// author wants to open.
func (a *App) promptList(snapshots []models.RequestSnapshot, compact bool, selSig *ui.Signal[int]) {
	c := ui.Current()
	sel := ui.NewSelector(selSig)
	column := ui.Column().Style(
		style.Gap(Space3),
		style.Padding(Space4),
		style.Radius(RadiusSheet),
		style.Overflow(style.Clip),
		deskCardStyle(c),
	)
	if compact {
		column.Style(style.Width(style.Fill), style.Height(150))
	} else {
		column.Style(style.Width(280), style.Height(style.Fill))
	}
	column.Children(func() {
		sectionLabel("请求")
		ui.List(snapshots, func(snap models.RequestSnapshot) string { return snap.ID }, func(snap models.RequestSnapshot, r ui.ListRow) {
			ui.Dynamic(func() {
				index := r.Index()
				row := libraryRow(libraryEntry{
					Label:  snap.CreatedAt.Format("01-02 15:04") + " " + snap.ModelID,
					Title:  snap.CreatedAt.Format("01-02 15:04"),
					Detail: fmt.Sprintf("%s · 约 %d / %d token", snap.ModelID, snap.EstimatedInputTokens, snap.InputBudgetTokens),
					SelectedFunc: func() bool {
						return sel.Is(index)
					},
				})
				row.OnClick(func() {
					a.setSelectedPrompt(index)
				})
			})
		}).RowLabel(func(snap models.RequestSnapshot) string {
			return snap.CreatedAt.Format("01-02 15:04") + " " + snap.ModelID
		}).Scrollbars(false).Style(style.Grow(1))
	})
}

func (a *App) promptDetail(snap models.RequestSnapshot, narrow bool) {
	c := ui.Current()
	width := a.contentWidth()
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
	ui.Column().Style(
		style.Width(width),
		style.Grow(1),
		style.MinHeight(0),
		style.Padding(Space5),
		style.Gap(Space2),
	).Children(func() {
		ui.Text(snap.ModelID).Style(style.FontSize(TypeHeadingSize), style.FontWeight(600))
		ui.Textf("创建于 %s · 上下文窗口 %d token · 输出预留 %d token",
			snap.CreatedAt.Format("2006-01-02 15:04"), snap.ModelContextWindowTokens, snap.OutputReserveTokens).Style(
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			style.FontSize(TypeCaptionSize),
			style.FontFeatures("tnum"),
		)
		if len(snap.SourceIDs) > 0 {
			sources := make([]string, 0, len(snap.SourceIDs))
			for _, source := range snap.SourceIDs {
				sources = append(sources, promptSourceLabel(source))
			}
			ui.Text("来源："+strings.Join(sources, " · ")).Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.FontSize(TypeCaptionSize),
			)
		}
		if snap.OmittedHistoryMessages > 0 {
			ui.Textf("为了放进上下文，省略了 %d 条历史消息", snap.OmittedHistoryMessages).Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Warning })),
				style.FontSize(TypeCaptionSize),
			)
		}
		ui.Row().Style(style.Gap(Space3), style.Align(style.Center)).Children(func() {
			textAction("删除这条").OnClick(func() {
				if s := a.session; s != nil {
					s.deleteRequestSnapshots(a, []string{snap.ID})
					a.Toast("已删除这条记录")
					a.Invalidate()
				}
			})
			textAction("清空记录").OnClick(func() {
				if s := a.session; s != nil {
					a.askConfirm("清空请求记录？", "只清理回看记录，之后的请求不受影响。", true, func() {
						s.clearRequestSnapshots(a)
						a.setSelectedPrompt(0)
						a.Toast("已清空请求记录")
						a.Invalidate()
					})
				}
			})
		})
		divider()
		if len(snap.Messages) == 0 {
			return
		}
		messages := make([]promptMessageItem, len(snap.Messages))
		for i, message := range snap.Messages {
			messages[i] = promptMessageItem{snapID: snap.ID, index: i, message: message}
		}
		ui.List(messages, func(item promptMessageItem) promptMessageKey {
			return promptMessageKey{snapID: item.snapID, index: item.index}
		}, func(item promptMessageItem, _ ui.ListRow) {
			i := item.index
			message := item.message
			role := promptRoleLabel(message.Role)
			ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, Space2, 0)).Children(func() {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(Space3, Space3),
					style.Gap(Space2),
					style.Radius(RadiusControl),
					deskStyle(c, func(p palette) style.Attr {
						return style.Of(
							style.Background(p.Sheet),
							style.BorderWidth(1),
							style.BorderColor(p.Rule),
						)
					}),
				).Children(func() {
					ui.Textf("%d · %s", i+1, role).Style(
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						style.FontSize(TypeCaptionSize),
						style.FontWeight(600),
					)
					ui.Text(message.Content).Style(style.FontSize(TypeSmallSize), style.LineHeight(TypeSmallLine))
				})
			})
		}).RowLabel(func(item promptMessageItem) string {
			return fmt.Sprintf("%d · %s", item.index+1, promptRoleLabel(item.message.Role))
		}).Scrollbars(false).Style(style.Grow(1), style.MinHeight(0))
	})
}

type promptMessageItem struct {
	snapID  string
	index   int
	message models.LLMMessage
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
