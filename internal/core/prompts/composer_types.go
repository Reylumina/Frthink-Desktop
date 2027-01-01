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
	if category, scope, ok := classifyExactSource(source); ok {
		return category, scope
	}
	return classifyPrefixSource(source)
}

func classifyExactSource(source string) (PromptCategory, PromptScope, bool) {
	switch source {
	case "task:writing-pov":
		return CategoryAgentPrompt, ScopeCurrentTurn, true
	case "preset:global":
		return CategoryPreset, ScopeGlobal, true
	case "preference:style", "rules:ai-flavor":
		return CategoryAIFlavorRules, ScopeGlobal, true
	case "body:authoritative":
		return CategoryAuthoritativeBody, ScopeProject, true
	case "summary:long-term":
		return CategoryChatHistory, ScopeProject, true
	default:
		return "", ScopeUnknown, false
	}
}

type sourcePrefixRule struct {
	prefixes []string
	category PromptCategory
	scope    PromptScope
}

func classifyPrefixSource(source string) (PromptCategory, PromptScope) {
	rules := [...]sourcePrefixRule{
		{prefixes: []string{"summary:conversation:"}, category: CategoryChatHistory, scope: ScopeProject},
		{prefixes: []string{"assistant:project:"}, category: CategoryAgentPrompt, scope: ScopeProject},
		{prefixes: []string{"skill:style:"}, category: CategorySkill, scope: ScopeProject},
		{prefixes: []string{"skill:"}, category: CategorySkill, scope: ScopeGlobal},
		{prefixes: []string{"universe:", "corpus:"}, category: CategoryWorldbook, scope: ScopeGlobal},
		{prefixes: []string{"world:", "worldbook:", "sourceDoc:", "narrative:"}, category: CategoryWorldbook, scope: ScopeProject},
		{prefixes: []string{"character:", "character/"}, category: CategoryCharacter, scope: ScopeProject},
		{prefixes: []string{"worldbook/", "narrative/", "corpus/"}, category: CategoryWorldbook, scope: ScopeProject},
		{prefixes: []string{"task:"}, category: CategoryAgentPrompt, scope: ScopeCurrentTurn},
	}
	for _, rule := range rules {
		if hasAnySourcePrefix(source, rule.prefixes) {
			return rule.category, rule.scope
		}
	}
	return "", ScopeUnknown
}

func hasAnySourcePrefix(source string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(source, prefix) {
			return true
		}
	}
	return false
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
