package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/promptsview"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// promptReviewPage shows the exact messages stored before each request.
func (a *App) promptReviewPage(id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		c := ui.Current()
		ui.Column().Style(kit.CenterFillStyle).Children(func() {
			ui.Text("正在打开提示词…").Style(
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	snapshots := s.Payload.RequestSnapshots
	a.clampPromptIndex(len(snapshots))
	promptsview.Render(promptsview.Props{
		Snapshots: snapshots,
		Selected:  a.selectedPromptSignal(),
		OnSelect:  a.setSelectedPrompt,
		OnDelete: func(snapshotID string) {
			if s := a.session; s != nil {
				s.deleteRequestSnapshots(a, []string{snapshotID})
				a.Toast("已删除这条记录")
				a.Invalidate()
			}
		},
		OnClear: func() {
			if s := a.session; s != nil {
				a.askConfirm("清空请求记录？", "只清理回看记录，之后的请求不受影响。", true, func() {
					s.clearRequestSnapshots(a)
					a.setSelectedPrompt(0)
					a.Toast("已清空请求记录")
					a.Invalidate()
				})
			}
		},
		ContentWidth: a.contentWidth(),
		UIFont:       a.uiFontFamily(),
		Narrow:       isNarrow(),
		OnBack:       func() { a.goBack("/write/" + id) },
		OnCopy:       func(text, _ string) { a.copyMessageText(text) },
	})
}

func (a *App) clampPromptIndex(length int) {
	if a.selectedPrompt < 0 || a.selectedPrompt >= length {
		a.setSelectedPrompt(0)
	}
}

func (a *App) selectedPromptSignal() *ui.Signal[int] {
	if a.selectedPromptSig == nil || a.selectedPromptSig.Peek() != a.selectedPrompt {
		a.selectedPromptSig = ui.NewSignal(a.selectedPrompt)
	}
	return a.selectedPromptSig
}

func (a *App) setSelectedPrompt(index int) {
	a.selectedPrompt = index
	if a.selectedPromptSig == nil {
		a.selectedPromptSig = ui.NewSignal(index)
	} else if a.selectedPromptSig.Peek() != index {
		a.selectedPromptSig.Set(index)
	}
}
