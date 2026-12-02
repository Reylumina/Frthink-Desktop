package narrative

import (
	"sort"
	"strings"
)

// BuildLexicalPrefetchSection builds the early-manuscript recall block used by
// the writer tail workspace. It combines BM25 paragraph recall with mechanical
// anchors that are relevant to the current instruction or on-stage names.
// The section never includes text at or after the causal cutoff.
func BuildLexicalPrefetchSection(
	state MaterializedNarrativeState,
	onStage map[string]bool,
	manuscript string,
	activeWindowText string,
	instructionText string,
	scanText string,
	causalLimit *int,
	anchorIndex AnchorIndex,
	enableTools bool,
	inputBudget int,
) string {
	return buildLexicalPrefetchSection(
		state, onStage, manuscript, activeWindowText, instructionText, scanText,
		causalLimit, anchorIndex, enableTools, inputBudget, nil,
	)
}

// BuildLexicalPrefetchSectionWithBM25 uses the incremental cache when it has
// pages; otherwise it falls back to the uncached manuscript scan.
func BuildLexicalPrefetchSectionWithBM25(
	state MaterializedNarrativeState,
	onStage map[string]bool,
	manuscript string,
	activeWindowText string,
	instructionText string,
	scanText string,
	causalLimit *int,
	anchorIndex AnchorIndex,
	enableTools bool,
	inputBudget int,
	bm25 *IncrementalBM25Index,
) string {
	return buildLexicalPrefetchSection(
		state, onStage, manuscript, activeWindowText, instructionText, scanText,
		causalLimit, anchorIndex, enableTools, inputBudget, bm25,
	)
}

func buildLexicalPrefetchSection(
	state MaterializedNarrativeState,
	onStage map[string]bool,
	manuscript string,
	activeWindowText string,
	instructionText string,
	scanText string,
	causalLimit *int,
	anchorIndex AnchorIndex,
	enableTools bool,
	inputBudget int,
	bm25 *IncrementalBM25Index,
) string {
	onStageNames := make([]string, 0, len(onStage))
	for entityID := range onStage {
		if page, ok := state.EntityPages[entityID]; ok && strings.TrimSpace(page.Name) != "" {
			onStageNames = append(onStageNames, page.Name)
		}
	}
	sort.Strings(onStageNames)

	maxExcerpts := 3
	maxAnchors := 6
	recallBudget := min(600, max(200, inputBudget/8))
	if enableTools {
		maxExcerpts = 2
		maxAnchors = 3
		recallBudget = min(350, max(160, inputBudget/12))
	}
	var excerpts []ManuscriptExcerpt
	if bm25 != nil && bm25.CachedPageCount() > 0 {
		excerpts = bm25.Recall(
			onStageNames, instructionText, causalLimit,
			utf16Length(activeWindowText), maxExcerpts, recallBudget,
		)
	} else {
		excerpts = RecallHistoricalExcerpts(
			manuscript, activeWindowText, onStageNames, instructionText,
			causalLimit, maxExcerpts, recallBudget,
		)
	}

	anchorQuery := instructionText
	if strings.TrimSpace(anchorQuery) == "" {
		anchorQuery = scanText
	}
	lowerQuery := strings.ToLower(anchorQuery)
	lowerActive := strings.ToLower(activeWindowText)
	rawAnchors := make([]MechanicalAnchor, 0)
	for _, anchor := range anchorIndex.AnchorsBefore(causalLimit) {
		if activeWindowText != "" && strings.Contains(lowerActive, strings.ToLower(anchor.Span.Quote)) {
			continue
		}
		matched := lowerQuery != "" && (strings.Contains(lowerQuery, strings.ToLower(anchor.SurfaceText)) ||
			strings.Contains(lowerQuery, strings.ToLower(anchor.Span.Quote)))
		if !matched {
			for _, name := range onStageNames {
				lowerName := strings.ToLower(name)
				if lowerName == "" {
					continue
				}
				if strings.Contains(strings.ToLower(anchor.SurfaceText), lowerName) ||
					strings.Contains(strings.ToLower(anchor.Span.Quote), lowerName) {
					matched = true
					break
				}
			}
		}
		if matched {
			rawAnchors = append(rawAnchors, anchor)
		}
	}
	sort.SliceStable(rawAnchors, func(i, j int) bool {
		left := anchorPriorityScore(rawAnchors[i], instructionText)
		right := anchorPriorityScore(rawAnchors[j], instructionText)
		if left != right {
			return left > right
		}
		return rawAnchors[i].Span.UTF16Start > rawAnchors[j].Span.UTF16Start
	})
	anchors := make([]MechanicalAnchor, 0, maxAnchors)
	seen := map[string]bool{}
	for _, anchor := range rawAnchors {
		key := string(anchor.Kind) + "\x1f" + anchor.SurfaceText + "\x1f" + anchor.Span.ParagraphHash
		if seen[key] {
			continue
		}
		seen[key] = true
		anchors = append(anchors, anchor)
		if len(anchors) >= maxAnchors {
			break
		}
	}

	lines := make([]string, 0)
	if len(excerpts) > 0 {
		if enableTools {
			lines = append(lines, "【高关联早期细节预检（需更多原文可调用 grep_manuscript / read_entity_page）】")
		} else {
			lines = append(lines, "【自动预检早期正文片段】")
		}
		for _, excerpt := range excerpts {
			lines = append(lines, excerpt.Text)
		}
	}
	if len(anchors) > 0 {
		if enableTools {
			lines = append(lines, "【高关联细节锚点】")
		} else {
			lines = append(lines, "【关联细节锚点】")
		}
		for _, anchor := range anchors {
			lines = append(lines, "- ["+string(anchor.Kind)+"] "+anchor.SurfaceText+"："+anchor.Span.Quote)
		}
	}
	return strings.Join(lines, "\n")
}

func anchorPriorityScore(anchor MechanicalAnchor, instruction string) int {
	score := 0
	if instruction != "" && strings.Contains(strings.ToLower(instruction), strings.ToLower(anchor.SurfaceText)) {
		score += 4
	}
	switch anchor.Kind {
	case AnchorArtifactOrCount:
		score += 3
	case AnchorTimeMarker, AnchorLocation:
		score += 2
	case AnchorEntityMention:
		score += 1
	}
	return score
}
