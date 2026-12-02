package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

var narrativeFactAttributes = []string{"地点", "随身物", "状态", "关系", "设定", "目标", "性格", "处境"}

var narrativeFactKeys = map[string]string{
	"地点":  "location",
	"随身物": "possession",
	"状态":  "condition",
	"关系":  "relation",
	"设定":  "lore",
	"目标":  "goal",
	"性格":  "personality",
	"处境":  "status",
}

func narrativeFactKey(label string) string {
	if key, ok := narrativeFactKeys[label]; ok {
		return key
	}
	return label
}

func narrativeFactLabel(attribute string) string {
	for label, key := range narrativeFactKeys {
		if key == attribute {
			return label
		}
	}
	return attribute
}

// narrativePage is the manual narrative workspace. It edits the deterministic
// state directly; LLM extraction and the story graph are separate layers.
func (a *App) narrativePage(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开书项目…").TextColor(c.Theme().TextMuted)
		})
		return
	}
	s.Sync(a)
	pages := sortedEntityPages(s.NarrativeState)
	if a.narrativeEntity < 0 || a.narrativeEntity >= len(pages) {
		a.narrativeEntity = 0
	}
	theme := c.Theme()
	p := deskPalette(theme)

	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Background(theme.Background).Children(func() {
			ui.Row(c).Width(a.contentWidth(c)).AlignSelf(ui.Center).Padding(Space6, 0, Space4, 0).Gap(Space3).
				AlignItems(ui.Center).Children(func() {
				pageTitle(c, "剧情线")
				statusPillIn(c, fmt.Sprintf("%d 个节点", len(s.NarrativeGraph.Nodes)), p.InkMuted)
				ui.Spacer(c).Grow(1)
				// Leaving the page is a ghost action: it reads as an exit, not as one of the
				// three things this page is for.
				back := clickableBase(c).Label("返回创作").Height(ControlHeight).Padding(0, Space2).
					Gap(Space1).Radius(RadiusControl).Transition(motionHover)
				if back.Hovered() {
					back.Background(p.Hover)
				}
				back.Children(func() {
					ui.Icon(c, iconArrow).Size(15, 15).TextColor(p.InkMuted)
					ui.Text(c, "返回创作").FontSize(TypeUISize).TextColor(p.InkMuted)
				})
				if back.Clicked() {
					a.router.Push("/write/" + s.Project.ID)
				}
			})
		})
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
			ui.Column(c).Padding(Space6, 0).Width(a.contentWidth(c)).AlignSelf(ui.Center).Children(func() {
				a.narrativeCard(c, s, pages)
			})
		})
	})
}

// narrativeSection embeds the narrative workspace in the world page, so the story
// graph is reached from the book it belongs to rather than from the rail.
func (a *App) narrativeSection(c *ui.Context, s *Session) {
	pages := sortedEntityPages(s.NarrativeState)
	if a.narrativeEntity < 0 || a.narrativeEntity >= len(pages) {
		a.narrativeEntity = 0
	}
	ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
		ui.Column(c).Padding(Space6, 0).Width(a.contentWidth(c)).AlignSelf(ui.Center).Children(func() {
			a.narrativeCard(c, s, pages)
		})
	})
}

func (a *App) narrativeCard(c *ui.Context, s *Session, pages []narrative.EntityPage) {
	p := deskPalette(c.Theme())
	ui.Column(c).Gap(Space5).Children(func() {
		if s.NarrativeError != "" {
			ui.Text(c, "剧情线读取失败，编辑已停止："+s.NarrativeError).TextColor(p.Danger).FontSize(TypeCaptionSize)
		}
		if s.NarrativeGraphError != "" {
			ui.Text(c, "剧情线读取失败，编辑已停止："+s.NarrativeGraphError).TextColor(p.Danger).FontSize(TypeCaptionSize)
		}
		// One card per module, so a writer can find the panel they want by its shape before
		// reading it. The order runs from writing into the book to reviewing it, and the
		// state a module reports sits beside its title rather than in the body.
		modules := []struct {
			head moduleHead
			body func()
		}{
			{moduleHead{Title: "写作规则", Hint: "逐字保留，后面的改动不能覆盖它。"},
				func() { a.narrativeDirectives(c, s) }},
			{moduleHead{Title: "从正文续记", Hint: "只看正文尾部，只记已经发生的事。",
				Actions: func() { providerBadge(c, a.activeProviderLabel()) }},
				func() { a.narrativeExtraction(c, s) }},
			{moduleHead{Title: "词条与事实"},
				func() { a.narrativeEntities(c, s, pages) }},
			{moduleHead{Title: "伏笔", Hint: "埋下的事触发后才进入剧情。"},
				func() { a.narrativeThreads(c, s) }},
			{moduleHead{Title: "关键事件", State: narrative.FormatEpisodicEventCount(s.NarrativeState.SortedEpisodicEvents())},
				func() { a.narrativeEvents(c, s) }},
			{moduleHead{Title: "一致性审校", Hint: "按需核对末尾正文与设定、伏笔、早期段落。"},
				func() { a.narrativeConsistency(c, s) }},
			{moduleHead{Title: "分支", Hint: "每次改动留一个节点，切回旧节点即回到那条分支。"},
				func() { a.narrativeGraph(c, s) }},
			{moduleHead{Title: "长篇记忆"},
				func() { a.narrativePyramid(c, s) }},
		}
		for _, module := range modules {
			moduleCard(c, module.head, module.body)
		}
		if len(s.NarrativeState.ConflictWarnings) > 0 {
			moduleCard(c, moduleHead{Title: "需要留意"}, func() { a.narrativeWarnings(c, s) })
		}
	})
}

func (a *App) narrativeDirectives(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Row(c).Gap(Space2).Children(func() {
		ui.TextInput(c, &a.narrativeDirective).Placeholder("例如：禁止现代网络流行语").Grow(1)
		if quietButton(c, "添加写作规则").Clicked() {
			rule := strings.TrimSpace(a.narrativeDirective)
			if rule != "" {
				s.ApplyNarrative(a, narrative.PlotNodeDelta{
					DirectiveAdds: []narrative.AuthorDirective{{
						ID: models.NewID(), VerbatimRule: rule, Scope: narrative.GlobalScope(),
						Status: narrative.DirectiveActive, CreatedAt: models.Now(), UpdatedAt: models.Now(),
					}},
				})
				a.narrativeDirective = ""
			}
		}
	})
	active := s.NarrativeState.DirectiveLedger.ActiveDirectives("", "", nil)
	if len(active) == 0 {
		ui.Text(c, "暂无生效中的写作规则。").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
	}
	for _, directive := range active {
		row := ui.Row(c).FillWidth().Height(32).Gap(Space2).AlignItems(ui.Center).
			Padding(0, Space1).Radius(RadiusTight).Transition(motionHover)
		if row.Hovered() {
			row.Background(p.Hover)
		}
		row.Children(func() {
			ui.Text(c, directive.VerbatimRule).Grow(1)
			// 停用 waits for the pointer: the rule itself is the content of the row, and a
			// standing red link beside every rule turns the list into a settings screen.
			stop := clickableBase(c).Label("停用").Height(24).Padding(0, Space2).Radius(RadiusTight).
				Transition(motionHover)
			color := p.InkTertiary
			if row.Hovered() {
				color = p.InkMuted
				stop.Background(p.Pressed)
			}
			stop.Children(func() {
				ui.Text(c, "停用").FontSize(TypeCaptionSize).TextColor(color)
			})
			if stop.Clicked() {
				s.ApplyNarrative(a, narrative.PlotNodeDelta{
					DirectiveSupersedes: []narrative.DirectiveSupersede{{TargetID: directive.ID}},
				})
			}
		})
	}
}

func (a *App) narrativeThreads(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Row(c).Gap(Space2).Children(func() {
		ui.TextInput(c, &a.narrativeThreadGoal).Placeholder("伏笔内容（如：交出地窖铜匙）").Grow(1)
		if quietButton(c, "新建伏笔").Clicked() {
			goal := strings.TrimSpace(a.narrativeThreadGoal)
			if goal != "" {
				s.ApplyNarrative(a, narrative.PlotNodeDelta{
					ThreadEvents: []narrative.ProspectiveThreadEvent{{
						ID: models.NewID(), ThreadID: models.NewID(), Kind: narrative.ThreadPlant,
						Goal: &goal, Authority: narrative.AuthorityAuthor, NodeID: "manual",
						CreatedAt: models.Now(),
					}},
				})
				a.narrativeThreadGoal = ""
			}
		}
	})
	threads := sortedThreads(s.NarrativeState)
	if len(threads) == 0 {
		ui.Text(c, "还没有伏笔。").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
	}
	for i, thread := range threads {
		if i > 0 {
			ui.Box(c).FillWidth().Height(1).Background(p.Rule)
		}
		// Rows sit on the card and are separated by a hairline, not boxed in a grey panel of
		// their own: a fill inside a card is the nested frame this page is meant to lose.
		ui.Column(c).FillWidth().Padding(Space2, 0).Gap(Space1).Children(func() {
			ui.Row(c).Gap(Space2).Children(func() {
				ui.Text(c, thread.Goal).Grow(1)
				ui.Text(c, threadStateLabel(thread.State)).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
			})
			ui.Row(c).Gap(Space2).Children(func() {
				if thread.State == narrative.ThreadPending {
					if textAction(c, "就绪").Clicked() {
						a.transitionThread(s, thread.ID, narrative.ThreadPromoteReady)
					}
				}
				if thread.State == narrative.ThreadPending || thread.State == narrative.ThreadReady {
					if textAction(c, "入场").Clicked() {
						a.transitionThread(s, thread.ID, narrative.ThreadMarkEnacted)
					}
				}
				if thread.State == narrative.ThreadEnacted {
					if textAction(c, "完成").Clicked() {
						a.transitionThread(s, thread.ID, narrative.ThreadMarkSatisfied)
					}
				}
				if !thread.State.IsTerminal() {
					if textAction(c, "作废").Clicked() {
						a.transitionThread(s, thread.ID, narrative.ThreadInvalidate)
					}
				}
			})
		})
	}
}

func (a *App) transitionThread(s *Session, threadID string, kind narrative.ThreadEventKind) {
	s.ApplyNarrative(a, narrative.PlotNodeDelta{
		ThreadEvents: []narrative.ProspectiveThreadEvent{{
			ID: models.NewID(), ThreadID: threadID, Kind: kind,
			Authority: narrative.AuthorityAuthor, NodeID: "manual", CreatedAt: models.Now(),
		}},
	})
}

func (a *App) narrativeGraph(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Row(c).Gap(Space2).Children(func() {
		ui.TextInput(c, &a.narrativeBranchName).Placeholder("分支名称（如：夜探支线）").Grow(1)
		if quietButton(c, "从当前幕分叉").Clicked() {
			s.BranchNarrative(a, s.NarrativeGraph.HeadNodeID, a.narrativeBranchName, "从当前幕分叉")
			a.narrativeBranchName = ""
		}
	})
	nodes := sortedPlotNodes(s.NarrativeGraph)
	if len(nodes) == 0 {
		ui.Text(c, "暂无分支。").TextColor(p.InkMuted)
		return
	}
	height := float32(len(nodes)) * 54
	if height < 54 {
		height = 54
	}
	if height > 180 {
		height = 180
	}
	a.narrativeGraphList.Key = func(i int) any { return nodes[i].ID }
	a.narrativeGraphList.Label = func(i int) string { return nodes[i].Summary }
	ui.List(c, &a.narrativeGraphList, len(nodes), func(i int) {
		node := nodes[i]
		row := ui.Column(c).FillWidth().Padding(Space2, Space3).Gap(Space1).Radius(RadiusControl)
		if node.ID == s.NarrativeGraph.HeadNodeID {
			row.Background(p.Hover).BorderWidth(0, 0, 0, 2).BorderColor(p.Accent)
		}
		row.AccessSelected(node.ID == s.NarrativeGraph.HeadNodeID)
		row.Children(func() {
			ui.Row(c).Gap(Space2).Children(func() {
				ui.Text(c, node.BranchLabel).Bold()
				ui.Text(c, node.Summary).TextColor(p.InkMuted).FontSize(TypeCaptionSize).Grow(1)
				if node.ID == s.NarrativeGraph.HeadNodeID {
					ui.Text(c, "当前").TextColor(theme.Success).FontSize(TypeCaptionSize)
				} else if textAction(c, "切换至此").Clicked() {
					s.CheckoutNarrative(a, node.ID)
				}
				if textAction(c, "创建分支").Clicked() {
					s.BranchNarrative(a, node.ID, a.narrativeBranchName, "从此处新建分支")
					a.narrativeBranchName = ""
				}
			})
			ui.Text(c, node.CreatedAt.Format("01-02 15:04")).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		})
	}).Scrollbars(false).Height(height)
}

func sortedPlotNodes(graph narrative.StoryGraph) []narrative.PlotNode {
	nodes := make([]narrative.PlotNode, 0, len(graph.Nodes))
	for _, node := range graph.Nodes {
		nodes = append(nodes, node)
	}
	slices.SortStableFunc(nodes, func(left, right narrative.PlotNode) int {
		// The root comes first, then the oldest node, then the id, so a branch reads top to
		// bottom in the order it was written.
		leftRoot, rightRoot := left.ID == graph.RootNodeID, right.ID == graph.RootNodeID
		switch {
		case leftRoot && !rightRoot:
			return -1
		case rightRoot && !leftRoot:
			return 1
		}
		if order := left.CreatedAt.Time.Compare(right.CreatedAt.Time); order != 0 {
			return order
		}
		return cmp.Compare(left.ID, right.ID)
	})
	return nodes
}

func (a *App) narrativeWarnings(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	for _, warning := range s.NarrativeState.ConflictWarnings {
		ui.Text(c, warning.Message).TextColor(p.Warning).FontSize(TypeCaptionSize)
	}
}

func sortedEntityPages(state narrative.MaterializedNarrativeState) []narrative.EntityPage {
	pages := make([]narrative.EntityPage, 0, len(state.EntityPages))
	for _, page := range state.EntityPages {
		pages = append(pages, page)
	}
	slices.SortStableFunc(pages, func(left, right narrative.EntityPage) int {
		return cmp.Or(cmp.Compare(left.Name, right.Name), cmp.Compare(left.ID, right.ID))
	})
	return pages
}

func sortedThreads(state narrative.MaterializedNarrativeState) []narrative.ProspectiveThread {
	threads := make([]narrative.ProspectiveThread, 0, len(state.Threads))
	for _, thread := range state.Threads {
		threads = append(threads, thread)
	}
	slices.SortStableFunc(threads, func(left, right narrative.ProspectiveThread) int {
		return cmp.Or(cmp.Compare(left.State, right.State), cmp.Compare(left.ID, right.ID))
	})
	return threads
}

func threadStateLabel(state narrative.ThreadLifecycle) string {
	switch state {
	case narrative.ThreadPending:
		return "待触发"
	case narrative.ThreadReady:
		return "可入场"
	case narrative.ThreadEnacted:
		return "已入场"
	case narrative.ThreadSatisfied:
		return "已完成"
	case narrative.ThreadInvalidated:
		return "已作废"
	default:
		return string(state)
	}
}
