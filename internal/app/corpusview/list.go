package corpusview

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// libraryPicker renders the new-library row, the empty hint and the
// selectable rows of existing libraries.
func libraryPicker(p Props, libraries []models.CorpusLibrary, selected int, c *ui.Context) {
	ui.Row().Style(style.Gap(design.Space2)).Children(func() {
		kit.CompactTextInput(p.NewLibraryName).Placeholder("新语料库名称").Style(style.Grow(1))
		kit.QuietButton("新建语料库").OnClick(func() {
			p.Library.CreateLibrary(strings.TrimSpace(*p.NewLibraryName))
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
	type pickerLibrary struct {
		index    int
		library  models.CorpusLibrary
		selected bool
	}
	items := make([]pickerLibrary, len(libraries))
	for i, library := range libraries {
		items[i] = pickerLibrary{index: i, library: library, selected: i == selected}
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
		ui.For(items, func(item pickerLibrary) string { return item.library.ID }, func(item pickerLibrary) {
			library := item.library
			scope := "全局"
			if library.ProjectID != nil {
				scope = "本书"
			}
			index := item.index
			onSelect := func() {
				p.Library.SelectLibrary(index)
			}
			name := func() string { return library.Name }
			if item.selected {
				name = p.LibraryName.Get
			}
			libraryRow(c, name, scope, len(library.Entries), item.selected, onSelect)
		})
	})
}

// libraryRow renders one selector row. name is bound as a signal for the
// selected library so renames update the picker label without rebuilding the
// editor or the name input below it.
func libraryRow[V ui.StringValue](c *ui.Context, name V, scope string, count int, selected bool, onSelect func()) {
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

// entriesSection draws the search filter, add row and the entries of the selected library. The add row
// and every entry use the same two column widths, so the labels above the first row keep
// pointing at the fields under them.
func entriesSection(p Props) {
	libraries := p.Source.CorpusLibraries()
	selected := p.Source.SelectedLibraryIndex()
	if selected < 0 || selected >= len(libraries) {
		return
	}
	library := &libraries[selected]
	search := p.Search
	selection := p.EntrySelected
	if len(library.Entries) > 0 || strings.TrimSpace(search.Peek()) != "" {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.SearchField(search, "搜索标题、分类、原句或标签…").Style(style.Grow(1)).OnChange(func() {
				p.Library.FilterChanged()
			})
			ui.Show(func() bool { return strings.TrimSpace(search.Get()) != "" }, func() {
				kit.QuietButton("清除筛选").OnClick(func() {
					search.Set("")
					p.Library.FilterChanged()
				})
			})
		})
	}
	ui.Row().Style(style.Gap(design.Space2)).Children(func() {
		kit.CompactTextInput(p.NewTitle).Placeholder("标题").Style(style.Width(160))
		kit.CompactTextInput(p.NewCategory).Placeholder("环境描写").Style(style.Width(120))
		kit.CompactTextInput(p.NewText).Placeholder("原句").Style(style.Grow(1))
		kit.QuietButton("添加").OnClick(func() {
			p.Library.AddEntry()
		})
	})
	ui.Dynamic(func() {
		search.Get()
		entryList(p, library, p.Source.FilteredEntries(library), selection)
	})
}

func entryList(p Props, library *models.CorpusLibrary, filtered []int, selection Selection) {
	c := ui.Current()
	if len(filtered) == 0 {
		emptyFilteredEntries(c, library)
		return
	}
	selector := ui.NewSelector(selection)
	rows := entryListRows{ctx: c, props: p, library: library, selector: selector, filtered: filtered}
	list := ui.List(filtered, rows.key, rows.row).RowLabel(rows.label)
	list.Style(style.Height(rows.height), style.Padding(0)).Scrollbars(false)
	p.Extract.ListReady(list)
}

func emptyFilteredEntries(c *ui.Context, library *models.CorpusLibrary) {
	if len(library.Entries) == 0 {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Padding(design.Space4, 0)).Children(func() {
		ui.Text("没有匹配的语料").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
	})
}

// entryListRows bundles the list's reactive key, label, height and row
// builders so the virtualized list can bind them as methods.
type entryListRows struct {
	ctx      *ui.Context
	props    Props
	library  *models.CorpusLibrary
	selector *ui.Selector[string]
	filtered []int
}

func entryAt(library *models.CorpusLibrary, index int) *models.CorpusEntry {
	if index < 0 || index >= len(library.Entries) {
		return nil
	}
	return &library.Entries[index]
}

func (r entryListRows) key(index int) string {
	if entry := entryAt(r.library, index); entry != nil {
		return entry.ID
	}
	return strconv.Itoa(index)
}

func (r entryListRows) label(index int) string {
	entry := entryAt(r.library, index)
	if entry == nil {
		return ""
	}
	return strings.TrimSpace(entry.Title + " " + entry.Category)
}

func (r entryListRows) height() float32 {
	total := float32(0)
	for _, index := range r.filtered {
		if entry := entryAt(r.library, index); entry != nil && r.selector.Is(entry.ID) {
			total += 188
		} else {
			total += 44
		}
	}
	return min(total, 460)
}

func (r entryListRows) row(index int, _ ui.ListRow) {
	entry := entryAt(r.library, index)
	if entry == nil {
		return
	}
	ui.Dynamic(func() {
		active := r.selector.Is(entry.ID)
		ui.Column().Style(
			style.Width(style.Fill),
			kit.DeskStyle(r.ctx, func(pal design.Palette) style.Attr {
				if active {
					return style.Background(pal.Selected)
				}
				return style.Attr{}
			}),
		).AccessSelected(func() bool { return active }).Children(func() {
			if active {
				activeEntryRow(r.props, r.library, entry)
				return
			}
			compactEntryRow(r.props, r.library, entry, r.props.Library.SelectEntry)
		})
	})
}

func activeEntryRow(p Props, library *models.CorpusLibrary, entry *models.CorpusEntry) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(design.Space2, 0), style.Gap(design.Space2)).Children(func() {
		row := ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center))
		row.Children(func() {
			kit.CompactTextInput(&entry.Title).Style(style.Width(160)).OnChange(func() {
				p.Library.Save()
			})
			kit.CompactTextInput(&entry.Category).Placeholder("分类").Style(style.Width(120)).OnChange(func() {
				p.Library.Save()
			})
			ui.Spacer().Style(style.Grow(1))
			remove := kit.QuietUntilHover(kit.DangerAction("删除"))
			remove.OnClick(func() {
				p.Library.DeleteEntry(library.ID, entry.ID)
			})
		})
		kit.TextArea(&entry.Text).Style(style.Height(80), style.Overflow(style.Clip)).OnChange(func() {
			p.Library.Save()
		})
		joined := strings.Join(entry.Tags, "，")
		state, ok := p.TagDrafts[entry.ID]
		if !ok || state.Synced != joined {
			state = &TagDraft{Draft: joined, Synced: joined}
		}
		kit.CompactTextInput(&state.Draft).Placeholder("标签（逗号分隔，如：夜景，动作）").Style(style.Width(style.Fill)).OnChange(func() {
			entry.Tags = textutil.SplitList(state.Draft)
			p.Library.Save()
			state.Synced = strings.Join(entry.Tags, "，")
			p.TagDrafts[entry.ID] = state
		})
		p.TagDrafts[entry.ID] = state
	})
}

func compactEntryRow(p Props, library *models.CorpusLibrary, entry *models.CorpusEntry, onSelect func(string)) {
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
					ui.Text(textutil.Preview(entry.Text, 56)).Style(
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
				p.Library.DeleteEntry(library.ID, entry.ID)
			})
		})
	})
}
