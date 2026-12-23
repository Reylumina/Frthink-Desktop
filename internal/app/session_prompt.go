package app

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/core/store"
)

// requestMessagesFor assembles the writer prompt with the current manuscript
// and the history that precedes the assistant message being generated.
func (s *Session) requestMessagesFor(a *App, history []models.ChatMessage) []models.LLMMessage {
	return s.requestMessagesWithBudget(a, history, llm.Budget{})
}

func (s *Session) requestMessagesWithBudget(a *App, history []models.ChatMessage, budget llm.Budget) []models.LLMMessage {
	assembled := assemblePrompt(s.capturePromptInputs(a, history, budget, false))
	s.applyPromptAssembly(assembled)
	if assembled.bodyLoadErr != nil {
		a.Toast("正文分页读取失败，本次只发送编辑窗口：" + assembled.bodyLoadErr.Error())
	}
	return assembled.messages
}

// promptInputs is an immutable view of everything prompt assembly reads. When
// clone is true every shared slice is independent so assembly can run on a
// background goroutine without racing the UI thread.
type promptInputs struct {
	projectID           string
	world               models.WorldBook
	assistantSupplement string
	enabledUniverseIDs  []string
	localSources        []models.LocalSourceDocument
	sharedSources       []models.LocalSourceDocument
	sourceStore         *store.Store
	settings            models.AppSettings
	agentMode           bool
	agent               models.AgentProfile
	history             []models.ChatMessage

	editorSnapshot           editor.Snapshot
	window                   *BodyWindow
	bodyPromptSendWhole      bool
	bodyPromptTailCodePoints int
	continuationAnchor       *int
	existingAnchorHash       string
	budget                   llm.Budget
}

type promptAssembly struct {
	messages        []models.LLMMessage
	sourceIDs       []string
	anchorHash      string
	anchorHashSet   bool
	omittedHistory  int
	estimatedTokens int
	bodyLoadErr     error
}

func (s *Session) capturePromptInputs(a *App, history []models.ChatMessage, budget llm.Budget, clone bool) promptInputs {
	in := promptInputs{
		projectID:                s.Project.ID,
		assistantSupplement:      s.Payload.AssistantSupplement,
		editorSnapshot:           s.Editor.Snapshot(),
		bodyPromptSendWhole:      s.Payload.BodyPromptSendWhole,
		bodyPromptTailCodePoints: s.Payload.BodyPromptTailCodePoints,
		existingAnchorHash:       s.Payload.ContinuationAnchorPrefixHash,
		budget:                   budget,
	}
	if s.Payload.ContinuationAnchor != nil {
		anchor := *s.Payload.ContinuationAnchor
		in.continuationAnchor = &anchor
	}
	if s.BodyWindow != nil {
		window := *s.BodyWindow
		in.window = &window
	}
	if a.agentMode {
		in.agentMode = true
		in.agent = a.activeAgentProfile()
	}
	if clone {
		in.world = cloneWorldBook(s.Payload.World)
		in.enabledUniverseIDs = slices.Clone(s.Payload.EnabledUniverseEntryIDs)
		in.localSources = slices.Clone(s.Payload.LocalSourceDocuments)
		in.sharedSources = a.sharedPromptSnapshots(s)
		in.settings = cloneAppSettings(a.settings)
		in.history = cloneChatMessages(history)
	} else {
		in.world = s.Payload.World
		in.enabledUniverseIDs = s.Payload.EnabledUniverseEntryIDs
		in.localSources = s.Payload.LocalSourceDocuments
		in.sharedSources = a.sharedDocumentsFor(s)
		in.settings = a.settings
		in.history = history
	}
	in.sourceStore = a.store
	return in
}

func (s *Session) applyPromptAssembly(assembled promptAssembly) {
	s.lastSourceIDs = assembled.sourceIDs
	if assembled.anchorHashSet {
		s.Payload.ContinuationAnchorPrefixHash = assembled.anchorHash
	}
}

// assemblePrompt renders the writing prefix once, trims history against the
// remaining budget, and returns the final messages. It only reads its inputs
// and the store, so it is safe to run off the UI thread.
func assemblePrompt(in promptInputs) promptAssembly {
	var out promptAssembly
	body, bodyRange, anchorHash, anchorSet, bodyErr := promptBodyFrom(in)
	out.anchorHash = anchorHash
	out.anchorHashSet = anchorSet
	out.bodyLoadErr = bodyErr

	sourceDocs := make([]models.LocalSourceDocument, 0, len(in.localSources)+len(in.sharedSources))
	sourceDocs = append(sourceDocs, in.localSources...)
	if len(in.sharedSources) > 0 {
		for _, doc := range in.sharedSources {
			if doc.Content == "" && in.sourceStore != nil {
				if content, err := in.sourceStore.LoadSharedSourceContent(doc.ID); err == nil {
					doc.Content = content
				}
			}
			doc.EnabledForPrompt = true
			sourceDocs = append(sourceDocs, doc)
		}
	}
	assembly := prompts.From(
		in.world,
		body,
		in.assistantSupplement,
		in.settings,
		in.projectID,
		in.enabledUniverseIDs,
		bodyRange,
	).WithSourceDocuments(sourceDocs)
	out.sourceIDs = assembly.SourceIDs()

	history := in.history
	if in.settings.ExcludeAssistantChatHistory {
		filtered := make([]models.ChatMessage, 0, len(history))
		for _, msg := range history {
			if msg.Role != models.RoleAssistant {
				filtered = append(filtered, msg)
			}
		}
		history = filtered
	}
	policy := in.settings.ReasoningContextPolicy
	if policy == "" {
		policy = models.ReasoningContextNone
	}
	historyMessages := prompts.LLMMessages(history, policy)

	prefix := prompts.WritingPrefixMessages(assembly, nil)
	if in.agentMode {
		agentSys := prompts.AgentSystemPrompt(
			in.agent,
			in.settings.SkillProfiles,
			in.settings.RequireAgentApproval,
			in.settings.RequireWorldApproval,
		)
		if agentSys != "" {
			if len(prefix) > 0 && prefix[0].Role == "system" {
				prefix[0].Content = agentSys + "\n\n" + prefix[0].Content
			} else {
				prefix = append([]models.LLMMessage{{Role: "system", Content: agentSys}}, prefix...)
			}
		}
	}

	if in.budget.EffectiveInputBudget > 0 {
		prefixCost := llm.EstimateMessages(prefix)
		historyBudget := max(in.budget.EffectiveInputBudget-prefixCost, 0)
		trimmed, keptFrom, historyContentTokens := trimHistoryWithCost(historyMessages, historyBudget)
		out.omittedHistory = keptFrom
		out.estimatedTokens = prefixCost + historyContentTokens
		out.messages = make([]models.LLMMessage, 0, len(prefix)+len(trimmed))
		out.messages = append(out.messages, prefix...)
		out.messages = append(out.messages, trimmed...)
		return out
	}

	out.messages = make([]models.LLMMessage, 0, len(prefix)+len(historyMessages))
	out.messages = append(out.messages, prefix...)
	out.messages = append(out.messages, historyMessages...)
	out.estimatedTokens = llm.EstimateMessages(out.messages)
	return out
}

func trimHistoryToBudget(messages []models.LLMMessage, budget int) []models.LLMMessage {
	trimmed, _, _ := trimHistoryWithCost(messages, budget)
	return trimmed
}

// trimHistoryWithCost keeps the newest suffix that fits and returns the slice,
// how many leading messages were dropped, and the content-only token cost of
// the kept messages (the same measure llm.EstimateMessages uses).
func trimHistoryWithCost(messages []models.LLMMessage, budget int) ([]models.LLMMessage, int, int) {
	if len(messages) == 0 {
		return messages, 0, 0
	}
	if budget <= 0 {
		last := messages[len(messages)-1:]
		return last, len(messages) - 1, llm.Estimate(last[0].Content)
	}
	used, contentTokens := 0, 0
	keepFrom := len(messages)
	for i, message := range slices.Backward(messages) {
		contentCost := llm.Estimate(message.Content)
		cost := contentCost + llm.Estimate(message.ReasoningContent) + 4
		if used+cost > budget && keepFrom < len(messages) {
			break
		}
		used += cost
		contentTokens += contentCost
		keepFrom = i
	}
	return messages[keepFrom:], keepFrom, contentTokens
}

// promptBodyFrom computes the manuscript slice sent with the request without
// touching Session state, so it can run off the UI thread.
func promptBodyFrom(in promptInputs) (string, prompts.BodyRange, string, bool, error) {
	manuscript := in.editorSnapshot.String()
	var bodyErr error
	manuscript, bodyErr = promptManuscriptWithWindow(in, manuscript)
	body := manuscript
	bodyRange := prompts.FullBodyRange()
	if !in.bodyPromptSendWhole {
		tail := in.bodyPromptTailCodePoints
		if tail <= 0 {
			tail = models.DefaultBodyPromptTailCodePoints
		}
		body = prompts.CodePointTail(manuscript, tail)
		bodyRange = prompts.TailBodyRange(tail)
	}
	anchorHash := in.existingAnchorHash
	anchorSet := false
	if in.continuationAnchor != nil {
		if prefix := utf16Prefix(manuscript, *in.continuationAnchor); prefix != "" {
			body = prefix
			bodyRange = prompts.AnchorBodyRange(utf8.RuneCountInString(prefix))
			anchorHash = sha256Hex(prefix)
			anchorSet = true
		}
	} else {
		anchorHash = ""
		anchorSet = true
	}
	return body, bodyRange, anchorHash, anchorSet, bodyErr
}

func promptManuscriptWithWindow(in promptInputs, manuscript string) (string, error) {
	if in.window == nil || !promptNeedsFullBody(in, manuscript) {
		return manuscript, nil
	}
	if in.sourceStore == nil {
		return manuscript, fmt.Errorf("正文分页读取失败")
	}
	prefix, err := in.sourceStore.LoadBodyRange(in.projectID, 0, in.window.StartPage)
	if err == nil && utf16Length(prefix) != in.window.StartUTF16 {
		err = fmt.Errorf("正文分页与窗口元信息不一致")
	}
	if err != nil {
		return manuscript, err
	}
	return prefix + manuscript, nil
}

func promptNeedsFullBody(in promptInputs, manuscript string) bool {
	if in.bodyPromptSendWhole || in.continuationAnchor != nil {
		return true
	}
	tail := in.bodyPromptTailCodePoints
	if tail <= 0 {
		tail = models.DefaultBodyPromptTailCodePoints
	}
	return tail > utf8.RuneCountInString(manuscript)
}

// sharedPromptSnapshots copies linked shared-source metadata without reading
// their content files, for background prompt assembly.
func (a *App) sharedPromptSnapshots(s *Session) []models.LocalSourceDocument {
	if s == nil || len(s.Payload.SharedSourceIDs) == 0 {
		return nil
	}
	docs := make([]models.LocalSourceDocument, 0, len(s.Payload.SharedSourceIDs))
	for _, id := range s.Payload.SharedSourceIDs {
		doc := a.sharedSourceByID(id)
		if doc == nil {
			continue
		}
		copied := *doc
		copied.EnabledForPrompt = true
		docs = append(docs, copied)
	}
	return docs
}
