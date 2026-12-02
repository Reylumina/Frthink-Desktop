package app

import (
	"context"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
	"frthink/internal/core/prompts"
)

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
	a.storyChoicesOpen = false
	// Sending is the author leaving the transcript to work again, so multi-select
	// closes the way it does on iOS when a generation starts.
	a.exitChatSelection()
	userMessage := models.NewChatMessage(models.RoleUser, text)
	assistant := models.NewChatMessage(models.RoleAssistant, "")
	s.Payload.Messages = append(s.Payload.Messages, userMessage, assistant)
	s.Draft = ""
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
	// iOS clears the marker before regenerating, so the new reply is not shown as
	// interrupted after a stop of an earlier attempt.
	s.clearInterrupted(messageID)
	s.startGeneration(a, messageID, s.Payload.Messages[:index], provider, budget)
}

func (s *Session) generationPreflight(a *App) (*models.ProviderSetting, llm.Budget, bool) {
	provider := a.settings.ActiveProvider()
	if provider == nil {
		a.Toast("先在设置里添加 AI 服务商")
		return nil, llm.Budget{}, false
	}
	if a.providerAPIKey(provider) == "" {
		a.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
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
	s.Streaming = true
	s.StreamingMessageID = assistantID
	generatingID := assistantID
	s.Payload.GeneratingMessageID = &generatingID

	messages := s.requestMessagesWithBudget(a, history, budget)
	snapshot := models.RequestSnapshot{
		ID:                       models.NewID(),
		CreatedAt:                models.Now(),
		ModelID:                  provider.ResolvedModel(),
		SourceIDs:                s.lastSourceIDs,
		Messages:                 messages,
		EstimatedInputTokens:     llm.EstimateMessages(messages),
		InputBudgetTokens:        budget.InputBudget,
		ModelContextWindowTokens: budget.ContextWindow,
		OutputReserveTokens:      budget.OutputBudget,
	}
	s.Payload.RequestSnapshots = append(s.Payload.RequestSnapshots, snapshot)
	trimRequestSnapshots(&s.Payload)
	s.scheduleSave(a)

	request := llm.NewRequest(provider.ResolvedModel(), messages)
	request.Stream = provider.Stream && a.settings.StreamByDefault
	request.Temperature = provider.Temperature
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens <= 0 {
		request.MaxTokens = 4096
	}
	request.SendStreamOptions = true

	client := a.newProviderClient(provider, a.providerAPIKey(provider))

	ctx, cancel := context.WithCancel(context.Background())
	s.StreamCancel = cancel
	model := provider.ResolvedModel()
	s.beginGeneration(model)

	useTools := a.settings.NativeReadTools && narrative.SupportsNativeReadTools(provider)
	if useTools {
		if _, ok := client.(llm.TurnClient); !ok {
			useTools = false
		}
	}
	if useTools {
		request.Stream = false
		request.Tools = narrative.NarrativeReadToolDefinitions
		manuscript, err := s.FullManuscript(a)
		if err != nil {
			manuscript = s.Editor.String()
		}
		toolContext := narrative.NarrativeToolContext{
			Pages: []string{manuscript}, State: s.NarrativeState,
			LosslessHistory: prompts.LLMMessages(history, a.settings.ReasoningContextPolicy),
		}
		go s.runToolGeneration(a, ctx, cancel, client.(llm.TurnClient), request, assistantID, model, toolContext)
		return
	}

	if !request.Stream {
		go func() {
			defer cancel()
			text, err := client.Complete(ctx, request)
			a.Update(func() {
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

	go func() {
		defer cancel()
		finished := false
		for event := range client.Stream(ctx, request) {
			switch event.Type {
			case llm.EventDelta:
				delta := event.Text
				a.Update(func() {
					s.noteGenerationDelta(delta)
					s.appendContent(assistantID, delta)
					s.checkpointDuringGeneration(a)
					a.Invalidate()
				})
			case llm.EventReasoning:
				reasoning := event.Text
				a.Update(func() {
					s.noteGenerationDelta(reasoning)
					s.appendReasoning(assistantID, reasoning)
					s.checkpointDuringGeneration(a)
					a.Invalidate()
				})
			case llm.EventFinished:
				finished = true
				detail := event.Detail
				a.Update(func() {
					s.finishGenerationStats(detail)
					s.finishStream(a, assistantID, model)
					a.Invalidate()
				})
			case llm.EventError:
				finished = true
				streamErr := event.Err
				a.Update(func() {
					s.failStream(a, assistantID, streamErr)
					a.Invalidate()
				})
			}
		}
		if !finished {
			a.Update(func() {
				s.finishStream(a, assistantID, model)
				a.Invalidate()
			})
		}
	}()
}

// runToolGeneration executes up to two read-only tool turns, then writes the
// final answer into the assistant message. It stays non-streaming while a
// tool result is pending because the next request depends on it.
func (s *Session) runToolGeneration(a *App, ctx context.Context, cancel context.CancelFunc, client llm.TurnClient, request llm.Request, assistantID, model string, toolContext narrative.NarrativeToolContext) {
	defer cancel()
	for step := 0; step <= narrative.MaxReadToolStepsPerTurn; step++ {
		turn, err := client.CompleteTurn(ctx, request)
		if err != nil {
			a.Update(func() {
				s.failStream(a, assistantID, err)
				a.Invalidate()
			})
			return
		}
		if len(turn.Calls) == 0 {
			s.finishToolTurn(a, assistantID, model, turn)
			return
		}
		if step == narrative.MaxReadToolStepsPerTurn {
			s.finishToolTurn(a, assistantID, model, llm.TurnResult{
				Text: "只读检索达到步数上限，请缩小问题范围后重试。",
			})
			return
		}
		request.Messages = append(request.Messages, models.LLMMessage{
			Role: "assistant", Content: turn.Text, ReasoningContent: turn.Reasoning, ToolCalls: turn.Calls,
		})
		for _, call := range turn.Calls {
			execution := narrative.ExecuteReadTool(call, toolContext)
			request.Messages = append(request.Messages, models.LLMMessage{
				Role: "tool", Content: execution.Output, ToolCallID: call.ID,
			})
		}
	}
}

func (s *Session) finishToolTurn(a *App, assistantID, model string, turn llm.TurnResult) {
	a.Update(func() {
		if turn.Reasoning != "" {
			s.appendReasoning(assistantID, turn.Reasoning)
		}
		if turn.Text != "" {
			s.appendContent(assistantID, turn.Text)
		}
		s.finishStream(a, assistantID, model)
		a.Invalidate()
	})
}
