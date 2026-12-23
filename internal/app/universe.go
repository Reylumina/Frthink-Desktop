package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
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
	key := universeCacheKey{
		count:       len(a.settings.UniverseEntries),
		rev:         a.settingsRev,
		fingerprint: universeEntriesFingerprint(a.settings.UniverseEntries),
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

func universeEntriesFingerprint(entries []models.UniverseEntry) uint64 {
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
	if a.universeSelected == "" {
		return nil
	}
	return a.universeEntry(a.universeSelected)
}

func (a *App) universeSelectedSignal() *ui.Signal[string] {
	if a.universeSelectedSig == nil {
		a.universeSelectedSig = ui.NewSignal(a.universeSelected)
	}
	return a.universeSelectedSig
}

func (a *App) setUniverseSelected(id string) {
	a.universeSelected = id
	if a.universeSelectedSig == nil {
		a.universeSelectedSig = ui.NewSignal(id)
	} else if a.universeSelectedSig.Peek() != id {
		a.universeSelectedSig.Set(id)
	}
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
	selSig := a.universeSelectedSignal()
	narrow := isNarrow() || a.pageWidth() < 900
	band := a.contentWidth()
	ui.Column().Style(fillAreaStyle).Children(func() {
		a.universeHeader(narrow)
		ui.Dynamic(func() {
			a.universeRevSignal().Get()
			entries := a.sortedUniverseEntries()
			// Nothing to edit yet: one card holding the empty state, not an empty
			// index beside an empty editor.
			if len(entries) == 0 {
				ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
					ui.Column().Style(
						style.Width(band),
						style.AlignSelf(style.Center),
						style.Padding(Space5, 0, Space6, 0),
					).Children(func() {
						modulePane(moduleHead{Title: "宇宙资料", Hint: "全局写作用，每本书可以单独启用。"},
							func() { a.universeList(entries, selSig) }).Style(style.Width(style.Fill))
					})
				})
				return
			}
			if narrow {
				ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
					ui.Column().Style(
						style.Width(band),
						style.AlignSelf(style.Center),
						style.Padding(Space4, 0, Space6, 0),
						style.Gap(Space3),
					).Children(func() {
						moduleCard(a.universeIndexHead(), func() { a.universeList(entries, selSig) })
						moduleCard(a.universeEditorHead(selSig), func() {
							ui.Dynamic(func() { a.universeEditor(selSig.Get()) })
						})
					})
				})
				return
			}
			ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				ui.Row().Style(
					style.Width(band),
					style.AlignSelf(style.Center),
					style.Padding(Space5, 0, Space6, 0),
					style.Gap(Space4),
					style.Align(style.Stretch),
				).Children(func() {
					modulePane(a.universeIndexHead(), func() { a.universeList(entries, selSig) }).Style(style.Width(286), style.Height(style.Fill))
					modulePane(a.universeEditorHead(selSig), func() {
						ui.Dynamic(func() { a.universeEditor(selSig.Get()) })
					}).Style(style.Grow(1), style.Height(style.Fill))
				})
			})
		})
	})
}

func (a *App) universeHeader(narrow bool) {
	meta := ""
	if !narrow {
		meta = "全局预设、共享世界书与 Skill，跨书共用"
	}
	a.pageWorkbenchHeader("宇宙", meta, func() {
		quietButton("返回").OnClick(func() {
			a.goBack("/library")
		})
	})
}

// universeIndexHead names the index once, and carries the create action the masthead used
// to hold.
func (a *App) universeIndexHead() moduleHead {
	hint := "全局写作用，每本书可以单独启用。"
	if a.session != nil {
		hint = "在本书里按需启用，改动对这本书生效。"
	}
	state := ""
	if n := len(a.settings.UniverseEntries); n > 0 {
		state = fmt.Sprintf("%d 条", n)
	}
	return moduleHead{Title: "宇宙资料", Hint: hint, State: state, Actions: func() {
		// One compact trigger keeps the index header inside a 286 DIP pane.
		anchor := quietButton("新建资料")
		anchor.OnClick(func() {
			writeSignal(a, a.universeCreateOpen, !a.universeCreateOpen.Peek())
		})
		kit.PopoverBase(anchor, a.universeCreateOpen, func(panel ui.Element) {
			panel = stylePopover(panel, 148, Space2)
			panel.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
					item := func(label string, fn func()) {
						textAction(label).Style(
							style.Width(style.Fill),
							style.Height(ControlHeight),
							style.FontSize(TypeSmallSize),
						).OnClick(func() {
							writeSignal(a, a.universeCreateOpen, false)
							fn()
						})
					}
					item("新建宇宙资料", func() {
						a.newUniverseEntry()
					})
					item("新建共享资料", func() {
						a.openSharedSourceModal(nil)
					})
					item("导入共享资料", func() {
						a.importSharedSource(a.session)
					})
				})
			})
		})
	}}
}

// universeEditorHead titles the editor with the entry it shows, so the pane says what it is
// editing without a second heading in the body.
func (a *App) universeEditorHead(selSig *ui.Signal[string]) moduleHead {
	return moduleHead{TitleValue: func() string {
		return a.universeEditorTitle(selSig.Get())
	}}
}

func (a *App) universeEditorTitle(selected string) string {
	entry := a.universeEntry(selected)
	if entry == nil {
		return "内容"
	}
	title := entry.Title
	if strings.TrimSpace(title) == "" {
		title = "未命名资料"
	}
	return title
}

func (a *App) universeList(entries []models.UniverseEntry, selSig *ui.Signal[string]) {
	c := ui.Current()
	sel := ui.NewSelector(selSig)
	if len(entries) == 0 {
		emptyState(iconPlanet, "还没有宇宙资料",
			"全局预设、共享世界书和 Skill 都放在这里，跨书共用。",
			"新建宇宙资料", func() {
				a.newUniverseEntry()
			})
		a.sharedSourceListRegion()
		return
	}
	for _, kind := range universeKinds {
		count := 0
		for _, entry := range entries {
			if entry.Kind == kind {
				count++
			}
		}
		if count == 0 {
			continue
		}
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(Space2, 0, Space1, 0),
			style.Gap(Space1),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
				ui.Text(universeKindLabel(kind)).Style(
					style.FontSize(TypeCaptionSize),
					style.FontWeight(600),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
				ui.Spacer().Style(style.Grow(1))
				ui.Textf("%d", count).Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
					style.FontFeatures("tnum"),
				)
			})
			divider()
		})
		ui.Column().Style(style.Gap(1)).Children(func() {
			for i := range entries {
				if entries[i].Kind == kind {
					a.universeRow(entries[i], sel)
				}
			}
		})
	}
	a.sharedSourceListRegion()
}

// sharedSourceListRegion refreshes the shared reference index on its own
// revision so library edits do not remake the routed page.
func (a *App) sharedSourceListRegion() {
	ui.Dynamic(func() {
		a.sharedSourcesRevSignal().Get()
		a.sharedSourceList()
	})
}

// sharedSourceList collects the app-wide reference library beside the typed
// universe entries. A document can be edited here and cited by any book.
func (a *App) sharedSourceList() {
	c := ui.Current()
	if len(a.sharedSources) == 0 {
		return
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(Space3, 0, 0, 0),
		style.Gap(Space1),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
			ui.Text("共享资料").Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Spacer().Style(style.Grow(1))
			ui.Textf("%d", len(a.sharedSources)).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
		})
		divider()
	})
	ui.Column().Style(style.Gap(1)).Children(func() {
		for i := range a.sharedSources {
			a.sharedSourceRow(&a.sharedSources[i])
		}
	})
}

func (a *App) sharedSourceRow(doc *models.LocalSourceDocument) {
	detail, warning := "", false
	if a.session != nil && !slices.Contains(a.session.Payload.SharedSourceIDs, doc.ID) {
		detail, warning = "本书未引用 · "+formatCount(a.sharedSourceRuneCount(doc))+" 字", false
	} else {
		detail = a.sharedSourcePreviewText(doc)
	}
	row := libraryRow(libraryEntry{
		Label:    doc.Name,
		Title:    doc.Name,
		Detail:   detail,
		Warning:  warning,
		Selected: a.sharedSourceOpen.Peek() && a.sharedSourceDraft.ID == doc.ID,
		Trailing: func() {
			if a.session == nil {
				return
			}
			on := new(slices.Contains(a.session.Payload.SharedSourceIDs, doc.ID))
			compactSwitch(on, "本书引用「"+doc.Name+"」", func() {
				a.linkSharedSource(a.session, doc.ID, *on)
			})
		},
	})
	row.OnClick(func() {
		a.openSharedSourceModal(doc)
	})
}

func (a *App) universeRow(entry models.UniverseEntry, sel *ui.Selector[string]) {
	title := entry.Title
	if strings.TrimSpace(title) == "" {
		title = "新建宇宙资料"
	}
	on, label := a.universeEnabled(entry)
	detail, warning := "", false
	if !on {
		detail, warning = "已停用", true
	} else {
		detail = preview(entry.Body, 70)
	}
	row := libraryRow(libraryEntry{
		Label:   title,
		Title:   title,
		Detail:  detail,
		Warning: warning,
		SelectedFunc: func() bool {
			return sel.Is(entry.ID)
		},
		Trailing: func() {
			compactSwitch(&on, label, func() {
				a.toggleUniverseEntry(entry, on)
			})
		},
	})
	row.OnClick(func() {
		a.setUniverseSelected(entry.ID)
	})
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

// universeEditor is one entry's form. It reads as a settings page: a header
// row carrying the entry's state, then label-and-field rows that share one
// left edge, then the page's decision at the foot.
func (a *App) universeEditor(selected string) {
	c := ui.Current()
	entry := a.universeEntry(selected)
	if entry == nil {
		ui.Column().Style(style.Grow(1), style.Justify(style.Center)).Children(func() {
			emptyState(iconUniverse, "还没有选中资料", "在左侧新建一条，或选中已有的一条。", "", nil)
		})
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space4)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space3)).Children(func() {
			ui.Text(universeKindLabel(entry.Kind)).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.Grow(1),
			)
			on, label := a.universeEnabled(*entry)
			compactSwitch(&on, label, func() {
				a.toggleUniverseEntry(*entry, on)
			})
		})
		universeField("类型", func() {
			kind := new(universeKindLabel(entry.Kind))
			selectField(kind, []string{"全局预设", "共享世界书", "Skill"},
				func(option string) string { return option }, 0, ControlHeight, func() {
					if next := universeKindFromLabel(*kind); next != entry.Kind {
						entry.Kind = next
						entry.UpdatedAt = models.Now()
						a.invalidateUniverse()
					}
				})
		})
		universeField("标题", func() {
			kit.TextInput(&entry.Title).Style(style.Width(style.Fill)).Label("标题").Placeholder("通用叙事视角约定")
		})
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Gap(Space1)).Children(func() {
			settingLabel("内容")
			kit.TextArea(&entry.Body).Label("内容").Placeholder("这部分会作为共享资料注入，写清适用范围。").Style(
				style.Height(240),
				style.Width(style.Fill),
				style.Grow(1),
			)
		})
		divider()
		footer := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2))
		footer.Children(func() {
			primaryButton("保存").Disabled(strings.TrimSpace(entry.Title) == "").OnClick(func() {
				a.saveUniverseEntry(entry)
			})
			remove := quietUntilHover(dangerAction("删除"))
			remove.OnClick(func() {
				a.confirmDelete(universeDeletePrompt(entry.Title), func() {
					a.deleteUniverseEntry(entry.ID)
				})
			})
		})
	})
}

// universeField stacks a label above its control so the label reads closer to
// its input than to the next field group.
func universeField(label string, control func()) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
		settingLabel(label)
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0)).Children(control)
	})
}

func (a *App) deleteUniverseEntry(id string) {
	a.settings.UniverseEntries = removeUniverseEntry(a.settings.UniverseEntries, id)
	a.universeCacheValid = false
	a.settings.EnabledUniverseEntryIDs = removeString(a.settings.EnabledUniverseEntryIDs, id)
	if s := a.session; s != nil {
		s.Payload.EnabledUniverseEntryIDs = removeString(s.Payload.EnabledUniverseEntryIDs, id)
		s.scheduleSave(a)
	}
	if a.universeSelected == id {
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

func universeDeletePrompt(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return "删除此资料？"
	}
	return "删除「" + title + "」？"
}

func removeUniverseEntry(entries []models.UniverseEntry, id string) []models.UniverseEntry {
	return slices.DeleteFunc(entries, func(entry models.UniverseEntry) bool { return entry.ID == id })
}

func removeString(values []string, target string) []string {
	return slices.DeleteFunc(slices.Clone(values), func(v string) bool { return v == target })
}
