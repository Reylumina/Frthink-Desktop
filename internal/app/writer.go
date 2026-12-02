package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/core/models"
)

// chatMeasure is the reading width of the conversation and the composer. The
// agent harnesses converge on one centered column: the transcript, the input and
// the status share a measure, so the eye does not jump between them. The desk
// runs wider than a phone because a desktop window has the room, and the
// bubbles below cap a single turn inside it.
const chatMeasure float32 = 780

// chatBubbleMax caps one message bubble: wide enough for a paragraph of prose,
// narrow enough that the eye still finds the start of the next line.
const chatBubbleMax float32 = 640

// writer is the 码字机: the conversation is the page, the composer is fixed at
// the bottom, and the manuscript is its own full-screen page. The right column
// is the book's structure, not a second prompt surface.
func (a *App) writer(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开书项目…").TextColor(c.Theme().TextMuted)
		})
		return
	}
	s.Sync(a)
	a.syncBodyTypography(s)
	a.syncManuscriptStyles(s)
	theme := c.Theme()
	s.EditorState.Theme = manuscriptEditorTheme(theme)
	a.md.Theme = a.chatMarkdownTheme(theme)
	narrow := isNarrow(c) || a.pageWidth(c) < 900

	// The header, transcript and composer share one flat work plane. The
	// manuscript and reader own paper; the writing conversation does not.
	ui.Column(c).Fill().Background(deskPalette(theme).Paper).Children(func() {
		a.writerHeader(c, s, narrow)
		if a.focusMode {
			a.manuscript(c, s, narrow)
			return
		}
		// A wide window keeps the manuscript beside the conversation. On iOS the
		// body sits behind a button because a phone shows one column at a time;
		// here both fit, and reading what came before while writing what comes
		// next is the whole task.
		if a.manuscriptPreviewVisible(c) {
			ui.Split(c, &a.previewWidth, func() {
				a.chatColumn(c, s, narrow)
			}, func() {
				a.manuscriptPreview(c, s)
			}).SplitLimits(ui.SplitLimits{
				FirstMin: 520, SecondMin: PreviewMinWidth, SecondMax: PreviewMaxWidth,
			}).SplitReset(PreviewWidth).SplitSecond().SplitGap(0).FillWidth().Grow(1).MinHeight(0)
			return
		}
		if a.writerInspectorVisible(c) {
			ui.Split(c, &a.inspectorWidth, func() {
				a.chatColumn(c, s, narrow)
			}, func() {
				a.writerInspector(c, s)
			}).SplitLimits(ui.SplitLimits{
				FirstMin: 480, SecondMin: InspectorMinWidth, SecondMax: InspectorMaxWidth,
			}).SplitReset(InspectorWidth).SplitSecond().SplitGap(0).FillWidth().Grow(1).MinHeight(0)
			return
		}
		a.chatColumn(c, s, narrow)
	})
	ui.Modal(c, &a.pruneOpen, func() {
		a.pruneDialog(c, s)
	})
}

// chatColumn centers the transcript's measure on one edge-to-edge plane. The
// width limit is typography, not a card: there is no outer rim, radius or shadow.
func (a *App) chatColumn(c *ui.Context, s *Session, narrow bool) {
	ui.Row(c).Grow(1).MinWidth(0).FillHeight().Justify(ui.Center).Children(func() {
		writerPaper(c).Width(a.writerPaperWidth(c)).FillHeight().MinHeight(0).Children(func() {
			a.chatTranscript(c, s)
			a.chatComposer(c, s, narrow)
		})
	})
}

// chatMeasureFor is the width of the centered conversation column. The flat
// plane owns the outer bounds: the measure is what remains after its margins
// and the anchor gutter, so dragging the inspector cannot overflow the prose.
func (a *App) chatMeasureFor(c *ui.Context) float32 {
	width := a.writerPaperWidth(c) - writerPaperInset*2 - writerPaperGutter
	if width > chatMeasure {
		width = chatMeasure
	}
	if width < 260 {
		width = 260
	}
	return width
}

// writerInspectorVisible reports whether the right column fits beside the
// conversation. Below that width the chat keeps the whole pane.
func (a *App) writerInspectorVisible(c *ui.Context) bool {
	if isNarrow(c) || a.focusMode || a.inspectorHidden {
		return false
	}
	return a.pageWidth(c) >= 900
}

// writerPaneWidth is the room the conversation gets after the inspector. The
// Split hands the inspector its own width, so the measure is computed from the
// same numbers rather than read back from the layout.
func (a *App) writerPaneWidth(c *ui.Context) float32 {
	width := a.pageWidth(c)
	if a.writerInspectorVisible(c) {
		width -= a.inspectorWidth + 1
	}
	if a.manuscriptPreviewVisible(c) {
		width -= a.previewWidth + 1
	}
	return width
}

// syncBodyTypography keeps the editor on the same body size and line height
// as the reader. The editor lays out from State on every frame, so assigning
// the values is enough; a settings change takes effect without reloading.
func (a *App) syncBodyTypography(s *Session) {
	size := float32(a.settings.BodyFontSize)
	lineHeight := float32(a.settings.ReaderLineHeight)
	paragraphGap := float32(a.settings.ParagraphGap)
	if s.EditorState.Font.Size == size && s.EditorState.Font.LineHeight == lineHeight && s.EditorState.LineHeight == lineHeight && s.styleParagraphGap == paragraphGap {
		return
	}
	s.EditorState.Font.Size = size
	s.EditorState.Font.LineHeight = lineHeight
	s.EditorState.LineHeight = lineHeight
	s.styleParagraphGap = paragraphGap
	s.lineStylesSet = false
}

func (a *App) writerHeader(c *ui.Context, s *Session, narrow bool) {
	// The header is a chapter head: a title with its controls, then a hairline,
	// then a running head of small tabular metadata. It sits outside the sheet,
	// as a printed book's page furniture does.
	ui.Box(c).FillWidth().Padding(0, a.headerReserve(c), 0, 0).Children(func() {
		ui.Column(c).Width(a.writerBandWidth(c)).AlignSelf(ui.Center).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).
				Padding(Space4, Space6, Space2, Space6).Children(func() {
				a.writerHeaderBody(c, s, narrow)
			})
			a.writerRunningHead(c, s, narrow)
		})
	})
}

// writerRunningHead is the line under the chapter rule. It carries the facts a
// reader needs without turning them into buttons: chapter, length, save state
// and turn count, all in tabular figures.
func (a *App) writerRunningHead(c *ui.Context, s *Session, narrow bool) {
	p := deskPalette(c.Theme())
	meta := make([]string, 0, 4)
	if chapter, ok := chapterAtCursor(s); ok {
		meta = append(meta, chapter.Title)
	}
	meta = append(meta, fmt.Sprintf("正文 %s 字", formatCount(s.WordCount)))
	if !narrow {
		meta = append(meta, saveLabel(s))
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).
		Padding(Space2, Space6, Space2, Space6).Children(func() {
		ui.Text(c, strings.Join(meta, " · ")).FontSize(TypeCaptionSize).
			TextColor(p.InkTertiary).MaxLines(1).FontFeatures("tnum")
		ui.Spacer(c).Grow(1)
		ui.Text(c, fmt.Sprintf("对话 %d 轮", len(chatTurns(s)))).FontSize(TypeCaptionSize).
			TextColor(p.InkTertiary).FontFeatures("tnum")
	})
}

// headerReserve is the room the inspector takes on the right, so the header
// band centers on the pane that is left.
func (a *App) headerReserve(c *ui.Context) float32 {
	reserve := float32(0)
	if a.writerInspectorVisible(c) {
		reserve += a.inspectorWidth + 1
	}
	if a.manuscriptPreviewVisible(c) {
		reserve += a.previewWidth + 1
	}
	return reserve
}

// writerBandWidth is the width the header may use: the manuscript measure, so
// the title and the actions sit over the paper rather than at the edges of a
// maximized window.
func (a *App) writerBandWidth(c *ui.Context) float32 {
	return a.chatMeasureFor(c) + writerPaperGutter
}

// writerHeaderBody lays out the book title beside its actions. The action cluster
// is fixed on the right, so the row reads as a heading with its controls, the way
// a desktop toolbar reads. The metadata lives in the running head below.
func (a *App) writerHeaderBody(c *ui.Context, s *Session, narrow bool) {
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		ui.Text(c, s.Project.Title).FontSize(TypeSubtitleSize).FontWeight(600).
			LineHeight(TypeSubtitleLine).MaxLines(1)
	})
	openManuscript := headerTextButton(c, iconRead, "正文", "正文")
	if openManuscript.Clicked() {
		a.router.Push("/manuscript/" + s.Project.ID)
	}
	rangeAnchor := headerIconButton(c, iconSliders, "范围")
	if rangeAnchor.Clicked() {
		a.bodyMenuOpen = !a.bodyMenuOpen
	}
	ui.PopoverBase(c, rangeAnchor, &a.bodyMenuOpen, func(panel ui.Element) {
		a.bodyMenuPanel(c, s, panel)
	})
	povAnchor := headerTextButton(c, iconEye, "视角", strings.TrimPrefix(povLabel(s), "视角："))
	if povAnchor.Clicked() {
		a.writerPOVOpen = !a.writerPOVOpen
	}
	ui.PopoverBase(c, povAnchor, &a.writerPOVOpen, func(panel ui.Element) {
		a.writerPOVPanel(c, s, panel)
	})
	// One action cluster, right-aligned: the header is a title with its controls,
	// and a spacer that splits those controls into two groups made the row read as
	// two unrelated toolbars.
	selection := s.EditorState.Selection()
	hasSelection := selection.Anchor != selection.Head
	if hasSelection {
		rewriteAnchor := headerIconButton(c, iconPen, "改写")
		if rewriteAnchor.Clicked() {
			a.beginRewrite(s)
		}
		ui.PopoverBase(c, rewriteAnchor, &a.rewriteOpen, func(panel ui.Element) {
			a.rewritePanel(c, s, panel)
		})
	}
	materialsAnchor := headerIconButton(c, iconFolder, "资料")
	if materialsAnchor.Clicked() {
		a.writerMaterialsOpen = !a.writerMaterialsOpen
	}
	ui.PopoverBase(c, materialsAnchor, &a.writerMaterialsOpen, func(panel ui.Element) {
		a.writerMaterialsPanel(c, s, panel)
	})
	moreAnchor := headerIconButton(c, iconMore, "更多")
	if moreAnchor.Clicked() {
		a.writerMoreOpen = !a.writerMoreOpen
	}
	ui.PopoverBase(c, moreAnchor, &a.writerMoreOpen, func(panel ui.Element) {
		a.writerMorePanel(c, s, panel)
	})
	// 剧情走向 lives with the composer now. The header keeps one quiet way
	// back to the inspector when the author hid it.
	if !narrow && a.inspectorHidden {
		if textAction(c, "信息栏").Clicked() {
			a.inspectorHidden = false
			a.Invalidate()
		}
	}
}

func (a *App) manuscript(c *ui.Context, s *Session, narrow bool) {
	theme := c.Theme()
	padding := float32(52)
	if narrow {
		padding = 20
	}
	available := a.pageWidth(c) - padding*2
	width := available
	if limit := bodyMeasure(float64(a.settings.BodyFontSize)); width > limit {
		width = limit
	}
	if width < 280 {
		width = 280
	}
	// The paper is the one white surface in the desk, so the manuscript reads
	// as a sheet rather than as more chrome.
	card := ui.Column(c).Grow(1).MinWidth(0).Background(deskPalette(theme).Sheet).
		Padding(28, padding)
	card.Children(func() {
		ui.Column(c).Width(width).FillHeight().AlignSelf(ui.Center).Children(func() {
			editor.View(c, s.EditorState).Grow(1).FillWidth()
		})
	})
}

// syncManuscriptStyles keeps the page from reading like a text editor: blank
// separator lines take a third of a line, and chapter titles get the scale a
// reader expects. The buffer itself is untouched.
func (a *App) syncManuscriptStyles(s *Session) {
	version := s.Editor.Version()
	if s.lineStylesSet && s.lineStyleVersion == version {
		return
	}
	s.lineStyleVersion = version
	s.lineStylesSet = true
	text := s.Editor.String()
	styles := make([]editor.LineStyle, 0, 8)
	line := 0
	for start := 0; ; {
		end := strings.IndexByte(text[start:], '\n')
		if end < 0 {
			end = len(text)
		} else {
			end += start
		}
		lineText := text[start:end]
		switch {
		case strings.TrimSpace(lineText) == "":
			gap := float32(a.settings.ParagraphGap)
			if gap < 0 {
				gap = 0
			}
			size := float32(a.settings.BodyFontSize)
			if size <= 0 {
				size = TypeBodySize
			}
			// A zero gap still leaves the separator line in the buffer, so the
			// style asks for the thinnest row the editor accepts rather than a
			// default paragraph break it would otherwise apply.
			if gap < 0.5 {
				gap = 0.5
			}
			styles = append(styles, editor.LineStyle{Line: line, LineHeight: gap / size})
		case models.IsChapterHeading(lineText):
			styles = append(styles, editor.LineStyle{
				Line:       line,
				Font:       ui.Font{Family: designSans, Size: 22, Weight: 600},
				LineHeight: 1.35,
			})
		}
		if end >= len(text) {
			break
		}
		line++
		start = end + 1
	}
	s.EditorState.SetLineStyles(styles)
}

// chapterByteOffsetsFor converts the UTF-16 chapter locations used by the
// archive format into the byte offsets the editor selects. The conversion is
// cached until the chapter list changes, so a large book does not scan its
// manuscript on every frame.
func (s *Session) chapterByteOffsetsFor(text string) []int {
	if s.chapterCacheMatches() {
		return s.chapterOffsets
	}
	chapters := s.Payload.Chapters
	offsets := make([]int, len(chapters))
	base := s.manuscriptOffset()
	utf16Pos, next := 0, 0
	for next < len(chapters) && chapters[next].Location < base {
		offsets[next] = -1
		next++
	}
	for bytePos, r := range text {
		for next < len(chapters) && chapters[next].Location-base <= utf16Pos {
			offsets[next] = bytePos
			next++
		}
		if next == len(chapters) {
			break
		}
		if r > 0xFFFF {
			utf16Pos += 2
		} else {
			utf16Pos++
		}
	}
	for ; next < len(chapters); next++ {
		offsets[next] = len(text)
	}
	s.chapterLocations = make([]int, len(chapters))
	for i := range chapters {
		s.chapterLocations[i] = chapters[i].Location
	}
	s.chapterBase = base
	s.chapterOffsets = offsets
	return offsets
}

func (s *Session) chapterCacheMatches() bool {
	chapters := s.Payload.Chapters
	if s.chapterBase != s.manuscriptOffset() || len(s.chapterLocations) != len(chapters) {
		return false
	}
	for i := range chapters {
		if s.chapterLocations[i] != chapters[i].Location {
			return false
		}
	}
	return true
}

// chapterByteOffsets returns the cached offsets without copying the buffer
// when the chapter list has not changed.
func (s *Session) chapterByteOffsets() []int {
	if s.chapterCacheMatches() {
		return s.chapterOffsets
	}
	return s.chapterByteOffsetsFor(s.Editor.String())
}

func chapterAtCursor(s *Session) (models.Chapter, bool) {
	index := currentChapterIndex(s)
	if index < 0 || index >= len(s.Payload.Chapters) {
		return models.Chapter{}, false
	}
	return s.Payload.Chapters[index], true
}

// chatMarkdownTheme gives the conversation the same body as the manuscript and
// the reader: one size, one line height, and a block gap that follows the
// paragraph setting, so a reply reads like the prose around it.
func (a *App) chatMarkdownTheme(t *ui.Theme) *markdown.Theme {
	theme := markdown.DefaultTheme(t)
	size := float32(a.settings.BodyFontSize)
	if size < 12 {
		size = TypeBodySize
	}
	line := a.writerProseLineHeight()
	if line < 1.4 {
		line = 1.5
	}
	gap := float32(a.settings.ParagraphGap)
	if gap < 0 {
		gap = 0
	}
	theme.Font = designSans
	theme.FontSize = size
	theme.LineHeight = line
	theme.BlockSpacing = gap / size
	theme.Text = t.Text
	theme.Muted = t.TextMuted
	theme.Link = t.Accent
	theme.Strong = t.Text
	theme.StrongWeight = 600
	theme.Headings[0] = markdown.HeadingStyle{Size: 1.45, Weight: 600, Top: 0.9, Bottom: 0.5, Rule: true}
	theme.Headings[1] = markdown.HeadingStyle{Size: 1.2, Weight: 600, Top: 0.7, Bottom: 0.35}
	theme.Rule = t.Border
	theme.CodeBlockRadius = 2
	theme.CodeBlockBackground = t.SurfaceHover
	theme.CodeBlockBorder = t.Border
	return theme
}

func saveLabel(s *Session) string {
	if s.BodyError != "" || s.BodyWriteError != "" {
		return "保存已暂停"
	}
	if s.Editor.Modified() {
		return "未保存"
	}
	if s.lastSaved.IsZero() {
		return "已保存"
	}
	return "已保存 " + s.lastSaved.Format("15:04")
}
