package app

import (
	"context"
	"strings"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/engine/runtime"
)

// streamBatchWindow coalesces provider chunks into one UI update per display
// frame (~31 ms) while a reply streams into a window.
const streamBatchWindow = time.Second / 32

type streamDeltaKind uint8

const (
	streamDeltaContent streamDeltaKind = iota
	streamDeltaReasoning
)

type streamDeltaPart struct {
	kind streamDeltaKind
	text []byte
}

// streamDeltaBatch accumulates the chunks a provider sent during one frame
// window so the UI thread receives a single update.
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
	if b.visibleChunks > 0 {
		s.bumpStreamRev(a)
	}
	if b.reasoningChunks > 0 {
		s.bumpReasoningStreamRev(a)
	}
	if phaseChanged {
		bumpRevSignal(a, &a.agentTaskRev)
	}
}

// applyStreamPart folds one content or reasoning delta into the live session
// and reports whether the agent phase changed.
func (s *Session) applyStreamPart(a *App, assistantID string, kind streamDeltaKind, text string) bool {
	s.noteGenerationDelta(text)
	phaseChanged := false
	if a.agentMode && s.AgentTask.Visible {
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

// truncatedFinish reports the finish reasons that mean the provider stopped at
// the output limit rather than at a natural end.
func truncatedFinish(reason string) bool {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "length", "max_tokens", "max_output_tokens", "max_tokens_reached":
		return true
	}
	return false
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
	// Sending is the author leaving the transcript to work again, so multi-select
	// closes when a generation starts.
	a.exitChatSelection()
	a.withdrawn = nil
	userMessage := models.NewChatMessage(models.RoleUser, text)
	assistant := models.NewChatMessage(models.RoleAssistant, "")
	s.Payload.Messages = append(s.Payload.Messages, userMessage, assistant)
	s.setDraft("")
	s.startGeneration(a, assistant.ID, s.Payload.Messages[:len(s.Payload.Messages)-1], provider, budget)
}

// Regenerate adds a variant to an assistant message and streams it with the
// history that preceded that message.
func (s *Session) Regenerate(a *App, messageID string) {
	if s.Streaming {
		return
	}
	index := s.messageIndex(messageID)
	if index <= 0 || s.Payload.Messages[index].Role != models.RoleAssistant {
		return
	}
	provider, budget, ok := s.generationPreflight(a)
	if !ok {
		return
	}
	message := &s.Payload.Messages[index]
	message.AddVariant("")
	a.withdrawn = nil
	// Regeneration clears the interrupted marker, so the new reply is not shown as
	// interrupted after a stop of an earlier attempt.
	s.clearInterrupted(messageID)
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
	s.StreamError = ""
	s.StreamStopped = false
	s.dropStreamBuffers()
	s.Streaming = true
	s.StreamingMessageID = assistantID
	s.streamRun++
	run := s.streamRun
	generatingID := assistantID
	s.Payload.GeneratingMessageID = &generatingID
	bumpRevSignal(a, &a.writerChatRev)

	model := provider.ResolvedModel()
	if a.agentMode {
		if override := strings.TrimSpace(a.activeAgentProfile().ModelOverride); override != "" && override != model {
			model = override
			if overrideBudget, err := runtime.MakeBudget(a.settings, model, a.settings.ContextWindowTokens); err == nil {
				budget = overrideBudget
			}
		}
	}
	providerCopy := *provider
	apiKey := a.providerAPIKey(provider)
	streamByDefault := a.settings.StreamByDefault
	launch := generationLaunch{
		app:             a,
		assistantID:     assistantID,
		model:           model,
		provider:        providerCopy,
		apiKey:          apiKey,
		streamByDefault: streamByDefault,
		budget:          budget,
		run:             run,
	}

	if a.window == nil {
		launch.assembled = assemblePrompt(s.capturePromptInputs(a, history, budget, false))
		if s.streamRun != run || !s.Streaming {
			return
		}
		s.launchGeneration(launch)
		return
	}

	inputs := s.capturePromptInputs(a, history, budget, true)
	go func() {
		assembled := assemblePrompt(inputs)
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
	assembled       promptAssembly
}

// launchGeneration installs the assembled prompt on the UI thread and starts
// the provider request.
func (s *Session) launchGeneration(launch generationLaunch) {
	a := launch.app
	assembled := launch.assembled
	s.applyPromptAssembly(assembled)
	if assembled.bodyLoadErr != nil {
		a.Toast("正文分页读取失败，本次只发送编辑窗口：" + assembled.bodyLoadErr.Error())
	}
	snapshot := models.RequestSnapshot{
		ID:                       models.NewID(),
		CreatedAt:                models.Now(),
		ModelID:                  launch.model,
		SourceIDs:                assembled.sourceIDs,
		Messages:                 assembled.messages,
		EstimatedInputTokens:     assembled.estimatedTokens,
		OmittedHistoryMessages:   assembled.omittedHistory,
		InputBudgetTokens:        launch.budget.InputBudget,
		ModelContextWindowTokens: launch.budget.ContextWindow,
		OutputReserveTokens:      launch.budget.ReservedOutput,
	}
	s.Payload.RequestSnapshots = append(s.Payload.RequestSnapshots, snapshot)
	trimRequestSnapshots(&s.Payload)
	s.scheduleSave(a)

	maxTokens := launch.provider.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	params := runtime.ChatParams{
		Provider:          launch.provider,
		APIKey:            launch.apiKey,
		Model:             launch.model,
		Messages:          assembled.messages,
		Stream:            launch.provider.Stream && launch.streamByDefault,
		Temperature:       launch.provider.Temperature,
		MaxTokens:         maxTokens,
		SendStreamOptions: true,
	}

	ctx, cancel := context.WithCancel(a.lifecycleContext())
	s.StreamCancel = cancel
	s.beginGeneration(launch.model)
	if a.agentMode {
		ag := a.activeAgentProfile()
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

	if !params.Stream {
		go func() {
			defer cancel()
			text, err := a.ai.CompleteChat(ctx, params)
			a.Update(func() {
				if s.streamRun != launch.run {
					return
				}
				if err != nil {
					s.failStream(a, launch.assistantID, err)
				} else {
					s.appendContent(launch.assistantID, text)
					s.finishStream(a, launch.assistantID, launch.model)
				}
				bumpRevSignal(a, &a.writerChatRev)
			})
		}()
		return
	}

	go func() {
		defer cancel()
		events := a.ai.StreamChat(ctx, params)
		s.consumeGenerationStream(generationStream{
			app:         a,
			assistantID: launch.assistantID,
			model:       launch.model,
			run:         launch.run,
			events:      events,
			batchMode:   a.window != nil,
		})
	}()
}

type generationStream struct {
	app         *App
	assistantID string
	model       string
	run         int
	events      <-chan runtime.ChatEvent
	batchMode   bool
}

// consumeGenerationStream is the one event dispatch for headless and windowed
// streams. Headless sessions flush immediately; a window coalesces deltas
// between frame ticks while sharing the same terminal handling.
func (s *Session) consumeGenerationStream(gen generationStream) {
	a, assistantID, model, run := gen.app, gen.assistantID, gen.model, gen.run
	events := gen.events
	batchMode := gen.batchMode
	var ticker *time.Ticker
	var tick <-chan time.Time
	if batchMode {
		ticker = time.NewTicker(streamBatchWindow)
		defer ticker.Stop()
		tick = ticker.C
	}
	batch := streamDeltaBatch{}
	flush := func(then func()) {
		if batch.empty() && then == nil {
			return
		}
		pending := batch
		batch = streamDeltaBatch{}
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
	for {
		select {
		case <-tick:
			flush(nil)
		case event, ok := <-events:
			if !ok {
				flush(func() {
					s.finishStream(a, assistantID, model)
					bumpRevSignal(a, &a.writerChatRev)
				})
				return
			}
			switch event.Kind {
			case runtime.ChatEventDelta:
				batch.add(streamDeltaContent, event.Text)
				if !batchMode {
					flush(nil)
				}
			case runtime.ChatEventReasoning:
				batch.add(streamDeltaReasoning, event.Text)
				if !batchMode {
					flush(nil)
				}
			case runtime.ChatEventFinished:
				detail, reason := event.Detail, event.Reason
				flush(func() {
					s.finishGenerationStats(detail)
					s.finishStream(a, assistantID, model)
					if truncatedFinish(reason) {
						a.Toast("本轮输出触及上限，内容可能不完整；可提高单次输出上限或分段续写。")
					}
					bumpRevSignal(a, &a.writerChatRev)
				})
				return
			case runtime.ChatEventError:
				streamErr := event.Err
				flush(func() {
					s.failStream(a, assistantID, streamErr)
					bumpRevSignal(a, &a.writerChatRev)
				})
				return
			}
		}
	}
}
