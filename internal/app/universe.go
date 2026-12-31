package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/universeview"
	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

type universeController struct {
	app          *App
	entriesMemo  *ui.Memo[[]models.UniverseEntry]
	defaultMemo  *ui.Memo[string]
	selectedMemo *ui.Memo[string]
	rev          ui.Signal[uint64]
	createOpen   *ui.Signal[bool]
}

func newUniverseController(a *App) *universeController {
	c := &universeController{
		app:        a,
		createOpen: ui.NewSignal(false),
	}
	c.entriesMemo = ui.NewMemoFunc(func() []models.UniverseEntry {
		_ = c.rev.Get()
		entries := slices.Clone(c.app.settings.UniverseEntries)
		slices.SortStableFunc(entries, func(a, b models.UniverseEntry) int {
			return b.UpdatedAt.Compare(a.UpdatedAt.Time)
		})
		return entries
	}, func(a, b []models.UniverseEntry) bool {
		return universeFingerprint(a) == universeFingerprint(b)
	})
	c.defaultMemo = ui.NewMemo(func() string {
		if entries := c.entriesMemo.Get(); len(entries) > 0 {
			return entries[0].ID
		}
		return ""
	})
	c.selectedMemo = ui.NewMemo(func() string {
		return c.defaultMemo.Get()
	})
	return c
}

func (c *universeController) sharedSources() []universeview.SharedSource {
	a := c.app
	sources := make([]universeview.SharedSource, 0, len(a.sharedSources.docs))
	for i := range a.sharedSources.docs {
		doc := &a.sharedSources.docs[i]
		detail := a.sharedSources.previewText(doc)
		linked, showSwitch := false, a.session != nil
		if a.session != nil {
			linked = slices.Contains(a.session.Payload.SharedSourceIDs, doc.ID)
			if !linked {
				detail = "本书未引用，" + textutil.FormatCount(a.sharedSources.runeCount(doc)) + " 字"
			}
		}
		sources = append(sources, universeview.SharedSource{
			ID:         doc.ID,
			Name:       doc.Name,
			Detail:     detail,
			Linked:     linked,
			Selected:   a.sharedSources.isOpen() && a.sharedSources.draft.ID == doc.ID,
			ShowSwitch: showSwitch,
		})
	}
	return sources
}

func (c *universeController) clearCache() {
	c.invalidate()
}

func (c *universeController) sortedEntries() []models.UniverseEntry {
	return c.entriesMemo.Peek()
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

func (c *universeController) entry(id string) *models.UniverseEntry {
	entries := c.app.settings.UniverseEntries
	for i := range entries {
		if entries[i].ID == id {
			return &entries[i]
		}
	}
	return nil
}

func (c *universeController) selectedEntry() *models.UniverseEntry {
	selected := c.selectedSignal().Peek()
	if selected == "" {
		return nil
	}
	return c.entry(selected)
}

func (c *universeController) selectedSignal() *ui.Memo[string] { return c.selectedMemo }

func (c *universeController) setSelected(id string) {
	if c.selectedMemo.Peek() != id {
		postSignal(c.app, func() {
			c.selectedMemo.Set(id)
		})
	}
}

func (c *universeController) revSignal() *ui.Signal[uint64] { return &c.rev }

func (c *universeController) invalidate() {
	sig := c.revSignal()
	postSignal(c.app, func() {
		sig.Set(sig.Peek() + 1)
	})
}

func (c *universeController) page() {
	universeview.Render(universeview.Props{
		UIFont:       c.app.uiFontFamily(),
		Narrow:       isNarrow() || c.app.pageWidth() < 900,
		ContentWidth: c.app.contentWidth(),
		Rev:          c.revSignal(),
		Selected:     c.selectedSignal(),
		CreateOpen:   c.createOpen,
		Entries:      c.sortedEntries,
		Entry:        c.entry,
		Enabled: func(entry models.UniverseEntry) bool {
			on, _ := c.enabled(entry)
			return on
		},
		HasSession:       c.app.session != nil,
		SharedSourcesRev: c.app.sharedSources.revSignal(),
		SharedSources:    c.sharedSources,
		OnBack:           func() { c.app.goBack("/library") },
		OnOpenSkills:     func() { c.app.pushPage("/materials/skills") },
		OnOpenCorpus:     func() { c.app.pushPage("/materials/corpus") },
		OnSelect:         c.setSelected,
		OnNewEntry:       c.newEntry,
		OnNewShared:      func() { c.app.sharedSources.openModal(nil) },
		OnImportShared:   func() { c.app.sharedSources.importFile(c.app.session) },
		OnToggle:         c.toggleEntry,
		OnSave:           c.saveEntry,
		OnDelete:         c.deleteEntry,
		OnConfirmDelete:  c.app.confirm.confirmDelete,
		OnChanged:        c.invalidate,
		OnToggleShared:   func(id string, on bool) { c.app.sharedSources.link(c.app.session, id, on) },
		OnOpenShared: func(id string) {
			if doc := c.app.sharedSources.byID(id); doc != nil {
				c.app.sharedSources.openModal(doc)
			}
		},
	})
}

func (c *universeController) newEntry() {
	if current := c.selectedEntry(); current != nil && strings.TrimSpace(current.Title) == "" {
		return
	}
	s := &c.app.settings
	entry := models.UniverseEntry{
		ID: models.NewID(), Kind: models.UniverseWorldbook,
		Enabled: true, UpdatedAt: models.Now(),
	}
	s.UniverseEntries = append(s.UniverseEntries, entry)
	c.setSelected(entry.ID)
	c.invalidate()
}

func (c *universeController) deleteEntry(id string) {
	settings := &c.app.settings
	settings.UniverseEntries, _ = removeByID(settings.UniverseEntries, id, func(entry models.UniverseEntry) string {
		return entry.ID
	})
	settings.EnabledUniverseEntryIDs = removeString(settings.EnabledUniverseEntryIDs, id)
	if s := c.app.session; s != nil {
		s.Payload.EnabledUniverseEntryIDs = removeString(s.Payload.EnabledUniverseEntryIDs, id)
		s.scheduleSave(c.app)
	}
	if c.selectedSignal().Peek() == id {
		selected := ""
		if entries := c.sortedEntries(); len(entries) > 0 {
			selected = entries[0].ID
		}
		c.setSelected(selected)
	}
	if c.saveSettings() {
		c.app.Toast("已删除")
	}
	c.invalidate()
}

func (c *universeController) saveEntry(entry *models.UniverseEntry) {
	title := strings.TrimSpace(entry.Title)
	if title == "" {
		return
	}
	entry.Title = title
	entry.UpdatedAt = models.Now()
	if c.saveSettings() {
		c.app.Toast("已保存")
	}
	c.invalidate()
}

func (c *universeController) enabled(entry models.UniverseEntry) (bool, string) {
	if s := c.app.session; s != nil {
		return slices.Contains(s.Payload.EnabledUniverseEntryIDs, entry.ID), "本书启用「" + entry.Title + "」"
	}
	return slices.Contains(c.app.settings.EnabledUniverseEntryIDs, entry.ID), "全局启用「" + entry.Title + "」"
}

func (c *universeController) toggleEntry(entry models.UniverseEntry, on bool) {
	if s := c.app.session; s != nil {
		var ids []string
		if on {
			ids = appendUnique(s.Payload.EnabledUniverseEntryIDs, entry.ID)
		} else {
			ids = removeString(s.Payload.EnabledUniverseEntryIDs, entry.ID)
		}
		s.Payload.EnabledUniverseEntryIDs = ids
		s.scheduleSave(c.app)
		c.invalidate()
		return
	}
	settings := &c.app.settings
	if on {
		settings.EnabledUniverseEntryIDs = appendUnique(settings.EnabledUniverseEntryIDs, entry.ID)
	} else {
		settings.EnabledUniverseEntryIDs = removeString(settings.EnabledUniverseEntryIDs, entry.ID)
	}
	c.saveSettings()
	c.invalidate()
}

func (c *universeController) saveSettings() bool {
	settings := &c.app.settings
	settings.UniverseEntries = pruneBlankUniverseEntries(settings.UniverseEntries)
	for i := range settings.Skills {
		settings.Skills[i].Name = strings.TrimSpace(settings.Skills[i].Name)
	}
	settings.Normalize()
	if err := c.app.saveNow(); err != nil {
		c.app.Error("保存失败：" + err.Error())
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
