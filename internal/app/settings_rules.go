package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// rulesState holds the long-term rules page's book selection, draft, notice
// and cached world snapshot.
type rulesState struct {
	rulesStatus        string
	rulesTask          bgTask
	rulesAuto          bool
	rulesRev           *ui.Signal[uint64]
	rulesProjectID     string
	rulesEditing       bool
	rulesDraft         string
	rulesLoadedFor     string
	rulesNotice        string
	rulesCacheID       string
	rulesCacheWorld    models.WorldBook
	rulesCacheLoaded   bool
	rulesCacheFailed   bool
	rulesCacheFailedID string
	rulesCacheLoading  bool
	rulesCacheRun      int
}

func (s *rulesState) reset() {
	s.rulesCacheLoaded = false
	s.rulesCacheFailed = false
	s.rulesCacheFailedID = ""
	s.rulesCacheLoading = false
	s.rulesCacheRun++
	s.rulesCacheID = ""
	s.rulesCacheWorld = models.WorldBook{}
	s.rulesLoadedFor = ""
	s.rulesProjectID = ""
	s.rulesEditing = false
	s.rulesDraft = ""
	s.rulesNotice = ""
}

func (a *App) rulesRevSignal() *ui.Signal[uint64] {
	if a.rulesRev == nil {
		a.rulesRev = ui.NewSignal[uint64](0)
	}
	return a.rulesRev
}

func (a *App) invalidateRules() {
	sig := a.rulesRevSignal()
	writeSignal(a, sig, sig.Peek()+1)
}

func (a *App) syncRulesSelection(projects []models.Project) string {
	selected := a.rulesProjectID
	if !slices.ContainsFunc(projects, func(project models.Project) bool { return project.ID == selected }) {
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
	return selected
}

// settingsRulesPage edits a book's long-term rules summary and restores its
// previous revision from the prompt integration sub-page.

func (a *App) settingsRulesPage() {
	c := ui.Current()
	projects := a.visibleProjects(false)
	a.settingsSubHeader("", nil)
	if len(projects) == 0 {
		ui.Column().Style(
			style.Grow(1),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Gap(Space2),
		).Children(func() {
			ui.Text("书架里还没有书项目").Style(style.FontSize(TypeUISize), style.FontWeight(600))
			ui.Text("打开一本书后可以查看和编辑它的长期规则。").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	if a.session != nil {
		found := slices.ContainsFunc(projects, func(project models.Project) bool {
			return project.ID == a.session.Project.ID
		})
		if found && a.rulesProjectID == "" {
			a.rulesProjectID = a.session.Project.ID
		}
	}
	a.syncRulesSelection(projects)
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(Space2, 0, Space6, 0),
			style.Gap(Space5),
		).Children(func() {
			moduleCard(moduleHead{Title: "当前摘要", Hint: "会写进每一轮提示词。"}, func() {
				a.rulesProjectRow(projects)
				divider()
				ui.Dynamic(func() {
					a.rulesRevSignal().Get()
					selected := a.syncRulesSelection(projects)
					world, fromSession := a.rulesWorld(selected)
					switch {
					case !fromSession && a.rulesCacheLoading && a.rulesCacheID == selected:
						ui.Text("正在读取长期规则…").Style(
							style.FontSize(TypeCaptionSize),
							style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						)
					case a.rulesEditing:
						a.rulesEditor(selected)
					default:
						a.rulesSummary(world, fromSession)
						ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
							secondaryButton("编辑摘要").OnClick(func() {
								a.rulesEditing = true
								a.rulesDraft = world.LongTermRules
								a.rulesNotice = ""
								a.invalidateRules()
							})
							textAction("恢复上一版").Disabled(len(world.SummaryPreviousRevisions) == 0).OnClick(func() {
								a.askConfirm("恢复上一版长期规则？", "当前的摘要会回到上一个保存的版本。", true, func() {
									a.restoreRulesRevision(selected)
								})
							})
							ui.Spacer().Style(style.Grow(1))
							if world.SummaryUpdatedAt > 0 {
								ui.Text("上次更新 "+formatRulesTime(world.SummaryUpdatedAt)).Style(
									style.FontSize(TypeCaptionSize),
									style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
								)
							}
						})
					}
					if a.rulesNotice != "" {
						ui.Text(a.rulesNotice).Style(
							style.FontSize(TypeCaptionSize),
							style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						)
					}
				})
			})
		})
	})
}

func (a *App) rulesProjectRow(projects []models.Project) {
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
	selected := new(a.rulesProjectID)
	if _, ok := titles[*selected]; !ok {
		*selected = ids[0]
	}
	settingLabel("当前书")
	selectField(selected, ids, func(id string) string {
		return titles[id]
	}, 0, ControlHeightComfort, func() {
		if *selected != a.rulesProjectID {
			a.releaseRulesCache()
			a.rulesProjectID = *selected
			a.invalidateRules()
		}
	})
}

func (a *App) rulesSummary(world models.WorldBook, fromSession bool) {
	c := ui.Current()
	text := strings.TrimSpace(world.LongTermRules)
	if text == "" {
		ui.Column().Style(style.Width(style.Fill), style.Padding(Space4, 0), style.Gap(Space1)).Children(func() {
			ui.Text("还没有长期规则").Style(style.FontSize(TypeUISize), style.FontWeight(600))
			ui.Text("可在世界「长期规则」中从对话归纳。").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
	} else {
		ui.Text(text).Style(
			style.FontSize(TypeUISize),
			style.LineHeight(TypeBodyLine),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
		)
	}
	if fromSession && a.rulesTask.active() {
		ui.Text("正在归纳长期规则…").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	}
}

func (a *App) rulesEditor(projectID string) {
	c := ui.Current()
	kit.TextArea(&a.rulesDraft).Style(style.Height(240)).Placeholder("长期规则")
	if a.rulesTask.active() {
		ui.Text("正在归纳长期规则…").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		primaryButton("保存摘要").OnClick(func() {
			text := strings.TrimSpace(a.rulesDraft)
			if a.applyRulesText(projectID, text) {
				a.rulesEditing = false
				a.rulesNotice = "摘要已保存"
				a.Toast("摘要已保存")
			} else {
				a.rulesNotice = "摘要没有变化"
			}
			a.invalidateRules()
		})
		textAction("取消").OnClick(func() {
			a.rulesEditing = false
			a.rulesDraft = ""
			a.rulesNotice = ""
			a.invalidateRules()
		})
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
				a.invalidateRules()
				return
			}
			a.storeRulesCache(projectID, payload.World)
			a.invalidateRules()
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
	if a.router == nil || strings.HasPrefix(ui.Untrack(a.router.Path), "/materials/rules") {
		return
	}
	if a.rulesCacheLoaded || a.rulesCacheFailed || a.rulesCacheLoading || a.rulesCacheID != "" {
		a.releaseRulesCache()
	}
}

func (a *App) saveRulesText(projectID, text string) bool {
	if !a.applyRulesText(projectID, text) {
		return false
	}
	a.invalidateRules()
	return true
}

func (a *App) applyRulesText(projectID, text string) bool {
	now := models.Now().Millis()
	if s := a.session; s != nil && s.Project.ID == projectID {
		if !s.Payload.World.ApplySummaryUpdate(text, nil, now) {
			return false
		}
		s.scheduleSave(a)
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
		a.storeRulesCache(projectID, s.Payload.World)
		a.Toast("已恢复上一个摘要版本")
		a.invalidateRules()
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
	a.invalidateRules()
}

func formatRulesTime(millis int64) string {
	return time.UnixMilli(millis).Format("2006-01-02 15:04")
}
