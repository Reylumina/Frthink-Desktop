package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/corpusview"
	"frthink/internal/core/models"
)

// corpusState holds the corpus library editor's selection, search, drafts and
// extraction task.
type corpusState struct {
	corpusLibrary        int
	newCorpusName        string
	newCorpusTitle       string
	newCorpusCategory    string
	newCorpusText        string
	corpusSearchSig      *ui.Signal[string]
	corpusLibraryNameSig *ui.Signal[string]
	corpusExtractDraft   string
	corpusTask           bgTask
	tagDrafts            map[string]*corpusview.TagDraft
	corpusList           *ui.ListElement[int, string]
	corpusSelectedSig    *ui.Signal[string]
	corpusFilterKey      corpusFilterKey
	corpusFiltered       []int
	corpusFilterValid    bool
	corpusRev            *ui.Signal[uint64]
}

func (s *corpusState) reset(a *App) {
	a.setCorpusSelected("")
	s.corpusList = nil
	s.corpusFilterKey = corpusFilterKey{}
	s.corpusFiltered = nil
	s.corpusFilterValid = false
	s.tagDrafts = nil
}

// corpusRevSignal is the revision shared by the corpus dynamic regions so
// library, entry, shortcut and extraction changes update in place.
func (a *App) corpusRevSignal() *ui.Signal[uint64] {
	if a.corpusRev == nil {
		a.corpusRev = ui.NewSignal[uint64](0)
	}
	return a.corpusRev
}

// invalidateCorpus wakes the corpus regions without rebuilding the page.
func (a *App) invalidateCorpus() {
	sig := a.corpusRevSignal()
	writeSignal(a, sig, sig.Peek()+1)
}

// corpusSettings is the library manager. The global enable switch belongs to the
// writing behavior card above, so this page does not repeat it.
func (a *App) corpusSettings() {
	name := ""
	if a.corpusLibrary >= 0 && a.corpusLibrary < len(a.settings.CorpusLibraries) {
		name = a.settings.CorpusLibraries[a.corpusLibrary].Name
	}
	corpusview.Render(corpusview.Props{
		Rev:            a.corpusRevSignal(),
		Libraries:      func() []models.CorpusLibrary { return a.settings.CorpusLibraries },
		Selected:       func() int { return a.corpusLibrary },
		LibraryName:    a.corpusLibraryNameSignal(name),
		Search:         a.corpusSearchSignal(),
		EntrySelected:  a.corpusSelectedSignal(),
		TagDrafts:      a.corpusTagDrafts(),
		NewLibraryName: &a.newCorpusName,
		NewTitle:       &a.newCorpusTitle,
		NewCategory:    &a.newCorpusCategory,
		NewText:        &a.newCorpusText,
		ExtractDraft:   &a.corpusExtractDraft,
		Extracting:     a.corpusTask.active,
		HasSession:     a.session != nil,
		Filtered:       a.corpusFilteredEntries,
		OnSave:         a.saveCorpusSettings,
		OnSelectLibrary: func(index int) {
			a.corpusLibrary = index
			if index >= 0 && index < len(a.settings.CorpusLibraries) {
				a.setCorpusLibraryName(a.settings.CorpusLibraries[index].Name)
			}
			a.invalidateCorpus()
		},
		OnCreateLibrary: a.createCorpusLibrary,
		OnDeleteLibrary: a.deleteCorpusLibrary,
		OnConfirmDelete: a.confirmDelete,
		OnFilterChanged: func() {
			if a.corpusLibrary >= 0 && a.corpusLibrary < len(a.settings.CorpusLibraries) {
				a.ensureCorpusSelection(&a.settings.CorpusLibraries[a.corpusLibrary])
			}
		},
		OnAddEntry:       a.addCorpusEntry,
		OnDeleteEntry:    a.deleteCorpusEntry,
		OnSelectEntry:    a.setCorpusSelected,
		OnExtract:        a.startCorpusExtract,
		OnStopExtract:    a.stopCorpusExtraction,
		OnExtractSession: a.startCorpusSessionExtract,
		OnListReady:      func(list *ui.ListElement[int, string]) { a.corpusList = list },
	})
}

func (a *App) corpusTagDrafts() map[string]*corpusview.TagDraft {
	if a.tagDrafts == nil {
		a.tagDrafts = map[string]*corpusview.TagDraft{}
	}
	return a.tagDrafts
}

func (a *App) createCorpusLibrary(rawName string) {
	name := strings.TrimSpace(rawName)
	if name == "" {
		name = "新语料库"
	}
	// When a book is open, scope the new library to that book; otherwise global.
	var projectID *string
	if s := a.session; s != nil {
		projectID = new(s.Project.ID)
	}
	a.settings.CorpusLibraries = append(a.settings.CorpusLibraries, models.CorpusLibrary{
		ID: models.NewID(), Name: name, Entries: []models.CorpusEntry{},
		Enabled: true, CreatedAt: models.Now(), Rules: "",
		ProcessedKeys: []string{}, DeletedTextKeys: []string{}, ClassifiedKeys: []string{},
		ProjectID: projectID,
	})
	a.corpusLibrary = len(a.settings.CorpusLibraries) - 1
	a.setCorpusLibraryName(name)
	a.newCorpusName = ""
	a.saveCorpusSettings()
	a.invalidateCorpus()
}

func (a *App) deleteCorpusLibrary(id string) {
	var removed bool
	a.settings.CorpusLibraries, removed = removeByID(a.settings.CorpusLibraries, id, func(l models.CorpusLibrary) string { return l.ID })
	if removed {
		a.corpusLibrary = 0
		if len(a.settings.CorpusLibraries) > 0 {
			a.setCorpusLibraryName(a.settings.CorpusLibraries[0].Name)
		}
		a.saveCorpusSettings()
	}
	a.invalidateCorpus()
}

func (a *App) corpusLibraryNameSignal(name string) *ui.Signal[string] {
	if a.corpusLibraryNameSig == nil {
		a.corpusLibraryNameSig = ui.NewSignal(name)
	}
	return a.corpusLibraryNameSig
}

func (a *App) setCorpusLibraryName(name string) {
	a.corpusLibraryNameSignal(name).Set(name)
}

func (a *App) addCorpusEntry() {
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(a.settings.CorpusLibraries) {
		return
	}
	library := &a.settings.CorpusLibraries[a.corpusLibrary]
	title := strings.TrimSpace(a.newCorpusTitle)
	text := strings.TrimSpace(a.newCorpusText)
	if text == "" {
		return
	}
	if title == "" {
		title = "新增语料"
	}
	library.Entries = append(library.Entries, models.CorpusEntry{
		ID: models.NewID(), Source: "manual", Title: title, Text: text,
		Category: strings.TrimSpace(a.newCorpusCategory), Tags: []string{}, CreatedAt: models.Now(),
	})
	a.setCorpusSelected(library.Entries[len(library.Entries)-1].ID)
	a.newCorpusTitle = ""
	a.newCorpusCategory = ""
	a.newCorpusText = ""
	if a.corpusList != nil {
		a.corpusList.ScrollTo(len(library.Entries)-1, style.End)
	}
	a.saveCorpusSettings()
	a.invalidateCorpus()
}

func (a *App) corpusSearchSignal() *ui.Signal[string] {
	if a.corpusSearchSig == nil {
		a.corpusSearchSig = ui.NewSignal("")
	}
	return a.corpusSearchSig
}

func (a *App) corpusSelectedSignal() *ui.Signal[string] {
	if a.corpusSelectedSig == nil {
		a.corpusSelectedSig = ui.NewSignal("")
	}
	return a.corpusSelectedSig
}

func (a *App) setCorpusSelected(id string) {
	writeSignal(a, a.corpusSelectedSignal(), id)
}

func (a *App) ensureCorpusSelection(library *models.CorpusLibrary) {
	filtered := a.corpusFilteredEntries(library)
	selected := a.corpusSelectedSignal().Peek()
	if len(filtered) == 0 {
		if selected != "" {
			a.setCorpusSelected("")
		}
		return
	}
	if slices.ContainsFunc(filtered, func(index int) bool {
		return index >= 0 && index < len(library.Entries) && library.Entries[index].ID == selected
	}) {
		return
	}
	a.setCorpusSelected(library.Entries[filtered[0]].ID)
}

func (a *App) deleteCorpusEntry(libraryID, entryID string) {
	library := a.findCorpusLibraryPtr(libraryID)
	if library == nil {
		return
	}
	index := slices.IndexFunc(library.Entries, func(entry models.CorpusEntry) bool { return entry.ID == entryID })
	if index < 0 {
		return
	}
	if key := models.CorpusTextKey(library.Entries[index].Text); key != "" {
		library.DeletedTextKeys = appendUnique(library.DeletedTextKeys, key)
	}
	delete(a.tagDrafts, entryID)
	library.Entries = slices.Delete(library.Entries, index, index+1)
	if a.corpusSelectedSignal().Peek() == entryID {
		a.setCorpusSelected("")
	}
	a.saveCorpusSettings()
	a.invalidateCorpus()
}

func (a *App) corpusFilteredEntries(library *models.CorpusLibrary) []int {
	search := a.corpusSearchSignal().Peek()
	query := strings.ToLower(strings.TrimSpace(search))
	key := corpusFilterKey{
		libraryID: library.ID, query: query, count: len(library.Entries),
		rev: a.corpusRevSignal().Peek(), fingerprint: corpusEntriesFingerprint(library),
	}
	if a.corpusFilterValid && a.corpusFilterKey == key {
		return a.corpusFiltered
	}
	filtered := make([]int, 0, len(library.Entries))
	for i := range library.Entries {
		if models.CorpusEntryMatchesSearch(library.Entries[i], search) {
			filtered = append(filtered, i)
		}
	}
	a.corpusFiltered = filtered
	a.corpusFilterKey = key
	a.corpusFilterValid = true
	return filtered
}

func corpusEntriesFingerprint(library *models.CorpusLibrary) uint64 {
	h := hashAddString(uint64(fnvOffset64), library.ID)
	h = hashAddInt(h, len(library.Entries))
	for i := range library.Entries {
		entry := &library.Entries[i]
		h = hashAddString(h, entry.ID)
		h = hashAddString(h, entry.Title)
		h = hashAddString(h, entry.Category)
		h = hashAddString(h, entry.Text)
		h = hashAddInt(h, len(entry.Tags))
		for _, tag := range entry.Tags {
			h = hashAddString(h, tag)
		}
	}
	return h
}

func (a *App) saveCorpusSettings() {
	a.settings.Normalize()
	a.corpusFilterValid = false
	a.scheduleSettingsSave()
}
