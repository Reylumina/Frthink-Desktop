package sidebarview

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/taskrun"
	"frthink/internal/design"
	"frthink/internal/kit"
)

const taskPopoverMaxListHeight = 320

// TasksProps describes the sidebar background task indicator wiring.
type TasksProps struct {
	Rev             *ui.Signal[uint64]
	Load            func() taskrun.Summary
	Narrow          bool
	Open            *ui.Signal[bool]
	MotionPress     style.Attr
	OnCancel        func(kind taskrun.Kind, run uint64)
	OnClearFinished func()
}

type taskIndicator struct {
	label    string
	dotColor func(design.Palette) style.Color
	textAttr style.Attr
	muted    bool
}

// TaskSummaryLabel returns the compact badge text for the sidebar indicator.
// It returns an empty string when there are no tasks to show.
func TaskSummaryLabel(s taskrun.Summary) string {
	if len(s.Entries) == 0 {
		return ""
	}
	if s.Active > 0 {
		return "后台任务 " + strconv.Itoa(s.Active)
	}
	if s.Failed > 0 {
		return "任务异常 " + strconv.Itoa(s.Failed)
	}
	return "后台任务"
}

// TaskStatusLabel converts a taskrun status to a short localized label.
func TaskStatusLabel(status taskrun.Status) string {
	switch status {
	case taskrun.StatusRunning:
		return "进行中"
	case taskrun.StatusCompleted:
		return "已完成"
	case taskrun.StatusFailed:
		return "失败"
	case taskrun.StatusCanceled:
		return "已取消"
	default:
		return "空闲"
	}
}

func taskStatusTone(status taskrun.Status) kit.StatusTone {
	switch status {
	case taskrun.StatusRunning:
		return kit.StatusActive
	case taskrun.StatusCompleted:
		return kit.StatusSuccess
	case taskrun.StatusFailed:
		return kit.StatusDanger
	default:
		return kit.StatusNeutral
	}
}

func resolveIndicator(s taskrun.Summary) taskIndicator {
	label := TaskSummaryLabel(s)
	switch {
	case label == "":
		return taskIndicator{
			label:    "后台任务",
			dotColor: func(pal design.Palette) style.Color { return pal.InkTertiary },
			textAttr: kit.TextTertiary(),
			muted:    true,
		}
	case s.Failed > 0:
		return taskIndicator{
			label:    label,
			dotColor: func(pal design.Palette) style.Color { return pal.Danger },
			textAttr: kit.TextDanger(),
		}
	case s.Active > 0:
		return taskIndicator{
			label:    label,
			dotColor: func(pal design.Palette) style.Color { return pal.Accent },
			textAttr: kit.TextAccent(),
		}
	default:
		return taskIndicator{
			label:    label,
			dotColor: func(pal design.Palette) style.Color { return pal.InkMuted },
			textAttr: kit.TextMuted(),
		}
	}
}

func loadSummary(p TasksProps) taskrun.Summary {
	if p.Rev != nil {
		p.Rev.Get()
	}
	if p.Load == nil {
		return taskrun.Summary{}
	}
	return p.Load()
}

// RenderTasks draws a quiet background task badge with a lightweight popover
// listing recent task entries. The anchor and popover shell mount once; only
// the inner indicator and list re-evaluate when Rev advances.
func RenderTasks(p TasksProps) {
	open := p.Open
	if open == nil {
		open = ui.NewSignal(false)
	}
	c := ui.Current()
	anchor := kit.Clickable().Label("后台任务").Tooltip("后台任务").Style(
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
		ui.Dynamic(func() {
			ind := resolveIndicator(loadSummary(p))
			row := ui.Row().Style(style.Align(style.Center), style.Gap(design.Space2))
			if !p.Narrow {
				row.Style(style.Width(style.Fill), style.Justify(style.Start))
			}
			if ind.muted {
				row.Style(style.Opacity(0.72))
			}
			row.Children(func() {
				ui.Box().Style(
					style.Width(7),
					style.Height(7),
					style.Radius(999),
					style.Background(kit.DeskColor(c, ind.dotColor)),
				)
				if !p.Narrow {
					ui.Text(ind.label).Style(
						style.FontSize(design.TypeCaptionSize),
						style.FontWeight(500),
						ind.textAttr,
						style.MaxLines(1),
						style.Grow(1),
					)
				}
			})
		})
	})
	anchor.OnClick(func() {
		open.Set(!open.Peek())
	})
	kit.PopoverBase(anchor, open, func(panel ui.Element) {
		panel = kit.StylePopover(panel, 300, design.Space3)
		panel.Children(func() {
			ui.Dynamic(func() {
				renderTaskPopoverBody(loadSummary(p), p.OnCancel, p.OnClearFinished)
			})
		})
	})
}

func renderTaskPopoverBody(summary taskrun.Summary, onCancel func(kind taskrun.Kind, run uint64), onClearFinished func()) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("后台任务").Style(
				style.FontSize(design.TypeUISize),
				style.FontWeight(600),
				kit.TextInk(),
				style.Grow(1),
			)
			if summary.Finished > 0 {
				kit.TextAction("清空已完成").OnClick(func() {
					if onClearFinished != nil {
						onClearFinished()
					}
				})
			}
		})
		kit.HairlineRule()
		if len(summary.Entries) == 0 {
			ui.Text("暂无后台任务").Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextTertiary(),
				style.Padding(design.Space2, 0),
			)
			return
		}
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(
			style.Width(style.Fill),
			style.MaxHeight(taskPopoverMaxListHeight),
		).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				for _, entry := range summary.Entries {
					renderTaskRow(entry, onCancel)
				}
			})
		})
	})
}

func renderTaskRow(entry taskrun.Entry, onCancel func(kind taskrun.Kind, run uint64)) {
	title := entry.Label
	if title == "" {
		title = string(entry.Kind)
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
			if entry.Total > 0 {
				ui.Text(fmt.Sprintf("%d/%d", entry.Done, entry.Total)).Style(
					style.FontSize(design.TypeCaptionSize),
					kit.TextTertiary(),
				)
			}
			kit.StatusBadge(TaskStatusLabel(entry.Status), taskStatusTone(entry.Status))
			if entry.Status == taskrun.StatusRunning && entry.CanCancel {
				kit.TextAction("停止").Label("停止" + title).OnClick(func() {
					if onCancel != nil {
						onCancel(entry.Kind, entry.Run)
					}
				})
			}
		})
		detail := entry.Err
		if detail == "" {
			detail = entry.Message
		}
		if detail == "" {
			detail = entry.Stage
		}
		if detail != "" {
			attr := kit.TextTertiary()
			if entry.Err != "" {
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
