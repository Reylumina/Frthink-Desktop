// Package plaintext renders a plain-text richtext editor that never exposes
// rich formatting: formatting shortcuts and commands are swallowed, and
// clipboard operations transfer plain text only.
package plaintext

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"frthink/internal/core/models"
)

// Options configures a plain-text editor.
type Options struct {
	Document    *richtext.Document
	Label       string
	Placeholder string
	Font        string
	FontSize    float32
	LineHeight  float32
	Theme       *richtext.Theme
	Spans       func(p int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span
	// NormalizePasted adjusts clipboard text before it enters the document.
	// Nil keeps only line-ending normalization.
	NormalizePasted func(string) string
	// OnEnter runs before the editor inserts a paragraph break. Returning true
	// consumes the key.
	OnEnter  func() bool
	OnChange func()
	// OnKey sees keys the plain-text layer does not consume, such as an app's
	// find shortcut. It runs after the plain-text clipboard and format guards.
	OnKey func(ev ui.KeyEvent) bool
}

// Editor builds the plain-text editor over opts.Document. The caller styles
// the returned element.
func Editor(opts Options) ui.Element {
	c := ui.Current()
	el := richtext.EditorBase(opts.Document, richtext.EditorOptions{
		Label:       opts.Label,
		Placeholder: opts.Placeholder,
		Font:        opts.Font,
		FontSize:    opts.FontSize,
		LineHeight:  opts.LineHeight,
		NoMarkdown:  true,
		Theme:       opts.Theme,
		Spans:       opts.Spans,
		OnChange:    opts.OnChange,
		OnKey:       func(key ui.Key, mods ui.Modifiers) bool { return handleKey(c, opts, key, mods) },
		OnCommand:   func(name string) bool { return runCommand(c, opts, name) },
		Menu:        func(m *ui.Menu) { buildMenu(c, opts, m) },
	})
	if opts.OnKey != nil {
		el.OnKey(opts.OnKey)
	}
	return el
}

func notifyEdited(opts Options) {
	if opts.OnChange != nil {
		opts.OnChange()
	}
}

func runCommand(c *ui.Context, opts Options, name string) bool {
	switch name {
	case "copy":
		copyText(c, opts.Document)
		return true
	case "cut":
		if cutText(c, opts.Document) {
			notifyEdited(opts)
		}
		return true
	case "paste", "pasteAndMatchStyle":
		if pasteText(c, opts) {
			notifyEdited(opts)
		}
		return true
	default:
		return isFormatCommand(name)
	}
}

func handleKey(c *ui.Context, opts Options, key ui.Key, mods ui.Modifiers) bool {
	if isFormatShortcut(key, mods) {
		return true
	}
	if key == ui.KeyEnter && mods&^ui.Shift == 0 && opts.OnEnter != nil && opts.OnEnter() {
		return true
	}
	return handleClipboardKey(keyInput{context: c, options: opts, key: key, mods: mods})
}

type keyInput struct {
	context *ui.Context
	options Options
	key     ui.Key
	mods    ui.Modifiers
}

func handleClipboardKey(input keyInput) bool {
	switch input.key {
	case ui.KeyC:
		if input.mods != ui.Cmd {
			return false
		}
		copyText(input.context, input.options.Document)
		return true
	case ui.KeyX:
		if input.mods != ui.Cmd {
			return false
		}
		if cutText(input.context, input.options.Document) {
			notifyEdited(input.options)
		}
		return true
	case ui.KeyV:
		if !isPasteModifiers(input.mods) {
			return false
		}
		if pasteText(input.context, input.options) {
			notifyEdited(input.options)
		}
		return true
	default:
		return false
	}
}

func isPasteModifiers(mods ui.Modifiers) bool {
	return mods == ui.Cmd || mods == ui.Cmd|ui.Shift || mods == ui.Cmd|ui.Alt|ui.Shift
}

func buildMenu(c *ui.Context, opts Options, m *ui.Menu) {
	start, end := selection(opts.Document)
	selected := start != end
	m.Item("剪切").Shortcut(ui.Cmd, ui.KeyX).Disabled(!selected).OnClick(func() {
		if cutText(c, opts.Document) {
			notifyEdited(opts)
		}
	})
	m.Item("复制").Shortcut(ui.Cmd, ui.KeyC).Disabled(!selected).OnClick(func() {
		copyText(c, opts.Document)
	})
	m.Item("粘贴").Shortcut(ui.Cmd, ui.KeyV).OnClick(func() {
		if pasteText(c, opts) {
			notifyEdited(opts)
		}
	})
	m.Separator()
	m.Item("全选").Shortcut(ui.Cmd, ui.KeyA).OnClick(func() {
		opts.Document.SetSelection(0, ui.Untrack(opts.Document.Text).Len())
	})
}

func selection(doc *richtext.Document) (start, end int) {
	if doc == nil {
		return 0, 0
	}
	anchor, caret := doc.Selection()
	return min(anchor, caret), max(anchor, caret)
}

func selectedText(doc *richtext.Document) string {
	start, end := selection(doc)
	if start == end {
		return ""
	}
	return ui.Untrack(doc.Text).Slice(start, end).String()
}

func copyText(c *ui.Context, doc *richtext.Document) {
	if text := selectedText(doc); text != "" {
		c.Clipboard().SetText(text)
	}
}

func cutText(c *ui.Context, doc *richtext.Document) bool {
	text := selectedText(doc)
	if text == "" {
		return false
	}
	c.Clipboard().SetText(text)
	start, end := selection(doc)
	doc.Edit(func(e *richtext.Edit) {
		e.Name("剪切")
		e.ReplaceString(start, end, "", richtext.Attributes{})
		e.Select(start, start)
	})
	return true
}

func pasteText(c *ui.Context, opts Options) bool {
	raw := c.Clipboard().Text()
	text := models.NormalizeNewlines(raw)
	if opts.NormalizePasted != nil {
		text = opts.NormalizePasted(raw)
	}
	if text == "" {
		return false
	}
	doc := opts.Document
	start, end := selection(doc)
	doc.Edit(func(e *richtext.Edit) {
		e.Name("粘贴")
		e.ReplaceString(start, end, text, richtext.Attributes{})
		at := start + utf8.RuneCountInString(text)
		e.Select(at, at)
	})
	return true
}

// isFormatShortcut consumes the formatting chords richtext would otherwise
// apply to plain text.
func isFormatShortcut(key ui.Key, mods ui.Modifiers) bool {
	switch mods {
	case ui.Cmd:
		switch key {
		case ui.KeyB, ui.KeyI, ui.KeyU, ui.KeyK, ui.KeyE, ui.KeyL, ui.KeyR, ui.KeyBracketLeft, ui.KeyBracketRight:
			return true
		default:
		}
	case ui.Cmd | ui.Shift:
		switch key {
		case ui.KeyX, ui.Key7, ui.Key8, ui.KeyL, ui.KeyBracketLeft, ui.KeyBracketRight, ui.KeyBackslash:
			return true
		default:
		}
	case ui.Cmd | ui.Alt:
		return key >= ui.Key0 && key <= ui.Key6
	default:
	}
	return false
}

func isFormatCommand(name string) bool {
	switch name {
	case "bold", "italic", "underline", "strikethrough", "code",
		"bullets", "numbers", "tasks", "indent", "outdent",
		"alignLeft", "alignCenter", "alignRight", "quote", "codeBlock", "link":
		return true
	}
	if level, ok := strings.CutPrefix(name, "heading"); ok && len(level) == 1 && level[0] >= '1' && level[0] <= '6' {
		return true
	}
	return false
}
