package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

var universeKinds = []models.UniverseEntryKind{
	models.UniversePreset,
	models.UniverseWorldbook,
	models.UniverseSkill,
}

func universeKindLabel(kind models.UniverseEntryKind) string {
	switch kind {
	case models.UniversePreset:
		return "全局预设"
	case models.UniverseSkill:
		return "Skill"
	default:
		return "共享世界书"
	}
}

func universeKindFromLabel(label string) models.UniverseEntryKind {
	switch label {
	case "全局预设":
		return models.UniversePreset
	case "Skill":
		return models.UniverseSkill
	default:
		return models.UniverseWorldbook
	}
}

func (a *App) sortedUniverseEntries() []models.UniverseEntry {
	entries := append([]models.UniverseEntry(nil), a.settings.UniverseEntries...)
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].UpdatedAt.After(entries[j].UpdatedAt.Time)
	})
	return entries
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
	if a.universeSelected == "" {
		return nil
	}
	return a.universeEntry(a.universeSelected)
}

func (a *App) universePage(c *ui.Context) {
	theme := c.Theme()
	entries := a.sortedUniverseEntries()
	if a.selectedUniverseEntry() == nil {
		if len(entries) > 0 {
			a.universeSelected = entries[0].ID
		} else {
			a.universeSelected = ""
		}
	}
	narrow := isNarrow(c) || a.pageWidth(c) < 900
	// The masthead and the two panes share one band, so the page has a left edge
	// rather than controls at the window's corners.
	band := min(a.pageWidth(c)-Space8*2, 1040)
	ui.Column(c).Fill().Background(theme.Background).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			ui.Column(c).Width(band).AlignSelf(ui.Center).Padding(Space5, 0).Gap(Space1).Children(func() {
				pageHeader(c, "", "宇宙", "", nil)
			})
		})
		// Nothing to edit yet: one card holding the empty state, not an empty
		// index beside an empty editor.
		if len(entries) == 0 {
			ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).FillWidth().Children(func() {
				ui.Column(c).Width(band).AlignSelf(ui.Center).Padding(Space5, 0, Space6, 0).Children(func() {
					modulePane(c, moduleHead{Title: "宇宙资料", Hint: "全局写作用，每本书可以单独启用。"},
						func() { a.universeList(c, entries) }).FillWidth()
				})
			})
			return
		}
		if narrow {
			ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
				ui.Column(c).Width(band).AlignSelf(ui.Center).Padding(Space4, 0, Space6, 0).Gap(Space3).Children(func() {
					moduleCard(c, a.universeIndexHead(c), func() { a.universeList(c, entries) })
					moduleCard(c, a.universeEditorHead(c), func() { a.universeEditor(c) })
				})
			})
			return
		}
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).FillWidth().Children(func() {
			ui.Row(c).FillWidth().Width(band).AlignSelf(ui.Center).Padding(Space5, 0, Space6, 0).
				Gap(Space4).AlignItems(ui.Stretch).Children(func() {
				modulePane(c, a.universeIndexHead(c), func() { a.universeList(c, entries) }).Width(286).FillHeight()
				modulePane(c, a.universeEditorHead(c), func() { a.universeEditor(c) }).Grow(1).FillHeight()
			})
		})
	})
}

// universeIndexHead names the index once, and carries the create action the masthead used
// to hold.
func (a *App) universeIndexHead(c *ui.Context) moduleHead {
	hint := "全局写作用，每本书可以单独启用。"
	if a.session != nil {
		hint = "在本书里按需启用，改动对这本书生效。"
	}
	state := ""
	if n := len(a.settings.UniverseEntries); n > 0 {
		state = fmt.Sprintf("%d 条", n)
	}
	return moduleHead{Title: "宇宙资料", Hint: hint, State: state, Actions: func() {
		if quietButton(c, "新建宇宙资料").Clicked() {
			a.newUniverseEntry()
		}
	}}
}

// universeEditorHead titles the editor with the entry it shows, so the pane says what it is
// editing without a second heading in the body.
func (a *App) universeEditorHead(_ *ui.Context) moduleHead {
	entry := a.selectedUniverseEntry()
	if entry == nil {
		return moduleHead{Title: "内容"}
	}
	title := entry.Title
	if strings.TrimSpace(title) == "" {
		title = "未命名资料"
	}
	return moduleHead{Title: title}
}

func (a *App) universeList(c *ui.Context, entries []models.UniverseEntry) {
	p := deskPalette(c.Theme())
	if len(entries) == 0 {
		ui.Column(c).Grow(1).Center().Padding(Space6, 0).Gap(Space2).Children(func() {
			ui.Text(c, "还没有宇宙资料").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
			ui.Text(c, "全局预设、共享世界书和 Skill 都放在这里，跨书共用。").
				FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(2).JustifyText()
			if primaryButton(c, "新建宇宙资料").Clicked() {
				a.newUniverseEntry()
			}
		})
		return
	}
	for _, kind := range universeKinds {
		group := make([]models.UniverseEntry, 0)
		for _, entry := range entries {
			if entry.Kind == kind {
				group = append(group, entry)
			}
		}
		if len(group) == 0 {
			continue
		}
		sectionLabel(c, universeKindLabel(kind))
		ui.Column(c).Gap(1).Children(func() {
			for _, entry := range group {
				a.universeRow(c, entry)
			}
		})
	}
}

func (a *App) universeRow(c *ui.Context, entry models.UniverseEntry) {
	title := entry.Title
	if strings.TrimSpace(title) == "" {
		title = "新建宇宙资料"
	}
	detail, warning := "", false
	if !entry.Enabled {
		detail, warning = "已停用", true
	} else {
		detail = preview(entry.Body, 70)
	}
	row := libraryRow(c, libraryEntry{
		Label:    title,
		Title:    title,
		Detail:   detail,
		Warning:  warning,
		Selected: entry.ID == a.universeSelected,
		Trailing: func() {
			on, label := a.universeEnabled(entry)
			if compactSwitch(c, &on, label).Clicked() {
				a.toggleUniverseEntry(entry, on)
			}
		},
	})
	if row.Clicked() {
		a.universeSelected = entry.ID
	}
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
	a.universeSelected = entry.ID
}

// universeEditor is one entry's form. It reads as a settings page: a header
// row carrying the entry's state, then label-and-field rows that share one
// left edge, then the page's decision at the foot.
func (a *App) universeEditor(c *ui.Context) {
	theme := c.Theme()
	p := deskPalette(theme)
	entry := a.selectedUniverseEntry()
	if entry == nil {
		ui.Column(c).Grow(1).Center().Padding(Space10).Gap(Space1).Children(func() {
			ui.Text(c, "还没有选中资料").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.InkMuted)
			ui.Text(c, "在左侧新建一条，或选中已有的一条。").FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
		})
		return
	}
	ui.Column(c).FillWidth().Gap(Space3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
			ui.Text(c, universeKindLabel(entry.Kind)).FontSize(TypeCaptionSize).TextColor(p.InkMuted).Grow(1)
			on, label := a.universeEnabled(*entry)
			if compactSwitch(c, &on, label).Clicked() {
				a.toggleUniverseEntry(*entry, on)
			}
		})
		divider(c)
		universeField(c, "类型", func() {
			kind := universeKindLabel(entry.Kind)
			selectField(c, &kind, []string{"全局预设", "共享世界书", "Skill"},
				func(option string) string { return option }, 0, ControlHeight)
			if next := universeKindFromLabel(kind); next != entry.Kind {
				entry.Kind = next
				entry.UpdatedAt = models.Now()
			}
		})
		universeField(c, "标题", func() {
			ui.TextInput(c, &entry.Title).Label("标题").Placeholder("通用叙事视角约定")
		})
		ui.Column(c).Grow(1).Gap(Space2).Children(func() {
			ui.Text(c, "内容").FontSize(TypeSmallSize).TextColor(p.InkMuted)
			ui.TextArea(c, &entry.Body).Label("内容").Placeholder("这部分会作为共享资料注入，写清适用范围。").
				Height(240).Grow(1)
		})
		divider(c)
		footer := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2)
		revealed := footer.Hovered()
		footer.Children(func() {
			if primaryButton(c, "保存").Disabled(strings.TrimSpace(entry.Title) == "").Clicked() {
				a.saveUniverseEntry(entry)
			}
			remove := quietUntilHover(dangerAction(c, "删除"), revealed)
			if remove.Clicked() {
				a.confirmDelete(universeDeletePrompt(entry.Title), func() {
					a.deleteUniverseEntry(entry.ID)
				})
			}
		})
	})
}

// universeField is one form row: the label on a fixed column so every field
// starts on the same edge, the control filling the rest of the row.
func universeField(c *ui.Context, label string, control func()) {
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
		ui.Text(c, label).FontSize(TypeSmallSize).TextColor(p.InkMuted).Width(32)
		ui.Column(c).Grow(1).MinWidth(0).Children(control)
	})
}

func (a *App) deleteUniverseEntry(id string) {
	a.settings.UniverseEntries = removeUniverseEntry(a.settings.UniverseEntries, id)
	a.settings.EnabledUniverseEntryIDs = removeString(a.settings.EnabledUniverseEntryIDs, id)
	if s := a.session; s != nil {
		s.Payload.EnabledUniverseEntryIDs = removeString(s.Payload.EnabledUniverseEntryIDs, id)
		s.scheduleSave(a)
	}
	if a.universeSelected == id {
		a.universeSelected = ""
		if entries := a.sortedUniverseEntries(); len(entries) > 0 {
			a.universeSelected = entries[0].ID
		}
	}
	if a.saveUniverseSettings() {
		a.Toast("已删除")
	}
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
}

func (a *App) universeEnabled(entry models.UniverseEntry) (bool, string) {
	if s := a.session; s != nil {
		return containsString(s.Payload.EnabledUniverseEntryIDs, entry.ID), "本书启用「" + entry.Title + "」"
	}
	return containsString(a.settings.EnabledUniverseEntryIDs, entry.ID), "全局启用「" + entry.Title + "」"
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
		return
	}
	if on {
		a.settings.EnabledUniverseEntryIDs = appendUnique(a.settings.EnabledUniverseEntryIDs, entry.ID)
	} else {
		a.settings.EnabledUniverseEntryIDs = removeString(a.settings.EnabledUniverseEntryIDs, entry.ID)
	}
	a.saveUniverseSettings()
}

func (a *App) saveUniverseSettings() bool {
	a.settings.UniverseEntries = pruneBlankUniverseEntries(a.settings.UniverseEntries)
	for i := range a.settings.Skills {
		a.settings.Skills[i].Name = strings.TrimSpace(a.settings.Skills[i].Name)
	}
	a.settings.Normalize()
	if err := a.store.SaveSettings(a.settings); err != nil {
		a.Error("保存失败：" + err.Error())
		return false
	}
	return true
}

func pruneBlankUniverseEntries(entries []models.UniverseEntry) []models.UniverseEntry {
	out := entries[:0]
	for _, entry := range entries {
		entry.Title = strings.TrimSpace(entry.Title)
		if entry.Title != "" {
			out = append(out, entry)
		}
	}
	return out
}

func universeDeletePrompt(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return "删除此资料？"
	}
	return "删除「" + title + "」？"
}

func removeUniverseEntry(entries []models.UniverseEntry, id string) []models.UniverseEntry {
	out := entries[:0]
	for _, entry := range entries {
		if entry.ID != id {
			out = append(out, entry)
		}
	}
	return out
}

func appendUnique(values []string, value string) []string {
	if containsString(values, value) {
		return values
	}
	return append(values, value)
}

func removeString(values []string, target string) []string {
	out := values[:0]
	for _, value := range values {
		if value != target {
			out = append(out, value)
		}
	}
	return out
}
