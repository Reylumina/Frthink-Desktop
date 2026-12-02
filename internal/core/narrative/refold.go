package narrative

import (
	"fmt"
	"strconv"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// ReFoldBoundary is the stable prefix boundary used when old chat turns are
// folded into compact stubs. Step numbers are indices into the original
// history, not positions in the folded list.
type ReFoldBoundary struct {
	BoundaryTurnIndex int            `json:"boundaryTurnIndex"`
	Stride            int            `json:"stride"`
	FoldedStepNotes   map[int]string `json:"foldedStepNotes"`
	DeduplicatedStubs map[int]string `json:"deduplicatedStubs"`
}

// ReFoldPlan is the result of one deterministic fold pass.
type ReFoldPlan struct {
	Messages              []models.LLMMessage
	UpdatedBoundary       ReFoldBoundary
	FoldedTurnCount       int
	DeduplicatedToolCount int
}

// AdaptiveReFoldHorizon caps the history budget by model context size.
func AdaptiveReFoldHorizon(modelContextWindow, effectiveInputBudget int) int {
	safeBudget := max(1024, effectiveInputBudget)
	if modelContextWindow >= 500_000 {
		return min(safeBudget, 120_000)
	}
	if modelContextWindow >= 128_000 {
		return min(safeBudget, 32_000)
	}
	return min(safeBudget, 12_000)
}

// ApplyReFold folds early turns and duplicate tool results while retaining a
// stable prefix shape. The original history is not mutated.
func ApplyReFold(history []models.LLMMessage, boundary ReFoldBoundary, modelContextWindow, effectiveInputBudget, rejectedDraftLimit int) ReFoldPlan {
	if len(history) == 0 {
		return ReFoldPlan{Messages: []models.LLMMessage{}, UpdatedBoundary: boundary}
	}
	next := boundary
	if next.Stride < 1 {
		next.Stride = 1
	}
	if next.FoldedStepNotes == nil {
		next.FoldedStepNotes = map[int]string{}
	}
	stride := next.Stride
	working := append([]models.LLMMessage(nil), history...)
	deduplicated := deduplicateToolOutputs(working, &next)

	recentProtectedCount := min(6, len(working))
	maxFoldableEnd := max(0, len(working)-recentProtectedCount)
	horizon := AdaptiveReFoldHorizon(modelContextWindow, effectiveInputBudget)
	boundaryIndex := min(max(0, (next.BoundaryTurnIndex/stride)*stride), maxFoldableEnd)
	boundaryIndex = (boundaryIndex / stride) * stride
	boundaryIndex = advanceFoldBoundary(working, boundaryIndex, maxFoldableEnd, stride, horizon)
	next.BoundaryTurnIndex = boundaryIndex
	pruneFoldNotes(&next, len(working), boundaryIndex)

	if boundaryIndex <= 0 {
		return ReFoldPlan{
			Messages: working, UpdatedBoundary: next, DeduplicatedToolCount: deduplicated,
		}
	}

	drop := draftsToDrop(rejectedDraftIndices(working, boundaryIndex), rejectedDraftLimit)
	foldedCount := foldSteps(working, &next, boundaryIndex, drop)
	return ReFoldPlan{
		Messages: working, UpdatedBoundary: next,
		FoldedTurnCount: foldedCount, DeduplicatedToolCount: deduplicated,
	}
}

// deduplicateToolOutputs replaces a repeated tool result with a pointer to the
// step that produced it first. Tool output is the largest repeated payload in a
// long session, and the model only needs to know where the original sits.
func deduplicateToolOutputs(working []models.LLMMessage, next *ReFoldBoundary) int {
	deduplicated := 0
	next.DeduplicatedStubs = map[int]string{}
	seenToolOutputs := map[string]int{}
	for index := range working {
		if working[index].Role != "tool" {
			continue
		}
		normalized := strings.TrimSpace(working[index].Content)
		if normalized == "" {
			continue
		}
		if first, ok := seenToolOutputs[normalized]; ok {
			working[index].Content = fmt.Sprintf("[重复工具结果，内容同步骤 #%d]", first)
			next.DeduplicatedStubs[index] = fmt.Sprintf("step:%d", first)
			deduplicated++
			continue
		}
		seenToolOutputs[normalized] = index
	}
	return deduplicated
}

// advanceFoldBoundary walks the boundary forward in whole strides until the
// estimate drops below the horizon, so one pass is enough after a long reply.
func advanceFoldBoundary(working []models.LLMMessage, boundaryIndex, maxFoldableEnd, stride, horizon int) int {
	currentTokens := llm.EstimateMessages(working)
	if currentTokens <= horizon {
		return boundaryIndex
	}
	estimatedAfterFold := currentTokens
	for boundaryIndex+stride <= maxFoldableEnd && estimatedAfterFold > horizon {
		nextIndex := boundaryIndex + stride
		saved := 0
		for index := boundaryIndex; index < nextIndex; index++ {
			saved += max(0, llm.Estimate(working[index].Content)-48)
		}
		boundaryIndex = nextIndex
		estimatedAfterFold = max(0, estimatedAfterFold-saved)
	}
	return boundaryIndex
}

// pruneFoldNotes forgets notes whose step no longer exists or now sits after the
// boundary, so the boundary cannot claim to have folded a live message.
func pruneFoldNotes(next *ReFoldBoundary, messageCount, boundaryIndex int) {
	for index := range next.DeduplicatedStubs {
		if index >= messageCount {
			delete(next.DeduplicatedStubs, index)
		}
	}
	for index := range next.FoldedStepNotes {
		if index >= boundaryIndex {
			delete(next.FoldedStepNotes, index)
		}
	}
}

// rejectedDraftIndices finds the assistant messages that follow another
// assistant message before the boundary: those are drafts the author replaced.
func rejectedDraftIndices(working []models.LLMMessage, boundaryIndex int) []int {
	rejected := make([]int, 0)
	for index := 0; index < boundaryIndex; index++ {
		if working[index].Role == "assistant" && index+1 < boundaryIndex && working[index+1].Role == "assistant" {
			rejected = append(rejected, index)
		}
	}
	return rejected
}

// draftsToDrop keeps the newest rejected drafts readable and drops the rest.
func draftsToDrop(rejected []int, rejectedDraftLimit int) map[int]bool {
	retain := max(0, rejectedDraftLimit)
	if retain > len(rejected) {
		retain = len(rejected)
	}
	retained := make(map[int]bool, retain)
	for _, index := range rejected[len(rejected)-retain:] {
		retained[index] = true
	}
	drop := make(map[int]bool, len(rejected)-retain)
	for _, index := range rejected {
		if !retained[index] {
			drop[index] = true
		}
	}
	return drop
}

// foldSteps rewrites everything before the boundary in place: a dropped draft
// becomes a restore pointer, a long message becomes a brief, and a step that was
// folded in an earlier round keeps the note it already has.
func foldSteps(working []models.LLMMessage, next *ReFoldBoundary, boundaryIndex int, drop map[int]bool) int {
	foldedCount := 0
	for index := 0; index < boundaryIndex; index++ {
		if drop[index] {
			stub := fmt.Sprintf("[已折叠废弃草稿 #%d · 可调用 restore_turn 复原]", index)
			working[index].Content = stub
			working[index].ToolCalls = nil
			next.FoldedStepNotes[index] = stub
			foldedCount++
			continue
		}
		trimmed := strings.TrimSpace(working[index].Content)
		switch {
		case working[index].Role == "tool" && len([]rune(trimmed)) > 120:
			brief := collapsedBrief(trimmed, 48)
			stub := fmt.Sprintf("[已折叠步骤 #%d（工具结果）· 可调用 restore_turn 复原] %s", index, brief)
			working[index].Content = stub
			next.FoldedStepNotes[index] = stub
			foldedCount++
		case working[index].Role != "tool" && len([]rune(trimmed)) > 140:
			roleName := "用户"
			if working[index].Role == "assistant" {
				roleName = "助手"
			}
			brief := collapsedBrief(trimmed, 60)
			stub := fmt.Sprintf("[已折叠步骤 #%d（%s）· 可调用 restore_turn 复原] %s", index, roleName, brief)
			working[index].Content = stub
			working[index].ToolCalls = nil
			next.FoldedStepNotes[index] = stub
			foldedCount++
		case next.FoldedStepNotes[index] != "":
			working[index].Content = next.FoldedStepNotes[index]
			foldedCount++
		}
	}
	return foldedCount
}

func RestoreTurns(stepRange string, losslessHistory []models.LLMMessage) string {
	if len(losslessHistory) == 0 {
		return "当前没有可供恢复的历史交互步骤。"
	}
	clean := strings.TrimSpace(stepRange)
	clean = strings.ReplaceAll(clean, "..", "-")
	clean = strings.ReplaceAll(clean, "—", "-")
	clean = strings.ReplaceAll(clean, "–", "-")
	parts := strings.Split(clean, "-")
	numbers := make([]int, 0, len(parts))
	for _, part := range parts {
		value, err := strconv.Atoi(strings.TrimSpace(part))
		if err == nil {
			numbers = append(numbers, value)
		}
	}
	var lower, upper int
	switch {
	case len(numbers) == 1:
		lower, upper = numbers[0], numbers[0]
	case len(numbers) >= 2:
		lower, upper = numbers[0], numbers[1]
		if lower > upper {
			lower, upper = upper, lower
		}
	default:
		return fmt.Sprintf("无法解析步骤范围「%s」，请传入如 \"2\" 或 \"1-3\" 的步骤编号。", stepRange)
	}
	clampedStart := max(0, min(lower, len(losslessHistory)-1))
	clampedEnd := max(clampedStart, min(upper, len(losslessHistory)-1))
	lines := []string{fmt.Sprintf("【恢复的历史步骤 %d-%d（按需追加于上下文末尾）】", clampedStart, clampedEnd)}
	for index := clampedStart; index <= clampedEnd; index++ {
		message := losslessHistory[index]
		lines = append(lines, fmt.Sprintf("[步骤 #%d · %s]\n%s", index, message.Role, message.Content))
	}
	return strings.Join(lines, "\n\n")
}

func collapsedBrief(text string, limit int) string {
	singleLine := strings.TrimSpace(strings.ReplaceAll(text, "\n", " "))
	runes := []rune(singleLine)
	if len(runes) <= limit {
		return singleLine
	}
	return string(runes[:limit]) + "…"
}
