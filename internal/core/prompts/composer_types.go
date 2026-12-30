package prompts

import (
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

// StyleExample is one reference excerpt attached to a style skill block.
type StyleExample struct {
	Title string
	Text  string
	Note  string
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
	WritingPOV                  string
	StyleSkill                  *StyleSkillInput
	AppendedBlocks              []PromptBlock
}

// SourceIDs lists the block keys that entered this request.
func (a PromptAssembly) SourceIDs() []string {
	ids := []string{}
	if a.ProjectAssistantInstruction != "" {
		ids = append(ids, "assistant:project:"+a.ProjectID)
	}
	if a.GlobalPreset != "" {
		ids = append(ids, "preset:global")
	}
	for _, skill := range a.Skills {
		ids = append(ids, "skill:"+skill.ID)
	}
	if a.StyleSkill != nil && a.StyleSkill.ID != "" {
		ids = append(ids, "skill:style:"+a.StyleSkill.ID)
	}
	if a.AIFlavorRules != "" {
		ids = append(ids, "rules:ai-flavor")
	}
	for _, universe := range a.Universes {
		ids = append(ids, "universe:"+universe.ID)
	}
	if a.ImitationTemplate != "" {
		ids = append(ids, "world:imitation-template")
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
	for _, book := range a.Worldbooks {
		ids = append(ids, "worldbook:"+book.ID)
	}
	for _, card := range a.Characters {
		ids = append(ids, "character:"+card.ID)
	}
	if a.ConversationSummary != "" {
		ids = append(ids, "summary:long-term")
	}
	if a.Body != "" {
		ids = append(ids, "body:authoritative")
	}
	if a.WritingPOV != "" {
		ids = append(ids, "task:writing-pov")
	}
	return ids
}
