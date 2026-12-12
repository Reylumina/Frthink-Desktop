package app

import (
	"crypto/sha256"
	"encoding/hex"
	"unicode/utf8"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// requestMessagesFor assembles the writer prompt with the current manuscript
// and the history that precedes the assistant message being generated.
func (s *Session) requestMessagesFor(a *App, history []models.ChatMessage) []models.LLMMessage {
	return s.requestMessagesWithBudget(a, history, llm.Budget{})
}

func (s *Session) requestMessagesWithBudget(a *App, history []models.ChatMessage, budget llm.Budget) []models.LLMMessage {
	body, bodyRange := s.promptBody(a)
	sourceDocs := append([]models.LocalSourceDocument(nil), s.Payload.LocalSourceDocuments...)
	sourceDocs = append(sourceDocs, a.sharedDocumentsFor(s)...)
	assembly := prompts.From(
		s.Payload.World,
		body,
		s.Payload.AssistantSupplement,
		a.settings,
		s.Project.ID,
		s.Payload.EnabledUniverseEntryIDs,
		bodyRange,
	).WithSourceDocuments(sourceDocs)
	s.lastSourceIDs = assembly.SourceIDs()
	if a.settings.ExcludeAssistantChatHistory {
		filtered := make([]models.ChatMessage, 0, len(history))
		for _, msg := range history {
			if msg.Role != models.RoleAssistant {
				filtered = append(filtered, msg)
			}
		}
		history = filtered
	}
	policy := a.settings.ReasoningContextPolicy
	if policy == "" {
		policy = models.ReasoningContextNone
	}
	historyMessages := prompts.LLMMessages(history, policy)
	if budget.EffectiveInputBudget > 0 {
		prefixCost := llm.EstimateMessages(prompts.WritingMessages(assembly, nil, "", nil))
		historyBudget := budget.EffectiveInputBudget - prefixCost
		if historyBudget < 0 {
			historyBudget = 0
		}
		historyMessages = trimHistoryToBudget(historyMessages, historyBudget)
	}
	if a.agentMode {
		return prompts.AgentWritingMessages(assembly, a.activeAgentProfile(), a.settings, historyMessages, "")
	}
	return prompts.WritingMessages(assembly, historyMessages, "", nil)
}

func trimHistoryToBudget(messages []models.LLMMessage, budget int) []models.LLMMessage {
	if len(messages) == 0 {
		return messages
	}
	if budget <= 0 {
		return messages[len(messages)-1:]
	}
	used := 0
	keepFrom := len(messages)
	for i := len(messages) - 1; i >= 0; i-- {
		cost := llm.Estimate(messages[i].Content) + llm.Estimate(messages[i].ReasoningContent) + 4
		if used+cost > budget && keepFrom < len(messages) {
			break
		}
		used += cost
		keepFrom = i
	}
	return messages[keepFrom:]
}

func (s *Session) promptBody(a *App) (string, prompts.BodyRange) {
	manuscript := s.Editor.String()
	if s.BodyWindow != nil {
		needFull := s.Payload.BodyPromptSendWhole || s.Payload.ContinuationAnchor != nil
		if !needFull {
			tail := s.Payload.BodyPromptTailCodePoints
			if tail <= 0 {
				tail = models.DefaultBodyPromptTailCodePoints
			}
			needFull = tail > utf8.RuneCountInString(manuscript)
		}
		if needFull {
			if full, err := s.FullManuscript(a); err != nil {
				a.Toast("正文分页读取失败，本次只发送编辑窗口：" + err.Error())
			} else {
				manuscript = full
			}
		}
	}
	body := manuscript
	bodyRange := prompts.FullBodyRange()
	if !s.Payload.BodyPromptSendWhole {
		tail := s.Payload.BodyPromptTailCodePoints
		if tail <= 0 {
			tail = models.DefaultBodyPromptTailCodePoints
		}
		body = prompts.CodePointTail(manuscript, tail)
		bodyRange = prompts.TailBodyRange(tail)
	}
	if s.Payload.ContinuationAnchor != nil {
		if prefix := utf16Prefix(manuscript, *s.Payload.ContinuationAnchor); prefix != "" {
			body = prefix
			bodyRange = prompts.AnchorBodyRange(utf8.RuneCountInString(prefix))
			sum := sha256.Sum256([]byte(prefix))
			s.Payload.ContinuationAnchorPrefixHash = hex.EncodeToString(sum[:])
		}
	} else {
		s.Payload.ContinuationAnchorPrefixHash = ""
	}
	return body, bodyRange
}
