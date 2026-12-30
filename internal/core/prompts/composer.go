package prompts

import (
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

// From builds the full assembly from settings and a project payload.
func From(world models.WorldBook, manuscript, assistantSupplement string, settings models.AppSettings, projectID string, enabledUniverseEntryIDs []string, bodyRange BodyRange) PromptAssembly {
	var assembly PromptAssembly
	assembly.ProjectID = projectID
	assembly.ProjectAssistantInstruction = assistantSupplement
	assembly.GlobalPreset = settings.EffectiveGlobalPreset()
	if len(settings.Skills) > 0 {
		for _, skill := range settings.Skills {
			if skill.Enabled {
				assembly.Skills = append(assembly.Skills, struct{ ID, Name, Content string }{skill.ID, skill.Name, skill.Content})
			}
		}
	} else {
		for _, profile := range settings.EffectiveSkillProfiles() {
			if profile.Enabled {
				assembly.Skills = append(assembly.Skills, struct{ ID, Name, Content string }{profile.ID, profile.Name, profile.Prompt})
			}
		}
	}
	assembly.AIFlavorRules = settings.EffectiveAIFlavorRules()
	for _, entry := range settings.EnabledUniverseEntries(enabledUniverseEntryIDs) {
		assembly.Universes = append(assembly.Universes, struct{ ID, Name, Content string }{entry.ID, entry.Title, entry.Body})
	}
	assembly.ImitationTemplate = world.StyleTemplate
	assembly.PlotOutline = RenderEvents(world.Events, nil)
	if settings.CorpusEnabled {
		for _, library := range settings.CorpusLibraries {
			if !library.Enabled {
				continue
			}
			if library.ProjectID != nil && *library.ProjectID != projectID {
				continue
			}
			for _, entry := range library.Entries {
				if strings.TrimSpace(entry.Text) == "" {
					continue
				}
				assembly.CorpusEntries = append(assembly.CorpusEntries, struct{ LibraryID, LibraryName, EntryID, EntryName, Category, Text string }{
					library.ID, library.Name, entry.ID, entry.Title, entry.Category, entry.Text,
				})
			}
		}
	}
	for _, entry := range world.WorldbookEntries {
		if entry.Enabled {
			assembly.Worldbooks = append(assembly.Worldbooks, struct{ ID, Name, Content string }{entry.ID, entry.Title, entry.Body})
		}
	}
	assembly.Characters = ActiveCharacters(world)

	trimmedRules := strings.TrimSpace(world.LongTermRules)
	hashValid := true
	if world.SummarySourceHash != "" {
		hashValid = len(world.SummarySourceMessageKeys) > 0
		for _, key := range world.SummarySourceMessageKeys {
			if !strings.HasPrefix(key, "user:") {
				hashValid = false
				break
			}
		}
		if hashValid {
			hashValid = (models.SummaryKey{}).SourceHash(world.SummarySourceMessageKeys) == world.SummarySourceHash
		}
	}
	if world.SummaryEnabled && world.SummaryRulesVersion == 1 && trimmedRules != "" && trimmedRules != MarkerNoLongTermRules && hashValid {
		assembly.ConversationSummary = world.LongTermRules
	}

	assembly.Body = manuscript
	assembly.BodyRange = bodyRange
	return assembly
}

// WithSourceDocuments attaches enabled LocalSourceDocuments to the assembly.
func (a PromptAssembly) WithSourceDocuments(docs []models.LocalSourceDocument) PromptAssembly {
	for _, doc := range docs {
		if !doc.EnabledForPrompt {
			continue
		}
		text := strings.TrimSpace(doc.PromptText())
		if text == "" {
			continue
		}
		name := strings.TrimSpace(doc.Name)
		if name == "" {
			name = "本地资料"
		}
		a.SourceDocuments = append(a.SourceDocuments, struct{ ID, Name, Content string }{
			ID: doc.ID, Name: name, Content: text,
		})
	}
	return a
}

// FromSimple is the world-only mapping used by tests and simple callers.
func FromSimple(world models.WorldBook, manuscript string) PromptAssembly {
	return From(world, manuscript, "", models.AppSettings{}, "", nil, FullBodyRange())
}

// WritingBlocks returns the 14-row order from spec §1.
func WritingBlocks(a PromptAssembly) []PromptBlock {
	var blocks []PromptBlock

	if a.ProjectAssistantInstruction != "" {
		blocks = append(blocks, PromptBlock{
			Key:      "assistant:project:" + a.ProjectID,
			Category: CategoryAgentPrompt,
			Scope:    ScopeProject,
			Title:    "本书写作助手补充指令",
			Body: Render(ProjectAssistantTemplate, map[string]string{
				"本书写作助手补充指令正文": a.ProjectAssistantInstruction,
			}),
		})
	}
	if a.GlobalPreset != "" {
		blocks = append(blocks, PromptBlock{Key: "preset:global", Category: CategoryPreset, Scope: ScopeGlobal, Title: "全局预设", Body: a.GlobalPreset})
	}
	for _, skill := range a.Skills {
		blocks = append(blocks, PromptBlock{
			Key:      "skill:" + skill.ID,
			Category: CategorySkill,
			Scope:    ScopeGlobal,
			Title:    "技能：" + skill.Name,
			Body: Render(SkillBlockTemplate, map[string]string{
				"技能名":  skill.Name,
				"技能内容": skill.Content,
			}),
			HasOwnHeading: true,
		})
	}
	if a.StyleSkill != nil && strings.TrimSpace(a.StyleSkill.ID) != "" {
		blocks = append(blocks, StyleSkillBlock(*a.StyleSkill))
	}
	if a.AIFlavorRules != "" {
		blocks = append(blocks, PromptBlock{
			Key:      "rules:ai-flavor",
			Category: CategoryAIFlavorRules,
			Scope:    ScopeGlobal,
			Title:    "全局审查规则",
			Body: Render(StylePreferenceTemplate, map[string]string{
				"aiFlavorRules": a.AIFlavorRules,
			}),
		})
	}
	blocks = append(blocks, writingWorldBlocks(a)...)
	for _, card := range a.Characters {
		blocks = append(blocks, PromptBlock{
			Key:           "character:" + card.ID,
			Category:      CategoryCharacter,
			Scope:         ScopeProject,
			Title:         card.Name,
			Body:          CharacterBlock(card),
			HasOwnHeading: true,
		})
	}
	if a.ConversationSummary != "" {
		blocks = append(blocks, PromptBlock{
			Key:      "summary:long-term",
			Category: CategoryChatHistory,
			Scope:    ScopeProject,
			Title:    "长期规则摘要",
			Body: Render(LongTermRulesLogBlockTemplate, map[string]string{
				"长期规则日志正文": a.ConversationSummary,
			}),
			Locked: true,
		})
	}
	if a.Body != "" {
		blocks = append(blocks, PromptBlock{
			Key:      "body:authoritative",
			Category: CategoryAuthoritativeBody,
			Scope:    ScopeProject,
			Title:    "本书正文（" + a.BodyRange.Label() + "）",
			Body: Render(AuthoritativeBodyTemplate, map[string]string{
				"范围": a.BodyRange.Label(),
				"正文": a.Body,
			}),
		})
	}
	if strings.TrimSpace(a.WritingPOV) != "" {
		pov := ResolveNarrativePOV(a.WritingPOV, a.Characters)
		blocks = append(blocks, WritingPOVBlock(pov))
	}
	return blocks
}

func writingWorldBlocks(a PromptAssembly) []PromptBlock {
	var blocks []PromptBlock
	for _, universe := range a.Universes {
		blocks = append(blocks, PromptBlock{
			Key:      "universe:" + universe.ID,
			Category: CategoryWorldbook,
			Scope:    ScopeGlobal,
			Title:    universe.Name,
			Body: Render(UniverseBlockTemplate, map[string]string{
				"宇宙名": universe.Name,
				"内容":  universe.Content,
			}),
			HasOwnHeading: true,
		})
	}
	if a.ImitationTemplate != "" {
		blocks = append(blocks, PromptBlock{
			Key:      "world:imitation-template",
			Category: CategoryWorldbook,
			Scope:    ScopeProject,
			Title:    "本书仿写模板",
			Body: Render(ImitationTemplateBlockTemplate, map[string]string{
				"仿写模板正文": a.ImitationTemplate,
			}),
		})
	}
	if a.PlotOutline != "" {
		blocks = append(blocks, PromptBlock{
			Key:      "world:plot-outline",
			Category: CategoryWorldbook,
			Scope:    ScopeProject,
			Title:    "剧情梗概",
			Body: Render(PlotOutlineBlockTemplate, map[string]string{
				"剧情梗概正文": a.PlotOutline,
			}),
		})
	}
	for _, entry := range a.CorpusEntries {
		blocks = append(blocks, PromptBlock{
			Key:      "corpus:" + entry.LibraryID + ":" + entry.EntryID,
			Category: CategoryWorldbook,
			Scope:    ScopeGlobal,
			Title:    entry.LibraryName + " · " + entry.EntryName,
			Body: Render(CorpusEntryBlockTemplate, map[string]string{
				"语料库名": entry.LibraryName,
				"条目名":  entry.EntryName,
				"分类":   entry.Category,
				"原句":   entry.Text,
			}),
			HasOwnHeading: true,
		})
	}
	for _, doc := range a.SourceDocuments {
		blocks = append(blocks, PromptBlock{
			Key:      "sourceDoc:" + doc.ID,
			Category: CategoryWorldbook,
			Scope:    ScopeProject,
			Title:    doc.Name,
			Body: Render(WorldbookBlockTemplate, map[string]string{
				"词条名":  "本地资料 / " + doc.Name,
				"词条内容": doc.Content,
			}),
			HasOwnHeading: true,
		})
	}
	for _, book := range a.Worldbooks {
		blocks = append(blocks, PromptBlock{
			Key:      "worldbook:" + book.ID,
			Category: CategoryWorldbook,
			Scope:    ScopeProject,
			Title:    book.Name,
			Body: Render(WorldbookBlockTemplate, map[string]string{
				"词条名":  book.Name,
				"词条内容": book.Content,
			}),
			HasOwnHeading: true,
		})
	}
	return blocks
}

// SystemPrompt joins the blocks with a blank line.
func SystemPrompt(blocks []PromptBlock) string {
	rendered := make([]string, 0, len(blocks))
	for _, block := range blocks {
		if text := block.Rendered(); text != "" {
			rendered = append(rendered, text)
		}
	}
	return strings.Join(rendered, "\n\n")
}

// WritingPrefixMessages builds the system side plus the read-only user blocks.
func WritingPrefixMessages(a PromptAssembly, fewShotMessages []models.LLMMessage) []models.LLMMessage {
	blocks := WritingBlocks(a)
	blocks = append(blocks, a.AppendedBlocks...)
	return WritingPrefixFromBlocks(blocks, fewShotMessages)
}

// WritingPrefixFromBlocks partitions already-built (and optionally filtered)
// blocks into system and read-only user context messages.
func WritingPrefixFromBlocks(blocks []PromptBlock, fewShotMessages []models.LLMMessage) []models.LLMMessage {
	isUserSide := func(block PromptBlock) bool {
		switch block.Key {
		case "body:authoritative", "task:continuation-anchor", "world:imitation-template":
			return true
		}
		return block.Category == CategoryChatHistory ||
			block.Category == CategoryAuthoritativeBody ||
			block.Key == "summary:long-term" ||
			strings.HasPrefix(block.Key, "summary:conversation:")
	}

	var systemBlocks, contextUserBlocks []PromptBlock
	for _, block := range blocks {
		if isUserSide(block) {
			contextUserBlocks = append(contextUserBlocks, block)
		} else {
			systemBlocks = append(systemBlocks, block)
		}
	}
	ordered := make([]PromptBlock, 0, len(contextUserBlocks))
	for _, block := range contextUserBlocks {
		if block.Key != "world:imitation-template" {
			ordered = append(ordered, block)
		}
	}
	for _, block := range contextUserBlocks {
		if block.Key == "world:imitation-template" {
			ordered = append(ordered, block)
		}
	}

	prefix := make([]models.LLMMessage, 0, 1+len(fewShotMessages)+len(ordered))
	if system := SystemPrompt(systemBlocks); system != "" {
		prefix = append(prefix, models.SystemMessage(system))
	}
	prefix = append(prefix, fewShotMessages...)
	for _, block := range ordered {
		if text := block.Rendered(); text != "" {
			prefix = append(prefix, models.UserMessage(text))
		}
	}
	return prefix
}

// WritingMessages builds prefix + history + the current user instruction.
func WritingMessages(a PromptAssembly, history []models.LLMMessage, userInstruction string, fewShotMessages []models.LLMMessage) []models.LLMMessage {
	messages := WritingPrefixMessages(a, fewShotMessages)
	messages = append(messages, history...)
	if userInstruction != "" {
		messages = append(messages, models.UserMessage(userInstruction))
	}
	return messages
}

// ContinueFragmentMessages injects the last 2000 code points as an
// assistant prefill and asks the model to continue it.
func ContinueFragmentMessages(a PromptAssembly, history []models.LLMMessage, fragment string, fewShotMessages []models.LLMMessage) []models.LLMMessage {
	if fragment == "" {
		return WritingMessages(a, history, ContinueLatestBubbleInstruction, fewShotMessages)
	}
	messages := WritingMessages(a, history, "", fewShotMessages)
	messages = append(messages, models.AssistantMessage(CodePointTail(fragment, 2000)))
	messages = append(messages, models.UserMessage(ContinueLastFragmentInstruction))
	return messages
}

// ActiveCharacters keeps enabled cards whose group is enabled.
func ActiveCharacters(world models.WorldBook) []models.CharacterCard {
	groupEnabled := make(map[string]bool, len(world.CharacterGroups))
	for _, group := range world.CharacterGroups {
		if _, ok := groupEnabled[group.ID]; !ok {
			groupEnabled[group.ID] = group.Enabled
		}
	}
	out := make([]models.CharacterCard, 0, len(world.Characters))
	for _, card := range world.Characters {
		if !card.IsEnabled() {
			continue
		}
		if card.GroupID != "" {
			if enabled, ok := groupEnabled[card.GroupID]; ok && !enabled {
				continue
			}
		}
		out = append(out, card)
	}
	return out
}

// RenderEvents renders event cards for P08 and P53.
func RenderEvents(events []models.EventCard, orders []int) string {
	rendered := make([]string, 0, len(events))
	for i, event := range events {
		order := i + 1
		if i < len(orders) {
			order = orders[i]
		}
		lines := []string{fmt.Sprintf("[#%d] 【%s】", order, models.SingleLine(event.Title))}
		if event.Scene != "" {
			lines = append(lines, "场景："+models.SingleLine(event.Scene))
		}
		if len(event.Characters) > 0 {
			lines = append(lines, "人物："+strings.Join(event.Characters, "、"))
		}
		if event.Cause != "" {
			lines = append(lines, "起因："+models.SingleLine(event.Cause))
		}
		if event.Development != "" {
			lines = append(lines, "经过："+models.SingleLine(event.Development))
		}
		if event.Consequence != "" {
			lines = append(lines, "结果："+models.SingleLine(event.Consequence))
		}
		rendered = append(rendered, strings.Join(lines, "\n"))
	}
	return strings.Join(rendered, "\n\n")
}
