// Package corpusview renders the corpus library manager: the library picker,
// rules editor, AI extraction panel and virtualized entry editor.
package corpusview

import (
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

// Selection is a reactive string selection readable and writable by the view.
type Selection interface {
	ui.Reader[string]
	Set(string)
}

// Source supplies the corpus libraries and filtered entry indexes.
type Source interface {
	CorpusLibraries() []models.CorpusLibrary
	SelectedLibraryIndex() int
	FilteredEntries(*models.CorpusLibrary) []int
	Extracting() bool
}

// LibraryActions handles library and entry editing actions.
type LibraryActions interface {
	Save()
	SelectLibrary(index int)
	CreateLibrary(name string)
	DeleteLibrary(id string)
	ConfirmDelete(prompt string, accept func())
	FilterChanged()
	AddEntry()
	DeleteEntry(libraryID, entryID string)
	SelectEntry(id string)
}

// ExtractActions handles AI extraction and list registration.
type ExtractActions interface {
	Extract(libraryID, draft string)
	StopExtract()
	ExtractSession(libraryID string)
	ListReady(list *ui.ListElement[int, string])
}

// Props describes everything the corpus manager needs from its owner.
type Props struct {
	Rev           *ui.Signal[uint64]
	LibraryName   *ui.Signal[string]
	Search        *ui.Signal[string]
	EntrySelected Selection
	TagDrafts     map[string]*TagDraft

	NewLibraryName *string
	NewTitle       *string
	NewCategory    *string
	NewText        *string
	ExtractDraft   *string

	HasSession bool

	Source  Source
	Library LibraryActions
	Extract ExtractActions
}

// Render draws the corpus library manager: the library picker and selected
// library editor, followed by the entries card when a library exists.
func Render(p Props) {
	rev := p.Rev
	sectionCard("语料收集库", "可跨书共用的表达参考，按库启用。", func() {
		ui.Dynamic(func() {
			rev.Get()
			librariesSection(p)
		})
	})
	ui.Dynamic(func() {
		rev.Get()
		if len(p.Source.CorpusLibraries()) == 0 {
			return
		}
		sectionCard("语料", "原句逐字保留，只作为可选表达参考。", func() {
			entriesSection(p)
		})
	})
}

// librariesSection draws the library picker and the selected library's rules.
func librariesSection(p Props) {
	libraries := p.Source.CorpusLibraries()
	selected := p.Source.SelectedLibraryIndex()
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
