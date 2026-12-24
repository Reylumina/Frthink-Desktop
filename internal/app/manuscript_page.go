package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// manuscriptPage is the full-screen manuscript page. The conversation owns the
// writer route; the paper gets its own page so both surfaces keep a readable
// measure and the chat never becomes a reading pane.
func (a *App) manuscriptPage(id string) {
	c := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("正在打开正文…").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	s.Sync(a)
	a.syncBodyTypography(s)
	a.syncManuscriptStyles(s)
	state := findStateFor(s)
	applyPendingJump(s, state)
	positionManuscriptInitially(s, state)
	a.installFindInput(s, state)
	ui.Watch(c.Theme, func(theme, _ *ui.Theme) {
		if et := a.editorTheme(theme); s.EditorState.Theme != et {
			s.EditorState.Theme = et
			s.EditorState.Refresh()
		}
	})
	narrow := isNarrow()
	page := ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(deskColor(c, func(p palette) style.Color { return p.Sheet })),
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
		a.manuscriptHeader(s, state, narrow)
		ui.Show(state.open, func() {
			ui.Shortcut(0, ui.KeyEscape, func() {
				state.close()
			})
			a.findBar(s, state, narrow)
		})
		a.manuscript(s, narrow)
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
		Words:     fmt.Sprintf("%s 字", formatCount(manuscriptWordCount(s))),
		SaveLabel: saveLabel,
		SaveTone:  saveTone,
		Indented:  editorHasLineIndent(s),
	}
}

func manuscriptScrollPercent(s *Session) (float64, bool) {
	if s == nil || s.EditorState == nil || s.Editor == nil {
		return 0, false
	}
	totalLines := s.Editor.LineCount()
	if totalLines <= 1 {
		return 0, false
	}
	first, last := s.EditorState.VisibleLines()
	if last >= totalLines-1 {
		return 100, true
	}
	denom := max(totalLines-max(last-first, 1), 1)
	pct := float64(first) / float64(denom) * 100
	return min(max(pct, 0), 100), true
}

// positionManuscriptInitially aligns a freshly opened manuscript to the
// continuation anchor, the saved ReaderOffset, or the end of the text rather
// than always dropping the author at chapter 1.
func positionManuscriptInitially(s *Session, state *findState) {
	if state.initialPositioned || s.EditorState == nil || s.Editor == nil {
		return
	}
	state.initialPositioned = true
	if state.pendingLocation >= 0 || s.EditorState.Selection().Head != 0 {
		return
	}
	text := s.Editor.String()
	if text == "" {
		return
	}
	start := s.manuscriptOffset()
	endUTF16 := start + utf16Length(text)
	targetByte := -1
	switch {
	case s.Payload.ContinuationAnchor != nil:
		anchor := *s.Payload.ContinuationAnchor
		if anchor >= start && anchor <= endUTF16 {
			targetByte = byteOffsetForUTF16(text, anchor-start)
		}
	case s.Payload.ReaderOffset > 0:
		if s.Payload.ReaderOffset >= start && s.Payload.ReaderOffset <= endUTF16 {
			targetByte = byteOffsetForUTF16(text, s.Payload.ReaderOffset-start)
		}
	}
	if targetByte < 0 {
		return
	}
	s.EditorState.Select(targetByte, targetByte)
	s.EditorState.ScrollTo(s.Editor.Pos(targetByte).Line)
}

func (a *App) jumpToEditorChapter(s *Session, index int) {
	chapters := s.Payload.Chapters
	if s == nil || index < 0 || index >= len(chapters) {
		return
	}
	offsets := s.chapterByteOffsets()
	if index < len(offsets) && offsets[index] >= 0 {
		offset := offsets[index]
		s.EditorState.Select(offset, offset)
		s.EditorState.ScrollTo(s.Editor.Pos(offset).Line)
		s.Payload.ReaderOffset = chapters[index].Location
		a.Invalidate()
		return
	}
	state := findStateFor(s)
	state.pendingLocation = chapters[index].Location
	s.LoadAllEarlierPages(a)
}

func currentChapterIndexForScroll(s *Session) int {
	if s == nil || len(s.Payload.Chapters) == 0 {
		return -1
	}
	if s.EditorState != nil && s.Editor != nil {
		offsets := s.chapterByteOffsets()
		if len(offsets) > 0 {
			first, last := s.EditorState.VisibleLines()
			lineStart := s.Editor.Offset(editor.Pos{Line: first})
			// Prefer the caret's chapter when it is inside the viewport near the
			// end of the book, where a short final chapter cannot scroll to top.
			if last >= s.Editor.LineCount()-1 {
				cursor := s.EditorState.Selection().Head
				if idx := chapterAtByteOffset(offsets, cursor); idx >= 0 {
					return idx
				}
			}
			if idx := chapterAtByteOffset(offsets, lineStart); idx >= 0 {
				return idx
			}
			// On a paged book, lines before the first loaded heading belong to
			// the chapter right before the window rather than chapter 1.
			if idx := firstLoadedChapterIndex(offsets); idx > 0 {
				return idx - 1
			}
		}
	}
	return currentChapterIndex(s)
}

func firstLoadedChapterIndex(offsets []int) int {
	for i, off := range offsets {
		if off >= 0 {
			return i
		}
	}
	return -1
}

func chapterAtByteOffset(offsets []int, byteOffset int) int {
	active := -1
	for i, off := range offsets {
		if off >= 0 && off <= byteOffset {
			active = i
		}
	}
	return active
}

func manuscriptWordCount(s *Session) int {
	count := editorRuneCount(s)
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
	case s.Editor.Modified():
		return "未保存", kit.StatusWarning
	default:
		return "已保存", kit.StatusSuccess
	}
}

func (a *App) manuscriptHeader(s *Session, state *findState, narrow bool) {
	c := ui.Current()
	meta := ui.NewSignal(manuscriptMetaFor(s))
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
			a.manuscriptBackButton(c, s)
			actionRule()
			manuscriptSummary(c, a, s, meta)
			a.manuscriptActions(c, s, state, meta)
		})
		divider()
	})
}

func (a *App) manuscriptBackButton(c *ui.Context, s *Session) {
	back := clickableBase().Label("返回码字机").Tooltip("返回码字机").Style(
		style.Height(ControlHeightSmall),
		style.Padding(0, Space2),
		style.Gap(Space1),
		style.Radius(RadiusControl),
		style.NoShrink(true),
		motionHover,
		deskStyle(c, func(p palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}),
	)
	back.Children(func() {
		ui.Icon(iconArrow).Style(
			style.Width(15),
			style.Height(15),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		ui.Text("码字机").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
	back.OnClick(func() {
		a.goBack(routeWrite(s.Project.ID))
	})
}

func manuscriptSummary(c *ui.Context, a *App, s *Session, meta *ui.Signal[manuscriptMeta]) {
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
		ui.Text(s.Project.Title).Style(
			style.Font(a.uiFontFamily()),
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
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Text(func() string {
				return meta.Get().Words
			}).Style(
				style.FontSize(TypeCaptionSize),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
				style.NoShrink(true),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Dynamic(func() {
				current := meta.Get()
				kit.StatusBadge(current.SaveLabel, current.SaveTone)
			})
		})
	})
}

func (a *App) manuscriptActions(c *ui.Context, s *Session, state *findState, meta *ui.Signal[manuscriptMeta]) {
	ui.Row().Style(style.Gap(Space2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		findButton := quietButton("查找").Tooltip("查找与替换（Ctrl+F）")
		findButton.AccessSelected(func() bool { return state.open.Get() })
		findButton.Style(deskStyle(c, func(p palette) style.Attr {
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
			quietButton("去首行缩进").OnClick(func() {
				trimLineIndent(s, a)
			})
		})
		enterButton := quietButton("进入阅读").Tooltip("从当前章节进入阅读")
		enterButton.OnClick(func() {
			a.enterReaderAtCurrentChapter(s, s.Project.ID)
		})
	})
}

func applyPendingJump(s *Session, state *findState) {
	if state.pendingLocation < 0 {
		return
	}
	start := s.manuscriptOffset()
	text := s.Editor.String()
	if state.pendingLocation < start || state.pendingLocation > start+utf16Length(text) {
		if !s.bodyExpandRunning {
			state.pendingLocation = -1
		}
		return
	}
	offset := byteOffsetForUTF16(text, state.pendingLocation-start)
	s.EditorState.Select(offset, offset)
	s.EditorState.ScrollTo(s.Editor.Pos(offset).Line)
	state.pendingLocation = -1
}

func (a *App) enterReaderAtCurrentChapter(s *Session, id string) {
	text := s.Editor.String()
	cursor := utf8Boundary(text, s.EditorState.Cursor())
	target := s.manuscriptOffset() + utf16Length(text[:cursor])
	if chapter, ok := chapterAtCursor(s); ok {
		target = chapter.Location
	}
	s.Payload.ReaderOffset = target
	s.JumpReaderToOffset(target)
	s.Payload.ReaderOffset = target
	state := findStateFor(s)
	state.pendingReaderOffset = target
	s.SaveNow(a)
	a.pushPage(routeRead(id))
}

func (a *App) applyManuscriptEdits(s *Session, stepName string, edits ...editor.Edit) {
	if len(edits) == 0 {
		return
	}
	s.Editor.Transact(func() {
		s.Editor.NameStep(stepName)
		s.Editor.Edit(edits...)
	})
	s.lineStylesSet = false
	s.Sync(a)
	text := s.Editor.String()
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
	s.WordCount = utf8.RuneCountInString(text)
	if s.BodyWindow != nil {
		s.WordCount += s.BodyWindow.PrefixCharacterCount
	}
	s.scheduleSave(a)
}

func trimLineIndent(s *Session, a *App) {
	edits := lineIndentEdits(s.Editor.String())
	if len(edits) == 0 {
		return
	}
	a.applyManuscriptEdits(s, "去首行缩进", edits...)
	a.Toast("已去除首行缩进")
}

func lineIndentEdits(text string) []editor.Edit {
	var edits []editor.Edit
	for lineStart := 0; lineStart <= len(text); {
		lineEnd := strings.IndexByte(text[lineStart:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd += lineStart
		}
		line := text[lineStart:lineEnd]
		trimmed := strings.TrimLeft(line, " \t\u3000")
		if len(trimmed) < len(line) {
			edits = append(edits, editor.Edit{
				Start: lineStart,
				End:   lineStart + len(line) - len(trimmed),
			})
		}
		if lineEnd == len(text) {
			break
		}
		lineStart = lineEnd + 1
	}
	return edits
}
