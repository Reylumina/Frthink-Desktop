// Package corpusview renders the corpus library manager: the library picker,
// rules editor, AI extraction panel and virtualized entry editor.
package corpusview

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// TagDraft keeps a tag input's text across reactive rebuilds until the stored
// tags change underneath it.
type TagDraft struct {
	Draft  string
	Synced string
}

// Props describes everything the corpus manager needs from its owner.
type Props struct {
	Rev           *ui.Signal[uint64]
	Libraries     func() []models.CorpusLibrary
	Selected      func() int
	LibraryName   *ui.Signal[string]
	Search        *ui.Signal[string]
	EntrySelected *ui.Signal[string]
	TagDrafts     map[string]*TagDraft

	NewLibraryName *string
	NewTitle       *string
	NewCategory    *string
	NewText        *string
	ExtractDraft   *string

	Extracting func() bool
	HasSession bool
	Filtered   func(*models.CorpusLibrary) []int

	OnSave           func()
	OnSelectLibrary  func(int)
	OnCreateLibrary  func(string)
	OnDeleteLibrary  func(string)
	OnConfirmDelete  func(prompt string, accept func())
	OnFilterChanged  func()
	OnAddEntry       func()
	OnDeleteEntry    func(libraryID, entryID string)
	OnSelectEntry    func(string)
	OnExtract        func(libraryID, draft string)
	OnStopExtract    func()
	OnExtractSession func(libraryID string)
	OnListReady      func(*ui.ListElement[int, string])
}

// Render draws the corpus library manager: the library picker and selected
// library editor, followed by the entries card when a library exists.
func Render(p Props) {
	p = p.withDefaults()
	rev := p.Rev
	sectionCard("语料收集库", "可跨书共用的表达参考，按库启用。", func() {
		ui.Dynamic(func() {
			rev.Get()
			librariesSection(p)
		})
	})
	ui.Dynamic(func() {
		rev.Get()
		if len(p.Libraries()) == 0 {
			return
		}
		sectionCard("语料", "原句逐字保留，只作为可选表达参考。", func() {
			entriesSection(p)
		})
	})
}

// withDefaults fills the optional signals and callbacks so the page builders
// can assume a complete Props.
func (p Props) withDefaults() Props {
	if p.Rev == nil {
		p.Rev = ui.NewSignal[uint64](0)
	}
	if p.Libraries == nil {
		p.Libraries = func() []models.CorpusLibrary { return nil }
	}
	if p.Selected == nil {
		p.Selected = func() int { return 0 }
	}
	if p.LibraryName == nil {
		p.LibraryName = ui.NewSignal("")
	}
	if p.Search == nil {
		p.Search = ui.NewSignal("")
	}
	if p.EntrySelected == nil {
		p.EntrySelected = ui.NewSignal("")
	}
	if p.TagDrafts == nil {
		p.TagDrafts = map[string]*TagDraft{}
	}
	if p.NewLibraryName == nil {
		p.NewLibraryName = new(string)
	}
	if p.NewTitle == nil {
		p.NewTitle = new(string)
	}
	if p.NewCategory == nil {
		p.NewCategory = new(string)
	}
	if p.NewText == nil {
		p.NewText = new(string)
	}
	if p.ExtractDraft == nil {
		p.ExtractDraft = new(string)
	}
	if p.Extracting == nil {
		p.Extracting = func() bool { return false }
	}
	if p.Filtered == nil {
		search := p.Search
		p.Filtered = func(library *models.CorpusLibrary) []int {
			return filterEntries(library, search.Peek())
		}
	}
	return p
}

// librariesSection draws the library picker and the selected library's rules.
func librariesSection(p Props) {
	libraries := p.Libraries()
	selected := p.Selected()
	if selected < 0 || selected >= len(libraries) {
		selected = 0
	}
	c := ui.Current()
	libraryPicker(p, libraries, selected, c)
	if len(libraries) == 0 {
		return
	}
	library := &libraries[selected]
	kit.HairlineRule()
	libraryEditor(p, library, c)
	kit.HairlineRule()
	extractPanel(p, library, c)
}

func sectionCard(title, hint string, body func()) {
	c := ui.Current()
	kit.CardMaterial().Style(style.MinHeight(0), style.Padding(design.Space5)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(design.Space4)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(design.Space1)).Children(func() {
				ui.Text(title).Style(
					style.FontSize(design.TypeHeadingSize),
					style.FontWeight(600),
					style.LetterSpacing(-0.2),
					style.MaxLines(1),
					style.NoShrink(true),
				)
				ui.Text(hint).Style(
					style.FontSize(design.TypeSmallSize),
					style.MaxLines(1),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				)
			})
			body()
		})
	}).Style(style.Width(style.Fill))
}

func filterEntries(library *models.CorpusLibrary, search string) []int {
	filtered := make([]int, 0, len(library.Entries))
	for i := range library.Entries {
		if models.CorpusEntryMatchesSearch(library.Entries[i], search) {
			filtered = append(filtered, i)
		}
	}
	return filtered
}

func splitTags(text string) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n'
	})
	if parts == nil {
		return []string{}
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return slices.DeleteFunc(parts, func(part string) bool { return part == "" })
}

func preview(text string, limit int) string {
	limit = max(limit, 0)
	if !strings.ContainsAny(text, "\r\n") {
		clipped, truncated := clipRunes(text, limit)
		if truncated {
			return clipped + "…"
		}
		return clipped
	}
	var b strings.Builder
	runes := 0
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == '\r' || r == '\n' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if b.Len() > 0 {
			if runes >= limit {
				b.WriteString("…")
				return b.String()
			}
			b.WriteString("；")
			runes++
		}
		clipped, truncated := clipRunes(part, limit-runes)
		b.WriteString(clipped)
		runes += utf8.RuneCountInString(clipped)
		if truncated {
			b.WriteString("…")
			return b.String()
		}
	}
	return b.String()
}

// clipRunes returns at most limit runes from the start of text and reports
// whether text had more runes than fit.
func clipRunes(text string, limit int) (string, bool) {
	runes := 0
	for offset := range text {
		if runes == limit {
			return text[:offset], true
		}
		runes++
	}
	return text, false
}
