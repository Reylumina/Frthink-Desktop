package readerview

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

func chapters(props Props, compact bool) {
	c := ui.Current()
	searchable := len(props.Chapters) > 6
	query := ui.NewSignal("")
	column := ui.Column().Style(
		style.Gap(design.Space2),
		style.Padding(design.Space3),
		style.Radius(design.RadiusSheet),
		kit.MotionOverlay,
		kit.DeskCardStyle(c),
	)
	if compact {
		height := float32(170)
		if searchable {
			height = 210
		}
		column.Style(style.Width(style.Fill), style.Height(height))
	} else {
		column.Style(style.Width(240), style.Height(style.Fill))
	}
	column.Children(func() {
		chapterDrawerHeader(len(props.Chapters))
		if len(props.Chapters) == 0 {
			chapterDrawerEmpty()
			return
		}
		if searchable {
			kit.SearchField(query, "搜索章节").Style(style.Width(style.Fill))
		}
		ui.Dynamic(func() {
			queryText := strings.ToLower(strings.TrimSpace(query.Get()))
			filtered := filterChapters(props.Chapters, queryText)
			if len(filtered) == 0 {
				chapterDrawerNoMatch()
				return
			}
			chapterDrawerList(c, props, filtered)
		})
	})
}

func chapterDrawerHeader(count int) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(0, design.Space1),
		style.Align(style.Center),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Text("目录").Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(600),
			style.Grow(1),
			kit.TextInk(),
			style.MaxLines(1),
		)
		ui.Textf("%d 章", count).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontFeatures("tnum"),
			style.NoShrink(true),
			kit.TextTertiary(),
		)
	})
}

func chapterDrawerEmpty() {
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
			kit.TextMuted(),
		)
		ui.Text("添加章节标题后自动生成目录。").Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextTertiary(),
		)
	})
}

func chapterDrawerNoMatch() {
	ui.Text("没有匹配的章节").Style(
		style.FontSize(design.TypeCaptionSize),
		kit.TextMuted(),
		style.Padding(design.Space2, design.Space1),
	)
}

func filterChapters(chapters []models.Chapter, query string) []models.Chapter {
	if query == "" {
		return chapters
	}
	filtered := make([]models.Chapter, 0, len(chapters))
	for _, chapter := range chapters {
		if strings.Contains(strings.ToLower(chapter.Title), query) {
			filtered = append(filtered, chapter)
		}
	}
	return filtered
}

func chapterDrawerList(c *ui.Context, props Props, chapters []models.Chapter) {
	list := ui.List(chapters, func(chapter models.Chapter) string { return chapter.ID }, func(chapter models.Chapter, _ ui.ListRow) {
		chapterDrawerRow(c, props, chapter)
	})
	list.RowLabel(func(chapter models.Chapter) string { return chapter.Title }).Scrollbars(false).Style(
		style.Grow(1),
		style.MinHeight(0),
	)
	if props.CurrentChapterID == "" {
		return
	}
	for i, chapter := range chapters {
		if chapter.ID == props.CurrentChapterID {
			list.ScrollTo(i, style.Center)
			return
		}
	}
}

func chapterDrawerRow(c *ui.Context, props Props, chapter models.Chapter) {
	current := props.CurrentChapterID != "" && chapter.ID == props.CurrentChapterID
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Height(36),
		style.Padding(0, design.Space2, 0, design.Space1),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Radius(design.RadiusTight),
		kit.MotionSurface,
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			if current {
				return style.Background(p.Selected)
			}
			return style.Hover(style.Background(p.Hover))
		}),
	}
	row := kit.Clickable().Label(chapter.Title).Style(rowStyle...).FocusRing(false).AccessSelected(current)
	row.Children(func() {
		ui.Box().Style(
			style.Width(2),
			style.Height(16),
			style.Radius(1),
			style.Background(kit.DeskColor(c, func(p design.Palette) style.Color {
				if current {
					return p.Accent
				}
				return style.Transparent
			})),
		)
		weight := 400
		if current {
			weight = 600
		}
		ui.Text(chapter.Title).Style(
			style.FontSize(design.TypeSmallSize),
			style.LineHeight(design.TypeSmallLine),
			style.FontWeight(style.Weight(weight)),
			style.MaxLines(1),
			style.Grow(1),
			style.MinWidth(0),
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
	width := textWidth(props)
	if props.TranslationMode {
		translatedTextBody(props, typography, width)
		return
	}
	originalTextBody(props, typography, width)
}

func textWidth(props Props) float32 {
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
		emptyState(kit.IconTranslate, "暂无译文", "先在翻译工作台完成翻译。", "前往翻译工作台", props.OnGoTranslate)
		return
	}
	indexes := make([]int, len(translated))
	for i := range indexes {
		indexes[i] = i
	}
	list := ui.List(indexes, func(index int) int {
		return translated[index].UTF16
	}, func(index int, _ ui.ListRow) {
		translatedParagraphRow(props, index, translated[index], typography, width)
	}).RowLabel(func(index int) string {
		return textutil.Preview(translated[index].Text, 40)
	})
	list.Style(style.Padding(design.Space6, 0, design.Space6, 0), style.Grow(1)).Scrollbars(false)
	if props.OnListReady != nil {
		props.OnListReady(list)
	}
	if props.PendingJumpRow > 0 && props.PendingJumpRow <= len(translated) {
		list.ScrollTo(props.PendingJumpRow-1, style.Start)
		if props.OnJumpConsumed != nil {
			props.OnJumpConsumed()
		}
	}
}

func translatedParagraphRow(props Props, index int, paragraph models.Paragraph, typography Typography, width float32) {
	currentMatch := isCurrentMatch(props, index)
	text := paragraph.Text
	if props.TranslationChineseQuotes {
		text = convertChineseQuotes(text)
	}
	if props.TranslationTypeset {
		text = textutil.Indent(text)
	}
	ui.Row().Style(
		style.Justify(style.Center),
		style.Padding(0, 0, float32(typography.ParagraphGap), 0),
	).Children(func() {
		ui.Column().Style(style.Width(width)).Children(func() {
			ui.Text(text).Style(paragraphStyle(typography, currentMatch)...)
		})
	})
}

// convertChineseQuotes converts paired straight ASCII quotes to Chinese curly quotes.
func convertChineseQuotes(text string) string {
	if !strings.ContainsAny(text, "\"'") {
		return text
	}
	runes := []rune(text)
	var b strings.Builder
	b.Grow(len(text))
	openDouble := true
	openSingle := true
	for i, r := range runes {
		switch r {
		case '"':
			if openDouble {
				b.WriteRune('“')
			} else {
				b.WriteRune('”')
			}
			openDouble = !openDouble
		case '\'':
			if i > 0 && i+1 < len(runes) && isASCIIAlphaNum(runes[i-1]) && isASCIIAlphaNum(runes[i+1]) {
				b.WriteRune(r)
				continue
			}
			if openSingle {
				b.WriteRune('‘')
			} else {
				b.WriteRune('’')
			}
			openSingle = !openSingle
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isASCIIAlphaNum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func originalTextBody(props Props, typography Typography, width float32) {
	c := ui.Current()
	count := 0
	if props.ParagraphCount != nil {
		count = props.ParagraphCount()
	}
	if count == 0 {
		emptyState(kit.IconRead, "暂无正文", "写作内容会自动在此排版显示。", "", nil)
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
		paragraphRow(c, props, index, typography, width)
	}).RowLabel(func(index int) string {
		return paragraphLabel(props, index)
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

func emptyState(glyph *ui.SVG, title, detail, action string, onAction func()) {
	ui.Column().Style(
		style.Grow(1),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Padding(design.Space6),
	).Children(func() {
		kit.EmptyState(glyph, title, detail, action, onAction)
	})
}

func paragraphRow(c *ui.Context, props Props, index int, typography Typography, width float32) {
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
				titleBlock(c, props, typography)
			}
			if chapterHeading(props, paragraph, typography) {
				return
			}
			ui.Text(textutil.Indent(paragraph.Text)).Style(paragraphStyle(typography, currentMatch)...)
		})
	})
}

func titleBlock(c *ui.Context, props Props, typography Typography) {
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
		ui.Textf("%d 章 · %s 字", len(props.Chapters), textutil.FormatCount(props.WordCount)).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontFeatures("tnum"),
			kit.TextTertiary(),
		)
		ui.Box().Style(
			style.Width(28),
			style.Height(2),
			style.Radius(design.RadiusPill),
			style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent.Alpha(0.55) })),
		)
	})
}

func chapterHeading(props Props, paragraph models.Paragraph, typography Typography) bool {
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

func paragraphStyle(typography Typography, currentMatch bool) []style.Attr {
	bodyStyle := []style.Attr{
		style.Font(typography.FontFamily),
		style.FontSize(float32(typography.FontSize)),
		style.LineHeight(float32(typography.LineHeight)),
		style.Width(style.Fill),
	}
	if currentMatch {
		return append(bodyStyle, kit.TextAccent())
	}
	return append(bodyStyle, style.TextColor(style.Palette.Text))
}

func paragraphLabel(props Props, index int) string {
	if props.ParagraphAt == nil {
		return ""
	}
	paragraph, _ := props.ParagraphAt(index)
	return textutil.Preview(paragraph.Text, 40)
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
