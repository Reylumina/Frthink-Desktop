package models

// AgentProfile defines a configurable writing agent persona and model binding,
// mirroring Android v0.8.227's AgentProfile.
type AgentProfile struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Role          string `json:"role"`
	SystemPrompt  string `json:"systemPrompt"`
	ModelRole     string `json:"modelRole"`
	Enabled       bool   `json:"enabled"`
	ModelOverride string `json:"modelOverride,omitempty"`
}

// SkillProfile defines a reusable global or agent-bound skill, mirroring
// Android v0.8.227's SkillProfile.
type SkillProfile struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Prompt        string   `json:"prompt"`
	Enabled       bool     `json:"enabled"`
	BoundAgentIDs []string `json:"boundAgentIds,omitempty"`
	Category      string   `json:"category,omitempty"`
}

// AgentTaskEvent is one ordered step in a writing agent task. The field set
// follows Android v0.8.236's AgentTaskEvents so a paired client can show the
// same timeline.
type AgentTaskEvent struct {
	Seq       int    `json:"seq"`
	TaskID    string `json:"taskId"`
	Status    string `json:"status"`
	Summary   string `json:"summary"`
	Timestamp int64  `json:"timestamp"`
}

// AgentTaskUI tracks the live status of an active writing agent task.
type AgentTaskUI struct {
	Status        string           `json:"status"`
	Summary       string           `json:"summary"`
	CanPause      bool             `json:"canPause"`
	Visible       bool             `json:"visible"`
	Compact       bool             `json:"compact"`
	Phase         string           `json:"phase"`
	CurrentTool   string           `json:"currentTool"`
	GoalSummary   string           `json:"goalSummary"`
	NextAction    string           `json:"nextAction"`
	EvidenceCount int              `json:"evidenceCount"`
	IssueCount    int              `json:"issueCount"`
	DraftStatus   string           `json:"draftStatus"`
	ID            string           `json:"id,omitempty"`
	EventSeq      int              `json:"eventSeq,omitempty"`
	Expanded      bool             `json:"expanded,omitempty"`
	Events        []AgentTaskEvent `json:"events,omitempty"`
}

// AgentTurnUI records one turn executed by the writing agent.
type AgentTurnUI struct {
	ID             string   `json:"id"`
	Index          int      `json:"index"`
	Title          string   `json:"title"`
	Status         string   `json:"status"`
	Content        string   `json:"content"`
	Tools          []string `json:"tools,omitempty"`
	InputTokens    int      `json:"inputTokens"`
	OutputTokens   int      `json:"outputTokens"`
	TotalTokens    int      `json:"totalTokens"`
	UsageEstimated bool     `json:"usageEstimated"`
}

// DefaultAgentProfiles returns the built-in writing agent profile.
func DefaultAgentProfiles() []AgentProfile {
	return []AgentProfile{
		{
			ID:           "writing-agent-default",
			Name:         "写作 Agent",
			Role:         "Agent写作基础规范",
			SystemPrompt: "你是一个专注于长篇小说创作、润色与结构推演的写作 Agent。严格遵守本书世界观、人物设定与已有正文事实；执行修改或世界观变更前清晰说明依据与影响范围。",
			ModelRole:    "writing",
			Enabled:      true,
		},
	}
}
