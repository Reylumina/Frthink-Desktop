package libraryview

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// Cover holds the artwork for one book card: a decoded image when the owner
// has one, otherwise the hue used to draw the placeholder cloth cover.
type Cover struct {
	Source ui.ImageSource
	Hue    float64
}

// Shelf card geometry, in DIP. A card is a cover with its title beneath it, the
// shape a shelf has on paper, so a library of one book reads as a shelf rather
// than as a page with a hole in it.
const (
	CardWidth        float32 = 168
	CoverWidth       float32 = 144
	CoverHeight      float32 = 192
	CoverThumbWidth  float32 = 48
	CoverThumbHeight float32 = 62
	captionHeight    float32 = 17
	// Card = 2*Space2 padding + cover + gap + caption; each grid row adds RowGap.
	CardHeight = 2*design.Space2 + CoverHeight + design.Space2 + captionHeight
	RowGap     = design.Space5
	RowHeight  = CardHeight + RowGap
)

func contextMenu(p Props, target ui.Element, project models.Project) {
	run := func(callback func(models.Project)) func() {
		return func() {
			if callback != nil {
				callback(project)
			}
		}
	}
	target.PopoverMenu(func(menu *ui.Menu) {
		if project.IsTrashed() {
			menu.Item("恢复").OnClick(run(p.OnRestore))
			menu.Separator()
			menu.Item("永久删除").Danger().OnClick(run(p.OnDeleteForever))
			return
		}
		menu.Item("继续写").OnClick(run(p.OnOpen))
		menu.Item("阅读").OnClick(run(p.OnRead))
		menu.Item("分支").OnClick(run(p.OnBranches))
		menu.Item("编辑信息").OnClick(run(p.OnEditInfo))
		menu.Separator()
		// Two ways of taking the book away, grouped because they are file-level
		// operations on a book the author has not opened.
		menu.Submenu("导出", func(menu *ui.Menu) {
			menu.Item("书项目 JSON").OnClick(run(p.OnExportJSON))
			menu.Item("正文 Markdown").OnClick(run(p.OnExportMarkdown))
		})
		menu.Separator()
		menu.Item("重置本书…").OnClick(run(p.OnReset))
		menu.Item("移到回收站").Danger().OnClick(run(p.OnTrash))
	})
}

// heroCard highlights the most recently edited book at the top of the shelf
// with its synopsis, stats, and primary Continue action.
func heroCard(p Props, project models.Project) {
	c := ui.Current()
	hero := ui.Row().Style(
		style.Width(style.Fill),
		style.NoShrink(true),
		style.Padding(design.Space6),
		style.Gap(design.Space6),
		style.Radius(design.RadiusSheet),
		style.Align(style.Center),
		kit.DeskCardStyle(c),
	)
	hero.Children(func() {
		BookCover(project, coverFor(p, project), 84, 116)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space2)).Children(func() {
			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.Text("最近在写").Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontWeight(600),
					style.MaxLines(1),
					kit.TextAccent(),
				)
				ui.Text("·").Style(
					style.FontSize(design.TypeCaptionSize),
					kit.TextTertiary(),
				)
				ui.Text(bookSubtitle(project)).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontFeatures("tnum"),
					kit.TextTertiary(),
				)
			})
			ui.Text(project.Title).Style(
				style.Font(p.UIFont),
				pageTitleSizeStyle(c),
				style.LineHeight(design.TypeTitleLine),
				style.FontWeight(600),
				style.MaxLines(1),
				kit.TextInk(),
			)
			if synopsis := strings.TrimSpace(project.Synopsis); synopsis != "" {
				ui.Text(preview(synopsis, 90)).Style(
					style.FontSize(design.TypeSmallSize),
					style.MaxLines(2),
					kit.TextMuted(),
				)
			}
		})
		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.QuietButton("阅读").OnClick(func() {
				if p.OnRead != nil {
					p.OnRead(project)
				}
			})
			kit.PrimaryButton("继续写").OnClick(func() {
				if p.OnOpen != nil {
					p.OnOpen(project)
				}
			})
		})
	})
}

func bookCard(p Props, project models.Project) {
	c := ui.Current()
	card := kit.Clickable().Key(project.ID).Label(project.Title).Style(
		style.Width(CardWidth),
		style.Padding(design.Space2),
		style.Gap(design.Space2),
		style.Radius(design.RadiusSheet),
		style.Background(style.Transparent),
		style.Pressed(style.Scale(0.98)),
		kit.MotionSurface,
		kit.HoverBg(),
	)
	contextMenu(p, card, project)
	card.Children(func() {
		// Stack the cover over its caption so the 144-DIP cover does not leave the
		// title a sliver beside it inside the button's row direction.
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Start)).Children(func() {
			ui.Box().Style(style.Width(CoverWidth), style.Height(CoverHeight)).Children(func() {
				BookCover(project, coverFor(p, project), CoverWidth, CoverHeight)
				ui.Box().Style(
					style.Position(style.Absolute),
					style.Right(design.Space2),
					style.Bottom(design.Space2),
					style.Padding(2, design.Space2),
					style.Radius(design.RadiusPill),
					style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Sheet.Alpha(0.92) })),
					style.BorderWidth(1),
					kit.BorderRule(),
					style.Opacity(0),
					style.GroupHover(style.Opacity(1)),
					kit.MotionOverlay,
				).Children(func() {
					ui.Text("继续写").Style(
						style.FontSize(design.TypeCaptionSize),
						style.FontWeight(600),
						kit.TextAccent(),
					)
				})
			})
			ui.Column().Style(style.Width(CoverWidth), style.Gap(design.Space1)).Children(func() {
				// The title is printed on the cover, so only the size and date sit here.
				ui.Text(bookSubtitle(project)).Style(
					style.FontSize(design.TypeCaptionSize),
					style.LineHeight(design.TypeCaptionLine),
					style.MaxLines(1),
					style.FontFeatures("tnum"),
					kit.TextTertiary(),
				)
			})
		})
	})
	card.OnClick(func() {
		if p.OnOpen != nil {
			p.OnOpen(project)
		}
	})
}

func coverFor(p Props, project models.Project) Cover {
	if p.Cover != nil {
		return p.Cover(project)
	}
	return Cover{Hue: design.CoverHue(project.ID, nil)}
}

// BookCover draws a book's cover as a rounded rectangle: its image when it has
// one, otherwise the gradient with one default book mark and the title under it.
// Tiles under 64 DIP are too small for text and carry the mark alone.
func BookCover(project models.Project, cover Cover, width, height float32) {
	c := ui.Current()
	radius := design.RadiusControl
	if width < 64 {
		radius = design.RadiusTight
	}
	if cover.Source != nil {
		ui.Image(func() ui.ImageSource { return cover.Source }).Fit(ui.Cover).Style(
			style.Width(width),
			style.Height(height),
			style.Radius(radius),
		)
		return
	}
	hue := cover.Hue
	ink := kit.DeskColor(c, func(p design.Palette) style.Color {
		_, _, ink, _ := design.CoverStyle(p, hue)
		return ink
	})
	box := ui.Box().Style(
		style.Width(width),
		style.Height(height),
		style.Radius(radius),
		style.Overflow(style.Clip),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			top, bottom, _, edge := design.CoverStyle(p, hue)
			return style.Of(
				ui.GradientFill(ui.LinearGradient{
					Angle: 155,
					Oklab: true,
					Stops: []ui.GradientStop{
						{Color: top, At: 0},
						{Color: top.Mix(bottom, 0.45), At: 0.5},
						{Color: bottom, At: 1},
					},
				}),
				style.BorderWidth(1),
				style.BorderColor(edge),
			)
		}),
	)
	box.Children(func() {
		if width < 64 {
			mark := width * 0.62
			ui.Box().Style(kit.CenterFillStyle).Children(func() {
				ui.Icon(kit.IconCoverBook).Style(style.Width(mark), style.Height(mark), style.TextColor(ink))
			})
			return
		}
		// Soft upper-left paper sheen using Oklab radial gradient.
		ui.Box().Style(
			kit.AbsoluteFillStyle,
			ui.GradientFill(ui.RadialGradient{
				Center: ui.Point{X: 0.25, Y: 0.2},
				Oklab:  true,
				Stops: []ui.GradientStop{
					{Color: style.RGBA(255, 255, 255, 0.10), At: 0},
					{Color: style.Transparent, At: 1},
				},
			}),
		).PassThrough(true)
		mark := min(float32(40), width*0.3)
		ui.Column().Style(
			kit.CenterFillStyle,
			style.Padding(design.Space3),
			style.Gap(design.Space3),
		).Children(func() {
			ui.Icon(kit.IconCoverBook).Style(style.Width(mark), style.Height(mark), style.TextColor(ink))
			ui.Text(strings.TrimSpace(project.Title)).Style(
				style.FontSize(design.TypeSmallSize),
				style.LineHeight(design.TypeSmallLine),
				style.FontWeight(600),
				style.TextColor(ink),
				style.TextAlign(style.Center),
				style.MaxLines(3),
				style.Width(style.Fill),
			)
		})
	})
}

func bookSubtitle(project models.Project) string {
	count := 0
	if project.BodyCharacterCount != nil {
		count = *project.BodyCharacterCount
	}
	return fmt.Sprintf("%s 字 · %s", formatCount(count), project.UpdatedAt.Format("01-02 15:04"))
}

func formatCount(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f 万", float64(n)/10000)
	}
	return fmt.Sprintf("%d", n)
}

func preview(text string, limit int) string {
	limit = max(limit, 0)
	if !strings.ContainsAny(text, "\r\n") {
		clipped, truncated := clipRunes(text, limit)
		if truncated {
			return clipped + "…"
		}
		return clipped
	}
	var b strings.Builder
	runes := 0
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == '\r' || r == '\n' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if b.Len() > 0 {
			if runes >= limit {
				b.WriteString("…")
				return b.String()
			}
			b.WriteString("；")
			runes++
		}
		clipped, truncated := clipRunes(part, limit-runes)
		b.WriteString(clipped)
		runes += utf8.RuneCountInString(clipped)
		if truncated {
			b.WriteString("…")
			return b.String()
		}
	}
	return b.String()
}

// clipRunes returns at most limit runes from the start of text and reports
// whether text had more runes than fit.
func clipRunes(text string, limit int) (string, bool) {
	runes := 0
	for offset := range text {
		if runes == limit {
			return text[:offset], true
		}
		runes++
	}
	return text, false
}
