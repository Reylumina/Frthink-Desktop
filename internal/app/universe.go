package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/universeview"
	"frthink/internal/core/models"
	"frthink/internal/engine/runtime"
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

func (c *universeController) SharedSources() []universeview.SharedSource {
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

func (c *universeController) Entries() []models.UniverseEntry {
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

func (c *universeController) Entry(id string) *models.UniverseEntry {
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
	return c.Entry(selected)
}

func (c *universeController) selectedSignal() *ui.Memo[string] {
	return c.selectedMemo
}

func (c *universeController) Select(id string) {
	if c.selectedMemo.Peek() != id {
		postSignal(c.app, func() {
			c.selectedMemo.Set(id)
		})
	}
}

func (c *universeController) revSignal() *ui.Signal[uint64] {
	return &c.rev
}

func (c *universeController) Refresh() {
	sig := c.revSignal()
	postSignal(c.app, func() {
		sig.Set(sig.Peek() + 1)
	})
}

func (c *universeController) page() {
	universeview.Render(universeview.Props{
		UIFont:           c.app.uiFontFamily(),
		Narrow:           isNarrow() || c.app.pageWidth() < 900,
		ContentWidth:     c.app.contentWidth(),
		Rev:              c.revSignal(),
		Selected:         c.selectedSignal(),
		CreateOpen:       c.createOpen,
		HasSession:       c.app.session != nil,
		SharedSourcesRev: c.app.sharedSources.revSignal(),
		Source:           c,
		Nav:              c,
		Entries:          c,
		Shared:           c,
	})
}

func (c *universeController) Back() {
	c.app.goBack("/library")
}

func (c *universeController) OpenSkills() {
	c.app.pushPage("/materials/skills")
}

func (c *universeController) OpenCorpus() {
	c.app.pushPage("/materials/corpus")
}

func (c *universeController) OpenShared(id string) {
	if doc := c.app.sharedSources.byID(id); doc != nil {
		c.app.sharedSources.openModal(doc)
	}
}

func (c *universeController) NewShared() {
	c.app.sharedSources.openModal(nil)
}

func (c *universeController) ImportShared() {
	c.app.sharedSources.importFile(c.app.session)
}

func (c *universeController) ToggleShared(id string, enabled bool) {
	c.app.sharedSources.link(c.app.session, id, enabled)
}

func (c *universeController) Delete(id, title string) {
	prompt := "删除此资料？"
	if title = strings.TrimSpace(title); title != "" {
		prompt = "删除「" + title + "」？"
	}
	c.app.confirm.confirmDelete(prompt, func() {
		c.deleteEntry(id)
	})
}

func (c *universeController) NewEntry() {
	if current := c.selectedEntry(); current != nil && strings.TrimSpace(current.Title) == "" {
		return
	}
	s := &c.app.settings
	entry := models.UniverseEntry{
		ID: models.NewID(), Kind: models.UniverseWorldbook,
		Enabled: true, UpdatedAt: models.Now(),
	}
	s.UniverseEntries = append(s.UniverseEntries, entry)
	c.Select(entry.ID)
	c.Refresh()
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
		if entries := c.Entries(); len(entries) > 0 {
			selected = entries[0].ID
		}
		c.Select(selected)
	}
	if c.saveSettings() {
		c.app.Toast("已删除")
	}
	c.Refresh()
}

func (c *universeController) Save(entry *models.UniverseEntry) {
	title := strings.TrimSpace(entry.Title)
	if title == "" {
		return
	}
	entry.Title = title
	entry.UpdatedAt = models.Now()
	if c.saveSettings() {
		c.app.Toast("已保存")
	}
	c.Refresh()
}

func (c *universeController) Enabled(entry models.UniverseEntry) bool {
	if s := c.app.session; s != nil {
		return slices.Contains(s.Payload.EnabledUniverseEntryIDs, entry.ID)
	}
	return slices.Contains(c.app.settings.EnabledUniverseEntryIDs, entry.ID)
}

func (c *universeController) Toggle(entry models.UniverseEntry, on bool) {
	if s := c.app.session; s != nil {
		var ids []string
		if on {
			ids = runtime.AppendUnique(s.Payload.EnabledUniverseEntryIDs, entry.ID)
		} else {
			ids = removeString(s.Payload.EnabledUniverseEntryIDs, entry.ID)
		}
		s.Payload.EnabledUniverseEntryIDs = ids
		s.scheduleSave(c.app)
		c.Refresh()
		return
	}
	settings := &c.app.settings
	if on {
		settings.EnabledUniverseEntryIDs = runtime.AppendUnique(settings.EnabledUniverseEntryIDs, entry.ID)
	} else {
		settings.EnabledUniverseEntryIDs = removeString(settings.EnabledUniverseEntryIDs, entry.ID)
	}
	c.saveSettings()
	c.Refresh()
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
