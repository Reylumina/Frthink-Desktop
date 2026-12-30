package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (c *settingsController) activeAgentProfile() models.AgentProfile {
	a := c.app
	agents := a.agents.Peek()
	if len(agents) == 0 {
		agents = models.DefaultAgentProfiles()
		a.agents.Set(agents)
	}
	if ag := c.agentProfileByID(c.activeAgent()); ag != nil {
		return *ag
	}
	return agents[0]
}

func (c *settingsController) agentProfileByID(id string) *models.AgentProfile {
	agents := c.app.agents.Peek()
	for i := range agents {
		if agents[i].ID == id {
			agent := agents[i]
			return &agent
		}
	}
	return nil
}

func (c *settingsController) activeAgent() string {
	return c.activeAgentSignal().Peek()
}

func (c *settingsController) activeAgentSignal() *ui.Signal[string] {
	a := c.app
	id := c.activeAgentSig.Peek()
	if agents := a.agents.Peek(); c.agentProfileByID(id) == nil && len(agents) > 0 {
		if next := agents[0].ID; next != id {
			writeSignal(a, &c.activeAgentSig, next)
		}
	}
	return &c.activeAgentSig
}

func (c *settingsController) setActiveAgent(id string) {
	sig := c.activeAgentSignal()
	if sig.Peek() != id {
		writeSignal(c.app, sig, id)
	}
}

func (c *settingsController) agentSettingsCard() {
	a := c.app
	if len(a.agents.Peek()) == 0 {
		a.agents.Set(models.DefaultAgentProfiles())
	}
	agentSig := c.activeAgentSignal()

	moduleCard(moduleHead{
		Title: "写作 Agent 与技能",
	}, func() {
		c.agentModeSettings()
		kit.HairlineRule()
		c.agentProfileSelector(agentSig)
		ui.Dynamic(func() {
			agentID := agentSig.Get()
			agents := a.agents.Peek()
			if c.agentProfileByID(agentID) == nil && len(agents) > 0 {
				agentID = agents[0].ID
			}
			c.agentProfileFields(agentID)
			kit.HairlineRule()
			c.skillProfilesEditor(agentID)
		})
	})
}

type agentApprovalKind string

const (
	agentApprovalBody  agentApprovalKind = "body"
	agentApprovalWorld agentApprovalKind = "world"
)

// requestAgentApproval gates body or world mutations behind an in-window
// confirmation dialog when Agent mode and the corresponding approval setting
// are enabled.
func (c *settingsController) requestAgentApproval(kind agentApprovalKind, summary string, onApprove func()) {
	a := c.app
	need := false
	if c.agentMode {
		switch kind {
		case agentApprovalBody:
			need = a.settings.RequireAgentApproval
		case agentApprovalWorld:
			need = a.settings.RequireWorldApproval
		}
	}
	if !need {
		onApprove()
		return
	}
	if a.confirm.open.Peek() {
		a.Toast("当前有待处理的确认弹窗，请先处理")
		return
	}
	a.confirm.ask("Agent 操作审批", summary, false, onApprove)
}

const maxAgentTaskEvents = 24

// recordAgentTaskEvent appends one step to the live task timeline.
// Consecutive duplicates are skipped so streaming deltas do not flood it.
func (s *Session) recordAgentTaskEvent(status, summary string) {
	if s == nil || !s.AgentTask.Visible || summary == "" {
		return
	}
	if s.AgentTask.ID == "" {
		s.AgentTask.ID = models.NewID()
	}
	if n := len(s.AgentTask.Events); n > 0 {
		last := s.AgentTask.Events[n-1]
		if last.Status == status && last.Summary == summary {
			return
		}
	}
	s.AgentTask.EventSeq++
	s.AgentTask.Events = append(s.AgentTask.Events, models.AgentTaskEvent{
		Seq:       s.AgentTask.EventSeq,
		TaskID:    s.AgentTask.ID,
		Status:    status,
		Summary:   summary,
		Timestamp: models.Now().Millis(),
	})
	if len(s.AgentTask.Events) > maxAgentTaskEvents {
		s.AgentTask.Events = s.AgentTask.Events[len(s.AgentTask.Events)-maxAgentTaskEvents:]
	}
}

// agentTaskStrip renders the live agent task status row above the composer
// when Writing Agent mode is active.
func (c *settingsController) agentTaskStrip(s *Session) {
	a := c.app
	ui.Dynamic(func() {
		c.agentTaskRev.Get()
		ctx := ui.Current()
		if !c.agentMode || !s.AgentTask.Visible {
			return
		}
		ui.Column().Key("agent-task").Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
			ui.Row().Key("agent-task-strip").Style(
				style.Width(style.Fill),
				style.Padding(Space2, Space3),
				style.Gap(Space2),
				style.Radius(RadiusControl),
				style.Align(style.Center),
				motionCollapse,
				kit.DeskStyle(ctx, func(p palette) style.Attr {
					return style.Of(
						style.Background(p.Sheet),
						style.BorderWidth(1),
						style.BorderColor(p.Rule),
					)
				}),
			).Children(func() {
				ui.Icon(iconSpark).Style(
					style.Width(14),
					style.Height(14),
					style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color {
						return agentPhaseColor(p, s.AgentTask.Status)
					})),
				)
				if s.AgentTask.Phase != "" {
					kit.StatusPill(s.AgentTask.Phase, kit.DeskColor(ctx, func(p palette) style.Color {
						return agentPhaseColor(p, s.AgentTask.Status)
					}))
				}
				if s.AgentTask.Summary != "" {
					ui.Text(s.AgentTask.Summary).Style(
						style.FontSize(TypeCaptionSize),
						style.MaxLines(1),
						style.Grow(1),
						style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
					)
				} else {
					ui.Spacer().Style(style.Grow(1))
				}
				if len(s.AgentTask.Events) > 0 {
					glyph := iconChevronRight
					label := "展开任务步骤"
					if s.AgentTask.Expanded {
						glyph = iconChevron
						label = "收起任务步骤"
					}
					kit.IconButton(glyph, label).OnClick(func() {
						s.AgentTask.Expanded = !s.AgentTask.Expanded
						writeSignal(a, &c.agentTaskRev, c.agentTaskRev.Peek()+1)
					})
				}
				if !s.Streaming {
					kit.IconButton(iconX, "收起任务状态").OnClick(func() {
						s.AgentTask.Visible = false
						s.AgentTask.Expanded = false
						writeSignal(a, &c.agentTaskRev, c.agentTaskRev.Peek()+1)
					})
				}
			})
			if s.AgentTask.Expanded {
				agentTaskTimeline(s)
			}
		})
	})
}

func agentPhaseColor(p palette, status string) style.Color {
	switch status {
	case "completed":
		return p.Success
	case "interrupted":
		return p.Warning
	case "failed":
		return p.Danger
	}
	return p.Accent
}

// agentTaskTimeline shows the latest steps of the live task under the strip.
func agentTaskTimeline(s *Session) {
	c := ui.Current()
	events := s.AgentTask.Events
	if len(events) == 0 {
		return
	}
	start := 0
	if len(events) > 8 {
		start = len(events) - 8
	}
	ui.Column().Key("agent-task-timeline").Style(
		style.Width(style.Fill),
		style.Padding(0, Space4),
		style.Gap(Space1),
		motionCollapse,
	).Children(func() {
		ui.For(events[start:], func(event models.AgentTaskEvent) int { return event.Seq }, func(event models.AgentTaskEvent) {
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
				ui.Text("•").Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(p palette) style.Color {
						return agentPhaseColor(p, event.Status)
					})),
				)
				ui.Text(event.Summary).Style(
					style.FontSize(TypeCaptionSize),
					style.Grow(1),
					style.TextColor(kit.DeskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
			})
		})
	})
}
