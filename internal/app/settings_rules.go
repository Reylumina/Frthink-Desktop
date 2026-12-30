package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/kit"
)

// rulesController holds the long-term rules page's book selection, draft,
// notice, cached world snapshot and summarization task.
type rulesController struct {
	app           *App
	status        string
	task          taskrun.Slot
	auto          bool
	rev           ui.Signal[uint64]
	projectID     string
	editing       bool
	draft         string
	loadedFor     string
	notice        string
	cacheID       string
	cacheWorld    models.WorldBook
	cacheLoaded   bool
	cacheFailed   bool
	cacheFailedID string
	cacheLoading  bool
	cacheRun      int
}

func newRulesController(a *App) *rulesController {
	return &rulesController{app: a}
}

func (c *rulesController) reset() {
	c.cacheLoaded = false
	c.cacheFailed = false
	c.cacheFailedID = ""
	c.cacheLoading = false
	c.cacheRun++
	c.cacheID = ""
	c.cacheWorld = models.WorldBook{}
	c.loadedFor = ""
	c.projectID = ""
	c.editing = false
	c.draft = ""
	c.notice = ""
}

func (c *rulesController) revSignal() *ui.Signal[uint64] { return &c.rev }

func (c *rulesController) invalidate() {
	sig := c.revSignal()
	postSignal(c.app, func() {
		sig.Set(sig.Peek() + 1)
	})
}

func (c *rulesController) syncSelection(projects []models.Project) string {
	selected := c.projectID
	if !slices.ContainsFunc(projects, func(project models.Project) bool { return project.ID == selected }) {
		selected = projects[0].ID
		if c.projectID != selected {
			c.releaseCache()
		}
		c.projectID = selected
	}
	if c.loadedFor != selected {
		c.loadedFor = selected
		c.editing = false
		c.draft = ""
		c.notice = ""
	}
	return selected
}

// settingsPage edits a book's long-term rules summary and restores its
// previous revision from the prompt integration sub-page.
func (c *rulesController) settingsPage() {
	ctx := ui.Current()
	projects := c.app.visibleProjects(false)
	c.app.settingsSubHeader("", nil)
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
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	if s := c.app.session; s != nil {
		found := slices.ContainsFunc(projects, func(project models.Project) bool {
			return project.ID == s.Project.ID
		})
		if found && c.projectID == "" {
			c.projectID = s.Project.ID
		}
	}
	c.syncSelection(projects)
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(Space2, 0, Space6, 0),
			style.Gap(Space5),
		).Children(func() {
			moduleCard(moduleHead{Title: "当前摘要", Hint: "会写进每一轮提示词。"}, func() {
				c.projectRow(projects)
				divider()
				ui.Dynamic(func() {
					c.revSignal().Get()
					selected := c.syncSelection(projects)
					world, fromSession := c.world(selected)
					switch {
					case !fromSession && c.cacheLoading && c.cacheID == selected:
						ui.Text("正在读取长期规则…").Style(
							style.FontSize(TypeCaptionSize),
							style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
						)
					case c.editing:
						c.editor(selected)
					default:
						c.summary(world, fromSession)
						ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
							secondaryButton("编辑摘要").OnClick(func() {
								c.editing = true
								c.draft = world.LongTermRules
								c.notice = ""
								c.invalidate()
							})
							textAction("恢复上一版").Disabled(len(world.SummaryPreviousRevisions) == 0).OnClick(func() {
								c.app.confirm.ask("恢复上一版长期规则？", "当前的摘要会回到上一个保存的版本。", true, func() {
									c.restoreRevision(selected)
								})
							})
							ui.Spacer().Style(style.Grow(1))
							if world.SummaryUpdatedAt > 0 {
								ui.Text("上次更新 "+formatRulesTime(world.SummaryUpdatedAt)).Style(
									style.FontSize(TypeCaptionSize),
									style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
								)
							}
						})
					}
					if c.notice != "" {
						ui.Text(c.notice).Style(
							style.FontSize(TypeCaptionSize),
							style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
						)
					}
				})
			})
		})
	})
}

func (c *rulesController) projectRow(projects []models.Project) {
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
	selected := new(c.projectID)
	if _, ok := titles[*selected]; !ok {
		*selected = ids[0]
	}
	settingLabel("当前书")
	selectField(selected, ids, func(id string) string {
		return titles[id]
	}, 0, ControlHeightComfort, func() {
		if *selected != c.projectID {
			c.releaseCache()
			c.projectID = *selected
			c.invalidate()
		}
	})
}

func (c *rulesController) summary(world models.WorldBook, fromSession bool) {
	ctx := ui.Current()
	text := strings.TrimSpace(world.LongTermRules)
	if text == "" {
		ui.Column().Style(style.Width(style.Fill), style.Padding(Space4, 0), style.Gap(Space1)).Children(func() {
			ui.Text("还没有长期规则").Style(style.FontSize(TypeUISize), style.FontWeight(600))
			ui.Text("可在世界「长期规则」中从对话归纳。").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
		})
	} else {
		ui.Text(text).Style(
			style.FontSize(TypeUISize),
			style.LineHeight(TypeBodyLine),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
		)
	}
	if fromSession && c.task.Active() {
		ui.Text("正在归纳长期规则…").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
		)
	}
}

func (c *rulesController) editor(projectID string) {
	ctx := ui.Current()
	kit.TextArea(&c.draft).Style(style.Height(240)).Placeholder("长期规则")
	if c.task.Active() {
		ui.Text("正在归纳长期规则…").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
		)
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		primaryButton("保存摘要").OnClick(func() {
			text := strings.TrimSpace(c.draft)
			if c.applyText(projectID, text) {
				c.editing = false
				c.notice = "摘要已保存"
				c.app.Toast("摘要已保存")
			} else {
				c.notice = "摘要没有变化"
			}
			c.invalidate()
		})
		textAction("取消").OnClick(func() {
			c.editing = false
			c.draft = ""
			c.notice = ""
			c.invalidate()
		})
	})
}

// world reads the summary from the open session when possible, so a
// pending edit is shown before autosave runs.
func (c *rulesController) world(projectID string) (models.WorldBook, bool) {
	if s := c.app.session; s != nil && s.Project.ID == projectID {
		if c.cacheID != "" && c.cacheID != projectID {
			c.releaseCache()
		}
		return s.Payload.World, true
	}
	if c.cacheLoaded && c.cacheID == projectID {
		return c.cacheWorld, false
	}
	if c.cacheFailed && c.cacheFailedID == projectID {
		return models.WorldBook{}, false
	}
	if c.cacheLoading && c.cacheID == projectID {
		return models.WorldBook{}, false
	}
	if c.cacheID != projectID {
		c.releaseCache()
	}
	st := c.app.store
	if st == nil {
		c.cacheFailed = true
		c.cacheFailedID = projectID
		return models.WorldBook{}, false
	}
	// Headless tests read inline so the next frame sees the stored summary;
	// a real window loads it off the UI thread and caches a miss.
	if c.app.window == nil {
		payload, err := st.LoadPayload(projectID)
		if err != nil {
			c.cacheFailed = true
			c.cacheFailedID = projectID
			return models.WorldBook{}, false
		}
		c.storeCache(projectID, payload.World)
		return payload.World, false
	}
	c.cacheID = projectID
	c.cacheLoading = true
	c.cacheFailed = false
	c.cacheFailedID = ""
	c.cacheRun++
	run := c.cacheRun
	go func() {
		payload, err := st.LoadPayload(projectID)
		c.app.runOnUI(func() {
			if c.app.closed.Load() || run != c.cacheRun || c.cacheID != projectID {
				return
			}
			c.cacheLoading = false
			if err != nil {
				c.cacheFailed = true
				c.cacheFailedID = projectID
				c.invalidate()
				return
			}
			c.storeCache(projectID, payload.World)
			c.invalidate()
		})
	}()
	return models.WorldBook{}, false
}

func (c *rulesController) storeCache(projectID string, world models.WorldBook) {
	c.cacheID = projectID
	c.cacheWorld = world
	c.cacheLoaded = true
	c.cacheFailed = false
	c.cacheFailedID = ""
	c.cacheLoading = false
}

// releaseCache drops the closed-book payload snapshot once the rules
// view is left or another book is chosen.
func (c *rulesController) releaseCache() {
	c.cacheRun++
	c.cacheID = ""
	c.cacheWorld = models.WorldBook{}
	c.cacheLoaded = false
	c.cacheFailed = false
	c.cacheFailedID = ""
	c.cacheLoading = false
}

func (c *rulesController) settleCache() {
	path := ""
	if c.app.router != nil {
		path = ui.Untrack(c.app.router.Path)
	}
	if path == "" || strings.HasPrefix(path, "/materials/rules") {
		return
	}
	if c.cacheLoaded || c.cacheFailed || c.cacheLoading || c.cacheID != "" {
		c.releaseCache()
	}
}

func (c *rulesController) saveText(projectID, text string) bool {
	if !c.applyText(projectID, text) {
		return false
	}
	c.invalidate()
	return true
}

func (c *rulesController) applyText(projectID, text string) bool {
	now := models.Now().Millis()
	if s := c.app.session; s != nil && s.Project.ID == projectID {
		if !s.Payload.World.ApplySummaryUpdate(text, nil, now) {
			return false
		}
		s.scheduleSave(c.app)
		return true
	}
	st := c.app.store
	payload, err := st.LoadPayload(projectID)
	if err != nil {
		c.app.Error("读取长期规则失败：" + err.Error())
		return false
	}
	if !payload.World.ApplySummaryUpdate(text, nil, now) {
		return false
	}
	if err := st.SavePayload(projectID, payload); err != nil {
		c.app.Error("保存长期规则失败：" + err.Error())
		return false
	}
	if c.cacheID == projectID {
		c.storeCache(projectID, payload.World)
	}
	return true
}

func (c *rulesController) restoreRevision(projectID string) {
	now := models.Now().Millis()
	if s := c.app.session; s != nil && s.Project.ID == projectID {
		if !s.Payload.World.RestorePreviousSummary(now) {
			c.app.Toast("没有可恢复的历史版本")
			return
		}
		s.scheduleSave(c.app)
		c.storeCache(projectID, s.Payload.World)
		c.app.Toast("已恢复上一个摘要版本")
		c.invalidate()
		return
	}
	st := c.app.store
	payload, err := st.LoadPayload(projectID)
	if err != nil {
		c.app.Error("读取长期规则失败：" + err.Error())
		return
	}
	if !payload.World.RestorePreviousSummary(now) {
		c.app.Toast("没有可恢复的历史版本")
		return
	}
	if err := st.SavePayload(projectID, payload); err != nil {
		c.app.Error("保存长期规则失败：" + err.Error())
		return
	}
	c.storeCache(projectID, payload.World)
	c.app.Toast("已恢复上一个摘要版本")
	c.invalidate()
}

func formatRulesTime(millis int64) string {
	return time.UnixMilli(millis).Format("2006-01-02 15:04")
}
