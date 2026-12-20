package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (a *App) corpusSettings(c *ui.Context) {
	libraries := a.settings.CorpusLibraries
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		a.corpusLibrary = 0
	}
	p := deskPalette(c.Theme())
	moduleCard(c, moduleHead{Title: "语料收集库", Hint: "可跨书共用的表达参考，按库启用。"}, func() {
		a.corpusLibraries(c, libraries)
	})
	if len(libraries) > 0 {
		moduleCard(c, moduleHead{Title: "语料", Hint: "原句逐字保留，只作为可选表达参考。"}, func() {
			a.corpusEntries(c, libraries, p)
		})
	}
}

// corpusLibraries draws the library picker and the selected library's rules.
func (a *App) corpusLibraries(c *ui.Context, libraries []models.CorpusLibrary) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Row(c).Gap(Space2).Children(func() {
		kit.CompactTextInput(c, &a.newCorpusName).Placeholder("新语料库名称").Grow(1)
		if quietButton(c, "新建语料库").Clicked() {
			name := strings.TrimSpace(a.newCorpusName)
			if name == "" {
				name = "新语料库"
			}
			// When a book is open, scope the new library to that book; otherwise global.
			var projectID *string
			if s := a.session; s != nil {
				id := s.Project.ID
				projectID = &id
			}
			a.settings.CorpusLibraries = append(a.settings.CorpusLibraries, models.CorpusLibrary{
				ID: models.NewID(), Name: name, Entries: []models.CorpusEntry{},
				Enabled: true, CreatedAt: models.Now(), Rules: "",
				ProcessedKeys: []string{}, DeletedTextKeys: []string{}, ClassifiedKeys: []string{},
				ProjectID: projectID,
			})
			a.corpusLibrary = len(a.settings.CorpusLibraries) - 1
			a.newCorpusName = ""
			a.saveCorpusSettings()
		}
	})
	if len(libraries) == 0 {
		ui.Column(c).FillWidth().Padding(Space5, 0).Gap(Space1).Center().Children(func() {
			ui.Text(c, "还没有语料库").FontSize(TypeUISize).FontWeight(600)
			ui.Text(c, "新建一个，收集可复用的原句。").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		})
		return
	}
	// A short library picker is a column, not a virtualized list: the settings
	// router may build the outgoing and incoming pages in one pass, and one
	// ListState cannot serve both.
	ui.Column(c).FillWidth().Gap(1).Children(func() {
		for i := range libraries {
			library := libraries[i]
			scope := "全局"
			if library.ProjectID != nil {
				scope = "本书"
			}
			row := clickableBase(c).Label(library.Name).FillWidth().Padding(Space2, Space3).
				Radius(RadiusControl).FocusRing(false).Transition(motionSurface).AccessSelected(i == a.corpusLibrary)
			if i == a.corpusLibrary {
				row.Background(p.Selected)
			} else if row.Hovered() {
				row.Background(p.Hover)
			}
			row.Children(func() {
				ui.Column(c).FillWidth().MinWidth(0).Gap(Space1).Children(func() {
					ui.Text(c, library.Name).FontSize(TypeSmallSize).FontWeight(600)
					ui.Text(c, fmt.Sprintf("%s · %d 条", scope, len(library.Entries))).
						TextColor(p.InkMuted).FontSize(TypeCaptionSize)
				})
			})
			if row.Clicked() {
				a.corpusLibrary = i
			}
		}
	})
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		return
	}
	library := &a.settings.CorpusLibraries[a.corpusLibrary]
	divider(c)
	ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
		if kit.TextInput(c, &library.Name).Label("名称").Grow(1).Changed() {
			a.saveCorpusSettings()
		}
		if checkBox(c, &library.Enabled, "启用").Changed() {
			a.saveCorpusSettings()
		}
		if dangerAction(c, "删除语料库").Clicked() {
			id := library.ID
			a.confirmDelete("删除「"+library.Name+"」？", func() {
				var removed bool
				a.settings.CorpusLibraries, removed = removeByID(a.settings.CorpusLibraries, id, func(l models.CorpusLibrary) string { return l.ID })
				if removed {
					a.corpusLibrary = 0
					a.saveCorpusSettings()
				}
			})
		}
	})
	ui.Column(c).Gap(Space1).Children(func() {
		ui.Text(c, "筛选规则").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		if kit.TextArea(c, &library.Rules).Height(90).Placeholder("给句子分类、筛选或改写…").Changed() {
			a.saveCorpusSettings()
		}
	})
	divider(c)
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		ui.Text(c, "AI 语料提取").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		kit.TextArea(c, &a.corpusExtractDraft).Height(72).
			Placeholder("粘贴小说片段或样章，按上方筛选规则由 AI 自动摘录原句…")
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			extractLabel := "AI 提取片段"
			if a.corpusTask.active() {
				extractLabel = "提取中…"
			}
			if secondaryButton(c, extractLabel).Disabled(a.corpusTask.active()).Clicked() {
				a.startCorpusExtract(library.ID, a.corpusExtractDraft)
			}
			if a.corpusTask.active() {
				if quietButton(c, "停止提取").Clicked() {
					a.stopCorpusExtraction()
				}
			}
			if a.session != nil {
				if quietButton(c, "从当前书对话提取").Disabled(a.corpusTask.active()).Clicked() {
					a.startCorpusSessionExtract(library.ID)
				}
			}
		})
	})
}

// corpusEntries draws the search filter, add row and the entries of the selected library. The add row
// and every entry use the same two column widths, so the labels above the first row keep
// pointing at the fields under them.
func (a *App) corpusEntries(c *ui.Context, libraries []models.CorpusLibrary, _ palette) {
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		return
	}
	library := &a.settings.CorpusLibraries[a.corpusLibrary]
	if len(library.Entries) > 0 || strings.TrimSpace(a.corpusSearch) != "" {
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			kit.SearchField(c, &a.corpusSearch, "搜索标题、分类、原句或标签…").Grow(1)
			if strings.TrimSpace(a.corpusSearch) != "" {
				if quietButton(c, "清除筛选").Clicked() {
					a.corpusSearch = ""
				}
			}
		})
	}
	ui.Row(c).Gap(Space2).Children(func() {
		kit.CompactTextInput(c, &a.newCorpusTitle).Placeholder("标题").Width(160)
		kit.CompactTextInput(c, &a.newCorpusCategory).Placeholder("环境描写").Width(120)
		kit.CompactTextInput(c, &a.newCorpusText).Placeholder("原句").Grow(1)
		if quietButton(c, "添加").Clicked() {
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
			a.corpusSelected = library.Entries[len(library.Entries)-1].ID
			a.newCorpusTitle = ""
			a.newCorpusCategory = ""
			a.newCorpusText = ""
			a.corpusList.ScrollTo(len(library.Entries)-1, ui.End)
			a.saveCorpusSettings()
		}
	})
	a.corpusEntryList(c, library)
}

func (a *App) corpusEntryList(c *ui.Context, library *models.CorpusLibrary) {
	filtered := a.corpusFilteredEntries(library)
	if len(filtered) == 0 {
		if len(library.Entries) > 0 {
			ui.Column(c).FillWidth().Padding(Space4, 0).Children(func() {
				ui.Text(c, "没有匹配的语料").FontSize(TypeCaptionSize).
					TextColor(deskPalette(c.Theme()).InkMuted)
			})
		}
		return
	}
	selectedVisible := false
	for _, index := range filtered {
		if index >= 0 && index < len(library.Entries) && library.Entries[index].ID == a.corpusSelected {
			selectedVisible = true
			break
		}
	}
	if !selectedVisible {
		a.corpusSelected = library.Entries[filtered[0]].ID
	}
	height := float32(0)
	for _, index := range filtered {
		if index >= 0 && index < len(library.Entries) && library.Entries[index].ID == a.corpusSelected {
			height += 188
		} else {
			height += 44
		}
	}
	height = min(height, 460)
	a.corpusList.Key = func(i int) any {
		index := filtered[i]
		if index < 0 || index >= len(library.Entries) || len(library.Entries) == 0 {
			return i
		}
		return library.Entries[index].ID
	}
	a.corpusList.Label = func(i int) string {
		index := filtered[i]
		if index < 0 || index >= len(library.Entries) {
			return ""
		}
		entry := &library.Entries[index]
		return strings.TrimSpace(entry.Title + " " + entry.Category)
	}
	deleted := false
	ui.List(c, &a.corpusList, len(filtered), func(i int) {
		if deleted || i < 0 || i >= len(filtered) {
			return
		}
		index := filtered[i]
		if index < 0 || index >= len(library.Entries) {
			return
		}
		entry := &library.Entries[index]
		if entry.ID == a.corpusSelected {
			a.corpusActiveEntryRow(c, library, entry, &deleted)
			return
		}
		a.corpusCompactEntryRow(c, library, entry, &deleted)
	}).Scrollbars(false).Height(height).Padding(0)
}

func (a *App) corpusActiveEntryRow(c *ui.Context, library *models.CorpusLibrary, entry *models.CorpusEntry, deleted *bool) {
	ui.Column(c).FillWidth().Padding(Space2, 0).Gap(Space2).Children(func() {
		row := ui.Row(c).Gap(Space2).AlignItems(ui.Center)
		revealed := row.Hovered()
		row.Children(func() {
			if kit.CompactTextInput(c, &entry.Title).Width(160).Changed() {
				a.saveCorpusSettings()
			}
			if kit.CompactTextInput(c, &entry.Category).Placeholder("分类").Width(120).Changed() {
				a.saveCorpusSettings()
			}
			ui.Spacer(c).Grow(1)
			remove := quietUntilHover(dangerAction(c, "删除"), revealed)
			if remove.Clicked() {
				a.deleteCorpusEntry(library, entry.ID, deleted)
			}
		})
		if *deleted {
			return
		}
		if kit.TextArea(c, &entry.Text).Height(80).Clip().Changed() {
			a.saveCorpusSettings()
		}
		if a.tagDrafts == nil {
			a.tagDrafts = map[string]tagDraft{}
		}
		joined := strings.Join(entry.Tags, "，")
		state, ok := a.tagDrafts[entry.ID]
		if !ok || state.synced != joined {
			state = tagDraft{draft: joined, synced: joined}
		}
		if kit.CompactTextInput(c, &state.draft).Placeholder("标签（逗号分隔，如：夜景，动作）").FillWidth().Changed() {
			entry.Tags = splitKeys(state.draft)
			a.saveCorpusSettings()
			state.synced = strings.Join(entry.Tags, "，")
		}
		a.tagDrafts[entry.ID] = state
	})
}

func (a *App) corpusCompactEntryRow(c *ui.Context, library *models.CorpusLibrary, entry *models.CorpusEntry, deleted *bool) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Padding(Space1, 0).Gap(Space1).Children(func() {
		row := ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center)
		revealed := row.Hovered()
		row.Children(func() {
			summary := clickableBase(c).Label(entry.Title).Grow(1).MinWidth(0).
				Padding(Space1, Space2).Radius(RadiusTight).FocusRing(false)
			if summary.Hovered() {
				summary.Background(p.Hover)
			}
			summary.Children(func() {
				ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
					title := strings.TrimSpace(entry.Title)
					if title == "" {
						title = "未命名语料"
					}
					ui.Text(c, title).FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink).
						Width(160).MaxLines(1)
					if category := strings.TrimSpace(entry.Category); category != "" {
						ui.Text(c, category).FontSize(TypeCaptionSize).TextColor(p.InkMuted).
							Width(120).MaxLines(1)
					}
					ui.Text(c, preview(entry.Text, 56)).FontSize(TypeCaptionSize).
						TextColor(p.InkMuted).MaxLines(1).Grow(1).MinWidth(0)
				})
			})
			if summary.Clicked() {
				a.corpusSelected = entry.ID
				c.Invalidate()
			}
			remove := quietUntilHover(dangerAction(c, "删除"), revealed)
			if remove.Clicked() {
				a.deleteCorpusEntry(library, entry.ID, deleted)
			}
		})
	})
}

func (a *App) deleteCorpusEntry(library *models.CorpusLibrary, entryID string, deleted *bool) {
	for i := range library.Entries {
		if library.Entries[i].ID != entryID {
			continue
		}
		if key := corpusTextKey(library.Entries[i].Text); key != "" {
			library.DeletedTextKeys = appendUnique(library.DeletedTextKeys, key)
		}
		delete(a.tagDrafts, entryID)
		library.Entries = append(library.Entries[:i], library.Entries[i+1:]...)
		if a.corpusSelected == entryID {
			a.corpusSelected = ""
		}
		*deleted = true
		a.saveCorpusSettings()
		return
	}
}

func (a *App) corpusFilteredEntries(library *models.CorpusLibrary) []int {
	query := strings.ToLower(strings.TrimSpace(a.corpusSearch))
	key := corpusFilterKey{
		libraryID: library.ID, query: query, count: len(library.Entries),
		rev: a.corpusRev, fingerprint: corpusEntriesFingerprint(library),
	}
	if a.corpusFilterValid && a.corpusFilterKey == key {
		return a.corpusFiltered
	}
	filtered := make([]int, 0, len(library.Entries))
	for i := range library.Entries {
		if corpusEntryMatchesSearch(library.Entries[i], a.corpusSearch) {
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
	a.corpusRev++
	a.corpusFilterValid = false
	a.scheduleSettingsSave()
}

func (a *App) chatShortcutsCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	moduleCard(c, moduleHead{Title: "聊天快捷指令", Hint: "在创作输入框上方一键填入常用写作指令。"}, func() {
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			kit.CompactTextInput(c, &a.newShortcutName).Placeholder("名称（如：续写冲突）").Width(150)
			kit.CompactTextInput(c, &a.newShortcutText).Placeholder("点击后填入的指令内容").Grow(1)
			if quietButton(c, "添加").Clicked() {
				name := strings.TrimSpace(a.newShortcutName)
				text := strings.TrimSpace(a.newShortcutText)
				if text == "" {
					return
				}
				if name == "" {
					name = preview(text, 10)
				}
				a.settings.ChatShortcuts = append(a.settings.ChatShortcuts, models.ChatShortcut{
					ID: models.NewID(), Name: name, Text: text, Enabled: true,
				})
				a.newShortcutName = ""
				a.newShortcutText = ""
				a.settings.Normalize()
				a.scheduleSettingsSave()
			}
		})
		for i := 0; i < len(a.settings.ChatShortcuts); i++ {
			sc := &a.settings.ChatShortcuts[i]
			removed := false
			ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
				if checkBox(c, &sc.Enabled, sc.Name).Changed() {
					a.scheduleSettingsSave()
				}
				ui.Text(c, preview(sc.Text, 36)).FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1).Grow(1)
				if dangerAction(c, "删除").Clicked() {
					a.settings.ChatShortcuts = append(a.settings.ChatShortcuts[:i], a.settings.ChatShortcuts[i+1:]...)
					a.scheduleSettingsSave()
					removed = true
				}
			})
			if removed {
				break
			}
		}
	})
}
