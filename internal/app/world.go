package app

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

type worldSection string

var worldSections = []worldSection{"概览", "世界书", "人物卡", "事件卡", "模板与规则"}

// worldState holds the world book page's section selection, entity drafts,
// cached filters and background refresh tasks.
type worldState struct {
	worldSection       worldSection
	worldSectionSig    *ui.Signal[worldSection]
	worldCharacter     int
	worldCharacterSig  *ui.Signal[int]
	worldEvent         int
	worldEventSig      *ui.Signal[int]
	worldWorldbook     int
	worldWorldbookSig  *ui.Signal[int]
	newCharacterName   string
	newEventTitle      string
	newWorldbookTitle  string
	worldCharQuery     string
	worldCharQuerySig  *ui.Signal[string]
	worldCharSortByNew bool
	worldGroupOpen     *ui.Signal[bool]
	charLibraryOpen    *ui.Signal[bool]
	worldEventQuery    string
	worldEventQuerySig *ui.Signal[string]
	worldBookQuery     string
	worldBookQuerySig  *ui.Signal[string]
	worldKeysFor       string
	worldKeysDraft     string
	worldFilterKey     worldIndexCacheKey
	worldFiltered      []int
	worldFilterValid   bool
	// worldIndexRev wakes only the left entity index list and heading while an
	// entity name is typed in the detail column.
	worldIndexRev *ui.Signal[uint64]
	// worldRev wakes the world page panes after an entity or group edit that
	// changes what they show.
	worldRev              *ui.Signal[uint64]
	worldTask             bgTask
	worldRefresh          string
	worldTaskLabel        string
	ingestTask            bgTask
	worldOverviewExpanded bool
}

// worldPage edits the book's world book: setting, characters, events,
// worldbook entries and style rules.
func (a *App) worldPage(id string) {
	c := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("正在打开世界…").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	secSig := a.worldSectionSignal()
	narrow := isNarrow() || a.pageWidth() < 760
	// The whole page inherits paper from the folio sheet, like 创作 and 阅读, so the
	// three desks read as one product without square corners bleeding over the sheet.
	ui.Column().Style(fillAreaStyle).Children(func() {
		a.worldHeader(s, narrow, id)
		a.worldSubHeader(narrow)
		content := ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
			ui.Row().Style(
				style.Grow(1),
				style.MinHeight(0),
				style.Width(a.contentWidth()),
				style.AlignSelf(style.Center),
				style.Align(style.Stretch),
			).Children(func() {
				ui.Dynamic(func() {
					a.worldRevSignal().Get()
					a.worldSectionBody(s, secSig.Get())
				})
			})
		})
		if a.worldTask.active() {
			content.Disabled(true).DimDisabled(false)
		}
	})
}

// validWorldSection keeps a section name that no longer exists, as the corpus
// tab after its move to settings, from leaving the page on an untabbed default.
func validWorldSection(section worldSection) bool {
	return slices.Contains(worldSections, section)
}

func (a *App) worldSectionSignal() *ui.Signal[worldSection] {
	if a.worldSectionSig == nil {
		a.worldSectionSig = ui.NewSignal(a.worldSection)
	}
	return a.worldSectionSig
}

// worldRevSignal is the revision shared by the world page panes after an edit
// that changes the entity list or the selected entity's detail.
func (a *App) worldRevSignal() *ui.Signal[uint64] {
	if a.worldRev == nil {
		a.worldRev = ui.NewSignal[uint64](0)
	}
	return a.worldRev
}

// invalidateWorld wakes the world page panes and the entity index without
// rebuilding the routed page or shell. Typing stays on bumpWorldIndexRev so a
// focused text field keeps its element while the list and heading follow it.
func (a *App) invalidateWorld() {
	if a.closed.Load() {
		return
	}
	rev := a.worldRevSignal()
	writeSignal(a, rev, rev.Peek()+1)
	index := a.worldIndexSignal()
	writeSignal(a, index, index.Peek()+1)
}

func (a *App) setWorldSection(section worldSection) {
	if !validWorldSection(section) {
		return
	}
	a.worldSection = section
	if a.worldSectionSig == nil {
		a.worldSectionSig = ui.NewSignal(section)
	} else if a.worldSectionSig.Peek() != section {
		a.worldSectionSig.Set(section)
	}
}

func (a *App) worldCharacterSignal() *ui.Signal[int] {
	if a.worldCharacterSig == nil || a.worldCharacterSig.Peek() != a.worldCharacter {
		a.worldCharacterSig = ui.NewSignal(a.worldCharacter)
	}
	return a.worldCharacterSig
}

func (a *App) setWorldCharacter(index int) {
	a.worldCharacter = index
	if a.worldCharacterSig == nil {
		a.worldCharacterSig = ui.NewSignal(index)
	} else if a.worldCharacterSig.Peek() != index {
		a.worldCharacterSig.Set(index)
	}
}

func (a *App) worldEventSignal() *ui.Signal[int] {
	if a.worldEventSig == nil || a.worldEventSig.Peek() != a.worldEvent {
		a.worldEventSig = ui.NewSignal(a.worldEvent)
	}
	return a.worldEventSig
}

func (a *App) setWorldEvent(index int) {
	a.worldEvent = index
	if a.worldEventSig == nil {
		a.worldEventSig = ui.NewSignal(index)
	} else if a.worldEventSig.Peek() != index {
		a.worldEventSig.Set(index)
	}
}

func (a *App) worldWorldbookSignal() *ui.Signal[int] {
	if a.worldWorldbookSig == nil || a.worldWorldbookSig.Peek() != a.worldWorldbook {
		a.worldWorldbookSig = ui.NewSignal(a.worldWorldbook)
	}
	return a.worldWorldbookSig
}

func (a *App) setWorldWorldbook(index int) {
	a.worldWorldbook = index
	if a.worldWorldbookSig == nil {
		a.worldWorldbookSig = ui.NewSignal(index)
	} else if a.worldWorldbookSig.Peek() != index {
		a.worldWorldbookSig.Set(index)
	}
}

// worldSectionBody renders the section the tabs chose with a keyed spring swap.
func (a *App) worldSectionBody(s *Session, section worldSection) {
	ui.Column().Key("world-tab:"+string(section)).Style(
		style.Grow(1),
		style.Height(style.Fill),
		style.MinHeight(0),
		motionTabSwap,
	).Children(func() {
		switch section {
		case "人物卡":
			a.worldCharacters(s)
		case "事件卡":
			a.worldEvents(s)
		case "世界书":
			a.worldEntries(s)
		case "模板与规则":
			a.worldStyle(s)
		default:
			a.worldSetting(s)
		}
	})
}

// worldSplitPane builds the two-column world layout: the entity index beside
// the detail column on a wide window, stacked in narrow windows.
func worldSplitPane(narrow bool) ui.Element {
	if narrow {
		return ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.MinHeight(0),
			style.Padding(Space3, 0, Space5, 0),
			style.Gap(Space4),
		)
	}
	return ui.Row().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.MinHeight(0),
		style.Padding(Space3, 0, Space5, 0),
		style.Gap(Space4),
		style.Align(style.Stretch),
	)
}

// worldDetailStyle lays out the selected entity's detail column with the
// shared measure and section gap.
func (a *App) worldDetailStyle() style.Attr {
	return style.Of(
		style.Padding(Space3, Space3, Space6, Space3),
		style.Gap(Space5),
		style.Width(a.detailWidth()),
	)
}

func (a *App) worldHeader(s *Session, narrow bool, id string) {
	meta := ""
	if !narrow {
		meta = s.Project.Title
	}
	// The title bar and the section tabs form one header group; the hairline
	// sits under the tab strip instead of between the two rows.
	workbenchBarRow(func() {
		a.workbenchHeading("世界", meta)
		workbenchActions(func() {
			if a.worldTask.active() {
				quietButton("停止").OnClick(func() {
					a.cancelWorldRefresh()
				})
			}
			quietButton("返回创作").OnClick(func() {
				s.SaveNow(a)
				a.goBack("/write/" + id)
			})
			primaryButtonHeight("保存", ControlHeight).Disabled(a.worldTask.active()).OnClick(func() {
				s.SaveNow(a)
				a.Toast("世界书已保存")
			})
		})
	})
}

// worldSubHeader holds the section tabs and refresh status in the same centered
// band as the page content, below the full-width workbench header.
func (a *App) worldSubHeader(narrow bool) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(Space2, Space6, 0, Space6)).Children(func() {
			a.worldTabs(narrow)
		})
		divider()
		if a.worldTask.active() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(Space2, Space6, 0, Space6),
				style.Gap(Space1),
			).Children(func() {
				if a.worldRefresh != "" {
					ui.Text(a.worldRefresh).Style(
						style.FontSize(TypeCaptionSize),
						style.LineHeight(TypeCaptionLine),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						style.MaxLines(2),
					)
				}
				skeletonBar().Style(style.Width(240))
			})
		}
	})
}

func (a *App) worldTabs(narrow bool) {
	size := TypeUISize
	if narrow {
		size = TypeSmallSize
	}
	secSig := a.worldSectionSignal()
	sel := ui.NewSelector(secSig)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(Space5),
		style.Align(style.Center),
		style.Wrap(true),
	).Children(func() {
		for _, section := range worldSections {
			tab := underlineTabReactive(string(section), func() bool {
				return sel.Is(section)
			}, size, ControlHeight, Space1)
			tab.OnClick(func() {
				a.setWorldSection(section)
			})
		}
	})
}

func (a *App) clampIndex(index *int, length int) {
	if *index < 0 || *index >= length {
		*index = 0
	}
}

func (a *App) syncWorldKeys(entry models.WorldbookEntry) {
	a.worldKeysFor = entry.ID
	a.worldKeysDraft = strings.Join(entry.Keys, "，")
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

func (a *App) indexWidth() float32 {
	if isNarrow() {
		return 160
	}
	return 270
}

// detailWidth is the room the detail pane gets beside the index. It is measured
// from the content band the world page draws in, not from the window: the band is
// capped, so a wider window must not widen the fields past it.
func (a *App) detailWidth() float32 {
	value := a.contentWidth() - a.indexWidth() - Space5
	if value < 220 {
		value = 220
	}
	if value > 820 {
		value = 820
	}
	return value
}

func (a *App) contentWidth() float32 {
	value := a.pageWidth() - 48
	if value > 1120 {
		value = 1120
	}
	if value < 240 {
		value = 240
	}
	return value
}

// pageWidth is the room a routed page gets beside the rail. The rail has one
// fixed width; with it hidden the page owns the whole window.
func (a *App) pageWidth() float32 {
	c := ui.Current()
	width := c.Size().Peek().Width
	if isNarrow() {
		return width - SidebarWidthNarrow
	}
	if a.railHidden.Peek() {
		return width
	}
	return width - SidebarWidthWide
}

func (a *App) confirmDelete(message string, accept func()) {
	a.askConfirm("确认删除", message, true, accept)
}
