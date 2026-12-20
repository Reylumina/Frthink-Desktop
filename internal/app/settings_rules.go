package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// settingsRulesPage edits a book's long-term rules summary and restores its
// previous revision from the prompt integration sub-page.

func (a *App) settingsRulesPage(c *ui.Context) {
	projects := a.visibleProjects(false)
	a.settingsSubHeader(c, "", nil)
	if len(projects) == 0 {
		ui.Column(c).Grow(1).Center().Gap(Space2).Children(func() {
			ui.Text(c, "书架里还没有书项目").FontSize(TypeUISize).FontWeight(600)
			ui.Text(c, "打开一本书后可以查看和编辑它的长期规则。").FontSize(TypeCaptionSize).
				TextColor(deskPalette(c.Theme()).InkMuted)
		})
		return
	}
	if a.session != nil {
		found := false
		for _, project := range projects {
			if project.ID == a.session.Project.ID {
				found = true
				break
			}
		}
		if found && a.rulesProjectID == "" {
			a.rulesProjectID = a.session.Project.ID
		}
	}
	selected := a.rulesProjectID
	valid := false
	for _, project := range projects {
		if project.ID == selected {
			valid = true
			break
		}
	}
	if !valid {
		selected = projects[0].ID
		if a.rulesProjectID != selected {
			a.releaseRulesCache()
		}
		a.rulesProjectID = selected
	}
	if a.rulesLoadedFor != selected {
		a.rulesLoadedFor = selected
		a.rulesEditing = false
		a.rulesDraft = ""
		a.rulesNotice = ""
	}
	world, fromSession := a.rulesWorld(selected)
	ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
		ui.Column(c).FillWidth().Padding(Space2, 0, Space6, 0).Gap(Space5).Children(func() {
			moduleCard(c, moduleHead{Title: "当前摘要", Hint: "会写进每一轮提示词。"}, func() {
				a.rulesProjectRow(c, projects)
				divider(c)
				switch {
				case !fromSession && a.rulesCacheLoading && a.rulesCacheID == selected:
					ui.Text(c, "正在读取长期规则…").FontSize(TypeCaptionSize).
						TextColor(deskPalette(c.Theme()).InkMuted)
				case a.rulesEditing:
					a.rulesEditor(c, selected)
				default:
					a.rulesSummary(c, world, fromSession)
					ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
						if secondaryButton(c, "编辑摘要").Clicked() {
							a.rulesEditing = true
							a.rulesDraft = world.LongTermRules
							a.rulesNotice = ""
						}
						if textAction(c, "恢复上一版").Disabled(len(world.SummaryPreviousRevisions) == 0).Clicked() {
							a.askConfirm("恢复上一版长期规则？", "当前的摘要会回到上一个保存的版本。", true, func() {
								a.restoreRulesRevision(selected)
							})
						}
						ui.Spacer(c).Grow(1)
						if world.SummaryUpdatedAt > 0 {
							ui.Text(c, "上次更新 "+formatRulesTime(world.SummaryUpdatedAt)).
								FontSize(TypeCaptionSize).TextColor(deskPalette(c.Theme()).InkMuted)
						}
					})
				}
				if a.rulesNotice != "" {
					ui.Text(c, a.rulesNotice).FontSize(TypeCaptionSize).
						TextColor(deskPalette(c.Theme()).InkMuted)
				}
			})
		})
	})
}

func (a *App) rulesProjectRow(c *ui.Context, projects []models.Project) {
	ids := make([]string, 0, len(projects))
	titles := make(map[string]string, len(projects))
	for _, project := range projects {
		title := project.Title
		if title == "" {
			title = models.UntitledTitle
		}
		ids = append(ids, project.ID)
		titles[project.ID] = title
	}
	selected := a.rulesProjectID
	if _, ok := titles[selected]; !ok {
		selected = ids[0]
	}
	settingLabel(c, "当前书")
	selectField(c, &selected, ids, func(id string) string {
		return titles[id]
	}, 0, ControlHeightComfort)
	if selected != a.rulesProjectID {
		a.releaseRulesCache()
		a.rulesProjectID = selected
		a.rulesLoadedFor = selected
		a.rulesEditing = false
		a.rulesDraft = ""
		a.rulesNotice = ""
	}
}

func (a *App) rulesSummary(c *ui.Context, world models.WorldBook, fromSession bool) {
	p := deskPalette(c.Theme())
	text := strings.TrimSpace(world.LongTermRules)
	if text == "" {
		ui.Column(c).FillWidth().Padding(Space4, 0).Gap(Space1).Children(func() {
			ui.Text(c, "还没有长期规则").FontSize(TypeUISize).FontWeight(600)
			ui.Text(c, "可在世界「长期规则」中从对话归纳。").
				FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		})
	} else {
		ui.Text(c, text).FontSize(TypeUISize).LineHeight(TypeBodyLine).TextColor(p.Ink)
	}
	if fromSession && a.rulesTask.active() {
		ui.Text(c, "正在归纳长期规则…").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
	}
}

func (a *App) rulesEditor(c *ui.Context, projectID string) {
	p := deskPalette(c.Theme())
	kit.TextArea(c, &a.rulesDraft).Height(240).Placeholder("长期规则")
	if a.rulesTask.active() {
		ui.Text(c, "正在归纳长期规则…").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
	}
	ui.Row(c).FillWidth().Gap(Space2).Children(func() {
		if primaryButton(c, "保存摘要").Clicked() {
			text := strings.TrimSpace(a.rulesDraft)
			if a.saveRulesText(projectID, text) {
				a.rulesEditing = false
				a.rulesNotice = "摘要已保存"
				a.Toast("摘要已保存")
			} else {
				a.rulesNotice = "摘要没有变化"
			}
			a.Invalidate()
		}
		if textAction(c, "取消").Clicked() {
			a.rulesEditing = false
			a.rulesDraft = ""
			a.rulesNotice = ""
		}
	})
}

// rulesWorld reads the summary from the open session when possible, so a
// pending edit is shown before autosave runs.
func (a *App) rulesWorld(projectID string) (models.WorldBook, bool) {
	if s := a.session; s != nil && s.Project.ID == projectID {
		if a.rulesCacheID != "" && a.rulesCacheID != projectID {
			a.releaseRulesCache()
		}
		return s.Payload.World, true
	}
	if a.rulesCacheLoaded && a.rulesCacheID == projectID {
		return a.rulesCacheWorld, false
	}
	if a.rulesCacheFailed && a.rulesCacheFailedID == projectID {
		return models.WorldBook{}, false
	}
	if a.rulesCacheLoading && a.rulesCacheID == projectID {
		return models.WorldBook{}, false
	}
	if a.rulesCacheID != projectID {
		a.releaseRulesCache()
	}
	if a.store == nil {
		a.rulesCacheFailed = true
		a.rulesCacheFailedID = projectID
		return models.WorldBook{}, false
	}
	// Headless tests read inline so the next frame sees the stored summary;
	// a real window loads it off the UI thread and caches a miss.
	if a.window == nil {
		payload, err := a.store.LoadPayload(projectID)
		if err != nil {
			a.rulesCacheFailed = true
			a.rulesCacheFailedID = projectID
			return models.WorldBook{}, false
		}
		a.storeRulesCache(projectID, payload.World)
		return payload.World, false
	}
	a.rulesCacheID = projectID
	a.rulesCacheLoading = true
	a.rulesCacheFailed = false
	a.rulesCacheFailedID = ""
	a.rulesCacheRun++
	run := a.rulesCacheRun
	st := a.store
	go func() {
		payload, err := st.LoadPayload(projectID)
		a.runOnUI(func() {
			if a.closed.Load() || run != a.rulesCacheRun || a.rulesCacheID != projectID {
				return
			}
			a.rulesCacheLoading = false
			if err != nil {
				a.rulesCacheFailed = true
				a.rulesCacheFailedID = projectID
				a.Invalidate()
				return
			}
			a.storeRulesCache(projectID, payload.World)
			a.Invalidate()
		})
	}()
	return models.WorldBook{}, false
}

func (a *App) storeRulesCache(projectID string, world models.WorldBook) {
	a.rulesCacheID = projectID
	a.rulesCacheWorld = world
	a.rulesCacheLoaded = true
	a.rulesCacheFailed = false
	a.rulesCacheFailedID = ""
	a.rulesCacheLoading = false
}

// releaseRulesCache drops the closed-book payload snapshot once the rules
// view is left or another book is chosen.
func (a *App) releaseRulesCache() {
	a.rulesCacheRun++
	a.rulesCacheID = ""
	a.rulesCacheWorld = models.WorldBook{}
	a.rulesCacheLoaded = false
	a.rulesCacheFailed = false
	a.rulesCacheFailedID = ""
	a.rulesCacheLoading = false
}

func (a *App) settleRulesCache() {
	if a.router == nil || strings.HasPrefix(a.router.Path(), "/materials/rules") {
		return
	}
	if a.rulesCacheLoaded || a.rulesCacheFailed || a.rulesCacheLoading || a.rulesCacheID != "" {
		a.releaseRulesCache()
	}
}

func (a *App) saveRulesText(projectID, text string) bool {
	now := models.Now().Millis()
	if s := a.session; s != nil && s.Project.ID == projectID {
		if !s.Payload.World.ApplySummaryUpdate(text, nil, now) {
			return false
		}
		s.scheduleSave(a)
		s.SaveNow(a)
		return true
	}
	payload, err := a.store.LoadPayload(projectID)
	if err != nil {
		a.Error("读取长期规则失败：" + err.Error())
		return false
	}
	if !payload.World.ApplySummaryUpdate(text, nil, now) {
		return false
	}
	if err := a.store.SavePayload(projectID, payload); err != nil {
		a.Error("保存长期规则失败：" + err.Error())
		return false
	}
	if a.rulesCacheID == projectID {
		a.storeRulesCache(projectID, payload.World)
	}
	return true
}

func (a *App) restoreRulesRevision(projectID string) {
	now := models.Now().Millis()
	if s := a.session; s != nil && s.Project.ID == projectID {
		if !s.Payload.World.RestorePreviousSummary(now) {
			a.Toast("没有可恢复的历史版本")
			return
		}
		s.scheduleSave(a)
		s.SaveNow(a)
		a.storeRulesCache(projectID, s.Payload.World)
		a.Toast("已恢复上一个摘要版本")
		a.Invalidate()
		return
	}
	payload, err := a.store.LoadPayload(projectID)
	if err != nil {
		a.Error("读取长期规则失败：" + err.Error())
		return
	}
	if !payload.World.RestorePreviousSummary(now) {
		a.Toast("没有可恢复的历史版本")
		return
	}
	if err := a.store.SavePayload(projectID, payload); err != nil {
		a.Error("保存长期规则失败：" + err.Error())
		return
	}
	a.storeRulesCache(projectID, payload.World)
	a.Toast("已恢复上一个摘要版本")
	a.Invalidate()
}

func formatRulesTime(millis int64) string {
	return time.UnixMilli(millis).Format("2006-01-02 15:04")
}
