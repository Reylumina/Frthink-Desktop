package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// corpusState holds the corpus library editor's selection, search, drafts and
// extraction task.
type corpusState struct {
	corpusLibrary        int
	newCorpusName        string
	newCorpusTitle       string
	newCorpusCategory    string
	newCorpusText        string
	corpusSearch         string
	corpusSearchSig      *ui.Signal[string]
	corpusLibraryNameSig *ui.Signal[string]
	corpusExtractDraft   string
	corpusTask           bgTask
	tagDrafts            map[string]tagDraft
	corpusList           *ui.ListElement[int, string]
	corpusSelected       string
	corpusSelectedSig    *ui.Signal[string]
	corpusFilterKey      corpusFilterKey
	corpusFiltered       []int
	corpusFilterValid    bool
	corpusRev            *ui.Signal[uint64]
}

// corpusRevSignal is the revision shared by the corpus dynamic regions so
// library, entry, shortcut and extraction changes update in place.
func (a *App) corpusRevSignal() *ui.Signal[uint64] {
	if a.corpusRev == nil {
		a.corpusRev = ui.NewSignal[uint64](0)
	}
	return a.corpusRev
}

// invalidateCorpus wakes the corpus regions without rebuilding the page.
func (a *App) invalidateCorpus() {
	sig := a.corpusRevSignal()
	writeSignal(a, sig, sig.Peek()+1)
}

func (a *App) corpusSettings() {
	moduleCard(moduleHead{Title: "语料收集库", Hint: "可跨书共用的表达参考，按库启用。"}, func() {
		ui.Dynamic(func() {
			a.corpusRevSignal().Get()
			a.corpusLibraries()
		})
	})
	ui.Dynamic(func() {
		a.corpusRevSignal().Get()
		if len(a.settings.CorpusLibraries) == 0 {
			return
		}
		moduleCard(moduleHead{Title: "语料", Hint: "原句逐字保留，只作为可选表达参考。"}, func() {
			a.corpusEntries()
		})
	})
}

// corpusLibraries draws the library picker and the selected library's rules.
func (a *App) corpusLibraries() {
	libraries := a.settings.CorpusLibraries
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		a.corpusLibrary = 0
	}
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
				projectID = new(s.Project.ID)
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
			a.invalidateCorpus()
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
	var selectedNameSig *ui.Signal[string]
	if a.corpusLibrary >= 0 && a.corpusLibrary < len(libraries) {
		selectedNameSig = a.corpusLibraryNameSignal(libraries[a.corpusLibrary].Name)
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
			index := i
			onSelect := func() {
				a.corpusLibrary = index
				a.invalidateCorpus()
			}
			if i == a.corpusLibrary && selectedNameSig != nil {
				corpusLibraryRow(c, selectedNameSig, scope, len(library.Entries), true, onSelect)
			} else {
				corpusLibraryRow(c, library.Name, scope, len(library.Entries), false, onSelect)
			}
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
			if a.corpusLibraryNameSig != nil {
				a.corpusLibraryNameSig.Set(library.Name)
			}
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
				a.invalidateCorpus()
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

// corpusLibraryRow renders one selector row. name is bound as a signal for the
// selected library so renames update the picker label without rebuilding the
// editor or the name input below it.
func corpusLibraryRow[V ui.StringValue](c *ui.Context, name V, scope string, count int, selected bool, onSelect func()) {
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Padding(Space2, Space3),
		style.Radius(RadiusControl),
		motionSurface,
		deskStyle(c, func(p palette) style.Attr {
			if selected {
				return style.Background(p.Selected)
			}
			return style.Hover(style.Background(p.Hover))
		}),
	}
	row := clickableBase().Label(name).Style(rowStyle...).FocusRing(false).AccessSelected(selected)
	row.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(Space1)).Children(func() {
			ui.Text(name).Style(style.FontSize(TypeSmallSize), style.FontWeight(600))
			ui.Textf("%s · %d 条", scope, count).Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.FontSize(TypeCaptionSize),
			)
		})
	})
	row.OnClick(onSelect)
}

func (a *App) corpusLibraryNameSignal(name string) *ui.Signal[string] {
	if a.corpusLibraryNameSig == nil || a.corpusLibraryNameSig.Peek() != name {
		a.corpusLibraryNameSig = ui.NewSignal(name)
	}
	return a.corpusLibraryNameSig
}

// corpusEntries draws the search filter, add row and the entries of the selected library. The add row
// and every entry use the same two column widths, so the labels above the first row keep
// pointing at the fields under them.
func (a *App) corpusEntries() {
	libraries := a.settings.CorpusLibraries
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		return
	}
	library := &a.settings.CorpusLibraries[a.corpusLibrary]
	searchSig := a.corpusSearchSignal()
	selSig := a.corpusSelectedSignal()
	if len(library.Entries) > 0 || strings.TrimSpace(a.corpusSearch) != "" {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			kit.SearchField(searchSig, "搜索标题、分类、原句或标签…").Style(style.Grow(1)).OnChange(func() {
				a.corpusSearch = searchSig.Peek()
				a.ensureCorpusSelection(library)
			})
			ui.Show(func() bool { return strings.TrimSpace(searchSig.Get()) != "" }, func() {
				quietButton("清除筛选").OnClick(func() {
					a.corpusSearch = ""
					searchSig.Set("")
					a.ensureCorpusSelection(library)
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
			a.setCorpusSelected(library.Entries[len(library.Entries)-1].ID)
			a.newCorpusTitle = ""
			a.newCorpusCategory = ""
			a.newCorpusText = ""
			if a.corpusList != nil {
				a.corpusList.ScrollTo(len(library.Entries)-1, style.End)
			}
			a.saveCorpusSettings()
			a.invalidateCorpus()
		})
	})
	ui.Dynamic(func() {
		a.corpusSearch = searchSig.Get()
		a.corpusEntryList(library, a.corpusFilteredEntries(library), selSig)
	})
}

func (a *App) corpusSearchSignal() *ui.Signal[string] {
	if a.corpusSearchSig == nil || a.corpusSearchSig.Peek() != a.corpusSearch {
		a.corpusSearchSig = ui.NewSignal(a.corpusSearch)
	}
	return a.corpusSearchSig
}

func (a *App) corpusSelectedSignal() *ui.Signal[string] {
	if a.corpusSelectedSig == nil {
		a.corpusSelectedSig = ui.NewSignal(a.corpusSelected)
	}
	return a.corpusSelectedSig
}

func (a *App) setCorpusSelected(id string) {
	a.corpusSelected = id
	if a.corpusSelectedSig == nil {
		a.corpusSelectedSig = ui.NewSignal(id)
	} else if a.corpusSelectedSig.Peek() != id {
		a.corpusSelectedSig.Set(id)
	}
}

func (a *App) ensureCorpusSelection(library *models.CorpusLibrary) {
	filtered := a.corpusFilteredEntries(library)
	if len(filtered) == 0 {
		if a.corpusSelected != "" {
			a.setCorpusSelected("")
		}
		return
	}
	if slices.ContainsFunc(filtered, func(index int) bool {
		return index >= 0 && index < len(library.Entries) && library.Entries[index].ID == a.corpusSelected
	}) {
		return
	}
	a.setCorpusSelected(library.Entries[filtered[0]].ID)
}

func (a *App) corpusEntryList(library *models.CorpusLibrary, filtered []int, selSig *ui.Signal[string]) {
	c := ui.Current()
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
	sel := ui.NewSelector(selSig)
	height := func() float32 {
		total := float32(0)
		for _, index := range filtered {
			if index >= 0 && index < len(library.Entries) && sel.Is(library.Entries[index].ID) {
				total += 188
			} else {
				total += 44
			}
		}
		return min(total, 460)
	}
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
		ui.Dynamic(func() {
			active := sel.Is(entry.ID)
			ui.Column().Style(
				style.Width(style.Fill),
				style.Dynamic(func() style.Attr {
					p := design.For(c.Theme())
					if sel.Is(entry.ID) {
						return style.Background(p.Selected)
					}
					return style.Attr{}
				}),
			).AccessSelected(func() bool { return sel.Is(entry.ID) }).Children(func() {
				if active {
					a.corpusActiveEntryRow(library, entry)
					return
				}
				a.corpusCompactEntryRow(library, entry)
			})
		})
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
			})
			kit.CompactTextInput(&entry.Category).Placeholder("分类").Style(style.Width(120)).OnChange(func() {
				a.saveCorpusSettings()
			})
			ui.Spacer().Style(style.Grow(1))
			remove := quietUntilHover(dangerAction("删除"))
			remove.OnClick(func() {
				a.deleteCorpusEntry(library, entry.ID)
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
				a.setCorpusSelected(entry.ID)
			})
			remove := quietUntilHover(dangerAction("删除"))
			remove.OnClick(func() {
				a.deleteCorpusEntry(library, entry.ID)
			})
		})
	})
}

func (a *App) deleteCorpusEntry(library *models.CorpusLibrary, entryID string) {
	index := slices.IndexFunc(library.Entries, func(entry models.CorpusEntry) bool { return entry.ID == entryID })
	if index < 0 {
		return
	}
	if key := models.CorpusTextKey(library.Entries[index].Text); key != "" {
		library.DeletedTextKeys = appendUnique(library.DeletedTextKeys, key)
	}
	delete(a.tagDrafts, entryID)
	library.Entries = slices.Delete(library.Entries, index, index+1)
	if a.corpusSelected == entryID {
		a.setCorpusSelected("")
	}
	a.saveCorpusSettings()
	a.invalidateCorpus()
}

func (a *App) corpusFilteredEntries(library *models.CorpusLibrary) []int {
	query := strings.ToLower(strings.TrimSpace(a.corpusSearch))
	key := corpusFilterKey{
		libraryID: library.ID, query: query, count: len(library.Entries),
		rev: a.corpusRevSignal().Peek(), fingerprint: corpusEntriesFingerprint(library),
	}
	if a.corpusFilterValid && a.corpusFilterKey == key {
		return a.corpusFiltered
	}
	filtered := make([]int, 0, len(library.Entries))
	for i := range library.Entries {
		if models.CorpusEntryMatchesSearch(library.Entries[i], a.corpusSearch) {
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
	a.corpusFilterValid = false
	a.scheduleSettingsSave()
}

func (a *App) chatShortcutsCard() {
	c := ui.Current()
	moduleCard(moduleHead{Title: "聊天快捷指令", Hint: "在创作输入框上方一键填入常用写作指令。"}, func() {
		ui.Dynamic(func() {
			a.corpusRevSignal().Get()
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
					a.invalidateCorpus()
				})
			})
			for i := range a.settings.ChatShortcuts {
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
						a.settings.ChatShortcuts = slices.Delete(a.settings.ChatShortcuts, i, i+1)
						a.scheduleSettingsSave()
						a.invalidateCorpus()
					})
				})
			}
		})
	})
}
