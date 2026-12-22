package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (a *App) corpusSettings() {
	libraries := a.settings.CorpusLibraries
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		a.corpusLibrary = 0
	}
	moduleCard(moduleHead{Title: "语料收集库", Hint: "可跨书共用的表达参考，按库启用。"}, func() {
		a.corpusLibraries(libraries)
	})
	if len(libraries) > 0 {
		moduleCard(moduleHead{Title: "语料", Hint: "原句逐字保留，只作为可选表达参考。"}, func() {
			a.corpusEntries(libraries)
		})
	}
}

// corpusLibraries draws the library picker and the selected library's rules.
func (a *App) corpusLibraries(libraries []models.CorpusLibrary) {
	c := ui.Current()
	ui.Row().Style(style.Gap(Space2)).Children(func() {
		kit.CompactTextInput(&a.newCorpusName).Placeholder("新语料库名称").Style(style.Grow(1))
		quietButton("新建语料库").OnClick(func() {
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
			a.Invalidate()
		})
	})
	if len(libraries) == 0 {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(Space5, 0),
			style.Gap(Space1),
			style.Align(style.Center),
			style.Justify(style.Center),
		).Children(func() {
			ui.Text("还没有语料库").Style(style.FontSize(TypeUISize), style.FontWeight(600))
			ui.Text("新建一个，收集可复用的原句。").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	// A short library picker is a column, not a virtualized list: the settings
	// router may build the outgoing and incoming pages in one pass, and one
	// ListState cannot serve both.
	ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
		for i := range libraries {
			library := libraries[i]
			scope := "全局"
			if library.ProjectID != nil {
				scope = "本书"
			}
			rowStyle := []style.Attr{
				style.Width(style.Fill),
				style.Padding(Space2, Space3),
				style.Radius(RadiusControl),
				motionSurface,
				deskStyle(c, func(p palette) style.Attr {
					if i == a.corpusLibrary {
						return style.Background(p.Selected)
					}
					return style.Hover(style.Background(p.Hover))
				}),
			}
			row := clickableBase().Label(library.Name).Style(rowStyle...).FocusRing(false).AccessSelected(i == a.corpusLibrary)
			row.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(Space1)).Children(func() {
					ui.Text(library.Name).Style(style.FontSize(TypeSmallSize), style.FontWeight(600))
					ui.Textf("%s · %d 条", scope, len(library.Entries)).Style(
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						style.FontSize(TypeCaptionSize),
					)
				})
			})
			row.OnClick(func() {
				a.corpusLibrary = i
				a.Invalidate()
			})
		}
	})
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		return
	}
	library := &a.settings.CorpusLibraries[a.corpusLibrary]
	divider()
	ui.Row().Style(style.Gap(Space2), style.Align(style.Center)).Children(func() {
		kit.TextInput(&library.Name).Label("名称").Style(style.Grow(1)).OnChange(func() {
			a.saveCorpusSettings()
			a.Invalidate()
		})
		checkBox(&library.Enabled, "启用").OnChange(func() {
			a.saveCorpusSettings()
		})
		dangerAction("删除语料库").OnClick(func() {
			id := library.ID
			a.confirmDelete("删除「"+library.Name+"」？", func() {
				var removed bool
				a.settings.CorpusLibraries, removed = removeByID(a.settings.CorpusLibraries, id, func(l models.CorpusLibrary) string { return l.ID })
				if removed {
					a.corpusLibrary = 0
					a.saveCorpusSettings()
				}
				a.Invalidate()
			})
		})
	})
	ui.Column().Style(style.Gap(Space1)).Children(func() {
		ui.Text("筛选规则").Style(
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			style.FontSize(TypeCaptionSize),
		)
		kit.TextArea(&library.Rules).Placeholder("给句子分类、筛选或改写…").Style(style.Height(90)).OnChange(func() {
			a.saveCorpusSettings()
		})
	})
	divider()
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		ui.Text("AI 语料提取").Style(
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			style.FontSize(TypeCaptionSize),
		)
		kit.TextArea(&a.corpusExtractDraft).Style(style.Height(72)).Placeholder(
			"粘贴小说片段或样章，按上方筛选规则由 AI 自动摘录原句…",
		)
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			extractLabel := "AI 提取片段"
			if a.corpusTask.active() {
				extractLabel = "提取中…"
			}
			secondaryButton(extractLabel).Disabled(a.corpusTask.active()).OnClick(func() {
				a.startCorpusExtract(library.ID, a.corpusExtractDraft)
			})
			if a.corpusTask.active() {
				quietButton("停止提取").OnClick(func() {
					a.stopCorpusExtraction()
				})
			}
			if a.session != nil {
				quietButton("从当前书对话提取").Disabled(a.corpusTask.active()).OnClick(func() {
					a.startCorpusSessionExtract(library.ID)
				})
			}
		})
	})
}

// corpusEntries draws the search filter, add row and the entries of the selected library. The add row
// and every entry use the same two column widths, so the labels above the first row keep
// pointing at the fields under them.
func (a *App) corpusEntries(libraries []models.CorpusLibrary) {
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		return
	}
	library := &a.settings.CorpusLibraries[a.corpusLibrary]
	searchSig := a.corpusSearchSignal()
	if len(library.Entries) > 0 || strings.TrimSpace(a.corpusSearch) != "" {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			kit.SearchField(searchSig, "搜索标题、分类、原句或标签…").Style(style.Grow(1)).OnChange(func() {
				a.corpusSearch = searchSig.Peek()
			})
			ui.Show(func() bool { return strings.TrimSpace(searchSig.Get()) != "" }, func() {
				quietButton("清除筛选").OnClick(func() {
					a.corpusSearch = ""
					searchSig.Set("")
				})
			})
		})
	}
	ui.Row().Style(style.Gap(Space2)).Children(func() {
		kit.CompactTextInput(&a.newCorpusTitle).Placeholder("标题").Style(style.Width(160))
		kit.CompactTextInput(&a.newCorpusCategory).Placeholder("环境描写").Style(style.Width(120))
		kit.CompactTextInput(&a.newCorpusText).Placeholder("原句").Style(style.Grow(1))
		quietButton("添加").OnClick(func() {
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
			if a.corpusList != nil {
				a.corpusList.ScrollTo(len(library.Entries)-1, style.End)
			}
			a.saveCorpusSettings()
			a.Invalidate()
		})
	})
	ui.Dynamic(func() {
		a.corpusSearch = searchSig.Get()
		a.corpusEntryList(library)
	})
}

func (a *App) corpusSearchSignal() *ui.Signal[string] {
	if a.corpusSearchSig == nil || a.corpusSearchSig.Peek() != a.corpusSearch {
		a.corpusSearchSig = ui.NewSignal(a.corpusSearch)
	}
	return a.corpusSearchSig
}

func (a *App) corpusEntryList(library *models.CorpusLibrary) {
	c := ui.Current()
	filtered := a.corpusFilteredEntries(library)
	if len(filtered) == 0 {
		if len(library.Entries) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Padding(Space4, 0)).Children(func() {
				ui.Text("没有匹配的语料").Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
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
	a.corpusList = ui.List(filtered, func(index int) string {
		if index < 0 || index >= len(library.Entries) {
			return strconv.Itoa(index)
		}
		return library.Entries[index].ID
	}, func(index int, _ ui.ListRow) {
		if index < 0 || index >= len(library.Entries) {
			return
		}
		entry := &library.Entries[index]
		if entry.ID == a.corpusSelected {
			a.corpusActiveEntryRow(library, entry)
			return
		}
		a.corpusCompactEntryRow(library, entry)
	}).RowLabel(func(index int) string {
		if index < 0 || index >= len(library.Entries) {
			return ""
		}
		entry := &library.Entries[index]
		return strings.TrimSpace(entry.Title + " " + entry.Category)
	})
	a.corpusList.Style(style.Height(height), style.Padding(0)).Scrollbars(false)
}

func (a *App) corpusActiveEntryRow(library *models.CorpusLibrary, entry *models.CorpusEntry) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(Space2, 0), style.Gap(Space2)).Children(func() {
		row := ui.Row().Style(style.Gap(Space2), style.Align(style.Center))
		row.Children(func() {
			kit.CompactTextInput(&entry.Title).Style(style.Width(160)).OnChange(func() {
				a.saveCorpusSettings()
				a.Invalidate()
			})
			kit.CompactTextInput(&entry.Category).Placeholder("分类").Style(style.Width(120)).OnChange(func() {
				a.saveCorpusSettings()
				a.Invalidate()
			})
			ui.Spacer().Style(style.Grow(1))
			remove := quietUntilHover(dangerAction("删除"))
			remove.OnClick(func() {
				a.deleteCorpusEntry(library, entry.ID)
				a.Invalidate()
			})
		})
		kit.TextArea(&entry.Text).Style(style.Height(80), style.Overflow(style.Clip)).OnChange(func() {
			a.saveCorpusSettings()
		})
		if a.tagDrafts == nil {
			a.tagDrafts = map[string]tagDraft{}
		}
		joined := strings.Join(entry.Tags, "，")
		state, ok := a.tagDrafts[entry.ID]
		if !ok || state.synced != joined {
			state = tagDraft{draft: joined, synced: joined}
		}
		kit.CompactTextInput(&state.draft).Placeholder("标签（逗号分隔，如：夜景，动作）").Style(style.Width(style.Fill)).OnChange(func() {
			entry.Tags = splitKeys(state.draft)
			a.saveCorpusSettings()
			state.synced = strings.Join(entry.Tags, "，")
			a.tagDrafts[entry.ID] = state
		})
		a.tagDrafts[entry.ID] = state
	})
}

func (a *App) corpusCompactEntryRow(library *models.CorpusLibrary, entry *models.CorpusEntry) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Padding(Space1, 0), style.Gap(Space1)).Children(func() {
		row := ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center))
		row.Children(func() {
			summary := clickableBase().Label(entry.Title).Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Padding(Space1, Space2),
				style.Radius(RadiusTight),
				deskStyle(c, func(p palette) style.Attr {
					return style.Hover(style.Background(p.Hover))
				}),
			).FocusRing(false)
			summary.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
					title := strings.TrimSpace(entry.Title)
					if title == "" {
						title = "未命名语料"
					}
					ui.Text(title).Style(
						style.FontSize(TypeSmallSize),
						style.FontWeight(600),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
						style.Width(160),
						style.MaxLines(1),
					)
					if category := strings.TrimSpace(entry.Category); category != "" {
						ui.Text(category).Style(
							style.FontSize(TypeCaptionSize),
							style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
							style.Width(120),
							style.MaxLines(1),
						)
					}
					ui.Text(preview(entry.Text, 56)).Style(
						style.FontSize(TypeCaptionSize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						style.MaxLines(1),
						style.Grow(1),
						style.MinWidth(0),
					)
				})
			})
			summary.OnClick(func() {
				a.corpusSelected = entry.ID
				a.Invalidate()
			})
			remove := quietUntilHover(dangerAction("删除"))
			remove.OnClick(func() {
				a.deleteCorpusEntry(library, entry.ID)
				a.Invalidate()
			})
		})
	})
}

func (a *App) deleteCorpusEntry(library *models.CorpusLibrary, entryID string) {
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

func (a *App) chatShortcutsCard() {
	c := ui.Current()
	moduleCard(moduleHead{Title: "聊天快捷指令", Hint: "在创作输入框上方一键填入常用写作指令。"}, func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			kit.CompactTextInput(&a.newShortcutName).Placeholder("名称（如：续写冲突）").Style(style.Width(150))
			kit.CompactTextInput(&a.newShortcutText).Placeholder("点击后填入的指令内容").Style(style.Grow(1))
			quietButton("添加").OnClick(func() {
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
				a.Invalidate()
			})
		})
		for i := 0; i < len(a.settings.ChatShortcuts); i++ {
			sc := &a.settings.ChatShortcuts[i]
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
				checkBox(&sc.Enabled, sc.Name).OnChange(func() {
					a.scheduleSettingsSave()
				})
				ui.Text(preview(sc.Text, 36)).Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					style.MaxLines(1),
					style.Grow(1),
				)
				dangerAction("删除").OnClick(func() {
					a.settings.ChatShortcuts = append(a.settings.ChatShortcuts[:i], a.settings.ChatShortcuts[i+1:]...)
					a.scheduleSettingsSave()
					a.Invalidate()
				})
			})
		}
	})
}
