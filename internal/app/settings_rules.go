package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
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
	projects := c.app.shelf.visibleProjects(false)
	if len(projects) > 0 {
		if s := c.app.session; s != nil {
			found := slices.ContainsFunc(projects, func(project models.Project) bool {
				return project.ID == s.Project.ID
			})
			if found && c.projectID == "" {
				c.projectID = s.Project.ID
			}
		}
		c.syncSelection(projects)
	}
	ui.Dynamic(func() {
		c.revSignal().Get()
		var (
			selected    string
			world       models.WorldBook
			fromSession bool
			loading     bool
		)
		if len(projects) > 0 {
			selected = c.syncSelection(projects)
			world, fromSession = c.world(selected)
			loading = !fromSession && c.cacheLoading && c.cacheID == selected
		}
		settingsview.RulesPage(settingsview.RulesPageProps{
			Projects:         projects,
			SelectedID:       selected,
			World:            world,
			WorldFromSession: fromSession,
			Loading:          loading,
			Editing:          c.editing,
			Draft:            &c.draft,
			Notice:           c.notice,
			TaskActive:       c.task.Active(),
			UpdatedLabel:     formatRulesTime,
			OnBack:           func() { c.app.goBack(settingsRoute(settingsTabWriting)) },
			OnSelect: func(id string) {
				if id != c.projectID {
					c.releaseCache()
					c.projectID = id
					c.invalidate()
				}
			},
			OnStartEdit: func(world models.WorldBook) {
				c.editing = true
				c.draft = world.LongTermRules
				c.notice = ""
				c.invalidate()
			},
			OnSaveEdit: func(projectID string) {
				text := strings.TrimSpace(c.draft)
				if c.applyText(projectID, text) {
					c.editing = false
					c.notice = "摘要已保存"
					c.app.Toast("摘要已保存")
				} else {
					c.notice = "摘要没有变化"
				}
				c.invalidate()
			},
			OnCancelEdit: func() {
				c.editing = false
				c.draft = ""
				c.notice = ""
				c.invalidate()
			},
			OnRestorePrev: func(projectID string) {
				c.app.confirm.ask("恢复上一版长期规则？", "当前的摘要会回到上一个保存的版本。", true, func() {
					c.restoreRevision(projectID)
				})
			},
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
	ws := c.app.ws
	if ws == nil {
		c.cacheFailed = true
		c.cacheFailedID = projectID
		return models.WorldBook{}, false
	}
	// Headless tests read inline so the next frame sees the stored summary;
	// a real window loads it off the UI thread and caches a miss.
	if c.app.window == nil {
		payload, err := ws.LoadPayload(projectID)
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
		payload, err := ws.LoadPayload(projectID)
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
	ws := c.app.ws
	payload, err := ws.LoadPayload(projectID)
	if err != nil {
		c.app.Error("读取长期规则失败：" + err.Error())
		return false
	}
	if !payload.World.ApplySummaryUpdate(text, nil, now) {
		return false
	}
	if err := ws.SavePayload(projectID, payload); err != nil {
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
	ws := c.app.ws
	payload, err := ws.LoadPayload(projectID)
	if err != nil {
		c.app.Error("读取长期规则失败：" + err.Error())
		return
	}
	if !payload.World.RestorePreviousSummary(now) {
		c.app.Toast("没有可恢复的历史版本")
		return
	}
	if err := ws.SavePayload(projectID, payload); err != nil {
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
