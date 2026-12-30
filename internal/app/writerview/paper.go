package writerview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// Paper is the conversation's flat work plane. Paper language belongs to the
// manuscript and reader; the writing desk needs only a readable measure and
// generous turn spacing, not a second framed object inside the window.
func Paper() ui.Element {
	return ui.Column()
}

// SheetRule is the hairline that divides a chapter head from its prose and the
// composer from the transcript. It uses the semantic Rule color so all six
// desks keep the same contrast.
func SheetRule() {
	c := ui.Current()
	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(1),
		style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Rule })),
	)
}

// SendButton is the one solid primary action on the page. MyGo's stock primary
// button is only filled while the window is emphasized, so the accent is set
// explicitly; a background window otherwise shows an outlined button.
func SendButton(label string, height float32) ui.Element {
	return kit.PrimaryButtonHeight(label, height)
}

// ManuscriptBarState captures the live manuscript progress bar readout.
type ManuscriptBarState struct {
	ChapterIndex  int
	TotalChapters int
	Fraction      float64
	Loading       bool
	ErrTitle      string
	ErrMsg        string
	Visible       bool
}

// ManuscriptBarProps configures the live manuscript scroll progress bar.
type ManuscriptBarProps struct {
	State          func() ManuscriptBarState
	ShowChapterNav bool
	OnStepChapter  func(delta int)
}

// ManuscriptProgressBar renders the live manuscript scroll progress bar.
// Split preview enables 上一章/下一章 controls; the full-screen manuscript page
// uses the sidebar TOC instead.
func ManuscriptProgressBar(props ManuscriptBarProps) {
	c := ui.Current()
	if props.State == nil {
		return
	}
	// Seeding from the caret must not subscribe the writer page to selection.
	bar := ui.NewSignal(ui.Untrack(props.State))
	ui.AfterFrame(func() {
		next := props.State()
		if next != bar.Peek() {
			bar.Set(next)
		}
	})
	ui.Dynamic(func() {
		cur := bar.Get()
		if cur.ErrMsg != "" {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Padding(design.Space2, design.Space6),
			).Children(func() {
				kit.ErrorCallout(cur.ErrTitle, cur.ErrMsg, "", nil)
			})
		}
		if !cur.Visible {
			return
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.MinHeight(38),
			style.Padding(design.Space1, design.Space6),
			style.Gap(design.Space3),
			style.Align(style.Center),
			style.BorderWidth(0, 0, 1, 0),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.Of(
					style.Background(p.Field.Alpha(0.42)),
					style.BorderColor(p.RuleFaint),
				)
			}),
		).Children(func() {
			manuscriptChapterNav(c, cur, props.ShowChapterNav, props.OnStepChapter)
			manuscriptScrollTrack(c, cur)
			if cur.Loading {
				kit.Spinner(kit.SpinnerRing, 14).Label("正在载入章节")
			}
		})
	})
}

func manuscriptChapterNav(c *ui.Context, cur ManuscriptBarState, showButtons bool, onStep func(int)) {
	if cur.TotalChapters <= 0 {
		return
	}
	idx := max(cur.ChapterIndex, 0)
	if showButtons {
		kit.TextAction("上一章").Style(
			style.FontSize(design.TypeCaptionSize),
			style.Height(24),
			style.NoShrink(true),
		).Disabled(idx <= 0).OnClick(func() {
			if onStep != nil {
				onStep(-1)
			}
		})
	}
	ui.Textf("第 %d/%d 章", idx+1, cur.TotalChapters).Style(
		style.FontSize(design.TypeCaptionSize),
		style.FontWeight(500),
		style.FontFeatures("tnum"),
		style.MaxLines(1),
		style.NoShrink(true),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
	if showButtons {
		kit.TextAction("下一章").Style(
			style.FontSize(design.TypeCaptionSize),
			style.Height(24),
			style.NoShrink(true),
		).Disabled(idx >= cur.TotalChapters-1).OnClick(func() {
			if onStep != nil {
				onStep(1)
			}
		})
	}
}

func manuscriptScrollTrack(c *ui.Context, cur ManuscriptBarState) {
	ui.Row().Style(
		style.Grow(1),
		style.MinWidth(60),
		style.Gap(design.Space2),
		style.Align(style.Center),
	).Children(func() {
		ui.ProgressBar(cur.Fraction).Label("当前滚动进度").Style(
			style.Grow(1),
			style.Height(4),
			style.Radius(design.RadiusPill),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.Of(
					style.Background(p.Rule),
					style.TextColor(p.Accent),
				)
			}),
		)
		ui.Textf("%.1f%%", cur.Fraction*100).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontFeatures("tnum"),
			style.NoShrink(true),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
		)
	})
}

// ManuscriptSidebarProps configures the split manuscript sidebar sheet.
type ManuscriptSidebarProps struct {
	ChapterTitle func() string
	OnClose      func()
	Bar          ManuscriptBarProps
	RenderEditor func()
}

// ManuscriptSidebar renders the right-hand manuscript preview sheet beside chat.
func ManuscriptSidebar(props ManuscriptSidebarProps) {
	c := ui.Current()
	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.MinWidth(0),
		style.MinHeight(0),
		style.BorderWidth(0, 0, 0, 1),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderColor(p.RuleSubtle),
			)
		}),
	).Children(func() {
		manuscriptSidebarHeader(props.ChapterTitle, props.OnClose)
		ManuscriptProgressBar(props.Bar)
		ui.Column().Style(
			style.Grow(1),
			style.MinHeight(0),
			style.Width(style.Fill),
			style.Padding(design.Space4, design.Space6),
		).Children(func() {
			if props.RenderEditor != nil {
				props.RenderEditor()
			}
		})
	})
}

func manuscriptSidebarHeader(title func() string, onClose func()) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Height(design.ControlHeightRow),
		style.Padding(0, design.Space4, 0, design.Space5),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.BorderWidth(0, 0, 1, 0),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderColor(p.RuleSubtle),
			)
		}),
	).Children(func() {
		ui.Text(title).Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(600),
			style.MaxLines(1),
			style.Grow(1),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
		)
		kit.IconButton(kit.IconX, "收起").Tooltip("收起正文分栏").OnClick(func() {
			if onClose != nil {
				onClose()
			}
		})
	})
}
