package app

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// longTermRulesUpdate is the desktop half of WorldRulesWorkflow: it folds the
// author's recent requests into the long-term rules log through P54/P55, and
// the log then travels in the writer prompt. The same call serves the manual
// "从最近对话归纳规则" action and the automatic pass after a reply.

// pendingUserMessages returns the newest user turns that the log does not
// cover yet. Messages are keyed by id and content, so an edited turn is new
// work again.
func pendingUserMessages(messages []models.ChatMessage, summarized []string, limit int) []models.ChatMessage {
	done := make(map[string]bool, len(summarized))
	for _, id := range summarized {
		done[id] = true
	}
	out := make([]models.ChatMessage, 0, len(messages))
	for _, message := range messages {
		if message.Role != models.RoleUser || done[message.ID] {
			continue
		}
		if strings.TrimSpace(message.Content()) == "" {
			continue
		}
		out = append(out, message)
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

func (a *App) startLongTermRulesUpdate(s *Session, selected []models.ChatMessage, auto bool) {
	if s == nil || a.session != s || a.rulesTask.active() {
		return
	}
	provider := a.settings.ActiveProvider()
	if provider == nil {
		a.setRulesStatus("先在设置里添加 AI 服务商", auto)
		return
	}
	key := a.providerAPIKey(provider)
	if key == "" && !isLoopbackBaseURL(provider.BaseURLForDisplay()) {
		a.setRulesStatus("先在设置里填写 "+provider.DisplayTitle()+" 的 API Key", auto)
		return
	}
	if selected == nil {
		selected = pendingUserMessages(s.Payload.Messages, s.Payload.World.SummarizedMessageIDs, 12)
	}
	turns := make([]string, 0, len(selected))
	for _, message := range selected {
		if text := strings.TrimSpace(message.Content()); text != "" {
			turns = append(turns, text)
		}
	}
	if len(turns) == 0 {
		message := "还没有可整理的用户消息。先在码字机里提出写作要求，再来更新长期规则。"
		if len(s.Payload.Messages) > 0 {
			message = "没有新的用户消息可整理，已经整理过的对话不会重复发送。"
		}
		a.setRulesStatus(message, auto)
		return
	}
	request, status := a.buildLongTermRulesRequest(s, provider, turns)
	if status != "" {
		a.setRulesStatus(status, auto)
		return
	}

	ctx, cancel := context.WithTimeout(a.lifecycleContext(), 120*time.Second)
	run := a.rulesTask.begin(cancel)
	a.rulesAuto = auto
	a.rulesStatus = "正在归纳长期规则…"
	client := a.newProviderClient(provider, key)
	keys := make([]string, 0, len(selected))
	for _, message := range selected {
		keys = append(keys, models.SummaryKey{}.MessageKey(message.ID, message.Content()))
	}
	go func() {
		defer cancel()
		started := time.Now()
		raw, err := client.Complete(ctx, request)
		a.applyLongTermRulesResult(ctx, s, run, raw, err, keys, auto, started)
	}()
}

// buildLongTermRulesRequest returns the prepared request, or a user-facing
// status message when the request cannot be sent.
func (a *App) buildLongTermRulesRequest(s *Session, provider *models.ProviderSetting, turns []string) (llm.Request, string) {
	model := cmp.Or(strings.TrimSpace(a.settings.SummaryModel), provider.ResolvedModel())
	contextWindow := a.settings.ContextWindowTokens
	budget, err := llm.MakeBudget(a.settings, model, contextWindow)
	if err != nil {
		return llm.Request{}, err.Error()
	}
	messages := []models.LLMMessage{
		models.SystemMessage(prompts.ConversationRulesSystem),
		models.UserMessage(prompts.LongTermRulesUserMessage(s.Payload.World.LongTermRules, turns)),
	}
	if estimated := llm.EstimateMessages(messages); budget.EffectiveInputBudget > 0 && estimated > budget.EffectiveInputBudget {
		return llm.Request{}, fmt.Sprintf("摘要请求超过预算：估算 %d token，上限 %d token，没有发送请求。",
			estimated, budget.EffectiveInputBudget)
	}
	request := llm.NewRequest(model, messages)
	request.Stream = false
	request.Temperature = provider.Temperature
	request.MaxTokens = min(provider.MaxTokens, 4096)
	if request.MaxTokens <= 0 {
		request.MaxTokens = minCompletionTokens
	}
	request.FailOnLength = true
	return request, ""
}

func (a *App) applyLongTermRulesResult(
	ctx context.Context,
	s *Session,
	run uint64,
	raw string,
	err error,
	keys []string,
	auto bool,
	started time.Time,
) {
	a.Update(func() {
		current := a.rulesTask.current(run)
		if current {
			a.rulesTask.finish(run)
		}
		if !current || a.session != s {
			a.Invalidate()
			return
		}
		if err != nil {
			if ctx.Err() == context.Canceled {
				a.rulesStatus = "已停止归纳"
			} else {
				a.rulesStatus = "归纳失败：" + err.Error()
				a.recordDiagnostic(models.DiagnosticEvent{
					Operation: "long_term_rules",
					Stage:     "complete",
					Result:    "error",
					Failure:   err.Error(),
					ElapsedMs: time.Since(started).Milliseconds(),
				})
				if auto {
					a.Toast("归纳长期规则失败：" + err.Error())
				}
			}
			a.Invalidate()
			return
		}
		a.recordDiagnostic(models.DiagnosticEvent{
			Operation: "long_term_rules",
			Stage:     "complete",
			Result:    "ok",
			ElapsedMs: time.Since(started).Milliseconds(),
		})
		text := strings.TrimSpace(raw)
		switch {
		case text == "":
			a.rulesStatus = "长期规则更新返回了空响应。"
		case isNoAdditions(text):
			markEvaluatedSummaryKeys(&s.Payload.World, keys)
			s.scheduleSave(a)
			a.rulesStatus = "长期规则没有变化。"
		default:
			if text == prompts.MarkerNoLongTermRules {
				text = ""
			}
			if !s.Payload.World.ApplySummaryUpdate(text, keys, models.Now().Millis()) {
				markEvaluatedSummaryKeys(&s.Payload.World, keys)
				s.scheduleSave(a)
				a.rulesStatus = "长期规则没有变化。"
				break
			}
			s.scheduleSave(a)
			s.SaveNow(a)
			a.rulesStatus = "长期规则已更新。"
			if !auto {
				a.Toast("长期规则已更新。")
			}
		}
		a.Invalidate()
	})
}

func (a *App) setRulesStatus(message string, auto bool) {
	a.rulesStatus = message
	if !auto {
		a.Toast(message)
	}
}

func (a *App) stopLongTermRulesUpdate() {
	a.rulesTask.stop()
	a.rulesStatus = "已停止归纳"
	a.Invalidate()
}

// maybeAutoSummarize runs after a reply when the conversation has reached the
// configured share of the input budget. It is silent on success; a failure
// leaves the current log in place.
func (a *App) maybeAutoSummarize(s *Session) {
	if s == nil || a.session != s || !a.settings.AutoConversationSummary || a.rulesTask.active() {
		return
	}
	provider := a.settings.ActiveProvider()
	if provider == nil || (a.providerAPIKey(provider) == "" && !isLoopbackBaseURL(provider.BaseURLForDisplay())) {
		return
	}
	contextWindow := a.settings.ContextWindowTokens
	budget, err := llm.MakeBudget(a.settings, provider.ResolvedModel(), contextWindow)
	if err != nil || budget.EffectiveInputBudget <= 0 {
		return
	}
	used := llm.EstimateMessages(prompts.LLMMessages(s.Payload.Messages, a.settings.ReasoningContextPolicy))
	threshold := min(max(a.settings.ConversationSummaryThresholdPercent, 1), 100)
	if used*100 < budget.EffectiveInputBudget*threshold {
		return
	}
	pending := pendingUserMessages(s.Payload.Messages, s.Payload.World.SummarizedMessageIDs, 12)
	if len(pending) == 0 {
		return
	}
	a.startLongTermRulesUpdate(s, pending, true)
}

// markEvaluatedSummaryKeys records evaluated user message keys even when the
// model reports NO_ADDITIONS or unchanged rules, preventing auto-summarization
// from retrying the same turns after every subsequent reply.
func markEvaluatedSummaryKeys(w *models.WorldBook, keys []string) {
	if len(keys) == 0 {
		return
	}
	seenKey := make(map[string]struct{}, len(w.SummarySourceMessageKeys))
	for _, k := range w.SummarySourceMessageKeys {
		seenKey[k] = struct{}{}
	}
	seenID := make(map[string]struct{}, len(w.SummarizedMessageIDs))
	for _, id := range w.SummarizedMessageIDs {
		seenID[id] = struct{}{}
	}
	for _, key := range keys {
		if _, ok := seenKey[key]; !ok {
			w.SummarySourceMessageKeys = append(w.SummarySourceMessageKeys, key)
			seenKey[key] = struct{}{}
		}
		id := key
		if sep := strings.IndexByte(key, ':'); sep > 0 {
			id = key[:sep]
		}
		if id != "" {
			if _, ok := seenID[id]; !ok {
				w.SummarizedMessageIDs = append(w.SummarizedMessageIDs, id)
				seenID[id] = struct{}{}
			}
		}
	}
}
