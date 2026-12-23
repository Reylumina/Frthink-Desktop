package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/core/models"
	"frthink/internal/kit"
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

// writerUIState holds the writing desk's composer, chat selection, anchor
// rail, preview and agent controls.
type writerUIState struct {
	// composerPillRev and appearancePreviewRev wake two small dynamic regions
	// whose state also lives in plain settings fields.
	composerPillRev *ui.Signal[uint64]
	// chatSelection is the transcript's multi-select mode. While it is on the
	// composer gives its place to the selection bar and every turn takes a check
	// box, the way iOS replaces the input with WriterSelectionBar.
	chatSelection bool
	chatSelected  *ui.Set[string]
	// rail holds the anchor rail's drag and click-jump state. It lives in
	// chat_rail.go beside the code that drives it.
	rail                chatRailState
	bodyMenuOpen        *ui.Signal[bool]
	writerMaterialsOpen *ui.Signal[bool]
	writerMoreOpen      *ui.Signal[bool]
	modelSearchSig      *ui.Signal[string]
	modelMenuOpen       *ui.Signal[bool]
	focusMode           bool
	// previewWidth is the manuscript column beside the conversation.
	previewWidth      *ui.Signal[float32]
	previewHidden     bool
	previewOpenForced bool
	chatStatsOpen     *ui.Signal[bool]
	chatThinkingOpen  map[string]bool
	chatReplyOpen     map[string]bool
	// withdrawn is the stretch of dialog the last 撤回 removed, offered back above the
	// composer until the author takes it or moves on.
	withdrawn   *withdrawnTurns
	rangeDrafts map[string]rangeDraft
	agentMode   bool
	// activeAgentSig lets the agent settings strip and editor switch
	// without rebuilding the settings page.
	activeAgentSig *ui.Signal[string]
	// agentsRev wakes the agent profile selector and skill editor after
	// profile changes without rebuilding the settings page.
	agentsRev *ui.Signal[uint64]
}

func (s *writerUIState) reset(a *App) {
	s.chatThinkingOpen = nil
	s.chatReplyOpen = nil
	s.chatSelection = false
	s.chatSelected = nil
	s.rail = chatRailState{}
	writeSignal(a, s.writerMaterialsOpen, false)
	writeSignal(a, s.writerMoreOpen, false)
	writeSignal(a, s.bodyMenuOpen, false)
	writeSignal(a, s.modelMenuOpen, false)
	writeSignal(a, a.modelSearchSignal(), "")
	writeSignal(a, s.chatStatsOpen, false)
	writeSignal(a, a.overflowMenuKey, "")
	s.rangeDrafts = nil
}

// writer is the 码字机: the conversation is the page, the composer is fixed at
// the bottom, and the manuscript is its own full-screen page. The right column
// is the book's structure, not a second prompt surface.
func (a *App) writer(id string) {
	c := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("正在打开书项目…").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	s.Sync(a)
	a.syncBodyTypography(s)
	a.syncManuscriptStyles(s)
	ui.Watch(c.Theme, func(theme, _ *ui.Theme) {
		if et := a.editorTheme(theme); s.EditorState.Theme != et {
			s.EditorState.Theme = et
			s.EditorState.Refresh()
		}
		a.md.Theme = a.chatMarkdownTheme(theme)
	})
	narrow := isNarrow() || a.pageWidth() < 900

	// The header, transcript and composer share one flat work plane. The
	// manuscript and reader own paper; the writing conversation does not.
	ui.Column().Style(fillAreaStyle).Children(func() {
		a.writerHeader(s, narrow)
		modeKey := "chat"
		if a.focusMode {
			modeKey = "focus"
		} else if a.manuscriptPreviewVisible() {
			modeKey = "split"
		}
		ui.Column().Key("writer-mode:"+modeKey).Style(
			style.Grow(1),
			style.Width(style.Fill),
			style.MinHeight(0),
			motionTabSwap,
		).Children(func() {
			if a.focusMode {
				a.manuscript(s, narrow)
				return
			}
			// A wide window keeps the manuscript beside the conversation. On iOS the
			// body sits behind a button because a phone shows one column at a time;
			// here both fit, and reading what came before while writing what comes
			// next is the whole task.
			if a.manuscriptPreviewVisible() {
				ui.Split(a.previewWidth, func() {
					a.chatColumn(s, narrow)
				}, func() {
					a.manuscriptPreview(s)
				}).Limits(ui.SplitLimits{
					FirstMin: 520, SecondMin: PreviewMinWidth, SecondMax: PreviewMaxWidth,
				}).Reset(PreviewWidth).Second().Gap(0).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
				return
			}
			a.chatColumn(s, narrow)
		})
	})
}

// chatColumn centers the transcript's measure on one edge-to-edge plane. The
// width limit is typography, not a card: there is no outer rim, radius or shadow.
func (a *App) chatColumn(s *Session, narrow bool) {
	ui.Row().Style(
		style.Grow(1),
		style.MinWidth(0),
		style.Height(style.Fill),
		style.Justify(style.Center),
	).Children(func() {
		writerPaper().Style(
			style.Width(func() float32 { return a.writerPaperWidth() }),
			style.Height(style.Fill),
			style.MinHeight(0),
		).Children(func() {
			a.chatTranscript(s)
			a.chatComposer(s, narrow)
		})
	})
}

// chatMeasureFor is the width of the centered conversation column. The flat
// plane owns the outer bounds: the measure is what remains after its margins
// and the anchor gutter, so dragging the inspector cannot overflow the prose.
func (a *App) chatMeasureFor() float32 {
	width := a.writerPaperWidth() - writerPaperInset*2 - writerPaperGutter
	if width > chatMeasure {
		width = chatMeasure
	}
	if width < 260 {
		width = 260
	}
	return width
}

func (a *App) writerPaneWidth() float32 {
	width := a.pageWidth()
	if a.manuscriptPreviewVisible() {
		width -= a.previewWidth.Peek() + 1
	}
	return width
}

// syncBodyTypography applies the global body font size, line height and
// paragraph gap to the manuscript editor without pulling reader display overrides.
func (a *App) syncBodyTypography(s *Session) {
	size := float32(a.settings.BodyFontSize)
	lineHeight := float32(a.settings.ReaderLineHeight)
	paragraphGap := float32(a.settings.ParagraphGap)
	if s.EditorState.Font.Size == size && s.EditorState.LineHeight == lineHeight && s.styleParagraphGap == paragraphGap {
		return
	}
	s.EditorState.Font.Size = size
	s.EditorState.LineHeight = lineHeight
	s.EditorState.Refresh()
	s.styleParagraphGap = paragraphGap
	s.lineStylesSet = false
}

func (a *App) writerHeader(s *Session, narrow bool) {
	c := ui.Current()
	splitOpen := a.manuscriptPreviewVisible()
	// Single integrated 44 DIP top bar: when the manuscript split pane is open,
	// its chapter title and close button share the same row directly above the
	// pane border so there is no stacked double header or corner gap.
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(ControlHeightRow),
			style.Align(style.Center),
		).Children(func() {
			ui.Row().Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Height(style.Fill),
				style.Padding(0, Space6),
				style.Gap(Space3),
				style.Align(style.Center),
			).Children(func() {
				a.writerHeaderBody(s, narrow)
			})
			if splitOpen {
				ui.Row().Style(
					style.Width(func() float32 { return a.previewWidth.Get() }),
					style.NoShrink(true),
					style.Height(style.Fill),
					style.Padding(0, Space4, 0, Space5),
					style.Gap(Space2),
					style.Align(style.Center),
					style.BorderWidth(0, 0, 0, 1),
					deskStyle(c, func(p palette) style.Attr {
						return style.Of(
							style.Background(p.Sheet),
							style.BorderColor(p.RuleSubtle),
						)
					}),
				).Children(func() {
					ui.Text(func() string {
						if chapter, ok := chapterAtCursor(s); ok {
							return chapter.Title
						}
						return "正文"
					}).Style(
						style.FontSize(TypeSmallSize),
						style.FontWeight(600),
						style.MaxLines(1),
						style.Grow(1),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
					)
					iconButton(iconX, "收起").Tooltip("收起正文分栏").OnClick(func() {
						a.previewHidden = true
						a.previewOpenForced = false
						a.Invalidate()
					})
				})
			}
		})
		divider()
	})
}

// writerMetaLine formats the quiet single-line running metadata beside the book title.
func (a *App) writerMetaLine(s *Session, narrow bool) string {
	meta := make([]string, 0, 4)
	if chapter, ok := chapterAtCursor(s); ok {
		meta = append(meta, chapter.Title)
	}
	meta = append(meta, fmt.Sprintf("%s 字", formatCount(s.WordCount)))
	if !narrow {
		meta = append(meta, saveLabel(s))
	}
	meta = append(meta, fmt.Sprintf("对话 %d 轮", len(chatTurns(s))))
	return strings.Join(meta, " · ")
}

// closeWriterPopovers dismisses every writer-surface popover so switching
// between secondary menus happens cleanly in a single frame.
func (a *App) closeWriterPopovers() {
	writeSignal(a, a.modelMenuOpen, false)
	writeSignal(a, a.chatStatsOpen, false)
	writeSignal(a, a.bodyMenuOpen, false)
	writeSignal(a, a.writerMaterialsOpen, false)
	writeSignal(a, a.writerMoreOpen, false)
	if a.rewriteOpen != nil && a.rewriteOpen.Peek() {
		a.stopRewrite()
		writeSignal(a, a.rewriteOpen, false)
	}
}

// writerHeaderBody lays out the left-aligned serif book title, inline metadata,
// and the right-aligned action cluster on one calm horizontal line.
func (a *App) writerHeaderBody(s *Session, narrow bool) {
	if narrow {
		a.workbenchHeading(s.Project.Title, "")
	} else {
		a.workbenchHeadingDynamic(s.Project.Title, func() string {
			return a.writerMetaLine(s, narrow)
		})
	}
	workbenchActions(func() {
		canSplit := !isNarrow() && !a.focusMode && a.pageWidth() >= 900
		quietButton("正文").Tooltip("显示或收起右侧正文预览分栏").OnClick(func() {
			if canSplit {
				if a.manuscriptPreviewVisible() {
					a.previewHidden = true
					a.previewOpenForced = false
				} else {
					a.previewHidden = false
					a.previewOpenForced = true
				}
			} else {
				a.pushPage(routeManuscript(s.Project.ID))
			}
			a.Invalidate()
		})
		rangeAnchor := kit.PopoverIconButton(
			iconSliders, "范围", a.bodyMenuOpen,
			func(panel ui.Element) { a.bodyMenuPanel(s, panel) },
			kit.PopoverIconButtonConfig{OnClick: func() {
				next := !a.bodyMenuOpen.Peek()
				a.closeWriterPopovers()
				writeSignal(a, a.bodyMenuOpen, next)
			}},
		)
		rangeAnchor.Tooltip("正文发送范围与续写锚点")
		hasSelection := func() bool {
			selection := s.EditorState.Selection()
			return selection.Anchor != selection.Head
		}
		ui.Watch(hasSelection, func(selected, _ bool) {
			if !selected && a.rewriteOpen != nil && a.rewriteOpen.Peek() {
				a.stopRewrite()
				writeSignal(a, a.rewriteOpen, false)
			}
		})
		ui.Show(hasSelection, func() {
			rewriteAnchor := kit.PopoverIconButton(
				iconPen, "改写", a.rewriteOpen,
				func(panel ui.Element) { a.rewritePanel(s, panel) },
				kit.PopoverIconButtonConfig{OnClick: func() {
					if a.rewriteOpen.Peek() {
						a.stopRewrite()
						writeSignal(a, a.rewriteOpen, false)
					} else {
						a.closeWriterPopovers()
						a.beginRewrite(s)
					}
				}},
			)
			rewriteAnchor.Tooltip("改写选中的正文片段")
		})
		materialsAnchor := kit.PopoverIconButton(
			iconFolder, "资料", a.writerMaterialsOpen,
			func(panel ui.Element) { a.writerMaterialsPanel(s, panel) },
			kit.PopoverIconButtonConfig{OnClick: func() {
				next := !a.writerMaterialsOpen.Peek()
				a.closeWriterPopovers()
				writeSignal(a, a.writerMaterialsOpen, next)
			}},
		)
		materialsAnchor.Tooltip("查看当前生效的写作资料与规则")
		moreAnchor := kit.PopoverIconButton(
			iconMore, "更多", a.writerMoreOpen,
			func(panel ui.Element) { a.writerMorePanel(s, panel) },
			kit.PopoverIconButtonConfig{OnClick: func() {
				next := !a.writerMoreOpen.Peek()
				a.closeWriterPopovers()
				writeSignal(a, a.writerMoreOpen, next)
			}},
		)
		moreAnchor.Tooltip("写作 Agent、导出正文、提示词回看与更多操作")
	})
}

func (a *App) manuscriptTextWidth(narrow bool) float32 {
	width := a.pageWidth() - 56
	if !narrow {
		width = a.pageWidth() - 120
	}
	if limit := bodyMeasure(a.settings.BodyFontSize) * 46 / 36; width > limit {
		width = limit
	}
	if width < 260 {
		width = 260
	}
	return width
}

func (a *App) manuscript(s *Session, narrow bool) {
	c := ui.Current()
	padding := float32(60)
	if narrow {
		padding = 28
	}
	width := a.manuscriptTextWidth(narrow)
	// The paper is the one white surface in the desk, so the manuscript reads
	// as a sheet rather than as more chrome.
	card := ui.Column().Style(
		style.Grow(1),
		style.MinWidth(0),
		style.Background(deskColor(c, func(p palette) style.Color { return p.Sheet })),
		style.Padding(28, padding),
	)
	card.Children(func() {
		ui.Column().Style(
			style.Width(width),
			style.Height(style.Fill),
			style.AlignSelf(style.Center),
		).Children(func() {
			a.bodyWindowBanner(s)
			a.manuscriptEditor(s).Style(style.Grow(1), style.Width(style.Fill))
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
	if text == "" {
		s.EditorState.SetLineStyles(nil)
		return
	}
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
			lh := gap / size
			// Keep empty separator lines tall enough that the caret does not
			// collapse into a stubby bar when clicked.
			if lh < 0.9 {
				lh = 0.9
			}
			styles = append(styles, editor.LineStyle{Line: line, LineHeight: lh})
		case models.IsChapterHeading(lineText):
			styles = append(styles, editor.LineStyle{
				Line:       line,
				Font:       editor.Font{Family: a.uiFontFamily(), Size: ChapterTitleSize, Weight: 600},
				LineHeight: ChapterTitleLine,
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
	s.chapterVersion = s.Editor.Version()
	s.chapterOffsets = offsets
	return offsets
}

func (s *Session) chapterCacheMatches() bool {
	chapters := s.Payload.Chapters
	if s.chapterVersion != s.Editor.Version() ||
		s.chapterBase != s.manuscriptOffset() || len(s.chapterLocations) != len(chapters) {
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
	key := markdownThemeKey{
		dark:         t.Dark,
		themeName:    a.settings.ThemeName,
		uiFont:       a.settings.UIFont,
		bodySize:     a.settings.BodyFontSize,
		lineHeight:   a.settings.ReaderLineHeight,
		paragraphGap: a.settings.ParagraphGap,
	}
	if a.cachedMDTheme != nil && a.cachedMDKey == key {
		return a.cachedMDTheme
	}
	p := deskPalette(t)
	theme := markdown.DefaultTheme(t)
	size := a.writerBodyFontSize()
	line := a.writerProseLineHeight()
	if line < 1.4 {
		line = 1.5
	}
	gap := float32(a.settings.ParagraphGap)
	if gap < 0 {
		gap = 0
	}
	theme.Font = a.uiFontFamily()
	theme.FontSize = size
	theme.LineHeight = line
	theme.BlockSpacing = gap / size
	theme.Text = p.Ink
	theme.Muted = p.InkMuted
	theme.Link = p.Accent
	theme.Strong = p.Ink
	theme.StrongWeight = 600
	theme.Headings[0] = markdown.HeadingStyle{Size: 1.45, Weight: 600, Top: 0.9, Bottom: 0.5, Rule: true}
	theme.Headings[1] = markdown.HeadingStyle{Size: 1.2, Weight: 600, Top: 0.7, Bottom: 0.35}
	theme.Rule = p.Rule
	theme.QuoteBar = p.Accent.Alpha(0.55)
	theme.QuoteText = p.InkMuted
	theme.Code = p.Ink
	theme.CodeBackground = p.Field
	theme.CodeBlockBackground = p.Field
	theme.CodeBlockBorder = p.Rule
	theme.CodeBlockRadius = 6
	theme.TableBorder = p.Rule
	theme.TableHeader = p.Field
	theme.TableStripe = p.Field.Alpha(0.45)
	theme.Mark = p.Accent.Alpha(0.22)
	theme.Checkbox = p.Accent
	a.cachedMDKey = key
	a.cachedMDTheme = theme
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
