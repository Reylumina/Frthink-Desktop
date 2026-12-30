package prompts

import (
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

// WritingPlanBlock renders the active writing plan hard-constraint block
// verbatim from Android v0.8.405 §2.4. It returns an empty PromptBlock when
// the plan is disabled or has no current stage.
func WritingPlanBlock(plan models.WritingPlan) PromptBlock {
	if !plan.Enabled {
		return PromptBlock{}
	}
	current := plan.CurrentStage()
	if current == nil {
		return PromptBlock{}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "【写作计划硬约束】%s · 全章约 %d 字\n", plan.DisplayTitle(), plan.TotalTargetWords)
	if goal := strings.TrimSpace(plan.Goal); goal != "" {
		fmt.Fprintf(&b, "全章目标：%s\n", goal)
	}
	b.WriteString("全章总纲目录（仅供定位）\n")
	for i, stage := range plan.Stages {
		status := "[待写]"
		switch {
		case i < plan.ActiveStageIndex:
			status = "[已完成]"
		case i == plan.ActiveStageIndex:
			status = "[当前]"
		}
		fmt.Fprintf(&b, "%d. %s %s\n", i+1, status, stage.Title)
	}
	targetWords := current.TargetWords(plan.TotalTargetWords)
	fmt.Fprintf(&b, "本轮唯一写作目标：第 %d/%d 阶段 · %s · 目标约 %d 字\n",
		plan.ActiveStageIndex+1, len(plan.Stages), current.Title, targetWords)
	if outline := strings.TrimSpace(current.Outline); outline != "" {
		b.WriteString(outline)
		b.WriteByte('\n')
	}
	b.WriteString("只写完本阶段即自然停笔，严禁提前偷跑下一阶段剧情；以当前正文末尾为唯一承接点，严禁重复已写入正文的内容。")
	return PromptBlock{
		Key:      "task:writing-plan",
		Category: CategoryAgentPrompt,
		Scope:    ScopeCurrentTurn,
		Title:    "写作计划",
		Body:     b.String(),
		Locked:   true,
	}
}
