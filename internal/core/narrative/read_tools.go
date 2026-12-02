package narrative

import (
	"encoding/json"
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

const (
	MaxReadToolStepsPerTurn = 2
	GrepManuscriptToolName  = "grep_manuscript"
	ReadEntityPageToolName  = "read_entity_page"
	RestoreTurnToolName     = "restore_turn"
)

// NarrativeToolContext bounds one read-only tool call to the materialized
// state and the history that existed at the current writing anchor.
type NarrativeToolContext struct {
	Pages           []string
	CausalLimit     *int
	State           MaterializedNarrativeState
	LosslessHistory []models.LLMMessage
}

// NarrativeToolExecution is one isolated tool result.
type NarrativeToolExecution struct {
	CallID   string
	ToolName string
	Output   string
}

// NarrativeReadToolDefinitions is the stable tool contract shared with the
// iOS tool-capable providers.
var NarrativeReadToolDefinitions = []models.LLMToolDefinition{
	{
		Name:           GrepManuscriptToolName,
		Description:    "在已写正文中按字面或正则检索远期确切措辞，自动截断当前续写锚点之后的未发生剧情。",
		ParametersJSON: `{"type":"object","properties":{"pattern":{"type":"string","description":"检索关键词或正则表达式"},"context_lines":{"type":"integer","description":"前后保留行数，默认 1"},"regex":{"type":"boolean","description":"是否作为正则表达式匹配"}},"required":["pattern"]}`,
	},
	{
		Name:           ReadEntityPageToolName,
		Description:    "按 ID、名称或别名读取离场角色、地点、物件或设定的完整独立档案与关联事实。",
		ParametersJSON: `{"type":"object","properties":{"entity_id":{"type":"string","description":"实体 ID、姓名或别名"},"section":{"type":"string","description":"可选节标题筛选，例如 声音档案 / 行为底线 / 当前事实"}},"required":["entity_id"]}`,
	},
	{
		Name:           RestoreTurnToolName,
		Description:    "恢复已被历史折叠的早期对话步骤原文，仅当需要核对早期具体指示或废弃草稿时调用。",
		ParametersJSON: `{"type":"object","properties":{"step_range":{"type":"string","description":"步骤序号或区间，例如 2 或 1-3"}},"required":["step_range"]}`,
	},
}

// SupportsNativeReadTools reports whether a provider can receive tool
// declarations without a gateway fallback.
func SupportsNativeReadTools(provider *models.ProviderSetting) bool {
	if provider == nil {
		return false
	}
	if provider.IsOpenCode() || provider.Kind == models.ProviderOpenCodeGo {
		return false
	}
	switch provider.Kind {
	case models.ProviderAnthropic, models.ProviderGemini, models.ProviderDeepSeek,
		models.ProviderOpenRouter, models.ProviderOpenAICompatible:
		return true
	default:
		return false
	}
}

// ExecuteReadTool runs one read-only call and bounds the result at 1,800
// characters.
func ExecuteReadTool(call models.LLMToolCall, context NarrativeToolContext) NarrativeToolExecution {
	args := parseToolArguments(call.Arguments)
	output := ""
	switch call.FunctionName {
	case GrepManuscriptToolName:
		pattern, _ := args["pattern"].(string)
		contextLines := 1
		if value, ok := args["context_lines"].(float64); ok {
			contextLines = int(value)
		}
		useRegex, _ := args["regex"].(bool)
		output = executeGrepTool(pattern, contextLines, useRegex, context)
	case ReadEntityPageToolName:
		entityID, _ := args["entity_id"].(string)
		section, _ := args["section"].(string)
		output = executeReadEntityTool(entityID, section, context.State)
	case RestoreTurnToolName:
		stepRange, _ := args["step_range"].(string)
		output = RestoreTurns(stepRange, context.LosslessHistory)
	default:
		output = "未知只读工具：" + call.FunctionName
	}
	return NarrativeToolExecution{
		CallID: call.ID, ToolName: call.FunctionName, Output: boundedToolOutput(output, 1800),
	}
}

func executeGrepTool(pattern string, contextLines int, useRegex bool, context NarrativeToolContext) string {
	query := strings.TrimSpace(pattern)
	if query == "" {
		return "检索关键词不能为空。"
	}
	matches := GrepManuscript(context.Pages, query, min(3, max(0, contextLines)), useRegex,
		context.CausalLimit, 8, 32_000)
	if len(matches) == 0 {
		return fmt.Sprintf("在当前锚点之前的正文中未找到「%s」。", query)
	}
	lines := make([]string, 0, len(matches))
	for index, hit := range matches {
		lines = append(lines, fmt.Sprintf("[%d] 第 %d 页 第 %d 行\n%s",
			index+1, hit.PageIndex+1, hit.LineNumber, hit.ContextSnippet))
	}
	return strings.Join(lines, "\n---\n")
}

func executeReadEntityTool(entityKey, section string, state MaterializedNarrativeState) string {
	needle := strings.TrimSpace(entityKey)
	if needle == "" {
		return "未提供实体 ID 或名称。"
	}
	page, found := state.EntityPages[needle]
	if !found {
		lower := strings.ToLower(needle)
		for _, candidate := range state.EntityPages {
			if strings.ToLower(candidate.Name) == lower {
				page, found = candidate, true
				break
			}
			for _, alias := range candidate.Aliases {
				if strings.ToLower(strings.TrimSpace(alias)) == lower {
					page, found = candidate, true
					break
				}
			}
			if found {
				break
			}
		}
	}
	if !found {
		return fmt.Sprintf("未找到与「%s」匹配的实体档案页。", needle)
	}
	full := page.RenderedMarkdown(state.FactsFor(page.ID), state.BeliefsFor(page.ID))
	cleanSection := strings.TrimSpace(section)
	if cleanSection == "" {
		return full
	}
	blocks := strings.Split(full, "\n## ")
	for _, block := range blocks[1:] {
		if strings.Contains(strings.ToLower(block), strings.ToLower(cleanSection)) {
			return "# " + page.Name + "\n\n## " + block
		}
	}
	return full
}

func parseToolArguments(raw string) map[string]any {
	var args map[string]any
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return map[string]any{}
	}
	if args == nil {
		return map[string]any{}
	}
	return args
}

func boundedToolOutput(text string, maxChars int) string {
	runes := []rune(text)
	if len(runes) <= maxChars {
		return text
	}
	return string(runes[:maxChars]) + "\n…（结果已截断）"
}
