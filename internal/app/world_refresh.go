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

// startWorldRefresh sends the manuscript to the active provider in overlapping
// chunks. The source hash and saved offset decide whether to resume; cards and
// prose merge append-only so a later chunk cannot overwrite earlier facts.
func (c *worldController) startWorldRefresh(s *Session) {
	if s == nil || c.worldTask.Active() {
		return
	}
	settings := &c.app.settings
	provider, _, ok := c.app.readyProvider(settings.ActiveProvider())
	if !ok {
		return
	}
	world := s.Payload.World
	baseline := models.SnapshotWorldRefreshBaseline(world)
	world = models.CloneWorldBook(world)
	model := cmp.Or(strings.TrimSpace(settings.ResolveModel(models.ModelRoleWorld)), provider.ResolvedModel())
	worldBuildInstruction := settings.WorldBuildInstruction
	chunkRunes, overlapRunes, err := c.worldRefreshWindow(model, world.Characters, world.StyleTemplate, worldBuildInstruction)
	if err != nil {
		c.app.Toast("世界刷新无法开始：" + err.Error())
		return
	}
	bodySnapshot := s.Body.Snapshot()
	var window *workspace.BodyWindow
	if s.BodyWindow != nil {
		copied := s.BodyWindow.Clone()
		window = &copied
	}
	projectID := s.Project.ID
	providerCopy := *provider
	apiKey := c.app.providerCtrl.providerAPIKey(provider)

	refreshCtx, run, stop := c.worldTask.Start(c.app.lifecycleContext())
	c.setWorldTaskState("正在刷新世界…", taskrun.KindWorldRefresh, "刷新")
	c.app.tasks.Start(taskrun.KindWorldRefresh, run, "刷新")
	c.app.tasks.SetCancel(taskrun.KindWorldRefresh, run, stop)

	go func() {
		defer stop()
		started := time.Now()
		plan, earlyMessage := planWorldRefresh(c.app.ws, projectID, bodySnapshot, window, &world, chunkRunes, overlapRunes)
		if earlyMessage != "" {
			c.finishWorldRefreshEarly(s, run, earlyMessage)
			return
		}
		result := c.app.ai.RunWorldRefresh(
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
	sourceHash := workflow.SHA256Hex(manuscript)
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

func (c *worldController) finishWorldRefresh(
	s *Session,
	run uint64,
	baseline models.WorldRefreshBaseline,
	nextWorld models.WorldBook,
	result workflow.WorldRefreshResult,
	chunkCount int,
	started time.Time,
) {
	c.app.runOnUI(func() {
		if c.app.session != s || !c.worldTask.Current(run) {
			return
		}
		if result.Processed > 0 {
			summary := fmt.Sprintf("将从正文提取的设定写入世界书（新增 %d 项、更新 %d 项），是否批准？", result.Added, result.Updated)
			c.app.settingsCtrl.requestAgentApproval(agentApprovalWorld, summary, func() {
				if c.app.session != s {
					return
				}
				s.Payload.PushWorldVersion("世界刷新前")
				models.MergeWorldRefreshSnapshot(&s.Payload.World, nextWorld, baseline)
				s.SaveNow(c.app)
			})
		}
		if !c.finishWorldTask(run) {
			return
		}
		if result.Canceled {
			c.app.tasks.Cancel(taskrun.KindWorldRefresh, run)
			c.app.Toast("已停止刷新")
			return
		}
		if result.Failure != nil {
			c.app.tasks.Fail(taskrun.KindWorldRefresh, run, result.Failure.Error())
			c.app.recordDiagnostic(models.DiagnosticEvent{
				Operation: "world_refresh",
				Stage:     "extract",
				Result:    "error",
				Failure:   result.Failure.Error(),
				Completed: result.Processed,
				Total:     chunkCount,
				ElapsedMs: time.Since(started).Milliseconds(),
			})
			c.app.Toast(result.Failure.Error())
			return
		}
		if result.Processed == 0 {
			c.app.tasks.Complete(taskrun.KindWorldRefresh, run, "当前正文已完成世界刷新。")
			c.app.Toast("当前正文已完成世界刷新。")
			return
		}
		summaryText := workflow.WorldRefreshSummary(result.Added, result.Updated)
		c.app.tasks.Complete(taskrun.KindWorldRefresh, run, summaryText)
		c.app.recordDiagnostic(models.DiagnosticEvent{
			Operation: "world_refresh",
			Stage:     "complete",
			Result:    "ok",
			Completed: result.Processed,
			Total:     chunkCount,
			ElapsedMs: time.Since(started).Milliseconds(),
		})
		c.app.Toast(summaryText)
	})
}

func (c *worldController) cancelWorldRefresh() {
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
	settings := &c.app.settings
	return workflow.WindowSize(workflow.WindowParams{
		Settings:      *settings,
		ContextWindow: settings.ContextWindowTokens,
		Model:         model,
		Characters:    characters,
		StyleTemplate: styleTemplate,
		Instruction:   instruction,
	})
}

// startMaterialExtract runs standalone plot-event or imitation-template
// extraction without overwriting world.PlotOutline or mis-routing to the
// character-only world refresh flow.
func (c *worldController) startMaterialExtract(s *Session, mode workflow.MaterialExtractMode) {
	if s == nil || c.worldTask.Active() {
		return
	}
	settings := &c.app.settings
	provider, _, ok := c.app.readyProvider(settings.ActiveProvider())
	if !ok {
		return
	}
	label := "剧情提炼"
	instruction := settings.PlotOutlineInstruction
	if mode == workflow.MaterialExtractImitation {
		label = "文风提炼"
		instruction = settings.ImitationInstruction
	}
	bodySnapshot := s.Body.Snapshot()
	var window *workspace.BodyWindow
	if s.BodyWindow != nil {
		copied := s.BodyWindow.Clone()
		window = &copied
	}
	projectID := s.Project.ID
	worldCopy := models.CloneWorldBook(s.Payload.World)
	settingsCopy := models.CloneAppSettings(*settings)
	providerCopy := *provider
	apiKey := c.app.providerCtrl.providerAPIKey(provider)

	extractCtx, run, stop := c.worldTask.Start(c.app.lifecycleContext())
	c.setWorldTaskState("正在执行"+label+"…", taskrun.KindWorldRefresh, label)
	c.app.tasks.Start(taskrun.KindWorldRefresh, run, label)
	c.app.tasks.SetCancel(taskrun.KindWorldRefresh, run, stop)

	go func() {
		defer stop()
		manuscript, err := workspace.SnapshotManuscript(c.app.ws, projectID, bodySnapshot.String(), window)
		if err != nil {
			c.finishWorldRefreshEarly(s, run, "正文读取失败："+err.Error())
			return
		}
		if strings.TrimSpace(manuscript) == "" {
			c.finishWorldRefreshEarly(s, run, "当前正文为空，无法执行"+label+"。")
			return
		}
		res := c.app.ai.RunMaterialExtract(extractCtx, settingsCopy, providerCopy, apiKey, mode, &worldCopy, manuscript, instruction, func(done, total int) {
			c.app.Update(func() {
				if c.app.session != s || !c.worldTask.Current(run) {
					return
				}
				msg := fmt.Sprintf("正在%s %d/%d…", label, done, total)
				c.setWorldRefresh(msg)
				c.app.tasks.Progress(taskrun.KindWorldRefresh, run, done, total, string(mode), msg)
			})
		})
		c.app.runOnUI(func() {
			if c.app.session != s || !c.finishWorldTask(run) {
				return
			}
			if res.Canceled || res.Failure != nil {
				if res.Processed > 0 {
					s.Payload.PushWorldVersion(label + "前")
					s.Payload.World.MaterialChunkHashes = worldCopy.MaterialChunkHashes
					s.Payload.World.MaterialSourceProgress = worldCopy.MaterialSourceProgress
					if mode == workflow.MaterialExtractPlot {
						s.Payload.World.Events = worldCopy.Events
					} else {
						s.Payload.World.StyleTemplate = worldCopy.StyleTemplate
					}
					s.SaveNow(c.app)
				}
				if res.Canceled {
					c.app.tasks.Cancel(taskrun.KindWorldRefresh, run)
					c.app.Toast("已停止" + label)
					return
				}
				c.app.tasks.Fail(taskrun.KindWorldRefresh, run, res.Failure.Error())
				c.app.Toast(res.Failure.Error())
				return
			}
			if res.Processed > 0 {
				s.Payload.PushWorldVersion(label + "前")
			}
			s.Payload.World.MaterialChunkHashes = worldCopy.MaterialChunkHashes
			s.Payload.World.MaterialSourceProgress = worldCopy.MaterialSourceProgress
			if mode == workflow.MaterialExtractPlot {
				s.Payload.World.Events = worldCopy.Events
			} else {
				s.Payload.World.StyleTemplate = worldCopy.StyleTemplate
			}
			s.SaveNow(c.app)
			msg := fmt.Sprintf("%s完成：新增 %d 条事件卡（跳过 %d 段）", label, res.AddedEvents, res.Skipped)
			if mode == workflow.MaterialExtractImitation {
				msg = fmt.Sprintf("%s完成：新增 %d 条文风规则（跳过 %d 段）", label, res.AddedRules, res.Skipped)
			}
			c.app.tasks.Complete(taskrun.KindWorldRefresh, run, msg)
			c.app.Toast(msg)
			c.invalidateWorld()
		})
	}()
}

func (c *worldController) controlHeavyJob(action string) {
	jobID := strings.TrimSpace(c.heavyJobID)
	if jobID == "" || c.app == nil || c.app.pcCoreCtrl == nil {
		return
	}
	cfg, ai := c.app.pcCoreCtrl.remoteConfig(), c.app.ai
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
		OnToggleCharacter: func(index int, selected bool) {
			if index < 0 || index >= len(hd.characterSelected) {
				return
			}
			hd.characterSelected[index] = selected
			hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
		},
		OnToggleEvent: func(index int, selected bool) {
			if index < 0 || index >= len(hd.eventSelected) {
				return
			}
			hd.eventSelected[index] = selected
			hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
		},
		OnToggleImitation: func(selected bool) {
			hd.imitationSelected = selected
			hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
		},
		OnToggleConflict: func(index int, adopt bool) {
			if index < 0 || index >= len(hd.conflictDecisions) {
				return
			}
			hd.conflictDecisions[index] = adopt
			hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
		},
		OnAdoptAllConflicts: func() {
			for i := range hd.conflictDecisions {
				hd.conflictDecisions[i] = true
			}
			hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
		},
		OnKeepAllConflicts: func() {
			for i := range hd.conflictDecisions {
				hd.conflictDecisions[i] = false
			}
			hd.reviewRev.Set(hd.reviewRev.Peek() + 1)
		},
		OnApply:  func() { c.applyHeavyReview(s) },
		OnCancel: c.cancelHeavyReview,
	}
}

func (c *worldController) cancelHeavyReview() {
	hd := c.heavyDistillState()
	hd.reviewOpen.Set(false)
	hd.pending = nil
	c.app.Toast("已取消合入本次蒸馏结果")
	c.invalidateWorld()
}

func (c *worldController) applyHeavyReview(s *Session) {
	hd := c.heavyDistillState()
	pending := hd.pending
	hd.reviewOpen.Set(false)
	hd.pending = nil
	if pending == nil || pending.session != s || c.app.session != s {
		c.invalidateWorld()
		return
	}
	decisions := slices.Clone(hd.conflictDecisions)
	characters := slices.Clone(hd.characterSelected)
	events := slices.Clone(hd.eventSelected)
	imitation := hd.imitationSelected
	filtered := worldview.FilterPatchBySelection(pending.patch, characters, events, imitation)
	filtered = worldview.FilterPatchByConflicts(filtered, decisions)
	if pending.usedRemoteCore && len(pending.patch.Conflicts) > 0 {
		cfg := pending.remoteCfg
		conflicts := slices.Clone(pending.patch.Conflicts)
		ai := c.app.ai
		go func() {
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
		}()
	}
	s.Payload.PushWorldVersion(pending.label + "前")
	ac, ae := runtime.ApplyVerifiedPatch(&s.Payload.World, filtered, true)
	s.Payload.OnlineDistillationCheckpoint = &models.OnlineDistillationCheckpoint{
		SourceHash: pending.sourceHash,
		Start:      pending.patch.Cursor.ProcessedUTF16,
		Stage:      3,
	}
	s.SaveNow(c.app)
	msg := fmt.Sprintf("%s完成：新增 %d 人物、%d 事件", pending.label, ac, ae)
	if filtered.Imitation != nil && filtered.Imitation.QuoteRatio > 0 {
		msg += fmt.Sprintf("（对白占比 %.1f%%）", filtered.Imitation.QuoteRatio*100)
	}
	c.app.Toast(msg)
	c.invalidateWorld()
}

func (c *worldController) worldHistory(s *Session) {
	worldview.HistorySection(worldview.HistoryProps{
		Versions:     s.Payload.WorldVersions,
		ContentWidth: c.app.contentWidth(),
		OnRestore: func(id string) {
			label := "历史世界版本"
			var target models.WorldBook
			found := false
			for i := range s.Payload.WorldVersions {
				if s.Payload.WorldVersions[i].ID != id {
					continue
				}
				if trimmed := strings.TrimSpace(s.Payload.WorldVersions[i].Label); trimmed != "" {
					label = trimmed
				}
				target = models.CloneWorldBook(s.Payload.WorldVersions[i].World)
				found = true
				break
			}
			if !found {
				c.app.Toast("未找到该历史版本")
				return
			}
			s.Payload.PushWorldVersion("回滚前自动保存")
			if !s.Payload.RestoreWorldVersion(id) {
				s.Payload.World = target
				s.Payload.World.Normalize()
			}
			s.SaveNow(c.app)
			c.app.Toast("已回滚世界书到「" + label + "」")
			c.invalidateWorld()
		},
	})
}

func (c *worldController) roleplayTriggerLocations(s *Session) []worldview.RoleplayTriggerOption {
	if c == nil || c.app == nil || c.app.roleplay == nil || s == nil {
		return nil
	}
	c.app.roleplay.loadForProject(s)
	world := c.app.roleplay.archive.World
	if sess := c.app.roleplay.activeSessionPtr(); sess != nil {
		world = sess.World
	}
	out := make([]worldview.RoleplayTriggerOption, 0, len(world.Locations))
	for _, loc := range world.Locations {
		id := strings.TrimSpace(loc.ID)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(loc.Name)
		if name == "" {
			name = id
		}
		out = append(out, worldview.RoleplayTriggerOption{ID: id, Name: name})
	}
	return out
}
