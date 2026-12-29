package app

import (
	"iter"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"frthink/internal/core/models"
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
		stats.units += utf16.RuneLen(r)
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

// textDocument is a live plain-text richtext document with its saved snapshot
// and cached text facts. Editing state lives here; each surface owns its own
// viewport and navigation policy.
type textDocument struct {
	doc   *richtext.Document
	saved richtext.Text

	paragraphRule paragraphRule

	plain      string
	plainVer   uint64
	plainValid bool
	stats      textStats

	paraStarts      []int
	paraStartsVer   uint64
	paraStartsValid bool

	// utf16Prefix reuses the last caret conversion so chapter lookups
	// do not rewalk the whole prefix on each cursor move.
	utf16Prefix utf16PrefixCache
}

type paragraphRule uint8

const (
	paragraphRuleSource paragraphRule = iota
	paragraphRuleBody
)

type utf16PrefixCache struct {
	version    uint64
	runes      int
	byteOffset int
	units      int
	valid      bool
}

func newTextDocument(text string) *textDocument {
	return newTextDocumentWith(text, paragraphRuleSource)
}

func newBodyDocument(text string) *textDocument {
	return newTextDocumentWith(text, paragraphRuleBody)
}

func newTextDocumentWith(text string, rule paragraphRule) *textDocument {
	document := &textDocument{paragraphRule: rule}
	rich := richtext.NewText(document.normalizeWholeText(text))
	document.doc = richtext.NewDocument(rich)
	document.saved = rich
	return document
}

func (d *textDocument) normalizeWholeText(text string) string {
	if d != nil && d.paragraphRule == paragraphRuleBody {
		return models.NormalizeBody(text).Text
	}
	return models.NormalizeNewlines(text)
}

func (d *textDocument) normalizeEditText(text string) string {
	if d != nil && d.paragraphRule == paragraphRuleBody {
		return models.NormalizeBodyFragment(text)
	}
	return models.NormalizeNewlines(text)
}

// Document exposes the shared richtext document to the plain-text editor.
func (d *textDocument) Document() *richtext.Document {
	if d == nil {
		return nil
	}
	return d.doc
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

func (d *textDocument) selectedRange() (start, end int) {
	anchor, caret := d.Selection()
	if anchor > caret {
		return caret, anchor
	}
	return anchor, caret
}

// normalizePasted prepares clipboard text for this document. Body pastes trim
// a boundary newline that would touch an existing paragraph break.
func (d *textDocument) normalizePasted(text string) string {
	if d == nil || d.paragraphRule != paragraphRuleBody {
		return models.NormalizeNewlines(text)
	}
	normalized := models.NormalizeBodyFragment(text)
	if normalized == "" {
		return ""
	}
	start, end := d.selectedRange()
	snapshot := d.Snapshot()
	if strings.HasPrefix(normalized, "\n") &&
		(start == 0 || snapshot.Slice(start-1, start).String() == "\n") {
		normalized = strings.TrimPrefix(normalized, "\n")
	}
	if strings.HasSuffix(normalized, "\n") &&
		end < snapshot.Len() && snapshot.Slice(end, end+1).String() == "\n" {
		normalized = strings.TrimSuffix(normalized, "\n")
	}
	return normalized
}

// InsertParagraphBreak lets Enter split a body paragraph without ever creating
// a blank one. It reports true when it consumed the key.
func (d *textDocument) InsertParagraphBreak() bool {
	if d == nil || d.paragraphRule != paragraphRuleBody {
		return false
	}
	start, end := d.selectedRange()
	snapshot := d.Snapshot()
	if start == 0 ||
		snapshot.Slice(start-1, start).String() == "\n" ||
		end < snapshot.Len() && snapshot.Slice(end, end+1).String() == "\n" {
		return true
	}
	d.ReplaceRange("换行", start, end, "\n", true)
	return true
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
	rich := richtext.NewText(d.normalizeWholeText(text))
	d.doc.SetText(rich)
	d.saved = rich
}

func (d *textDocument) ReplaceRange(step string, start, end int, text string, selectAfter bool) {
	if d == nil {
		return
	}
	if start == 0 && end == d.Len() {
		text = d.normalizeWholeText(text)
	} else {
		text = d.normalizeEditText(text)
	}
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
			e.ReplaceString(edit.Start, edit.End, d.normalizeEditText(edit.Text), richtext.Attributes{})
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

func (d *textDocument) paragraphAtRune(offset int) int {
	if d == nil || offset <= 0 {
		return 0
	}
	starts := d.paragraphStarts()
	index, found := slices.BinarySearch(starts, min(offset, d.Len()))
	if found {
		return index
	}
	return max(index-1, 0)
}

func (d *textDocument) paragraphStarts() []int {
	version := d.Version()
	if d.paraStartsValid && d.paraStartsVer == version {
		return d.paraStarts
	}
	d.paraStarts = slices.Collect(paragraphStarts(d.String()))
	d.paraStartsVer = version
	d.paraStartsValid = true
	return d.paraStarts
}

// paragraphStarts yields the rune offset of each paragraph start, matching
// richtext's rule that a newline ends the paragraph it belongs to.
func paragraphStarts(text string) iter.Seq[int] {
	return func(yield func(int) bool) {
		offset := 0
		if !yield(offset) {
			return
		}
		for line := range strings.Lines(text) {
			offset += utf8.RuneCountInString(line)
			if strings.HasSuffix(line, "\n") && !yield(offset) {
				return
			}
		}
	}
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
	version := d.Version()
	text := d.String()
	c := d.utf16Prefix
	if !c.valid || c.version != version {
		c = utf16PrefixCache{version: version, valid: true}
	}
	for c.runes < runes && c.byteOffset < len(text) {
		r, size := utf8.DecodeRuneInString(text[c.byteOffset:])
		c.byteOffset += size
		c.runes++
		c.units += utf16.RuneLen(r)
	}
	for c.runes > runes && c.byteOffset > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:c.byteOffset])
		c.byteOffset -= size
		c.runes--
		c.units -= utf16.RuneLen(r)
	}
	d.utf16Prefix = c
	return c.units
}
