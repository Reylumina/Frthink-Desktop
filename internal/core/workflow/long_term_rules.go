package workflow

import (
	"cmp"
	"fmt"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// PendingUserMessages returns the newest user turns that the long-term rules
// log does not cover yet.
func PendingUserMessages(messages []models.ChatMessage, summarized []string, limit int) []models.ChatMessage {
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

// MarkEvaluatedSummaryKeys records evaluated user message keys even when the
// model reports NO_ADDITIONS or unchanged rules, preventing auto-summarization
// from retrying the same turns after every subsequent reply.
func MarkEvaluatedSummaryKeys(w *models.WorldBook, keys []string) {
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

// BuildLongTermRulesRequest returns the prepared summary request, or a
// user-facing status message when the request cannot be sent.
func BuildLongTermRulesRequest(settings models.AppSettings, provider models.ProviderSetting, currentRules string, turns []string) (llm.Request, string) {
	model := cmp.Or(strings.TrimSpace(settings.SummaryModel), provider.ResolvedModel())
	budget, err := llm.MakeBudget(settings, model, settings.ContextWindowTokens)
	if err != nil {
		return llm.Request{}, err.Error()
	}
	messages := []models.LLMMessage{
		models.SystemMessage(prompts.ConversationRulesSystem),
		models.UserMessage(prompts.LongTermRulesUserMessage(currentRules, turns)),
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
		request.MaxTokens = MinCompletionTokens
	}
	request.FailOnLength = true
	return request, ""
}

// ShouldAutoSummarize reports whether the conversation has reached the
// configured share of the active provider's effective input budget.
func ShouldAutoSummarize(settings models.AppSettings, provider models.ProviderSetting, messages []models.ChatMessage) bool {
	if !settings.AutoConversationSummary {
		return false
	}
	budget, err := llm.MakeBudget(settings, provider.ResolvedModel(), settings.ContextWindowTokens)
	if err != nil || budget.EffectiveInputBudget <= 0 {
		return false
	}
	used := llm.EstimateMessages(prompts.LLMMessages(messages, settings.ReasoningContextPolicy))
	threshold := min(max(settings.ConversationSummaryThresholdPercent, 1), 100)
	return used*100 >= budget.EffectiveInputBudget*threshold
}

// ApplyLongTermRulesText applies a raw P54/P55 model response to the world
// book and returns the user-facing status, whether the rules text changed, and
// whether the caller should persist the updated world book state.
func ApplyLongTermRulesText(w *models.WorldBook, raw string, keys []string, nowMillis int64) (status string, changed bool, markSaved bool) {
	text := strings.TrimSpace(raw)
	switch {
	case text == "":
		return "长期规则更新返回了空响应。", false, false
	case IsNoAdditions(text):
		MarkEvaluatedSummaryKeys(w, keys)
		return "长期规则没有变化。", false, true
	default:
		if text == prompts.MarkerNoLongTermRules {
			text = ""
		}
		if !w.ApplySummaryUpdate(text, keys, nowMillis) {
			MarkEvaluatedSummaryKeys(w, keys)
			return "长期规则没有变化。", false, true
		}
		return "长期规则已更新。", true, true
	}
}
