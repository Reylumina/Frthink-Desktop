package writerview

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// MaterialsProps configures the writing materials popover.
type MaterialsProps struct {
	BodyChars          int
	Chapters           int
	Characters         int
	Events             int
	WorldbookEntries   int
	LocalDocs          int
	HasSource          bool
	SourceChars        int
	StyleTemplate      string
	HasLongTermRules   bool
	ControlsRev        *ui.Signal[uint64]
	BodyRange          func() string
	ContinuationAnchor func() string
	SnapshotCount      int
	OnClose            func()
	OnOpenPrompts      func()
}

// MaterialsPanel renders the active writing materials, context injection, and
// continuation control summary popover.
func MaterialsPanel(panel ui.Element, props MaterialsProps) {
	panel = kit.StylePopover(panel, 300, design.Space3)
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("写作资料").Style(style.FontSize(design.TypeSmallSize), style.FontWeight(600), style.Grow(1))
				kit.TextAction("收起").OnClick(func() {
					if props.OnClose != nil {
						props.OnClose()
					}
				})
			})

			materialSection("当前书稿")
			materialRow("正文", fmt.Sprintf("%s 字", textutil.FormatCount(props.BodyChars)))
			materialRow("章节", fmt.Sprintf("%d 章", props.Chapters))
			materialRow("人物卡", fmt.Sprintf("%d 张", props.Characters))
			materialRow("事件卡", fmt.Sprintf("%d 张", props.Events))
			materialRow("世界书", fmt.Sprintf("%d 条", props.WorldbookEntries))
			materialRow("本地资料", fmt.Sprintf("%d 份", props.LocalDocs))
			sourceValue := "未导入"
			if props.HasSource {
				sourceValue = fmt.Sprintf("%s 字", textutil.FormatCount(props.SourceChars))
			}
			materialRow("原文", sourceValue)

			kit.HairlineRule()

			materialSection("注入上下文")
			stylePreview := "未填写"
			if trimmed := strings.TrimSpace(props.StyleTemplate); trimmed != "" {
				stylePreview = textutil.Preview(trimmed, 28)
			}
			materialRow("仿写模板", stylePreview)
			rulesValue := "未填写"
			if props.HasLongTermRules {
				rulesValue = "已配置"
			}
			materialRow("长期规则", rulesValue)

			kit.HairlineRule()

			materialSection("续写控制")
			ui.Dynamic(func() {
				if props.ControlsRev != nil {
					props.ControlsRev.Get()
				}
				var rangeLabel, anchorLabel string
				if props.BodyRange != nil {
					rangeLabel = props.BodyRange()
				}
				if props.ContinuationAnchor != nil {
					anchorLabel = props.ContinuationAnchor()
				}
				materialRow("正文发送范围", rangeLabel)
				materialRow("续写锚点", anchorLabel)
			})
			snapLabel := "暂无记录"
			if props.SnapshotCount > 0 {
				snapLabel = fmt.Sprintf("%d 条记录", props.SnapshotCount)
			}
			materialLink("提示词回看", snapLabel, func() {
				if props.OnClose != nil {
					props.OnClose()
				}
				if props.OnOpenPrompts != nil {
					props.OnOpenPrompts()
				}
			})
		})
	})
}

func materialSection(label string) {
	c := ui.Current()
	ui.Text(label).Style(
		style.FontSize(design.TypeMicroSize),
		style.Padding(design.Space1, 0, 0, 0),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
}

func materialRow(label, value string) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.MinHeight(24),
		style.Padding(2, 0),
		style.Gap(design.Space3),
		style.Align(style.Center),
	).Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeMicroSize),
			style.MaxLines(1),
			style.NoShrink(true),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
		ui.Text(value).Style(
			style.FontSize(design.TypeCaptionSize),
			style.MaxLines(1),
			style.Grow(1),
			style.MinWidth(0),
			style.TextAlign(style.End),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
		)
	})
}

// materialLink opens a secondary writing materials page from the writer popover.
func materialLink(label, value string, action func()) {
	c := ui.Current()
	row := kit.Clickable().Label(label).Style(
		style.Width(style.Fill),
		style.Padding(design.Space1, 0),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Radius(design.RadiusTight),
		kit.MotionHover,
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}),
	)
	row.Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeMicroSize),
			style.MaxLines(1),
			style.NoShrink(true),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
		ui.Text(value).Style(
			style.FontSize(design.TypeCaptionSize),
			style.MaxLines(1),
			style.Grow(1),
			style.MinWidth(0),
			style.TextAlign(style.End),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
		)
		ui.Icon(kit.IconChevronRight).Style(
			style.Width(12),
			style.Height(12),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
	})
	row.OnClick(func() {
		if action != nil {
			action()
		}
	})
}

// MoreMenuProps configures the writer header overflow menu popover.
type MoreMenuProps struct {
	ControlsRev    *ui.Signal[uint64]
	AgentMode      func() bool
	CanUndo        func() bool
	CanRedo        func() bool
	Streaming      bool
	OnClose        func()
	OnPrompts      func()
	OnToggleAgent  func()
	OnUndo         func()
	OnRedo         func()
	OnClearChat    func()
	OnExport       func()
	OnCloseProject func()
}

// MorePanel holds the low-frequency header actions on compact windows.
// The primary actions (body controls, POV, rewrite, story choices) stay in the
// header so a PC user does not need a menu for the current task.
func MorePanel(panel ui.Element, props MoreMenuProps) {
	// The items name themselves, so the panel needs no heading: the widest
	// label plus the row's own inset is the width, not a title's column.
	panel = kit.StylePopover(panel, 132, design.Space2)
	panel.Children(func() {
		ui.Dynamic(func() {
			if props.ControlsRev != nil {
				props.ControlsRev.Get()
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
				item := func(label string, fn func()) {
					kit.TextAction(label).Style(
						style.Width(style.Fill),
						style.Height(design.ControlHeight),
						style.FontSize(design.TypeSmallSize),
					).OnClick(func() {
						if props.OnClose != nil {
							props.OnClose()
						}
						if fn != nil {
							fn()
						}
					})
				}
				item("提示词回看", props.OnPrompts)
				agentLabel := "写作 Agent：关闭"
				if props.AgentMode != nil && props.AgentMode() {
					agentLabel = "写作 Agent：开启"
				}
				item(agentLabel, props.OnToggleAgent)
				kit.HairlineRule()
				if props.CanUndo != nil && props.CanUndo() {
					item("撤销插入", props.OnUndo)
				}
				if props.CanRedo != nil && props.CanRedo() {
					item("重做插入", props.OnRedo)
				}
				kit.TextAction("清空聊天记录").Style(
					style.Width(style.Fill),
					style.Height(design.ControlHeight),
					style.FontSize(design.TypeSmallSize),
				).Disabled(props.Streaming).OnClick(func() {
					if props.OnClose != nil {
						props.OnClose()
					}
					if props.OnClearChat != nil {
						props.OnClearChat()
					}
				})
				item("导出书项目", props.OnExport)
				item("关闭书项目", props.OnCloseProject)
			})
		})
	})
}
