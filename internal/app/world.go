package app

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/worldview"
	"frthink/internal/core/distill"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
	"frthink/internal/kit"
)

type worldSection = worldview.Section

var worldSections = worldview.Sections

// worldController holds the world book page's section selection, entity drafts,
// cached filters and background refresh tasks.
type worldController struct {
	app                *worldPort
	worldSectionMemo   *ui.Memo[worldSection]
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
	quickStore            *runtime.QuickDistillStore
	quickRequestCount     int
	quickStageLabel       string
	quickDraft            *distill.QuickSynthesisDraft
	heavyDistill          *heavyDistillState
	heavyJobID            string
	heavyJobState         string
}

type worldPort struct {
	*appLifecycleState
	*appSessionState
	*settingsService
	ws            *workspace.Service
	ai            *runtime.ProviderRuntime
	confirm       *confirmController
	fileDialog    *fileDialogController
	pcCoreCtrl    *pcCoreController
	providerCtrl  *providersController
	roleplay      *roleplayController
	rules         *rulesController
	settingsCtrl  *settingsController
	sharedSources *sharedSourcesController
	writer        *writerController
	fnError       func(string)
	fnToast       func(string)
	fnGoBack      func(string)
	fnSwitch      func(string)
	fnDiagnostic  func(models.DiagnosticEvent)
	fnReady       func(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
	fnSchedule    func()
	fnInvalidate  func()
	fnReplaceProj func(models.Project)
	fnContent     func() float32
	fnDetail      func() float32
	fnIndex       func() float32
	fnPage        func() float32
	fnUIFont      func() string
}

func (p *worldPort) Error(text string) { p.fnError(text) }

func (p *worldPort) Toast(text string) { p.fnToast(text) }

func (p *worldPort) goBack(fallback string) { p.fnGoBack(fallback) }

func (p *worldPort) switchPage(path string) { p.fnSwitch(path) }

func (p *worldPort) recordDiagnostic(ev models.DiagnosticEvent) { p.fnDiagnostic(ev) }

func (p *worldPort) invalidateSidebar() { p.fnInvalidate() }

func (p *worldPort) replaceProject(project models.Project) { p.fnReplaceProj(project) }

func (p *worldPort) Workspace() *workspace.Service { return p.ws }

func (p *worldPort) readyProvider(provider *models.ProviderSetting) (*models.ProviderSetting, string, bool) {
	return p.fnReady(provider)
}

func (p *worldPort) scheduleSettingsSave() { p.fnSchedule() }

func (p *worldPort) contentWidth() float32 { return p.fnContent() }

func (p *worldPort) detailWidth() float32 { return p.fnDetail() }

func (p *worldPort) indexWidth() float32 { return p.fnIndex() }

func (p *worldPort) pageWidth() float32 { return p.fnPage() }

func (p *worldPort) uiFontFamily() string { return p.fnUIFont() }

func newWorldController(a *worldPort) *worldController {
	quickDir := ""
	if a.ws != nil && a.ws.Root() != "" {
		quickDir = filepath.Join(a.ws.Root(), "quick-distillation")
	}
	c := &worldController{
		app:              a,
		worldSectionMemo: ui.NewMemo(func() worldSection { return worldSections[0] }),
		worldGroupOpen:   ui.NewSignal(false),
		charLibraryOpen:  ui.NewSignal(false),
		quickStore:       runtime.NewQuickDistillStore(quickDir),
	}
	c.worldIndexMemo = ui.NewMemoFunc(func() []int {
		_ = c.worldIndexRev.Get()
		_ = c.worldRev.Get()
		var kind worldEntityKind
		var queryText string
		sortByNew := false
		switch c.worldSectionMemo.Get() {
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
	c.app.postSignal(func() {
		sig.Set(v)
	})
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
	c.invalidateWorld()
	c.worldRefresh = ""
	c.worldTaskKind = ""
	c.worldTaskLabel = ""
	c.syncWorldTaskSignals()
	c.worldOverviewExpanded = false
}

// worldPage edits the book's world book: setting, characters, events,
// worldbook entries and style rules.
func (c *worldController) worldPage(id string) {
	s := c.app.session
	if s == nil || s.Project.ID != id {
		worldview.LoadingState()
		return
	}
	narrow := isNarrow() || c.app.pageWidth() < 760
	worldview.Render(worldview.Props{
		UIFont:       c.app.uiFontFamily(),
		ProjectTitle: s.Project.Title,
		Narrow:       narrow,
		ContentWidth: c.app.contentWidth(),
		Section:      c.worldSectionSignal(),
		Sections:     worldSections,
		Rev:          c.worldRevSignal(),
		TaskActive:   &c.worldTaskActiveSig,
		RefreshText:  &c.worldRefreshSig,
		OnStop:       c.cancelWorldRefresh,
		OnBack: func() {
			s.SaveNow(c.app)
			c.app.goBack(routeWrite(id))
		},
		OnSave: func() {
			s.SaveNow(c.app)
			c.app.Toast("世界书已保存")
		},
		OnSelectSection: c.setWorldSection,
		Body: func(section worldSection) {
			c.worldSectionBody(s, section)
		},
	})
	if review := c.heavyReviewProps(s); review != nil {
		worldview.RenderHeavyReview(*review)
	}
}

func (c *worldController) worldSectionSignal() *ui.Memo[worldSection] {
	return c.worldSectionMemo
}

func (c *worldController) worldRevSignal() *ui.Signal[uint64] {
	return &c.worldRev
}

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
	memo := c.worldSectionSignal()
	if !worldview.ValidSection(section) || memo.Peek() == section {
		return
	}
	c.app.postSignal(func() {
		memo.Set(section)
	})
}

func (c *worldController) worldCharacterSignal() *ui.Signal[int] {
	return &c.worldCharacterSig
}

func (c *worldController) setWorldCharacter(index int) {
	if c.worldCharacterSig.Peek() != index {
		writeWorldSignal(c, &c.worldCharacterSig, index)
	}
}

func (c *worldController) worldEventSignal() *ui.Signal[int] {
	return &c.worldEventSig
}

func (c *worldController) setWorldEvent(index int) {
	if c.worldEventSig.Peek() != index {
		writeWorldSignal(c, &c.worldEventSig, index)
	}
}

func (c *worldController) worldWorldbookSignal() *ui.Signal[int] {
	return &c.worldWorldbookSig
}

func (c *worldController) setWorldWorldbook(index int) {
	if c.worldWorldbookSig.Peek() != index {
		writeWorldSignal(c, &c.worldWorldbookSig, index)
	}
}

func (c *worldController) worldCharQuerySignal() *ui.Signal[string] {
	return &c.worldCharQuerySig
}

func (c *worldController) worldEventQuerySignal() *ui.Signal[string] {
	return &c.worldEventQuerySig
}

func (c *worldController) worldBookQuerySignal() *ui.Signal[string] {
	return &c.worldBookQuerySig
}

func (c *worldController) worldIndexSignal() *ui.Signal[uint64] {
	return &c.worldIndexRev
}

func (c *worldController) bumpWorldIndexRev() {
	c.worldIndexRev.Set(c.worldIndexRev.Peek() + 1)
}

func (c *worldController) worldIndexTitle(value func() string) func() string {
	return func() string {
		c.worldIndexRev.Get()
		return value()
	}
}

func (c *worldController) worldSectionBody(s *Session, section worldSection) {
	switch section {
	case "人物卡":
		c.worldCharacters(s)
	case "事件卡":
		c.worldEvents(s)
	case "世界书":
		c.worldEntries(s)
	case "模板与规则":
		c.worldStyle(s)
	case "历史版本":
		c.worldHistory(s)
	default:
		c.worldSetting(s)
	}
}

func (c *worldController) worldSetting(s *Session) {
	shared := c.app.sharedSources
	sharedRows := make([]worldview.SharedSourceRow, 0, len(shared.docs))
	for i := range shared.docs {
		doc := &shared.docs[i]
		sharedRows = append(sharedRows, worldview.SharedSourceRow{
			ID:        doc.ID,
			Name:      doc.Name,
			Linked:    slices.Contains(s.Payload.SharedSourceIDs, doc.ID),
			RuneCount: shared.runeCount(doc),
		})
	}
	worldview.SettingSection(worldview.SettingProps{
		World:               &s.Payload.World,
		AssistantSupplement: &s.Payload.AssistantSupplement,
		WordCount:           s.WordCount,
		Wide:                !isNarrow() && c.app.pageWidth() >= 820,
		ContentWidth:        c.app.contentWidth(),
		OverviewExpanded:    c.worldOverviewExpanded,
		TaskActive:          &c.worldTaskActiveSig,
		LocalSources:        s.Payload.LocalSourceDocuments,
		SharedSources:       sharedRows,
		DefaultRangeRunes:   defaultSourceRangeRunes,
		LoadRangeDraft: func(doc *models.LocalSourceDocument) worldview.RangeDraft {
			if c.app.writer.rangeDrafts == nil {
				c.app.writer.rangeDrafts = map[string]rangeDraft{}
			}
			curStart := max(0, doc.PromptStartCodePoint)
			curEnd := max(0, doc.PromptEndCodePoint)
			draft, ok := c.app.writer.rangeDrafts[doc.ID]
			if !ok {
				draft = rangeDraft{
					start:       strconv.Itoa(curStart),
					end:         strconv.Itoa(curEnd),
					syncedStart: curStart,
					syncedEnd:   curEnd,
				}
			} else {
				if draft.syncedStart != curStart {
					draft.start = strconv.Itoa(curStart)
					draft.syncedStart = curStart
				}
				if draft.syncedEnd != curEnd {
					draft.end = strconv.Itoa(curEnd)
					draft.syncedEnd = curEnd
				}
			}
			return worldview.RangeDraft{
				Start: draft.start, End: draft.end,
				SyncedStart: draft.syncedStart, SyncedEnd: draft.syncedEnd,
			}
		},
		SaveRangeDraft: func(docID string, draft worldview.RangeDraft) {
			if c.app.writer.rangeDrafts == nil {
				c.app.writer.rangeDrafts = map[string]rangeDraft{}
			}
			c.app.writer.rangeDrafts[docID] = rangeDraft{
				start: draft.Start, end: draft.End,
				syncedStart: draft.SyncedStart, syncedEnd: draft.SyncedEnd,
			}
		},
		OnChange:       func() { s.scheduleSave(c.app) },
		OnRefresh:      func() { c.startWorldRefresh(s) },
		OnHeavyDistill: func() { c.app.pcCoreCtrl.startHeavyDistillation(s) },
		OnOpenRoleplay: func() { c.app.switchPage(routeRoleplay(s.Project.ID)) },
		OnToggleOverview: func() {
			c.worldOverviewExpanded = !c.worldOverviewExpanded
			c.invalidateWorld()
		},
		OnImportLocal:  func() { c.importLocalSource(s) },
		OnImportShared: func() { shared.importFile(s) },
		OnPromoteLocal: func(index int) {
			shared.promoteLocal(s, index)
			c.invalidateWorld()
		},
		OnRemoveLocal: func(index int, docID string) {
			delete(c.app.writer.rangeDrafts, docID)
			s.Payload.LocalSourceDocuments = slices.Delete(s.Payload.LocalSourceDocuments, index, index+1)
			s.scheduleSave(c.app)
			c.invalidateWorld()
		},
		OnLocalChanged: func() {
			s.scheduleSave(c.app)
			c.invalidateWorld()
		},
		OnManageShared: func() { c.app.switchPage("/universe") },
		OnToggleSharedLink: func(id string, linked bool) {
			shared.link(s, id, linked)
			c.invalidateWorld()
		},
		OnEditShared:          func(id string) { shared.openModal(shared.byID(id)) },
		HeavyPresetKey:        c.heavyDistillState().presetKey,
		HeavyMaxCharacters:    c.heavyDistillState().maxCharacters,
		HeavyJobID:            c.heavyJobID,
		HeavyJobState:         c.heavyJobState,
		OnPauseHeavy:          func() { c.controlHeavyJob("pause") },
		OnResumeHeavy:         func() { c.controlHeavyJob("resume") },
		OnDeleteHeavyJob:      func() { c.controlHeavyJob("delete") },
		OnSelectHeavyPreset:   func(key string) { c.heavyDistillState().presetKey = key; c.invalidateWorld() },
		OnSelectHeavyMaxChars: func(limit int) { c.heavyDistillState().maxCharacters = limit; c.invalidateWorld() },
		DistillV2: &worldview.DistillV2Props{
			DistillInstruction: &s.Payload.World.DistillInstruction,
			Facts:              s.Payload.World.EvidenceFacts,
			RequestCount:       c.quickRequestCount,
			MaxRequests:        distill.MaxQuickRequests,
			StageLabel:         c.quickStageLabel,
			HasCheckpoint:      c.quickStore.HasQuickDistill(quickDistillTaskID(s)),
			TaskActive:         &c.worldTaskActiveSig,
			OnChange:           func() { s.scheduleSave(c.app) },
			OnRunQuick:         func() { c.app.pcCoreCtrl.startQuickDistillation(s) },
			OnVerifyFacts:      func() { c.app.pcCoreCtrl.verifyWorldEvidence(s) },
			OnApplyVerified: func() {
				s.Payload.PushWorldVersion("快速蒸馏应用前")
				verified := make([]models.WorldEvidenceFact, 0, len(s.Payload.World.EvidenceFacts))
				for _, f := range s.Payload.World.EvidenceFacts {
					if f.Verified {
						verified = append(verified, f)
					}
				}
				s.Payload.World.EvidenceFacts = verified
				if c.quickDraft != nil {
					if len(c.quickDraft.Characters) > 0 {
						models.MergeWorldRefresh(&s.Payload.World, models.WorldRefreshPayload{
							Characters: c.quickDraft.Characters,
						})
					}
					for _, evTitle := range c.quickDraft.Events {
						title := strings.TrimSpace(evTitle)
						if title != "" && !slices.ContainsFunc(s.Payload.World.Events, func(e models.EventCard) bool { return strings.TrimSpace(e.Title) == title }) {
							s.Payload.World.Events = append(s.Payload.World.Events, models.NewEventCard(title))
						}
					}
					if notes := strings.TrimSpace(c.quickDraft.ImitationNotes); notes != "" {
						s.Payload.World.StyleTemplate = models.AppendWorldText(s.Payload.World.StyleTemplate, notes)
					}
					c.quickDraft = nil
				}
				s.SaveNow(c.app)
				c.app.Toast("已应用 " + strconv.Itoa(len(verified)) + " 条已核验证据事实")
				c.invalidateWorld()
			},
		},
	})
}

func (c *worldController) worldStyle(s *Session) {
	ui.Dynamic(func() {
		c.app.rules.revSignal().Get()
		worldview.StyleSection(worldview.StyleProps{
			World:            &s.Payload.World,
			Wide:             !isNarrow() && c.app.pageWidth() >= 820,
			ContentWidth:     c.app.contentWidth(),
			RulesActive:      c.app.rules.task.Active(),
			RulesStatus:      c.app.rules.status,
			TaskActive:       &c.worldTaskActiveSig,
			OnStopRules:      c.app.rules.stopUpdate,
			OnUpdateRules:    func() { c.app.rules.startUpdate(s, nil, false) },
			OnRefreshFromDoc: func() { c.startMaterialExtract(s, workflow.MaterialExtractImitation) },
			OnChange:         func() { s.scheduleSave(c.app) },
		})
	})
}

func (c *worldController) worldEvents(s *Session) {
	world := &s.Payload.World
	selSig := c.worldEventSignal()
	c.clampSignalIndex(selSig, len(world.Events))
	narrow := isNarrow() || c.app.pageWidth() < 760
	worldview.SplitPane(narrow).Children(func() {
		c.renderWorldEntityIndex(s, worldEntityPaneSpec{
			title: "事件卡", hint: "事件会按顺序接进大纲。", searchHint: "搜索事件或人物",
			createPlaceholder: "新事件标题", createAction: "新建事件", createFallback: "新事件",
			draft:       &c.newEventTitle,
			querySig:    c.worldEventQuerySignal(),
			selectedSig: selSig, setSelected: c.setWorldEvent,
			item: func(i int) (string, string, string) {
				ev := world.Events[i]
				return ev.ID, ev.Title, ev.Scene
			},
			onCreate: func(name string) {
				world.Events = append(world.Events, models.NewEventCard(name))
				c.setWorldEvent(len(world.Events) - 1)
			},
			extraAction: func() {
				kit.TextAction("从正文归纳").OnClick(func() {
					c.startMaterialExtract(s, workflow.MaterialExtractPlot)
				})
			},
		})
		worldview.DetailPane(selSig, c.worldRevSignal(), c.app.detailWidth(), func(index int) {
			if index < 0 || index >= len(world.Events) {
				worldview.EmptyState(kit.IconSpark, "尚未选择事件卡", "在左侧输入标题新建事件，或使用重型蒸馏从正文抽取。", "重型蒸馏", func() {
					c.app.pcCoreCtrl.startHeavyDistillation(s)
				})
				return
			}
			ev := &world.Events[index]
			worldview.EventDetail(worldview.EventDetailProps{
				Event:      ev,
				TitleValue: c.worldIndexTitle(func() string { return ev.Title }),
				OnChange:   func() { s.scheduleSave(c.app) },
				OnRename: func() {
					s.scheduleSave(c.app)
					c.bumpWorldIndexRev()
				},
				OnExtractFromDoc: func() {
					c.startMaterialExtract(s, workflow.MaterialExtractPlot)
				},
				OnDelete: func() {
					id := ev.ID
					c.app.confirm.confirmDelete("删除事件「"+ev.Title+"」？", func() {
						var removed bool
						world.Events, removed = removeByID(world.Events, id, func(e models.EventCard) string { return e.ID })
						if removed {
							c.setWorldEvent(0)
							s.scheduleSave(c.app)
						}
						c.invalidateWorld()
					})
				},
			})
		})
	})
}

func (c *worldController) worldEntries(s *Session) {
	world := &s.Payload.World
	selSig := c.worldWorldbookSignal()
	c.clampSignalIndex(selSig, len(world.WorldbookEntries))
	narrow := isNarrow() || c.app.pageWidth() < 760
	worldview.SplitPane(narrow).Children(func() {
		c.renderWorldEntityIndex(s, worldEntityPaneSpec{
			title: "世界书", hint: "常驻条目每轮带上，关键词条目在正文出现时触发。",
			searchHint:        "搜索世界书",
			createPlaceholder: "新条目标题", createAction: "新建条目", createFallback: "新条目",
			draft:       &c.newWorldbookTitle,
			querySig:    c.worldBookQuerySignal(),
			selectedSig: selSig, setSelected: c.setWorldWorldbook,
			item: func(i int) (string, string, string) {
				entry := world.WorldbookEntries[i]
				return entry.ID, entry.Title, entry.Body + "\n" + strings.Join(entry.Keys, " ")
			},
			onCreate: func(title string) {
				world.WorldbookEntries = append(world.WorldbookEntries, models.WorldbookEntry{
					ID: models.NewID(), Title: title, Enabled: true, UpdatedAt: models.Now(),
				})
				c.setWorldWorldbook(len(world.WorldbookEntries) - 1)
				c.syncWorldKeys(world.WorldbookEntries[c.worldWorldbookSignal().Peek()])
			},
			onSelect: func(index int) {
				if index >= 0 && index < len(world.WorldbookEntries) {
					c.syncWorldKeys(world.WorldbookEntries[index])
				}
			},
		})
		worldview.DetailPane(selSig, c.worldRevSignal(), c.app.detailWidth(), func(index int) {
			if index < 0 || index >= len(world.WorldbookEntries) {
				worldview.EmptyState(kit.IconBookPages, "尚未选择世界书条目", "在左侧输入标题新建条目，记录可跨场景复用的设定。", "", nil)
				return
			}
			entry := &world.WorldbookEntries[index]
			if c.worldKeysFor != entry.ID {
				c.syncWorldKeys(*entry)
			}
			worldview.EntryDetail(worldview.EntryDetailProps{
				Entry:      entry,
				KeysDraft:  &c.worldKeysDraft,
				Characters: s.Payload.World.Characters,
				Locations:  c.roleplayTriggerLocations(s),
				TitleValue: c.worldIndexTitle(func() string { return entry.Title }),
				OnChange:   func() { s.scheduleSave(c.app) },
				OnRename: func() {
					s.scheduleSave(c.app)
					c.bumpWorldIndexRev()
				},
				OnChanged: func() {
					s.scheduleSave(c.app)
					c.invalidateWorld()
				},
				OnDelete: func() {
					id := entry.ID
					c.app.confirm.confirmDelete("删除条目「"+entry.Title+"」？", func() {
						var removed bool
						world.WorldbookEntries, removed = removeByID(world.WorldbookEntries, id, func(e models.WorldbookEntry) string { return e.ID })
						if removed {
							c.setWorldWorldbook(0)
							s.scheduleSave(c.app)
						}
						c.invalidateWorld()
					})
				},
			})
		})
	})
}

func (c *worldController) importLocalSource(s *Session) {
	c.app.fileDialog.showOpenFile("导入本地参考资料", []string{"txt", "md", "markdown"}, func(path string) {
		data, err := readFileWithin(path, maxImportTextBytes, "本地资料")
		if err != nil {
			c.app.Error(err.Error())
			return
		}
		decoded, err := models.DecodeTextFile(data)
		if err != nil {
			c.app.Error("解码本地资料失败：" + err.Error())
			return
		}
		text := strings.TrimSpace(decoded)
		if text == "" {
			c.app.Toast("所选文件为空")
			return
		}
		name := filepath.Base(path)
		doc := models.LocalSourceDocument{
			ID:                   models.NewID(),
			Name:                 name,
			MediaType:            "text/plain",
			Content:              text,
			EnabledForPrompt:     true,
			SendWholeSource:      true,
			PromptStartCodePoint: -1,
			PromptEndCodePoint:   -1,
			ImportedAt:           models.Now().UnixMilli(),
		}
		s.Payload.LocalSourceDocuments = append(s.Payload.LocalSourceDocuments, doc)
		s.scheduleSave(c.app)
		c.app.Toast("已挂载本地资料：" + name)
		c.invalidateWorld()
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
