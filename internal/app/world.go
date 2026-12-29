package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

type worldSection string

var worldSections = []worldSection{"概览", "世界书", "人物卡", "事件卡", "模板与规则"}

// worldState holds the world book page's section selection, entity drafts,
// cached filters and background refresh tasks.
type worldState struct {
	worldSectionSig    ui.Signal[worldSection]
	worldCharacterSig  ui.Signal[int]
	worldEventSig      ui.Signal[int]
	worldWorldbookSig  ui.Signal[int]
	newCharacterName   string
	newEventTitle      string
	newWorldbookTitle  string
	worldCharQuerySig  ui.Signal[string]
	worldCharSortByNew bool
	worldGroupOpen     *ui.Signal[bool]
	charLibraryOpen    *ui.Signal[bool]
	worldEventQuerySig ui.Signal[string]
	worldBookQuerySig  ui.Signal[string]
	worldKeysFor       string
	worldKeysDraft     string
	worldFilterKey     worldIndexCacheKey
	worldFiltered      []int
	worldFilterValid   bool
	// worldIndexRev wakes only the left entity index list and heading while an
	// entity name is typed in the detail column.
	worldIndexRev ui.Signal[uint64]
	// worldRev wakes the world page panes after an entity or group edit that
	// changes what they show.
	worldRev              ui.Signal[uint64]
	worldTask             bgTask
	worldRefresh          string
	worldTaskLabel        string
	ingestTask            bgTask
	worldOverviewExpanded bool
}

func (s *worldState) reset(a *App) {
	a.setWorldSection(worldSections[0])
	a.setWorldCharacter(0)
	a.setWorldEvent(0)
	a.setWorldWorldbook(0)
	s.newCharacterName = ""
	s.newEventTitle = ""
	s.newWorldbookTitle = ""
	if s.worldCharQuerySig.Peek() != "" {
		writeSignal(a, &s.worldCharQuerySig, "")
	}
	s.worldCharSortByNew = false
	writeSignal(a, s.worldGroupOpen, false)
	writeSignal(a, s.charLibraryOpen, false)
	if s.worldEventQuerySig.Peek() != "" {
		writeSignal(a, &s.worldEventQuerySig, "")
	}
	if s.worldBookQuerySig.Peek() != "" {
		writeSignal(a, &s.worldBookQuerySig, "")
	}
	s.worldKeysFor = ""
	s.worldKeysDraft = ""
	s.worldFilterKey = worldIndexCacheKey{}
	s.worldFiltered = nil
	s.worldFilterValid = false
	s.worldRefresh = ""
	s.worldTaskLabel = ""
	s.worldOverviewExpanded = false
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

// worldSectionSignal tracks the selected world tab; route sync normalises the
// zero value to worldSections[0].
func (s *worldState) worldSectionSignal() *ui.Signal[worldSection] {
	return &s.worldSectionSig
}

// worldRevSignal is the revision shared by the world page panes after an edit
// that changes the entity list or the selected entity's detail.
func (s *worldState) worldRevSignal() *ui.Signal[uint64] { return &s.worldRev }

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
	sig := a.worldSectionSignal()
	if !validWorldSection(section) || sig.Peek() == section {
		return
	}
	writeSignal(a, sig, section)
}

func (s *worldState) worldCharacterSignal() *ui.Signal[int] { return &s.worldCharacterSig }

func (a *App) setWorldCharacter(index int) {
	if a.worldCharacterSig.Peek() != index {
		writeSignal(a, &a.worldCharacterSig, index)
	}
}

func (s *worldState) worldEventSignal() *ui.Signal[int] { return &s.worldEventSig }

func (a *App) setWorldEvent(index int) {
	if a.worldEventSig.Peek() != index {
		writeSignal(a, &a.worldEventSig, index)
	}
}

func (s *worldState) worldWorldbookSignal() *ui.Signal[int] { return &s.worldWorldbookSig }

func (a *App) setWorldWorldbook(index int) {
	if a.worldWorldbookSig.Peek() != index {
		writeSignal(a, &a.worldWorldbookSig, index)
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
				a.goBack(routeWrite(id))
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
		ui.For(worldSections, func(section worldSection) string { return string(section) }, func(section worldSection) {
			tab := underlineTabReactive(string(section), func() bool {
				return sel.Is(section)
			}, size, ControlHeight, Space1)
			tab.OnClick(func() {
				a.setWorldSection(section)
			})
		})
	})
}

func (a *App) clampSignalIndex(sig *ui.Signal[int], length int) {
	current := sig.Peek()
	index := current
	if index < 0 || index >= length {
		index = 0
	}
	if index != current {
		writeSignal(a, sig, index)
	}
}

func (a *App) syncWorldKeys(entry models.WorldbookEntry) {
	a.worldKeysFor = entry.ID
	a.worldKeysDraft = strings.Join(entry.Keys, "，")
}
