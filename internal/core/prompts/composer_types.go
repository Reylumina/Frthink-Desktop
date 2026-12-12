package prompts

import (
	"frthink/internal/core/models"
)

// PromptCategory is one of the eight block categories in the spec.
type PromptCategory string

// The eight block categories the prompt spec defines.
const (
	CategoryPreset            PromptCategory = "全局预设"
	CategoryAgentPrompt       PromptCategory = "智能体指令"
	CategoryUserInput         PromptCategory = "用户输入"
	CategoryChatHistory       PromptCategory = "对话历史"
	CategoryAuthoritativeBody PromptCategory = "正文"
	CategoryCharacter         PromptCategory = "人物资料"
	CategoryWorldbook         PromptCategory = "世界资料"
	CategorySkill             PromptCategory = "技能"
)

// PromptBlock is one assembled prompt block.
type PromptBlock struct {
	Key           string
	Category      PromptCategory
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
	Skill     struct{ ID, Name, Content string }
	Universe  struct{ ID, Name, Content string }
	Corpus    struct{ LibraryID, LibraryName, EntryID, EntryName, Category, Text string }
	Worldbook struct{ ID, Name, Content string }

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
	return ids
}
