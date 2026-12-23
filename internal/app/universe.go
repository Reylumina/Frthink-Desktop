package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/universeview"
	"frthink/internal/core/models"
)

type universeState struct {
	universeCacheKey    universeCacheKey
	universeCache       []models.UniverseEntry
	universeCacheValid  bool
	universeSelectedSig *ui.Signal[string]
	universeRev         *ui.Signal[uint64]
	universeCreateOpen  *ui.Signal[bool]
}

func (a *App) sortedUniverseEntries() []models.UniverseEntry {
	key := universeCacheKey{
		count:       len(a.settings.UniverseEntries),
		rev:         a.settingsRev,
		fingerprint: universeFingerprint(a.settings.UniverseEntries),
	}
	if a.universeCacheValid && a.universeCacheKey == key {
		return a.universeCache
	}
	entries := append([]models.UniverseEntry(nil), a.settings.UniverseEntries...)
	slices.SortStableFunc(entries, func(a, b models.UniverseEntry) int {
		return b.UpdatedAt.Compare(a.UpdatedAt.Time)
	})
	a.universeCache = entries
	a.universeCacheKey = key
	a.universeCacheValid = true
	return entries
}

func universeFingerprint(entries []models.UniverseEntry) uint64 {
	h := hashAddInt(uint64(fnvOffset64), len(entries))
	for i := range entries {
		entry := &entries[i]
		h = hashAddString(h, entry.ID)
		h = hashAddString(h, string(entry.Kind))
		h = hashAddString(h, entry.Title)
		h = hashAddString(h, entry.Body)
		h = hashAddInt(h, int(entry.UpdatedAt.UnixNano()))
		if entry.Enabled {
			h = hashAddInt(h, 1)
		}
	}
	return h
}

func (a *App) universeEntry(id string) *models.UniverseEntry {
	for i := range a.settings.UniverseEntries {
		if a.settings.UniverseEntries[i].ID == id {
			return &a.settings.UniverseEntries[i]
		}
	}
	return nil
}

func (a *App) selectedUniverseEntry() *models.UniverseEntry {
	selected := a.universeSelectedSignal().Peek()
	if selected == "" {
		return nil
	}
	return a.universeEntry(selected)
}

func (a *App) universeSelectedSignal() *ui.Signal[string] {
	if a.universeSelectedSig == nil {
		a.universeSelectedSig = ui.NewSignal("")
	}
	return a.universeSelectedSig
}

func (a *App) setUniverseSelected(id string) {
	writeSignal(a, a.universeSelectedSignal(), id)
}

func (a *App) universeRevSignal() *ui.Signal[uint64] {
	if a.universeRev == nil {
		a.universeRev = ui.NewSignal[uint64](0)
	}
	return a.universeRev
}

func (a *App) invalidateUniverse() {
	sig := a.universeRevSignal()
	writeSignal(a, sig, sig.Peek()+1)
}

func (a *App) universePage() {
	universeview.Render(universeview.Props{
		UIFont:       a.uiFontFamily(),
		Narrow:       isNarrow() || a.pageWidth() < 900,
		ContentWidth: a.contentWidth(),
		Rev:          a.universeRevSignal(),
		Selected:     a.universeSelectedSignal(),
		CreateOpen:   a.universeCreateOpen,
		Entries:      a.sortedUniverseEntries,
		Entry:        a.universeEntry,
		Enabled: func(entry models.UniverseEntry) bool {
			on, _ := a.universeEnabled(entry)
			return on
		},
		HasSession:       a.session != nil,
		SharedSourcesRev: a.sharedSourcesRevSignal(),
		SharedSources:    a.universeSharedSources,
		OnBack:           func() { a.goBack("/library") },
		OnSelect:         a.setUniverseSelected,
		OnNewEntry:       a.newUniverseEntry,
		OnNewShared:      func() { a.openSharedSourceModal(nil) },
		OnImportShared:   func() { a.importSharedSource(a.session) },
		OnToggle:         a.toggleUniverseEntry,
		OnSave:           a.saveUniverseEntry,
		OnDelete:         a.deleteUniverseEntry,
		OnConfirmDelete:  a.confirmDelete,
		OnChanged:        a.invalidateUniverse,
		OnToggleShared: func(id string, on bool) {
			a.linkSharedSource(a.session, id, on)
		},
		OnOpenShared: func(id string) {
			if doc := a.sharedSourceByID(id); doc != nil {
				a.openSharedSourceModal(doc)
			}
		},
	})
}

func (a *App) universeSharedSources() []universeview.SharedSource {
	sources := make([]universeview.SharedSource, 0, len(a.sharedSources))
	for i := range a.sharedSources {
		doc := &a.sharedSources[i]
		detail := a.sharedSourcePreviewText(doc)
		linked, showSwitch := false, a.session != nil
		if a.session != nil {
			linked = slices.Contains(a.session.Payload.SharedSourceIDs, doc.ID)
			if !linked {
				detail = "本书未引用 · " + formatCount(a.sharedSourceRuneCount(doc)) + " 字"
			}
		}
		sources = append(sources, universeview.SharedSource{
			ID:         doc.ID,
			Name:       doc.Name,
			Detail:     detail,
			Linked:     linked,
			Selected:   a.sharedSourceOpen.Peek() && a.sharedSourceDraft.ID == doc.ID,
			ShowSwitch: showSwitch,
		})
	}
	return sources
}

func (a *App) newUniverseEntry() {
	if current := a.selectedUniverseEntry(); current != nil && strings.TrimSpace(current.Title) == "" {
		return
	}
	entry := models.UniverseEntry{
		ID: models.NewID(), Kind: models.UniverseWorldbook,
		Enabled: true, UpdatedAt: models.Now(),
	}
	a.settings.UniverseEntries = append(a.settings.UniverseEntries, entry)
	a.universeCacheValid = false
	a.setUniverseSelected(entry.ID)
	a.invalidateUniverse()
}

func (a *App) deleteUniverseEntry(id string) {
	a.settings.UniverseEntries, _ = removeByID(a.settings.UniverseEntries, id, func(entry models.UniverseEntry) string {
		return entry.ID
	})
	a.universeCacheValid = false
	a.settings.EnabledUniverseEntryIDs = removeString(a.settings.EnabledUniverseEntryIDs, id)
	if s := a.session; s != nil {
		s.Payload.EnabledUniverseEntryIDs = removeString(s.Payload.EnabledUniverseEntryIDs, id)
		s.scheduleSave(a)
	}
	if a.universeSelectedSignal().Peek() == id {
		selected := ""
		if entries := a.sortedUniverseEntries(); len(entries) > 0 {
			selected = entries[0].ID
		}
		a.setUniverseSelected(selected)
	}
	if a.saveUniverseSettings() {
		a.Toast("已删除")
	}
	a.invalidateUniverse()
}

func (a *App) saveUniverseEntry(entry *models.UniverseEntry) {
	title := strings.TrimSpace(entry.Title)
	if title == "" {
		return
	}
	entry.Title = title
	entry.UpdatedAt = models.Now()
	if a.saveUniverseSettings() {
		a.Toast("已保存")
	}
	a.invalidateUniverse()
}

func (a *App) universeEnabled(entry models.UniverseEntry) (bool, string) {
	if s := a.session; s != nil {
		return slices.Contains(s.Payload.EnabledUniverseEntryIDs, entry.ID), "本书启用「" + entry.Title + "」"
	}
	return slices.Contains(a.settings.EnabledUniverseEntryIDs, entry.ID), "全局启用「" + entry.Title + "」"
}

func (a *App) toggleUniverseEntry(entry models.UniverseEntry, on bool) {
	if s := a.session; s != nil {
		var ids []string
		if on {
			ids = appendUnique(s.Payload.EnabledUniverseEntryIDs, entry.ID)
		} else {
			ids = removeString(s.Payload.EnabledUniverseEntryIDs, entry.ID)
		}
		s.Payload.EnabledUniverseEntryIDs = ids
		s.scheduleSave(a)
		a.invalidateUniverse()
		return
	}
	if on {
		a.settings.EnabledUniverseEntryIDs = appendUnique(a.settings.EnabledUniverseEntryIDs, entry.ID)
	} else {
		a.settings.EnabledUniverseEntryIDs = removeString(a.settings.EnabledUniverseEntryIDs, entry.ID)
	}
	a.saveUniverseSettings()
	a.invalidateUniverse()
}

func (a *App) saveUniverseSettings() bool {
	a.settings.UniverseEntries = pruneBlankUniverseEntries(a.settings.UniverseEntries)
	for i := range a.settings.Skills {
		a.settings.Skills[i].Name = strings.TrimSpace(a.settings.Skills[i].Name)
	}
	a.settings.Normalize()
	if err := a.saveSettingsNow(); err != nil {
		a.Error("保存失败：" + err.Error())
		return false
	}
	return true
}

func pruneBlankUniverseEntries(entries []models.UniverseEntry) []models.UniverseEntry {
	for i := range entries {
		entries[i].Title = strings.TrimSpace(entries[i].Title)
	}
	return slices.DeleteFunc(entries, func(entry models.UniverseEntry) bool { return entry.Title == "" })
}
