package prompts

import (
	"strings"

	"frthink/internal/core/models"
)

// PromptCategory is one of the nine block categories in the spec.
type PromptCategory string

// The nine block categories the prompt spec defines.
const (
	CategoryPreset            PromptCategory = "全局预设"
	CategoryAgentPrompt       PromptCategory = "智能体指令"
	CategoryUserInput         PromptCategory = "用户输入"
	CategoryChatHistory       PromptCategory = "对话历史"
	CategoryAuthoritativeBody PromptCategory = "正文"
	CategoryCharacter         PromptCategory = "人物资料"
	CategoryWorldbook         PromptCategory = "世界资料"
	CategorySkill             PromptCategory = "技能"
	CategoryAIFlavorRules     PromptCategory = "AI 味审查规则"
)

// PromptScope classifies the lifetime and visibility scope of a prompt block.
type PromptScope string

// The five prompt scopes aligned with Android v0.8.405.
const (
	ScopeSystem      PromptScope = "SYSTEM"
	ScopeGlobal      PromptScope = "GLOBAL"
	ScopeProject     PromptScope = "PROJECT"
	ScopeCurrentTurn PromptScope = "CURRENT_TURN"
	ScopeUnknown     PromptScope = "UNKNOWN"
)

// AllPromptCategories returns all nine prompt block categories in default compile order.
func AllPromptCategories() []PromptCategory {
	return []PromptCategory{
		CategoryAgentPrompt,
		CategoryPreset,
		CategorySkill,
		CategoryAIFlavorRules,
		CategoryWorldbook,
		CategoryCharacter,
		CategoryChatHistory,
		CategoryAuthoritativeBody,
		CategoryUserInput,
	}
}

// DefaultScopeForCategory returns the default lifecycle scope for a prompt category.
func DefaultScopeForCategory(cat PromptCategory) PromptScope {
	switch cat {
	case CategoryPreset, CategorySkill, CategoryAIFlavorRules:
		return ScopeGlobal
	case CategoryAgentPrompt, CategoryWorldbook, CategoryCharacter, CategoryAuthoritativeBody:
		return ScopeProject
	case CategoryChatHistory:
		return ScopeProject
	case CategoryUserInput:
		return ScopeCurrentTurn
	default:
		return ScopeUnknown
	}
}

// ScopeLabel returns the localized short label for a prompt scope badge.
func ScopeLabel(scope PromptScope) string {
	switch scope {
	case ScopeSystem:
		return "全局"
	case ScopeGlobal:
		return "宇宙"
	case ScopeProject:
		return "书稿"
	case ScopeCurrentTurn:
		return "本轮"
	default:
		return "会话"
	}
}

// ClassifySource classifies a RequestSnapshot source ID into its
// prompt category and lifecycle scope.
func ClassifySource(source string) (PromptCategory, PromptScope) {
	switch {
	case source == "task:writing-pov":
		return CategoryAgentPrompt, ScopeCurrentTurn
	case source == "preset:global":
		return CategoryPreset, ScopeGlobal
	case source == "preference:style" || source == "rules:ai-flavor":
		return CategoryAIFlavorRules, ScopeGlobal
	case source == "body:authoritative":
		return CategoryAuthoritativeBody, ScopeProject
	case source == "summary:long-term" || strings.HasPrefix(source, "summary:conversation:"):
		return CategoryChatHistory, ScopeProject
	case strings.HasPrefix(source, "assistant:project:"):
		return CategoryAgentPrompt, ScopeProject
	case strings.HasPrefix(source, "skill:style:"):
		return CategorySkill, ScopeProject
	case strings.HasPrefix(source, "skill:"):
		return CategorySkill, ScopeGlobal
	case strings.HasPrefix(source, "universe:") || strings.HasPrefix(source, "corpus:"):
		return CategoryWorldbook, ScopeGlobal
	case strings.HasPrefix(source, "world:") || strings.HasPrefix(source, "worldbook:") || strings.HasPrefix(source, "sourceDoc:") || strings.HasPrefix(source, "narrative:"):
		return CategoryWorldbook, ScopeProject
	case strings.HasPrefix(source, "character:") || strings.HasPrefix(source, "character/"):
		return CategoryCharacter, ScopeProject
	case strings.HasPrefix(source, "worldbook/") || strings.HasPrefix(source, "narrative/") || strings.HasPrefix(source, "corpus/"):
		return CategoryWorldbook, ScopeProject
	case strings.HasPrefix(source, "task:"):
		return CategoryAgentPrompt, ScopeCurrentTurn
	default:
		return "", ScopeUnknown
	}
}

// StyleExample is one reference excerpt attached to a style skill block.
type StyleExample struct {
	Title    string
	Plain    string
	Text     string
	Note     string
	Features []string
}

// StyleSkillInput carries an optional project-scoped style skill rendered into
// a skill:style:<id> prompt block.
type StyleSkillInput struct {
	ID            string
	Name          string
	Prompt        string
	AvoidPatterns []string
	Examples      []StyleExample
}

// PromptBlock is one assembled prompt block.
type PromptBlock struct {
	Key           string
	Category      PromptCategory
	Scope         PromptScope
	Title         string
	Body          string
	Locked        bool
	HasOwnHeading bool
}

// Rendered returns "# title\nbody", unless the body already has a heading.
func (b PromptBlock) Rendered() string {
	if b.Body == "" {
		return ""
	}
	if b.HasOwnHeading || b.Title == "" {
		return b.Body
	}
	return "# " + b.Title + "\n" + b.Body
}

// PromptAssembly is the input to the 14-slot writer prompt.
type PromptAssembly struct {
	ProjectID                   string
	ProjectAssistantInstruction string
	GlobalPreset                string
	Skills                      []struct{ ID, Name, Content string }
	AIFlavorRules               string
	Universes                   []struct{ ID, Name, Content string }
	ImitationTemplate           string
	PlotOutline                 string
	CorpusEntries               []struct{ LibraryID, LibraryName, EntryID, EntryName, Category, Text string }
	SourceDocuments             []struct{ ID, Name, Content string }
	Worldbooks                  []struct{ ID, Name, Content string }
	Characters                  []models.CharacterCard
	ConversationSummary         string
	Body                        string
	BodyRange                   BodyRange
	ContinuationAnchor          string
	ContinuationAnchorActive    bool
	WritingPOV                  string
	StyleSkill                  *StyleSkillInput
	AppendedBlocks              []PromptBlock
}

// SummaryBlockKey returns the P12 block key summary:conversation:<hash12>.
func (a PromptAssembly) SummaryBlockKey() string {
	return "summary:conversation:" + ShortHash(a.ConversationSummary)
}

// SourceIDs lists the block keys that entered this request in the 14-slot
// generation order defined by Android v0.8.405 (spec/04-prompts.md §1).
func (a PromptAssembly) SourceIDs() []string {
	ids := []string{}
	if a.GlobalPreset != "" {
		ids = append(ids, "preset:global")
	}
	for _, skill := range a.Skills {
		ids = append(ids, "skill:"+skill.ID)
	}
	if a.AIFlavorRules != "" {
		ids = append(ids, "preference:style")
	}
	for _, universe := range a.Universes {
		ids = append(ids, "universe:"+universe.ID)
	}
	ids = append(ids, "task:writing-pov")
	if a.StyleSkill != nil && strings.TrimSpace(a.StyleSkill.ID) != "" {
		ids = append(ids, "skill:style:"+a.StyleSkill.ID)
	}
	for _, card := range a.Characters {
		if CharacterBlockForAnchor(card, a.ContinuationAnchorActive) != "" {
			ids = append(ids, "character:"+card.ID)
		}
	}
	for _, book := range a.Worldbooks {
		if strings.TrimSpace(book.Name) == "演绎剧本" {
			continue
		}
		ids = append(ids, "worldbook:"+book.ID)
	}
	if a.Body != "" {
		ids = append(ids, "body:authoritative")
	}
	if strings.TrimSpace(a.ContinuationAnchor) != "" {
		ids = append(ids, "task:continuation-anchor")
	}
	if a.ImitationTemplate != "" {
		ids = append(ids, "world:imitation-template")
	}
	if a.ConversationSummary != "" {
		ids = append(ids, a.SummaryBlockKey())
	}
	if a.PlotOutline != "" {
		ids = append(ids, "world:plot-outline")
	}
	for _, entry := range a.CorpusEntries {
		ids = append(ids, "corpus:"+entry.LibraryID+":"+entry.EntryID)
	}
	for _, doc := range a.SourceDocuments {
		ids = append(ids, "sourceDoc:"+doc.ID)
	}
	return ids
}
