package app

import (
	"context"
	"strings"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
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
		a.Invalidate()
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
	text := strings.TrimSpace(s.Draft)
	if text == "" {
		return
	}
	provider, budget, ok := s.generationPreflight(a)
	if !ok {
		return
	}
	// Sending is the author leaving the transcript to work again, so multi-select
	// closes the way it does on iOS when a generation starts.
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
	// iOS clears the marker before regenerating, so the new reply is not shown as
	// interrupted after a stop of an earlier attempt.
	s.clearInterrupted(messageID)
	s.startGeneration(a, messageID, s.Payload.Messages[:index], provider, budget)
}

func (s *Session) generationPreflight(a *App) (*models.ProviderSetting, llm.Budget, bool) {
	provider, _, ok := a.readyProvider(a.settings.ActiveProvider())
	if !ok {
		return nil, llm.Budget{}, false
	}
	budget, err := llm.MakeBudget(a.settings, provider.ResolvedModel(), a.settings.ContextWindowTokens)
	if err != nil {
		a.Toast(err.Error())
		return nil, llm.Budget{}, false
	}
	return provider, budget, true
}

func (s *Session) startGeneration(
	a *App,
	assistantID string,
	history []models.ChatMessage,
	provider *models.ProviderSetting,
	budget llm.Budget,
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
	a.Invalidate()

	model := provider.ResolvedModel()
	if a.agentMode {
		if override := strings.TrimSpace(a.activeAgentProfile().ModelOverride); override != "" && override != model {
			model = override
			if overrideBudget, err := llm.MakeBudget(a.settings, model, a.settings.ContextWindowTokens); err == nil {
				budget = overrideBudget
			}
		}
	}
	providerCopy := *provider
	apiKey := a.providerAPIKey(provider)
	streamByDefault := a.settings.StreamByDefault

	if a.window == nil {
		assembled := assemblePrompt(s.capturePromptInputs(a, history, budget, false))
		if s.streamRun != run || !s.Streaming {
			return
		}
		s.launchGeneration(a, assistantID, model, providerCopy, apiKey, streamByDefault, budget, run, assembled)
		return
	}

	inputs := s.capturePromptInputs(a, history, budget, true)
	go func() {
		assembled := assemblePrompt(inputs)
		a.runOnUI(func() {
			if s.streamRun != run || !s.Streaming {
				return
			}
			s.launchGeneration(a, assistantID, model, providerCopy, apiKey, streamByDefault, budget, run, assembled)
		})
	}()
}

// launchGeneration installs the assembled prompt on the UI thread and starts
// the provider request.
func (s *Session) launchGeneration(
	a *App,
	assistantID, model string,
	provider models.ProviderSetting,
	apiKey string,
	streamByDefault bool,
	budget llm.Budget,
	run int,
	assembled promptAssembly,
) {
	s.applyPromptAssembly(assembled)
	if assembled.bodyLoadErr != nil {
		a.Toast("正文分页读取失败，本次只发送编辑窗口：" + assembled.bodyLoadErr.Error())
	}
	snapshot := models.RequestSnapshot{
		ID:                       models.NewID(),
		CreatedAt:                models.Now(),
		ModelID:                  model,
		SourceIDs:                assembled.sourceIDs,
		Messages:                 assembled.messages,
		EstimatedInputTokens:     assembled.estimatedTokens,
		OmittedHistoryMessages:   assembled.omittedHistory,
		InputBudgetTokens:        budget.InputBudget,
		ModelContextWindowTokens: budget.ContextWindow,
		OutputReserveTokens:      budget.OutputBudget,
	}
	s.Payload.RequestSnapshots = append(s.Payload.RequestSnapshots, snapshot)
	trimRequestSnapshots(&s.Payload)
	s.scheduleSave(a)

	request := llm.NewRequest(model, assembled.messages)
	request.Stream = provider.Stream && streamByDefault
	request.Temperature = provider.Temperature
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens <= 0 {
		request.MaxTokens = 4096
	}
	request.SendStreamOptions = true

	client := a.newProviderClient(&provider, apiKey)

	ctx, cancel := context.WithCancel(a.lifecycleContext())
	s.StreamCancel = cancel
	s.beginGeneration(model)
	if a.agentMode {
		ag := a.activeAgentProfile()
		s.AgentTask = models.AgentTaskUI{
			ID:       models.NewID(),
			Status:   "running",
			Visible:  true,
			CanPause: true,
			Phase:    "准备上下文",
			Summary:  ag.Name + " · " + model,
		}
		s.recordAgentTaskEvent("running", "准备上下文")
	}

	if !request.Stream {
		go func() {
			defer cancel()
			text, err := client.Complete(ctx, request)
			a.Update(func() {
				if s.streamRun != run {
					return
				}
				if err != nil {
					s.failStream(a, assistantID, err)
				} else {
					s.appendContent(assistantID, text)
					s.finishStream(a, assistantID, model)
				}
				a.Invalidate()
			})
		}()
		return
	}

	batchStream := a.window != nil
	go func() {
		defer cancel()
		stream := client.Stream(ctx, request)
		if !batchStream {
			finished := false
			for event := range stream {
				switch event.Type {
				case llm.EventDelta:
					delta := event.Text
					a.Update(func() {
						if s.streamRun != run {
							return
						}
						s.generation.VisibleChunks++
						phaseChanged := s.applyStreamPart(a, assistantID, streamDeltaContent, delta)
						s.checkpointDuringGeneration(a)
						s.bumpStreamRev(a)
						if phaseChanged {
							a.Invalidate()
						}
					})
				case llm.EventReasoning:
					reasoning := event.Text
					a.Update(func() {
						if s.streamRun != run {
							return
						}
						s.generation.ReasoningChunks++
						phaseChanged := s.applyStreamPart(a, assistantID, streamDeltaReasoning, reasoning)
						s.checkpointDuringGeneration(a)
						s.bumpReasoningStreamRev(a)
						if phaseChanged {
							a.Invalidate()
						}
					})
				case llm.EventFinished:
					finished = true
					detail := event.Detail
					reason := event.Reason
					a.Update(func() {
						if s.streamRun != run {
							return
						}
						s.finishGenerationStats(detail)
						s.finishStream(a, assistantID, model)
						if truncatedFinish(reason) {
							a.Toast("本轮输出触及上限，内容可能不完整；可提高单次输出上限或分段续写。")
						}
						a.Invalidate()
					})
				case llm.EventError:
					finished = true
					streamErr := event.Err
					a.Update(func() {
						if s.streamRun != run {
							return
						}
						s.failStream(a, assistantID, streamErr)
						a.Invalidate()
					})
				}
			}
			if !finished {
				a.Update(func() {
					if s.streamRun != run {
						return
					}
					s.finishStream(a, assistantID, model)
					a.Invalidate()
				})
			}
			return
		}

		// Coalesce chunks received within one frame window into a single UI
		// update, flushing on the ticker and immediately before finish, error
		// or channel close.
		batch := streamDeltaBatch{}
		ticker := time.NewTicker(streamBatchWindow)
		defer ticker.Stop()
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
			case event, ok := <-stream:
				if !ok {
					flush(func() {
						s.finishStream(a, assistantID, model)
						a.Invalidate()
					})
					return
				}
				switch event.Type {
				case llm.EventDelta:
					batch.add(streamDeltaContent, event.Text)
				case llm.EventReasoning:
					batch.add(streamDeltaReasoning, event.Text)
				case llm.EventFinished:
					detail := event.Detail
					reason := event.Reason
					flush(func() {
						s.finishGenerationStats(detail)
						s.finishStream(a, assistantID, model)
						if truncatedFinish(reason) {
							a.Toast("本轮输出触及上限，内容可能不完整；可提高单次输出上限或分段续写。")
						}
						a.Invalidate()
					})
					return
				case llm.EventError:
					streamErr := event.Err
					flush(func() {
						s.failStream(a, assistantID, streamErr)
						a.Invalidate()
					})
					return
				}
			case <-ticker.C:
				flush(nil)
			}
		}
	}()
}
