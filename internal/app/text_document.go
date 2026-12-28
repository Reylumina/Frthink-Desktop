package app

import (
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"frthink/internal/plaintext"
)

// textEdit replaces the runes [Start, End) of a text with Text.
type textEdit struct {
	Start int
	End   int
	Text  string
}

// textStats caches text-derived facts computed once per text version.
type textStats struct {
	version       uint64
	valid         bool
	runes         int
	units         int
	hasLineIndent bool
	nonEmpty      bool
}

func computeTextStats(text string, version uint64) textStats {
	stats := textStats{version: version, valid: true}
	atLineStart := true
	for _, r := range text {
		stats.runes++
		if r > 0xFFFF {
			stats.units += 2
		} else {
			stats.units++
		}
		if !stats.nonEmpty && !unicode.IsSpace(r) {
			stats.nonEmpty = true
		}
		if atLineStart && !stats.hasLineIndent && (r == ' ' || r == '\t' || r == '\u3000') {
			stats.hasLineIndent = true
		}
		atLineStart = r == '\n'
	}
	return stats
}

// textDocument is a live plain-text richtext document with its saved
// snapshot, cached text facts and scroll state. The manuscript body and the
// translation source share it; each surface adds only its own policy.
type textDocument struct {
	doc    *richtext.Document
	saved  richtext.Text
	scroll *ui.ScrollState

	plain      string
	plainVer   uint64
	plainValid bool
	stats      textStats

	mounted       bool
	mountGen      int
	pendingReveal bool
	pendingOffset int
	pendingAlign  style.Alignment
}

func newTextDocument(text string) *textDocument {
	rich := richtext.NewText(plaintext.Normalize(text))
	return &textDocument{
		doc:    richtext.NewDocument(rich),
		saved:  rich,
		scroll: ui.NewScrollState(),
	}
}

// Document exposes the shared richtext document to the plain-text editor.
func (d *textDocument) Document() *richtext.Document {
	if d == nil {
		return nil
	}
	return d.doc
}

func (d *textDocument) Scroll() *ui.ScrollState {
	if d == nil {
		return nil
	}
	return d.scroll
}

// Snapshot returns an immutable version of the text that any goroutine may
// read while the UI keeps editing.
func (d *textDocument) Snapshot() richtext.Text {
	if d == nil {
		return richtext.Text{}
	}
	return ui.Untrack(d.doc.Text)
}

// Version counts edits to the document text.
func (d *textDocument) Version() uint64 {
	if d == nil {
		return 0
	}
	return ui.Untrack(d.doc.Version)
}

// Len is the number of runes in the text.
func (d *textDocument) Len() int {
	if d == nil {
		return 0
	}
	return d.Snapshot().Len()
}

// String returns the plain text, cached for the current document version.
func (d *textDocument) String() string {
	if d == nil {
		return ""
	}
	version := d.Version()
	if d.plainValid && d.plainVer == version {
		return d.plain
	}
	d.plain = d.Snapshot().String()
	d.plainVer = version
	d.plainValid = true
	return d.plain
}

func (d *textDocument) textStats() textStats {
	if d == nil {
		return textStats{valid: true}
	}
	version := d.Version()
	if d.stats.valid && d.stats.version == version {
		return d.stats
	}
	d.stats = computeTextStats(d.String(), version)
	return d.stats
}

func (d *textDocument) NonEmpty() bool {
	return d.textStats().nonEmpty
}

func (d *textDocument) UTF16Len() int {
	return d.textStats().units
}

func (d *textDocument) HasLineIndent() bool {
	return d.textStats().hasLineIndent
}

// Selection returns the document selection in rune offsets. Reading it in a
// binding follows the selection, so the rewrite action appears as it changes.
func (d *textDocument) Selection() (anchor, caret int) {
	if d == nil {
		return 0, 0
	}
	return d.doc.Selection()
}

func (d *textDocument) Cursor() int {
	_, caret := d.Selection()
	return caret
}

func (d *textDocument) SetSelection(anchor, caret int) {
	if d == nil {
		return
	}
	d.doc.SetSelection(anchor, caret)
}

// Modified reports whether the current text differs from the saved one. Undo
// back to the saved version restores the shared snapshot, so the comparison is
// O(1) on the common path.
func (d *textDocument) Modified() bool {
	if d == nil {
		return false
	}
	return !d.Snapshot().Same(d.saved)
}

func (d *textDocument) MarkSaved() {
	if d == nil {
		return
	}
	d.saved = d.Snapshot()
}

// Set replaces the whole text as one undoable edit, as importing a file does.
func (d *textDocument) Set(text string) {
	if d == nil {
		return
	}
	d.ReplaceRange("编辑", 0, d.Len(), text, true)
}

// Load replaces the text and clears undo history, as when a paged window
// widens to include earlier pages.
func (d *textDocument) Load(text string) {
	if d == nil {
		return
	}
	rich := richtext.NewText(plaintext.Normalize(text))
	d.doc.SetText(rich)
	d.saved = rich
	d.pendingReveal = false
}

func (d *textDocument) ReplaceRange(step string, start, end int, text string, selectAfter bool) {
	if d == nil {
		return
	}
	text = plaintext.Normalize(text)
	d.doc.Edit(func(e *richtext.Edit) {
		if step != "" {
			e.Name(step)
		}
		e.ReplaceString(start, end, text, richtext.Attributes{})
		if selectAfter {
			at := start + utf8.RuneCountInString(text)
			e.Select(at, at)
		}
	})
}

func (d *textDocument) Insert(step string, at int, text string) {
	d.ReplaceRange(step, at, at, text, true)
}

func (d *textDocument) Delete(step string, start, end int) {
	d.ReplaceRange(step, start, end, "", false)
}

// ApplyEdits applies several non-overlapping replacements as one named undo
// step. Edits are expressed in the text before the batch.
func (d *textDocument) ApplyEdits(step string, edits ...textEdit) {
	if d == nil || len(edits) == 0 {
		return
	}
	ordered := slices.Clone(edits)
	slices.SortFunc(ordered, func(a, b textEdit) int {
		if a.Start != b.Start {
			return b.Start - a.Start
		}
		return b.End - a.End
	})
	d.doc.Edit(func(e *richtext.Edit) {
		if step != "" {
			e.Name(step)
		}
		for _, edit := range ordered {
			e.ReplaceString(edit.Start, edit.End, plaintext.Normalize(edit.Text), richtext.Attributes{})
		}
	})
}

func (d *textDocument) Undo() bool {
	if d == nil || !ui.Untrack(d.doc.CanUndo) {
		return false
	}
	d.doc.Undo()
	return true
}

func (d *textDocument) Redo() bool {
	if d == nil || !ui.Untrack(d.doc.CanRedo) {
		return false
	}
	d.doc.Redo()
	return true
}

func (d *textDocument) CanUndo() bool {
	return d != nil && ui.Untrack(d.doc.CanUndo)
}

func (d *textDocument) UndoName() string {
	if d == nil {
		return ""
	}
	return ui.Untrack(d.doc.UndoName)
}

func (d *textDocument) RedoName() string {
	if d == nil {
		return ""
	}
	return ui.Untrack(d.doc.RedoName)
}

// AttachEditor records that a richtext editor is mounted for this document.
func (d *textDocument) AttachEditor() int {
	d.mountGen++
	d.mounted = true
	return d.mountGen
}

// DetachEditor clears the mounted flag only for the editor that is still
// current, so an exiting view does not clear its replacement.
func (d *textDocument) DetachEditor(gen int) {
	if d != nil && d.mountGen == gen {
		d.mounted = false
	}
}

// RequestReveal asks the next editor mount to scroll offset into view and
// apply align. A view being rebuilt consumes the request before it is shown.
func (d *textDocument) RequestReveal(offset int, align style.Alignment) {
	if d == nil {
		return
	}
	d.pendingReveal = true
	d.pendingOffset = max(0, min(offset, d.Len()))
	d.pendingAlign = align
}

// NavigateTo selects offset and reveals it in the live editor, or queues the
// reveal for the next mount when no editor is showing the document.
func (d *textDocument) NavigateTo(offset int, align style.Alignment) {
	if d == nil {
		return
	}
	offset = max(0, min(offset, d.Len()))
	d.SetSelection(offset, offset)
	if d.mounted {
		d.doc.ScrollToParagraph(d.paragraphAtRune(offset), align)
		return
	}
	d.RequestReveal(offset, align)
}

func (d *textDocument) applyPendingReveal() {
	if d == nil || !d.pendingReveal || !d.mounted {
		return
	}
	d.pendingReveal = false
	d.doc.ScrollToParagraph(d.paragraphAtRune(d.pendingOffset), d.pendingAlign)
}

func (d *textDocument) paragraphAtRune(offset int) int {
	if offset <= 0 {
		return 0
	}
	paragraph, used := 0, 0
	for _, r := range d.String() {
		if used >= offset {
			break
		}
		if r == '\n' {
			paragraph++
		}
		used++
	}
	return paragraph
}

func (d *textDocument) VisibleParagraphs() []richtext.ParagraphBox {
	if d == nil {
		return nil
	}
	return d.doc.VisibleParagraphs()
}

func (d *textDocument) ParagraphCount() int {
	if d == nil {
		return 0
	}
	return d.Snapshot().ParagraphCount()
}

// UTF16Prefix is the UTF-16 length of the first runes of the text.
func (d *textDocument) UTF16Prefix(runes int) int {
	if d == nil || runes <= 0 {
		return 0
	}
	return utf16PrefixLength(d.String(), runes)
}
