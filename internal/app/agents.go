package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
)

func (a *App) activeAgentProfile() models.AgentProfile {
	if len(a.settings.Agents) == 0 {
		a.settings.Agents = models.DefaultAgentProfiles()
	}
	if ag := a.agentProfileByID(a.activeAgentID); ag != nil {
		return *ag
	}
	return a.settings.Agents[0]
}

func (a *App) agentProfileByID(id string) *models.AgentProfile {
	for i := range a.settings.Agents {
		if a.settings.Agents[i].ID == id {
			return &a.settings.Agents[i]
		}
	}
	return nil
}

func (a *App) activeAgentSignal() *ui.Signal[string] {
	id := a.activeAgentID
	if a.agentProfileByID(id) == nil && len(a.settings.Agents) > 0 {
		id = a.settings.Agents[0].ID
		a.activeAgentID = id
	}
	if a.activeAgentSig == nil || a.activeAgentSig.Peek() != id {
		a.activeAgentSig = ui.NewSignal(id)
	}
	return a.activeAgentSig
}

func (a *App) setActiveAgent(id string) {
	a.activeAgentID = id
	if a.activeAgentSig == nil {
		a.activeAgentSig = ui.NewSignal(id)
	} else if a.activeAgentSig.Peek() != id {
		a.activeAgentSig.Set(id)
	}
}

func (a *App) agentSettingsCard() {
	if len(a.settings.Agents) == 0 {
		a.settings.Agents = models.DefaultAgentProfiles()
	}
	agentSig := a.activeAgentSignal()

	moduleCard(moduleHead{
		Title: "写作 Agent 与技能",
	}, func() {
		a.agentModeSettings()
		divider()
		a.agentProfileSelector(agentSig)
		ui.Dynamic(func() {
			agentID := agentSig.Get()
			if a.agentProfileByID(agentID) == nil {
				agentID = a.settings.Agents[0].ID
			}
			a.agentProfileFields(agentID)
			divider()
			a.skillProfilesEditor(agentID)
		})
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
	if a.confirmOpen.Peek() {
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
	if a.confirmOpen.Peek() {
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
		if i := slices.IndexFunc(a.projects, func(project models.Project) bool {
			return project.ID == projectID
		}); i >= 0 {
			if updated, err := a.store.TouchProject(a.projects[i]); err == nil {
				a.projects[i] = updated
				a.projectsRev++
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
func (a *App) agentTaskStrip(s *Session) {
	c := ui.Current()
	if !a.agentMode || !s.AgentTask.Visible {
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
			deskStyle(c, func(p palette) style.Attr {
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
				style.TextColor(deskColor(c, func(p palette) style.Color {
					return agentPhaseColor(p, s.AgentTask.Status)
				})),
			)
			if s.AgentTask.Phase != "" {
				statusPillIn(s.AgentTask.Phase, deskColor(c, func(p palette) style.Color {
					return agentPhaseColor(p, s.AgentTask.Status)
				}))
			}
			if s.AgentTask.Summary != "" {
				ui.Text(s.AgentTask.Summary).Style(
					style.FontSize(TypeCaptionSize),
					style.MaxLines(1),
					style.Grow(1),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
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
				iconButton(glyph, label).OnClick(func() {
					s.AgentTask.Expanded = !s.AgentTask.Expanded
					a.Invalidate()
				})
			}
			if !s.Streaming {
				iconButton(iconX, "收起任务状态").OnClick(func() {
					s.AgentTask.Visible = false
					s.AgentTask.Expanded = false
					a.Invalidate()
				})
			}
		})
		if s.AgentTask.Expanded {
			agentTaskTimeline(s)
		}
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
		for _, event := range events[start:] {
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
				ui.Text("•").Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color {
						return agentPhaseColor(p, event.Status)
					})),
				)
				ui.Text(event.Summary).Style(
					style.FontSize(TypeCaptionSize),
					style.Grow(1),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
			})
		}
	})
}
