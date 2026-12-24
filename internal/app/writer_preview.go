package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

// manuscriptPreviewVisible reports whether the split manuscript fits beside chat.
func (a *App) manuscriptPreviewVisible() bool {
	if isNarrow() || a.focusMode || a.previewHidden {
		return false
	}
	w := a.pageWidth()
	if a.previewOpenForced {
		return w >= 900
	}
	return w >= 1080
}

type manuscriptBarState struct {
	chapterIndex  int
	totalChapters int
	fraction      float64
	loading       bool
	errTitle      string
	errMsg        string
	visible       bool
}

func manuscriptBarStateFor(s *Session) manuscriptBarState {
	if s == nil {
		return manuscriptBarState{}
	}
	errTitle, errMsg := s.bodyError()
	state := manuscriptBarState{
		totalChapters: len(s.Payload.Chapters),
		chapterIndex:  currentChapterIndexForScroll(s),
		loading:       s.bodyExpandRunning,
		errTitle:      errTitle,
		errMsg:        errMsg,
	}
	if pct, ok := manuscriptScrollPercent(s); ok {
		state.fraction = pct / 100
		state.visible = true
	}
	state.visible = state.visible || state.totalChapters > 0 || state.loading
	return state
}

// manuscriptProgressBar renders the live manuscript scroll progress bar.
// Split preview enables 上一章/下一章 controls; the full-screen manuscript page
// uses the sidebar TOC instead.
func (a *App) manuscriptProgressBar(s *Session, showChapterNav bool) {
	c := ui.Current()
	if s == nil {
		return
	}
	bar := ui.NewSignal(manuscriptBarStateFor(s))
	ui.AfterFrame(func() {
		next := manuscriptBarStateFor(s)
		if next != bar.Peek() {
			bar.Set(next)
		}
	})
	ui.Dynamic(func() {
		cur := bar.Get()
		if cur.errMsg != "" {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Padding(Space2, Space6),
			).Children(func() {
				kit.ErrorCallout(cur.errTitle, cur.errMsg, "", nil)
			})
		}
		if !cur.visible {
			return
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.MinHeight(38),
			style.Padding(Space1, Space6),
			style.Gap(Space3),
			style.Align(style.Center),
			style.BorderWidth(0, 0, 1, 0),
			deskStyle(c, func(p palette) style.Attr {
				return style.Of(
					style.Background(p.Field.Alpha(0.42)),
					style.BorderColor(p.RuleFaint),
				)
			}),
		).Children(func() {
			a.manuscriptChapterNav(c, s, bar, cur, showChapterNav)
			manuscriptScrollTrack(c, cur)
			if cur.loading {
				kit.Spinner(kit.SpinnerRing, 14).Label("正在载入章节")
			}
		})
	})
}

func (a *App) manuscriptChapterNav(c *ui.Context, s *Session, bar *ui.Signal[manuscriptBarState], cur manuscriptBarState, showButtons bool) {
	if cur.totalChapters <= 0 {
		return
	}
	idx := max(cur.chapterIndex, 0)
	if showButtons {
		textAction("上一章").Style(
			style.FontSize(TypeCaptionSize),
			style.Height(24),
			style.NoShrink(true),
		).Disabled(idx <= 0).OnClick(func() {
			target := max(bar.Peek().chapterIndex-1, 0)
			a.jumpToEditorChapter(s, target)
		})
	}
	ui.Textf("第 %d/%d 章", idx+1, cur.totalChapters).Style(
		style.FontSize(TypeCaptionSize),
		style.FontWeight(500),
		style.FontFeatures("tnum"),
		style.MaxLines(1),
		style.NoShrink(true),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
	)
	if showButtons {
		textAction("下一章").Style(
			style.FontSize(TypeCaptionSize),
			style.Height(24),
			style.NoShrink(true),
		).Disabled(idx >= cur.totalChapters-1).OnClick(func() {
			latest := bar.Peek()
			target := min(max(latest.chapterIndex, 0)+1, latest.totalChapters-1)
			a.jumpToEditorChapter(s, target)
		})
	}
}

func manuscriptScrollTrack(c *ui.Context, cur manuscriptBarState) {
	ui.Row().Style(
		style.Grow(1),
		style.MinWidth(60),
		style.Gap(Space2),
		style.Align(style.Center),
	).Children(func() {
		ui.ProgressBar(cur.fraction).Label("当前滚动进度").Style(
			style.Grow(1),
			style.Height(4),
			style.Radius(RadiusPill),
			deskStyle(c, func(p palette) style.Attr {
				return style.Of(
					style.Background(p.Rule),
					style.TextColor(p.Accent),
				)
			}),
		)
		ui.Textf("%.1f%%", cur.fraction*100).Style(
			style.FontSize(TypeCaptionSize),
			style.FontFeatures("tnum"),
			style.NoShrink(true),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
		)
	})
}

// manuscriptPreview embeds the real manuscript editor beside the conversation
// so the author has full editing, selection, rewrite, chapter styling, and
// auto-save in split view. Its title and close button live in the unified
// writer header directly above.
func (a *App) manuscriptPreview(s *Session) {
	c := ui.Current()
	ui.Column().Style(
		style.Height(style.Fill),
		style.BorderWidth(0, 0, 0, 1),
		deskStyle(c, func(p palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderColor(p.RuleSubtle),
			)
		}),
	).Children(func() {
		a.manuscriptProgressBar(s, true)
		ui.Column().Style(
			style.Grow(1),
			style.MinHeight(0),
			style.Width(style.Fill),
			style.Padding(Space4, Space6),
		).Children(func() {
			a.manuscriptEditor(s).Style(style.Grow(1), style.Width(style.Fill))
		})
	})
}
