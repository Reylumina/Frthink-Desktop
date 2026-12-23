// Package promptsview renders the prompt review page: the request snapshot
// index and the exact messages stored before each request.
package promptsview

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// Props describes everything the prompt review page needs from its owner.
type Props struct {
	Snapshots    []models.RequestSnapshot
	Selected     *ui.Signal[int]
	OnSelect     func(int)
	OnDelete     func(snapshotID string)
	OnClear      func()
	ContentWidth float32
	UIFont       string
	Narrow       bool
	OnBack       func()
	OnCopy       func(text, toast string)
}

// Render draws the prompt review page.
func Render(p Props) {
	c := ui.Current()
	snapshots := p.Snapshots
	selected := p.Selected
	if selected == nil {
		selected = ui.NewSignal(0)
	}
	detail := func(narrow bool) {
		ui.Dynamic(func() {
			index := selected.Get()
			if len(snapshots) == 0 {
				return
			}
			if index < 0 || index >= len(snapshots) {
				index = 0
			}
			promptDetail(p, snapshots[index], narrow)
		})
	}

	ui.Column().Style(kit.FillAreaStyle).Children(func() {
		// The masthead sits on the paper and in the content band, like every other desk
		// page; the old full-width white band made this the only page whose header had a
		// different material from its body.
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			ui.Column().Style(
				style.Width(p.ContentWidth),
				style.AlignSelf(style.Center),
				style.Padding(design.Space6, 0, design.Space4, 0),
			).Children(func() {
				masthead(p.UIFont, "提示词回看", fmt.Sprintf("%d 次请求", len(snapshots)), func() {
					back := kit.SecondaryButton("返回创作")
					if p.OnBack != nil {
						back.OnClick(p.OnBack)
					}
				})
			})
		})
		kit.HairlineRule()
		if len(snapshots) == 0 {
			emptyState(c)
			return
		}
		band := ui.Column().Style(
			style.Grow(1),
			style.Width(p.ContentWidth),
			style.AlignSelf(style.Center),
			style.Padding(design.Space5, 0, design.Space5, 0),
		)
		if p.Narrow {
			band.Children(func() {
				promptList(p, true, selected)
				detail(true)
			})
			return
		}
		band.Children(func() {
			ui.Row().Style(style.Grow(1), style.Align(style.Stretch)).Children(func() {
				promptList(p, false, selected)
				detail(false)
			})
		})
	})
}

func emptyState(c *ui.Context) {
	ui.Column().Style(
		style.Grow(1),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(design.Space3),
	).Children(func() {
		ui.Box().Style(
			style.Width(48),
			style.Height(48),
			style.Radius(design.RadiusPill),
			style.Align(style.Center),
			style.Justify(style.Center),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.Of(
					style.Background(p.Sheet),
					style.BorderWidth(1),
					style.BorderColor(p.Rule),
				)
			}),
		).Children(func() {
			ui.Icon(kit.IconBook).Style(
				style.Width(20),
				style.Height(20),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent })),
			)
		})
		ui.Text("还没有请求记录").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600))
		ui.Text("发送对话后保存完整提示词。").Style(
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			style.FontSize(design.TypeCaptionSize),
		)
	})
}

// masthead is the one title row every top-level page shares: the fluid page
// title, a quiet inline subtitle and the page actions aligned to the trailing
// edge. Section content stays aligned to the start of this row.
func masthead(font, title, subtitle string, actions func()) {
	c := ui.Current()
	if font == "" {
		font = design.FontFamily
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space3), style.Wrap(true), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space3), style.Align(style.Baseline)).Children(func() {
			ui.Text(title).Style(
				style.Font(font),
				pageTitleSizeStyle(c),
				style.FontWeight(600),
				style.LineHeight(design.TypeTitleLine),
				style.LetterSpacing(pageTitleTracking),
				style.MaxLines(1),
			)
			if subtitle != "" {
				ui.Text(subtitle).Style(
					style.FontSize(design.TypeSmallSize),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
					style.FontFeatures("tnum"),
					style.MaxLines(1),
				)
			}
		})
		if actions != nil {
			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(actions)
		}
	})
}

// Page titles follow the Windows Fluent ramp at wide widths: 24 to 28 pt. A
// hard step at one DIP width lands on a common Windows laptop size (1920 by
// 1080 at 150% is 1280 DIPs), where dragging the window by one pixel would move
// the title by four points. The compact and wide endpoints are therefore joined
// by a short linear band and rounded to half a point; no window width has a
// visible seam.
//
// The arithmetic stays in DIPs. MyGo applies the monitor scale once when it
// rasterizes, so physical pixels never enter this calculation.
const (
	titleCompactWidth float32 = 1200
	titleWideWidth    float32 = 1440
	pageTitleTracking float32 = -0.5
)

func fluidSize(width, minWidth, maxWidth, minSize, maxSize float32) float32 {
	if width <= minWidth {
		return minSize
	}
	if width >= maxWidth {
		return maxSize
	}
	t := (width - minWidth) / (maxWidth - minWidth)
	size := minSize + (maxSize-minSize)*t
	return float32(math.Round(float64(size)*2)) / 2
}

func pageTitleSizeStyle(c *ui.Context) style.Attr {
	return kit.SizeStyle(c, func(size ui.Size) style.Attr {
		return style.FontSize(fluidSize(size.Width, titleCompactWidth, titleWideWidth, 24, 28))
	})
}

func sectionLabel(text string) {
	c := ui.Current()
	ui.Text(text).Style(
		style.FontSize(design.TypeCaptionSize),
		style.FontWeight(400),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
}

// promptList is the request index. Each row carries the time, the model and how
// much of the input budget it used, because those three decide which request an
// author wants to open.
func promptList(p Props, compact bool, selSig *ui.Signal[int]) {
	c := ui.Current()
	sel := ui.NewSelector(selSig)
	column := ui.Column().Style(
		style.Gap(design.Space3),
		style.Padding(design.Space4),
		style.Radius(design.RadiusSheet),
		style.Overflow(style.Clip),
		kit.DeskCardStyle(c),
	)
	if compact {
		column.Style(style.Width(style.Fill), style.Height(150))
	} else {
		column.Style(style.Width(280), style.Height(style.Fill))
	}
	column.Children(func() {
		sectionLabel("请求")
		ui.List(p.Snapshots, func(snap models.RequestSnapshot) string { return snap.ID }, func(snap models.RequestSnapshot, r ui.ListRow) {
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
					if p.OnSelect != nil {
						p.OnSelect(index)
					}
				})
			})
		}).RowLabel(func(snap models.RequestSnapshot) string {
			return snap.CreatedAt.Format("01-02 15:04") + " " + snap.ModelID
		}).Scrollbars(false).Style(style.Grow(1))
	})
}

func promptDetail(p Props, snap models.RequestSnapshot, narrow bool) {
	c := ui.Current()
	width := p.ContentWidth
	if !narrow {
		// The list keeps its 280 DIP index and one gutter; the detail takes the rest of
		// the band and stops at a readable measure.
		width -= 280 + design.Space4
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
		style.Padding(design.Space5),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Text(snap.ModelID).Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600))
		ui.Textf("创建于 %s · 上下文窗口 %d token · 输出预留 %d token",
			snap.CreatedAt.Format("2006-01-02 15:04"), snap.ModelContextWindowTokens, snap.OutputReserveTokens).Style(
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			style.FontSize(design.TypeCaptionSize),
			style.FontFeatures("tnum"),
		)
		if len(snap.SourceIDs) > 0 {
			sources := make([]string, 0, len(snap.SourceIDs))
			for _, source := range snap.SourceIDs {
				sources = append(sources, promptSourceLabel(source))
			}
			ui.Text("来源："+strings.Join(sources, " · ")).Style(
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.FontSize(design.TypeCaptionSize),
			)
		}
		if snap.OmittedHistoryMessages > 0 {
			ui.Textf("为了放进上下文，省略了 %d 条历史消息", snap.OmittedHistoryMessages).Style(
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Warning })),
				style.FontSize(design.TypeCaptionSize),
			)
		}
		ui.Row().Style(style.Gap(design.Space3), style.Align(style.Center)).Children(func() {
			kit.TextAction("删除这条").OnClick(func() {
				if p.OnDelete != nil {
					p.OnDelete(snap.ID)
				}
			})
			kit.TextAction("清空记录").OnClick(func() {
				if p.OnClear != nil {
					p.OnClear()
				}
			})
		})
		kit.HairlineRule()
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
			ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, design.Space2, 0)).Children(func() {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(design.Space3, design.Space3),
					style.Gap(design.Space2),
					style.Radius(design.RadiusControl),
					kit.DeskStyle(c, func(p design.Palette) style.Attr {
						return style.Of(
							style.Background(p.Sheet),
							style.BorderWidth(1),
							style.BorderColor(p.Rule),
						)
					}),
				).Children(func() {
					ui.Textf("%d · %s", i+1, role).Style(
						style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
						style.FontSize(design.TypeCaptionSize),
						style.FontWeight(600),
					)
					ui.Text(message.Content).Style(style.FontSize(design.TypeSmallSize), style.LineHeight(design.TypeSmallLine))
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

// libraryEntry describes one row in the snapshot index. Title and Detail are
// the two lines; SelectedFunc answers whether the row is the active snapshot.
type libraryEntry struct {
	Label        string
	Title        string
	Detail       string
	Warning      bool
	Selected     bool
	SelectedFunc func() bool
}

// libraryRow draws one selectable row of the snapshot index. Selection is a
// neutral fill instead of an accent edge, so the accent stays with actions.
func libraryRow(entry libraryEntry) ui.Element {
	c := ui.Current()
	selected := func() bool { return entry.Selected }
	if entry.SelectedFunc != nil {
		selected = entry.SelectedFunc
	}
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space2),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Radius(design.RadiusControl),
		kit.MotionHover,
	}
	rowStyle = append(rowStyle, style.Dynamic(func() style.Attr {
		p := design.For(c.Theme())
		if selected() {
			return style.Background(p.Selected)
		}
		return style.Hover(style.Background(p.Hover))
	}))
	outer := ui.Row().Style(rowStyle...)
	var button ui.Element
	outer.Children(func() {
		button = kit.Clickable().Label(entry.Label).Style(
			style.Grow(1),
			style.MinWidth(0),
			style.Padding(0),
			style.Align(style.Center),
			style.Radius(design.RadiusTight),
			style.Pressed(style.Scale(0.99)),
			kit.MotionSurface,
		).AccessSelected(selected)
		button.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
				ui.Text(entry.Title).Style(style.FontSize(design.TypeUISize), style.FontWeight(600), style.MaxLines(1))
				if entry.Detail != "" {
					ui.Text(entry.Detail).Style(
						style.FontSize(design.TypeCaptionSize),
						style.MaxLines(1),
						style.FontFeatures("tnum"),
						kit.DeskStyle(c, func(p design.Palette) style.Attr {
							color := p.InkMuted
							if entry.Warning {
								color = p.Warning
							}
							return style.TextColor(color)
						}),
					)
				}
			})
		})
	})
	return button
}
