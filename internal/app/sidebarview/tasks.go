package sidebarview

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// TaskItem is a plain view-model snapshot for one background task entry.
type TaskItem struct {
	Kind    string
	Label   string
	Status  string
	Stage   string
	Done    int
	Total   int
	Message string
	Err     string
}

// TasksProps describes the sidebar background task indicator state.
type TasksProps struct {
	Items       []TaskItem
	ActiveCount int
	FailedCount int
	Narrow      bool
	Open        *ui.Signal[bool]
	MotionPress style.Attr
}

// TaskSummaryLabel returns the compact badge text for the sidebar indicator.
// It returns an empty string when there are no tasks to show.
func TaskSummaryLabel(p TasksProps) string {
	if len(p.Items) == 0 {
		return ""
	}
	if p.ActiveCount > 0 {
		return "后台任务 " + strconv.Itoa(p.ActiveCount)
	}
	if p.FailedCount > 0 {
		return "任务异常 " + strconv.Itoa(p.FailedCount)
	}
	return "后台任务"
}

// TaskStatusLabel converts a taskrun status string to a short localized label.
func TaskStatusLabel(status string) string {
	switch status {
	case "running":
		return "进行中"
	case "completed":
		return "已完成"
	case "failed":
		return "失败"
	case "canceled":
		return "已取消"
	default:
		return "空闲"
	}
}

func taskStatusTone(status string) kit.StatusTone {
	switch status {
	case "running":
		return kit.StatusActive
	case "completed":
		return kit.StatusSuccess
	case "failed":
		return kit.StatusDanger
	default:
		return kit.StatusNeutral
	}
}

// RenderTasks draws a quiet background task badge with a lightweight popover
// listing recent task entries. Nothing is rendered when no tasks exist.
func RenderTasks(p TasksProps) {
	label := TaskSummaryLabel(p)
	if label == "" {
		return
	}
	open := p.Open
	if open == nil {
		open = ui.NewSignal(false)
	}
	c := ui.Current()
	dotColor := func(pal design.Palette) style.Color {
		switch {
		case p.FailedCount > 0:
			return pal.Danger
		case p.ActiveCount > 0:
			return pal.Accent
		default:
			return pal.InkMuted
		}
	}
	anchor := kit.Clickable().Label(label).Tooltip(label).Style(
		style.Radius(design.RadiusControl),
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			return style.Hover(style.Background(pal.Hover))
		}),
		style.Pressed(style.Scale(0.985)),
		p.MotionPress,
	)
	if p.Narrow {
		anchor.Style(
			style.Width(44),
			style.Height(32),
			style.Align(style.Center),
			style.Justify(style.Center),
		)
	} else {
		anchor.Style(
			style.Width(style.Fill),
			style.Height(30),
			style.Padding(0, design.Space3),
			style.Gap(design.Space2),
			style.Justify(style.Start),
			style.Align(style.Center),
		)
	}
	anchor.Children(func() {
		ui.Box().Style(
			style.Width(7),
			style.Height(7),
			style.Radius(999),
			style.Background(kit.DeskColor(c, dotColor)),
		)
		if !p.Narrow {
			textAttr := kit.TextMuted()
			if p.FailedCount > 0 {
				textAttr = kit.TextDanger()
			} else if p.ActiveCount > 0 {
				textAttr = kit.TextAccent()
			}
			ui.Text(label).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(500),
				textAttr,
				style.MaxLines(1),
				style.Grow(1),
			)
		}
	})
	anchor.OnClick(func() {
		open.Set(!open.Peek())
	})
	kit.PopoverBase(anchor, open, func(panel ui.Element) {
		panel = kit.StylePopover(panel, 280, design.Space3)
		panel.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				ui.Text("后台任务").Style(
					style.FontSize(design.TypeUISize),
					style.FontWeight(600),
					kit.TextInk(),
				)
				kit.HairlineRule()
				for _, item := range p.Items {
					renderTaskRow(item)
				}
			})
		})
	})
}

func renderTaskRow(item TaskItem) {
	title := item.Label
	if title == "" {
		title = item.Kind
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text(title).Style(
				style.FontSize(design.TypeUISize),
				style.FontWeight(500),
				kit.TextInk(),
				style.MaxLines(1),
				style.Grow(1),
			)
			if item.Total > 0 {
				ui.Text(fmt.Sprintf("%d/%d", item.Done, item.Total)).Style(
					style.FontSize(design.TypeCaptionSize),
					kit.TextTertiary(),
				)
			}
			kit.StatusBadge(TaskStatusLabel(item.Status), taskStatusTone(item.Status))
		})
		detail := item.Err
		if detail == "" {
			detail = item.Message
		}
		if detail == "" {
			detail = item.Stage
		}
		if detail != "" {
			attr := kit.TextTertiary()
			if item.Err != "" {
				attr = kit.TextDanger()
			}
			ui.Text(detail).Style(
				style.FontSize(design.TypeCaptionSize),
				attr,
				style.MaxLines(2),
			)
		}
	})
}
