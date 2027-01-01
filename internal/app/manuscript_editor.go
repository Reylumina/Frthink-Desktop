package app

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"frthink/internal/app/readerview"
	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
	"frthink/internal/plaintext"
	"frthink/internal/textutil"
)

// bodyEditorLook is the editor configuration that needs a remount when it
// changes: theme, font family, size, line height and paragraph gap are fixed
// when a richtext editor is built, while text and selection live on the
// document.
type bodyEditorLook struct {
	theme        *ui.Theme
	font         string
	size         float32
	lineHeight   float32
	paragraphGap float32
}

func (mc *manuscriptController) bodyEditorLook(c *ui.Context) bodyEditorLook {
	return bodyEditorLookFor(mc.app.BodyTypography(), c.Theme())
}

func bodyEditorLookFor(typography readerview.Typography, theme *ui.Theme) bodyEditorLook {
	size := float32(typography.FontSize)
	if size <= 0 {
		size = models.DefaultBodyFontSize
	}
	line := float32(typography.LineHeight)
	if line <= 0 {
		line = models.DefaultReaderLineHeight
	}
	gap := float32(typography.ParagraphGap)
	if gap < 0 {
		gap = 0
	}
	return bodyEditorLook{
		theme:        theme,
		font:         typography.FontFamily,
		size:         size,
		lineHeight:   line,
		paragraphGap: gap,
	}
}

// bodyEditorTheme maps the window palette to a cached richtext theme so both
// the manuscript and the translation source share one stable theme pointer.
func (mc *manuscriptController) editorTheme(t *ui.Theme) *richtext.Theme {
	key := richtextThemeKey{dark: t.Dark, name: mc.app.settings.ThemeName}
	if mc.app.themes.cachedRichtextTheme != nil && mc.app.themes.cachedRichtextThemeKey == key {
		return mc.app.themes.cachedRichtextTheme
	}
	p := deskPalette(t)
	th := richtext.DefaultTheme()
	th.Text = p.Ink
	th.Muted = p.InkTertiary
	th.Link = p.Accent
	th.Caret = p.Accent
	th.Selection = p.Selection
	th.Code = p.Ink
	th.CodeBackground = p.Field
	th.CodeBlockBackground = p.Field
	th.QuoteBar = p.RuleStrong
	th.QuoteText = p.InkMuted
	th.Marker = p.InkMuted
	th.TableBorder = p.Rule
	th.TableHeaderBackground = p.Field
	mc.app.themes.cachedRichtextThemeKey = key
	mc.app.themes.cachedRichtextTheme = th
	return th
}

// manuscriptEditor renders the shared virtual-paragraph manuscript editor.
// Only the paragraphs in view are laid out, so a split drag reflows the visible
// page instead of rewrapping the whole book.
func (mc *manuscriptController) editor(s *Session) ui.Element {
	c := ui.Current()
	root := ui.Box().Style(
		style.Grow(1),
		style.Width(style.Fill),
		style.MinWidth(0),
		style.MinHeight(0),
	)
	root.Children(func() {
		ui.DynamicOn(func() bodyEditorLook { return mc.bodyEditorLook(c) }, func(look bodyEditorLook) {
			mc.mountedEditor(s, look)
		})
	})
	return root
}

// RenderEditor renders the editor for the active session in the split preview.
func (mc *manuscriptController) RenderEditor() {
	if s := mc.app.Session(); s != nil {
		mc.editor(s)
	}
}

func (mc *manuscriptController) mountedEditor(s *Session, look bodyEditorLook) ui.Element {
	theme := *mc.editorTheme(look.theme)
	if look.size > 0 && look.paragraphGap > 0 {
		theme.ParagraphSpacing = look.paragraphGap / look.size
	}
	el := plaintext.Editor(plaintext.Options{
		Document:        s.Body.doc,
		Label:           "正文",
		Placeholder:     "从这里开始写正文…",
		Font:            look.font,
		FontSize:        look.size,
		LineHeight:      look.lineHeight,
		Theme:           &theme,
		Spans:           manuscriptSpans(look.size * 2),
		NormalizePasted: s.Body.normalizePasted,
		OnEnter:         s.Body.InsertParagraphBreak,
		OnChange:        func() { s.bodyEdited(mc.app) },
		OnKey:           func(ev ui.KeyEvent) bool { return mc.manuscriptKey(s, ev) },
	})
	lineHeight := look.size * look.lineHeight
	ui.Show(func() bool {
		mc.writer.writerControlsRev.Get()
		return s.Payload.ContinuationAnchor != nil
	}, func() {
		overlay := ui.Box().Style(
			style.Position(style.Absolute),
			style.Top(0),
			style.Right(0),
			style.Bottom(0),
			style.Left(0),
		)
		overlay.DrawOver(func(painter *ui.Painter, box ui.Rect) {
			s.drawContinuationAnchor(painter, box, lineHeight)
		})
	})
	s.restoreManuscriptPosition()
	ui.AfterFrame(s.observeManuscriptPosition)
	el.Style(style.Width(style.Fill), style.Height(style.Fill))
	return el
}

// bodyEdited runs after each edit made in the mounted editor.
func (s *Session) bodyEdited(a sessionPersistenceHost) {
	if s == nil || a == nil {
		return
	}
	s.WordCount = manuscriptWordCount(s)
	s.Sync(a)
}

func (mc *manuscriptController) manuscriptKey(s *Session, ev ui.KeyEvent) bool {
	if ev.Mods == ui.Cmd && ev.Key == ui.KeyF {
		if !ev.Repeat && isManuscriptRoute(ui.Untrack(mc.app.routePath)) {
			findStateFor(s).toggle(s)
		}
		return true
	}
	if ev.Mods == 0 && ev.Key == ui.KeyEscape {
		state := findStateFor(s)
		if state.open.Peek() {
			state.close()
			return true
		}
		return false
	}
	return false
}

// manuscriptSpans gives chapter-title lines the heading scale and indents body
// paragraphs' first line without storing rich formatting in the manuscript.
// MyGo's Theme.FirstLineIndent skips the first paragraph and the paragraph
// after a heading, while the reader indents every non-heading paragraph; spans
// keep the two surfaces identical.
func manuscriptSpans(indent float32) func(int, richtext.ParagraphStyle, []ui.Span) []ui.Span {
	return func(_ int, _ richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
		return styleManuscriptSpans(spans, indent)
	}
}

func styleManuscriptSpans(spans []ui.Span, indent float32) []ui.Span {
	if len(spans) == 0 {
		return spans
	}
	line := spans[0].Text
	if len(spans) > 1 {
		var b strings.Builder
		for _, span := range spans {
			b.WriteString(span.Text)
		}
		line = b.String()
	}
	if models.IsChapterHeading(line) {
		for i := range spans {
			spans[i].Style = style.Of(spans[i].Style,
				style.FontSize(ChapterTitleSize),
				style.FontWeight(600),
			)
		}
		return spans
	}
	if indent <= 0 || !textutil.ShouldIndent(line) {
		return spans
	}
	if strings.TrimLeftFunc(line, unicode.IsSpace) != line {
		return spans
	}
	first := spans[0]
	_, size := utf8.DecodeRuneInString(first.Text)
	if size == 0 {
		return spans
	}
	out := make([]ui.Span, 0, len(spans)+1)
	out = append(out, ui.Span{
		Text:  first.Text[:size],
		Style: style.Of(first.Style, style.PaddingLeft(indent)),
	})
	if rest := first.Text[size:]; rest != "" {
		out = append(out, ui.Span{Text: rest, Style: first.Style})
	}
	return append(out, spans[1:]...)
}

// iconAnchorSpark marks the continuation anchor with the same four-point
// spark as the rest of the AI-facing surfaces.
var iconAnchorSpark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="M12 2.8c.5 4.6 3.7 7.8 8.2 8.2-4.5.4-7.7 3.6-8.2 8.2-.5-4.6-3.7-7.8-8.2-8.2 4.5-.4 7.7-3.6 8.2-8.2Z"/></svg>`))

const continuationAnchorSize float32 = 18

func (s *Session) continuationAnchorMarker() (runeOffset int, visible bool) {
	if s == nil || s.Body == nil {
		return 0, false
	}
	anchor := s.Payload.ContinuationAnchor
	if anchor == nil {
		return 0, false
	}
	start := s.manuscriptOffset()
	version := s.Body.Version()
	r := s.reader
	if r.anchorMarkComputed && r.anchorMarkVersion == version &&
		r.anchorMarkAnchor == *anchor && r.anchorMarkStart == start {
		return r.anchorMarkRune, r.anchorMarkVisible
	}
	r.anchorMarkRune, r.anchorMarkVisible = workspace.ResolveContinuationAnchor(s.Body.String(), start, *anchor)
	r.anchorMarkVersion = version
	r.anchorMarkAnchor = *anchor
	r.anchorMarkStart = start
	r.anchorMarkComputed = true
	return r.anchorMarkRune, r.anchorMarkVisible
}

// drawContinuationAnchor paints the spark in the right page inset beside the
// anchor's paragraph. richtext exposes paragraph boxes rather than arbitrary
// rune rectangles, so a wrapped paragraph anchors to its first visible line.
func (s *Session) drawContinuationAnchor(painter *ui.Painter, box ui.Rect, lineHeight float32) {
	offset, visible := s.continuationAnchorMarker()
	if !visible {
		return
	}
	paragraphStart, _ := s.Body.Snapshot().ParagraphRange(offset)
	for _, para := range s.Body.VisibleParagraphs() {
		if para.Start != paragraphStart {
			continue
		}
		height := min(para.Height, lineHeight)
		if height <= 0 {
			height = lineHeight
		}
		y := box.Y + para.Top + height/2
		if y >= box.Y && y <= box.Y+box.H {
			x := box.X + box.W + Space3
			painter.Icon(iconAnchorSpark, ui.Rect{
				X: x - continuationAnchorSize/2,
				Y: y - continuationAnchorSize/2,
				W: continuationAnchorSize,
				H: continuationAnchorSize,
			}, deskPalette(painter.Theme()).Accent)
		}
		return
	}
}
