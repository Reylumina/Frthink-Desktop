package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/corpusview"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
)

// corpusController holds the corpus library editor's selection, search, drafts
// and extraction task.
type corpusController struct {
	app         *App
	library     int
	newName     string
	newTitle    string
	newCategory string
	newText     string
	searchSig   ui.Signal[string]
	// libraryNameSig keeps a pointer because its first value is the selected
	// library's name rather than the string zero value.
	libraryNameSig   *ui.Signal[string]
	extractDraft     string
	task             taskrun.Slot
	tagDrafts        map[string]*corpusview.TagDraft
	list             *ui.ListElement[int, string]
	selectedSig      ui.Signal[string]
	filterMemo       *ui.Memo[[]int]
	filterMemoLibSig ui.Signal[string]
	rev              ui.Signal[uint64]
}

func newCorpusController(a *App) *corpusController {
	c := &corpusController{app: a}
	c.filterMemo = ui.NewMemoFunc(func() []int {
		_ = c.rev.Get()
		search := c.searchSig.Get()
		libraryID := c.filterMemoLibSig.Get()
		library := c.findLibraryPtr(libraryID)
		if library == nil {
			return nil
		}
		filtered := make([]int, 0, len(library.Entries))
		for i := range library.Entries {
			if models.CorpusEntryMatchesSearch(library.Entries[i], search) {
				filtered = append(filtered, i)
			}
		}
		return filtered
	}, slices.Equal)
	return c
}

func (c *corpusController) reset() {
	c.setSelected("")
	c.list = nil
	c.clearFilterCache()
	c.tagDrafts = nil
}

func (c *corpusController) clearFilterCache() {
	c.invalidate()
}

// revSignal is the revision shared by the corpus dynamic regions so library,
// entry, shortcut and extraction changes update in place.
func (c *corpusController) revSignal() *ui.Signal[uint64] { return &c.rev }

// invalidate wakes the corpus regions without rebuilding the page.
func (c *corpusController) invalidate() {
	sig := c.revSignal()
	postSignal(c.app, func() {
		sig.Set(sig.Peek() + 1)
	})
}

func (c *corpusController) syncSelection() {
	libs := c.app.settings.CorpusLibraries
	if len(libs) == 0 || c.library < 0 || c.library >= len(libs) {
		c.library = 0
	}
	if len(libs) > 0 {
		c.setLibraryName(libs[c.library].Name)
		c.ensureSelection(&libs[c.library])
	}
}

// settingsView is the library manager. The global enable switch belongs to the
// writing behavior card above, so this page does not repeat it.
func (c *corpusController) settingsView() {
	libs := c.app.settings.CorpusLibraries
	name := ""
	if c.library >= 0 && c.library < len(libs) {
		name = libs[c.library].Name
	}
	corpusview.Render(corpusview.Props{
		Rev:            c.revSignal(),
		Libraries:      func() []models.CorpusLibrary { return c.app.settings.CorpusLibraries },
		Selected:       func() int { return c.library },
		LibraryName:    c.libraryNameSignal(name),
		Search:         c.searchSignal(),
		EntrySelected:  c.selectedSignal(),
		TagDrafts:      c.corpusTagDrafts(),
		NewLibraryName: &c.newName,
		NewTitle:       &c.newTitle,
		NewCategory:    &c.newCategory,
		NewText:        &c.newText,
		ExtractDraft:   &c.extractDraft,
		Extracting:     c.task.Active,
		HasSession:     c.app.session != nil,
		Filtered:       c.filteredEntries,
		OnSave:         c.saveSettings,
		OnSelectLibrary: func(index int) {
			c.library = index
			libs := c.app.settings.CorpusLibraries
			if index >= 0 && index < len(libs) {
				c.setLibraryName(libs[index].Name)
			}
			c.invalidate()
		},
		OnCreateLibrary: c.createLibrary,
		OnDeleteLibrary: c.deleteLibrary,
		OnConfirmDelete: c.app.confirm.confirmDelete,
		OnFilterChanged: func() {
			libs := c.app.settings.CorpusLibraries
			if c.library >= 0 && c.library < len(libs) {
				c.ensureSelection(&libs[c.library])
			}
		},
		OnAddEntry:       c.addEntry,
		OnDeleteEntry:    c.deleteEntry,
		OnSelectEntry:    c.setSelected,
		OnExtract:        c.startExtract,
		OnStopExtract:    c.stopExtraction,
		OnExtractSession: c.startSessionExtract,
		OnListReady:      func(list *ui.ListElement[int, string]) { c.list = list },
	})
}

func (c *corpusController) corpusTagDrafts() map[string]*corpusview.TagDraft {
	if c.tagDrafts == nil {
		c.tagDrafts = map[string]*corpusview.TagDraft{}
	}
	return c.tagDrafts
}

func (c *corpusController) createLibrary(rawName string) {
	name := strings.TrimSpace(rawName)
	if name == "" {
		name = "新语料库"
	}
	// When a book is open, scope the new library to that book; otherwise global.
	var projectID *string
	if s := c.app.session; s != nil {
		projectID = new(s.Project.ID)
	}
	settings := &c.app.settings
	settings.CorpusLibraries = append(settings.CorpusLibraries, models.CorpusLibrary{
		ID: models.NewID(), Name: name, Entries: []models.CorpusEntry{},
		Enabled: true, CreatedAt: models.Now(), Rules: "",
		ProcessedKeys: []string{}, DeletedTextKeys: []string{}, ClassifiedKeys: []string{},
		ProjectID: projectID,
	})
	c.library = len(settings.CorpusLibraries) - 1
	c.setLibraryName(name)
	c.newName = ""
	c.saveSettings()
	c.invalidate()
}

func (c *corpusController) deleteLibrary(id string) {
	settings := &c.app.settings
	var removed bool
	settings.CorpusLibraries, removed = removeByID(settings.CorpusLibraries, id, func(l models.CorpusLibrary) string { return l.ID })
	if removed {
		c.library = 0
		if len(settings.CorpusLibraries) > 0 {
			c.setLibraryName(settings.CorpusLibraries[0].Name)
		}
		c.saveSettings()
	}
	c.invalidate()
}

func (c *corpusController) libraryNameSignal(name string) *ui.Signal[string] {
	if c.libraryNameSig == nil {
		c.libraryNameSig = ui.NewSignal(name)
	}
	return c.libraryNameSig
}

func (c *corpusController) setLibraryName(name string) {
	c.libraryNameSignal(name).Set(name)
}

func (c *corpusController) addEntry() {
	libs := c.app.settings.CorpusLibraries
	if c.library < 0 || c.library >= len(libs) {
		return
	}
	library := &libs[c.library]
	title := strings.TrimSpace(c.newTitle)
	text := strings.TrimSpace(c.newText)
	if text == "" {
		return
	}
	if title == "" {
		title = "新增语料"
	}
	library.Entries = append(library.Entries, models.CorpusEntry{
		ID: models.NewID(), Source: "manual", Title: title, Text: text,
		Category: strings.TrimSpace(c.newCategory), Tags: []string{}, CreatedAt: models.Now(),
	})
	c.setSelected(library.Entries[len(library.Entries)-1].ID)
	c.newTitle = ""
	c.newCategory = ""
	c.newText = ""
	if c.list != nil {
		c.list.ScrollTo(len(library.Entries)-1, style.End)
	}
	c.saveSettings()
	c.invalidate()
}

func (c *corpusController) searchSignal() *ui.Signal[string] { return &c.searchSig }

func (c *corpusController) selectedSignal() *ui.Signal[string] { return &c.selectedSig }

func (c *corpusController) setSelected(id string) {
	if c.selectedSig.Peek() != id {
		postSignal(c.app, func() {
			c.selectedSig.Set(id)
		})
	}
}

func (c *corpusController) ensureSelection(library *models.CorpusLibrary) {
	filtered := c.filteredEntries(library)
	selected := c.selectedSignal().Peek()
	if len(filtered) == 0 {
		if selected != "" {
			c.setSelected("")
		}
		return
	}
	if slices.ContainsFunc(filtered, func(index int) bool {
		return index >= 0 && index < len(library.Entries) && library.Entries[index].ID == selected
	}) {
		return
	}
	c.setSelected(library.Entries[filtered[0]].ID)
}

func (c *corpusController) deleteEntry(libraryID, entryID string) {
	library := c.findLibraryPtr(libraryID)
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
	delete(c.tagDrafts, entryID)
	library.Entries = slices.Delete(library.Entries, index, index+1)
	if c.selectedSignal().Peek() == entryID {
		c.setSelected("")
	}
	c.saveSettings()
	c.invalidate()
}

func (c *corpusController) filteredEntries(library *models.CorpusLibrary) []int {
	if library == nil {
		return nil
	}
	if c.findLibraryPtr(library.ID) == nil {
		search := c.searchSignal().Peek()
		filtered := make([]int, 0, len(library.Entries))
		for i := range library.Entries {
			if models.CorpusEntryMatchesSearch(library.Entries[i], search) {
				filtered = append(filtered, i)
			}
		}
		return filtered
	}
	if c.filterMemoLibSig.Peek() != library.ID {
		postSignal(c.app, func() {
			c.filterMemoLibSig.Set(library.ID)
		})
	}
	return c.filterMemo.Peek()
}

func (c *corpusController) saveSettings() {
	c.app.settings.Normalize()
	c.clearFilterCache()
	c.app.scheduleSettingsSave()
}
