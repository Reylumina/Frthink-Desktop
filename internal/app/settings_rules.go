package app

import (
	"context"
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
	host      rulesHost
	providers providerKeySource
	shelf     rulesShelf
	confirm   *confirmController
	status    string
	task      taskrun.Slot
	auto      bool
	rev       ui.Signal[uint64]
	loadRev   ui.Signal[uint64]
	projectID string
	editing   bool
	draft     string
	loadedFor string
	notice    string
}

func newRulesController(host rulesHost, providers providerKeySource, shelf rulesShelf, confirm *confirmController) *rulesController {
	return &rulesController{host: host, providers: providers, shelf: shelf, confirm: confirm}
}

func (c *rulesController) reset() {
	c.loadedFor = ""
	c.projectID = ""
	c.editing = false
	c.draft = ""
	c.notice = ""
	c.bumpLoadRev()
}

func (c *rulesController) revSignal() *ui.Signal[uint64] {
	return &c.rev
}

func (c *rulesController) invalidate() {
	sig := c.revSignal()
	c.host.postSignal(func() {
		sig.Set(sig.Peek() + 1)
	})
}

func (c *rulesController) bumpLoadRev() {
	c.host.bumpSignal(&c.loadRev)
}

func (c *rulesController) syncSelection(projects []models.Project) string {
	selected := c.projectID
	if !slices.ContainsFunc(projects, func(project models.Project) bool { return project.ID == selected }) {
		selected = projects[0].ID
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
	projects := c.shelf.visibleProjects(false)
	if len(projects) == 0 {
		ui.Dynamic(func() {
			c.revSignal().Get()
			settingsview.RulesPage(c.rulesPageProps(projects, "", models.WorldBook{}, false, false))
		})
		return
	}
	if s := c.host.Session(); s != nil {
		found := slices.ContainsFunc(projects, func(project models.Project) bool {
			return project.ID == s.Project.ID
		})
		if found && c.projectID == "" {
			c.projectID = s.Project.ID
		}
	}
	c.syncSelection(projects)
	world := ui.NewAsync(func() rulesWorldKey { return c.worldKey(projects) }, c.loadWorld)
	ui.Dynamic(func() {
		c.revSignal().Get()
		selected := c.syncSelection(projects)
		if s := c.host.Session(); s != nil && s.Project.ID == selected {
			settingsview.RulesPage(c.rulesPageProps(projects, selected, s.Payload.World, true, false))
			return
		}
		ui.Errored(func(_ error, _ func()) {
			settingsview.RulesPage(c.rulesPageProps(projects, selected, models.WorldBook{}, false, false))
		}, func() {
			ui.Loading(func() {
				settingsview.RulesPage(c.rulesPageProps(projects, selected, models.WorldBook{}, false, true))
			}, func() {
				ui.Dynamic(func() {
					worldValue := world.Get()
					loading := ui.IsPending(func() { world.Get() })
					settingsview.RulesPage(c.rulesPageProps(projects, selected, worldValue, false, loading))
				})
			})
		})
	})
}

type rulesWorldKey struct {
	projectID   string
	fromSession bool
	rev         uint64
}

func (c *rulesController) worldKey(projects []models.Project) rulesWorldKey {
	projectID := c.projectID
	if !slices.ContainsFunc(projects, func(project models.Project) bool { return project.ID == projectID }) {
		projectID = ""
		if len(projects) > 0 {
			projectID = projects[0].ID
		}
	}
	fromSession := c.host.Session() != nil && c.host.Session().Project.ID == projectID
	return rulesWorldKey{
		projectID:   projectID,
		fromSession: fromSession,
		rev:         c.loadRev.Get(),
	}
}

func (c *rulesController) loadWorld(ctx context.Context, key rulesWorldKey) (models.WorldBook, error) {
	if err := ctx.Err(); err != nil {
		return models.WorldBook{}, err
	}
	if key.projectID == "" || key.fromSession {
		return models.WorldBook{}, nil
	}
	ws := c.host.Workspace()
	if ws == nil {
		return models.WorldBook{}, nil
	}
	payload, err := ws.LoadPayload(key.projectID)
	if err != nil {
		return models.WorldBook{}, err
	}
	return payload.World, nil
}

func (c *rulesController) rulesPageProps(
	projects []models.Project,
	selected string,
	world models.WorldBook,
	fromSession, loading bool,
) settingsview.RulesPageProps {
	return settingsview.RulesPageProps{
		Projects:         projects,
		SelectedID:       selected,
		World:            world,
		WorldFromSession: fromSession,
		Loading:          loading,
		Editing:          c.editing,
		Draft:            &c.draft,
		Notice:           c.notice,
		TaskActive:       c.task.Active(),
		Actions:          c,
	}
}

func (c *rulesController) UpdatedLabel(millis int64) string {
	return formatRulesTime(millis)
}

func (c *rulesController) Back() {
	c.host.goBack(settingsRoute(settingsTabWriting))
}

func (c *rulesController) SelectProject(id string) {
	if id == c.projectID {
		return
	}
	c.projectID = id
	c.bumpLoadRev()
	c.invalidate()
}

func (c *rulesController) StartEdit(world models.WorldBook) {
	c.editing = true
	c.draft = world.LongTermRules
	c.notice = ""
	c.invalidate()
}

func (c *rulesController) SaveEdit(projectID string) {
	text := strings.TrimSpace(c.draft)
	if c.applyText(projectID, text) {
		c.editing = false
		c.notice = "摘要已保存"
		c.host.Toast("摘要已保存")
	} else {
		c.notice = "摘要没有变化"
	}
	c.invalidate()
}

func (c *rulesController) CancelEdit() {
	c.editing = false
	c.draft = ""
	c.notice = ""
	c.invalidate()
}

func (c *rulesController) RestorePrevious(projectID string) {
	c.confirm.ask("恢复上一版长期规则？", "当前的摘要会回到上一个保存的版本。", true, func() {
		c.restoreRevision(projectID)
	})
}

func (c *rulesController) applyText(projectID, text string) bool {
	now := models.Now().Millis()
	if s := c.host.Session(); s != nil && s.Project.ID == projectID {
		if !s.Payload.World.ApplySummaryUpdate(text, nil, now) {
			return false
		}
		s.scheduleSave(c.host)
		c.bumpLoadRev()
		return true
	}
	ws := c.host.Workspace()
	payload, err := ws.LoadPayload(projectID)
	if err != nil {
		c.host.Error("读取长期规则失败：" + err.Error())
		return false
	}
	if !payload.World.ApplySummaryUpdate(text, nil, now) {
		return false
	}
	if err := ws.SavePayload(projectID, payload); err != nil {
		c.host.Error("保存长期规则失败：" + err.Error())
		return false
	}
	c.bumpLoadRev()
	return true
}

func (c *rulesController) restoreRevision(projectID string) {
	now := models.Now().Millis()
	if s := c.host.Session(); s != nil && s.Project.ID == projectID {
		if !s.Payload.World.RestorePreviousSummary(now) {
			c.host.Toast("没有可恢复的历史版本")
			return
		}
		s.scheduleSave(c.host)
		c.bumpLoadRev()
		c.host.Toast("已恢复上一个摘要版本")
		c.invalidate()
		return
	}
	ws := c.host.Workspace()
	payload, err := ws.LoadPayload(projectID)
	if err != nil {
		c.host.Error("读取长期规则失败：" + err.Error())
		return
	}
	if !payload.World.RestorePreviousSummary(now) {
		c.host.Toast("没有可恢复的历史版本")
		return
	}
	if err := ws.SavePayload(projectID, payload); err != nil {
		c.host.Error("保存长期规则失败：" + err.Error())
		return
	}
	c.bumpLoadRev()
	c.host.Toast("已恢复上一个摘要版本")
	c.invalidate()
}

func formatRulesTime(millis int64) string {
	return time.UnixMilli(millis).Format("2006-01-02 15:04")
}
