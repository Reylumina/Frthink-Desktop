package app

import (
	"regexp"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// sceneBreakPrefix recognizes the local, zero-latency half of 换场检测: a
// first line that opens a chapter, an act, a prologue or a typographic break.
// The model's scene_transition is the second half and arrives with the commit
// extraction.
var sceneBreakPrefix = regexp.MustCompile(`^(第[零一二三四五六七八九十百千万0-9]+[章节回幕卷部篇]|序章|楔子|尾声)`)

func hasExplicitSceneBreakPrefix(text string) bool {
	first := ""
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			first = trimmed
			break
		}
	}
	if first == "" {
		return false
	}
	switch first {
	case "***", "---", "===", "——":
		return true
	}
	return strings.HasPrefix(first, "# ") || sceneBreakPrefix.MatchString(first)
}

// autoSetSceneBoundaryOnInsert moves the body send range to the accepted text
// when that text opens an explicit new scene and the setting is on. The
// boundary only moves forward.
func (a *App) autoSetSceneBoundaryOnInsert(s *Session, text string, location int) {
	if s == nil || !a.settings.AutoSceneContextPruning || !hasExplicitSceneBreakPrefix(text) {
		return
	}
	current := 0
	if s.Payload.SceneBoundaryOffset != nil {
		current = *s.Payload.SceneBoundaryOffset
	}
	if location <= current {
		return
	}
	offset := location
	s.Payload.SceneBoundaryOffset = &offset
}

// applySceneShift is the model-reported half. It runs after the
// adoption extraction and folds the earlier turns into one bridge summary, the
// way NarrativeCommitCoordinator does on iOS.
func (a *App) applySceneShift(s *Session, location int, sourceMessageID string, transition *narrative.SceneTransitionSignal) {
	if s == nil || transition == nil || !transition.ShouldAutoPrune() || !a.settings.AutoSceneContextPruning {
		return
	}
	current := 0
	if s.Payload.SceneBoundaryOffset != nil {
		current = *s.Payload.SceneBoundaryOffset
	}
	if location > current {
		offset := location
		s.Payload.SceneBoundaryOffset = &offset
	}
	if pruned := s.autoPruneMessagesBefore(sourceMessageID, transition.FormattedBridge()); pruned > 0 {
		a.Toast("检测到换场，已自动收起前场上下文")
	}
	s.scheduleSave(a)
}

// autoPruneMessagesBefore replaces every normal turn before the one that
// produced the accepted reply with a single bridge summary. It returns how
// many turns changed.
func (s *Session) autoPruneMessagesBefore(messageID, bridge string) int {
	target := s.messageIndex(messageID)
	if target <= 0 {
		return 0
	}
	normal := make([]int, 0, target)
	for i := 0; i < target; i++ {
		message := s.Payload.Messages[i]
		if message.ContextModeValue() != models.MessageContextNormal {
			continue
		}
		if strings.TrimSpace(message.Content()) == "" {
			continue
		}
		normal = append(normal, i)
	}
	if len(normal) == 0 {
		return 0
	}
	cleanBridge := strings.TrimSpace(bridge)
	last := normal[len(normal)-1]
	for _, i := range normal {
		if i == last && cleanBridge != "" {
			s.Payload.Messages[i].ContextMode = models.MessageContextSummaryOnly
			s.Payload.Messages[i].PrunedSummary = cleanBridge
			continue
		}
		s.Payload.Messages[i].ContextMode = models.MessageContextExcluded
	}
	return len(normal)
}
