package narrative

import (
	"math"
	"strings"

	"frthink/internal/core/models"
)

// styleExemplarMatchScore grades one sample against the request. It mirrors
// StyleDistiller.exemplarMatchScore: a sample whose register contradicts the
// request is dropped rather than down-ranked, because a mismatched excerpt pulls
// every dimension of the imitation down.
func styleExemplarMatchScore(
	entry models.CorpusEntry,
	queryTokens map[string]bool,
	queryFingerprint StyleFingerprint,
	keywordSource string,
) (float64, bool) {
	profile := ParseRegister(entry.Title)
	entryTokens := tokenSet(tokenizeManuscript(profile.Technique + " " + entry.Title))
	overlapCount := 0
	for token := range queryTokens {
		if entryTokens[token] {
			overlapCount++
		}
	}
	textFingerprint := AnalyzeStyleFingerprint(entry.Text)

	if suppressesDialogue(keywordSource) &&
		(textFingerprint.DialogueRatio > 0.30 || profile.DialogueDensity == "高" || profile.SceneType == "对白") {
		return 0, false
	}
	explicitDialogue := containsAny(keywordSource, "对话", "对白", "交谈", "争吵", "质问", "谈话")
	dialogueCap := math.Max(0.50, queryFingerprint.DialogueRatio+0.20)
	if !explicitDialogue && (textFingerprint.DialogueRatio > dialogueCap || profile.DialogueDensity == "高") &&
		overlapCount == 0 {
		return 0, false
	}
	requestedScene := requestedSceneType(keywordSource)
	if requestedScene != "" && profile.SceneType != "" && requestedScene != profile.SceneType {
		return 0, false
	}

	dialogueSimilarity := 1 - math.Min(1, math.Abs(queryFingerprint.DialogueRatio-textFingerprint.DialogueRatio)*2)
	if overlapCount == 0 && dialogueSimilarity < 0.35 && requestedScene != profile.SceneType {
		return 0, false
	}
	shortSimilarity := 1 - math.Min(1, math.Abs(queryFingerprint.ShortSentenceRatio-textFingerprint.ShortSentenceRatio)*2)

	registerBonus := 0.0
	if requestedScene != "" && requestedScene == profile.SceneType {
		registerBonus += 0.8
	} else {
		if explicitDialogue && (strings.Contains(entry.Title, "对白") || strings.Contains(entry.Title, "对话")) {
			registerBonus += 0.4
		}
		if queryFingerprint.ShortSentenceRatio >= 0.45 &&
			(strings.Contains(entry.Title, "短句") || strings.Contains(entry.Title, "节奏") ||
				strings.Contains(entry.Title, "动作")) {
			registerBonus += 0.4
		}
	}
	penalty := 0.0
	switch {
	case !explicitDialogue && textFingerprint.DialogueRatio > 0.45:
		penalty = -(textFingerprint.DialogueRatio - 0.45) * 1.5
	case textFingerprint.DialogueRatio > queryFingerprint.DialogueRatio+0.25:
		penalty = -0.5
	}
	return float64(overlapCount)*1.5 + dialogueSimilarity*0.6 + shortSimilarity*0.3 + registerBonus + penalty, true
}

// suppressesDialogue reports a request that asks for less talk, which rules out
// samples carrying the speech it is trying to avoid.
func suppressesDialogue(source string) bool {
	return containsAny(source, "减少对话", "少对话", "少写对话", "减少对白", "少对白", "不要对话")
}

// requestedSceneType reads the scene the instruction is asking for, so a
// contradicting sample can be skipped before it is scored.
func requestedSceneType(source string) string {
	switch {
	case containsAny(source, "动作", "打斗", "交锋", "搏杀", "追逐", "战斗", "格斗", "刺杀"):
		return "动作"
	case containsAny(source, "对话", "对白", "交谈", "争吵", "质问", "谈话", "试探"):
		return "对白"
	case containsAny(source, "描写", "景物", "环境", "氛围", "白描", "肖像", "穿行", "赶路", "荒原"):
		return "描写"
	case containsAny(source, "心理", "独白", "回忆", "思索"):
		return "心理"
	case containsAny(source, "转场", "过渡", "衔接"):
		return "转场"
	}
	return ""
}

// containsAny reports whether the text holds one of the words.
func containsAny(text string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}

func tokenSet(tokens []string) map[string]bool {
	out := make(map[string]bool, len(tokens))
	for _, token := range tokens {
		out[token] = true
	}
	return out
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
