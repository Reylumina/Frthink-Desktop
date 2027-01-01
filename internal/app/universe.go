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
	host         universeHost
	sources      *sharedSourcesController
	confirm      *confirmController
	entriesMemo  *ui.Memo[[]models.UniverseEntry]
	defaultMemo  *ui.Memo[string]
	selectedMemo *ui.Memo[string]
	rev          ui.Signal[uint64]
	createOpen   *ui.Signal[bool]
}

type universeHost interface {
	controllerRuntimeHost
	sessionPersistenceHost
	pageWidth() float32
	contentWidth() float32
	uiFontSignal() *ui.Signal[string]
	settingsDocument() *models.AppSettings
	saveNow() error
}

func newUniverseController(host universeHost, sources *sharedSourcesController, confirm *confirmController) *universeController {
	c := &universeController{
		host:       host,
		sources:    sources,
		confirm:    confirm,
		createOpen: ui.NewSignal(false),
	}
	c.entriesMemo = ui.NewMemoFunc(func() []models.UniverseEntry {
		_ = c.rev.Get()
		entries := slices.Clone(c.host.settingsDocument().UniverseEntries)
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
	s := c.host.Session()
	shared := c.sources
	sources := make([]universeview.SharedSource, 0, len(shared.docs))
	for i := range shared.docs {
		doc := &shared.docs[i]
		detail := shared.previewText(doc)
		linked, showSwitch := false, s != nil
		if s != nil {
			linked = slices.Contains(s.Payload.SharedSourceIDs, doc.ID)
			if !linked {
				detail = "本书未引用，" + textutil.FormatCount(shared.runeCount(doc)) + " 字"
			}
		}
		sources = append(sources, universeview.SharedSource{
			ID:         doc.ID,
			Name:       doc.Name,
			Detail:     detail,
			Linked:     linked,
			Selected:   shared.isOpen() && shared.draft.ID == doc.ID,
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
	entries := c.host.settingsDocument().UniverseEntries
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
		c.host.postSignal(func() {
			c.selectedMemo.Set(id)
		})
	}
}

func (c *universeController) revSignal() *ui.Signal[uint64] {
	return &c.rev
}

func (c *universeController) Refresh() {
	sig := c.revSignal()
	c.host.postSignal(func() {
		sig.Set(sig.Peek() + 1)
	})
}

func (c *universeController) page() {
	universeview.Render(universeview.Props{
		UIFont:           c.host.uiFontSignal(),
		Narrow:           isNarrow() || c.host.pageWidth() < 900,
		ContentWidth:     c.host.contentWidth(),
		Rev:              c.revSignal(),
		Selected:         c.selectedSignal(),
		CreateOpen:       c.createOpen,
		HasSession:       c.host.Session() != nil,
		SharedSourcesRev: c.sources.revSignal(),
		Source:           c,
		Nav:              c,
		Entries:          c,
		Shared:           c,
	})
}

func (c *universeController) Back() {
	c.host.goBack("/library")
}

func (c *universeController) OpenSkills() {
	c.host.pushPage("/materials/skills")
}

func (c *universeController) OpenCorpus() {
	c.host.pushPage("/materials/corpus")
}

func (c *universeController) OpenShared(id string) {
	if doc := c.sources.byID(id); doc != nil {
		c.sources.openModal(doc)
	}
}

func (c *universeController) NewShared() {
	c.sources.openModal(nil)
}

func (c *universeController) ImportShared() {
	c.sources.importFile(c.host.Session())
}

func (c *universeController) ToggleShared(id string, enabled bool) {
	c.sources.link(c.host.Session(), id, enabled)
}

func (c *universeController) Delete(id, title string) {
	prompt := "删除此资料？"
	if title = strings.TrimSpace(title); title != "" {
		prompt = "删除「" + title + "」？"
	}
	c.confirm.confirmDelete(prompt, func() {
		c.deleteEntry(id)
	})
}

func (c *universeController) NewEntry() {
	if current := c.selectedEntry(); current != nil && strings.TrimSpace(current.Title) == "" {
		return
	}
	s := c.host.settingsDocument()
	entry := models.UniverseEntry{
		ID: models.NewID(), Kind: models.UniverseWorldbook,
		Enabled: true, UpdatedAt: models.Now(),
	}
	s.UniverseEntries = append(s.UniverseEntries, entry)
	c.Select(entry.ID)
	c.Refresh()
}

func (c *universeController) deleteEntry(id string) {
	settings := c.host.settingsDocument()
	settings.UniverseEntries, _ = removeByID(settings.UniverseEntries, id, func(entry models.UniverseEntry) string {
		return entry.ID
	})
	settings.EnabledUniverseEntryIDs = slices.DeleteFunc(slices.Clone(settings.EnabledUniverseEntryIDs), func(v string) bool { return v == id })
	if s := c.host.Session(); s != nil {
		s.Payload.EnabledUniverseEntryIDs = slices.DeleteFunc(slices.Clone(s.Payload.EnabledUniverseEntryIDs), func(v string) bool { return v == id })
		s.scheduleSave(c.host)
	}
	if c.selectedSignal().Peek() == id {
		selected := ""
		if entries := c.Entries(); len(entries) > 0 {
			selected = entries[0].ID
		}
		c.Select(selected)
	}
	if c.saveSettings() {
		c.host.Toast("已删除")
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
		c.host.Toast("已保存")
	}
	c.Refresh()
}

func (c *universeController) Enabled(entry models.UniverseEntry) bool {
	if s := c.host.Session(); s != nil {
		return slices.Contains(s.Payload.EnabledUniverseEntryIDs, entry.ID)
	}
	return slices.Contains(c.host.settingsDocument().EnabledUniverseEntryIDs, entry.ID)
}

func (c *universeController) Toggle(entry models.UniverseEntry, on bool) {
	if s := c.host.Session(); s != nil {
		var ids []string
		if on {
			ids = runtime.AppendUnique(s.Payload.EnabledUniverseEntryIDs, entry.ID)
		} else {
			ids = slices.DeleteFunc(slices.Clone(s.Payload.EnabledUniverseEntryIDs), func(v string) bool { return v == entry.ID })
		}
		s.Payload.EnabledUniverseEntryIDs = ids
		s.scheduleSave(c.host)
		c.Refresh()
		return
	}
	settings := c.host.settingsDocument()
	if on {
		settings.EnabledUniverseEntryIDs = runtime.AppendUnique(settings.EnabledUniverseEntryIDs, entry.ID)
	} else {
		settings.EnabledUniverseEntryIDs = slices.DeleteFunc(slices.Clone(settings.EnabledUniverseEntryIDs), func(v string) bool { return v == entry.ID })
	}
	c.saveSettings()
	c.Refresh()
}

func (c *universeController) saveSettings() bool {
	settings := c.host.settingsDocument()
	settings.UniverseEntries = pruneBlankUniverseEntries(settings.UniverseEntries)
	for i := range settings.Skills {
		settings.Skills[i].Name = strings.TrimSpace(settings.Skills[i].Name)
	}
	settings.Normalize()
	if err := c.host.saveNow(); err != nil {
		c.host.Error("保存失败：" + err.Error())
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
