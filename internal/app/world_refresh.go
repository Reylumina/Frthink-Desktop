package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"frthink/internal/app/worldview"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
)

// RefreshWorld sends the manuscript to the active provider in overlapping
// chunks. The source hash and saved offset decide whether to resume; cards and
// prose merge append-only so a later chunk cannot overwrite earlier facts.
func (c *worldController) RefreshWorld() {
	s := c.app.session
	if s == nil || c.worldTask.Active() {
		return
	}
	settings := c.app.settings.Clone()
	provider, _, ok := c.app.readyProvider(settings.ActiveProvider())
	if !ok {
		return
	}
	world := s.Payload.World
	baseline := models.SnapshotWorldRefreshBaseline(world)
	world = world.Clone()
	model := cmp.Or(strings.TrimSpace(settings.ResolveModel(models.ModelRoleWorld)), provider.ResolvedModel())
	worldBuildInstruction := settings.WorldBuildInstruction
	chunkRunes, overlapRunes, err := c.worldRefreshWindow(model, world.Characters, world.StyleTemplate, worldBuildInstruction)
	if err != nil {
		c.app.Toast("世界刷新无法开始：" + err.Error())
		return
	}
	bodySnapshot := s.Body.Snapshot()
	window := cloneBodyWindow(s.BodyWindow)
	projectID := s.Project.ID
	providerCopy := provider.Clone()
	apiKey := c.app.providerCtrl.providerAPIKey(provider)

	refreshCtx, run, stop := c.startWorldTask("正在刷新世界…", "刷新")

	go func() {
		defer stop()
		started := time.Now()
		plan, earlyMessage := planWorldRefresh(c.app.ws, projectID, bodySnapshot, window, &world, chunkRunes, overlapRunes)
		if earlyMessage != "" {
			c.finishWorldRefreshEarly(s, run, earlyMessage)
			return
		}
		result := c.app.providerRuntime().RunWorldRefresh(
			refreshCtx,
			providerCopy,
			apiKey,
			model,
			&world,
			plan.manuscript,
			plan.chunks,
			plan.totalRunes,
			plan.sourceHash,
			worldBuildInstruction,
			func(done, total int) {
				c.app.Update(func() {
					if c.app.session != s || !c.worldTask.Current(run) {
						return
					}
					msg := fmt.Sprintf("正在刷新世界 %d/%d…", done, total)
					c.setWorldRefresh(msg)
					c.app.tasks.Progress(taskrun.KindWorldRefresh, run, done, total, "extract", msg)
				})
			},
		)
		c.finishWorldRefresh(s, run, baseline, world, result, len(plan.chunks), started)
	}()
}

func cloneBodyWindow(window *workspace.BodyWindow) *workspace.BodyWindow {
	if window == nil {
		return nil
	}
	copied := window.Clone()
	return &copied
}

func (c *worldController) startWorldTask(label, taskLabel string) (context.Context, uint64, func()) {
	ctx, run, stop := c.worldTask.Start(c.app.lifecycleContext())
	c.setWorldTaskState(label, taskrun.KindWorldRefresh, taskLabel)
	c.app.tasks.Start(taskrun.KindWorldRefresh, run, taskLabel)
	c.app.tasks.SetCancel(taskrun.KindWorldRefresh, run, stop)
	return ctx, run, stop
}

type worldRefreshPlan struct {
	manuscript string
	totalRunes int
	sourceHash string
	chunks     []workflow.Chunk
}

func planWorldRefresh(
	ws *workspace.Service,
	projectID string,
	bodySnapshot richtext.Text,
	window *workspace.BodyWindow,
	world *models.WorldBook,
	chunkRunes, overlapRunes int,
) (worldRefreshPlan, string) {
	manuscript, err := workspace.SnapshotManuscript(ws, projectID, bodySnapshot.String(), window)
	if err != nil {
		return worldRefreshPlan{}, "正文读取失败：" + err.Error()
	}
	if strings.TrimSpace(manuscript) == "" {
		return worldRefreshPlan{}, "当前正文为空，无法刷新人物卡。"
	}
	totalRunes := utf8.RuneCountInString(manuscript)
	sourceHash := models.SHA256Hex(manuscript)
	if world.AnalysisSourceHash != sourceHash {
		workflow.ResetWorldAnalysisState(world)
	}
	start := 0
	if world.AnalysisSourceHash == sourceHash && world.RefreshedUpTo > 0 && world.RefreshedUpTo <= totalRunes {
		start = world.RefreshedUpTo
	}
	if start >= totalRunes {
		return worldRefreshPlan{}, "当前正文已完成世界刷新。"
	}
	chunks := workflow.PlanChunks(manuscript, start, chunkRunes, overlapRunes)
	if len(chunks) > workflow.MaxWorldRefreshChunks {
		chunks = chunks[:workflow.MaxWorldRefreshChunks]
	}
	if len(chunks) == 0 {
		return worldRefreshPlan{}, "当前正文已完成世界刷新。"
	}
	return worldRefreshPlan{
		manuscript: manuscript,
		totalRunes: totalRunes,
		sourceHash: sourceHash,
		chunks:     chunks,
	}, ""
}

func (c *worldController) finishWorldRefreshEarly(s *Session, run uint64, message string) {
	c.app.runOnUI(func() {
		if c.app.session != s || !c.finishWorldTask(run) {
			return
		}
		c.app.tasks.Complete(taskrun.KindWorldRefresh, run, message)
		c.app.Toast(message)
	})
}

func (c *worldController) finishWorldTask(run uint64) bool {
	if !c.worldTask.Finish(run) {
		return false
	}
	c.setWorldTaskState("", "", "")
	return true
}

func (c *worldController) StopWorldTask() {
	if !c.worldTask.Active() {
		return
	}
	kind := c.worldTaskKind
	if kind == "" {
		kind = taskrun.KindWorldRefresh
	}
	label := c.worldTaskLabel
	if label == "" {
		label = "刷新"
	}
	c.worldTask.Stop()
	c.app.tasks.Cancel(kind, 0)
	c.setWorldTaskState("", "", "")
	c.app.Toast("已停止" + label)
}

// worldRefreshWindow derives the chunk size from the effective input budget,
// not from a fixed character count. The prompt overhead is measured with the
// current character baseline, so a large world book also shrinks the chunks.
func (c *worldController) worldRefreshWindow(model string, characters []models.CharacterCard, styleTemplate, instruction string) (int, int, error) {
	settings := c.app.settings.Clone()
	return workflow.WindowSize(workflow.WindowParams{
		Settings:      settings,
		ContextWindow: settings.ContextWindowTokens,
		Model:         model,
		Characters:    characters,
		StyleTemplate: styleTemplate,
		Instruction:   instruction,
	})
}

// ExtractFromDocument runs standalone plot-event or imitation-template
// extraction without overwriting world.PlotOutline or mis-routing to the
// character-only world refresh flow.
func (c *worldController) ExtractFromDocument(kind worldview.MaterialKind) {
	s := c.app.session
	if s == nil || c.worldTask.Active() {
		return
	}
	settings := c.app.settings.Clone()
	provider, _, ok := c.app.readyProvider(settings.ActiveProvider())
	if !ok {
		return
	}
	spec := materialExtractSpecFor(kind, settings)
	extractCtx, run, stop := c.startWorldTask("正在执行"+spec.label+"…", spec.label)
	job := materialExtractJob{
		session:      s,
		run:          run,
		spec:         spec,
		settings:     settings,
		provider:     provider.Clone(),
		apiKey:       c.app.providerCtrl.providerAPIKey(provider),
		projectID:    s.Project.ID,
		bodySnapshot: s.Body.Snapshot(),
		window:       cloneBodyWindow(s.BodyWindow),
		worldCopy:    s.Payload.World.Clone(),
	}
	go c.runMaterialExtraction(extractCtx, stop, job)
}

type materialExtractSpec struct {
	label       string
	instruction string
	mode        workflow.MaterialExtractMode
}

func materialExtractSpecFor(kind worldview.MaterialKind, settings models.AppSettings) materialExtractSpec {
	if kind == worldview.MaterialStyle {
		return materialExtractSpec{
			label:       "文风提炼",
			instruction: settings.ImitationInstruction,
			mode:        workflow.MaterialExtractImitation,
		}
	}
	return materialExtractSpec{
		label:       "剧情提炼",
		instruction: settings.PlotOutlineInstruction,
		mode:        workflow.MaterialExtractPlot,
	}
}

type materialExtractJob struct {
	session      *Session
	run          uint64
	spec         materialExtractSpec
	settings     models.AppSettings
	provider     models.ProviderSetting
	apiKey       string
	projectID    string
	bodySnapshot richtext.Text
	window       *workspace.BodyWindow
	worldCopy    models.WorldBook
}

func (c *worldController) runMaterialExtraction(ctx context.Context, stop func(), job materialExtractJob) {
	defer stop()
	manuscript, message := c.snapshotMaterialManuscript(job.projectID, job.bodySnapshot, job.window, job.spec.label)
	if message != "" {
		c.finishWorldRefreshEarly(job.session, job.run, message)
		return
	}
	res := c.app.providerRuntime().RunMaterialExtract(
		ctx,
		job.settings,
		job.provider,
		job.apiKey,
		job.spec.mode,
		&job.worldCopy,
		manuscript,
		job.spec.instruction,
		c.materialProgress(job),
	)
	c.finishMaterialExtraction(job, res)
}

func (c *worldController) snapshotMaterialManuscript(
	projectID string,
	bodySnapshot richtext.Text,
	window *workspace.BodyWindow,
	label string,
) (string, string) {
	manuscript, err := workspace.SnapshotManuscript(c.app.ws, projectID, bodySnapshot.String(), window)
	if err != nil {
		return "", "正文读取失败：" + err.Error()
	}
	if strings.TrimSpace(manuscript) == "" {
		return "", "当前正文为空，无法执行" + label + "。"
	}
	return manuscript, ""
}

func (c *worldController) materialProgress(job materialExtractJob) func(done, total int) {
	return func(done, total int) {
		c.app.Update(func() {
			if c.app.session != job.session || !c.worldTask.Current(job.run) {
				return
			}
			msg := fmt.Sprintf("正在%s %d/%d…", job.spec.label, done, total)
			c.setWorldRefresh(msg)
			c.app.tasks.Progress(taskrun.KindWorldRefresh, job.run, done, total, string(job.spec.mode), msg)
		})
	}
}

func (c *worldController) finishMaterialExtraction(job materialExtractJob, res workflow.MaterialExtractResult) {
	c.app.runOnUI(func() {
		if c.app.session != job.session || !c.finishWorldTask(job.run) {
			return
		}
		if res.Canceled || res.Failure != nil {
			c.finishMaterialFailure(job, res)
			return
		}
		c.persistMaterialExtraction(job, res.Processed > 0)
		msg := materialSuccessMessage(job, res)
		c.app.tasks.Complete(taskrun.KindWorldRefresh, job.run, msg)
		c.app.Toast(msg)
		c.invalidateWorld()
	})
}

func (c *worldController) finishMaterialFailure(job materialExtractJob, res workflow.MaterialExtractResult) {
	if res.Processed > 0 {
		c.persistMaterialExtraction(job, true)
	}
	if res.Canceled {
		c.app.tasks.Cancel(taskrun.KindWorldRefresh, job.run)
		c.app.Toast("已停止" + job.spec.label)
		return
	}
	c.app.tasks.Fail(taskrun.KindWorldRefresh, job.run, res.Failure.Error())
	c.app.Toast(res.Failure.Error())
}

func (c *worldController) persistMaterialExtraction(job materialExtractJob, pushVersion bool) {
	s := job.session
	if pushVersion {
		s.Payload.PushWorldVersion(job.spec.label + "前")
	}
	s.Payload.World.MaterialChunkHashes = job.worldCopy.MaterialChunkHashes
	s.Payload.World.MaterialSourceProgress = job.worldCopy.MaterialSourceProgress
	if job.spec.mode == workflow.MaterialExtractPlot {
		s.Payload.World.Events = job.worldCopy.Events
	} else {
		s.Payload.World.StyleTemplate = job.worldCopy.StyleTemplate
	}
	s.SaveNow(c.app)
}

func (c *worldController) controlHeavyJob(action string) {
	jobID := strings.TrimSpace(c.heavyJobID)
	if jobID == "" || c.app == nil || c.app.pcCoreCtrl == nil {
		return
	}
	cfg, ai := c.app.pcCoreCtrl.remoteConfig(), c.app.providerRuntime()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var (
			err       error
			job       models.DistillationJob
			nextState string
		)
		switch action {
		case "pause":
			job, err = ai.PauseRemoteDistillJob(ctx, cfg, jobID)
			nextState = job.State
		case "resume":
			job, err = ai.ResumeRemoteDistillJob(ctx, cfg, jobID)
			nextState = job.State
		case "delete":
			err = ai.DeleteRemoteDistillJob(ctx, cfg, jobID)
		}
		c.app.Update(func() {
			if err != nil {
				c.app.Toast("远端蒸馏操作失败：" + err.Error())
				return
			}
			if action == "delete" {
				c.heavyJobID, c.heavyJobState = "", ""
			} else if nextState != "" {
				c.heavyJobState = nextState
			}
			c.invalidateWorld()
		})
	}()
}

type pendingHeavyDistill struct {
	session        *Session
	label          string
	sourceHash     string
	patch          models.VerifiedPatch
	usedRemoteCore bool
	remoteCfg      workspace.RemoteCoreConfig
}

type heavyDistillState struct {
	presetKey         string
	maxCharacters     int
	reviewOpen        *ui.Signal[bool]
	reviewTab         *ui.Signal[worldview.HeavyReviewTab]
	reviewRev         ui.Signal[uint64]
	characterSelected []bool
	eventSelected     []bool
	imitationSelected bool
	conflictDecisions []bool
	pending           *pendingHeavyDistill
}

func (c *worldController) heavyDistillState() *heavyDistillState {
	if c.heavyDistill == nil {
		c.heavyDistill = &heavyDistillState{
			presetKey:  worldview.HeavyPresets[0].Key,
			reviewOpen: ui.NewSignal(false),
			reviewTab:  ui.NewSignal(worldview.HeavyReviewCharacters),
		}
	}
	return c.heavyDistill
}

func (c *worldController) openHeavyReview(
	s *Session,
	label string,
	sourceHash string,
	patch models.VerifiedPatch,
	usedRemoteCore bool,
	remoteCfg workspace.RemoteCoreConfig,
) {
	hd := c.heavyDistillState()
	chars := make([]bool, len(patch.Characters))
	for i := range chars {
		chars[i] = true
	}
	events := make([]bool, len(patch.PlotEvents))
	for i := range events {
		events[i] = true
	}
	decisions := make([]bool, len(patch.Conflicts))
	for i := range decisions {
		decisions[i] = true
	}
	hd.pending = &pendingHeavyDistill{
		session:        s,
		label:          label,
		sourceHash:     sourceHash,
		patch:          cloneReviewPatch(patch),
		usedRemoteCore: usedRemoteCore,
		remoteCfg:      remoteCfg,
	}
	hd.characterSelected = chars
	hd.eventSelected = events
	hd.imitationSelected = patch.Imitation != nil
	hd.conflictDecisions = decisions
	if len(patch.Conflicts) > 0 {
		hd.reviewTab.Set(worldview.HeavyReviewStyle)
	} else {
		hd.reviewTab.Set(worldview.HeavyReviewCharacters)
	}
	hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
	hd.reviewOpen.Set(true)
	c.invalidateWorld()
}

func cloneReviewPatch(src models.VerifiedPatch) models.VerifiedPatch {
	out := src
	out.Characters = slices.Clone(src.Characters)
	for i := range out.Characters {
		out.Characters[i].Aliases = slices.Clone(out.Characters[i].Aliases)
		out.Characters[i].EvidenceIDs = slices.Clone(out.Characters[i].EvidenceIDs)
	}
	out.PlotEvents = slices.Clone(src.PlotEvents)
	for i := range out.PlotEvents {
		out.PlotEvents[i].Characters = slices.Clone(out.PlotEvents[i].Characters)
		out.PlotEvents[i].EvidenceIDs = slices.Clone(out.PlotEvents[i].EvidenceIDs)
	}
	if src.Imitation != nil {
		im := *src.Imitation
		im.Sections = slices.Clone(src.Imitation.Sections)
		for i := range im.Sections {
			im.Sections[i].EvidenceIDs = slices.Clone(im.Sections[i].EvidenceIDs)
		}
		out.Imitation = &im
	}
	out.Conflicts = slices.Clone(src.Conflicts)
	for i := range out.Conflicts {
		out.Conflicts[i].AtomIDs = slices.Clone(out.Conflicts[i].AtomIDs)
		out.Conflicts[i].EvidenceIDs = slices.Clone(out.Conflicts[i].EvidenceIDs)
	}
	out.OpenQuestions = slices.Clone(src.OpenQuestions)
	out.Evidences = slices.Clone(src.Evidences)
	out.Relationships = slices.Clone(src.Relationships)
	return out
}

func (c *worldController) heavyReviewProps(s *Session) *worldview.HeavyReviewProps {
	hd := c.heavyDistillState()
	if hd.pending == nil || hd.pending.session != s {
		return nil
	}
	pending := hd.pending
	return &worldview.HeavyReviewProps{
		Open:              hd.reviewOpen,
		Tab:               hd.reviewTab,
		Title:             pending.label + "审核工作区",
		Patch:             &pending.patch,
		CharacterSelected: hd.characterSelected,
		EventSelected:     hd.eventSelected,
		ImitationSelected: &hd.imitationSelected,
		ConflictDecisions: hd.conflictDecisions,
		Rev:               &hd.reviewRev,
		Actions:           c,
	}
}

func (c *worldController) ToggleReviewCharacter(index int, selected bool) {
	hd := c.heavyDistillState()
	if index < 0 || index >= len(hd.characterSelected) {
		return
	}
	hd.characterSelected[index] = selected
	hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
}

func (c *worldController) ToggleReviewEvent(index int, selected bool) {
	hd := c.heavyDistillState()
	if index < 0 || index >= len(hd.eventSelected) {
		return
	}
	hd.eventSelected[index] = selected
	hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
}

func (c *worldController) ToggleReviewImitation(selected bool) {
	hd := c.heavyDistillState()
	hd.imitationSelected = selected
	hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
}

func (c *worldController) ToggleReviewConflict(index int, adopt bool) {
	hd := c.heavyDistillState()
	if index < 0 || index >= len(hd.conflictDecisions) {
		return
	}
	hd.conflictDecisions[index] = adopt
	hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
}

func (c *worldController) AdoptAllReviewConflicts() {
	hd := c.heavyDistillState()
	for i := range hd.conflictDecisions {
		hd.conflictDecisions[i] = true
	}
	hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
}

func (c *worldController) KeepAllReviewConflicts() {
	hd := c.heavyDistillState()
	for i := range hd.conflictDecisions {
		hd.conflictDecisions[i] = false
	}
	hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
}

func (c *worldController) CancelReview() {
	hd := c.heavyDistillState()
	hd.reviewOpen.Set(false)
	hd.pending = nil
	c.app.Toast("已取消合入本次蒸馏结果")
	c.invalidateWorld()
}

func (c *worldController) ApplyReview() {
	hd := c.heavyDistillState()
	pending := hd.pending
	hd.reviewOpen.Set(false)
	hd.pending = nil
	if pending == nil || pending.session == nil || c.app.session != pending.session {
		c.invalidateWorld()
		return
	}
	s := pending.session
	decisions := slices.Clone(hd.conflictDecisions)
	characters := slices.Clone(hd.characterSelected)
	events := slices.Clone(hd.eventSelected)
	filtered := filterReviewPatch(pending.patch, characters, events, hd.imitationSelected, decisions)
	if pending.usedRemoteCore && len(pending.patch.Conflicts) > 0 {
		c.resolveRemoteConflicts(pending, decisions)
	}
	s.Payload.PushWorldVersion(pending.label + "前")
	ac, ae := runtime.ApplyVerifiedPatch(&s.Payload.World, filtered, true)
	s.Payload.OnlineDistillationCheckpoint = &models.OnlineDistillationCheckpoint{
		SourceHash: pending.sourceHash,
		Start:      pending.patch.Cursor.ProcessedUTF16,
		Stage:      3,
	}
	s.SaveNow(c.app)
	c.app.Toast(reviewApplyMessage(pending.label, filtered, ac, ae))
	c.invalidateWorld()
}

func filterReviewPatch(
	patch models.VerifiedPatch,
	characters, events []bool,
	imitation bool,
	decisions []bool,
) models.VerifiedPatch {
	filtered := worldview.FilterPatchBySelection(patch, characters, events, imitation)
	return worldview.FilterPatchByConflicts(filtered, decisions)
}

func (c *worldController) resolveRemoteConflicts(pending *pendingHeavyDistill, decisions []bool) {
	go runRemoteConflictResolution(c.app.providerRuntime(), pending.remoteCfg, slices.Clone(pending.patch.Conflicts), decisions)
}

func runRemoteConflictResolution(
	ai *runtime.ProviderRuntime,
	cfg workspace.RemoteCoreConfig,
	conflicts []models.ConflictCase,
	decisions []bool,
) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for i, conflict := range conflicts {
		if strings.TrimSpace(conflict.ConflictID) == "" {
			continue
		}
		resolution := "keep_baseline"
		if i < len(decisions) && decisions[i] {
			resolution = "keep_new"
		}
		_, _ = ai.ResolveRemoteDistillConflict(ctx, cfg, conflict.ConflictID, resolution, "")
	}
}

func worldEntityTitleMemo(c *worldController, selected *ui.Signal[int], kind worldEntityKind) *ui.Memo[string] {
	return ui.NewMemo(func() string {
		_ = c.worldIndexRev.Get()
		index := selected.Get()
		s := c.app.session
		if s == nil {
			return ""
		}
		return worldEntityName(&s.Payload.World, kind, index)
	})
}

func worldEntityName(world *models.WorldBook, kind worldEntityKind, index int) string {
	switch kind {
	case worldEntityCharacters:
		if index >= 0 && index < len(world.Characters) {
			return world.Characters[index].Name
		}
	case worldEntityEvents:
		if index >= 0 && index < len(world.Events) {
			return world.Events[index].Title
		}
	case worldEntityWorldbook:
		if index >= 0 && index < len(world.WorldbookEntries) {
			return world.WorldbookEntries[index].Title
		}
	}
	return ""
}

func worldEntityIndexEntry(world *models.WorldBook, kind worldEntityKind, index int) worldview.IndexEntry {
	switch kind {
	case worldEntityCharacters:
		card := world.Characters[index]
		return worldview.IndexEntry{Index: index, ID: card.ID, Name: card.Name, Detail: card.Identity + "\n" + strings.Join(card.Aliases, " ")}
	case worldEntityEvents:
		event := world.Events[index]
		return worldview.IndexEntry{Index: index, ID: event.ID, Name: event.Title, Detail: event.Scene}
	case worldEntityWorldbook:
		entry := world.WorldbookEntries[index]
		return worldview.IndexEntry{Index: index, ID: entry.ID, Name: entry.Title, Detail: entry.Body + "\n" + strings.Join(entry.Keys, " ")}
	default:
		return worldview.IndexEntry{Index: index}
	}
}
