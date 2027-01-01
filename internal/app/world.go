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
	"frthink/internal/engine/runtime"
)

type worldSection = worldview.Section

var worldSections = worldview.Sections

// worldController holds the world book page's section selection, entity drafts,
// cached filters and background refresh tasks.
type worldController struct {
	app                 *worldPort
	worldSectionMemo    *ui.Memo[worldSection]
	worldCharacterSig   ui.Signal[int]
	worldEventSig       ui.Signal[int]
	worldWorldbookSig   ui.Signal[int]
	newCharacterName    string
	newEventTitle       string
	newWorldbookTitle   string
	worldCharQuerySig   ui.Signal[string]
	worldCharSortByNew  bool
	worldCharSortSig    ui.Signal[bool]
	worldGroupOpen      *ui.Signal[bool]
	charLibraryOpen     *ui.Signal[bool]
	worldEventQuerySig  ui.Signal[string]
	worldBookQuerySig   ui.Signal[string]
	worldKeysFor        string
	worldKeysDraft      string
	worldIndexMemo      *ui.Memo[[]int]
	worldCharacterTitle *ui.Memo[string]
	worldEventTitle     *ui.Memo[string]
	worldWorldbookTitle *ui.Memo[string]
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
	*appRuntime
	worldActions
	confirm       *confirmController
	fileDialog    *fileDialogController
	pcCoreCtrl    *pcCoreController
	providerCtrl  *providersController
	roleplay      *roleplayController
	rules         *rulesController
	settingsCtrl  *settingsController
	sharedSources *sharedSourcesController
	writer        *writerController
}

type worldActions interface {
	commonUIActions
}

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
	c.worldCharacterTitle = worldEntityTitleMemo(c, &c.worldCharacterSig, worldEntityCharacters)
	c.worldEventTitle = worldEntityTitleMemo(c, &c.worldEventSig, worldEntityEvents)
	c.worldWorldbookTitle = worldEntityTitleMemo(c, &c.worldWorldbookSig, worldEntityWorldbook)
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
	c.SelectSection(worldSections[0])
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
		UIFont:       c.app.uiFontSignal(),
		ProjectTitle: s.Project.Title,
		Narrow:       narrow,
		ContentWidth: c.app.contentWidth(),
		Section:      c.worldSectionSignal(),
		Sections:     worldSections,
		Rev:          c.worldRevSignal(),
		TaskActive:   &c.worldTaskActiveSig,
		RefreshText:  &c.worldRefreshSig,
		Actions:      c,
	})
	if review := c.heavyReviewProps(s); review != nil {
		worldview.RenderHeavyReview(*review)
	}
}

func (c *worldController) BackToWrite() {
	s := c.app.session
	if s == nil {
		return
	}
	s.SaveNow(c.app)
	c.app.goBack(routeWrite(s.Project.ID))
}

func (c *worldController) SaveWorld() {
	s := c.app.session
	if s == nil {
		return
	}
	s.SaveNow(c.app)
	c.app.Toast("世界书已保存")
}

func (c *worldController) Change() {
	if s := c.app.session; s != nil {
		s.scheduleSave(c.app)
	}
}

func (c *worldController) Changed() {
	c.Change()
	c.invalidateWorld()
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

func (c *worldController) SelectSection(section worldSection) {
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

func (c *worldController) RenderSection(section worldSection) {
	s := c.app.session
	if s == nil {
		return
	}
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
	hd := c.heavyDistillState()
	worldview.SettingSection(worldview.SettingProps{
		World:               &s.Payload.World,
		AssistantSupplement: &s.Payload.AssistantSupplement,
		WordCount:           s.WordCount,
		Wide:                !isNarrow() && c.app.pageWidth() >= 820,
		ContentWidth:        c.app.contentWidth(),
		OverviewExpanded:    c.worldOverviewExpanded,
		TaskActive:          &c.worldTaskActiveSig,
		LocalDocs:           s.Payload.LocalSourceDocuments,
		SharedRows:          c.sharedSourceRows(s),
		DefaultRangeRunes:   defaultSourceRangeRunes,
		Actions:             c,
		LocalActions:        c,
		SharedActions:       c,
		HeavyPresetKey:      hd.presetKey,
		HeavyMaxCharacters:  hd.maxCharacters,
		HeavyJobID:          c.heavyJobID,
		HeavyJobState:       c.heavyJobState,
		HeavyActions:        c,
		DistillV2: &worldview.DistillV2Props{
			DistillInstruction: &s.Payload.World.DistillInstruction,
			Facts:              s.Payload.World.EvidenceFacts,
			RequestCount:       c.quickRequestCount,
			MaxRequests:        distill.MaxQuickRequests,
			StageLabel:         c.quickStageLabel,
			HasCheckpoint:      c.quickStore.HasQuickDistill(quickDistillTaskID(s)),
			TaskActive:         &c.worldTaskActiveSig,
			Actions:            c,
		},
	})
}

func (c *worldController) sharedSourceRows(s *Session) []worldview.SharedSourceRow {
	shared := c.app.sharedSources
	rows := make([]worldview.SharedSourceRow, 0, len(shared.docs))
	for i := range shared.docs {
		doc := &shared.docs[i]
		rows = append(rows, worldview.SharedSourceRow{
			ID:        doc.ID,
			Name:      doc.Name,
			Linked:    slices.Contains(s.Payload.SharedSourceIDs, doc.ID),
			RuneCount: shared.runeCount(doc),
		})
	}
	return rows
}

func (c *worldController) LoadRangeDraft(doc *models.LocalSourceDocument) worldview.RangeDraft {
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
}

func (c *worldController) SaveRangeDraft(docID string, draft worldview.RangeDraft) {
	if c.app.writer.rangeDrafts == nil {
		c.app.writer.rangeDrafts = map[string]rangeDraft{}
	}
	c.app.writer.rangeDrafts[docID] = rangeDraft{
		start: draft.Start, end: draft.End,
		syncedStart: draft.SyncedStart, syncedEnd: draft.SyncedEnd,
	}
}

func (c *worldController) StartHeavyDistill() {
	if s := c.app.session; s != nil {
		c.app.pcCoreCtrl.startHeavyDistillation(s)
	}
}

func (c *worldController) OpenRoleplay() {
	if s := c.app.session; s != nil {
		c.app.switchPage(routeRoleplay(s.Project.ID))
	}
}

func (c *worldController) ToggleOverview() {
	c.worldOverviewExpanded = !c.worldOverviewExpanded
	c.invalidateWorld()
}

func (c *worldController) PromoteLocal(index int) {
	s := c.app.session
	if s == nil {
		return
	}
	c.app.sharedSources.promoteLocal(s, index)
	c.invalidateWorld()
}

func (c *worldController) RemoveLocal(index int, docID string) {
	s := c.app.session
	if s == nil {
		return
	}
	delete(c.app.writer.rangeDrafts, docID)
	s.Payload.LocalSourceDocuments = slices.Delete(s.Payload.LocalSourceDocuments, index, index+1)
	s.scheduleSave(c.app)
	c.invalidateWorld()
}

func (c *worldController) ImportShared() {
	if s := c.app.session; s != nil {
		c.app.sharedSources.importFile(s)
	}
}

func (c *worldController) ManageShared() {
	c.app.switchPage("/universe")
}

func (c *worldController) ToggleSharedLink(id string, linked bool) {
	s := c.app.session
	if s == nil {
		return
	}
	c.app.sharedSources.link(s, id, linked)
	c.invalidateWorld()
}

func (c *worldController) EditShared(id string) {
	shared := c.app.sharedSources
	shared.openModal(shared.byID(id))
}

func (c *worldController) PauseHeavyJob() {
	c.controlHeavyJob("pause")
}

func (c *worldController) ResumeHeavyJob() {
	c.controlHeavyJob("resume")
}

func (c *worldController) DeleteHeavyJob() {
	c.controlHeavyJob("delete")
}

func (c *worldController) SelectHeavyPreset(key string) {
	c.heavyDistillState().presetKey = key
	c.invalidateWorld()
}

func (c *worldController) SelectHeavyMaxChars(limit int) {
	c.heavyDistillState().maxCharacters = limit
	c.invalidateWorld()
}

func (c *worldController) RunQuickDistill() {
	if s := c.app.session; s != nil {
		c.app.pcCoreCtrl.startQuickDistillation(s)
	}
}

func (c *worldController) VerifyEvidenceFacts() {
	if s := c.app.session; s != nil {
		c.app.pcCoreCtrl.verifyWorldEvidence(s)
	}
}

func (c *worldController) ApplyVerifiedFacts() {
	s := c.app.session
	if s == nil {
		return
	}
	s.Payload.PushWorldVersion("快速蒸馏应用前")
	verified := verifiedWorldFacts(s.Payload.World.EvidenceFacts)
	s.Payload.World.EvidenceFacts = verified
	if c.quickDraft != nil {
		c.mergeQuickDraft(&s.Payload.World)
		c.quickDraft = nil
	}
	s.SaveNow(c.app)
	c.app.Toast("已应用 " + strconv.Itoa(len(verified)) + " 条已核验证据事实")
	c.invalidateWorld()
}

func verifiedWorldFacts(facts []models.WorldEvidenceFact) []models.WorldEvidenceFact {
	verified := make([]models.WorldEvidenceFact, 0, len(facts))
	for _, fact := range facts {
		if fact.Verified {
			verified = append(verified, fact)
		}
	}
	return verified
}

func (c *worldController) mergeQuickDraft(world *models.WorldBook) {
	draft := c.quickDraft
	if len(draft.Characters) > 0 {
		models.MergeWorldRefresh(world, models.WorldRefreshPayload{Characters: draft.Characters})
	}
	for _, rawTitle := range draft.Events {
		title := strings.TrimSpace(rawTitle)
		if title == "" || slices.ContainsFunc(world.Events, func(event models.EventCard) bool {
			return strings.TrimSpace(event.Title) == title
		}) {
			continue
		}
		world.Events = append(world.Events, models.NewEventCard(title))
	}
	if notes := strings.TrimSpace(draft.ImitationNotes); notes != "" {
		world.StyleTemplate = models.AppendWorldText(world.StyleTemplate, notes)
	}
}

func (c *worldController) worldStyle(s *Session) {
	ui.Dynamic(func() {
		c.app.rules.revSignal().Get()
		worldview.StyleSection(worldview.StyleProps{
			World:        &s.Payload.World,
			Wide:         !isNarrow() && c.app.pageWidth() >= 820,
			ContentWidth: c.app.contentWidth(),
			RulesActive:  c.app.rules.task.Active(),
			RulesStatus:  c.app.rules.status,
			TaskActive:   &c.worldTaskActiveSig,
			Actions:      c,
		})
	})
}

func (c *worldController) StopRules() {
	c.app.rules.stopUpdate()
}

func (c *worldController) UpdateRules() {
	if s := c.app.session; s != nil {
		c.app.rules.startUpdate(s, nil, false)
	}
}

func (c *worldController) ImportLocal() {
	s := c.app.session
	if s == nil {
		return
	}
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
