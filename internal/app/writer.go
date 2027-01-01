package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/app/readerview"
	"frthink/internal/app/writerview"
	"frthink/internal/core/enhance"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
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
	app *writerPort
	// session is the book currently mounted in the writer workspace.
	session *Session
	// composerPillRev wakes the model pill after its inline model or thinking
	// controls change settings.
	composerPillRev ui.Signal[uint64]
	// rail holds the anchor rail's drag and click-jump state.
	rail                chatRailState
	bodyMenuOpen        *ui.Signal[bool]
	writerMaterialsOpen *ui.Signal[bool]
	writerMoreOpen      *ui.Signal[bool]
	modelSearchSig      ui.Signal[string]
	modelMenuOpen       *ui.Signal[bool]
	focusMode           ui.Signal[bool]
	writerLayout        writerLayoutState
	chatStatsOpen       *ui.Signal[bool]
	rangeDrafts         map[string]rangeDraft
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
	planTask            taskrun.Slot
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

type writerPort struct {
	*appLifecycleState
	*appSessionState
	*settingsService
	ws              *workspace.Service
	ai              *runtime.ProviderRuntime
	md              *markdown.Options
	themes          *themeCacheState
	archive         *archiveController
	confirm         *confirmController
	fileDialog      *fileDialogController
	overflowMenuKey *ui.Signal[string]
	pcCoreCtrl      *pcCoreController
	providerCtrl    *providersController
	rewrite         *rewriteController
	settingsCtrl    *settingsController
	shelf           *shelfController
	world           *worldController
	writer          *writerController
	fnError         func(string)
	fnToast         func(string)
	fnInvalidate    func()
	fnReplaceProj   func(models.Project)
	fnBumpSignal    func(*ui.Signal[uint64])
	fnDiagnostic    func(models.DiagnosticEvent)
	fnReady         func(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
	fnGenFinished   func(*Session, string, generationStats)
	fnGenFailed     func(string, error, generationStats)
	fnPrompts       func(*Session, bool) []models.LocalSourceDocument
	fnCopy          func(string)
	fnScheduleSave  func()
	fnStepChapter   func(*Session, int)
	fnManuscript    func(*Session) ui.Element
	fnMoreMenu      func(string, string, func(*popMenu)) ui.Element
	fnHeading       func(string, string)
	fnHeadingDyn    func(string, func() string)
	fnUIFont        func() string
	fnPageWidth     func() float32
	fnShowSettings  func()
	fnPushPage      func(string)
	fnTypography    func() readerview.Typography
}

func (p *writerPort) Error(text string) { p.fnError(text) }

func (p *writerPort) Toast(text string) { p.fnToast(text) }

func (p *writerPort) invalidateSidebar() { p.fnInvalidate() }

func (p *writerPort) replaceProject(project models.Project) { p.fnReplaceProj(project) }

func (p *writerPort) bumpSignal(sig *ui.Signal[uint64]) { p.fnBumpSignal(sig) }

func (p *writerPort) recordDiagnostic(ev models.DiagnosticEvent) { p.fnDiagnostic(ev) }

func (p *writerPort) readyProvider(provider *models.ProviderSetting) (*models.ProviderSetting, string, bool) {
	return p.fnReady(provider)
}

func (p *writerPort) Workspace() *workspace.Service { return p.ws }

func (p *writerPort) providerRuntime() *runtime.ProviderRuntime { return p.ai }

func (p *writerPort) generationFinished(s *Session, messageID string, stats generationStats) {
	p.fnGenFinished(s, messageID, stats)
}

func (p *writerPort) generationFailed(messageID string, err error, stats generationStats) {
	p.fnGenFailed(messageID, err, stats)
}

func (p *writerPort) promptSources(s *Session, clone bool) []models.LocalSourceDocument {
	return p.fnPrompts(s, clone)
}

func (p *writerPort) copyMessageText(text string) { p.fnCopy(text) }

func (p *writerPort) scheduleSettingsSave() { p.fnScheduleSave() }

func (p *writerPort) stepChapter(s *Session, delta int) { p.fnStepChapter(s, delta) }

func (p *writerPort) manuscriptEditor(s *Session) ui.Element { return p.fnManuscript(s) }

func (p *writerPort) moreMenuButton(key, label string, build func(*popMenu)) ui.Element {
	return p.fnMoreMenu(key, label, build)
}

func (p *writerPort) workbenchHeading(title, meta string) { p.fnHeading(title, meta) }

func (p *writerPort) workbenchHeadingDynamic(title string, meta func() string) {
	p.fnHeadingDyn(title, meta)
}

func (p *writerPort) uiFontFamily() string { return p.fnUIFont() }

func (p *writerPort) pageWidth() float32 { return p.fnPageWidth() }

func (p *writerPort) ShowSettings() { p.fnShowSettings() }

func (p *writerPort) pushPage(path string) { p.fnPushPage(path) }

func (p *writerPort) BodyTypography() readerview.Typography { return p.fnTypography() }

func (c *writerController) reset() {
	a := c.app
	c.session = nil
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
	clear(c.enhancedNPCNotesOpen)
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
		ui.Column().Style(kit.CenterFillStyle).Children(func() {
			ui.Text("正在打开书项目…").Style(
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	c.session = s
	s.Sync(a)
	ui.Watch(ctx.Theme, func(theme, _ *ui.Theme) {
		a.md.Theme = chatMarkdownTheme(a.themes, a.BodyTypography(), a.settings.ThemeName, theme)
	})
	narrow := isNarrow() || a.pageWidth() < 900

	// The header, transcript and composer share one flat work plane. The
	// manuscript and reader own paper; the writing conversation does not.
	ui.Column().Style(kit.FillAreaStyle).Children(func() {
		c.writerHeader(s, narrow)
		ui.DynamicOn(func() string {
			switch {
			case c.focusMode.Get():
				return "focus"
			case c.manuscriptPreviewVisible():
				return "split"
			default:
				return "chat"
			}
		}, func(modeKey string) {
			ui.Column().Key("writer-mode:"+modeKey).Style(
				style.Grow(1),
				style.Width(style.Fill),
				style.MinHeight(0),
				motionTabSwap,
			).Children(func() {
				switch modeKey {
				case "focus":
					c.manuscript(s, narrow)
				case "split":
					// A wide window keeps the manuscript beside the conversation. A narrow
					// layout puts the body behind a button because only one column fits;
					// here both fit, and reading what came before while writing what comes
					// next is the whole task.
					c.writerSplit(
						func() { c.chatColumn(s, narrow) },
						c.writerManuscriptSidebar,
					)
				default:
					c.chatColumn(s, narrow)
				}
			})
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
	if isNarrow() || c.focusMode.Peek() {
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

func (c *writerController) manuscriptBarProps(showChapterNav bool) writerview.ManuscriptBarProps {
	return writerview.ManuscriptBarProps{Source: c, ShowChapterNav: showChapterNav, Actions: c}
}

func (c *writerController) BarState() writerview.ManuscriptBarState {
	return manuscriptBarStateFor(c.session)
}

func (c *writerController) ChapterTitle() string {
	if chapter, ok := chapterAtCursor(c.session); ok {
		return chapter.Title
	}
	return "正文"
}

func (c *writerController) StepChapter(delta int) {
	c.app.stepChapter(c.session, delta)
}

func (c *writerController) CloseSidebar() {
	c.writerLayout.sidebarMode.Set(writerSidebarClosed)
}

func (c *writerController) RenderEditor() {
	c.app.manuscriptEditor(c.session)
}

func (c *writerController) writerManuscriptSidebar() {
	writerview.ManuscriptSidebar(writerview.ManuscriptSidebarProps{Bar: c.manuscriptBarProps(true)})
}

func (c *writerController) writerMaterialsPanel(session *Session, panel ui.Element) {
	ui.Dynamic(func() {
		c.writerControlsRev.Get()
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
			BodyRange:          bodyRangeLabel(session),
			ContinuationAnchor: continuationAnchorLabel(session),
			SnapshotCount:      len(session.Payload.RequestSnapshots),
			Actions:            c,
		})
	})
}

func (c *writerController) writerMorePanel(s *Session, panel ui.Element) {
	a := c.app
	ui.Dynamic(func() {
		c.writerControlsRev.Get()
		writerview.MorePanel(panel, writerview.MoreMenuProps{
			AgentMode: a.agentMode,
			CanUndo:   s.Payload.LastBodyAppendUndo != nil,
			CanRedo:   s.Payload.LastBodyAppendRedo != nil,
			Streaming: s.Streaming,
			Actions:   c,
		})
	})
}

func (c *writerController) CloseMaterials() {
	writeSignal(c.app, c.writerMaterialsOpen, false)
}

func (c *writerController) CloseMore() {
	writeSignal(c.app, c.writerMoreOpen, false)
}

func (c *writerController) OpenPrompts() {
	c.app.pushPage(routePrompts(c.session.Project.ID))
}

func (c *writerController) ToggleAgentMode() {
	a := c.app
	a.agentMode = !a.agentMode
	a.Toast(map[bool]string{true: "已启用写作 Agent 模式", false: "已切换为标准对话模式"}[a.agentMode])
	bumpRevSignal(a, &c.writerControlsRev)
	if c.session != nil {
		bumpRevSignal(a, &c.session.agentTaskRev)
	}
}

func (c *writerController) UndoInsert() {
	c.session.UndoInsert(c.app)
	bumpRevSignal(c.app, &c.writerControlsRev)
	bumpRevSignal(c.app, &c.session.saveStatusRev)
}

func (c *writerController) RedoInsert() {
	c.session.RedoInsert(c.app)
	bumpRevSignal(c.app, &c.writerControlsRev)
	bumpRevSignal(c.app, &c.session.saveStatusRev)
}

func (c *writerController) ClearChat() {
	s := c.session
	c.app.confirm.ask("清空聊天记录？", "正文、章节与译文都不受影响。", true, func() {
		s.ClearConversation(c.app)
		c.app.Toast("已清空聊天记录")
	})
}

func (c *writerController) ExportProject() {
	c.app.archive.exportCurrentProject()
}

func (c *writerController) CloseProject() {
	c.app.shelf.CloseProject()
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
			ui.Column().Style(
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
		kit.HairlineRule()
	})
}

// writerMetaLine formats the quiet single-line running metadata beside the book title.
func (c *writerController) writerMetaLine(s *Session, narrow bool) string {
	s.chatRev.Get()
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
	kit.WorkbenchActions(func() { c.writerHeaderActions(s) })
}

func (c *writerController) writerHeaderActions(s *Session) {
	a := c.app
	canSplit := !isNarrow() && !c.focusMode.Peek() && a.pageWidth() >= 900
	kit.QuietButton("正文").Tooltip("显示或收起右侧正文预览分栏").OnClick(func() {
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
	if limit := bodyMeasure(a.BodyTypography().FontSize) * 46 / 36; width > limit {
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
		style.Background(kit.DeskColor(ctx, func(p palette) style.Color { return p.Sheet })),
		style.Padding(28, padding),
	)
	card.Children(func() {
		ui.Column().Style(
			style.Width(width),
			style.Height(style.Fill),
			style.AlignSelf(style.Center),
		).Children(func() {
			writerview.ManuscriptProgressBar(c.manuscriptBarProps(false))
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
func chatMarkdownTheme(cache *themeCacheState, typography readerview.Typography, themeName string, t *ui.Theme) *markdown.Theme {
	key := markdownThemeKey{
		dark:         t.Dark,
		themeName:    themeName,
		readerFont:   typography.Font,
		bodySize:     typography.FontSize,
		lineHeight:   typography.LineHeight,
		paragraphGap: typography.ParagraphGap,
	}
	if cache.cachedMDTheme != nil && cache.cachedMDKey == key {
		return cache.cachedMDTheme
	}
	theme := writerview.ChatMarkdownTheme(t, writerview.MarkdownTypography{
		FontFamily:   typography.FontFamily,
		FontSize:     float32(typography.FontSize),
		LineHeight:   float32(typography.LineHeight),
		ParagraphGap: float32(typography.ParagraphGap),
	})
	cache.cachedMDKey = key
	cache.cachedMDTheme = theme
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
