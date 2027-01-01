package app

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/promptsview"
	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/engine/runtime"
	"frthink/internal/kit"
)

// promptReviewController holds the prompt review page's selected snapshot index.
type promptReviewController struct {
	settings         *settingsService
	confirm          *confirmController
	host             promptReviewHost
	selectedSig      ui.Signal[int]
	pipelineExpanded ui.Signal[bool]
	// rev wakes the prompt review page when snapshots or pipeline prefs change.
	rev ui.Signal[uint64]
}

type promptReviewHost interface {
	sessionPersistenceHost
	Session() *Session
	contentWidth() float32
	uiFontSignal() *ui.Signal[string]
	goBack(string)
	Toast(string)
	scheduleSettingsSave()
}

func newPromptReviewController(a *App) *promptReviewController {
	return &promptReviewController{settings: a.settingsService, confirm: a.confirm, host: a}
}

func (c *promptReviewController) reset() {
	c.setSelected(0)
}

// page shows the exact messages stored before each request.
func (c *promptReviewController) page(id string) {
	s := c.host.Session()
	if s == nil || s.Project.ID != id {
		ctx := ui.Current()
		ui.Column().Style(kit.CenterFillStyle).Children(func() {
			ui.Text("正在打开提示词…").Style(
				style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	ui.Dynamic(func() {
		c.rev.Get()
		snapshots := s.Payload.RequestSnapshots
		c.clampIndex(len(snapshots))
		promptsview.Render(promptsview.Props{
			Snapshots:        snapshots,
			Selected:         c.selectedSignal(),
			BlockPreferences: c.settings.settings.PromptBlockPreferences,
			PipelineExpanded: &c.pipelineExpanded,
			ContentWidth:     c.host.contentWidth(),
			UIFont:           c.host.uiFontSignal(),
			Narrow:           isNarrow(),
			Actions:          c,
			Pipeline:         c,
		})
	})
}

func (c *promptReviewController) Select(index int) {
	c.setSelected(index)
}

func (c *promptReviewController) Delete(snapshotID string) {
	s := c.host.Session()
	if runtime.DeleteRequestSnapshots(&s.Payload, []string{snapshotID}) {
		s.scheduleSave(c.host)
	}
	c.host.Toast("已删除这条记录")
	c.bumpRev()
}

func (c *promptReviewController) Clear() {
	s := c.host.Session()
	c.confirm.ask("清空请求记录？", "只清理回看记录，之后的请求不受影响。", true, func() {
		if c.host.Session() != s {
			return
		}
		if runtime.ClearRequestSnapshots(&s.Payload) {
			s.scheduleSave(c.host)
		}
		c.setSelected(0)
		c.host.Toast("已清空请求记录")
		c.bumpRev()
	})
}

func (c *promptReviewController) Back() {
	c.host.goBack(routeWrite(c.host.Session().Project.ID))
}

func (c *promptReviewController) ToggleCategory(category string, enabled bool) {
	prefs := promptsview.NormalizeBlockPreferences(c.settings.settings.PromptBlockPreferences)
	for i := range prefs {
		if prefs[i].Category == category {
			prefs[i].Enabled = enabled
			break
		}
	}
	c.settings.settings.PromptBlockPreferences = prefs
	c.host.scheduleSettingsSave()
	c.bumpRev()
}

func (c *promptReviewController) MoveCategory(category string, delta int) {
	prefs := promptsview.NormalizeBlockPreferences(c.settings.settings.PromptBlockPreferences)
	idx := slices.IndexFunc(prefs, func(p models.PromptBlockPreference) bool {
		return p.Category == category
	})
	if idx < 0 {
		return
	}
	target := idx + delta
	if target < 0 || target >= len(prefs) {
		return
	}
	prefs[idx], prefs[target] = prefs[target], prefs[idx]
	for i := range prefs {
		prefs[i].Order = (i + 1) * 10
	}
	c.settings.settings.PromptBlockPreferences = prefs
	c.host.scheduleSettingsSave()
	c.bumpRev()
}

func (c *promptReviewController) ResetCategories() {
	c.settings.settings.PromptBlockPreferences = nil
	c.settings.settings.Normalize()
	c.host.scheduleSettingsSave()
	c.bumpRev()
}

func (c *promptReviewController) clampIndex(length int) {
	if selected := c.selectedSignal().Peek(); selected < 0 || selected >= length {
		c.setSelected(0)
	}
}

func (c *promptReviewController) selectedSignal() *ui.Signal[int] {
	return &c.selectedSig
}

func (c *promptReviewController) bumpRev() {
	c.rev.Set(c.rev.Peek() + 1)
}

func (c *promptReviewController) setSelected(index int) {
	if c.selectedSig.Peek() != index {
		c.selectedSig.Set(index)
	}
}
