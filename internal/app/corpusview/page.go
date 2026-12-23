// Package corpusview renders the corpus library manager: the library picker,
// rules editor, AI extraction panel and virtualized entry editor.
package corpusview

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// TagDraft keeps a tag input's text across reactive rebuilds until the stored
// tags change underneath it.
type TagDraft struct {
	Draft  string
	Synced string
}

// Props describes everything the corpus manager needs from its owner.
type Props struct {
	Rev           *ui.Signal[uint64]
	Libraries     func() []models.CorpusLibrary
	Selected      func() int
	LibraryName   *ui.Signal[string]
	Search        *ui.Signal[string]
	EntrySelected *ui.Signal[string]
	TagDrafts     map[string]*TagDraft

	NewLibraryName *string
	NewTitle       *string
	NewCategory    *string
	NewText        *string
	ExtractDraft   *string

	Extracting func() bool
	HasSession bool
	Filtered   func(*models.CorpusLibrary) []int

	OnSave           func()
	OnSelectLibrary  func(int)
	OnCreateLibrary  func(string)
	OnDeleteLibrary  func(string)
	OnConfirmDelete  func(prompt string, accept func())
	OnFilterChanged  func()
	OnAddEntry       func()
	OnDeleteEntry    func(libraryID, entryID string)
	OnSelectEntry    func(string)
	OnExtract        func(libraryID, draft string)
	OnStopExtract    func()
	OnExtractSession func(libraryID string)
	OnListReady      func(*ui.ListElement[int, string])
}

// Render draws the corpus library manager: the library picker and selected
// library editor, followed by the entries card when a library exists.
func Render(p Props) {
	if p.Rev == nil {
		p.Rev = ui.NewSignal[uint64](0)
	}
	if p.Libraries == nil {
		p.Libraries = func() []models.CorpusLibrary { return nil }
	}
	if p.Selected == nil {
		p.Selected = func() int { return 0 }
	}
	if p.LibraryName == nil {
		p.LibraryName = ui.NewSignal("")
	}
	if p.Search == nil {
		p.Search = ui.NewSignal("")
	}
	if p.EntrySelected == nil {
		p.EntrySelected = ui.NewSignal("")
	}
	if p.TagDrafts == nil {
		p.TagDrafts = map[string]*TagDraft{}
	}
	if p.NewLibraryName == nil {
		p.NewLibraryName = new(string)
	}
	if p.NewTitle == nil {
		p.NewTitle = new(string)
	}
	if p.NewCategory == nil {
		p.NewCategory = new(string)
	}
	if p.NewText == nil {
		p.NewText = new(string)
	}
	if p.ExtractDraft == nil {
		p.ExtractDraft = new(string)
	}
	if p.Extracting == nil {
		p.Extracting = func() bool { return false }
	}
	if p.Filtered == nil {
		search := p.Search
		p.Filtered = func(library *models.CorpusLibrary) []int {
			return filterEntries(library, search.Peek())
		}
	}

	rev := p.Rev
	moduleCard("语料收集库", "可跨书共用的表达参考，按库启用。", func() {
		ui.Dynamic(func() {
			rev.Get()
			corpusLibraries(p)
		})
	})
	ui.Dynamic(func() {
		rev.Get()
		if len(p.Libraries()) == 0 {
			return
		}
		moduleCard("语料", "原句逐字保留，只作为可选表达参考。", func() {
			corpusEntries(p)
		})
	})
}

// corpusLibraries draws the library picker and the selected library's rules.
func corpusLibraries(p Props) {
	libraries := p.Libraries()
	selected := p.Selected()
	if selected < 0 || selected >= len(libraries) {
		selected = 0
	}
	c := ui.Current()
	ui.Row().Style(style.Gap(design.Space2)).Children(func() {
		kit.CompactTextInput(p.NewLibraryName).Placeholder("新语料库名称").Style(style.Grow(1))
		kit.QuietButton("新建语料库").OnClick(func() {
			if p.OnCreateLibrary != nil {
				p.OnCreateLibrary(strings.TrimSpace(*p.NewLibraryName))
			}
		})
	})
	if len(libraries) == 0 {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(design.Space5, 0),
			style.Gap(design.Space1),
			style.Align(style.Center),
			style.Justify(style.Center),
		).Children(func() {
			ui.Text("还没有语料库").Style(style.FontSize(design.TypeUISize), style.FontWeight(600))
			ui.Text("新建一个，收集可复用的原句。").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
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
			index := i
			onSelect := func() {
				if p.OnSelectLibrary != nil {
					p.OnSelectLibrary(index)
				}
			}
			if i == selected {
				corpusLibraryRow(c, p.LibraryName, scope, len(library.Entries), true, onSelect)
			} else {
				corpusLibraryRow(c, library.Name, scope, len(library.Entries), false, onSelect)
			}
		}
	})
	library := &libraries[selected]
	kit.HairlineRule()
	ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.TextInput(&library.Name).Label("名称").Style(style.Grow(1)).OnChange(func() {
			if p.OnSave != nil {
				p.OnSave()
			}
			p.LibraryName.Set(library.Name)
		})
		kit.Checkbox(&library.Enabled, "启用").OnChange(func() {
			if p.OnSave != nil {
				p.OnSave()
			}
		})
		kit.DangerAction("删除语料库").OnClick(func() {
			if p.OnDeleteLibrary == nil {
				return
			}
			accept := func() { p.OnDeleteLibrary(library.ID) }
			if p.OnConfirmDelete != nil {
				p.OnConfirmDelete("删除「"+library.Name+"」？", accept)
			} else {
				accept()
			}
		})
	})
	ui.Column().Style(style.Gap(design.Space1)).Children(func() {
		ui.Text("筛选规则").Style(
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			style.FontSize(design.TypeCaptionSize),
		)
		kit.TextArea(&library.Rules).Placeholder("给句子分类、筛选或改写…").Style(style.Height(90)).OnChange(func() {
			if p.OnSave != nil {
				p.OnSave()
			}
		})
	})
	kit.HairlineRule()
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		ui.Text("AI 语料提取").Style(
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			style.FontSize(design.TypeCaptionSize),
		)
		kit.TextArea(p.ExtractDraft).Style(style.Height(72)).Placeholder(
			"粘贴小说片段或样章，按上方筛选规则由 AI 自动摘录原句…",
		)
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			extractLabel := "AI 提取片段"
			if p.Extracting() {
				extractLabel = "提取中…"
			}
			kit.SecondaryButton(extractLabel).Disabled(p.Extracting()).OnClick(func() {
				if p.OnExtract != nil {
					p.OnExtract(library.ID, *p.ExtractDraft)
				}
			})
			if p.Extracting() {
				kit.QuietButton("停止提取").OnClick(func() {
					if p.OnStopExtract != nil {
						p.OnStopExtract()
					}
				})
			}
			if p.HasSession {
				kit.QuietButton("从当前书对话提取").Disabled(p.Extracting()).OnClick(func() {
					if p.OnExtractSession != nil {
						p.OnExtractSession(library.ID)
					}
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
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusControl),
		kit.MotionSurface,
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			if selected {
				return style.Background(p.Selected)
			}
			return style.Hover(style.Background(p.Hover))
		}),
	}
	row := kit.Clickable().Label(name).Style(rowStyle...).FocusRing(false).AccessSelected(selected)
	row.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
			ui.Text(name).Style(style.FontSize(design.TypeSmallSize), style.FontWeight(600))
			ui.Textf("%s · %d 条", scope, count).Style(
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.FontSize(design.TypeCaptionSize),
			)
		})
	})
	row.OnClick(onSelect)
}

// corpusEntries draws the search filter, add row and the entries of the selected library. The add row
// and every entry use the same two column widths, so the labels above the first row keep
// pointing at the fields under them.
func corpusEntries(p Props) {
	libraries := p.Libraries()
	selected := p.Selected()
	if selected < 0 || selected >= len(libraries) {
		return
	}
	library := &libraries[selected]
	searchSig := p.Search
	selSig := p.EntrySelected
	if len(library.Entries) > 0 || strings.TrimSpace(searchSig.Peek()) != "" {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.SearchField(searchSig, "搜索标题、分类、原句或标签…").Style(style.Grow(1)).OnChange(func() {
				if p.OnFilterChanged != nil {
					p.OnFilterChanged()
				}
			})
			ui.Show(func() bool { return strings.TrimSpace(searchSig.Get()) != "" }, func() {
				kit.QuietButton("清除筛选").OnClick(func() {
					searchSig.Set("")
					if p.OnFilterChanged != nil {
						p.OnFilterChanged()
					}
				})
			})
		})
	}
	ui.Row().Style(style.Gap(design.Space2)).Children(func() {
		kit.CompactTextInput(p.NewTitle).Placeholder("标题").Style(style.Width(160))
		kit.CompactTextInput(p.NewCategory).Placeholder("环境描写").Style(style.Width(120))
		kit.CompactTextInput(p.NewText).Placeholder("原句").Style(style.Grow(1))
		kit.QuietButton("添加").OnClick(func() {
			if p.OnAddEntry != nil {
				p.OnAddEntry()
			}
		})
	})
	ui.Dynamic(func() {
		searchSig.Get()
		corpusEntryList(p, library, p.Filtered(library), selSig)
	})
}

func corpusEntryList(p Props, library *models.CorpusLibrary, filtered []int, selSig *ui.Signal[string]) {
	c := ui.Current()
	if len(filtered) == 0 {
		if len(library.Entries) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Padding(design.Space4, 0)).Children(func() {
				ui.Text("没有匹配的语料").Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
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
	selectEntry := func(id string) {
		if p.OnSelectEntry != nil {
			p.OnSelectEntry(id)
			return
		}
		selSig.Set(id)
	}
	list := ui.List(filtered, func(index int) string {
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
					pal := design.For(c.Theme())
					if sel.Is(entry.ID) {
						return style.Background(pal.Selected)
					}
					return style.Attr{}
				}),
			).AccessSelected(func() bool { return sel.Is(entry.ID) }).Children(func() {
				if active {
					corpusActiveEntryRow(p, library, entry)
					return
				}
				corpusCompactEntryRow(p, library, entry, selectEntry)
			})
		})
	}).RowLabel(func(index int) string {
		if index < 0 || index >= len(library.Entries) {
			return ""
		}
		entry := &library.Entries[index]
		return strings.TrimSpace(entry.Title + " " + entry.Category)
	})
	list.Style(style.Height(height), style.Padding(0)).Scrollbars(false)
	if p.OnListReady != nil {
		p.OnListReady(list)
	}
}

func corpusActiveEntryRow(p Props, library *models.CorpusLibrary, entry *models.CorpusEntry) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(design.Space2, 0), style.Gap(design.Space2)).Children(func() {
		row := ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center))
		row.Children(func() {
			kit.CompactTextInput(&entry.Title).Style(style.Width(160)).OnChange(func() {
				if p.OnSave != nil {
					p.OnSave()
				}
			})
			kit.CompactTextInput(&entry.Category).Placeholder("分类").Style(style.Width(120)).OnChange(func() {
				if p.OnSave != nil {
					p.OnSave()
				}
			})
			ui.Spacer().Style(style.Grow(1))
			remove := kit.QuietUntilHover(kit.DangerAction("删除"))
			remove.OnClick(func() {
				if p.OnDeleteEntry != nil {
					p.OnDeleteEntry(library.ID, entry.ID)
				}
			})
		})
		kit.TextArea(&entry.Text).Style(style.Height(80), style.Overflow(style.Clip)).OnChange(func() {
			if p.OnSave != nil {
				p.OnSave()
			}
		})
		joined := strings.Join(entry.Tags, "，")
		state, ok := p.TagDrafts[entry.ID]
		if !ok || state.Synced != joined {
			state = &TagDraft{Draft: joined, Synced: joined}
		}
		kit.CompactTextInput(&state.Draft).Placeholder("标签（逗号分隔，如：夜景，动作）").Style(style.Width(style.Fill)).OnChange(func() {
			entry.Tags = splitKeys(state.Draft)
			if p.OnSave != nil {
				p.OnSave()
			}
			state.Synced = strings.Join(entry.Tags, "，")
			p.TagDrafts[entry.ID] = state
		})
		p.TagDrafts[entry.ID] = state
	})
}

func corpusCompactEntryRow(p Props, library *models.CorpusLibrary, entry *models.CorpusEntry, onSelect func(string)) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Padding(design.Space1, 0), style.Gap(design.Space1)).Children(func() {
		row := ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center))
		row.Children(func() {
			summary := kit.Clickable().Label(entry.Title).Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Padding(design.Space1, design.Space2),
				style.Radius(design.RadiusTight),
				kit.DeskStyle(c, func(p design.Palette) style.Attr {
					return style.Hover(style.Background(p.Hover))
				}),
			).FocusRing(false)
			summary.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
					title := strings.TrimSpace(entry.Title)
					if title == "" {
						title = "未命名语料"
					}
					ui.Text(title).Style(
						style.FontSize(design.TypeSmallSize),
						style.FontWeight(600),
						style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
						style.Width(160),
						style.MaxLines(1),
					)
					if category := strings.TrimSpace(entry.Category); category != "" {
						ui.Text(category).Style(
							style.FontSize(design.TypeCaptionSize),
							style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
							style.Width(120),
							style.MaxLines(1),
						)
					}
					ui.Text(preview(entry.Text, 56)).Style(
						style.FontSize(design.TypeCaptionSize),
						style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
						style.MaxLines(1),
						style.Grow(1),
						style.MinWidth(0),
					)
				})
			})
			summary.OnClick(func() {
				onSelect(entry.ID)
			})
			remove := kit.QuietUntilHover(kit.DangerAction("删除"))
			remove.OnClick(func() {
				if p.OnDeleteEntry != nil {
					p.OnDeleteEntry(library.ID, entry.ID)
				}
			})
		})
	})
}

func moduleCard(title, hint string, body func()) {
	c := ui.Current()
	kit.CardMaterial().Style(style.MinHeight(0), style.Padding(design.Space5)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(design.Space4)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(design.Space1)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
					ui.Text(title).Style(
						style.FontSize(design.TypeHeadingSize),
						style.FontWeight(600),
						style.LetterSpacing(-0.2),
						style.MaxLines(1),
						style.NoShrink(true),
					)
				})
				ui.Text(hint).Style(
					style.FontSize(design.TypeSmallSize),
					style.MaxLines(1),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				)
			})
			body()
		})
	}).Style(style.Width(style.Fill))
}

func filterEntries(library *models.CorpusLibrary, search string) []int {
	filtered := make([]int, 0, len(library.Entries))
	for i := range library.Entries {
		if models.CorpusEntryMatchesSearch(library.Entries[i], search) {
			filtered = append(filtered, i)
		}
	}
	return filtered
}

func splitKeys(text string) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n'
	})
	if parts == nil {
		return []string{}
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return slices.DeleteFunc(parts, func(part string) bool { return part == "" })
}

func preview(text string, limit int) string {
	if limit < 0 {
		limit = 0
	}
	if !strings.ContainsAny(text, "\r\n") {
		count := 0
		for offset := 0; offset < len(text); {
			if count == limit {
				return text[:offset] + "…"
			}
			_, size := utf8.DecodeRuneInString(text[offset:])
			if size == 0 {
				break
			}
			offset += size
			count++
		}
		return text
	}
	var b strings.Builder
	b.Grow(min(len(text), limit*3+3))
	runes := 0
	truncated := false
	writePart := func(part string) bool {
		for offset := 0; offset < len(part); {
			if runes >= limit {
				truncated = true
				return false
			}
			r, size := utf8.DecodeRuneInString(part[offset:])
			if size == 0 {
				break
			}
			b.WriteRune(r)
			offset += size
			runes++
		}
		return true
	}
	first := true
	start := 0
	for i := 0; i <= len(text); i++ {
		if i < len(text) && text[i] != '\r' && text[i] != '\n' {
			continue
		}
		part := strings.TrimSpace(text[start:i])
		start = i + 1
		if part == "" {
			continue
		}
		if !first && !writePart("；") {
			break
		}
		first = false
		if !writePart(part) {
			break
		}
	}
	if truncated {
		b.WriteString("…")
	}
	return b.String()
}
