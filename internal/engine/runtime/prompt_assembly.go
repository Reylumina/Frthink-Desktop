package runtime

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/engine/workspace"
	"frthink/internal/textutil"
)

// PromptInputs is an immutable view of everything prompt assembly reads.
// Callers clone shared slices before passing them to a background goroutine.
type PromptInputs struct {
	ProjectID            string
	World                models.WorldBook
	AssistantSupplement  string
	EnabledUniverseIDs   []string
	SelectedStyleSkillID string
	WritingPlan          *models.WritingPlan
	LocalSources         []models.LocalSourceDocument
	SharedSources        []models.LocalSourceDocument
	SourceWS             *workspace.Service
	Settings             models.AppSettings
	AgentMode            bool
	Agent                models.AgentProfile
	History              []models.ChatMessage

	BodyText                 string
	Window                   *workspace.BodyWindow
	BodyPromptSendWhole      bool
	BodyPromptTailCodePoints int
	BodyPromptStartCodePoint *int
	BodyPromptEndCodePoint   *int
	ContinuationAnchor       *int
	ContinuationAnchorText   string
	ExistingAnchorHash       string
	Budget                   Budget
}

// PromptAssembly holds the assembled prompt messages and derived metadata.
type PromptAssembly struct {
	Messages        []models.LLMMessage
	SourceIDs       []string
	AnchorHash      string
	AnchorHashSet   bool
	OmittedHistory  int
	EstimatedTokens int
	BodyLoadErr     error
	POVResolution   prompts.POVResolution
}

// AssembleChatPrompt renders the writing prefix once, trims history against the
// remaining budget, and returns the final messages. It only reads its inputs
// and the workspace store, so it is safe to run off the UI thread.
func AssembleChatPrompt(in PromptInputs) PromptAssembly {
	var out PromptAssembly
	body, bodyRange, anchorHash, anchorSet, bodyErr := SelectBodyRange(in)
	out.AnchorHash = anchorHash
	out.AnchorHashSet = anchorSet
	out.BodyLoadErr = bodyErr

	assembly := prompts.From(
		in.World,
		body,
		in.AssistantSupplement,
		in.Settings,
		in.ProjectID,
		in.EnabledUniverseIDs,
		bodyRange,
	).WithSourceDocuments(collectPromptSourceDocuments(in))
	applyActiveStyleSkill(&assembly, in.Settings, in.SelectedStyleSkillID)
	historyMessages := buildPromptHistoryMessages(in)

	assembly.ContinuationAnchor = in.ContinuationAnchorText
	assembly.ContinuationAnchorActive = in.ContinuationAnchor != nil && *in.ContinuationAnchor >= 0
	requestedPOV := prompts.ParseNarrativePOV(latestUserPromptText(in.History))
	assembly.WritingPOV = requestedPOV
	out.POVResolution = prompts.ResolveNarrativePOV(requestedPOV, prompts.ActiveCharacters(in.World))

	prefix, sourceIDs := buildPromptPrefix(assembly, in)
	out.SourceIDs = sourceIDs
	return finishPromptAssembly(out, in, prefix, historyMessages)
}

func collectPromptSourceDocuments(in PromptInputs) []models.LocalSourceDocument {
	sourceDocs := make([]models.LocalSourceDocument, 0, len(in.LocalSources)+len(in.SharedSources))
	sourceDocs = append(sourceDocs, in.LocalSources...)
	for _, doc := range in.SharedSources {
		if doc.Content == "" && in.SourceWS != nil {
			if content, err := in.SourceWS.LoadSharedSourceContent(doc.ID); err == nil {
				doc.Content = content
			}
		}
		doc.EnabledForPrompt = true
		sourceDocs = append(sourceDocs, doc)
	}
	return sourceDocs
}

func applyActiveStyleSkill(assembly *prompts.PromptAssembly, settings models.AppSettings, selectedID string) {
	skill := settings.StyleLibrary.ActiveEnabled(selectedID)
	if skill == nil {
		return
	}
	examples := make([]prompts.StyleExample, 0, len(skill.Examples))
	for _, ex := range skill.Examples {
		if text := ex.EffectiveText(); text != "" {
			examples = append(examples, prompts.StyleExample{
				Title:    ex.Title,
				Plain:    ex.Original,
				Text:     text,
				Note:     ex.EffectiveNote(),
				Features: slices.Clone(ex.Features),
			})
		}
	}
	assembly.StyleSkill = &prompts.StyleSkillInput{
		ID:            skill.ID,
		Name:          skill.Name,
		Prompt:        skill.SkillPrompt,
		AvoidPatterns: slices.Clone(skill.AvoidPatterns),
		Examples:      examples,
	}
}

func buildPromptHistoryMessages(in PromptInputs) []models.LLMMessage {
	history := in.History
	if in.Settings.ExcludeAssistantChatHistory {
		filtered := make([]models.ChatMessage, 0, len(history))
		for _, msg := range history {
			if msg.Role != models.RoleAssistant {
				filtered = append(filtered, msg)
			}
		}
		history = filtered
	}
	policy := in.Settings.ReasoningContextPolicy
	if policy == "" {
		policy = models.ReasoningContextNone
	}
	return prompts.LLMMessages(history, policy)
}

func latestUserPromptText(history []models.ChatMessage) string {
	var latestUserText string
	for _, msg := range slices.Backward(history) {
		if msg.Role == models.RoleUser {
			latestUserText = msg.Content()
			break
		}
	}
	return latestUserText
}

func buildPromptPrefix(assembly prompts.PromptAssembly, in PromptInputs) ([]models.LLMMessage, []string) {
	rawBlocks := prompts.WritingBlocks(assembly)
	rawBlocks = append(rawBlocks, assembly.AppendedBlocks...)
	blockPrefs := make([]prompts.BlockPreference, 0, len(in.Settings.PromptBlockPreferences))
	for _, pref := range in.Settings.PromptBlockPreferences {
		if pref.Category == "" {
			continue
		}
		blockPrefs = append(blockPrefs, prompts.BlockPreference{
			Category: prompts.PromptCategory(pref.Category),
			Enabled:  pref.Enabled,
			Order:    pref.Order,
		})
	}
	filteredBlocks := prompts.FilterBlocks(rawBlocks, prompts.CompileOptions{
		Purpose:                 prompts.PurposeWriting,
		BlockPreferences:        blockPrefs,
		ExcludeProjectAssistant: true,
	})
	sourceIDs := make([]string, 0, len(filteredBlocks))
	for _, block := range filteredBlocks {
		if block.Key != "" {
			sourceIDs = append(sourceIDs, block.Key)
		}
	}
	prefix := prompts.WritingPrefixFromBlocks(filteredBlocks, nil)
	if in.AgentMode {
		agentSys := prompts.AgentSystemPrompt(
			in.Agent,
			in.Settings.SkillProfiles,
			in.Settings.RequireAgentApproval,
			in.Settings.RequireWorldApproval,
		)
		if agentSys != "" {
			if len(prefix) > 0 && prefix[0].Role == "system" {
				prefix[0].Content = agentSys + "\n\n" + prefix[0].Content
			} else {
				prefix = append([]models.LLMMessage{{Role: "system", Content: agentSys}}, prefix...)
			}
		}
	}
	return prefix, sourceIDs
}

func finishPromptAssembly(out PromptAssembly, in PromptInputs, prefix []models.LLMMessage, historyMessages []models.LLMMessage) PromptAssembly {
	if in.Budget.EffectiveInputBudget > 0 {
		prefixCost := EstimateMessages(prefix)
		historyBudget := max(in.Budget.EffectiveInputBudget-prefixCost, 0)
		trimmed, keptFrom, historyContentTokens := PruneHistory(historyMessages, historyBudget)
		out.OmittedHistory = keptFrom
		out.EstimatedTokens = prefixCost + historyContentTokens
		out.Messages = make([]models.LLMMessage, 0, len(prefix)+len(trimmed))
		out.Messages = append(out.Messages, prefix...)
		out.Messages = append(out.Messages, trimmed...)
		injectWritingPlanIntoUserMessage(&out, in.WritingPlan)
		return out
	}

	out.Messages = make([]models.LLMMessage, 0, len(prefix)+len(historyMessages))
	out.Messages = append(out.Messages, prefix...)
	out.Messages = append(out.Messages, historyMessages...)
	injectWritingPlanIntoUserMessage(&out, in.WritingPlan)
	out.EstimatedTokens = EstimateMessages(out.Messages)
	return out
}

// injectWritingPlanIntoUserMessage appends the active WritingPlan hard-constraint
// block to the current turn's user message per Android v0.8.405 §2.4.
func injectWritingPlanIntoUserMessage(out *PromptAssembly, plan *models.WritingPlan) {
	if plan == nil || !plan.Enabled || plan.CurrentStage() == nil {
		return
	}
	block := prompts.WritingPlanBlock(*plan)
	if block.Body == "" {
		return
	}
	for i := len(out.Messages) - 1; i >= 0; i-- {
		if out.Messages[i].Role == "user" {
			if out.Messages[i].Content != "" {
				out.Messages[i].Content += "\n\n" + block.Body
			} else {
				out.Messages[i].Content = block.Body
			}
			out.EstimatedTokens = EstimateMessages(out.Messages)
			return
		}
	}
	out.Messages = append(out.Messages, models.UserMessage(block.Body))
	out.EstimatedTokens = EstimateMessages(out.Messages)
}

// PruneHistory keeps the newest suffix that fits within budget and returns the
// slice, how many leading messages were dropped, and the content-only token
// cost of the kept messages (the same measure EstimateMessages uses).
func PruneHistory(messages []models.LLMMessage, budget int) ([]models.LLMMessage, int, int) {
	if len(messages) == 0 {
		return messages, 0, 0
	}
	if budget <= 0 {
		last := messages[len(messages)-1:]
		return last, len(messages) - 1, EstimateText(last[0].Content)
	}
	used, contentTokens := 0, 0
	keepFrom := len(messages)
	for i, message := range slices.Backward(messages) {
		contentCost := EstimateText(message.Content)
		cost := contentCost + EstimateText(message.ReasoningContent) + 4
		if used+cost > budget && keepFrom < len(messages) {
			break
		}
		used += cost
		contentTokens += contentCost
		keepFrom = i
	}
	return messages[keepFrom:], keepFrom, contentTokens
}

const maxBodyPromptTailCodePoints = 1_000_000

// SelectBodyRange computes the manuscript slice sent with the request without
// touching Session state, so it can run off the UI thread.
func SelectBodyRange(in PromptInputs) (string, prompts.BodyRange, string, bool, error) {
	manuscript := in.BodyText
	var bodyErr error
	manuscript, bodyErr = promptManuscriptWithWindow(in, manuscript)
	body := manuscript
	bodyRange := prompts.FullBodyRange()
	if in.BodyPromptStartCodePoint != nil && in.BodyPromptEndCodePoint != nil &&
		*in.BodyPromptStartCodePoint >= 0 && *in.BodyPromptStartCodePoint < *in.BodyPromptEndCodePoint {
		start := *in.BodyPromptStartCodePoint
		end := *in.BodyPromptEndCodePoint
		runes := []rune(manuscript)
		if start >= len(runes) {
			body = ""
			bodyRange = prompts.RangeBodyRange(start, start)
		} else {
			actualEnd := min(end, len(runes))
			body = string(runes[start:actualEnd])
			bodyRange = prompts.RangeBodyRange(start, actualEnd)
		}
	} else if !in.BodyPromptSendWhole {
		tail := in.BodyPromptTailCodePoints
		if tail <= 0 {
			tail = models.DefaultBodyPromptTailCodePoints
		}
		tail = min(max(tail, 1), maxBodyPromptTailCodePoints)
		body = textutil.TailRunes(manuscript, tail)
		if len(body) == len(manuscript) {
			body = manuscript
			bodyRange = prompts.FullBodyRange()
		} else {
			bodyRange = prompts.TailBodyRange(tail)
		}
	}
	anchorHash := in.ExistingAnchorHash
	anchorSet := false
	if in.ContinuationAnchor != nil {
		if prefix := workspace.UTF16Prefix(manuscript, *in.ContinuationAnchor); prefix != "" {
			body = prefix
			bodyRange = prompts.AnchorBodyRange(utf8.RuneCountInString(prefix))
			anchorHash = workspace.AnchorPrefixHash(prefix)
			anchorSet = true
		}
	} else {
		anchorHash = ""
		anchorSet = true
	}
	return body, bodyRange, anchorHash, anchorSet, bodyErr
}

func promptManuscriptWithWindow(in PromptInputs, manuscript string) (string, error) {
	if in.Window == nil || !promptNeedsFullBody(in, manuscript) {
		return manuscript, nil
	}
	if in.SourceWS == nil {
		return manuscript, fmt.Errorf("正文分页读取失败")
	}
	prefix, err := in.SourceWS.LoadBodyRange(in.ProjectID, 0, in.Window.StartPage)
	if err == nil && models.UTF16Length(prefix) != in.Window.StartUTF16 {
		err = fmt.Errorf("正文分页与窗口元信息不一致")
	}
	if err != nil {
		return manuscript, err
	}
	return prefix + manuscript, nil
}

func promptNeedsFullBody(in PromptInputs, manuscript string) bool {
	if in.BodyPromptSendWhole || in.ContinuationAnchor != nil {
		return true
	}
	if in.BodyPromptStartCodePoint != nil && in.BodyPromptEndCodePoint != nil &&
		*in.BodyPromptStartCodePoint >= 0 && *in.BodyPromptStartCodePoint < *in.BodyPromptEndCodePoint {
		return true
	}
	tail := in.BodyPromptTailCodePoints
	if tail <= 0 {
		tail = models.DefaultBodyPromptTailCodePoints
	}
	tail = min(max(tail, 1), maxBodyPromptTailCodePoints)
	return tail > utf8.RuneCountInString(manuscript)
}
