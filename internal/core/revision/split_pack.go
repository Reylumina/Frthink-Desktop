package revision

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"frthink/internal/textutil"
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

type textSpan struct {
	start int
	end   int
}

// Split divides text into ordered sentences with stable uppercase IDs (S1, S2, ...)
// and populates safety metadata (dialogue/quotes, key numbers, alphanumeric rune count, hints).
func Split(text string) []Sentence {
	if text == "" {
		return nil
	}
	runes := []rune(text)
	offsets := runeByteOffsets(runes)
	merged := mergeRawSpans(splitRawSpans(runes, offsets), text)
	if len(merged) == 0 {
		return nil
	}
	return buildSentences(text, merged)
}

func runeByteOffsets(runes []rune) []int {
	offsets := make([]int, len(runes)+1)
	pos := 0
	for i, r := range runes {
		offsets[i] = pos
		pos += utf8.RuneLen(r)
	}
	offsets[len(runes)] = pos
	return offsets
}

func splitRawSpans(runes []rune, offsets []int) []textSpan {
	var spans []textSpan
	start := 0
	i := 0
	for i < len(runes) {
		r := runes[i]
		if r == '\n' {
			j := i + 1
			for j < len(runes) && unicode.IsSpace(runes[j]) {
				j++
			}
			spans = append(spans, textSpan{start: offsets[start], end: offsets[j]})
			start = j
			i = j
			continue
		}
		if isSentenceEnd(r) {
			j := skipSentenceTerminators(runes, i+1)
			spans = append(spans, textSpan{start: offsets[start], end: offsets[j]})
			start = j
			i = j
			continue
		}
		i++
	}
	if start < len(runes) {
		spans = append(spans, textSpan{start: offsets[start], end: offsets[len(runes)]})
	}
	return spans
}

func skipSentenceTerminators(runes []rune, j int) int {
	for j < len(runes) && (isSentenceEnd(runes[j]) || isClosingPunct(runes[j])) {
		j++
	}
	for j < len(runes) && unicode.IsSpace(runes[j]) {
		j++
	}
	return j
}

func mergeRawSpans(spans []textSpan, text string) []textSpan {
	// Merge whitespace-only spans into neighbors so every sentence has visible content.
	var merged []textSpan
	var pendingPrefix *textSpan
	for _, sp := range spans {
		seg := text[sp.start:sp.end]
		if strings.TrimSpace(seg) == "" {
			switch {
			case len(merged) > 0:
				merged[len(merged)-1].end = sp.end
			case pendingPrefix == nil:
				cp := sp
				pendingPrefix = &cp
			default:
				pendingPrefix.end = sp.end
			}
			continue
		}
		if pendingPrefix != nil {
			sp.start = pendingPrefix.start
			pendingPrefix = nil
		}
		merged = append(merged, sp)
	}
	return merged
}

func buildSentences(text string, spans []textSpan) []Sentence {
	out := make([]Sentence, 0, len(spans))
	for idx, sp := range spans {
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
	offsets := runeByteOffsets(runes)
	var spans []QuoteSpan
	var markers strings.Builder
	for i := 0; i < len(runes); {
		if isApostropheInWord(runes, i) {
			markers.WriteRune(runes[i])
			i++
			continue
		}
		if span, next, ok := matchQuoteAt(runes, offsets, text, i); ok {
			spans = append(spans, span)
			i = next
			continue
		}
		if isQuoteRune(runes[i]) {
			markers.WriteRune(runes[i])
		}
		i++
	}
	return spans, markers.String()
}

// isApostropheInWord skips English apostrophes inside alphanumeric words (e.g. don't).
func isApostropheInWord(runes []rune, index int) bool {
	return runes[index] == '\'' && index > 0 && index+1 < len(runes) &&
		isASCIIAlnum(runes[index-1]) && isASCIIAlnum(runes[index+1])
}

func matchQuoteAt(runes []rune, offsets []int, text string, index int) (QuoteSpan, int, bool) {
	for _, pair := range quotePairs {
		if runes[index] != pair.open {
			continue
		}
		closeIdx := findClosingQuote(runes, index, pair.close)
		if closeIdx > index {
			bStart := offsets[index]
			bEnd := offsets[closeIdx+1]
			return QuoteSpan{Start: bStart, End: bEnd, Text: text[bStart:bEnd]}, closeIdx + 1, true
		}
	}
	return QuoteSpan{}, index, false
}

func findClosingQuote(runes []rune, openIndex int, closing rune) int {
	for j := openIndex + 1; j < len(runes); j++ {
		if runes[j] != closing {
			continue
		}
		if closing == '\'' && isApostropheInWord(runes, j) {
			continue
		}
		return j
	}
	return -1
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
	if matchedCliches := matchedTerms(text, aiClicheTerms, 4); len(matchedCliches) > 0 {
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
	if matchedSummary := matchedTerms(text, summaryTerms, 3); len(matchedSummary) > 0 {
		hints = append(hints, "疑似总结/升华："+strings.Join(matchedSummary, "、")+"，优先判断整句删除")
	}
	if hasDialogue {
		hints = append(hints, "含对白：只删旁白套话，保留对白")
	}
	if hasRepeatedEmphasis(text) {
		hints = append(hints, "机械强调：连续感叹或疑问，保留一处")
	}
	if len(hints) > 6 {
		hints = hints[:6]
	}
	return hints
}

func matchedTerms(text string, terms []string, limit int) []string {
	var matched []string
	for _, term := range terms {
		if strings.Contains(text, term) {
			matched = append(matched, term)
			if len(matched) >= limit {
				break
			}
		}
	}
	return matched
}

func hasRepeatedEmphasis(text string) bool {
	return strings.Contains(text, "！！") || strings.Contains(text, "？？") ||
		strings.Contains(text, "!!") || strings.Contains(text, "??")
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
	p := &packer{sentences: sentences, budget: budget, plan: plan}
	for _, para := range groupSentenceParagraphs(sentences) {
		p.addParagraph(para)
	}
	p.commit()
	return p.finalize()
}

func groupSentenceParagraphs(sentences []Sentence) [][]Sentence {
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
	return paragraphs
}

type packer struct {
	sentences []Sentence
	budget    Budget
	plan      Plan
	current   []Sentence
}

func (p *packer) addParagraph(para []Sentence) {
	candidate := make([]Sentence, 0, len(p.current)+len(para))
	candidate = append(candidate, p.current...)
	candidate = append(candidate, para...)
	inTok, outTok := estimateBatchTokens(candidate, p.sentences)
	if p.withinBudget(inTok, outTok) {
		p.current = candidate
		return
	}
	p.commit()
	for _, s := range para {
		p.addSentence(s)
	}
}

func (p *packer) addSentence(s Sentence) {
	candidate := make([]Sentence, 0, len(p.current)+1)
	candidate = append(candidate, p.current...)
	candidate = append(candidate, s)
	inTok, outTok := estimateBatchTokens(candidate, p.sentences)
	if p.withinBudget(inTok, outTok) {
		p.current = candidate
		return
	}
	if len(p.current) > 0 {
		p.commit()
		inTok, outTok = estimateBatchTokens([]Sentence{s}, p.sentences)
		if p.withinBudget(inTok, outTok) {
			p.current = []Sentence{s}
			return
		}
	}
	p.plan.Oversized = append(p.plan.Oversized, Batch{
		Sentences:       []Sentence{s},
		EstimatedInput:  inTok,
		EstimatedOutput: outTok,
		Oversized:       true,
		OversizedReason: oversizedReason(p.budget, inTok),
	})
}

func (p *packer) withinBudget(inTok, outTok int) bool {
	return p.budget.AvailableInputTokens > 0 && p.budget.AvailableOutputTokens > 0 &&
		inTok <= p.budget.AvailableInputTokens && outTok <= p.budget.AvailableOutputTokens
}

func (p *packer) commit() {
	if len(p.current) == 0 {
		return
	}
	inTok, outTok := estimateBatchTokens(p.current, p.sentences)
	p.plan.Batches = append(p.plan.Batches, Batch{
		Index:           len(p.plan.Batches),
		Sentences:       append([]Sentence(nil), p.current...),
		PrevNeighbors:   neighborsBefore(p.sentences, p.current[0].Index),
		NextNeighbors:   neighborsAfter(p.sentences, p.current[len(p.current)-1].Index),
		EstimatedInput:  inTok,
		EstimatedOutput: outTok,
	})
	p.current = nil
}

func (p *packer) finalize() Plan {
	plan := p.plan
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
			inTokens += EstimateTokens(fmt.Sprintf("[只读 %s] %s", n.ID, textutil.TruncateRunes(n.Text, NeighborMaxRunes))) + 8
		}
		for _, n := range next {
			inTokens += EstimateTokens(fmt.Sprintf("[只读 %s] %s", n.ID, textutil.TruncateRunes(n.Text, NeighborMaxRunes))) + 8
		}
	}
	return inTokens, outTokens
}
