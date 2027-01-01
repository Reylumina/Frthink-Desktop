package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"frthink/internal/core/enhance"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/engine/runtime"
)

// streamBatchWindow coalesces provider chunks into one UI update per display
// frame (~31 ms) while a reply streams into a window.
const streamBatchWindow = time.Second / 32

// generationCheckpointInterval bounds the data loss from a crash mid-reply.
const generationCheckpointInterval = 3 * time.Second

type streamDeltaKind uint8

const (
	streamDeltaContent streamDeltaKind = iota
	streamDeltaReasoning
)

type streamDeltaPart struct {
	kind streamDeltaKind
	text []byte
}

// streamDeltaBatch accumulates chunks received during one frame window so the
// UI thread receives a single update.
type streamDeltaBatch struct {
	parts           []streamDeltaPart
	visibleChunks   int
	reasoningChunks int
}

func (b *streamDeltaBatch) empty() bool {
	return len(b.parts) == 0
}

func (b *streamDeltaBatch) add(kind streamDeltaKind, text string) {
	if kind == streamDeltaContent {
		b.visibleChunks++
	} else {
		b.reasoningChunks++
	}
	if n := len(b.parts); n > 0 && b.parts[n-1].kind == kind {
		if text != "" {
			b.parts[n-1].text = append(b.parts[n-1].text, text...)
		}
		return
	}
	part := streamDeltaPart{kind: kind}
	if text != "" {
		part.text = []byte(text)
	}
	b.parts = append(b.parts, part)
}

func (b streamDeltaBatch) apply(s *Session, host generationStreamHost, assistantID string) {
	if b.empty() {
		return
	}
	s.generation.VisibleChunks += b.visibleChunks
	s.generation.ReasoningChunks += b.reasoningChunks
	agentMode := host.agentModeEnabled()
	phaseChanged := false
	for _, part := range b.parts {
		if s.applyStreamPart(assistantID, part.kind, string(part.text), agentMode) {
			phaseChanged = true
		}
	}
	s.checkpointDuringGeneration(host)
	if b.visibleChunks > 0 || b.reasoningChunks > 0 {
		if s.StreamRetryNotice != "" || hasStreamFault(s) {
			s.StreamRetryNotice = ""
			clearStreamFault(s)
			host.bumpSignal(&s.chatRev)
		}
	}
	if b.visibleChunks > 0 {
		s.bumpStreamRev(host)
	}
	if b.reasoningChunks > 0 {
		s.bumpReasoningStreamRev(host)
	}
	if phaseChanged {
		host.bumpSignal(&s.agentTaskRev)
	}
}

func (s *Session) applyStreamPart(assistantID string, kind streamDeltaKind, text string, agentMode bool) bool {
	s.noteGenerationDelta(text)
	phaseChanged := false
	if agentMode && s.AgentTask.Visible {
		previousPhase := s.AgentTask.Phase
		if kind == streamDeltaContent {
			s.AgentTask.Phase = "正文撰写"
			s.recordAgentTaskEvent("running", "正文撰写")
		} else {
			s.AgentTask.Phase = "思考推演"
			s.recordAgentTaskEvent("running", "思考推演")
		}
		phaseChanged = s.AgentTask.Phase != previousPhase
	}
	if kind == streamDeltaContent {
		s.appendContent(assistantID, text)
	} else {
		s.appendReasoning(assistantID, text)
	}
	return phaseChanged
}

// Send appends the draft and starts one assistant response.
func (s *Session) Send(host generationHost) {
	if s.Streaming {
		return
	}
	text := strings.TrimSpace(s.draftText())
	if text == "" {
		return
	}
	provider, apiKey, budget, ok := s.generationPreflight(host)
	if !ok {
		return
	}
	clearChatSelection(s)
	s.withdrawn = nil
	assistantID, historyLen := runtime.PrepareSend(&s.Payload, text)
	s.setDraft("")
	s.startGeneration(host, assistantID, s.Payload.Messages[:historyLen], provider, apiKey, budget)
}

// Regenerate adds a variant to an assistant message and streams it with the
// history that preceded that message.
func (s *Session) Regenerate(host generationHost, messageID string) {
	if s.Streaming {
		return
	}
	provider, apiKey, budget, ok := s.generationPreflight(host)
	if !ok {
		return
	}
	index, ok := runtime.PrepareRegenerate(&s.Payload, messageID)
	if !ok {
		return
	}
	s.withdrawn = nil
	s.startGeneration(host, messageID, s.Payload.Messages[:index], provider, apiKey, budget)
}

func (s *Session) generationPreflight(host generationHost) (*models.ProviderSetting, string, runtime.Budget, bool) {
	settings := host.currentSettings()
	provider, apiKey, ok := host.readyProvider(settings.ActiveProvider())
	if !ok {
		return nil, "", runtime.Budget{}, false
	}
	budget, err := runtime.MakeBudget(settings, provider.ResolvedModel(), settings.ContextWindowTokens)
	if err != nil {
		host.Toast(err.Error())
		return nil, "", runtime.Budget{}, false
	}
	return provider, apiKey, budget, true
}

func (s *Session) startGeneration(
	host generationHost,
	assistantID string,
	history []models.ChatMessage,
	provider *models.ProviderSetting,
	apiKey string,
	budget runtime.Budget,
) {
	s.StreamRetryNotice = ""
	clearStreamFault(s)
	s.StreamStopped = false
	s.dropStreamBuffers()
	s.Streaming = true
	s.StreamingMessageID = assistantID
	s.streamRun++
	run := s.streamRun
	generatingID := assistantID
	s.Payload.GeneratingMessageID = &generatingID
	host.bumpSignal(&s.chatRev)

	settings := host.currentSettings()
	providerSnap := provider.Clone()
	model := runtime.ResolveRoleModel(settings, providerSnap, models.ModelRolePrimary)
	if host.agentModeEnabled() {
		if override := strings.TrimSpace(host.activeAgentProfile().ModelOverride); override != "" && override != model {
			model = override
			if overrideBudget, err := runtime.MakeBudget(settings, model, settings.ContextWindowTokens); err == nil {
				budget = overrideBudget
			}
		}
	}
	launch := generationLaunch{
		host:            host,
		assistantID:     assistantID,
		model:           model,
		provider:        providerSnap,
		apiKey:          apiKey,
		streamByDefault: settings.StreamByDefault,
		budget:          budget,
		run:             run,
	}

	if host.Window() == nil {
		launch.assembled = runtime.AssembleChatPrompt(s.capturePromptInputs(host, history, budget, false))
		if s.streamRun != run || !s.Streaming {
			return
		}
		s.launchGeneration(launch)
		return
	}

	inputs := s.capturePromptInputs(host, history, budget, true)
	go func() {
		assembled := runtime.AssembleChatPrompt(inputs)
		host.runOnUI(func() {
			if s.streamRun != run || !s.Streaming {
				return
			}
			launch.assembled = assembled
			s.launchGeneration(launch)
		})
	}()
}

type generationLaunch struct {
	host            generationHost
	assistantID     string
	model           string
	provider        models.ProviderSetting
	apiKey          string
	streamByDefault bool
	budget          runtime.Budget
	run             int
	assembled       runtime.PromptAssembly
}

// launchGeneration installs the assembled prompt on the UI thread and starts
// the headless runtime runner.
func (s *Session) launchGeneration(launch generationLaunch) {
	host := launch.host
	assembled := launch.assembled
	s.lastSourceIDs = assembled.SourceIDs
	if assembled.AnchorHashSet {
		s.Payload.ContinuationAnchorPrefixHash = assembled.AnchorHash
	}
	if assembled.BodyLoadErr != nil {
		host.Toast("正文分页读取失败，本次只发送编辑窗口：" + assembled.BodyLoadErr.Error())
	}
	runtime.RecordRequestSnapshot(&s.Payload, models.RequestSnapshot{
		ID:                       models.NewID(),
		CreatedAt:                models.Now(),
		ModelID:                  launch.model,
		SourceIDs:                assembled.SourceIDs,
		Messages:                 assembled.Messages,
		EstimatedInputTokens:     assembled.EstimatedTokens,
		OmittedHistoryMessages:   assembled.OmittedHistory,
		InputBudgetTokens:        launch.budget.InputBudget,
		ModelContextWindowTokens: launch.budget.ContextWindow,
		OutputReserveTokens:      launch.budget.ReservedOutput,
	})
	s.scheduleSave(host)

	settings := host.currentSettings()
	maxTokens := launch.provider.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	job := runtime.GenerationJob{
		TaskRef:      launch.assistantID,
		OutputBudget: settings.ReservedOutputTokens,
		Params: runtime.ChatParams{
			Provider:          launch.provider,
			APIKey:            launch.apiKey,
			Model:             launch.model,
			Messages:          assembled.Messages,
			Stream:            launch.provider.Stream && launch.streamByDefault,
			Temperature:       launch.provider.Temperature,
			MaxTokens:         maxTokens,
			SendStreamOptions: true,
		},
	}
	if host.Window() != nil {
		job.RetryPolicy = runtime.DefaultStreamRetryPolicy()
	}

	ctx, cancel := context.WithCancel(host.lifecycleContext())
	s.StreamCancel = cancel
	s.beginGeneration(launch.model)
	if host.agentModeEnabled() {
		ag := host.activeAgentProfile()
		s.AgentTask = models.AgentTaskUI{
			ID:       models.NewID(),
			Status:   "running",
			Visible:  true,
			CanPause: true,
			Phase:    "准备上下文",
			Summary:  ag.Name + "（" + launch.model + "）",
		}
		s.recordAgentTaskEvent("running", "准备上下文")
	}

	batchMode := job.Params.Stream && host.Window() != nil
	go func() {
		defer cancel()
		s.runGenerationAdapter(ctx, host, job, launch.assistantID, launch.model, launch.run, batchMode)
	}()
}

// runGenerationAdapter runs runtime.RunGeneration and marshals callbacks back
// to the UI thread, coalescing deltas into frame ticks when batchMode is set.
func (s *Session) runGenerationAdapter(
	ctx context.Context,
	host generationHost,
	job runtime.GenerationJob,
	assistantID, model string,
	run int,
	batchMode bool,
) {
	if !job.Params.Stream {
		runBufferedGeneration(ctx, s, host, job, assistantID, model, run)
		return
	}
	runStreamingGeneration(ctx, s, host, job, assistantID, model, run, batchMode)
}

type bufferedGeneration struct {
	session     *Session
	host        generationHost
	assistantID string
	model       string
	run         int
	text        strings.Builder
}

func runBufferedGeneration(ctx context.Context, s *Session, host generationHost, job runtime.GenerationJob, assistantID, model string, run int) {
	state := bufferedGeneration{
		session:     s,
		host:        host,
		assistantID: assistantID,
		model:       model,
		run:         run,
	}
	runtime.RunGeneration(ctx, host.providerRuntime(), job, runtime.GenerationCallbacks{
		OnDelta:    state.onDelta,
		OnFinished: state.onFinished,
		OnError:    state.onError,
	})
}

func (b *bufferedGeneration) onDelta(chunk string) {
	b.text.WriteString(chunk)
}

func (b *bufferedGeneration) onFinished(runtime.UsageDetail, string) {
	finalText := b.text.String()
	b.host.Update(func() {
		if b.session.streamRun != b.run {
			return
		}
		if finalText != "" {
			b.session.appendContent(b.assistantID, finalText)
		}
		b.session.finishStream(b.host, b.assistantID, b.model)
		b.host.bumpSignal(&b.session.chatRev)
	})
}

func (b *bufferedGeneration) onError(err error) {
	b.host.Update(func() {
		if b.session.streamRun != b.run {
			return
		}
		b.session.failStream(b.host, b.assistantID, err)
		b.host.bumpSignal(&b.session.chatRev)
	})
}

type generationStreamRun struct {
	session     *Session
	host        generationHost
	assistantID string
	model       string
	run         int
	batchMode   bool
	mu          sync.Mutex
	batch       streamDeltaBatch
}

func runStreamingGeneration(ctx context.Context, s *Session, host generationHost, job runtime.GenerationJob, assistantID, model string, run int, batchMode bool) {
	state := generationStreamRun{
		session:     s,
		host:        host,
		assistantID: assistantID,
		model:       model,
		run:         run,
		batchMode:   batchMode,
	}
	stopTicker := state.startTicker()
	defer stopTicker()
	runtime.RunGeneration(ctx, host.providerRuntime(), job, runtime.GenerationCallbacks{
		OnDelta:     state.onDelta,
		OnReasoning: state.onReasoning,
		OnRetry:     state.onRetry,
		OnFinished:  state.onFinished,
		OnError:     state.onError,
	})
}

func (r *generationStreamRun) onDelta(text string) {
	r.push(streamDeltaContent, text)
}

func (r *generationStreamRun) onReasoning(text string) {
	r.push(streamDeltaReasoning, text)
}

func (r *generationStreamRun) push(kind streamDeltaKind, text string) {
	r.mu.Lock()
	r.batch.add(kind, text)
	r.mu.Unlock()
	if !r.batchMode {
		r.flush(nil)
	}
}

func (r *generationStreamRun) startTicker() func() {
	if !r.batchMode {
		return func() {}
	}
	stopTick := make(chan struct{})
	ticker := time.NewTicker(streamBatchWindow)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				r.flush(nil)
			case <-stopTick:
				return
			}
		}
	}()
	return func() {
		close(stopTick)
	}
}

func (r *generationStreamRun) flush(then func()) {
	r.mu.Lock()
	if r.batch.empty() && then == nil {
		r.mu.Unlock()
		return
	}
	pending := r.batch
	r.batch = streamDeltaBatch{}
	r.mu.Unlock()
	r.host.Update(func() {
		if r.session.streamRun != r.run {
			return
		}
		pending.apply(r.session, r.host, r.assistantID)
		if then != nil {
			then()
		}
	})
}

func (r *generationStreamRun) onRetry(attempt int, maxAttempts int, delay time.Duration, _ runtime.RequestFault) {
	phase := fmt.Sprintf("连接中断，正在恢复（%d/%d）", attempt+1, maxAttempts)
	notice := phase
	if label := runtime.FormatRetryDelay(delay); label != "" {
		notice += " · 等待 " + label
	}
	r.host.Update(func() {
		if r.session.streamRun != r.run {
			return
		}
		r.session.generation.RetryCount = attempt + 1
		r.session.StreamRetryNotice = notice
		r.host.bumpSignal(&r.session.chatRev)
		if r.session.AgentTask.Visible {
			r.session.AgentTask.Phase = phase
			r.session.recordAgentTaskEvent("running", phase)
			r.host.bumpSignal(&r.session.agentTaskRev)
		}
	})
}

func (r *generationStreamRun) onFinished(detail runtime.UsageDetail, reason string) {
	r.flush(func() {
		r.session.generation.FinishReason = reason
		r.session.finishGenerationStats(detail)
		r.session.finishStream(r.host, r.assistantID, r.model)
		if runtime.TruncatedFinish(reason) {
			r.host.Toast("本轮输出触及上限，内容可能不完整；可提高单次输出上限或分段续写。")
		}
		r.host.bumpSignal(&r.session.chatRev)
	})
}

func (r *generationStreamRun) onError(err error) {
	r.flush(func() {
		r.session.failStream(r.host, r.assistantID, err)
		r.host.bumpSignal(&r.session.chatRev)
	})
}

func (s *Session) capturePromptInputs(host generationPromptHost, history []models.ChatMessage, budget runtime.Budget, clone bool) runtime.PromptInputs {
	in := runtime.PromptInputs{
		ProjectID:                s.Project.ID,
		AssistantSupplement:      s.Payload.AssistantSupplement,
		SelectedStyleSkillID:     s.Payload.SelectedStyleSkillID,
		BodyText:                 s.Body.String(),
		BodyPromptSendWhole:      s.Payload.BodyPromptSendWhole,
		BodyPromptTailCodePoints: s.Payload.BodyPromptTailCodePoints,
		ExistingAnchorHash:       s.Payload.ContinuationAnchorPrefixHash,
		Budget:                   budget,
		SourceWS:                 host.Workspace(),
	}
	if s.Payload.BodyPromptStartCodePoint != nil {
		start := *s.Payload.BodyPromptStartCodePoint
		in.BodyPromptStartCodePoint = &start
	}
	if s.Payload.BodyPromptEndCodePoint != nil {
		end := *s.Payload.BodyPromptEndCodePoint
		in.BodyPromptEndCodePoint = &end
	}
	if s.Payload.ContinuationAnchor != nil {
		anchor := *s.Payload.ContinuationAnchor
		in.ContinuationAnchor = &anchor
	}
	if s.BodyWindow != nil {
		window := s.BodyWindow.Clone()
		in.Window = &window
	}
	if host.agentModeEnabled() {
		in.AgentMode = true
		in.Agent = host.activeAgentProfile()
	}
	if clone {
		in.World = s.Payload.World.Clone()
		in.EnabledUniverseIDs = slices.Clone(s.Payload.EnabledUniverseEntryIDs)
		in.LocalSources = slices.Clone(s.Payload.LocalSourceDocuments)
		in.SharedSources = host.promptSources(s, true)
		in.Settings = host.snapshot()
		in.History = models.CloneChatMessages(history)
		in.WritingPlan = models.ClonePlan(s.Payload.ActiveWritingPlan())
	} else {
		in.World = s.Payload.World
		in.EnabledUniverseIDs = s.Payload.EnabledUniverseEntryIDs
		in.LocalSources = s.Payload.LocalSourceDocuments
		in.SharedSources = host.promptSources(s, false)
		in.Settings = host.liveSnapshot()
		in.History = history
		in.WritingPlan = s.Payload.ActiveWritingPlan()
	}
	return in
}

type enhancedRun struct {
	controller  *writerController
	session     *Session
	runID       uint64
	assistantID string
	input       enhance.Input
	settings    models.AppSettings
	provider    models.ProviderSetting
	apiKey      string
}

func (r enhancedRun) execute(ctx context.Context) {
	writingModel := runtime.ResolveRoleModel(r.settings, r.provider, models.ModelRolePrimary)
	_, _, remoteEnabled := r.controller.app.providerRuntime().RemoteCore()
	var (
		res enhance.Result
		err error
	)
	if strings.HasPrefix(writingModel, "core-local/") && remoteEnabled {
		reviewModel := runtime.ResolveRoleModel(r.settings, r.provider, models.ModelRoleStyleEdit)
		res, err = r.controller.app.providerRuntime().RunRemoteEnhancedWriting(ctx, r.session.Project.ID, r.input, writingModel, reviewModel, r.reportSteps)
	} else {
		res, err = r.controller.app.providerRuntime().RunEnhancedWriting(ctx, r.settings, r.provider, r.apiKey, r.input, r.reportSteps)
	}
	r.controller.app.Update(func() {
		r.finish(res, err)
	})
}

func (r enhancedRun) reportSteps(steps []enhance.Step) {
	done := enhancedCompletedSteps(steps)
	r.controller.app.tasks.Progress(taskrun.KindEnhancedWriting, r.runID, done, len(steps), fmt.Sprintf("阶段 %d/%d", done, len(steps)), "")
	r.controller.app.Update(func() {
		if r.controller.enhancedRunSeq != r.runID {
			return
		}
		r.controller.enhancedSteps = steps
		bumpRevSignal(r.controller.app, &r.session.chatRev)
	})
}

func enhancedCompletedSteps(steps []enhance.Step) int {
	done := 0
	for _, st := range steps {
		if st.Status == enhance.StepDone || st.Status == enhance.StepSkipped {
			done++
		}
	}
	return done
}

func (r enhancedRun) finish(res enhance.Result, err error) {
	if r.controller.enhancedRunSeq != r.runID {
		return
	}
	r.controller.enhancedRunning = false
	r.controller.enhancedCancel = nil
	switch {
	case err != nil:
		r.failGeneration(err)
	case strings.TrimSpace(res.FinalText) == "":
		r.failEmptyResult()
	default:
		r.applyResult(res)
	}
}

func (r enhancedRun) failGeneration(err error) {
	if runtime.IsCancelled(err) {
		r.controller.app.tasks.Cancel(taskrun.KindEnhancedWriting, r.runID)
		r.controller.app.Toast("已取消增强创作")
	} else {
		r.controller.app.tasks.Fail(taskrun.KindEnhancedWriting, r.runID, err.Error())
		r.controller.app.Toast("增强模式失败：" + err.Error())
	}
	r.dropEmptyVariant()
}

func (r enhancedRun) failEmptyResult() {
	r.controller.app.tasks.Fail(taskrun.KindEnhancedWriting, r.runID, "增强模式未生成有效正文")
	r.controller.app.Toast("增强模式未生成有效正文")
	r.dropEmptyVariant()
}

func (r enhancedRun) dropEmptyVariant() {
	runtime.DropEmptyAssistantVariant(&r.session.Payload, r.assistantID)
	r.session.scheduleSave(r.controller.app)
	bumpRevSignal(r.controller.app, &r.session.chatRev)
}

func (r enhancedRun) applyResult(res enhance.Result) {
	if idx := runtime.MessageIndex(&r.session.Payload, r.assistantID); idx >= 0 {
		msg := &r.session.Payload.Messages[idx]
		msg.SetContent(res.FinalText)
		msg.Enhanced = true
		msg.NPCNotes = slices.Clone(res.NPCNotes)
		if res.WritingModel != "" {
			m := res.WritingModel
			msg.Model = &m
		}
	}
	r.controller.enhancedSteps = res.Steps
	r.controller.recordEnhancedResult(res)
	r.controller.app.tasks.Complete(taskrun.KindEnhancedWriting, r.runID, res.StatusNote)
	r.session.scheduleSave(r.controller.app)
	bumpRevSignal(r.controller.app, &r.session.chatRev)
}
