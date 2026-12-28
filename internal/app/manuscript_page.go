package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	state := findStateFor(s)
	applyPendingJump(s, state)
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
	text := s.Body.String()
	offset, ok := utf16InWindowRuneOffset(text, s.manuscriptOffset(), state.pendingLocation)
	if !ok {
		if !s.bodyExpandRunning {
			state.pendingLocation = -1
		}
		return
	}
	// The caller rebuilds or mounts the page next; queue the reveal so the new
	// editor consumes it instead of TrackScroll restoring the old row.
	s.Body.SetSelection(offset, offset)
	s.Body.RequestReveal(offset, style.Start)
	state.pendingLocation = -1
}

func (a *App) enterReaderAtCurrentChapter(s *Session, id string) {
	target := s.manuscriptOffset() + s.Body.UTF16Prefix(s.Body.Cursor())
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

func (a *App) applyManuscriptEdits(s *Session, stepName string, edits ...textEdit) {
	if len(edits) == 0 {
		return
	}
	s.Body.ApplyEdits(stepName, edits...)
	s.Sync(a)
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
	s.scheduleSave(a)
}

func trimLineIndent(s *Session, a *App) {
	edits := lineIndentEdits(s.Body.String())
	if len(edits) == 0 {
		return
	}
	a.applyManuscriptEdits(s, "去首行缩进", edits...)
	a.Toast("已去除首行缩进")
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
