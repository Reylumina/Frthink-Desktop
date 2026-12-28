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
	"frthink/internal/plaintext"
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

func (a *App) bodyEditorLook(c *ui.Context) bodyEditorLook {
	return bodyEditorLookFor(a.readerTypography(), c.Theme())
}

func bodyEditorLookFor(typography readerview.Typography, theme *ui.Theme) bodyEditorLook {
	size := float32(typography.FontSize)
	if size <= 0 {
		size = TypeBodySize
	}
	line := float32(typography.LineHeight)
	if line <= 0 {
		line = TypeBodyLine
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
func (a *App) bodyEditorTheme(t *ui.Theme) *richtext.Theme {
	key := richtextThemeKey{dark: t.Dark, name: a.settings.ThemeName}
	if a.cachedRichtextTheme != nil && a.cachedRichtextThemeKey == key {
		return a.cachedRichtextTheme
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
	a.cachedRichtextThemeKey = key
	a.cachedRichtextTheme = th
	return th
}

// manuscriptEditor renders the shared virtual-paragraph manuscript editor.
// Only the paragraphs in view are laid out, so a split drag reflows the visible
// page instead of rewrapping the whole book.
func (a *App) manuscriptEditor(s *Session) ui.Element {
	c := ui.Current()
	root := ui.Box().Style(
		style.Grow(1),
		style.Width(style.Fill),
		style.MinWidth(0),
		style.MinHeight(0),
	)
	root.Children(func() {
		ui.DynamicOn(func() bodyEditorLook { return a.bodyEditorLook(c) }, func(look bodyEditorLook) {
			a.mountedManuscriptEditor(s, look)
		})
	})
	return root
}

func (a *App) mountedManuscriptEditor(s *Session, look bodyEditorLook) ui.Element {
	el := plaintext.Editor(plaintext.Options{
		Document:    s.Body.doc,
		Label:       "正文",
		Placeholder: "从这里开始写正文…",
		Font:        look.font,
		FontSize:    look.size,
		LineHeight:  look.lineHeight,
		Theme:       a.bodyEditorTheme(look.theme),
		Spans:       manuscriptSpans(look.size * 2),
		Space: func(p int) float32 {
			return s.manuscriptParagraphSpace(p, look.paragraphGap, look.size*look.lineHeight)
		},
		OnChange: func() { s.bodyEdited(a) },
		OnKey:    func(ev ui.KeyEvent) bool { return a.manuscriptKey(s, ev) },
	})
	lineHeight := look.size * look.lineHeight
	if s.Payload.ContinuationAnchor != nil {
		el.DrawOver(func(painter *ui.Painter, box ui.Rect) {
			s.drawContinuationAnchor(painter, box, lineHeight)
		})
	}
	s.restoreManuscriptPosition()
	ui.AfterFrame(s.observeManuscriptPosition)
	el.Style(style.Width(style.Fill), style.Height(style.Fill))
	return el
}

// bodyEdited runs after each edit made in the mounted editor.
func (s *Session) bodyEdited(a *App) {
	if s == nil || a == nil {
		return
	}
	s.WordCount = manuscriptWordCount(s)
	s.Sync(a)
}

func (a *App) manuscriptKey(s *Session, ev ui.KeyEvent) bool {
	if ev.Mods == ui.Cmd && ev.Key == ui.KeyF {
		if !ev.Repeat && isManuscriptRoute(ui.Untrack(a.router.Path)) {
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
	if indent <= 0 || !readerview.ShouldIndent(line) {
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

// manuscriptParagraphSpace mirrors the reader's row gap and chapter-heading
// margins above paragraph p. Blank lines already take a full row, so their
// height is credited against the wanted space rather than doubled.
func (s *Session) manuscriptParagraphSpace(p int, gap, lineHeight float32) float32 {
	if s == nil || s.Body == nil || p <= 0 {
		return 0
	}
	current, ok := s.Body.paragraphText(p)
	if !ok || strings.TrimSpace(current) == "" {
		return 0
	}
	var previous string
	blanks := 0
	for index := p - 1; index >= 0; index-- {
		candidate, ok := s.Body.paragraphText(index)
		if !ok {
			break
		}
		if strings.TrimSpace(candidate) != "" {
			previous = candidate
			break
		}
		blanks++
	}
	if previous == "" {
		return 0
	}
	wanted := gap
	if models.IsChapterHeading(current) {
		wanted += Space8
	}
	if models.IsChapterHeading(previous) {
		wanted += Space4
	}
	return max(wanted-float32(blanks)*lineHeight, 0)
}
