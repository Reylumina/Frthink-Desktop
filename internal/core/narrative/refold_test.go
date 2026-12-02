package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestAdaptiveReFoldHorizon(t *testing.T) {
	if AdaptiveReFoldHorizon(1_000_000, 200_000) != 120_000 {
		t.Fatal("large model horizon")
	}
	if AdaptiveReFoldHorizon(200_000, 100_000) != 32_000 {
		t.Fatal("mid model horizon")
	}
	if AdaptiveReFoldHorizon(16_000, 8_000) != 8_000 {
		t.Fatal("small model horizon")
	}
}

func TestApplyReFoldDeduplicatesAndFolds(t *testing.T) {
	history := []models.LLMMessage{
		models.UserMessage(strings.Repeat("早期要求", 300)),
		models.AssistantMessage("回答"),
		{Role: "tool", Content: "工具结果", ToolCallID: "t1"},
		{Role: "tool", Content: "工具结果", ToolCallID: "t2"},
		models.UserMessage("最近一"),
		models.AssistantMessage("最近二"),
		models.UserMessage("最近三"),
		models.AssistantMessage("最近四"),
		models.UserMessage("最近五"),
		models.AssistantMessage("最近六"),
	}
	plan := ApplyReFold(history, ReFoldBoundary{Stride: 1}, 1000, 100, 1)
	if plan.DeduplicatedToolCount != 1 || plan.FoldedTurnCount == 0 {
		t.Fatalf("plan = %+v", plan)
	}
	if !strings.Contains(plan.Messages[3].Content, "重复工具结果") {
		t.Fatalf("tool = %q", plan.Messages[3].Content)
	}
	if !strings.Contains(plan.Messages[0].Content, "已折叠步骤") {
		t.Fatalf("fold = %q", plan.Messages[0].Content)
	}
	if plan.UpdatedBoundary.BoundaryTurnIndex == 0 {
		t.Fatalf("boundary = %+v", plan.UpdatedBoundary)
	}
}

func TestRestoreTurns(t *testing.T) {
	history := []models.LLMMessage{models.UserMessage("零"), models.AssistantMessage("一"), models.UserMessage("二")}
	restored := RestoreTurns("1-2", history)
	if !strings.Contains(restored, "步骤 #1") || !strings.Contains(restored, "二") {
		t.Fatalf("restored = %q", restored)
	}
	single := RestoreTurns("1", history)
	if !strings.Contains(single, "恢复的历史步骤 1-1") {
		t.Fatalf("single = %q", single)
	}
}
