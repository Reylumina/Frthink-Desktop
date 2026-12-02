package narrative

import (
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

const (
	SceneCardRollupThreshold = 6
	PlotlineRollupThreshold  = 10
	RetainedRecentSceneCards = 2
	RetainedRecentPlotlines  = 2
)

// SceneRollupNeeded reports whether the recent scene cards crossed the
// consolidation threshold.
func SceneRollupNeeded(pyramid NarrativePyramid) bool {
	return len(pyramid.RecentSceneCards) >= SceneCardRollupThreshold
}

// VolumeRollupNeeded reports whether the closed plotlines crossed the volume
// consolidation threshold.
func VolumeRollupNeeded(pyramid NarrativePyramid) bool {
	return len(pyramid.ClosedPlotlines) >= PlotlineRollupThreshold
}

// PendingSceneCards returns the oldest cards consumed by one rollup.
func PendingSceneCards(pyramid NarrativePyramid) []string {
	if !SceneRollupNeeded(pyramid) {
		return nil
	}
	consume := max(1, len(pyramid.RecentSceneCards)-RetainedRecentSceneCards)
	if consume > len(pyramid.RecentSceneCards) {
		consume = len(pyramid.RecentSceneCards)
	}
	return append([]string(nil), pyramid.RecentSceneCards[:consume]...)
}

// PendingPlotlines returns the oldest closed plotlines consumed by one volume
// rollup.
func PendingPlotlines(pyramid NarrativePyramid) []string {
	if !VolumeRollupNeeded(pyramid) {
		return nil
	}
	consume := max(1, len(pyramid.ClosedPlotlines)-RetainedRecentPlotlines)
	if consume > len(pyramid.ClosedPlotlines) {
		consume = len(pyramid.ClosedPlotlines)
	}
	return append([]string(nil), pyramid.ClosedPlotlines[:consume]...)
}

// BuildSceneRollupMessages asks for a compact 120-character stage summary.
func BuildSceneRollupMessages(cards []string) []models.LLMMessage {
	system := "你是一个精准的小说剧情压缩助手。请将多条连续的场拍记录合并为一条紧凑、客观的阶段摘要（不超过 120 字），保留核心事件因果、关键地点与人物关系变化，只输出纯文本单句或两句，不要加项目符号或前缀。"
	return rollupMessages(system, cards)
}

// BuildVolumeRollupMessages asks for a compact 150-character volume outline.
func BuildVolumeRollupMessages(plotlines []string) []models.LLMMessage {
	system := "你是一个精准的小说卷纲压缩助手。请将以下按时间推进的阶段情节合并为一条全书卷纲脉络（不超过 150 字），保留核心主线推进与主要矛盾转折，只输出纯文本，不要加项目符号或多余解释。"
	return rollupMessages(system, plotlines)
}

func rollupMessages(system string, items []string) []models.LLMMessage {
	lines := make([]string, 0, len(items))
	for index, item := range items {
		lines = append(lines, fmt.Sprintf("%d. %s", index+1, item))
	}
	return []models.LLMMessage{
		models.SystemMessage(system),
		models.UserMessage(strings.Join(lines, "\n")),
	}
}

// DeterministicRollupSummary is the offline fallback when no provider reply
// is usable. It counts code points and appends an ellipsis when truncated.
func DeterministicRollupSummary(items []string, maxChars int) string {
	cleaned := make([]string, 0, len(items))
	for _, item := range items {
		if clean := strings.TrimSpace(item); clean != "" {
			cleaned = append(cleaned, clean)
		}
	}
	if len(cleaned) == 0 || maxChars <= 0 {
		return ""
	}
	joined := strings.Join(cleaned, "；")
	runes := []rune(joined)
	if len(runes) <= maxChars {
		return joined
	}
	keep := max(1, maxChars-1)
	return string(runes[:keep]) + "…"
}

// SceneRollupPatch removes the consumed cards and appends one stage summary.
func SceneRollupPatch(summary string, consumed int) NarrativePyramidPatch {
	clean := strings.TrimSpace(summary)
	if clean == "" || consumed <= 0 {
		return NarrativePyramidPatch{}
	}
	return NarrativePyramidPatch{
		ConsumedRecentSceneCards: consumed,
		AddedClosedPlotlines:     []string{clean},
	}
}

// VolumeRollupPatch removes the consumed plotlines and appends one volume
// one-liner.
func VolumeRollupPatch(summary string, consumed int) NarrativePyramidPatch {
	clean := strings.TrimSpace(summary)
	if clean == "" || consumed <= 0 {
		return NarrativePyramidPatch{}
	}
	return NarrativePyramidPatch{
		ConsumedClosedPlotlines: consumed,
		AddedVolumeOneLiners:    []string{clean},
	}
}
