package app

import (
	"fmt"
	"sort"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/narrative"
)

// The right column of the writing desk holds the standing context of a session:
// the plot map, the materials that go into the prompt, and the request log. On
// iOS each of those is a separate sheet, because a phone shows one thing at a
// time; a desktop window is wide enough to keep one of them open while the
// author writes, so they are tabs of one column instead of three destinations.
const (
	inspectorTabPlot     = "剧情"
	inspectorTabMaterial = "资料"
	inspectorTabPrompt   = "提示词"
)

func (a *App) writerInspector(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	// One hairline owns the boundary between the conversation and the column.
	// It belongs to the column, so it runs the full height of the pane and
	// stops at the window edges instead of wrapping around the transcript.
	ui.Column(c).FillHeight().Background(theme.Surface).
		BorderWidth(0, 0, 0, 1).BorderColor(p.Rule).Children(func() {
		a.inspectorHeader(c)
		divider(c)
		switch a.inspectorTab {
		case inspectorTabMaterial:
			a.materialsRail(c, s)
		case inspectorTabPrompt:
			a.promptRail(c, s)
		default:
			a.storyInspector(c, s)
		}
	})
}

// inspectorHeader names the column and switches its page. The tabs are pills
// rather than an underline set, so the column reads as one surface with three
// faces instead of three stacked bars.
func (a *App) inspectorHeader(c *ui.Context) {
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().Height(ControlHeightTall).Padding(0, Space3).Gap(Space1).
		AlignItems(ui.Center).Children(func() {
		for _, tab := range []string{inspectorTabPlot, inspectorTabMaterial, inspectorTabPrompt} {
			active := a.inspectorTab == tab
			// The accessible name names the column as well as the page: the writer
			// header carries a 资料 menu of its own, and two controls answering to
			// one label make a click and a screen reader ambiguous.
			button := clickableBase(c).Label("信息栏 · "+tab).Role(ui.RoleTab).AccessSelected(active).
				Height(ControlHeightSmall).Padding(0, Space2).Radius(RadiusTight).
				Background(ui.Transparent).Border(0, ui.Transparent).Transition(motionHover)
			if active {
				button.Background(p.Selected)
			} else if button.Hovered() {
				button.Background(p.Hover)
			}
			button.Children(func() {
				color, weight := p.InkMuted, 400
				if active {
					color, weight = p.Ink, 600
				}
				ui.Text(c, tab).FontSize(TypeSmallSize).FontWeight(weight).TextColor(color)
			})
			if button.Clicked() && !active {
				a.inspectorTab = tab
				a.Invalidate()
			}
		}
		ui.Spacer(c).Grow(1)
		if iconButton(c, iconChevronRight, "隐藏信息栏").Clicked() {
			a.inspectorHidden = true
			a.Invalidate()
		}
	})
}

// storyInspector is a compact map of the plot graph: one row per node, drawn
// as a tree with the same branch glyphs a file tree uses, because a force
// layout in a 320 DIP column is unreadable at a glance.
func (a *App) storyInspector(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	ui.Column(c).Grow(1).MinHeight(0).Padding(Space2, Space4).Gap(Space2).Children(func() {
		if s.NarrativeGraphError != "" {
			ui.Text(c, s.NarrativeGraphError).FontSize(TypeCaptionSize).TextColor(p.Danger).MaxLines(2)
		}
		rows := plotTreeRows(s.NarrativeGraph)
		if len(rows) == 0 {
			ui.Column(c).Grow(1).Center().Padding(Space4).Gap(Space1).Children(func() {
				ui.Text(c, "还没有剧情节点").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.InkMuted)
				ui.Text(c, "在「世界 · 剧情线」里开始记录。").
					FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
			})
			return
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d 个节点", len(rows))).
				FontSize(TypeCaptionSize).TextColor(p.InkMuted).FontFeatures("tnum").Grow(1)
			if textAction(c, "打开剧情线").Clicked() {
				a.router.Push("/narrative/" + s.Project.ID)
			}
		})
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
			ui.Column(c).Gap(Space1).Children(func() {
				for _, row := range rows {
					a.plotTreeRow(c, row)
				}
			})
		})
	})
}

type plotRow struct {
	node   narrative.PlotNode
	prefix string
	head   bool
}

// plotTreeRows walks the graph depth first, children in creation order, and
// records the connector prefix for each row. Nodes unreachable from the root
// (an imported or damaged graph) are still shown, in their own tree.
func plotTreeRows(graph narrative.StoryGraph) []plotRow {
	if len(graph.Nodes) == 0 {
		return nil
	}
	children := make(map[string][]string)
	for id, node := range graph.Nodes {
		for _, parent := range node.AllParentIDs() {
			if _, ok := graph.Nodes[parent]; ok {
				children[parent] = append(children[parent], id)
			}
		}
	}
	for parent := range children {
		sort.SliceStable(children[parent], func(i, j int) bool {
			left, right := graph.Nodes[children[parent][i]], graph.Nodes[children[parent][j]]
			if order := left.CreatedAt.Time.Compare(right.CreatedAt.Time); order != 0 {
				return order < 0
			}
			return left.ID < right.ID
		})
	}
	visited := make(map[string]bool, len(graph.Nodes))
	rows := make([]plotRow, 0, len(graph.Nodes))
	var walk func(id, prefix string, last bool)
	walk = func(id, prefix string, last bool) {
		if visited[id] {
			return
		}
		visited[id] = true
		node, ok := graph.Nodes[id]
		if !ok {
			return
		}
		connector := "├─ "
		childPrefix := prefix + "│  "
		if last {
			connector = "└─ "
			childPrefix = prefix + "   "
		}
		rows = append(rows, plotRow{node: node, prefix: prefix + connector, head: id == graph.HeadNodeID})
		for i, child := range children[id] {
			walk(child, childPrefix, i == len(children[id])-1)
		}
	}
	root := graph.RootNodeID
	if _, ok := graph.Nodes[root]; !ok {
		root = ""
	}
	if root != "" {
		walk(root, "", true)
	}
	for id := range graph.Nodes {
		if !visited[id] {
			walk(id, "", true)
		}
	}
	return rows
}

func (a *App) plotTreeRow(c *ui.Context, row plotRow) {
	p := deskPalette(c.Theme())
	outer := ui.Row(c).FillWidth().Gap(Space1).AlignItems(ui.Start).Padding(Space1, 0).
		Radius(RadiusTight)
	outer.Children(func() {
		ui.Text(c, row.prefix).FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, row.node.BranchLabel).FontSize(TypeCaptionSize).FontWeight(600).
					TextColor(p.Ink).MaxLines(1)
				if row.head {
					ui.Text(c, "当前").FontSize(TypeCaptionSize).TextColor(p.Success)
				}
			})
			ui.Text(c, row.node.Summary).FontSize(TypeCaptionSize).TextColor(p.InkMuted).
				MaxLines(2).LineHeight(TypeCaptionLine)
		})
	})
}
