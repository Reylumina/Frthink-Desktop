package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/promptsview"
	"frthink/internal/design"
	"frthink/internal/engine/runtime"
	"frthink/internal/kit"
)

// promptReviewController holds the prompt review page's selected snapshot index.
type promptReviewController struct {
	app         *App
	selectedSig ui.Signal[int]
	// rev wakes the prompt review page when snapshots are deleted or cleared.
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
			Snapshots: snapshots,
			Selected:  c.selectedSignal(),
			OnSelect:  c.setSelected,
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
