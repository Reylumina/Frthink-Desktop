package app

import (
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
	"frthink/internal/core/prompts"
)

// requestMessagesFor assembles the writer prompt with the current manuscript
// and the history that precedes the assistant message being generated.
func (s *Session) requestMessagesFor(a *App, history []models.ChatMessage) []models.LLMMessage {
	return s.requestMessagesWithBudget(a, history, llm.Budget{})
}

func (s *Session) anchorIndexFor(manuscript string) narrative.AnchorIndex {
	pages := enabledEntityPages(s.NarrativeState.EntityPages)
	cacheKey := anchorKey(manuscript, pages)
	if s.AnchorCacheKey == cacheKey {
		return s.AnchorCache
	}
	s.AnchorCache = narrative.RebuildAnchorIndex([]string{manuscript}, pages, s.AnchorCache.Version)
	s.AnchorCacheKey = cacheKey
	return s.AnchorCache
}

func (s *Session) bm25IndexFor(manuscript string) *narrative.IncrementalBM25Index {
	key := models.ContentHash(manuscript)
	if s.BM25CacheKey == key && s.BM25Cache != nil {
		return s.BM25Cache
	}
	if s.BM25Cache == nil {
		s.BM25Cache = &narrative.IncrementalBM25Index{}
	}
	pages := splitManuscriptPages(manuscript, 32_000)
	offset := 0
	for index, page := range pages {
		s.BM25Cache.UpdatePage(index, page, offset)
		offset += utf16Length(page)
	}
	s.BM25Cache.RemovePages(len(pages))
	s.BM25CacheKey = key
	return s.BM25Cache
}

func splitManuscriptPages(text string, pageSize int) []string {
	if pageSize <= 0 {
		pageSize = 32_000
	}
	pages := make([]string, 0, max(1, utf16Length(text)/pageSize+1))
	for start := 0; start < len(text); {
		page := utf16Prefix(text[start:], pageSize)
		if page == "" {
			break
		}
		pages = append(pages, page)
		start += len(page)
	}
	if len(pages) == 0 && text != "" {
		pages = append(pages, text)
	}
	return pages
}

func (s *Session) requestMessagesWithBudget(a *App, history []models.ChatMessage, budget llm.Budget) []models.LLMMessage {
	body, lexicalManuscript, bodyRange := s.promptBody(a, budget)
	assembly := prompts.From(
		s.Payload.World,
		body,
		s.Payload.AssistantSupplement,
		a.settings,
		s.Project.ID,
		s.Payload.EnabledUniverseEntryIDs,
		bodyRange,
	)
	// A distilled sample is sent once, inside the style reference block, and
	// removed from the corpus blocks the way WriterPromptBuilder does on iOS:
	// the same passage twice costs tokens and invites the model to treat the
	// second copy as the previous ending.
	injected := make(map[string]bool)
	if s.NarrativeError == "" && s.NarrativeGraphError == "" {
		injected = s.dropInjectedStyleEntries(&assembly, lastInstruction(history), body, budget)
	}
	s.lastSourceIDs = assembly.SourceIDs()
	messages := prompts.WritingMessages(
		assembly,
		s.historyWithinBudget(history, budget, a.settings.ReasoningContextPolicy),
		"",
		nil,
	)
	if s.NarrativeError != "" || s.NarrativeGraphError != "" {
		return messages
	}
	block := s.narrativeContextBlock(a, body, lexicalManuscript, history, budget)
	_ = injected
	return insertNarrativeContext(messages, block)
}

// dropInjectedStyleEntries removes from the assembly the corpus entries the style
// section already carries, and returns those ids.
func (s *Session) dropInjectedStyleEntries(
	assembly *prompts.PromptAssembly,
	instruction string,
	body string,
	budget llm.Budget,
) map[string]bool {
	style := s.NarrativeState.PreservedStyle
	if strings.TrimSpace(style.StyleTemplate) == "" {
		style.StyleTemplate = s.Payload.World.StyleTemplate
	}
	if strings.TrimSpace(style.StyleNotes) == "" {
		style.StyleNotes = s.Payload.World.StyleNotes
	}
	if len(style.Exemplars) == 0 && style.CentroidExemplar == nil {
		return nil
	}
	_, injected := narrative.BuildPreservedStyleExemplarSection(
		style, instruction, prompts.CodePointTail(body, 800), budget.EffectiveInputBudget,
	)
	if len(injected) == 0 {
		return nil
	}
	kept := assembly.CorpusEntries[:0]
	for _, entry := range assembly.CorpusEntries {
		if !injected[entry.EntryID] {
			kept = append(kept, entry)
		}
	}
	assembly.CorpusEntries = kept
	return injected
}

// lastInstruction is what the author asked for on this turn: the last message of
// the history, when there is one.
func lastInstruction(history []models.ChatMessage) string {
	if len(history) == 0 {
		return ""
	}
	return strings.TrimSpace(history[len(history)-1].Content())
}

// promptBody decides how much of the manuscript goes into the prompt and which
// range describes it. The whole body is sent when the author asked for it, when an
// anchor or scene boundary needs the full text, or when the tail setting covers
// every code point; otherwise only the tail or the text before the anchor goes.
func (s *Session) promptBody(a *App, budget llm.Budget) (body, lexicalManuscript string, bodyRange prompts.BodyRange) {
	manuscript := s.Editor.String()
	if s.BodyWindow != nil {
		needFull := s.Payload.BodyPromptSendWhole || s.Payload.ContinuationAnchor != nil || s.Payload.SceneBoundaryOffset != nil
		if !needFull {
			tail := s.Payload.BodyPromptTailCodePoints
			if tail <= 0 {
				tail = models.DefaultBodyPromptTailCodePoints
			}
			needFull = tail > utf16Length(manuscript)
		}
		if needFull {
			if full, err := s.FullManuscript(a); err != nil {
				a.Toast("正文分页读取失败，本次只发送编辑窗口：" + err.Error())
			} else {
				manuscript = full
			}
		}
	}
	body = manuscript
	lexicalManuscript = manuscript
	base := 0
	if s.Payload.SceneBoundaryOffset != nil && *s.Payload.SceneBoundaryOffset > 0 {
		base = *s.Payload.SceneBoundaryOffset
		manuscript = utf16Suffix(manuscript, base)
		body = manuscript
		lexicalManuscript = manuscript
	}
	bodyRange = prompts.FullBodyRange()
	if base > 0 {
		bodyRange = prompts.SceneBodyRange(len([]rune(manuscript)))
	}
	if !s.Payload.BodyPromptSendWhole {
		tail := s.Payload.BodyPromptTailCodePoints
		if tail <= 0 {
			tail = models.DefaultBodyPromptTailCodePoints
		}
		body = prompts.CodePointTail(manuscript, tail)
		bodyRange = prompts.TailBodyRange(tail)
	}
	if s.Payload.ContinuationAnchor != nil {
		anchor := *s.Payload.ContinuationAnchor - base
		if prefix := utf16Prefix(manuscript, anchor); prefix != "" {
			body = prefix
			bodyRange = prompts.AnchorBodyRange(len([]rune(prefix)))
		}
	}
	if s.BodyWindow != nil && s.BodyWindow.StartPage > 0 && !s.Payload.BodyPromptSendWhole && budget.EffectiveInputBudget > 0 {
		if full, err := s.FullManuscript(a); err == nil {
			lexicalManuscript = utf16Suffix(full, base)
		}
	}
	return body, lexicalManuscript, bodyRange
}

// historyWithinBudget folds the chat history first, so a long session reaches the
// writer as folded steps instead of crowding out the manuscript.
func (s *Session) historyWithinBudget(history []models.ChatMessage, budget llm.Budget, policy models.ReasoningContextPolicy) []models.LLMMessage {
	historyMessages := prompts.LLMMessages(history, policy)
	if budget.ContextWindow <= 0 {
		return historyMessages
	}
	plan := narrative.ApplyReFold(
		historyMessages, narrative.ReFoldBoundary{},
		budget.ContextWindow, budget.EffectiveInputBudget, 2,
	)
	return plan.Messages
}

// narrativeContextBlock builds the 叙事上下文 message: who is on stage, the author's
// standing rules, the book index, the volume outline, the recalled passages and the
// style notes, in that order of authority.
func (s *Session) narrativeContextBlock(a *App, body, lexicalManuscript string, history []models.ChatMessage, budget llm.Budget) string {
	scanText := body
	instruction := ""
	if len(history) > 0 {
		if last := strings.TrimSpace(history[len(history)-1].Content()); last != "" {
			scanText += "\n" + last
			instruction = last
		}
	}
	head := s.NarrativeGraph.HeadNodeID
	enableTools := a.settings.NativeReadTools && narrative.SupportsNativeReadTools(a.settings.ActiveProvider())
	ancestors := s.NarrativeGraph.CausalAncestorSummaries(head, 6)
	beat := writingBeat(s.NarrativeGraph.PlannedBeatSummary(head))
	block, onStage := narrative.BuildQueryConeBlock(s.NarrativeState, scanText, s.NarrativeState.ActivePOVCharacterID, ancestors, beat)
	block = s.withAuthorRules(block, head, onStage)
	block = s.withBookIndex(block)
	block = s.withVolumeOutline(block)
	block = s.withLexicalRecall(block, lexicalManuscript, onStage, instruction, scanText, budget, enableTools)
	return s.withStyleSections(block, instruction, body, budget)
}

// writingBeat drops a beat that belongs to a maintenance prompt rather than to the
// scene being written, so the writer is not told to perform bookkeeping.
func writingBeat(beat string) string {
	for _, label := range []string{"抽取", "设定抽取", "续记", "补设定", "整理", "金字塔", "长篇记忆"} {
		if strings.HasPrefix(beat, "["+label+"]") {
			return ""
		}
	}
	return beat
}

func (s *Session) withAuthorRules(block, head string, onStage map[string]bool) string {
	authority := s.NarrativeState.DirectiveLedger.RenderedAuthorityBlock("", head, onStage)
	if strings.TrimSpace(authority) == "" {
		return block
	}
	return "【作者规则（逐字遵守）】\n" + authority + "\n\n" + block
}

func (s *Session) withBookIndex(block string) string {
	indexLines := s.NarrativeState.BookIndexLines(200)
	if len(indexLines) == 0 {
		return block
	}
	index := "【全书实体与伏笔索引目录（细节可按需调用 read_entity_page / grep_manuscript 查阅）】\n" +
		strings.Join(indexLines, "\n")
	return appendBlock(index, block)
}

func (s *Session) withVolumeOutline(block string) string {
	volumes := s.NarrativeState.Pyramid.VolumeOneLiners
	if len(volumes) > 12 {
		volumes = volumes[:12]
	}
	lines := make([]string, 0, len(volumes))
	for _, volume := range volumes {
		if clean := strings.TrimSpace(volume); clean != "" {
			lines = append(lines, "- "+clean)
		}
	}
	if len(lines) == 0 {
		return block
	}
	return appendBlock("【全书卷纲脉络】\n"+strings.Join(lines, "\n"), block)
}

func (s *Session) withLexicalRecall(block, lexicalManuscript string, onStage map[string]bool, instruction, scanText string, budget llm.Budget, enableTools bool) string {
	if s.Payload.BodyPromptSendWhole {
		return block
	}
	tail := s.Payload.BodyPromptTailCodePoints
	if tail <= 0 {
		tail = models.DefaultBodyPromptTailCodePoints
	}
	_, causalCutoff, activeWindow := narrative.EffectiveTailText(
		lexicalManuscript, s.Payload.ContinuationAnchor,
		narrative.TailTierFromCodePoints(tail), &tail,
	)
	lexical := narrative.BuildLexicalPrefetchSectionWithBM25(
		s.NarrativeState, onStage, lexicalManuscript, activeWindow,
		instruction, scanText, causalCutoff, s.anchorIndexFor(lexicalManuscript),
		enableTools, budget.EffectiveInputBudget, s.bm25IndexFor(lexicalManuscript),
	)
	return appendBlock(lexical, block)
}

// withStyleSections adds the distilled template, the style notes and the imitation
// exemplars. The template is skipped when it is the one the world book already
// carries, since the assembly block sends that on its own.
func (s *Session) withStyleSections(block, instruction, body string, budget llm.Budget) string {
	style := s.NarrativeState.PreservedStyle
	if strings.TrimSpace(style.StyleTemplate) == "" {
		style.StyleTemplate = s.Payload.World.StyleTemplate
	}
	if strings.TrimSpace(style.StyleNotes) == "" {
		style.StyleNotes = s.Payload.World.StyleNotes
	}
	sections := make([]string, 0, 3)
	template := strings.TrimSpace(style.StyleTemplate)
	if template != "" && template != strings.TrimSpace(s.Payload.World.StyleTemplate) {
		sections = append(sections, "【深度蒸馏仿写模板】\n"+template)
	}
	if notes := strings.TrimSpace(style.StyleNotes); notes != "" {
		sections = append(sections, "【文风笔记】\n"+notes)
	}
	if exemplars := narrative.BuildPreservedStyleExemplarBlock(
		style, instruction, prompts.CodePointTail(body, 800), budget.EffectiveInputBudget,
	); exemplars != "" {
		sections = append(sections, exemplars)
	}
	if len(sections) == 0 {
		return block
	}
	return appendBlock(strings.Join(sections, "\n\n"), block)
}

// appendBlock joins a higher-authority block above what is already there.
func appendBlock(higher, block string) string {
	if higher == "" {
		return block
	}
	if block == "" {
		return higher
	}
	return higher + "\n\n" + block
}

// insertNarrativeContext puts the context message just before the author's last
// instruction, so the instruction stays the final thing the model reads.
func insertNarrativeContext(messages []models.LLMMessage, block string) []models.LLMMessage {
	if block == "" {
		return messages
	}
	contextMessage := models.UserMessage("【叙事上下文】\n" + block)
	if len(messages) > 0 && messages[len(messages)-1].Role == "user" {
		last := messages[len(messages)-1]
		return append(messages[:len(messages)-1], contextMessage, last)
	}
	return append(messages, contextMessage)
}
