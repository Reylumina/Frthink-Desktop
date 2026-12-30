package revision

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var factNumberRe = regexp.MustCompile(`[0-9０１２３４５６７８９]+(?:[.,．][0-9０１２３４５６７８９]+)*(?:%|％|公里|千米|厘米|毫米|公斤|千克|分钟|小时|个月|年|月|日|号|岁|米|克|斤|元|块|角|分|倍|层|间|位|名|人|只|匹|头|条|张|把|次|天|秒|度|章|页|句|段|步)?`)

var quotePairs = []struct {
	open  rune
	close rune
}{
	{'“', '”'},
	{'‘', '’'},
	{'「', '」'},
	{'『', '』'},
	{'"', '"'},
	{'\'', '\''},
}

var aiClicheTerms = []string{
	"仿佛", "宛如", "不由得", "禁不住", "隐隐约约", "某种意义上",
	"值得一提", "毫无疑问", "不可否认", "刹那间", "一瞬间", "在这一刻",
}

var summaryTerms = []string{
	"归根结底", "总而言之", "这一切都在", "命运的齿轮", "从此以后",
	"他终于明白", "她终于明白", "这就是", "或许这就是", "意味深长",
}

// Split divides text into ordered sentences with stable uppercase IDs (S1, S2, ...)
// and populates safety metadata (dialogue/quotes, key numbers, alphanumeric rune count, hints).
func Split(text string) []Sentence {
	if text == "" {
		return nil
	}

	type rawSpan struct {
		start int
		end   int
	}
	var spans []rawSpan
	start := 0
	runes := []rune(text)
	byteOffsets := make([]int, len(runes)+1)
	pos := 0
	for i, r := range runes {
		byteOffsets[i] = pos
		pos += utf8.RuneLen(r)
	}
	byteOffsets[len(runes)] = pos

	i := 0
	for i < len(runes) {
		r := runes[i]
		if r == '\n' {
			j := i + 1
			for j < len(runes) && unicode.IsSpace(runes[j]) {
				j++
			}
			spans = append(spans, rawSpan{start: byteOffsets[start], end: byteOffsets[j]})
			start = j
			i = j
			continue
		}
		if isSentenceEnd(r) {
			j := i + 1
			for j < len(runes) && (isSentenceEnd(runes[j]) || isClosingPunct(runes[j])) {
				j++
			}
			for j < len(runes) && unicode.IsSpace(runes[j]) {
				j++
			}
			spans = append(spans, rawSpan{start: byteOffsets[start], end: byteOffsets[j]})
			start = j
			i = j
			continue
		}
		i++
	}
	if start < len(runes) {
		spans = append(spans, rawSpan{start: byteOffsets[start], end: byteOffsets[len(runes)]})
	}

	// Merge whitespace-only spans into neighbors so every sentence has visible content.
	var merged []rawSpan
	var pendingPrefix *rawSpan
	for _, sp := range spans {
		seg := text[sp.start:sp.end]
		if strings.TrimSpace(seg) == "" {
			if len(merged) > 0 {
				merged[len(merged)-1].end = sp.end
			} else {
				cp := sp
				if pendingPrefix == nil {
					pendingPrefix = &cp
				} else {
					pendingPrefix.end = sp.end
				}
			}
			continue
		}
		if pendingPrefix != nil {
			sp.start = pendingPrefix.start
			pendingPrefix = nil
		}
		merged = append(merged, sp)
	}
	if len(merged) == 0 {
		return nil
	}

	out := make([]Sentence, 0, len(merged))
	for idx, sp := range merged {
		seg := text[sp.start:sp.end]
		s := Sentence{
			Index:           idx,
			ID:              fmt.Sprintf("S%d", idx+1),
			Text:            seg,
			Start:           sp.start,
			End:             sp.end,
			EndsWithNewline: strings.ContainsAny(seg, "\r\n"),
		}
		populateSafetyMetadata(&s)
		out = append(out, s)
	}
	return out
}

func isSentenceEnd(r rune) bool {
	switch r {
	case '。', '！', '？', '!', '?', '；', ';', '…':
		return true
	default:
		return false
	}
}

func isClosingPunct(r rune) bool {
	switch r {
	case '”', '’', '」', '』', '）', ')', '】', '》', '〉', '"', '\'':
		return true
	default:
		return false
	}
}

func populateSafetyMetadata(s *Sentence) {
	spans, markers := scanQuotes(s.Text)
	s.QuoteSpans = spans
	s.QuoteMarkers = markers
	if len(spans) > 0 {
		s.HasDialogue = true
		frags := make([]string, 0, len(spans))
		for _, sp := range spans {
			frags = append(frags, sp.Text)
		}
		s.DialogueFragments = frags
	}
	s.Numbers = extractFactNumbers(s.Text)
	s.AlnumCount = countAlnum(s.Text)
	s.Hints = buildHints(s.Text, s.HasDialogue)
}

func scanQuotes(text string) ([]QuoteSpan, string) {
	runes := []rune(text)
	byteOffsets := make([]int, len(runes)+1)
	pos := 0
	for i, r := range runes {
		byteOffsets[i] = pos
		pos += utf8.RuneLen(r)
	}
	byteOffsets[len(runes)] = pos

	var spans []QuoteSpan
	var markers strings.Builder
	i := 0
	for i < len(runes) {
		r := runes[i]
		// Skip English apostrophes inside alphanumeric words (e.g. don't).
		if r == '\'' && i > 0 && i+1 < len(runes) && isASCIIAlnum(runes[i-1]) && isASCIIAlnum(runes[i+1]) {
			markers.WriteRune(r)
			i++
			continue
		}
		matched := false
		for _, pair := range quotePairs {
			if r != pair.open {
				continue
			}
			closeIdx := -1
			for j := i + 1; j < len(runes); j++ {
				if runes[j] == pair.close {
					if pair.close == '\'' && j > 0 && j+1 < len(runes) && isASCIIAlnum(runes[j-1]) && isASCIIAlnum(runes[j+1]) {
						continue
					}
					closeIdx = j
					break
				}
			}
			if closeIdx > i {
				bStart := byteOffsets[i]
				bEnd := byteOffsets[closeIdx+1]
				spans = append(spans, QuoteSpan{
					Start: bStart,
					End:   bEnd,
					Text:  text[bStart:bEnd],
				})
				i = closeIdx + 1
				matched = true
				break
			}
		}
		if !matched {
			if isQuoteRune(r) {
				markers.WriteRune(r)
			}
			i++
		}
	}
	return spans, markers.String()
}

func isQuoteRune(r rune) bool {
	switch r {
	case '“', '”', '‘', '’', '「', '」', '『', '』', '"', '\'':
		return true
	default:
		return false
	}
}

func isASCIIAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func extractFactNumbers(text string) []string {
	matches := factNumberRe.FindAllString(text, -1)
	if len(matches) == 0 {
		return nil
	}
	return matches
}

func countAlnum(text string) int {
	n := 0
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

func buildHints(text string, hasDialogue bool) []string {
	var hints []string
	var matchedCliches []string
	for _, term := range aiClicheTerms {
		if strings.Contains(text, term) {
			matchedCliches = append(matchedCliches, term)
			if len(matchedCliches) >= 4 {
				break
			}
		}
	}
	if len(matchedCliches) > 0 {
		hints = append(hints, "AI 套话："+strings.Join(matchedCliches, "、"))
	}
	if strings.Count(text, "的")+strings.Count(text, "地") >= 3 {
		hints = append(hints, "修饰堆叠：的/地出现较多，精简定语与状语")
	}
	if commas := strings.Count(text, "，") + strings.Count(text, ","); commas >= 4 {
		hints = append(hints, fmt.Sprintf("长句堆叠：逗号 %d 个，拆成长短句", commas))
	}
	if length := utf8.RuneCountInString(strings.TrimSpace(text)); length >= 70 {
		hints = append(hints, fmt.Sprintf("句子偏长：%d 字，删掉可省略的从句", length))
	}
	var matchedSummary []string
	for _, term := range summaryTerms {
		if strings.Contains(text, term) {
			matchedSummary = append(matchedSummary, term)
			if len(matchedSummary) >= 3 {
				break
			}
		}
	}
	if len(matchedSummary) > 0 {
		hints = append(hints, "疑似总结/升华："+strings.Join(matchedSummary, "、")+"，优先判断整句删除")
	}
	if hasDialogue {
		hints = append(hints, "含对白：只删旁白套话，保留对白")
	}
	if strings.Contains(text, "！！") || strings.Contains(text, "？？") || strings.Contains(text, "!!") || strings.Contains(text, "??") {
		hints = append(hints, "机械强调：连续感叹或疑问，保留一处")
	}
	if len(hints) > 6 {
		hints = hints[:6]
	}
	return hints
}

// EstimateTokens estimates token count using the v0.8.405 weighted formula:
// CJK = 1.0, whitespace = 0.2, ASCII alnum/_ = 0.28, other = 0.6, then ceil(sum * 1.2).
func EstimateTokens(text string) int {
	if text == "" {
		return 0
	}
	var weight float64
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r):
			weight += 1.0
		case unicode.IsSpace(r):
			weight += 0.2
		case isASCIIAlnum(r) || r == '_':
			weight += 0.28
		default:
			weight += 0.6
		}
	}
	return int(math.Ceil(weight * 1.2))
}

// NewBudget derives the clamped token Budget using the placeholder batch prompt.
func NewBudget(maxInputTokens, maxOutputTokens int, mode Mode, ctx Context) Budget {
	clampedIn := min(max(maxInputTokens, MinInputBudgetTokens), MaxInputBudgetTokens)
	clampedOut := min(max(maxOutputTokens, MinOutputBudgetTokens), MaxOutputBudgetTokens)
	placeholder := Batch{Index: 998, Total: 999}
	placeholderPrompt := buildUserPrompt(placeholder, nil, mode, ctx)
	fixed := EstimateTokens(SystemPrompt) + EstimateTokens(placeholderPrompt) + 32
	return Budget{
		MaxInputTokens:        clampedIn,
		MaxOutputTokens:       clampedOut,
		FixedPromptTokens:     fixed,
		OutputReserveTokens:   OutputReserveTokens,
		AvailableInputTokens:  clampedIn - fixed,
		AvailableOutputTokens: clampedOut - OutputReserveTokens,
	}
}

// Pack groups sentences into token-budgeted batches respecting paragraph
// boundaries and attaching read-only adjacent neighbors (1 before, 1 after).
func Pack(sentences []Sentence, budget Budget) Plan {
	plan := Plan{Budget: budget}
	if len(sentences) == 0 {
		return plan
	}

	// Group into paragraphs first so same-paragraph sentences batch together.
	var paragraphs [][]Sentence
	var curPara []Sentence
	for _, s := range sentences {
		curPara = append(curPara, s)
		if s.EndsWithNewline {
			paragraphs = append(paragraphs, curPara)
			curPara = nil
		}
	}
	if len(curPara) > 0 {
		paragraphs = append(paragraphs, curPara)
	}

	var current []Sentence
	commit := func() {
		if len(current) == 0 {
			return
		}
		inTok, outTok := estimateBatchTokens(current, sentences)
		b := Batch{
			Index:           len(plan.Batches),
			Sentences:       append([]Sentence(nil), current...),
			PrevNeighbors:   neighborsBefore(sentences, current[0].Index),
			NextNeighbors:   neighborsAfter(sentences, current[len(current)-1].Index),
			EstimatedInput:  inTok,
			EstimatedOutput: outTok,
		}
		plan.Batches = append(plan.Batches, b)
		current = nil
	}

	for _, para := range paragraphs {
		if budget.AvailableInputTokens > 0 && budget.AvailableOutputTokens > 0 {
			candidate := make([]Sentence, 0, len(current)+len(para))
			candidate = append(candidate, current...)
			candidate = append(candidate, para...)
			inTok, outTok := estimateBatchTokens(candidate, sentences)
			if inTok <= budget.AvailableInputTokens && outTok <= budget.AvailableOutputTokens {
				current = candidate
				continue
			}
		}
		commit()
		for _, s := range para {
			candidate := make([]Sentence, 0, len(current)+1)
			candidate = append(candidate, current...)
			candidate = append(candidate, s)
			inTok, outTok := estimateBatchTokens(candidate, sentences)
			if budget.AvailableInputTokens > 0 && budget.AvailableOutputTokens > 0 &&
				inTok <= budget.AvailableInputTokens && outTok <= budget.AvailableOutputTokens {
				current = candidate
				continue
			}
			if len(current) > 0 {
				commit()
				inTok, outTok = estimateBatchTokens([]Sentence{s}, sentences)
				if budget.AvailableInputTokens > 0 && budget.AvailableOutputTokens > 0 &&
					inTok <= budget.AvailableInputTokens && outTok <= budget.AvailableOutputTokens {
					current = []Sentence{s}
					continue
				}
			}
			reason := oversizedReason(budget, inTok)
			plan.Oversized = append(plan.Oversized, Batch{
				Sentences:       []Sentence{s},
				EstimatedInput:  inTok,
				EstimatedOutput: outTok,
				Oversized:       true,
				OversizedReason: reason,
			})
		}
	}
	commit()

	total := len(plan.Batches)
	for i := range plan.Batches {
		plan.Batches[i].Index = i
		plan.Batches[i].Total = total
	}
	plan.OversizedCount = len(plan.Oversized)
	return plan
}

func oversizedReason(budget Budget, singleInputTokens int) string {
	if budget.AvailableInputTokens <= 0 {
		return ReasonPromptExceedsInputBudget
	}
	if singleInputTokens > budget.AvailableInputTokens {
		return ReasonSentenceExceedsInput
	}
	return ReasonSentenceExceedsOutput
}

func neighborsBefore(all []Sentence, firstIdx int) []Sentence {
	if firstIdx <= 0 || len(all) == 0 {
		return nil
	}
	start := max(0, firstIdx-NeighborCount)
	return append([]Sentence(nil), all[start:firstIdx]...)
}

func neighborsAfter(all []Sentence, lastIdx int) []Sentence {
	if lastIdx < 0 || lastIdx >= len(all)-1 {
		return nil
	}
	end := min(len(all), lastIdx+1+NeighborCount)
	return append([]Sentence(nil), all[lastIdx+1:end]...)
}

func estimateBatchTokens(targets []Sentence, all []Sentence) (inTokens, outTokens int) {
	if len(targets) == 0 {
		return 0, 0
	}
	inTokens = 32
	for _, s := range targets {
		inTokens += EstimateTokens(fmt.Sprintf("[%s] %s", s.ID, s.Text)) + 10
		if len(s.Hints) > 0 {
			inTokens += EstimateTokens("\n[提示] "+strings.Join(s.Hints, "；")) + 110
		}
		outTokens += max(64, 2*EstimateTokens(s.Text)+72)
	}
	prev := neighborsBefore(all, targets[0].Index)
	next := neighborsAfter(all, targets[len(targets)-1].Index)
	if len(prev) > 0 || len(next) > 0 {
		inTokens += 16
		for _, n := range prev {
			inTokens += EstimateTokens(fmt.Sprintf("[只读 %s] %s", n.ID, truncateRunes(n.Text, NeighborMaxRunes, true))) + 8
		}
		for _, n := range next {
			inTokens += EstimateTokens(fmt.Sprintf("[只读 %s] %s", n.ID, truncateRunes(n.Text, NeighborMaxRunes, true))) + 8
		}
	}
	return inTokens, outTokens
}

func truncateRunes(s string, maxRunes int, ellipsis bool) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	if ellipsis {
		return string(r[:maxRunes]) + "…"
	}
	return string(r[:maxRunes])
}
