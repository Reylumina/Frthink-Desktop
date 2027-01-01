package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// manuscriptController owns the full-screen manuscript page, the shared
// manuscript editor and its find/replace controls.
type manuscriptController struct {
	app    *manuscriptPort
	writer *writerController
}

type manuscriptPort struct {
	*appRuntime
	commonUIActions
}

func newManuscriptController(app *manuscriptPort, writer *writerController) *manuscriptController {
	return &manuscriptController{app: app, writer: writer}
}

// page is the full-screen manuscript page. The conversation owns the writer
// route; the paper gets its own page so both surfaces keep a readable measure
// and the chat never becomes a reading pane.
func (mc *manuscriptController) page(id string) {
	c := ui.Current()
	s := mc.app.Session()
	if s == nil || s.Project.ID != id {
		ui.Column().Style(kit.CenterFillStyle).Children(func() {
			ui.Text("正在打开正文…").Style(
				style.TextColor(kit.DeskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	s.Sync(mc.app)
	state := findStateFor(s)
	narrow := isNarrow()
	page := ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(kit.DeskColor(c, func(p palette) style.Color { return p.Sheet })),
	).TabStop(false).FocusRing(false)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		state.toggle(s)
	})
	page.OnShortcut(ui.Cmd, ui.KeyF, func() {
		state.toggle(s)
	})
	page.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 || k.Key != ui.KeyEscape || !state.open.Peek() {
			return false
		}
		state.close()
		return true
	})
	page.Children(func() {
		mc.header(s, state, narrow)
		ui.Show(state.open, func() {
			ui.Shortcut(0, ui.KeyEscape, func() {
				state.close()
			})
			mc.findBar(s, state, narrow)
		})
		mc.writer.manuscript(s, narrow)
	})
}

type manuscriptMeta struct {
	Chapter   string
	Words     string
	SaveLabel string
	SaveTone  kit.StatusTone
	Indented  bool
}

func manuscriptMetaFor(s *Session) manuscriptMeta {
	chapter := ""
	if current, ok := chapterAtCursor(s); ok {
		chapter = current.Title
	}
	saveLabel, saveTone := manuscriptSaveStatus(s)
	return manuscriptMeta{
		Chapter:   chapter,
		Words:     fmt.Sprintf("%s 字", textutil.FormatCount(manuscriptWordCount(s))),
		SaveLabel: saveLabel,
		SaveTone:  saveTone,
		Indented:  s.Body.HasLineIndent(),
	}
}

func manuscriptWordCount(s *Session) int {
	count := s.Body.Len()
	if s.BodyWindow != nil {
		count += s.BodyWindow.PrefixCharacterCount
	}
	return count
}

func manuscriptSaveStatus(s *Session) (string, kit.StatusTone) {
	switch {
	case s.BodyError != "" || s.BodyWriteError != "":
		return "保存已暂停", kit.StatusDanger
	case s.saving:
		return "保存中", kit.StatusActive
	case s.Body.Modified():
		return "未保存", kit.StatusWarning
	default:
		return "已保存", kit.StatusSuccess
	}
}

func (mc *manuscriptController) header(s *Session, state *findState, narrow bool) {
	c := ui.Current()
	// Seeding from the caret must not subscribe the page to selection.
	meta := ui.NewSignal(ui.Untrack(func() manuscriptMeta { return manuscriptMetaFor(s) }))
	ui.AfterFrame(func() {
		next := manuscriptMetaFor(s)
		if next != meta.Peek() {
			meta.Set(next)
		}
	})
	paddingX := Space4
	if narrow {
		paddingX = Space2 + Space1
	}
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.MinHeight(56),
			style.Padding(Space2, paddingX),
			style.Gap(Space3),
			style.Align(style.Center),
		).Children(func() {
			mc.backButton(c, s)
			actionRule()
			mc.summary(c, s, meta)
			mc.actions(c, s, state, meta)
		})
		kit.HairlineRule()
	})
}

func (mc *manuscriptController) backButton(c *ui.Context, s *Session) {
	back := kit.Clickable().Label("返回码字机").Tooltip("返回码字机").Style(
		style.Height(ControlHeightSmall),
		style.Padding(0, Space2),
		style.Gap(Space1),
		style.Radius(RadiusControl),
		style.NoShrink(true),
		motionHover,
		kit.DeskStyle(c, func(p palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}),
	)
	back.Children(func() {
		ui.Icon(iconArrow).Style(
			style.Width(15),
			style.Height(15),
			style.TextColor(kit.DeskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		ui.Text("码字机").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
	back.OnClick(func() {
		mc.app.goBack(routeWrite(s.Project.ID))
	})
}

func (mc *manuscriptController) summary(c *ui.Context, s *Session, meta *ui.Signal[manuscriptMeta]) {
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
		ui.Text(s.Project.Title).Style(
			style.Font(mc.app.uiFontFamily()),
			style.FontSize(TypeHeadingSize),
			style.FontWeight(600),
			style.MaxLines(1),
		)
		ui.Row().Style(
			style.Width(style.Fill),
			style.MinWidth(0),
			style.Gap(Space3),
			style.Align(style.Center),
		).Children(func() {
			ui.Text(func() string {
				return meta.Get().Chapter
			}).Style(
				style.FontSize(TypeCaptionSize),
				style.MaxLines(1),
				style.MinWidth(0),
				style.Grow(1),
				style.TextColor(kit.DeskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Text(func() string {
				return meta.Get().Words
			}).Style(
				style.FontSize(TypeCaptionSize),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
				style.NoShrink(true),
				style.TextColor(kit.DeskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Dynamic(func() {
				current := meta.Get()
				kit.StatusBadge(current.SaveLabel, current.SaveTone)
			})
		})
	})
}

func (mc *manuscriptController) actions(c *ui.Context, s *Session, state *findState, meta *ui.Signal[manuscriptMeta]) {
	ui.Row().Style(style.Gap(Space2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		findButton := kit.QuietButton("查找").Tooltip("查找与替换（Ctrl+F）")
		findButton.AccessSelected(func() bool { return state.open.Get() })
		findButton.Style(kit.DeskStyle(c, func(p palette) style.Attr {
			if state.open.Get() {
				return style.Of(
					style.Background(p.Selected),
					style.BorderColor(p.Accent.Alpha(0.35)),
				)
			}
			return style.Attr{}
		}))
		findButton.OnClick(func() {
			state.toggle(s)
		})
		ui.Show(func() bool { return meta.Get().Indented }, func() {
			kit.QuietButton("去首行缩进").OnClick(func() {
				mc.trimLineIndent(s)
			})
		})
		enterButton := kit.QuietButton("进入阅读").Tooltip("从当前章节进入阅读")
		enterButton.OnClick(func() {
			mc.enterReaderAtCurrentChapter(s, s.Project.ID)
		})
	})
}

func (mc *manuscriptController) enterReaderAtCurrentChapter(s *Session, id string) {
	target := s.manuscriptOffset() + s.Body.UTF16Prefix(s.Body.Cursor())
	if chapter, ok := chapterAtCursor(s); ok {
		target = chapter.Location
	}
	s.Payload.ReaderOffset = target
	s.reader.JumpReaderToOffset(target)
	s.Payload.ReaderOffset = target
	state := findStateFor(s)
	state.pendingReaderOffset = target
	s.SaveNow(mc.app)
	mc.app.pushPage(routeRead(id))
}

func (mc *manuscriptController) applyEdits(s *Session, stepName string, edits ...textEdit) {
	if len(edits) == 0 {
		return
	}
	s.Body.ApplyEdits(stepName, edits...)
	s.Sync(mc.app)
	text := s.Body.String()
	tailChapters := models.ScanChapters(text)
	if s.BodyWindow != nil {
		offset := s.BodyWindow.StartUTF16
		merged := make([]models.Chapter, 0, len(s.Payload.Chapters)+len(tailChapters))
		for _, ch := range s.Payload.Chapters {
			if ch.Location < offset {
				merged = append(merged, ch)
			}
		}
		for _, ch := range tailChapters {
			ch.Location += offset
			merged = append(merged, ch)
		}
		s.Payload.Chapters = merged
	} else {
		s.Payload.Chapters = tailChapters
	}
	s.WordCount = s.Body.Len()
	if s.BodyWindow != nil {
		s.WordCount += s.BodyWindow.PrefixCharacterCount
	}
	s.scheduleSave(mc.app)
}

func (mc *manuscriptController) trimLineIndent(s *Session) {
	edits := lineIndentEdits(s.Body.String())
	if len(edits) == 0 {
		return
	}
	mc.applyEdits(s, "去首行缩进", edits...)
	mc.app.Toast("已去除首行缩进")
}

func lineIndentEdits(text string) []textEdit {
	var edits []textEdit
	lineStart := 0
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimLeft(line, " \t\u3000")
		if len(trimmed) < len(line) {
			leading := line[:len(line)-len(trimmed)]
			edits = append(edits, textEdit{
				Start: lineStart,
				End:   lineStart + utf8.RuneCountInString(leading),
			})
		}
		lineStart += utf8.RuneCountInString(line) + 1
	}
	return edits
}

func (s *Session) bodyError() (title, msg string) {
	if s == nil {
		return "", ""
	}
	switch {
	case s.BodyError != "":
		return "正文分页异常", s.BodyError
	case s.BodyWriteError != "":
		return "正文保存异常", s.BodyWriteError
	case s.bodyExpandError != "":
		return "正文载入失败", s.bodyExpandError
	default:
		return "", ""
	}
}

// HasBodyWindow reports whether the editor holds only the tail.
func (s *Session) HasBodyWindow() bool {
	return s != nil && s.BodyWindow != nil
}

// FullManuscript joins the unchanged prefix pages with the live editor tail.
func (s *Session) FullManuscript(a sessionBodyHost) (string, error) {
	if s == nil {
		return "", nil
	}
	return workspace.JoinManuscriptPrefix(a.Workspace(), s.Project.ID, s.BodyWindow, s.Body.String())
}

// manuscriptOffset is the UTF-16 position of the editor's first character in
// the full manuscript.
func (s *Session) manuscriptOffset() int {
	if s == nil || s.BodyWindow == nil {
		return 0
	}
	return s.BodyWindow.StartUTF16
}

// LoadEarlierPage prepends the page immediately before the editor window.
func (s *Session) LoadEarlierPage(a sessionBodyHost) {
	if s == nil || s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 {
		return
	}
	s.expandBodyTo(a, s.BodyWindow.StartPage-1)
}

// LoadAllEarlierPages prepends all remaining disk pages before the editor window.
func (s *Session) LoadAllEarlierPages(a sessionBodyHost) {
	s.expandBodyTo(a, 0)
}

func (s *Session) expandBodyTo(a sessionBodyHost, targetStartPage int) {
	if s == nil || s.BodyWindow == nil {
		return
	}
	targetStartPage = max(targetStartPage, 0)
	if s.BodyWindow.StartPage <= targetStartPage {
		return
	}
	if s.BodyError != "" {
		msg := "正文分页读取失败，已停止展开以免覆盖原稿：" + s.BodyError
		s.bodyExpandError = msg
		a.Error(msg)
		return
	}
	if s.bodyExpandRunning {
		return
	}
	s.bodyExpandError = ""
	window := s.BodyWindow
	if a.Window() == nil {
		result := workspace.ExpandBodyWindow(a.Workspace(), s.Project.ID, *window, targetStartPage, s.Body.String())
		if s.reportBodyExpansionProblem(a, result) {
			return
		}
		s.applyBodyExpansion(a, result.BodyExpansion)
		return
	}
	windowCopy := window.Clone()
	projectID := s.Project.ID
	bodyVersion := s.Body.Version()
	tail := s.Body.Snapshot()
	ws := a.Workspace()
	s.bodyExpandRunning = true
	s.bodyExpandRun++
	run := s.bodyExpandRun
	go func() {
		result := workspace.ExpandBodyWindow(ws, projectID, windowCopy, targetStartPage, tail.String())
		a.runOnUI(func() {
			s.finishAsyncBodyExpansion(a, run, windowCopy.StartPage, bodyVersion, result)
		})
	}()
}

func (s *Session) reportBodyExpansionProblem(a sessionBodyHost, result workspace.BodyExpansionResult) bool {
	switch {
	case result.ErrMsg != "":
		s.bodyExpandError = result.ErrMsg
		a.Error(result.ErrMsg)
		return true
	case result.Toast != "":
		a.Toast(result.Toast)
		return true
	default:
		return false
	}
}

func (s *Session) finishAsyncBodyExpansion(a sessionBodyHost, run, startPage int, bodyVersion uint64, result workspace.BodyExpansionResult) {
	if run != s.bodyExpandRun || a.Session() != s {
		return
	}
	s.bodyExpandRunning = false
	if s.reportBodyExpansionProblem(a, result) {
		return
	}
	if s.BodyWindow == nil || s.BodyWindow.StartPage != startPage ||
		s.Body.Version() != bodyVersion {
		a.Toast("正文已变更，已取消本次载入")
		return
	}
	s.applyBodyExpansion(a, result.BodyExpansion)
}

// applyBodyExpansion widens the loaded window and resolves a queued chapter
// destination or restores the current paragraph anchor.
func (s *Session) applyBodyExpansion(a sessionPersistenceHost, expansion workspace.BodyExpansion) {
	s.BodyWindow.StartPage = expansion.StartPage
	s.BodyWindow.StartUTF16 = expansion.StartUTF16
	s.BodyWindow.PrefixCharacterCount = expansion.PrefixChars

	// Any change to StartPage invalidates cached prefix indexes and anchors.
	s.reader.readerPrefixReady = false
	s.reader.readerWindowShifted = true
	s.reader.anchorMarkComputed = false
	s.manuscript.chapterVersion = 0
	s.bodyDirty = true
	s.bodyExpandError = ""

	s.applyManuscriptExpansion(expansion.Text, expansion.PrefixRunes)
	s.Sync(a)
}
