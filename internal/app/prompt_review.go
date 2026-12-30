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
	app              *App
	selectedSig      ui.Signal[int]
	pipelineExpanded ui.Signal[bool]
	// rev wakes the prompt review page when snapshots or pipeline prefs change.
	rev ui.Signal[uint64]
}

func newPromptReviewController(a *App) *promptReviewController {
	return &promptReviewController{app: a}
}

func (c *promptReviewController) reset() {
	c.setSelected(0)
}

// page shows the exact messages stored before each request.
func (c *promptReviewController) page(id string) {
	s := c.app.session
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
			BlockPreferences: c.app.settings.PromptBlockPreferences,
			PipelineExpanded: &c.pipelineExpanded,
			OnSelect:         c.setSelected,
			OnToggleCategory: c.toggleCategory,
			OnMoveCategory:   c.moveCategory,
			OnResetCategories: func() {
				c.app.settings.PromptBlockPreferences = nil
				c.app.settings.Normalize()
				c.app.scheduleSettingsSave()
				c.bumpRev()
			},
			OnDelete: func(snapshotID string) {
				if s := c.app.session; s != nil {
					if runtime.DeleteRequestSnapshots(&s.Payload, []string{snapshotID}) {
						s.scheduleSave(c.app)
					}
					c.app.Toast("已删除这条记录")
					c.bumpRev()
				}
			},
			OnClear: func() {
				if s := c.app.session; s != nil {
					c.app.confirm.ask("清空请求记录？", "只清理回看记录，之后的请求不受影响。", true, func() {
						if runtime.ClearRequestSnapshots(&s.Payload) {
							s.scheduleSave(c.app)
						}
						c.setSelected(0)
						c.app.Toast("已清空请求记录")
						c.bumpRev()
					})
				}
			},
			ContentWidth: c.app.contentWidth(),
			UIFont:       c.app.uiFontFamily(),
			Narrow:       isNarrow(),
			OnBack:       func() { c.app.goBack(routeWrite(id)) },
			OnCopy:       func(text, _ string) { c.app.copyMessageText(text) },
		})
	})
}

func (c *promptReviewController) toggleCategory(category string, enabled bool) {
	prefs := promptsview.NormalizeBlockPreferences(c.app.settings.PromptBlockPreferences)
	for i := range prefs {
		if prefs[i].Category == category {
			prefs[i].Enabled = enabled
			break
		}
	}
	c.app.settings.PromptBlockPreferences = prefs
	c.app.scheduleSettingsSave()
	c.bumpRev()
}

func (c *promptReviewController) moveCategory(category string, delta int) {
	prefs := promptsview.NormalizeBlockPreferences(c.app.settings.PromptBlockPreferences)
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
	c.app.settings.PromptBlockPreferences = prefs
	c.app.scheduleSettingsSave()
	c.bumpRev()
}

func (c *promptReviewController) clampIndex(length int) {
	if selected := c.selectedSignal().Peek(); selected < 0 || selected >= length {
		c.setSelected(0)
	}
}

func (c *promptReviewController) selectedSignal() *ui.Signal[int] { return &c.selectedSig }

func (c *promptReviewController) bumpRev() {
	writeSignal(c.app, &c.rev, c.rev.Peek()+1)
}

func (c *promptReviewController) setSelected(index int) {
	if c.selectedSig.Peek() != index {
		writeSignal(c.app, &c.selectedSig, index)
	}
}
