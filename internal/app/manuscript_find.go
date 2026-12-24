package app

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/kit"
)

type findState struct {
	matchCursor
	open, caseSensitive *ui.Signal[bool]
	query, replace      *ui.Signal[string]
	rev                 *ui.Signal[uint64]
	focusQuery          bool
	// pendingLocation and pendingReaderOffset bridge remounts; -1 means no jump.
	pendingLocation, pendingReaderOffset int
	pendingScrollByte                    int
	initialPositioned                    bool
}

// The registry keeps find state across route remounts, bounded to the active Session.
var findRegistry = struct {
	sync.Mutex
	states map[*Session]*findState
}{states: make(map[*Session]*findState)}

func findStateFor(s *Session) *findState {
	findRegistry.Lock()
	defer findRegistry.Unlock()
	states := findRegistry.states
	if state := states[s]; state != nil {
		return state
	}
	clear(states)
	state := &findState{
		current: -1, open: ui.NewSignal(false), caseSensitive: ui.NewSignal(false),
		query: ui.NewSignal(""), replace: ui.NewSignal(""),
		rev: ui.NewSignal[uint64](0), pendingLocation: -1, pendingReaderOffset: -1, pendingScrollByte: -1,
	}
	states[s] = state
	return state
}

func (state *findState) bump()  { state.rev.Set(state.rev.Peek() + 1) }
func (state *findState) close() { state.open.Set(false) }

func (state *findState) toggle(s *Session) {
	if state.open.Peek() {
		state.close()
		return
	}
	selection := s.EditorState.Selection()
	state.anchor = min(selection.Anchor, selection.Head)
	state.recompute(s, state.anchor, false)
	state.selectCurrent(s)
	state.focusQuery = true
	state.bump()
	state.open.Set(true)
}

func (state *findState) recompute(s *Session, anchor int, selectMatch bool) {
	snapshot := s.Editor.Snapshot()
	state.scan(snapshot.String(), snapshot.Version(), state.query.Peek(), state.caseSensitive.Peek(), anchor)
	if selectMatch {
		state.selectCurrent(s)
	}
}

func (state *findState) ensure(s *Session) bool {
	snapshot := s.Editor.Snapshot()
	if state.scanned && state.version == snapshot.Version() &&
		state.matchedQuery == state.query.Peek() && state.matchedCase == state.caseSensitive.Peek() {
		return false
	}
	state.recompute(s, state.currentAnchor(0), false)
	return true
}

func (state *findState) step(s *Session, delta int) {
	if state.advance(delta) {
		state.selectCurrent(s)
		state.bump()
	}
}

func (state *findState) selectCurrent(s *Session) bool {
	match, ok := state.currentMatch()
	if ok {
		s.EditorState.Select(match.Start, match.End)
	}
	return ok
}

func (state *findState) noMatches() bool {
	state.rev.Get()
	return len(state.matches) == 0
}

func (a *App) installFindInput(s *Session, state *findState) {
	s.EditorState.OnInput = func(ev editor.InputEvent) bool {
		if ev.Kind != editor.InputKeyDown || !isManuscriptRoute(ui.Untrack(a.router.Path)) {
			return false
		}
		switch {
		case ev.Mods == ui.Cmd && ev.Key == ui.KeyF:
			if !ev.Repeat {
				state.toggle(s)
			}
			return true
		case ev.Mods == 0 && ev.Key == ui.KeyEscape && state.open.Peek():
			state.close()
			return true
		}
		return false
	}
}

func (a *App) findBar(s *Session, state *findState, narrow bool) {
	c := ui.Current()
	ui.Column().Style(
		style.Width(style.Fill), style.Padding(Space2, Space4), style.Gap(Space2), style.BorderWidth(0, 0, 1, 0),
		deskStyle(c, func(p palette) style.Attr {
			return style.Of(style.Background(p.Field.Alpha(0.28)), style.BorderColor(p.RuleSubtle))
		}),
	).Children(func() {
		ui.AfterFrame(func() {
			if state.ensure(s) {
				state.bump()
			}
		})
		queryWidth, replaceWidth := float32(240), float32(210)
		if narrow {
			queryWidth, replaceWidth = 180, 160
		}
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			query := ui.TextInput(state.query)
			query.Placeholder("查找…").Label("查找内容")
			query.OnChange(func() {
				state.recompute(s, state.anchor, true)
				state.bump()
			}).OnTextKey(func(key ui.TextKey) bool {
				if key.Mods == ui.Shift && key.Key == ui.KeyEnter {
					state.step(s, -1)
					return true
				}
				return findKey(state, key, func() { state.step(s, 1) })
			})
			styleFindField(c, query, queryWidth, state.focusQuery)
			state.focusQuery = false

			ui.Text(func() string {
				state.rev.Get()
				return state.statusLabel()
			}).Style(
				style.Width(88), style.Height(28), style.TextAlign(style.End), style.FontSize(TypeCaptionSize),
				style.FontFeatures("tnum"), style.MaxLines(1), style.NoShrink(true),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			)

			stepButton := func(label string, delta int) {
				el := kit.TextAction(label).Style(style.Height(28))
				el.Disabled(state.noMatches)
				el.OnClick(func() { state.step(s, delta) })
			}
			stepButton("上一处", -1)
			stepButton("下一处", 1)

			findCaseToggle(c, s, state)

			replace := ui.TextInput(state.replace)
			replace.Placeholder("替换为…").Label("替换为")
			replace.OnTextKey(func(key ui.TextKey) bool {
				return findKey(state, key, func() { a.replaceCurrent(s, state) })
			})
			styleFindField(c, replace, replaceWidth, false)

			replaceButton := func(label string, onClick func()) {
				el := quietButton(label).Style(style.Height(28), style.Padding(0, Space3))
				el.Disabled(state.noMatches)
				el.OnClick(onClick)
			}
			replaceButton("替换", func() { a.replaceCurrent(s, state) })
			replaceButton("全部替换", func() { a.replaceAll(s, state) })
		})
	})
}

func findKey(state *findState, key ui.TextKey, enter func()) bool {
	if key.Mods != 0 || (key.Key != ui.KeyEscape && key.Key != ui.KeyEnter) {
		return false
	}
	if key.Key == ui.KeyEscape {
		state.close()
		return true
	}
	enter()
	return true
}

func styleFindField(c *ui.Context, field *ui.TextInputElement, width float32, autoFocus bool) {
	el := kit.ApplyFieldSurface(field.Style(
		style.Width(width), style.Height(ControlHeight), style.Padding(0, Space3), style.FontSize(TypeSmallSize),
		deskStyle(c, func(p palette) style.Attr {
			return style.Of(style.TextColor(p.Ink), style.PlaceholderColor(p.InkTertiary))
		}),
	), RadiusTight)
	if autoFocus {
		el.AutoFocus()
	}
}

func findCaseToggle(c *ui.Context, s *Session, state *findState) {
	selected := func() bool { return state.caseSensitive.Get() }
	button := clickableBase().Label("区分大小写").Tooltip("区分大小写").AccessSelected(selected)
	button.Style(
		style.Width(32), style.Height(32), style.Align(style.Center), style.Justify(style.Center), style.Radius(RadiusTight), motionPress,
		deskStyle(c, func(p palette) style.Attr {
			if selected() {
				return style.Of(style.Background(p.Selected), style.BorderWidth(1), style.BorderColor(p.Accent.Alpha(0.4)))
			}
			return style.Of(style.Background(style.Transparent), style.BorderWidth(1), style.BorderColor(style.Transparent), style.Hover(style.Background(p.Hover)))
		}),
	)
	button.Children(func() {
		ui.Text("Aa").Style(style.FontSize(TypeCaptionSize), style.FontWeight(600), style.MaxLines(1),
			style.TextColor(deskColor(c, func(p palette) style.Color {
				if selected() {
					return p.Accent
				}
				return p.InkMuted
			})))
	})
	button.OnClick(func() {
		anchor := state.currentAnchor(state.anchor)
		state.caseSensitive.Set(!state.caseSensitive.Peek())
		state.recompute(s, anchor, true)
		state.bump()
	})
}

func (a *App) replaceCurrent(s *Session, state *findState) {
	state.ensure(s)
	text := s.Editor.String()
	edit, ok := state.currentEdit(text, state.replace.Peek())
	switch {
	case !ok:
		state.bump()
		return
	case text[edit.Start:edit.End] == edit.Text:
		state.step(s, 1)
		return
	}
	a.applyManuscriptEdits(s, "替换", editor.Edit{Start: edit.Start, End: edit.End, Text: edit.Text})
	state.recompute(s, edit.Start+len(edit.Text), false)
	if !state.selectCurrent(s) {
		caret := min(edit.Start+len(edit.Text), len(s.Editor.String()))
		s.EditorState.Select(caret, caret)
	}
	state.bump()
}

func (a *App) replaceAll(s *Session, state *findState) {
	state.ensure(s)
	if len(state.matches) == 0 {
		state.bump()
		return
	}
	edits := replacementEdits(state.matches, state.replace.Peek())
	editorEdits := make([]editor.Edit, len(edits))
	for i, edit := range edits {
		editorEdits[i] = editor.Edit{Start: edit.Start, End: edit.End, Text: edit.Text}
	}
	a.applyManuscriptEdits(s, "全部替换", editorEdits...)
	a.Toast(fmt.Sprintf("已替换 %d 处", len(edits)))
	state.recompute(s, 0, true)
	state.bump()
}
