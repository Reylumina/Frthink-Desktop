package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/app/writerview"
	"frthink/internal/core/enhance"
	"frthink/internal/core/models"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// chatMeasure caps the reading width of the conversation and composer. The
// transcript, input and status share one centered measure so the eye does not
// jump between them; chatBubbleMax caps a single turn inside it.
const chatMeasure float32 = 780

// chatBubbleMax caps one message bubble: wide enough for a paragraph of prose,
// narrow enough that the eye still finds the start of the next line.
const chatBubbleMax float32 = 640

// writerUIState holds the writing desk's composer, chat selection, anchor
// rail, preview and agent controls.
type writerController struct {
	app *App
	// composerPillRev wakes the model pill after its inline model or thinking
	// controls change settings.
	composerPillRev ui.Signal[uint64]
	// chatSelection is the transcript's multi-select mode. While it is on the
	// composer gives its place to the selection bar and every turn takes a check
	// box.
	chatSelection bool
	chatSelected  *ui.Set[string]
	// rail holds the anchor rail's drag and click-jump state.
	rail                chatRailState
	bodyMenuOpen        *ui.Signal[bool]
	writerMaterialsOpen *ui.Signal[bool]
	writerMoreOpen      *ui.Signal[bool]
	modelSearchSig      ui.Signal[string]
	modelMenuOpen       *ui.Signal[bool]
	focusMode           bool
	writerLayout        writerLayoutState
	chatStatsOpen       *ui.Signal[bool]
	chatThinkingOpen    map[string]bool
	chatReplyOpen       map[string]bool
	// withdrawn is the stretch of dialog the last 撤回 removed, offered back above the
	// composer until the author takes it or moves on.
	withdrawn   *withdrawnTurns
	rangeDrafts map[string]rangeDraft
	// writerChatRev wakes the writer transcript, selection bar and send/stop
	// button when turns, selection or generation state changes.
	writerChatRev ui.Signal[uint64]
	// writerRailRev wakes only the anchor rail during jump/glide updates.
	writerRailRev ui.Signal[uint64]
	// writerControlsRev wakes writer popovers and model controls in place.
	writerControlsRev ui.Signal[uint64]
	// plan tracks the writing plan dialog, inputs, and async generation state.
	planOpen            *ui.Signal[bool]
	planSelectedID      string
	planGoalSig         *ui.Signal[string]
	planTargetWordsSig  *ui.Signal[string]
	planRevisionNoteSig *ui.Signal[string]
	planGenerating      bool
	planGeneratingLabel string
	planErrorText       string
	// rev tracks the Bubble Self-Revision dialog and async run state.
	rev *revisionState
	// enhanced tracks the v0.8.405 Enhanced Writing mode, live steps, and
	// per-message NPC briefing expansion state.
	enhancedMode         string
	enhancedRunning      bool
	enhancedRunSeq       uint64
	enhancedCancel       func()
	enhancedSteps        []enhance.Step
	enhancedNPCNotesOpen map[string]bool
}

func (c *writerController) reset() {
	a := c.app
	c.chatThinkingOpen = nil
	c.chatReplyOpen = nil
	c.chatSelection = false
	c.chatSelected = nil
	c.rail = chatRailState{}
	writeSignal(a, c.writerMaterialsOpen, false)
	writeSignal(a, c.writerMoreOpen, false)
	writeSignal(a, c.bodyMenuOpen, false)
	writeSignal(a, c.modelMenuOpen, false)
	if c.modelSearchSig.Peek() != "" {
		writeSignal(a, &c.modelSearchSig, "")
	}
	writeSignal(a, c.chatStatsOpen, false)
	writeSignal(a, c.planOpen, false)
	writeSignal(a, a.overflowMenuKey, "")
	c.planSelectedID = ""
	c.planGenerating = false
	c.planGeneratingLabel = ""
	c.planErrorText = ""
	c.resetRevision()
	if c.enhancedCancel != nil {
		c.enhancedCancel()
		c.enhancedCancel = nil
	}
	c.enhancedRunning = false
	c.enhancedSteps = nil
	c.enhancedNPCNotesOpen = nil
	c.rangeDrafts = nil
}

// writer is the 码字机: the conversation is the page, the composer is fixed at
// the bottom, and the manuscript is its own full-screen page. The right column
// is the book's structure, not a second prompt surface.
func (c *writerController) writer(id string) {
	a := c.app
	ctx := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("正在打开书项目…").Style(
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	s.Sync(a)
	ui.Watch(ctx.Theme, func(theme, _ *ui.Theme) {
		a.md.Theme = c.chatMarkdownTheme(theme)
	})
	narrow := isNarrow() || a.pageWidth() < 900

	// The header, transcript and composer share one flat work plane. The
	// manuscript and reader own paper; the writing conversation does not.
	ui.Column().Style(fillAreaStyle).Children(func() {
		c.writerHeader(s, narrow)
		modeKey := "chat"
		switch {
		case c.focusMode:
			modeKey = "focus"
		case c.manuscriptPreviewVisible():
			modeKey = "split"
		}
		ui.Column().Key("writer-mode:"+modeKey).Style(
			style.Grow(1),
			style.Width(style.Fill),
			style.MinHeight(0),
			motionTabSwap,
		).Children(func() {
			if c.focusMode {
				c.manuscript(s, narrow)
				return
			}
			// A wide window keeps the manuscript beside the conversation. A narrow
			// layout puts the body behind a button because only one column fits;
			// here both fit, and reading what came before while writing what comes
			// next is the whole task.
			if c.manuscriptPreviewVisible() {
				a.writerSplit(
					func() { c.chatColumn(s, narrow) },
					func() { c.writerManuscriptSidebar(s) },
				)
				return
			}
			c.chatColumn(s, narrow)
		})
		c.writingPlanDialog(s)
		c.revisionDialog(s)
	})
}

// writerPaperInset reserves horizontal room around the text measure.
const writerPaperInset = Space6

// writerPaperGutter is the width the anchor rail and its mirrored spacer take.
const writerPaperGutter = chatRailWidth + Space1 + chatRailHitWidth + Space1

// chatTranscriptTopInset is the room above the first line in the transcript.
const chatTranscriptTopInset = Space6

// writerPaperWidth is the flat plane's width for the current pane.
func (c *writerController) writerPaperWidth() float32 {
	width := max(c.writerLayout.chatPaneWidth.Get()-Space4*2, 0)
	if limit := chatMeasure + writerPaperGutter + writerPaperInset*2; width > limit {
		width = limit
	}
	return width
}

// manuscriptPreviewVisible reports whether the split manuscript fits beside chat.
func (c *writerController) manuscriptPreviewVisible() bool {
	a := c.app
	if isNarrow() || c.focusMode {
		return false
	}
	w := a.pageWidth()
	switch c.writerLayout.sidebarMode.Get() {
	case writerSidebarOpen:
		return w >= 900
	case writerSidebarClosed:
		return false
	default:
		return w >= 1080
	}
}

func manuscriptBarStateFor(s *Session) writerview.ManuscriptBarState {
	if s == nil {
		return writerview.ManuscriptBarState{}
	}
	errTitle, errMsg := s.bodyError()
	chapterIndex := currentChapterIndex(s)
	if chapterIndex < 0 {
		chapterIndex = currentChapterIndexForScroll(s)
	}
	state := writerview.ManuscriptBarState{
		TotalChapters: len(s.Payload.Chapters),
		ChapterIndex:  chapterIndex,
		Loading:       s.bodyExpandRunning,
		ErrTitle:      errTitle,
		ErrMsg:        errMsg,
	}
	if pct, ok := manuscriptScrollPercent(s); ok {
		state.Fraction = pct / 100
		state.Visible = true
	}
	state.Visible = state.Visible || state.TotalChapters > 0 || state.Loading
	return state
}

func (c *writerController) manuscriptBarProps(s *Session, showChapterNav bool) writerview.ManuscriptBarProps {
	a := c.app
	return writerview.ManuscriptBarProps{
		State:          func() writerview.ManuscriptBarState { return manuscriptBarStateFor(s) },
		ShowChapterNav: showChapterNav,
		OnStepChapter:  func(delta int) { a.stepChapter(s, delta) },
	}
}

func (c *writerController) writerManuscriptSidebar(s *Session) {
	a := c.app
	writerview.ManuscriptSidebar(writerview.ManuscriptSidebarProps{
		ChapterTitle: func() string {
			if chapter, ok := chapterAtCursor(s); ok {
				return chapter.Title
			}
			return "正文"
		},
		OnClose:      func() { c.writerLayout.sidebarMode.Set(writerSidebarClosed) },
		Bar:          c.manuscriptBarProps(s, true),
		RenderEditor: func() { a.manuscriptEditor(s) },
	})
}

func (c *writerController) writerMaterialsPanel(session *Session, panel ui.Element) {
	a := c.app
	writerview.MaterialsPanel(panel, writerview.MaterialsProps{
		BodyChars:          bodyCharacterCount(session),
		Chapters:           len(session.Payload.Chapters),
		Characters:         len(session.Payload.World.Characters),
		Events:             len(session.Payload.World.Events),
		WorldbookEntries:   len(session.Payload.World.WorldbookEntries),
		LocalDocs:          len(session.Payload.LocalSourceDocuments),
		HasSource:          session.translator.Source.NonEmpty(),
		SourceChars:        session.translator.Source.Len(),
		StyleTemplate:      session.Payload.World.StyleTemplate,
		HasLongTermRules:   strings.TrimSpace(session.Payload.World.LongTermRules) != "",
		ControlsRev:        &c.writerControlsRev,
		BodyRange:          func() string { return bodyRangeLabel(session) },
		ContinuationAnchor: func() string { return continuationAnchorLabel(session) },
		SnapshotCount:      len(session.Payload.RequestSnapshots),
		OnClose:            func() { writeSignal(a, c.writerMaterialsOpen, false) },
		OnOpenPrompts:      func() { a.pushPage(routePrompts(session.Project.ID)) },
	})
}

func (c *writerController) writerMorePanel(s *Session, panel ui.Element) {
	a := c.app
	writerview.MorePanel(panel, writerview.MoreMenuProps{
		ControlsRev: &c.writerControlsRev,
		AgentMode:   func() bool { return a.settingsCtrl.agentMode },
		CanUndo:     func() bool { return s.Payload.LastBodyAppendUndo != nil },
		CanRedo:     func() bool { return s.Payload.LastBodyAppendRedo != nil },
		Streaming:   s.Streaming,
		OnClose:     func() { writeSignal(a, c.writerMoreOpen, false) },
		OnPrompts:   func() { a.pushPage(routePrompts(s.Project.ID)) },
		OnToggleAgent: func() {
			a.settingsCtrl.agentMode = !a.settingsCtrl.agentMode
			a.Toast(map[bool]string{true: "已启用写作 Agent 模式", false: "已切换为标准对话模式"}[a.settingsCtrl.agentMode])
			bumpRevSignal(a, &c.writerControlsRev)
			bumpRevSignal(a, &a.settingsCtrl.agentTaskRev)
		},
		OnUndo: func() {
			s.UndoInsert(a)
			bumpRevSignal(a, &c.writerControlsRev)
			bumpRevSignal(a, &s.saveStatusRev)
		},
		OnRedo: func() {
			s.RedoInsert(a)
			bumpRevSignal(a, &c.writerControlsRev)
			bumpRevSignal(a, &s.saveStatusRev)
		},
		OnClearChat: func() {
			a.confirm.ask("清空聊天记录？", "正文、章节与译文都不受影响。", true, func() {
				s.ClearConversation(a)
				a.Toast("已清空聊天记录")
			})
		},
		OnExport:       func() { a.archive.ExportCurrentProject() },
		OnCloseProject: func() { a.CloseProject() },
	})
}

// chatColumn centers the transcript's measure on one edge-to-edge plane. The
// width limit is typography, not a card: there is no outer rim, radius or shadow.
func (c *writerController) chatColumn(s *Session, narrow bool) {
	root := ui.Box().Style(
		style.Grow(1),
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.MinWidth(0),
		style.MinHeight(0),
	)
	var row ui.Element
	root.Children(func() {
		row = ui.Row().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Justify(style.Center),
		).Children(func() {
			writerview.Paper().Style(
				style.Width(func() float32 { return c.writerPaperWidth() }),
				style.Height(style.Fill),
				style.MinHeight(0),
			).Children(func() {
				c.chatTranscript(s)
				c.chatComposer(s, narrow)
			})
		})
	})
	root.Placer(&paneWidthLayout{width: c.writerLayout.chatPaneWidth, child: row})
}

// chatMeasureFor is the width of the centered conversation column. The flat
// plane owns the outer bounds: the measure is what remains after its margins
// and the anchor gutter, so resizing the manuscript pane cannot overflow the
// prose.
func (c *writerController) chatMeasureFor() float32 {
	return min(max(c.writerPaperWidth()-writerPaperInset*2-writerPaperGutter, 260), chatMeasure)
}

func (c *writerController) writerHeader(s *Session, narrow bool) {
	// Single integrated 44 DIP top bar.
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
				c.writerHeaderBody(s, narrow)
			})
		})
		divider()
	})
}

// writerMetaLine formats the quiet single-line running metadata beside the book title.
func (c *writerController) writerMetaLine(s *Session, narrow bool) string {
	c.writerChatRev.Get()
	s.saveStatusRev.Get()
	meta := make([]string, 0, 4)
	if chapter, ok := chapterAtCursor(s); ok {
		meta = append(meta, chapter.Title)
	}
	meta = append(meta, fmt.Sprintf("%s 字", textutil.FormatCount(s.WordCount)))
	if !narrow {
		meta = append(meta, saveLabel(s))
	}
	meta = append(meta, fmt.Sprintf("对话 %d 轮", len(chatTurns(s))))
	return strings.Join(meta, "  ")
}

// closeWriterPopovers dismisses every writer-surface popover so switching
// between secondary menus happens cleanly in a single frame.
func (c *writerController) closeWriterPopovers() {
	a := c.app
	writeSignal(a, a.overflowMenuKey, "")
	writeSignal(a, c.modelMenuOpen, false)
	writeSignal(a, c.chatStatsOpen, false)
	writeSignal(a, c.bodyMenuOpen, false)
	writeSignal(a, c.writerMaterialsOpen, false)
	writeSignal(a, c.writerMoreOpen, false)
	if a.rewrite.open != nil && a.rewrite.open.Peek() {
		a.rewrite.stop()
		a.rewrite.setOpen(false)
	}
}

// toggleWriterPopover opens or closes one writer popover exclusively,
// dismissing every sibling first so only one transient surface is visible.
func (c *writerController) toggleWriterPopover(open *ui.Signal[bool]) bool {
	a := c.app
	if open == nil {
		return false
	}
	next := !open.Peek()
	c.closeWriterPopovers()
	if next {
		writeSignal(a, open, true)
	}
	return next
}

// writerHeaderBody fills the workbench row with the book heading, running
// metadata and writer header actions.
func (c *writerController) writerHeaderBody(s *Session, narrow bool) {
	a := c.app
	if narrow {
		a.workbenchHeading(s.Project.Title, "")
	} else {
		a.workbenchHeadingDynamic(s.Project.Title, func() string {
			return c.writerMetaLine(s, narrow)
		})
	}
	workbenchActions(func() { c.writerHeaderActions(s) })
}

func (c *writerController) writerHeaderActions(s *Session) {
	a := c.app
	canSplit := !isNarrow() && !c.focusMode && a.pageWidth() >= 900
	quietButton("正文").Tooltip("显示或收起右侧正文预览分栏").OnClick(func() {
		switch {
		case !canSplit:
			a.pushPage(routeManuscript(s.Project.ID))
		case c.manuscriptPreviewVisible():
			c.writerLayout.sidebarMode.Set(writerSidebarClosed)
		default:
			c.writerLayout.sidebarMode.Set(writerSidebarOpen)
		}
	})
	rangeAnchor := kit.PopoverIconButton(
		iconSliders, "范围", c.bodyMenuOpen,
		func(panel ui.Element) { c.bodyMenuPanel(s, panel) },
		kit.PopoverIconButtonConfig{OnClick: func() {
			c.toggleWriterPopover(c.bodyMenuOpen)
		}},
	)
	rangeAnchor.Tooltip("正文发送范围与续写锚点")
	hasSelection := func() bool {
		anchor, caret := s.Body.Selection()
		return anchor != caret
	}
	ui.Watch(hasSelection, func(selected, _ bool) {
		if !selected && a.rewrite.open != nil && a.rewrite.open.Peek() {
			a.rewrite.stop()
			a.rewrite.setOpen(false)
		}
	})
	ui.Show(hasSelection, func() {
		rewriteAnchor := kit.PopoverIconButton(
			iconPen, "改写", a.rewrite.open,
			func(panel ui.Element) { a.rewrite.panel(s, panel) },
			kit.PopoverIconButtonConfig{OnClick: func() {
				if a.rewrite.open.Peek() {
					a.rewrite.stop()
					a.rewrite.setOpen(false)
					return
				}
				c.closeWriterPopovers()
				a.rewrite.begin(s)
			}},
		)
		rewriteAnchor.Tooltip("改写选中的正文片段")
	})
	materialsAnchor := kit.PopoverIconButton(
		iconFolder, "资料", c.writerMaterialsOpen,
		func(panel ui.Element) { c.writerMaterialsPanel(s, panel) },
		kit.PopoverIconButtonConfig{OnClick: func() {
			c.toggleWriterPopover(c.writerMaterialsOpen)
		}},
	)
	materialsAnchor.Tooltip("查看当前生效的写作资料与规则")
	moreAnchor := kit.PopoverIconButton(
		iconMore, "更多", c.writerMoreOpen,
		func(panel ui.Element) { c.writerMorePanel(s, panel) },
		kit.PopoverIconButtonConfig{OnClick: func() {
			c.toggleWriterPopover(c.writerMoreOpen)
		}},
	)
	moreAnchor.Tooltip("写作 Agent、导出正文、提示词回看与更多操作")
}

func (c *writerController) manuscriptTextWidth(narrow bool) float32 {
	a := c.app
	width := a.pageWidth() - 56
	if !narrow {
		width = a.pageWidth() - 120
	}
	if limit := bodyMeasure(a.bodyTypography().FontSize) * 46 / 36; width > limit {
		width = limit
	}
	if width < 260 {
		width = 260
	}
	return width
}

func (c *writerController) manuscript(s *Session, narrow bool) {
	a := c.app
	ctx := ui.Current()
	padding := float32(60)
	if narrow {
		padding = 28
	}
	width := c.manuscriptTextWidth(narrow)
	// The paper is the one white surface in the desk, so the manuscript reads
	// as a sheet rather than as more chrome.
	card := ui.Column().Style(
		style.Grow(1),
		style.MinWidth(0),
		style.Background(deskColor(ctx, func(p palette) style.Color { return p.Sheet })),
		style.Padding(28, padding),
	)
	card.Children(func() {
		ui.Column().Style(
			style.Width(width),
			style.Height(style.Fill),
			style.AlignSelf(style.Center),
		).Children(func() {
			writerview.ManuscriptProgressBar(c.manuscriptBarProps(s, false))
			a.manuscriptEditor(s)
		})
	})
}

// chapterRuneOffsetsFor converts the UTF-16 chapter locations used by the
// archive format into the rune offsets the manuscript document selects. The
// conversion is cached until the chapter list changes, so a large book does not
// scan its manuscript on every frame.
func (s *Session) chapterRuneOffsetsFor(text string) []int {
	if s.chapterCacheMatches() {
		return s.manuscript.chapterOffsets
	}
	chapters := s.Payload.Chapters
	offsets := make([]int, len(chapters))
	base := s.manuscriptOffset()
	utf16Pos, runePos, next := 0, 0, 0
	for next < len(chapters) && chapters[next].Location < base {
		offsets[next] = -1
		next++
	}
	for _, r := range text {
		for next < len(chapters) && chapters[next].Location-base <= utf16Pos {
			offsets[next] = runePos
			next++
		}
		if next == len(chapters) {
			break
		}
		utf16Pos += utf16.RuneLen(r)
		runePos++
	}
	for ; next < len(chapters); next++ {
		offsets[next] = runePos
	}
	pos := &s.manuscript
	pos.chapterLocations = make([]int, len(chapters))
	for i := range chapters {
		pos.chapterLocations[i] = chapters[i].Location
	}
	pos.chapterBase = base
	pos.chapterVersion = s.Body.Version()
	pos.chapterOffsets = offsets
	return offsets
}

func (s *Session) chapterCacheMatches() bool {
	chapters := s.Payload.Chapters
	pos := &s.manuscript
	if pos.chapterVersion != s.Body.Version() ||
		pos.chapterBase != s.manuscriptOffset() || len(pos.chapterLocations) != len(chapters) {
		return false
	}
	return slices.EqualFunc(pos.chapterLocations, chapters, func(location int, chapter models.Chapter) bool {
		return location == chapter.Location
	})
}

// chapterRuneOffsets returns the cached offsets while the document version and
// chapter list still match.
func (s *Session) chapterRuneOffsets() []int {
	if s.chapterCacheMatches() {
		return s.manuscript.chapterOffsets
	}
	return s.chapterRuneOffsetsFor(s.Body.String())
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
func (c *writerController) chatMarkdownTheme(t *ui.Theme) *markdown.Theme {
	a := c.app
	typography := a.bodyTypography()
	key := markdownThemeKey{
		dark:         t.Dark,
		themeName:    a.settings.ThemeName,
		readerFont:   typography.Font,
		bodySize:     typography.FontSize,
		lineHeight:   typography.LineHeight,
		paragraphGap: typography.ParagraphGap,
	}
	if a.themes.cachedMDTheme != nil && a.themes.cachedMDKey == key {
		return a.themes.cachedMDTheme
	}
	p := deskPalette(t)
	theme := markdown.DefaultTheme(t)
	size := float32(typography.FontSize)
	line := float32(typography.LineHeight)
	gap := float32(typography.ParagraphGap)
	theme.Font = typography.FontFamily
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
	a.themes.cachedMDKey = key
	a.themes.cachedMDTheme = theme
	return theme
}

func saveLabel(s *Session) string {
	if s.BodyError != "" || s.BodyWriteError != "" {
		return "保存已暂停"
	}
	if s.Body.Modified() {
		return "未保存"
	}
	if s.lastSaved.IsZero() {
		return "已保存"
	}
	return "已保存 " + s.lastSaved.Format("15:04")
}
