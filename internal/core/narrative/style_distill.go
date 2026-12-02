package narrative

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// styleChunk is one token-budgeted window of the manuscript and the rune range
// it covers.
type styleChunk struct {
	Text  string
	Start int
	End   int
}

// styleChunks cuts text into windows of at most tokenBudget estimated tokens,
// ending a window on a newline once it is past 58% of the budget, and rewinding
// the next window by overlapTokens. It follows WorldDigest.chunks on iOS so a
// selection made here matches the one the iPhone makes of the same book.
func styleChunks(text string, tokenBudget, overlapTokens int) []styleChunk {
	if text == "" || tokenBudget <= 0 {
		return nil
	}
	runes := []rune(text)
	budget := float64(tokenBudget)
	soft := budget * 0.58
	out := make([]styleChunk, 0, len(runes)/256+1)
	start := 0
	for start < len(runes) {
		cursor := start
		tokens := 0.0
		newlineBreak := -1
		for cursor < len(runes) {
			weight := llm.Weight(runes[cursor])
			if tokens+weight > budget {
				break
			}
			tokens += weight
			if runes[cursor] == '\n' && tokens >= soft {
				newlineBreak = cursor + 1
			}
			cursor++
		}
		// A single character heavier than the whole budget would otherwise stall
		// the cursor, so every window advances at least one rune.
		if cursor == start {
			cursor = start + 1
		}
		end := cursor
		if newlineBreak > start && newlineBreak <= end {
			end = newlineBreak
		}
		out = append(out, styleChunk{Text: string(runes[start:end]), Start: start, End: end})
		if end >= len(runes) {
			break
		}
		back := end
		overlap := 0.0
		for back > start {
			overlap += llm.Weight(runes[back-1])
			back--
			if overlap >= float64(overlapTokens) {
				break
			}
		}
		if offset := slices.Index(runes[back:end], '\n'); offset >= 0 {
			back += offset + 1
		}
		if back > start {
			start = back
		} else {
			start = end
		}
	}
	return out
}

// qualifiedExemplar reports whether a window is long enough to stand for the
// book's prose: at least 180 characters and three sentence ends.
func qualifiedExemplar(window string) bool {
	if len([]rune(window)) < 180 {
		return false
	}
	return countSentenceEnds(window) >= 3
}

// SelectExemplarPassages picks up to maxCount passages spread evenly across the
// book, each the closest to the book's speech ratio within one window of its
// slot, and avoiding a passage that is far more conversation than the book. It is
// the selection behind the 提炼文风 flow, so it follows StyleDistiller's
// selectExemplarPassages rather than the MMR selection used for preserved style.
func SelectExemplarPassages(text string, maxCount int) []string {
	if maxCount <= 0 {
		maxCount = 5
	}
	windows := make([]string, 0, 16)
	for _, chunk := range styleChunks(text, 400, 0) {
		trimmed := strings.TrimSpace(chunk.Text)
		if qualifiedExemplar(trimmed) {
			windows = append(windows, trimmed)
		}
	}
	if len(windows) == 0 {
		return nil
	}
	if len(windows) <= maxCount {
		return windows
	}
	if maxCount == 1 {
		return windows[:1]
	}

	bookDialogue := AnalyzeStyleFingerprint(text).DialogueRatio
	ceiling := math.Max(0.55, bookDialogue+0.25)
	selected := make([]string, 0, maxCount)
	used := make(map[int]bool, maxCount)
	for slot := 0; slot < maxCount; slot++ {
		center := slot * (len(windows) - 1) / (maxCount - 1)
		best, bestDistance := -1, math.Inf(1)
		for index := max(0, center-1); index <= min(len(windows)-1, center+1); index++ {
			if used[index] {
				continue
			}
			ratio := AnalyzeStyleFingerprint(windows[index]).DialogueRatio
			penalty := 0.0
			if ratio > ceiling {
				penalty = (ratio - ceiling) * 2
			}
			distance := math.Abs(ratio-bookDialogue) + penalty
			if best < 0 || distance < bestDistance-0.01 ||
				(math.Abs(distance-bestDistance) <= 0.01 && absInt(index-center) < absInt(best-center)) {
				best, bestDistance = index, distance
			}
		}
		if best < 0 || used[best] {
			continue
		}
		used[best] = true
		selected = append(selected, windows[best])
	}
	return selected
}

// BuildOverviewSample returns the text itself while it fits the budget, and a
// layered sample otherwise: the book is cut into buckets and each bucket
// contributes the passage richest in speech turns, clause punctuation and
// paragraph breaks, with the first bucket kept close to the opening.
func BuildOverviewSample(text string, tokenBudget int) string {
	if llm.Estimate(text) <= tokenBudget {
		return text
	}
	chunks := make([]string, 0, 16)
	for _, chunk := range styleChunks(text, 800, 0) {
		if trimmed := strings.TrimSpace(chunk.Text); trimmed != "" {
			chunks = append(chunks, trimmed)
		}
	}
	if len(chunks) == 0 {
		return llm.TrimTail(text, tokenBudget)
	}
	segments := max(1, min(len(chunks), tokenBudget/820))
	target := AnalyzeStyleFingerprint(text).DialogueRatio
	score := func(chunk string) float64 { return styleRichness(chunk, target) }

	selected := make([]int, 0, segments)
	if segments == 1 {
		selected = append(selected, bestByScore(chunks, 0, len(chunks), score))
	} else {
		for bucket := 0; bucket < segments; bucket++ {
			start := bucket * len(chunks) / segments
			end := min(len(chunks), max(start+1, (bucket+1)*len(chunks)/segments))
			best := bestByScore(chunks, start, end, score)
			if bucket == 0 {
				// The opening sets the tone, so the first bucket picks from its
				// first two windows rather than from the whole bucket.
				best = bestByScore(chunks, start, min(end, start+2), score)
			}
			if len(selected) == 0 || selected[len(selected)-1] != best {
				selected = append(selected, best)
			}
		}
	}

	parts := make([]string, 0, len(selected))
	used := 0
	for _, index := range selected {
		cost := llm.Estimate(chunks[index])
		if len(parts) > 0 && used+cost > tokenBudget {
			break
		}
		parts = append(parts, chunks[index])
		used += cost
	}
	return strings.Join(parts, "\n\n---\n\n")
}

// styleRichness scores one window for the overview sample: pace (sentence ends,
// clause punctuation, paragraph breaks) weighted by how close its speech ratio
// is to the book's, scaled down while the window is short.
func styleRichness(chunk string, targetSpeech float64) float64 {
	length := max(1, len([]rune(chunk)))
	sentenceEnds := 0
	clauses := 0
	paragraphs := 0
	for _, line := range strings.Split(chunk, "\n") {
		if strings.TrimSpace(line) != "" {
			paragraphs++
		}
	}
	for _, r := range chunk {
		if strings.ContainsRune("。！？!?", r) {
			sentenceEnds++
		}
		if strings.ContainsRune("，；、", r) {
			clauses++
		}
	}
	speech := AnalyzeStyleFingerprint(chunk).DialogueRatio
	alignment := (1 - math.Min(1, math.Abs(speech-targetSpeech)*2)) * 10
	lengthFactor := math.Min(1, float64(length)/350)
	pace := float64(sentenceEnds)*1.4 + float64(clauses)*0.35 + float64(paragraphs)*0.8
	return (pace + alignment) * lengthFactor
}

// bestByScore returns the index of the highest-scoring window in [start, end),
// keeping the earlier one on a tie.
func bestByScore(chunks []string, start, end int, score func(string) float64) int {
	best, bestScore := start, math.Inf(-1)
	for index := start; index < end && index < len(chunks); index++ {
		if value := score(chunks[index]); value > bestScore {
			best, bestScore = index, value
		}
	}
	return best
}

// styleDistillSystem asks for the 450-character imitation guide, with the three
// headings and the ban on praise, quoted lines and checklist marks. The text is
// the same the iPhone sends, so one book distills into the same shape on both.
const styleDistillSystem = `根据给定样章与语言统计，提炼一份可直接执行的中文仿写规范（450 字以内）。
只写可迁移的写法与节奏，不复述人物剧情，不照搬原句，不写赞美或泛泛的去 AI 味套话。

按以下三个小标题分块（小标题单独成行，下方用短句分条，不用 >、+、---、代码块或 **）：

节奏与对白基线
结合统计说明本书的叙述与对白比例、句长节律及段落密度，以及对白与动作、环境的穿插方式。

核心笔法
概括视角边界、用词质感、感官与心理分寸、转场与段尾留白（最多 5 条，样章未体现的直接省略）。

本书应避开的写法
仅依据原著笔触列出不超过 5 条与之相悖的具体写法，证据不足则省略。

只概括全书常态，允许随场景自然浮动。已有仿写模板非空时，在其基础上融合去重并保持精炼。`

// DistillMessages builds the request that turns a sample of the book into a
// written imitation guide. The sample gets what the system prompt, the existing
// template and the 256-token answer leave of the input budget, and never less
// than 512 tokens, so a small budget still sees real prose.
func DistillMessages(
	sampleText string,
	fingerprint StyleFingerprint,
	existingTemplate string,
	inputBudget int,
) []models.LLMMessage {
	existing := strings.TrimSpace(existingTemplate)
	reserved := llm.Estimate(styleDistillSystem) + llm.Estimate(existing) + 256
	sampleBudget := max(512, inputBudget-reserved)
	sample := BuildOverviewSample(sampleText, sampleBudget)

	if existing == "" {
		existing = "无"
	}
	user := "参考统计：" + fingerprint.SummaryLine() +
		"\n\n已有仿写模板（如有则融合去重，无则忽略）：\n" + existing +
		"\n\n全书样章：\n" + sample
	return []models.LLMMessage{models.SystemMessage(styleDistillSystem), models.UserMessage(user)}
}

// exemplarPromptsSystem asks for one register label and one technique line per
// passage, with no names, places or plot from the source.
const exemplarPromptsSystem = `请为下面每段原著节选各输出一行「语域标签 + 纯写作技法指令」，格式严格为：
[场景:<动作|对白|描写|心理|转场>｜节奏:<快|中|慢>｜对白:<低|中|高>] <25至45字纯写作技法>
例如：[场景:对白｜节奏:中｜对白:高] 用日常物件动作隔开问答停顿，言外之意留白推进试探。
严禁出现任何原著人名、地名、具体物品或剧情事件；严格按输入顺序每段输出一行，不要编号、不要引号、不要 Markdown。`

// ExemplarPromptsMessages numbers the passages and asks for their register
// labels. A fingerprint, when present, adds the book's statistics ahead of the
// instruction, as iOS does.
func ExemplarPromptsMessages(passages []string, fingerprint *StyleFingerprint) []models.LLMMessage {
	hint := ""
	if fingerprint != nil {
		hint = "参考语言统计：" + fingerprint.SummaryLine() + "\n"
	}
	numbered := make([]string, 0, len(passages))
	for index, text := range passages {
		numbered = append(numbered, "["+strconv.Itoa(index+1)+"]\n"+text)
	}
	return []models.LLMMessage{
		models.SystemMessage(hint + exemplarPromptsSystem),
		models.UserMessage(strings.Join(numbered, "\n\n")),
	}
}

// RegisterProfile is the label in front of a corpus sample's technique line: the
// scene, the tempo and how much conversation it carries.
type RegisterProfile struct {
	SceneType       string
	Tempo           string
	DialogueDensity string
	Technique       string
}

// ParseRegister reads a label such as "[场景:对白｜节奏:中｜对白:高] 技法…" and
// keeps whatever follows as the technique. A sample whose title carries no
// bracketed label keeps the whole title as the technique, which is how the older
// entries in a library still work.
func ParseRegister(rawLabel string) RegisterProfile {
	trimmed := strings.TrimSpace(rawLabel)
	if !strings.HasPrefix(trimmed, "[") {
		return RegisterProfile{Technique: trimmed}
	}
	closeIndex := strings.Index(trimmed, "]")
	if closeIndex < 0 {
		return RegisterProfile{Technique: trimmed}
	}
	header := strings.TrimPrefix(trimmed[:closeIndex], "[")
	rest := strings.TrimSpace(trimmed[closeIndex+1:])

	normalized := strings.ReplaceAll(header, "|", "｜")
	normalized = strings.ReplaceAll(normalized, ":", "：")
	profile := RegisterProfile{Technique: trimmed}
	for _, part := range strings.Split(normalized, "｜") {
		key, value, found := strings.Cut(part, "：")
		if !found {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case strings.Contains(key, "场景"):
			profile.SceneType = registerScene(value)
		case strings.Contains(key, "节奏"):
			profile.Tempo = registerLevel(value, "快", "慢")
		case strings.Contains(key, "对白"):
			profile.DialogueDensity = registerLevel(value, "高", "低")
		}
	}
	if rest != "" {
		profile.Technique = rest
	}
	return profile
}

// registerScene maps the words a model may use for a scene onto the five labels
// the selection understands.
func registerScene(value string) string {
	switch {
	case strings.Contains(value, "动作"), strings.Contains(value, "打斗"), strings.Contains(value, "战斗"):
		return "动作"
	case strings.Contains(value, "对白"), strings.Contains(value, "对话"):
		return "对白"
	case strings.Contains(value, "心理"), strings.Contains(value, "独白"):
		return "心理"
	case strings.Contains(value, "转场"), strings.Contains(value, "过渡"):
		return "转场"
	case strings.Contains(value, "描写"), strings.Contains(value, "叙述"), strings.Contains(value, "氛围"):
		return "描写"
	}
	return ""
}

// registerLevel maps a tri-state label, testing the two marked words before the
// middle one so "偏高" still reads as high.
func registerLevel(value, high, low string) string {
	switch {
	case strings.Contains(value, high):
		return high
	case strings.Contains(value, low):
		return low
	case strings.Contains(value, "中"):
		return "中"
	}
	return ""
}

// exemplarPrefixPattern matches the numbering a model adds although it was told
// not to: "[3]", "3." or "-".
var exemplarPrefixPattern = regexp.MustCompile(`^(\[\d+\]|\d+[.、\)]|[-•])\s*`)

// ParseExemplarPrompts reads one label per passage. A reply whose line count does
// not match the passage count is rejected whole rather than shifted by position,
// which would label every passage with its neighbour's technique.
func ParseExemplarPrompts(raw string, count int) []string {
	if count <= 0 {
		return nil
	}
	lines := make([]string, 0, count)
	for _, line := range strings.Split(raw, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if len(lines) != count {
		return nil
	}
	out := make([]string, 0, count)
	for _, line := range lines {
		cleaned := exemplarPrefixPattern.ReplaceAllString(line, "")
		runes := []rune(cleaned)
		if len(runes) > 140 {
			runes = runes[:140]
		}
		out = append(out, string(runes))
	}
	return out
}
