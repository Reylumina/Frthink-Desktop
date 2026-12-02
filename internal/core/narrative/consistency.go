package narrative

import (
	"encoding/json"
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

// ConsistencyIssue is one contradiction the audit found: the evidence in the archive, the
// line that contradicts it, and what to change. The field names follow the iOS reply so
// both clients read one answer shape.
type ConsistencyIssue struct {
	Category           string `json:"category"`
	Severity           string `json:"severity"`
	FactQuote          string `json:"fact_quote"`
	ContradictionQuote string `json:"contradiction_quote"`
	Reason             string `json:"reason"`
}

// ConsistencyTailCodePoints is how much of the manuscript an audit reads, the same window
// iOS checks.
const ConsistencyTailCodePoints = 3000

// BuildConsistencyMessages asks for a five-dimension contradiction check of the tail
// against the archive, the open threads and earlier passages. The system prompt and the
// four sections are the text `ConsistencyCheckWorkflow.buildMessages` sends; the character
// list is the world book's enabled cards with their dynamic snapshot, and the threads are
// its open plot threads, as on iOS.
func BuildConsistencyMessages(tail string, historical []string, characters []models.CharacterCard, threads []models.PlotThread) []models.LLMMessage {
	charContext := "（暂无角色卡）"
	if len(characters) > 0 {
		lines := make([]string, 0, len(characters))
		for _, card := range characters {
			parts := []string{"• " + card.Name}
			if identity := strings.TrimSpace(card.Identity); identity != "" {
				parts = append(parts, "身份："+identity)
			}
			if card.DynamicSnapshot != nil {
				if snapshot := card.DynamicSnapshot.RenderedSummary(card.Name); snapshot != "" {
					parts = append(parts, snapshot)
				}
			}
			lines = append(lines, strings.Join(parts, "｜"))
		}
		charContext = strings.Join(lines, "\n")
	}
	threadContext := "（暂无未决伏笔）"
	if len(threads) > 0 {
		lines := make([]string, 0, len(threads))
		for _, thread := range threads {
			if thread.Status != models.PlotThreadOpen {
				continue
			}
			lines = append(lines, thread.RenderedLine())
		}
		if len(lines) > 0 {
			threadContext = strings.Join(lines, "\n")
		}
	}
	historyContext := "（无额外历史片段）"
	if len(historical) > 0 {
		historyContext = strings.Join(historical, "\n---\n")
	}
	system := `你是一个严格的小说连续性审校专家。请对照「既有角色与快照」「未决伏笔」「早期相关正文」，检查「待审校末尾正文」是否存在客观矛盾，并输出严格 JSON 对象（不要输出额外闲聊）：

{
  "issues": [
    {
      "category": "时间线与逻辑 | 人物认知与记忆 | 世界规则与地理 | 事实细节与称谓 | 视角与文风",
      "severity": "高 | 中 | 低",
      "fact_quote": "既定事实或前文原句证据",
      "contradiction_quote": "待审校正文中的矛盾原句",
      "reason": "矛盾原因说明与最小修改建议"
    }
  ]
}

要求：
1. 只报告有明确文本证据的真矛盾，有意设置的悬念或角色谎言不算矛盾。
2. 重点核查：角色是否说出了他尚未获知的情报、伤势/持有物/地理位置是否突变、称谓/数字是否前后冲突、人称视角是否突然跳变。
3. 若未发现任何矛盾，返回 ` + "`{\"issues\": []}`" + `。`
	user := "# 既有角色与快照\n" + charContext +
		"\n\n# 未决伏笔\n" + threadContext +
		"\n\n# 早期相关正文\n" + historyContext +
		"\n\n# 待审校末尾正文\n" + tail
	return []models.LLMMessage{models.SystemMessage(system), models.UserMessage(user)}
}

// consistencyThreadState is unused by the prompt, which renders threads with
// PlotThread.RenderedLine as iOS does.

// ParseConsistencyIssues reads the audit's answer. A missing or empty list is a clean
// pass, which is what the prompt asks the model to send when nothing is wrong.
func ParseConsistencyIssues(raw string) ([]ConsistencyIssue, error) {
	jsonText, ok := ExtractFirstJSONObject(raw)
	if !ok {
		return nil, fmt.Errorf("审校响应里没有 JSON 对象")
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(jsonText), &object); err != nil {
		return nil, fmt.Errorf("审校响应不是 JSON 字典：%w", err)
	}
	items, ok := firstList(object, "issues", "contradictions")
	if !ok {
		if _, present := object["issues"]; present {
			return nil, nil
		}
		return nil, fmt.Errorf("审校响应缺少 issues 数组")
	}
	issues := make([]ConsistencyIssue, 0, len(items))
	for _, item := range items {
		issue := ConsistencyIssue{
			Category:           firstString(item, "category"),
			Severity:           firstString(item, "severity"),
			FactQuote:          firstString(item, "fact_quote", "factQuote", "fact"),
			ContradictionQuote: firstString(item, "contradiction_quote", "contradictionQuote", "contradiction"),
			Reason:             firstString(item, "reason", "explanation"),
		}
		if issue.Category == "" && issue.ContradictionQuote == "" && issue.Reason == "" {
			continue
		}
		if issue.Severity == "" {
			issue.Severity = "中"
		}
		issues = append(issues, issue)
	}
	return issues, nil
}

// ConsistencySummary is the line shown after an audit.
func ConsistencySummary(issues []ConsistencyIssue) string {
	if len(issues) == 0 {
		return "一致性审校通过：未发现明显前后矛盾。"
	}
	return fmt.Sprintf("一致性审校完成：发现 %d 处潜在矛盾。", len(issues))
}
