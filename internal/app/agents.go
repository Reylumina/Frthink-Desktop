package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (a *App) activeAgentProfile() models.AgentProfile {
	if len(a.settings.Agents) == 0 {
		a.settings.Agents = models.DefaultAgentProfiles()
	}
	for _, ag := range a.settings.Agents {
		if ag.ID == a.activeAgentID {
			return ag
		}
	}
	return a.settings.Agents[0]
}

func (a *App) agentSettingsCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	if len(a.settings.Agents) == 0 {
		a.settings.Agents = models.DefaultAgentProfiles()
	}
	active := a.activeAgentProfile()

	moduleCard(c, moduleHead{
		Title: "写作 Agent 与技能",
	}, func() {
		a.agentModeSettings(c)
		divider(c)
		active = a.agentProfileEditor(c, active)
		divider(c)
		a.skillProfilesEditor(c, p, active.ID)
	})
}

// openFileSaveDialog opens the native file-save dialog and runs onSave on the
// chosen path.
func (a *App) openFileSaveDialog(title, defaultName string, onSave func(path string)) {
	a.showSaveFile(title, defaultName, []string{".json"}, func(path string) {
		if strings.TrimSpace(path) != "" {
			onSave(path)
		}
	})
}

// requestAgentApproval gates body or world mutations behind an in-window
// confirmation dialog when Agent mode and the corresponding approval setting
// are enabled.
func (a *App) requestAgentApproval(kind, summary string, onApprove func()) {
	need := false
	if a.agentMode {
		switch kind {
		case "body":
			need = a.settings.RequireAgentApproval
		case "world":
			need = a.settings.RequireWorldApproval
		}
	}
	if !need {
		onApprove()
		return
	}
	if a.confirmOpen {
		a.Toast("当前有待处理的确认弹窗，请先处理")
		return
	}
	a.askConfirm("Agent 操作审批", summary, false, onApprove)
}

// promptBodyConflictResolution opens a confirmation dialog to preserve both
// sides when a remote BodySyncOperation conflicts with a newer local version.
func (a *App) promptBodyConflictResolution(projectID string, recovery models.BodyRecoveryPoint) {
	if recovery.Remote == nil {
		return
	}
	if a.confirmOpen {
		a.Error("当前有待处理的确认弹窗，请先处理后再合并远端同步冲突")
		return
	}
	msg := fmt.Sprintf(
		"本地版本 v%d（%d 字）与远端变更 v%d（%d 字）发生冲突。\n点击「确定」将远端冲突片段附加到正文末尾以便手动合并，点击「取消」保留本机正文。",
		recovery.BaseVersion, utf8.RuneCountInString(recovery.LocalText),
		recovery.Remote.Version, utf8.RuneCountInString(recovery.Remote.Text),
	)
	marker := fmt.Sprintf("\n\n--- 远端同步冲突片段 (v%d) ---\n%s", recovery.Remote.Version, recovery.Remote.Text)
	mergeConflict := func(current string) string {
		if strings.TrimSpace(current) == "" {
			return recovery.Remote.Text
		}
		return current + marker
	}
	a.askConfirm("正文同步冲突", msg, false, func() {
		if a.session != nil && a.session.Project.ID == projectID {
			if strings.TrimSpace(a.session.Editor.String()) == "" && a.session.BodyWindow == nil {
				a.session.Editor.Edit(editor.Edit{Start: 0, End: a.session.Editor.Len(), Text: recovery.Remote.Text})
			} else {
				end := a.session.Editor.Len()
				a.session.Editor.Edit(editor.Edit{Start: end, End: end, Text: marker})
			}
			if a.session.BodyWindow == nil {
				a.session.Payload.Manuscript = a.session.Editor.String()
			}
			a.session.SaveNow(a)
			a.Toast("已合入远端冲突内容")
			return
		}
		if a.store == nil {
			return
		}
		payload, err := a.store.LoadPayload(projectID)
		if err != nil {
			a.Error("写入远端冲突片段失败：" + err.Error())
			return
		}
		paged := a.store.HasBodyPages(projectID)
		current := payload.Manuscript
		if paged {
			body, exists, err := a.store.LoadBody(projectID)
			if err != nil {
				a.Error("写入远端冲突片段失败：" + err.Error())
				return
			}
			if exists {
				current = body
			}
		}
		merged := mergeConflict(current)
		chapters := models.ScanChapters(merged)
		if err := a.store.SaveBody(projectID, merged, chapters); err != nil {
			a.Error("写入远端冲突片段失败：" + err.Error())
			return
		}
		if paged {
			payload.Manuscript = ""
		} else {
			payload.Manuscript = merged
		}
		payload.Chapters = chapters
		if err := a.store.SavePayload(projectID, payload); err != nil {
			a.Error("写入远端冲突片段失败：" + err.Error())
			return
		}
		for i := range a.projects {
			if a.projects[i].ID == projectID {
				if updated, err := a.store.TouchProject(a.projects[i]); err == nil {
					a.projects[i] = updated
					a.projectsRev++
				}
				break
			}
		}
		a.Toast("已合入远端冲突内容")
	})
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
func (a *App) agentTaskStrip(c *ui.Context, s *Session) {
	if !a.agentMode || !s.AgentTask.Visible {
		return
	}
	p := deskPalette(c.Theme())
	phaseColor := p.Accent
	switch s.AgentTask.Status {
	case "completed":
		phaseColor = p.Success
	case "interrupted":
		phaseColor = p.Warning
	case "failed":
		phaseColor = p.Danger
	}
	ui.Column(c).Key("agent-task").FillWidth().Gap(Space1).Children(func() {
		kit.ApplySurfaceBevel(ui.Row(c).Key("agent-task-strip").FillWidth().Padding(Space2, Space3).Gap(Space2).
			Radius(RadiusControl).Background(p.Sheet), p).
			AlignItems(ui.Center).Transition(motionCollapse).Children(func() {
			ui.Icon(c, iconSpark).Size(14, 14).TextColor(phaseColor)
			if s.AgentTask.Phase != "" {
				statusPillIn(c, s.AgentTask.Phase, phaseColor)
			}
			if s.AgentTask.Summary != "" {
				ui.Text(c, s.AgentTask.Summary).FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1).Grow(1)
			} else {
				ui.Spacer(c).Grow(1)
			}
			if len(s.AgentTask.Events) > 0 {
				glyph := iconChevronRight
				label := "展开任务步骤"
				if s.AgentTask.Expanded {
					glyph = iconChevron
					label = "收起任务步骤"
				}
				if iconButton(c, glyph, label).Clicked() {
					s.AgentTask.Expanded = !s.AgentTask.Expanded
				}
			}
			if !s.Streaming {
				if iconButton(c, iconX, "收起任务状态").Clicked() {
					s.AgentTask.Visible = false
					s.AgentTask.Expanded = false
				}
			}
		})
		if s.AgentTask.Expanded {
			agentTaskTimeline(c, s, p)
		}
	})
}

// agentTaskTimeline shows the latest steps of the live task under the strip.
func agentTaskTimeline(c *ui.Context, s *Session, p palette) {
	events := s.AgentTask.Events
	if len(events) == 0 {
		return
	}
	start := 0
	if len(events) > 8 {
		start = len(events) - 8
	}
	ui.Column(c).Key("agent-task-timeline").FillWidth().Padding(0, Space4).Gap(Space1).
		Transition(motionCollapse).Children(func() {
		for _, event := range events[start:] {
			color := p.Accent
			switch event.Status {
			case "completed":
				color = p.Success
			case "interrupted":
				color = p.Warning
			case "failed":
				color = p.Danger
			}
			ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "•").FontSize(TypeCaptionSize).TextColor(color)
				ui.Text(c, event.Summary).FontSize(TypeCaptionSize).TextColor(p.InkMuted).Grow(1)
			})
		}
	})
}
