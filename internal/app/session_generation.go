package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"frthink/internal/core/models"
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

func (b *streamDeltaBatch) empty() bool { return len(b.parts) == 0 }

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

func (b streamDeltaBatch) apply(s *Session, a *App, assistantID string) {
	if b.empty() {
		return
	}
	s.generation.VisibleChunks += b.visibleChunks
	s.generation.ReasoningChunks += b.reasoningChunks
	phaseChanged := false
	for _, part := range b.parts {
		if s.applyStreamPart(a, assistantID, part.kind, string(part.text)) {
			phaseChanged = true
		}
	}
	s.checkpointDuringGeneration(a)
	if b.visibleChunks > 0 || b.reasoningChunks > 0 {
		if s.StreamRetryNotice != "" || hasStreamFault(s) {
			s.StreamRetryNotice = ""
			clearStreamFault(s)
			bumpRevSignal(a, &a.writer.writerChatRev)
		}
	}
	if b.visibleChunks > 0 {
		s.bumpStreamRev(a)
	}
	if b.reasoningChunks > 0 {
		s.bumpReasoningStreamRev(a)
	}
	if phaseChanged {
		bumpRevSignal(a, &a.settingsCtrl.agentTaskRev)
	}
}

func (s *Session) applyStreamPart(a *App, assistantID string, kind streamDeltaKind, text string) bool {
	s.noteGenerationDelta(text)
	phaseChanged := false
	if a.settingsCtrl.agentMode && s.AgentTask.Visible {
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
func (s *Session) Send(a *App) {
	if s.Streaming {
		return
	}
	text := strings.TrimSpace(s.draftText())
	if text == "" {
		return
	}
	provider, budget, ok := s.generationPreflight(a)
	if !ok {
		return
	}
	a.writer.exitChatSelection()
	a.writer.withdrawn = nil
	assistantID, historyLen := runtime.PrepareSend(&s.Payload, text)
	s.setDraft("")
	s.startGeneration(a, assistantID, s.Payload.Messages[:historyLen], provider, budget)
}

// Regenerate adds a variant to an assistant message and streams it with the
// history that preceded that message.
func (s *Session) Regenerate(a *App, messageID string) {
	if s.Streaming {
		return
	}
	provider, budget, ok := s.generationPreflight(a)
	if !ok {
		return
	}
	index, ok := runtime.PrepareRegenerate(&s.Payload, messageID)
	if !ok {
		return
	}
	a.writer.withdrawn = nil
	s.startGeneration(a, messageID, s.Payload.Messages[:index], provider, budget)
}

func (s *Session) generationPreflight(a *App) (*models.ProviderSetting, runtime.Budget, bool) {
	provider, _, ok := a.readyProvider(a.settings.ActiveProvider())
	if !ok {
		return nil, runtime.Budget{}, false
	}
	budget, err := runtime.MakeBudget(a.settings, provider.ResolvedModel(), a.settings.ContextWindowTokens)
	if err != nil {
		a.Toast(err.Error())
		return nil, runtime.Budget{}, false
	}
	return provider, budget, true
}

func (s *Session) startGeneration(
	a *App,
	assistantID string,
	history []models.ChatMessage,
	provider *models.ProviderSetting,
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
	bumpRevSignal(a, &a.writer.writerChatRev)

	model := runtime.ResolveRoleModel(a.settings, *provider, models.ModelRolePrimary)
	if a.settingsCtrl.agentMode {
		if override := strings.TrimSpace(a.settingsCtrl.activeAgentProfile().ModelOverride); override != "" && override != model {
			model = override
			if overrideBudget, err := runtime.MakeBudget(a.settings, model, a.settings.ContextWindowTokens); err == nil {
				budget = overrideBudget
			}
		}
	}
	launch := generationLaunch{
		app:             a,
		assistantID:     assistantID,
		model:           model,
		provider:        *provider,
		apiKey:          a.providerCtrl.providerAPIKey(provider),
		streamByDefault: a.settings.StreamByDefault,
		budget:          budget,
		run:             run,
	}

	if a.window == nil {
		launch.assembled = runtime.AssembleChatPrompt(s.capturePromptInputs(a, history, budget, false))
		if s.streamRun != run || !s.Streaming {
			return
		}
		s.launchGeneration(launch)
		return
	}

	inputs := s.capturePromptInputs(a, history, budget, true)
	go func() {
		assembled := runtime.AssembleChatPrompt(inputs)
		a.runOnUI(func() {
			if s.streamRun != run || !s.Streaming {
				return
			}
			launch.assembled = assembled
			s.launchGeneration(launch)
		})
	}()
}

type generationLaunch struct {
	app             *App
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
	a := launch.app
	assembled := launch.assembled
	s.lastSourceIDs = assembled.SourceIDs
	if assembled.AnchorHashSet {
		s.Payload.ContinuationAnchorPrefixHash = assembled.AnchorHash
	}
	if assembled.BodyLoadErr != nil {
		a.Toast("正文分页读取失败，本次只发送编辑窗口：" + assembled.BodyLoadErr.Error())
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
	s.scheduleSave(a)

	maxTokens := launch.provider.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	job := runtime.GenerationJob{
		TaskRef:      launch.assistantID,
		OutputBudget: a.settings.ReservedOutputTokens,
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
	if a.window != nil {
		job.RetryPolicy = runtime.DefaultStreamRetryPolicy()
	}

	ctx, cancel := context.WithCancel(a.lifecycleContext())
	s.StreamCancel = cancel
	s.beginGeneration(launch.model)
	if a.settingsCtrl.agentMode {
		ag := a.settingsCtrl.activeAgentProfile()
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

	batchMode := job.Params.Stream && a.window != nil
	go func() {
		defer cancel()
		s.runGenerationAdapter(ctx, a, job, launch.assistantID, launch.model, launch.run, batchMode)
	}()
}

// runGenerationAdapter runs runtime.RunGeneration and marshals callbacks back
// to the UI thread, coalescing deltas into frame ticks when batchMode is set.
func (s *Session) runGenerationAdapter(
	ctx context.Context,
	a *App,
	job runtime.GenerationJob,
	assistantID, model string,
	run int,
	batchMode bool,
) {
	if !job.Params.Stream {
		var text strings.Builder
		runtime.RunGeneration(ctx, a.ai, job, runtime.GenerationCallbacks{
			OnDelta: func(chunk string) { text.WriteString(chunk) },
			OnFinished: func(runtime.UsageDetail, string) {
				finalText := text.String()
				a.Update(func() {
					if s.streamRun != run {
						return
					}
					if finalText != "" {
						s.appendContent(assistantID, finalText)
					}
					s.finishStream(a, assistantID, model)
					bumpRevSignal(a, &a.writer.writerChatRev)
				})
			},
			OnError: func(err error) {
				a.Update(func() {
					if s.streamRun != run {
						return
					}
					s.failStream(a, assistantID, err)
					bumpRevSignal(a, &a.writer.writerChatRev)
				})
			},
		})
		return
	}

	var mu sync.Mutex
	var batch streamDeltaBatch
	flush := func(then func()) {
		mu.Lock()
		if batch.empty() && then == nil {
			mu.Unlock()
			return
		}
		pending := batch
		batch = streamDeltaBatch{}
		mu.Unlock()
		a.Update(func() {
			if s.streamRun != run {
				return
			}
			pending.apply(s, a, assistantID)
			if then != nil {
				then()
			}
		})
	}

	var stopTick chan struct{}
	if batchMode {
		stopTick = make(chan struct{})
		ticker := time.NewTicker(streamBatchWindow)
		go func() {
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					flush(nil)
				case <-stopTick:
					return
				}
			}
		}()
		defer close(stopTick)
	}

	runtime.RunGeneration(ctx, a.ai, job, runtime.GenerationCallbacks{
		OnDelta: func(text string) {
			mu.Lock()
			batch.add(streamDeltaContent, text)
			mu.Unlock()
			if !batchMode {
				flush(nil)
			}
		},
		OnReasoning: func(text string) {
			mu.Lock()
			batch.add(streamDeltaReasoning, text)
			mu.Unlock()
			if !batchMode {
				flush(nil)
			}
		},
		OnRetry: func(attempt int, maxAttempts int, delay time.Duration, _ runtime.RequestFault) {
			phase := fmt.Sprintf("连接中断，正在恢复（%d/%d）", attempt+1, maxAttempts)
			notice := phase
			if label := runtime.FormatRetryDelay(delay); label != "" {
				notice += " · 等待 " + label
			}
			a.Update(func() {
				if s.streamRun != run {
					return
				}
				s.generation.RetryCount = attempt + 1
				s.StreamRetryNotice = notice
				bumpRevSignal(a, &a.writer.writerChatRev)
				if s.AgentTask.Visible {
					s.AgentTask.Phase = phase
					s.recordAgentTaskEvent("running", phase)
					bumpRevSignal(a, &a.settingsCtrl.agentTaskRev)
				}
			})
		},
		OnFinished: func(detail runtime.UsageDetail, reason string) {
			flush(func() {
				s.generation.FinishReason = reason
				s.finishGenerationStats(detail)
				s.finishStream(a, assistantID, model)
				if runtime.TruncatedFinish(reason) {
					a.Toast("本轮输出触及上限，内容可能不完整；可提高单次输出上限或分段续写。")
				}
				bumpRevSignal(a, &a.writer.writerChatRev)
			})
		},
		OnError: func(err error) {
			flush(func() {
				s.failStream(a, assistantID, err)
				bumpRevSignal(a, &a.writer.writerChatRev)
			})
		},
	})
}

func (s *Session) requestMessagesWithBudget(a *App, history []models.ChatMessage, budget runtime.Budget) []models.LLMMessage {
	assembled := runtime.AssembleChatPrompt(s.capturePromptInputs(a, history, budget, false))
	s.lastSourceIDs = assembled.SourceIDs
	if assembled.AnchorHashSet {
		s.Payload.ContinuationAnchorPrefixHash = assembled.AnchorHash
	}
	if assembled.BodyLoadErr != nil {
		a.Toast("正文分页读取失败，本次只发送编辑窗口：" + assembled.BodyLoadErr.Error())
	}
	return assembled.Messages
}

func (s *Session) capturePromptInputs(a *App, history []models.ChatMessage, budget runtime.Budget, clone bool) runtime.PromptInputs {
	in := runtime.PromptInputs{
		ProjectID:                s.Project.ID,
		AssistantSupplement:      s.Payload.AssistantSupplement,
		SelectedStyleSkillID:     s.Payload.SelectedStyleSkillID,
		BodyText:                 s.Body.String(),
		BodyPromptSendWhole:      s.Payload.BodyPromptSendWhole,
		BodyPromptTailCodePoints: s.Payload.BodyPromptTailCodePoints,
		ExistingAnchorHash:       s.Payload.ContinuationAnchorPrefixHash,
		Budget:                   budget,
		SourceWS:                 a.ws,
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
	if a.settingsCtrl.agentMode {
		in.AgentMode = true
		in.Agent = a.settingsCtrl.activeAgentProfile()
	}
	if clone {
		in.World = models.CloneWorldBook(s.Payload.World)
		in.EnabledUniverseIDs = slices.Clone(s.Payload.EnabledUniverseEntryIDs)
		in.LocalSources = slices.Clone(s.Payload.LocalSourceDocuments)
		in.SharedSources = a.sharedPromptSnapshots(s)
		in.Settings = a.snapshot()
		in.History = models.CloneChatMessages(history)
		in.WritingPlan = models.ClonePlan(s.Payload.ActiveWritingPlan())
	} else {
		in.World = s.Payload.World
		in.EnabledUniverseIDs = s.Payload.EnabledUniverseEntryIDs
		in.LocalSources = s.Payload.LocalSourceDocuments
		in.SharedSources = a.sharedSources.documentsFor(s)
		in.Settings = a.settings
		if a.providers != nil {
			in.Settings.Providers = a.providers.Peek()
		}
		if a.agents != nil {
			in.Settings.Agents = a.agents.Peek()
		}
		in.Settings.SkillProfiles = a.skillProfiles.Peek()
		in.Settings.ChatShortcuts = a.chatShortcuts.Peek()
		in.History = history
		in.WritingPlan = s.Payload.ActiveWritingPlan()
	}
	return in
}

func (a *App) sharedPromptSnapshots(s *Session) []models.LocalSourceDocument {
	if s == nil || len(s.Payload.SharedSourceIDs) == 0 {
		return nil
	}
	docs := make([]models.LocalSourceDocument, 0, len(s.Payload.SharedSourceIDs))
	for _, id := range s.Payload.SharedSourceIDs {
		doc := a.sharedSources.byID(id)
		if doc == nil {
			continue
		}
		copied := *doc
		copied.EnabledForPrompt = true
		docs = append(docs, copied)
	}
	return docs
}
