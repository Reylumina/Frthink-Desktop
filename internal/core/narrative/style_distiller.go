package narrative

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// SelectStyleExemplars chooses representative passages with a five-dimensional
// style vector and MMR, preferring the centroid first and then diversity.
func SelectStyleExemplars(text string, maxCount int) []string {
	if maxCount <= 0 {
		maxCount = 5
	}
	chunks := styleExemplarChunks(text)
	if len(chunks) == 0 {
		return nil
	}
	if len(chunks) <= maxCount {
		return append([]string(nil), chunks...)
	}
	vectors := make([][5]float64, len(chunks))
	centroid := [5]float64{}
	for index, chunk := range chunks {
		vectors[index] = styleVector(chunk)
		for dim := 0; dim < 5; dim++ {
			centroid[dim] += vectors[index][dim]
		}
	}
	for dim := 0; dim < 5; dim++ {
		centroid[dim] /= float64(len(vectors))
	}
	selected := make([]int, 0, maxCount)
	used := map[int]bool{}
	first := -1
	best := math.Inf(-1)
	for index, chunk := range chunks {
		similarity := 1 - vectorDistance(vectors[index], centroid)
		lengthFactor := math.Min(1, float64(len([]rune(chunk)))/260)
		score := similarity * lengthFactor
		if score > best {
			best = score
			first = index
		}
	}
	if first < 0 {
		return nil
	}
	selected = append(selected, first)
	used[first] = true
	for len(selected) < maxCount {
		bestIndex := -1
		bestScore := math.Inf(-1)
		for index := range chunks {
			if used[index] {
				continue
			}
			relevance := 1 - vectorDistance(vectors[index], centroid)
			minStyleGap := math.Inf(1)
			minPositionGap := len(chunks)
			for _, chosen := range selected {
				if gap := vectorDistance(vectors[index], vectors[chosen]); gap < minStyleGap {
					minStyleGap = gap
				}
				if gap := absInt(index - chosen); gap < minPositionGap {
					minPositionGap = gap
				}
			}
			positionBonus := -0.15
			if minPositionGap >= 2 {
				positionBonus = 0.05
			}
			lengthFactor := math.Min(1, float64(len([]rune(chunks[index])))/240)
			score := (0.35*relevance + 0.65*minStyleGap + positionBonus) * lengthFactor
			if score > bestScore {
				bestScore = score
				bestIndex = index
			}
		}
		if bestIndex < 0 {
			break
		}
		selected = append(selected, bestIndex)
		used[bestIndex] = true
	}
	out := make([]string, 0, len(selected))
	for _, index := range selected {
		out = append(out, chunks[index])
	}
	return out
}

// StyleReference is one selected corpus excerpt plus the technique line that
// should accompany it in the prompt.
type StyleReference struct {
	Entry     models.CorpusEntry
	Technique string
}

// SelectStyleReferences picks "仿写样本" entries by keyword overlap and
// linguistic register. Mismatched registers are rejected rather than padded.
func SelectStyleReferences(
	entries []models.CorpusEntry,
	maxCount int,
	tokenBudget int,
	instructionText string,
	queryText string,
	anchorCentroid bool,
) []StyleReference {
	if maxCount <= 0 {
		return nil
	}
	samples := styleSamples(entries)
	if len(samples) == 0 {
		return nil
	}
	instruction := strings.TrimSpace(instructionText)
	query := strings.TrimSpace(queryText)
	ordered := samples
	if instruction != "" || query != "" {
		ordered = rankStyleSamples(samples, instruction, query, anchorCentroid, maxCount)
	}
	return fillStyleReferences(ordered, maxCount, tokenBudget)
}

// styleSamples keeps only the entries an author marked as imitation material and
// that carry text; everything else is reference data, not style.
func styleSamples(entries []models.CorpusEntry) []models.CorpusEntry {
	samples := make([]models.CorpusEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Category == "仿写样本" && strings.TrimSpace(entry.Text) != "" {
			samples = append(samples, entry)
		}
	}
	return samples
}

// rankStyleSamples orders exemplars by how well they match the instruction and
// the text being written. The first sample is the book's own centroid, so when
// anchoring and the top match is not it, both are kept to hold the voice.
func rankStyleSamples(samples []models.CorpusEntry, instruction, query string, anchorCentroid bool, maxCount int) []models.CorpusEntry {
	keywordSource := instruction
	if instruction == "" {
		keywordSource = query
	}
	fingerprintSource := query
	if fingerprintSource == "" {
		fingerprintSource = instruction
	}
	queryTokens := tokenSet(tokenizeManuscript(keywordSource))
	queryFingerprint := AnalyzeStyleFingerprint(fingerprintSource)
	type scoredEntry struct {
		index int
		entry models.CorpusEntry
		score float64
	}
	scored := make([]scoredEntry, 0, len(samples))
	for index, entry := range samples {
		score, ok := styleExemplarMatchScore(entry, queryTokens, queryFingerprint, keywordSource)
		if ok {
			scored = append(scored, scoredEntry{index: index, entry: entry, score: score})
		}
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if math.Abs(scored[i].score-scored[j].score) > 0.001 {
			return scored[i].score > scored[j].score
		}
		return scored[i].index < scored[j].index
	})
	ordered := make([]models.CorpusEntry, 0, len(scored))
	for _, item := range scored {
		ordered = append(ordered, item.entry)
	}
	if !anchorCentroid || maxCount < 2 || len(ordered) == 0 {
		return ordered
	}
	centroid := samples[0]
	top := ordered[0]
	containsCentroid := false
	for index := 0; index < len(ordered) && index < maxCount; index++ {
		if ordered[index].ID == centroid.ID {
			containsCentroid = true
			break
		}
	}
	if top.ID != centroid.ID && !containsCentroid {
		ordered = append([]models.CorpusEntry{centroid, top}, ordered[1:]...)
	}
	return ordered
}

// fillStyleReferences takes exemplars in order until the count or the token
// budget is reached. The budget covers the first pair too: when even one pair
// does not fit, the prompt goes without an example instead of overrunning.
func fillStyleReferences(ordered []models.CorpusEntry, maxCount, tokenBudget int) []StyleReference {
	selected := make([]StyleReference, 0, maxCount)
	usedTokens := 0
	for _, entry := range ordered {
		if len(selected) >= maxCount {
			break
		}
		technique := strings.TrimSpace(entry.Title)
		if technique == "" || strings.HasPrefix(technique, "原著节选") || strings.HasPrefix(technique, "原著范文") {
			technique = "保持本书的句式节奏、描写分寸与对白留白。"
		}
		pairCost := llm.Estimate(technique) + llm.Estimate(entry.Text) + 40
		if tokenBudget > 0 && usedTokens+pairCost > tokenBudget {
			break
		}
		selected = append(selected, StyleReference{Entry: entry, Technique: technique})
		usedTokens += pairCost
	}
	return selected
}

// BuildStyleReferenceBlock renders excerpts with the do-not-continue wrapper.
func BuildStyleReferenceBlock(references []StyleReference) string {
	if len(references) == 0 {
		return ""
	}
	sections := make([]string, 0, len(references))
	for index, item := range references {
		sections = append(sections, `<style_reference index="`+fmt.Sprintf("%d", index+1)+`" do_not_continue="true">`+
			"\n技法要求："+item.Technique+"\n"+item.Entry.Text+"\n</style_reference>")
	}
	return "<style_reference_only do_not_continue=\"true\">\n" +
		"以下节选仅用于效仿句式节奏、用词质感与对白留白；严禁将其视为前文结尾，严禁续写其中的人物或剧情。\n" +
		strings.Join(sections, "\n\n") + "\n</style_reference_only>"
}

// BuildPreservedStyleExemplarBlock renders the centroid and one scene-matched
// excerpt from the preserved style distillation.
func BuildPreservedStyleExemplarBlock(
	style PreservedStyleDistillation,
	instructionText string,
	queryText string,
	inputBudget int,
) string {
	block, _ := BuildPreservedStyleExemplarSection(style, instructionText, queryText, inputBudget)
	return block
}

// BuildPreservedStyleExemplarSection renders the same block and reports which
// entries it used. The caller drops those entries from the corpus blocks, as
// WriterPromptBuilder does on iOS, so a sample the author distilled into the
// library is not sent twice and charged for twice.
func BuildPreservedStyleExemplarSection(
	style PreservedStyleDistillation,
	instructionText string,
	queryText string,
	inputBudget int,
) (string, map[string]bool) {
	sections := make([]string, 0, 2)
	injected := make(map[string]bool, 2)
	if style.CentroidExemplar != nil {
		text := strings.TrimSpace(style.CentroidExemplar.Text)
		if text != "" {
			technique := strings.TrimSpace(style.CentroidExemplar.Title)
			if technique == "" {
				technique = "保持全书主基调的句式节奏与叙述质感。"
			}
			sections = append(sections, "<style_reference_only do_not_continue=\"true\">\n"+
				"以下全书质心节选仅用于锚定整本作品的基准语感与文风质感，严禁续写其中人物或剧情：\n"+
				"<style_reference index=\"centroid\" do_not_continue=\"true\">\n"+
				"技法要求："+technique+"\n"+text+"\n</style_reference>\n</style_reference_only>")
			if style.CentroidExemplar.ID != "" {
				injected[style.CentroidExemplar.ID] = true
			}
		}
	}
	candidates := make([]models.CorpusEntry, 0, len(style.Exemplars))
	for _, entry := range style.Exemplars {
		if style.CentroidExemplar != nil && entry.ID == style.CentroidExemplar.ID {
			continue
		}
		candidates = append(candidates, entry)
	}
	tokenBudget := max(256, inputBudget/6)
	references := SelectStyleReferences(candidates, 1, tokenBudget, instructionText, queryText, false)
	if block := BuildStyleReferenceBlock(references); block != "" {
		sections = append(sections, block)
	}
	for _, reference := range references {
		if reference.Entry.ID != "" {
			injected[reference.Entry.ID] = true
		}
	}
	return strings.Join(sections, "\n\n"), injected
}

func styleExemplarChunks(text string) []string {
	paragraphs := strings.Split(text, "\n")
	windows := make([]string, 0)
	buffer := ""
	flush := func() {
		if buffer != "" {
			windows = append(windows, buffer)
			buffer = ""
		}
	}
	for _, raw := range paragraphs {
		paragraph := strings.TrimSpace(raw)
		if paragraph == "" {
			continue
		}
		parts := []string{paragraph}
		if llm.Estimate(paragraph) > 400 {
			parts = splitLongManuscriptWindow(paragraph, 420, 360)
		}
		for _, part := range parts {
			if buffer != "" && llm.Estimate(buffer+"\n"+part) > 400 {
				flush()
			}
			if buffer == "" {
				buffer = part
			} else {
				buffer += "\n" + part
			}
		}
	}
	flush()
	qualified := make([]string, 0, len(windows))
	for _, window := range windows {
		if len([]rune(window)) < 180 {
			continue
		}
		if countSentenceEnds(window) < 3 {
			continue
		}
		qualified = append(qualified, window)
	}
	if len(qualified) == 0 {
		for _, window := range windows {
			if len([]rune(window)) >= 120 {
				qualified = append(qualified, window)
			}
		}
	}
	return qualified
}

func countSentenceEnds(text string) int {
	count := 0
	for _, r := range text {
		if strings.ContainsRune("。！？!?", r) {
			count++
		}
	}
	return count
}

func styleVector(chunk string) [5]float64 {
	totalChars := max(1, len([]rune(chunk)))
	inQuote := false
	dialogueChars := 0
	clausePuncts := 0
	for _, r := range chunk {
		switch r {
		case '“', '「':
			inQuote = true
		case '”', '」':
			inQuote = false
		default:
			if inQuote {
				dialogueChars++
			}
		}
		if strings.ContainsRune("，；、", r) {
			clausePuncts++
		}
	}
	paragraphs := 0
	for _, line := range strings.Split(chunk, "\n") {
		if strings.TrimSpace(line) != "" {
			paragraphs++
		}
	}
	sentences := strings.FieldsFunc(chunk, func(r rune) bool {
		return strings.ContainsRune("。！？!?", r)
	})
	lengths := make([]float64, 0, len(sentences))
	for _, sentence := range sentences {
		if clean := strings.TrimSpace(sentence); clean != "" {
			lengths = append(lengths, float64(len([]rune(clean))))
		}
	}
	mean := float64(totalChars)
	if len(lengths) > 0 {
		sum := 0.0
		for _, length := range lengths {
			sum += length
		}
		mean = sum / float64(len(lengths))
	}
	variance := 0.0
	for _, length := range lengths {
		variance += (length - mean) * (length - mean)
	}
	if len(lengths) > 0 {
		variance /= float64(len(lengths))
	}
	stdDev := math.Sqrt(variance)
	return [5]float64{
		math.Min(1, mean/45),
		math.Min(1, stdDev/20),
		math.Min(1, (float64(clausePuncts)/float64(totalChars))/0.15),
		math.Min(1, (float64(paragraphs)/(float64(totalChars)/100))/2.5),
		math.Min(1, float64(dialogueChars)/float64(totalChars)),
	}
}

func vectorDistance(left, right [5]float64) float64 {
	sum := 0.0
	for index := 0; index < 5; index++ {
		delta := left[index] - right[index]
		sum += delta * delta
	}
	return math.Sqrt(sum / 5)
}
