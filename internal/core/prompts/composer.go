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
	assembly.Skills = collectAssemblySkills(settings)
	assembly.AIFlavorRules = settings.EffectiveAIFlavorRules()
	for _, entry := range settings.EnabledUniverseEntries(enabledUniverseEntryIDs) {
		assembly.Universes = append(assembly.Universes, struct{ ID, Name, Content string }{entry.ID, entry.Title, entry.Body})
	}
	assembly.ImitationTemplate = world.StyleTemplate
	assembly.PlotOutline = MergePlotOutline(world.PlotOutline, RenderEvents(world.Events, nil))
	assembly.CorpusEntries = collectAssemblyCorpus(settings, projectID)
	assembly.Worldbooks = collectAssemblyWorldbooks(world)
	assembly.Characters = ActiveCharacters(world)

	trimmedRules := strings.TrimSpace(world.LongTermRules)
	if world.SummaryEnabled && world.SummaryRulesVersion == 1 && trimmedRules != "" &&
		trimmedRules != MarkerNoLongTermRules && summarySourceHashValid(world) {
		assembly.ConversationSummary = world.LongTermRules
	}

	assembly.Body = manuscript
	assembly.BodyRange = bodyRange
	return assembly
}

func collectAssemblySkills(settings models.AppSettings) []struct{ ID, Name, Content string } {
	var out []struct{ ID, Name, Content string }
	if len(settings.Skills) > 0 {
		for _, skill := range settings.Skills {
			if skill.Enabled {
				out = append(out, struct{ ID, Name, Content string }{skill.ID, skill.Name, skill.Content})
			}
		}
		return out
	}
	for _, profile := range settings.EffectiveSkillProfiles() {
		if profile.Enabled {
			out = append(out, struct{ ID, Name, Content string }{profile.ID, profile.Name, profile.Prompt})
		}
	}
	return out
}

func collectAssemblyCorpus(
	settings models.AppSettings,
	projectID string,
) []struct{ LibraryID, LibraryName, EntryID, EntryName, Category, Text string } {
	if !settings.CorpusEnabled {
		return nil
	}
	var out []struct{ LibraryID, LibraryName, EntryID, EntryName, Category, Text string }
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
			out = append(out, struct{ LibraryID, LibraryName, EntryID, EntryName, Category, Text string }{
				library.ID, library.Name, entry.ID, entry.Title, entry.Category, entry.Text,
			})
		}
	}
	return out
}

func collectAssemblyWorldbooks(world models.WorldBook) []struct{ ID, Name, Content string } {
	var out []struct{ ID, Name, Content string }
	if len(world.WorldbookEntries) > 0 {
		out = make([]struct{ ID, Name, Content string }, 0, len(world.WorldbookEntries))
	}
	for _, entry := range world.WorldbookEntries {
		if entry.Enabled && strings.TrimSpace(entry.Title) != "演绎剧本" {
			out = append(out, struct{ ID, Name, Content string }{entry.ID, entry.Title, entry.Body})
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func summarySourceHashValid(world models.WorldBook) bool {
	if world.SummarySourceHash == "" {
		return true
	}
	if len(world.SummarySourceMessageKeys) == 0 {
		return false
	}
	for _, key := range world.SummarySourceMessageKeys {
		if !strings.HasPrefix(key, "user:") {
			return false
		}
	}
	return (models.SummaryKey{}).SourceHash(world.SummarySourceMessageKeys) == world.SummarySourceHash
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

// MergePlotOutline merges world.PlotOutline and rendered event cards per
// Android v0.8.405 P08 (spec/04-prompts.md §2).
func MergePlotOutline(outline, events string) string {
	o := strings.TrimSpace(outline)
	e := strings.TrimSpace(events)
	switch {
	case e == "":
		return o
	case o == "" || o == e:
		return e
	default:
		return "【整篇梗概·仅供方向参考】\n" + o + "\n【已记录事件·事实优先】\n" + e
	}
}

// WritingBlocks returns the 14-row generation order from Android v0.8.405
// (spec/04-prompts.md §1). Legacy P01 (builtin-free-writing-agent) and P02
// (assistant:project:*) are omitted; task:writing-pov is always emitted.
func WritingBlocks(a PromptAssembly) []PromptBlock {
	var blocks []PromptBlock

	// 1. preset:global (P03)
	if a.GlobalPreset != "" {
		blocks = append(blocks, PromptBlock{Key: "preset:global", Category: CategoryPreset, Scope: ScopeGlobal, Title: "全局预设", Body: a.GlobalPreset})
	}
	// 2. skill:<skillId> (P04)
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
	// 3. preference:style (P05)
	if a.AIFlavorRules != "" {
		blocks = append(blocks, PromptBlock{
			Key:      "preference:style",
			Category: CategoryAIFlavorRules,
			Scope:    ScopeGlobal,
			Title:    "AI 味审查规则",
			Body: Render(StylePreferenceTemplate, map[string]string{
				"aiFlavorRules": a.AIFlavorRules,
			}),
		})
	}
	// 4. universe:<universeId> (P06)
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
	// 5. task:writing-pov (always emitted in 405 main writing requests)
	pov := ResolveNarrativePOV(a.WritingPOV, a.Characters)
	blocks = append(blocks, WritingPOVBlock(pov))
	// 6. skill:style:<styleId>
	if a.StyleSkill != nil && strings.TrimSpace(a.StyleSkill.ID) != "" {
		blocks = append(blocks, StyleSkillBlock(*a.StyleSkill))
	}
	// 7. character:<cardId> (P11)
	for _, card := range a.Characters {
		body := CharacterBlockForAnchor(card, a.ContinuationAnchorActive)
		if body == "" {
			continue
		}
		blocks = append(blocks, PromptBlock{
			Key:           "character:" + card.ID,
			Category:      CategoryCharacter,
			Scope:         ScopeProject,
			Title:         card.Name,
			Body:          body,
			HasOwnHeading: true,
		})
	}
	// 8. worldbook:<entryId> (P10) - skip "演绎剧本"
	for _, book := range a.Worldbooks {
		if strings.TrimSpace(book.Name) == "演绎剧本" {
			continue
		}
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
	return appendBodyAndReferenceBlocks(blocks, a)
}

func appendBodyAndReferenceBlocks(blocks []PromptBlock, a PromptAssembly) []PromptBlock {
	// 9. body:authoritative (P13)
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
	// 10. task:continuation-anchor (P14)
	if anchor := strings.TrimSpace(a.ContinuationAnchor); anchor != "" {
		blocks = append(blocks, PromptBlock{
			Key:      "task:continuation-anchor",
			Category: CategoryAgentPrompt,
			Scope:    ScopeCurrentTurn,
			Title:    "指定续写锚点",
			Body: Render(ContinuationAnchorTemplate, map[string]string{
				"锚点文本": anchor,
			}),
			Locked: true,
		})
	}
	// 11. world:imitation-template (P07)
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
	// 12. summary:conversation:<hash12> (P12)
	if a.ConversationSummary != "" {
		blocks = append(blocks, PromptBlock{
			Key:      a.SummaryBlockKey(),
			Category: CategoryChatHistory,
			Scope:    ScopeProject,
			Title:    "长期规则摘要",
			Body: Render(LongTermRulesLogBlockTemplate, map[string]string{
				"长期规则日志正文": a.ConversationSummary,
			}),
			Locked: true,
		})
	}
	// 13. world:plot-outline (P08)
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
	// 14. corpus:<libraryId>:<entryId> (P09)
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
	// Local source documents (desktop extension)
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
	return blocks
}

// SystemPrompt joins the blocks with a blank line.
func SystemPrompt(blocks []PromptBlock) string {
	return renderSystemPrompt(blocks, false)
}

func renderSystemPrompt(blocks []PromptBlock, skipUserBlocks bool) string {
	size := 0
	rendered := 0
	for _, block := range blocks {
		if !includeSystemBlock(block, skipUserBlocks) {
			continue
		}
		if rendered > 0 {
			size += len("\n\n")
		}
		size += systemBlockSize(block)
		rendered++
	}
	if rendered == 0 {
		return ""
	}
	var out strings.Builder
	out.Grow(size)
	for _, block := range blocks {
		if !includeSystemBlock(block, skipUserBlocks) {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n\n")
		}
		writeSystemBlock(&out, block)
	}
	return out.String()
}

func includeSystemBlock(block PromptBlock, skipUserBlocks bool) bool {
	if block.Body == "" {
		return false
	}
	return !skipUserBlocks || !isUserMessageBlock(block)
}

func systemBlockSize(block PromptBlock) int {
	size := len(block.Body)
	if !block.HasOwnHeading && block.Title != "" {
		size += len("# ") + len(block.Title) + len("\n")
	}
	return size
}

func writeSystemBlock(out *strings.Builder, block PromptBlock) {
	if !block.HasOwnHeading && block.Title != "" {
		out.WriteString("# ")
		out.WriteString(block.Title)
		out.WriteByte('\n')
	}
	out.WriteString(block.Body)
}

// WritingPrefixFromBlocks partitions already-built (and optionally filtered)
// blocks into system and read-only user context messages.
func WritingPrefixFromBlocks(blocks []PromptBlock, fewShotMessages []models.LLMMessage) []models.LLMMessage {
	ordered := orderedUserBlocks(blocks)

	prefix := make([]models.LLMMessage, 0, 1+len(fewShotMessages)+len(ordered))
	if system := renderSystemPrompt(blocks, true); system != "" {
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

func isUserMessageBlock(block PromptBlock) bool {
	switch block.Key {
	case "body:authoritative", "task:continuation-anchor", "world:imitation-template":
		return true
	}
	return block.Category == CategoryChatHistory ||
		block.Category == CategoryAuthoritativeBody ||
		block.Key == "summary:long-term" ||
		strings.HasPrefix(block.Key, "summary:conversation:")
}

func orderedUserBlocks(blocks []PromptBlock) []PromptBlock {
	userCount := 0
	for _, block := range blocks {
		if isUserMessageBlock(block) {
			userCount++
		}
	}
	userBlocks := make([]PromptBlock, 0, userCount)
	for _, block := range blocks {
		if isUserMessageBlock(block) {
			userBlocks = append(userBlocks, block)
		}
	}
	ordered := make([]PromptBlock, 0, len(userBlocks))
	for _, block := range userBlocks {
		if block.Key != "world:imitation-template" {
			ordered = append(ordered, block)
		}
	}
	for _, block := range userBlocks {
		if block.Key == "world:imitation-template" {
			ordered = append(ordered, block)
		}
	}
	return ordered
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
