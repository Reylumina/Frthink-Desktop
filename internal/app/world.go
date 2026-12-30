package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
)

type worldSection string

var worldSections = []worldSection{"概览", "世界书", "人物卡", "事件卡", "模板与规则"}

// worldController holds the world book page's section selection, entity drafts,
// cached filters and background refresh tasks.
type worldController struct {
	app                *App
	worldSectionSig    ui.Signal[worldSection]
	worldCharacterSig  ui.Signal[int]
	worldEventSig      ui.Signal[int]
	worldWorldbookSig  ui.Signal[int]
	newCharacterName   string
	newEventTitle      string
	newWorldbookTitle  string
	worldCharQuerySig  ui.Signal[string]
	worldCharSortByNew bool
	worldCharSortSig   ui.Signal[bool]
	worldGroupOpen     *ui.Signal[bool]
	charLibraryOpen    *ui.Signal[bool]
	worldEventQuerySig ui.Signal[string]
	worldBookQuerySig  ui.Signal[string]
	worldKeysFor       string
	worldKeysDraft     string
	worldIndexMemo     *ui.Memo[[]int]
	// worldIndexRev wakes only the left entity index list and heading while an
	// entity name is typed in the detail column.
	worldIndexRev ui.Signal[uint64]
	// worldRev wakes the world page panes after an entity or group edit that
	// changes what they show.
	worldRev              ui.Signal[uint64]
	worldTask             taskrun.Slot
	worldTaskKind         taskrun.Kind
	worldRefresh          string
	worldRefreshSig       ui.Signal[string]
	worldTaskActiveSig    ui.Signal[bool]
	worldTaskLabel        string
	ingestTask            taskrun.Slot
	ingestActiveSig       ui.Signal[bool]
	worldOverviewExpanded bool
}

func newWorldController(a *App) *worldController {
	c := &worldController{
		app:             a,
		worldGroupOpen:  ui.NewSignal(false),
		charLibraryOpen: ui.NewSignal(false),
	}
	c.worldIndexMemo = ui.NewMemoFunc(func() []int {
		_ = c.worldIndexRev.Get()
		_ = c.worldRev.Get()
		var kind worldEntityKind
		var queryText string
		sortByNew := false
		switch c.worldSectionSig.Get() {
		case "人物卡":
			kind = worldEntityCharacters
			queryText = c.worldCharQuerySig.Get()
			sortByNew = c.worldCharSortSig.Get()
		case "事件卡":
			kind = worldEntityEvents
			queryText = c.worldEventQuerySig.Get()
		case "世界书":
			kind = worldEntityWorldbook
			queryText = c.worldBookQuerySig.Get()
		default:
			return nil
		}
		return filterWorldEntities(c.app.session, kind, queryText, sortByNew)
	}, slices.Equal)
	return c
}

func writeWorldSignal[T comparable](c *worldController, sig *ui.Signal[T], v T) {
	if sig == nil {
		return
	}
	postSignal(c.app, func() {
		sig.Set(v)
	})
}

func (c *worldController) worldTaskActive() bool {
	return c.worldTask.Active()
}

func (c *worldController) worldTaskSlot() *taskrun.Slot {
	return &c.worldTask
}

func (c *worldController) setWorldTaskState(refresh string, kind taskrun.Kind, label string) {
	c.worldRefresh = refresh
	c.worldTaskKind = kind
	c.worldTaskLabel = label
	c.syncWorldTaskSignals()
}

func (c *worldController) setWorldRefresh(refresh string) {
	c.worldRefresh = refresh
	if c.worldRefreshSig.Peek() != refresh {
		writeWorldSignal(c, &c.worldRefreshSig, refresh)
	}
}

func (c *worldController) syncWorldTaskSignals() {
	if c.worldRefreshSig.Peek() != c.worldRefresh {
		writeWorldSignal(c, &c.worldRefreshSig, c.worldRefresh)
	}
	active := c.worldTask.Active()
	if c.worldTaskActiveSig.Peek() != active {
		writeWorldSignal(c, &c.worldTaskActiveSig, active)
	}
}

func (c *worldController) setIngestActive(active bool) {
	if c.ingestActiveSig.Peek() == active {
		return
	}
	writeWorldSignal(c, &c.ingestActiveSig, active)
}

func (c *worldController) clearFilterCache() {
	c.invalidateWorld()
}

func (c *worldController) stopTasks() {
	c.ingestTask.Stop()
	c.setIngestActive(false)
	c.app.tasks.Cancel(taskrun.KindCharacterIngest, 0)
	c.worldTask.Stop()
	if c.worldTaskKind != "" {
		c.app.tasks.Cancel(c.worldTaskKind, 0)
	}
	c.worldTaskKind = ""
	c.worldTaskLabel = ""
	c.worldRefresh = ""
	c.syncWorldTaskSignals()
}

func (c *worldController) reset() {
	c.setWorldSection(worldSections[0])
	c.setWorldCharacter(0)
	c.setWorldEvent(0)
	c.setWorldWorldbook(0)
	c.newCharacterName = ""
	c.newEventTitle = ""
	c.newWorldbookTitle = ""
	if c.worldCharQuerySig.Peek() != "" {
		writeWorldSignal(c, &c.worldCharQuerySig, "")
	}
	c.worldCharSortByNew = false
	writeWorldSignal(c, &c.worldCharSortSig, false)
	writeWorldSignal(c, c.worldGroupOpen, false)
	writeWorldSignal(c, c.charLibraryOpen, false)
	if c.worldEventQuerySig.Peek() != "" {
		writeWorldSignal(c, &c.worldEventQuerySig, "")
	}
	if c.worldBookQuerySig.Peek() != "" {
		writeWorldSignal(c, &c.worldBookQuerySig, "")
	}
	c.worldKeysFor = ""
	c.worldKeysDraft = ""
	c.clearFilterCache()
	c.worldRefresh = ""
	c.worldTaskKind = ""
	c.worldTaskLabel = ""
	c.syncWorldTaskSignals()
	c.worldOverviewExpanded = false
}

// worldPage edits the book's world book: setting, characters, events,
// worldbook entries and style rules.
func (c *worldController) worldPage(id string) {
	ctx := ui.Current()
	s := c.app.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("正在打开世界…").Style(
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	secSig := c.worldSectionSignal()
	narrow := isNarrow() || c.app.pageWidth() < 760
	// The whole page inherits paper from the folio sheet, like 创作 and 阅读, so the
	// three desks read as one product without square corners bleeding over the sheet.
	ui.Column().Style(fillAreaStyle).Children(func() {
		c.worldHeader(s, narrow, id)
		c.worldSubHeader(narrow)
		content := ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
			ui.Row().Style(
				style.Grow(1),
				style.MinHeight(0),
				style.Width(c.app.contentWidth()),
				style.AlignSelf(style.Center),
				style.Align(style.Stretch),
			).Children(func() {
				ui.Dynamic(func() {
					c.worldRevSignal().Get()
					c.worldSectionBody(s, secSig.Get())
				})
			})
		})
		ui.Dynamic(func() {
			if c.worldTaskActiveSig.Get() {
				content.Disabled(true).DimDisabled(false)
			} else {
				content.Disabled(false)
			}
		})
	})
}

// validWorldSection keeps a section name that no longer exists, as the corpus
// tab after its move to settings, from leaving the page on an untabbed default.
func validWorldSection(section worldSection) bool {
	return slices.Contains(worldSections, section)
}

// worldSectionSignal tracks the selected world tab; route sync normalises the
// zero value to worldSections[0].
func (c *worldController) worldSectionSignal() *ui.Signal[worldSection] {
	return &c.worldSectionSig
}

// worldRevSignal is the revision shared by the world page panes after an edit
// that changes the entity list or the selected entity's detail.
func (c *worldController) worldRevSignal() *ui.Signal[uint64] { return &c.worldRev }

// invalidateWorld wakes the world page panes and the entity index without
// rebuilding the routed page or shell. Typing stays on bumpWorldIndexRev so a
// focused text field keeps its element while the list and heading follow it.
func (c *worldController) invalidateWorld() {
	if c.app.closed.Load() {
		return
	}
	rev := c.worldRevSignal()
	writeWorldSignal(c, rev, rev.Peek()+1)
	index := c.worldIndexSignal()
	writeWorldSignal(c, index, index.Peek()+1)
}

func (c *worldController) setWorldSection(section worldSection) {
	sig := c.worldSectionSignal()
	if !validWorldSection(section) || sig.Peek() == section {
		return
	}
	writeWorldSignal(c, sig, section)
}

func (c *worldController) worldCharacterSignal() *ui.Signal[int] { return &c.worldCharacterSig }

func (c *worldController) setWorldCharacter(index int) {
	if c.worldCharacterSig.Peek() != index {
		writeWorldSignal(c, &c.worldCharacterSig, index)
	}
}

func (c *worldController) worldEventSignal() *ui.Signal[int] { return &c.worldEventSig }

func (c *worldController) setWorldEvent(index int) {
	if c.worldEventSig.Peek() != index {
		writeWorldSignal(c, &c.worldEventSig, index)
	}
}

func (c *worldController) worldWorldbookSignal() *ui.Signal[int] { return &c.worldWorldbookSig }

func (c *worldController) setWorldWorldbook(index int) {
	if c.worldWorldbookSig.Peek() != index {
		writeWorldSignal(c, &c.worldWorldbookSig, index)
	}
}

// worldSectionBody renders the section the tabs chose with a keyed spring swap.
func (c *worldController) worldSectionBody(s *Session, section worldSection) {
	ui.Column().Key("world-tab:"+string(section)).Style(
		style.Grow(1),
		style.Height(style.Fill),
		style.MinHeight(0),
		motionTabSwap,
	).Children(func() {
		switch section {
		case "人物卡":
			c.worldCharacters(s)
		case "事件卡":
			c.worldEvents(s)
		case "世界书":
			c.worldEntries(s)
		case "模板与规则":
			c.worldStyle(s)
		default:
			c.worldSetting(s)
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
func (c *worldController) worldDetailStyle() style.Attr {
	return style.Of(
		style.Padding(Space3, Space3, Space6, Space3),
		style.Gap(Space5),
		style.Width(c.app.detailWidth()),
	)
}

func (c *worldController) worldHeader(s *Session, narrow bool, id string) {
	meta := ""
	if !narrow {
		meta = s.Project.Title
	}
	// The title bar and the section tabs form one header group; the hairline
	// sits under the tab strip instead of between the two rows.
	workbenchBarRow(func() {
		c.app.workbenchHeading("世界", meta)
		workbenchActions(func() {
			ui.Show(func() bool {
				return c.worldTaskActiveSig.Get()
			}, func() {
				quietButton("停止").OnClick(func() {
					c.cancelWorldRefresh()
				})
			})
			quietButton("返回创作").OnClick(func() {
				s.SaveNow(c.app)
				c.app.goBack(routeWrite(id))
			})
			ui.Dynamic(func() {
				active := c.worldTaskActiveSig.Get()
				primaryButtonHeight("保存", ControlHeight).Disabled(active).OnClick(func() {
					s.SaveNow(c.app)
					c.app.Toast("世界书已保存")
				})
			})
		})
	})
}

// worldSubHeader holds the section tabs and refresh status in the same centered
// band as the page content, below the full-width workbench header.
func (c *worldController) worldSubHeader(narrow bool) {
	ctx := ui.Current()
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(Space2, Space6, 0, Space6)).Children(func() {
			c.worldTabs(narrow)
		})
		divider()
		ui.Show(func() bool {
			return c.worldTaskActiveSig.Get()
		}, func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(Space2, Space6, 0, Space6),
				style.Gap(Space1),
			).Children(func() {
				ui.Show(func() bool {
					return c.worldRefreshSig.Get() != ""
				}, func() {
					ui.Text(func() string {
						return c.worldRefreshSig.Get()
					}).Style(
						style.FontSize(TypeCaptionSize),
						style.LineHeight(TypeCaptionLine),
						style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
						style.MaxLines(2),
					)
				})
				skeletonBar().Style(style.Width(240))
			})
		})
	})
}

func (c *worldController) worldTabs(narrow bool) {
	size := TypeUISize
	if narrow {
		size = TypeSmallSize
	}
	secSig := c.worldSectionSignal()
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
				c.setWorldSection(section)
			})
		})
	})
}

func (c *worldController) clampSignalIndex(sig *ui.Signal[int], length int) {
	current := sig.Peek()
	index := current
	if index < 0 || index >= length {
		index = 0
	}
	if index != current {
		writeWorldSignal(c, sig, index)
	}
}

func (c *worldController) syncWorldKeys(entry models.WorldbookEntry) {
	c.worldKeysFor = entry.ID
	c.worldKeysDraft = strings.Join(entry.Keys, "，")
}
