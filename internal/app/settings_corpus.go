package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/corpusview"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/engine/runtime"
)

// corpusController holds the corpus library editor's selection, search, drafts
// and extraction task.
type corpusController struct {
	host        corpusHost
	confirm     *confirmController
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
	defaultMemo      *ui.Memo[string]
	selectedMemo     *ui.Memo[string]
	filterMemo       *ui.Memo[[]int]
	filterMemoLibSig ui.Signal[string]
	rev              ui.Signal[uint64]
}

type corpusHost interface {
	controllerRuntimeHost
	controllerAsyncHost
	sessionPersistenceHost
	settingsDocument() *models.AppSettings
	readyProvider(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
	scheduleSettingsSave()
}

func newCorpusController(host corpusHost, confirm *confirmController) *corpusController {
	c := &corpusController{host: host, confirm: confirm}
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
	c.defaultMemo = ui.NewMemo(func() string {
		filtered := c.filterMemo.Get()
		library := c.findLibraryPtr(c.filterMemoLibSig.Get())
		if library == nil || len(filtered) == 0 {
			return ""
		}
		index := filtered[0]
		if index < 0 || index >= len(library.Entries) {
			return ""
		}
		return library.Entries[index].ID
	})
	c.selectedMemo = ui.NewMemo(func() string {
		return c.defaultMemo.Get()
	})
	return c
}

func (c *corpusController) reset() {
	c.setSelected("")
	c.list = nil
	c.invalidate()
	c.tagDrafts = nil
}

// revSignal is the revision shared by the corpus dynamic regions so library,
// entry, shortcut and extraction changes update in place.
func (c *corpusController) revSignal() *ui.Signal[uint64] {
	return &c.rev
}

// invalidate wakes the corpus regions without rebuilding the page.
func (c *corpusController) invalidate() {
	sig := c.revSignal()
	c.host.postSignal(func() {
		sig.Set(sig.Peek() + 1)
	})
}

// settingsView is the library manager. The global enable switch belongs to the
// writing behavior card above, so this page does not repeat it.
func (c *corpusController) settingsView() {
	libs := c.host.settingsDocument().CorpusLibraries
	name := ""
	if c.library >= 0 && c.library < len(libs) {
		name = libs[c.library].Name
	}
	corpusview.Render(corpusview.Props{
		Rev:            c.revSignal(),
		LibraryName:    c.libraryNameSignal(name),
		Search:         c.searchSignal(),
		EntrySelected:  c.selectedSignal(),
		TagDrafts:      c.corpusTagDrafts(),
		NewLibraryName: &c.newName,
		NewTitle:       &c.newTitle,
		NewCategory:    &c.newCategory,
		NewText:        &c.newText,
		ExtractDraft:   &c.extractDraft,
		HasSession:     c.host.Session() != nil,
		Source:         c,
		Library:        c,
		Extract:        c,
	})
}

func (c *corpusController) CorpusLibraries() []models.CorpusLibrary {
	return c.host.settingsDocument().CorpusLibraries
}

func (c *corpusController) SelectedLibraryIndex() int {
	return c.library
}

func (c *corpusController) FilteredEntries(library *models.CorpusLibrary) []int {
	return c.filteredEntries(library)
}

func (c *corpusController) Extracting() bool {
	return c.task.Active()
}

func (c *corpusController) Save() {
	c.saveSettings()
}

func (c *corpusController) SelectLibrary(index int) {
	c.library = index
	libs := c.host.settingsDocument().CorpusLibraries
	if index >= 0 && index < len(libs) {
		c.setLibraryName(libs[index].Name)
		c.syncFilterMemoLibrary(libs[index].ID)
	}
	c.invalidate()
}

func (c *corpusController) CreateLibrary(rawName string) {
	c.createLibrary(rawName)
}

func (c *corpusController) DeleteLibrary(id string) {
	c.deleteLibrary(id)
}

func (c *corpusController) ConfirmDelete(prompt string, accept func()) {
	c.confirm.confirmDelete(prompt, accept)
}

func (c *corpusController) FilterChanged() {
	libs := c.host.settingsDocument().CorpusLibraries
	if c.library >= 0 && c.library < len(libs) {
		c.syncFilterMemoLibrary(libs[c.library].ID)
	}
}

func (c *corpusController) syncFilterMemoLibrary(libID string) {
	if c.filterMemoLibSig.Peek() == libID {
		return
	}
	c.host.postSignal(func() {
		c.filterMemoLibSig.Set(libID)
	})
}

func (c *corpusController) AddEntry() {
	c.addEntry()
}

func (c *corpusController) DeleteEntry(libraryID, entryID string) {
	c.deleteEntry(libraryID, entryID)
}

func (c *corpusController) SelectEntry(id string) {
	c.setSelected(id)
}

func (c *corpusController) Extract(libraryID, draft string) {
	c.startExtract(libraryID, draft)
}

func (c *corpusController) StopExtract() {
	c.stopExtraction()
}

func (c *corpusController) ExtractSession(libraryID string) {
	c.startSessionExtract(libraryID)
}

func (c *corpusController) ListReady(list *ui.ListElement[int, string]) {
	c.list = list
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
	if s := c.host.Session(); s != nil {
		projectID = new(s.Project.ID)
	}
	settings := c.host.settingsDocument()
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
	settings := c.host.settingsDocument()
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
	libs := c.host.settingsDocument().CorpusLibraries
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

func (c *corpusController) searchSignal() *ui.Signal[string] {
	return &c.searchSig
}

func (c *corpusController) selectedSignal() *ui.Memo[string] {
	return c.selectedMemo
}

func (c *corpusController) setSelected(id string) {
	if c.selectedMemo.Peek() != id {
		c.host.postSignal(func() {
			c.selectedMemo.Set(id)
		})
	}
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
		library.DeletedTextKeys = runtime.AppendUnique(library.DeletedTextKeys, key)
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
		c.host.postSignal(func() {
			c.filterMemoLibSig.Set(library.ID)
		})
	}
	return c.filterMemo.Peek()
}

func (c *corpusController) saveSettings() {
	c.host.settingsDocument().Normalize()
	c.invalidate()
	c.host.scheduleSettingsSave()
}
