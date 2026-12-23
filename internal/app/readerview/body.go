package readerview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

func chapters(props Props, compact bool) {
	c := ui.Current()
	column := ui.Column().Style(
		style.Gap(design.Space2),
		style.Padding(design.Space3),
		style.Radius(design.RadiusSheet),
		kit.MotionOverlay,
		kit.DeskCardStyle(c),
	)
	if compact {
		column.Style(style.Width(style.Fill), style.Height(170))
	} else {
		column.Style(style.Width(240), style.Height(style.Fill))
	}
	column.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("目录").Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(600),
				style.Grow(1),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
			)
			ui.Textf("%d 章", len(props.Chapters)).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontFeatures("tnum"),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
			)
		})
		if len(props.Chapters) == 0 {
			ui.Column().Style(
				style.Grow(1),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Padding(design.Space4),
				style.Gap(design.Space1),
			).Children(func() {
				ui.Text("暂无章节").Style(
					style.FontSize(design.TypeSmallSize),
					style.FontWeight(600),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				)
				ui.Text("添加章节标题后自动生成目录。").Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				)
			})
			return
		}
		ui.List(props.Chapters, func(chapter models.Chapter) string { return chapter.ID }, func(chapter models.Chapter, _ ui.ListRow) {
			current := chapter.ID == props.CurrentChapterID
			rowStyle := []style.Attr{
				style.Width(style.Fill),
				style.Padding(design.Space1, design.Space2),
				style.Radius(design.RadiusTight),
				kit.MotionSurface,
			}
			rowStyle = append(rowStyle, kit.DeskStyle(c, func(p design.Palette) style.Attr {
				if current {
					return style.Background(p.Selected)
				}
				return style.Hover(style.Background(p.Hover))
			}))
			row := kit.Clickable().Label(chapter.Title).Style(rowStyle...).FocusRing(false).AccessSelected(current)
			row.Children(func() {
				weight := 400
				if current {
					weight = 600
				}
				ui.Text(chapter.Title).Style(
					style.FontSize(design.TypeSmallSize),
					style.LineHeight(design.TypeSmallLine),
					style.FontWeight(style.Weight(weight)),
					style.MaxLines(1),
					kit.DeskStyle(c, func(p design.Palette) style.Attr {
						color := p.InkMuted
						if current {
							color = p.Ink
						}
						return style.TextColor(color)
					}),
				)
			})
			row.OnClick(func() {
				if props.OnSelectChapter != nil {
					props.OnSelectChapter(chapter)
				}
			})
		}).RowLabel(func(chapter models.Chapter) string { return chapter.Title }).Scrollbars(false).Style(style.Grow(1))
	})
}

func textArea(props Props) {
	modeKey := "read"
	if props.TranslationMode {
		modeKey = "translate"
	}
	ui.Column().Key("reader-mode:"+modeKey).Style(
		style.Grow(1),
		style.Height(style.Fill),
		style.MinHeight(0),
		kit.MotionTabSwap,
	).Children(func() {
		ui.Dynamic(func() {
			props.BodyRev.Get()
			textBody(props)
		})
	})
}

func textBody(props Props) {
	typography := currentTypography(props)
	width := readerTextWidth(props)
	if props.TranslationMode {
		translatedTextBody(props, typography, width)
		return
	}
	originalTextBody(props, typography, width)
}

func readerTextWidth(props Props) float32 {
	width := float32(640)
	if props.TextWidth != nil {
		width = props.TextWidth()
	}
	return width
}

func translatedTextBody(props Props, typography Typography, width float32) {
	var translated []models.Paragraph
	if props.TranslatedParagraphs != nil {
		translated = props.TranslatedParagraphs()
	}
	if len(translated) == 0 {
		readerEmptyState(kit.IconTranslate, "暂无译文", "先在翻译工作台完成翻译。", "前往翻译工作台", props.OnGoTranslate)
		return
	}
	ui.List(translated, func(paragraph models.Paragraph) int { return paragraph.UTF16 }, func(paragraph models.Paragraph, _ ui.ListRow) {
		translatedParagraphRow(paragraph, typography, width)
	}).RowLabel(func(paragraph models.Paragraph) string {
		return previewText(paragraph.Text, 40)
	}).Scrollbars(false).Style(style.Padding(design.Space6, 0, design.Space6, 0), style.Grow(1))
}

func translatedParagraphRow(paragraph models.Paragraph, typography Typography, width float32) {
	ui.Row().Style(
		style.Justify(style.Center),
		style.Padding(0, 0, float32(typography.ParagraphGap), 0),
	).Children(func() {
		ui.Column().Style(style.Width(width)).Children(func() {
			ui.Text(Indent(paragraph.Text)).Style(
				style.Font(typography.FontFamily),
				style.FontSize(float32(typography.FontSize)),
				style.LineHeight(float32(typography.LineHeight)),
				style.TextColor(style.Palette.Text),
				style.Width(style.Fill),
			)
		})
	})
}

func originalTextBody(props Props, typography Typography, width float32) {
	c := ui.Current()
	count := 0
	if props.ParagraphCount != nil {
		count = props.ParagraphCount()
	}
	if count == 0 {
		readerEmptyState(kit.IconRead, "暂无正文", "写作内容会自动在此排版显示。", "", nil)
		return
	}
	indexes := make([]int, count)
	for i := range indexes {
		indexes[i] = i
	}
	keyFor := func(index int) int { return index }
	if props.ParagraphUTF16 != nil {
		keyFor = props.ParagraphUTF16
	}
	list := ui.List(indexes, keyFor, func(index int, _ ui.ListRow) {
		readerParagraphRow(c, props, index, typography, width)
	}).RowLabel(func(index int) string {
		return readerParagraphLabel(props, index)
	})
	list.Style(style.Padding(design.Space4, 0, design.Space8, 0), style.Grow(1)).Scrollbars(false)
	if props.OnListReady != nil {
		props.OnListReady(list)
	}
	if props.PendingJumpRow > 0 && props.PendingJumpRow <= count {
		list.ScrollTo(props.PendingJumpRow-1, style.Start)
		if props.OnJumpConsumed != nil {
			props.OnJumpConsumed()
		}
	}
}

func readerEmptyState(glyph *ui.SVG, title, detail, action string, onAction func()) {
	ui.Column().Style(
		style.Grow(1),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Padding(design.Space6),
	).Children(func() {
		kit.EmptyState(glyph, title, detail, action, onAction)
	})
}

func readerParagraphRow(c *ui.Context, props Props, index int, typography Typography, width float32) {
	if props.ParagraphAt == nil {
		return
	}
	paragraph, _ := props.ParagraphAt(index)
	currentMatch := isCurrentMatch(props, index)
	ui.Row().Style(
		style.Justify(style.Center),
		style.Padding(0, 0, float32(typography.ParagraphGap), 0),
	).Children(func() {
		ui.Column().Style(style.Width(width)).Children(func() {
			if index == 0 {
				readerTitleBlock(c, props, typography)
			}
			if readerChapterHeading(props, paragraph, typography) {
				return
			}
			ui.Text(Indent(paragraph.Text)).Style(readerParagraphStyle(c, typography, currentMatch)...)
		})
	})
}

func readerTitleBlock(c *ui.Context, props Props, typography Typography) {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space6, 0, design.Space4, 0),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Text(props.Title).Style(
			style.Font(typography.FontFamily),
			style.FontSize(design.TypeTitleSize),
			style.FontWeight(600),
			style.LineHeight(design.TypeTitleLine),
			style.TextColor(style.Palette.Text),
		)
		ui.Textf("%d 章 · %s 字", len(props.Chapters), formatCount(props.WordCount)).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontFeatures("tnum"),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
		)
		ui.Box().Style(
			style.Width(28),
			style.Height(2),
			style.Radius(design.RadiusPill),
			style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent.Alpha(0.55) })),
		)
	})
}

func readerChapterHeading(props Props, paragraph models.Paragraph, typography Typography) bool {
	var chapter *models.Chapter
	if props.ChapterAt != nil {
		chapter = props.ChapterAt(paragraph.UTF16)
	}
	if chapter == nil || chapter.Location != paragraph.UTF16 {
		return false
	}
	ui.Text(chapter.Title).Style(
		style.Font(typography.FontFamily),
		style.FontSize(design.TypeSubtitleSize),
		style.FontWeight(600),
		style.LineHeight(design.TypeSubtitleLine),
		style.Padding(design.Space8, 0, design.Space4, 0),
		style.TextColor(style.Palette.Text),
	)
	return true
}

func readerParagraphStyle(c *ui.Context, typography Typography, currentMatch bool) []style.Attr {
	bodyStyle := []style.Attr{
		style.Font(typography.FontFamily),
		style.FontSize(float32(typography.FontSize)),
		style.LineHeight(float32(typography.LineHeight)),
		style.Width(style.Fill),
	}
	if currentMatch {
		return append(bodyStyle, style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent })))
	}
	return append(bodyStyle, style.TextColor(style.Palette.Text))
}

func readerParagraphLabel(props Props, index int) string {
	if props.ParagraphAt == nil {
		return ""
	}
	paragraph, _ := props.ParagraphAt(index)
	return previewText(paragraph.Text, 40)
}

func isCurrentMatch(props Props, index int) bool {
	if props.MatchAt == nil || props.MatchCount == nil {
		return false
	}
	total := props.MatchCount()
	if total <= 0 {
		return false
	}
	position := 0
	if props.MatchPosition != nil {
		position = props.MatchPosition()
	}
	return position >= 0 && position < total && props.MatchAt(position) == index
}
