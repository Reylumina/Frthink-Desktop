package narrative

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

type bm25SentenceWindow struct {
	Text        string
	UTF16Start  int
	UTF16Length int
}

type bm25CachedPage struct {
	PageIndex    int
	ContentHash  string
	UTF16Start   int
	UTF16Length  int
	Windows      []bm25SentenceWindow
	WindowTokens [][]string
	PageDF       map[string]int
}

// IncrementalBM25Index caches tokenized sentence windows per manuscript page.
// A page whose content hash and UTF-16 offset are unchanged is not tokenized
// again; only edited tail pages are rebuilt.
type IncrementalBM25Index struct {
	Pages map[int]bm25CachedPage
}

// CachedPageCount reports how many pages are currently indexed.
func (i *IncrementalBM25Index) CachedPageCount() int {
	if i == nil {
		return 0
	}
	return len(i.Pages)
}

// UpdatePage rebuilds one page only when its content hash or offset changed.
func (i *IncrementalBM25Index) UpdatePage(index int, text string, utf16Start int) bool {
	if i == nil {
		return false
	}
	hash := models.ContentHash(text)
	if existing, ok := i.Pages[index]; ok && existing.ContentHash == hash && existing.UTF16Start == utf16Start {
		return false
	}
	windows := buildBM25SentenceWindows(text)
	tokens := make([][]string, len(windows))
	pageDF := map[string]int{}
	for windowIndex, window := range windows {
		tokens[windowIndex] = tokenizeManuscript(window.Text)
		seen := map[string]bool{}
		for _, token := range tokens[windowIndex] {
			if !seen[token] {
				seen[token] = true
				pageDF[token]++
			}
		}
	}
	if i.Pages == nil {
		i.Pages = map[int]bm25CachedPage{}
	}
	i.Pages[index] = bm25CachedPage{
		PageIndex: index, ContentHash: hash, UTF16Start: utf16Start,
		UTF16Length: utf16Length(text), Windows: windows,
		WindowTokens: tokens, PageDF: pageDF,
	}
	return true
}

// RemovePages drops cached pages at or after startIndex.
func (i *IncrementalBM25Index) RemovePages(startIndex int) {
	if i == nil {
		return
	}
	for index := range i.Pages {
		if index >= startIndex {
			delete(i.Pages, index)
		}
	}
}

// Recall ranks cached sentence windows under the causal cutoff, excluding the
// active trailing UTF-16 window. It follows the iOS BM25 parameters.
func (i *IncrementalBM25Index) Recall(
	queryTerms []string,
	instructionText string,
	causalLimit *int,
	excludeTrailingUTF16 int,
	maxResults int,
	maxTokens int,
) []ManuscriptExcerpt {
	if i == nil || len(i.Pages) == 0 {
		return nil
	}
	pages, maxIndexedEnd := bm25OrderedPages(i.Pages)
	upperBound := maxIndexedEnd
	if causalLimit != nil {
		upperBound = min(*causalLimit, maxIndexedEnd)
	}
	limit := bm25EffectiveLimit(causalLimit, upperBound, excludeTrailingUTF16)

	cleanedTerms := normalizedQueryTerms(queryTerms, instructionText)
	queryTokens := tokenizeManuscript(cleanedTermsText(cleanedTerms))
	if len(queryTokens) == 0 && len(cleanedTerms) == 0 {
		return nil
	}
	candidates, globalDF, totalTokenCount := bm25Candidates(pages, limit)
	if len(candidates) == 0 {
		return nil
	}
	docCount := float64(len(candidates))
	avgLen := max(1.0, float64(totalTokenCount)/docCount)
	scored := bm25ScoreExcerpts(candidates, uniqueStrings(queryTokens), cleanedTerms, globalDF, docCount, avgLen)
	if len(scored) == 0 {
		return nil
	}
	return bm25SelectExcerpts(scored, maxResults, maxTokens)
}

// bm25Candidate is one searchable window with its position in the manuscript and
// the tokens the index already counted for it.
type bm25Candidate struct {
	globalIndex int
	text        string
	tokens      []string
}

// preparedTerm is a cleaned query term prepared ahead of the per-candidate comparison:
// its lowercased form, whether it carries case at all, and its rune count.
type preparedTerm struct {
	needle string
	fold   bool
	runes  int
}

// hasCasedRune reports whether folding a string could change it. A term with no cased
// characters matches the raw text exactly as well as a lowered copy of it.
func hasCasedRune(text string) bool {
	for _, r := range text {
		if unicode.IsUpper(r) || unicode.IsLower(r) {
			return true
		}
	}
	return false
}

// bm25OrderedPages returns the pages in offset order and the end of the last one,
// so a causal limit can be clamped to the text that exists.
func bm25OrderedPages(index map[int]bm25CachedPage) ([]bm25CachedPage, int) {
	pageIndices := make([]int, 0, len(index))
	for key := range index {
		pageIndices = append(pageIndices, key)
	}
	sort.Ints(pageIndices)
	pages := make([]bm25CachedPage, 0, len(pageIndices))
	maxEnd := 0
	for _, key := range pageIndices {
		page := index[key]
		pages = append(pages, page)
		if end := page.UTF16Start + page.UTF16Length; end > maxEnd {
			maxEnd = end
		}
	}
	return pages, maxEnd
}

// bm25EffectiveLimit converts the two ways a recall can be bounded into one
// offset limit: the causal boundary, and the trailing text the writer is still
// editing and should not be quoted back.
func bm25EffectiveLimit(causalLimit *int, upperBound, excludeTrailingUTF16 int) *int {
	if excludeTrailingUTF16 <= 0 {
		return causalLimit
	}
	limit := max(0, upperBound-excludeTrailingUTF16)
	return &limit
}

// bm25Candidates collects the windows inside the limit together with the document
// frequencies and token total the score needs. A page that fits whole contributes
// its own counts; a page cut by the limit counts each window once.
func bm25Candidates(pages []bm25CachedPage, limit *int) ([]bm25Candidate, map[string]int, int) {
	candidates := make([]bm25Candidate, 0)
	globalDF := map[string]int{}
	totalTokenCount := 0
	counter := 0
	for _, page := range pages {
		if limit != nil && page.UTF16Start >= *limit {
			break
		}
		pageEnd := page.UTF16Start + page.UTF16Length
		if limit == nil || pageEnd <= *limit {
			for token, count := range page.PageDF {
				globalDF[token] += count
			}
			for windowIndex, window := range page.Windows {
				tokens := page.WindowTokens[windowIndex]
				totalTokenCount += len(tokens)
				candidates = append(candidates, bm25Candidate{counter, window.Text, tokens})
				counter++
			}
			continue
		}
		for windowIndex, window := range page.Windows {
			globalWindowEnd := page.UTF16Start + window.UTF16Start + window.UTF16Length
			if globalWindowEnd > *limit {
				continue
			}
			tokens := page.WindowTokens[windowIndex]
			totalTokenCount += len(tokens)
			seen := map[string]bool{}
			for _, token := range tokens {
				if !seen[token] {
					seen[token] = true
					globalDF[token]++
				}
			}
			candidates = append(candidates, bm25Candidate{counter, window.Text, tokens})
			counter++
		}
	}
	return candidates, globalDF, totalTokenCount
}

// bm25ScoreExcerpts scores every candidate with BM25 and adds two smaller terms:
// an exact phrase hit from the query terms, and a position bonus that prefers the
// later of two equally relevant windows, because new writing follows old.
func bm25ScoreExcerpts(candidates []bm25Candidate, uniqueQueryTokens, cleanedTerms []string, globalDF map[string]int, docCount, avgLen float64) []ManuscriptExcerpt {
	const k1 = 1.5
	const b = 0.75
	// The cleaned terms are compared against every candidate, so their lowercased form
	// and rune count are prepared once rather than recomputed per candidate.
	prepared := make([]preparedTerm, 0, len(cleanedTerms))
	for _, term := range cleanedTerms {
		prepared = append(prepared, preparedTerm{needle: strings.ToLower(term), fold: hasCasedRune(term), runes: len([]rune(term))})
	}
	scored := make([]ManuscriptExcerpt, 0, len(candidates))
	for _, item := range candidates {
		if len(item.tokens) == 0 {
			continue
		}
		tf := map[string]int{}
		for _, token := range item.tokens {
			tf[token]++
		}
		docLen := float64(len(item.tokens))
		score := 0.0
		for _, query := range uniqueQueryTokens {
			frequency := tf[query]
			if frequency == 0 {
				continue
			}
			n := float64(globalDF[query])
			idf := math.Log((docCount-n+0.5)/(n+0.5) + 1)
			f := float64(frequency)
			denominator := f + k1*(1-b+b*(docLen/avgLen))
			score += idf * ((f * (k1 + 1)) / denominator)
		}
		var lowerText string
		lowered := false
		for _, term := range prepared {
			if term.runes < 2 {
				continue
			}
			// Folding the excerpt is only needed for a term that carries case, which for
			// Chinese prose is never: a term without cased characters matches the raw
			// text exactly as well as a lowered copy.
			if !term.fold {
				if strings.Contains(item.text, term.needle) {
					score += 2.5
				}
				continue
			}
			if !lowered {
				lowerText = strings.ToLower(item.text)
				lowered = true
			}
			if strings.Contains(lowerText, term.needle) {
				score += 2.5
			}
		}
		if score <= 0.5 {
			continue
		}
		if len(candidates) > 1 {
			score += 0.05 * (float64(item.globalIndex) / float64(len(candidates)-1))
		}
		scored = append(scored, ManuscriptExcerpt{Index: item.globalIndex, Text: item.text, Score: score})
	}
	return scored
}

// bm25SelectExcerpts keeps the best scoring windows under the token budget and
// returns them in manuscript order, because the writer reads them as one passage.
// The first excerpt is always kept: a budget too small for anything would
// otherwise return nothing while the model asked for context.
func bm25SelectExcerpts(scored []ManuscriptExcerpt, maxResults, maxTokens int) []ManuscriptExcerpt {
	if maxResults <= 0 {
		maxResults = 3
	}
	if maxTokens <= 0 {
		maxTokens = 600
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		return scored[i].Index < scored[j].Index
	})
	if len(scored) > maxResults {
		scored = scored[:maxResults]
	}
	sort.SliceStable(scored, func(i, j int) bool { return scored[i].Index < scored[j].Index })
	selected := make([]ManuscriptExcerpt, 0, len(scored))
	usedTokens := 0
	for _, item := range scored {
		cost := llm.Estimate(item.Text)
		if len(selected) > 0 && usedTokens+cost > maxTokens {
			continue
		}
		usedTokens += cost
		selected = append(selected, item)
	}
	return selected
}

// bm25Span is a rune range inside one manuscript text.
type bm25Span struct {
	start int
	end   int
}

// buildBM25SentenceWindows cuts a manuscript into overlapping three-sentence
// windows, because recall should be able to match a query that spans one
// sentence boundary. Offsets are UTF-16 so they line up with the anchors the
// editor stores.
func buildBM25SentenceWindows(text string) []bm25SentenceWindow {
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	offsets := bm25UTF16Offsets(runes)
	spans := splitSentenceSpans(runes)
	normalized := splitLongSpans(runes, spans, offsets)
	if len(normalized) == 0 {
		return nil
	}
	const windowSize = 3
	const stride = 2
	if len(normalized) <= windowSize {
		return []bm25SentenceWindow{bm25Window(runes, offsets, normalized[0].start, normalized[len(normalized)-1].end)}
	}
	windows := make([]bm25SentenceWindow, 0, len(normalized)/stride+1)
	for cursor := 0; cursor < len(normalized); cursor += stride {
		endIndex := min(len(normalized)-1, cursor+windowSize-1)
		windows = append(windows, bm25Window(runes, offsets, normalized[cursor].start, normalized[endIndex].end))
		if endIndex == len(normalized)-1 {
			break
		}
	}
	return windows
}

// bm25UTF16Offsets maps every rune boundary to its UTF-16 offset. A code point
// above the BMP counts as two units, which is what the editor's anchors use.
func bm25UTF16Offsets(runes []rune) []int {
	offsets := make([]int, len(runes)+1)
	for index, r := range runes {
		width := 1
		if r > 0xFFFF {
			width = 2
		}
		offsets[index+1] = offsets[index] + width
	}
	return offsets
}

// splitSentenceSpans cuts at newlines and at sentence-ending punctuation, keeping
// a closing quote with the sentence it closes.
func splitSentenceSpans(runes []rune) []bm25Span {
	spans := make([]bm25Span, 0, len(runes)/24+1)
	flush := func(start, end int) {
		if trimmed, ok := trimBM25Span(runes, start, end); ok {
			spans = append(spans, trimmed)
		}
	}
	start := 0
	for index := 0; index < len(runes); index++ {
		switch runes[index] {
		case '\n':
			flush(start, index)
			start = index + 1
		case '。', '！', '？', '!', '?':
			end := index + 1
			for end < len(runes) && isClosingQuote(runes[end]) {
				end++
			}
			flush(start, end)
			start = end
			index = end - 1
		}
	}
	flush(start, len(runes))
	return spans
}

func isClosingQuote(r rune) bool {
	switch r {
	case '”', '」', '』', '"':
		return true
	}
	return false
}

func trimBM25Span(runes []rune, start, end int) (bm25Span, bool) {
	for start < end && isBM25Space(runes[start]) {
		start++
	}
	for end > start && isBM25Space(runes[end-1]) {
		end--
	}
	if end <= start {
		return bm25Span{}, false
	}
	return bm25Span{start: start, end: end}, true
}

func isBM25Space(r rune) bool {
	return r == '\n' || r == ' ' || r == '\t' || r == '\r'
}

// splitLongSpans breaks a span that exceeds the 420 UTF-16 unit limit into
// overlapping slices, without cutting a surrogate pair in half.
func splitLongSpans(runes []rune, spans []bm25Span, offsets []int) []bm25Span {
	normalized := make([]bm25Span, 0, len(spans))
	for _, item := range spans {
		length := offsets[item.end] - offsets[item.start]
		if length <= 420 {
			normalized = append(normalized, item)
			continue
		}
		offset := item.start
		for offset < item.end {
			sliceLen := min(280, item.end-offset)
			if offset+sliceLen < item.end && sliceLen > 1 &&
				runes[offset+sliceLen] >= 0xDC00 && runes[offset+sliceLen] <= 0xDFFF {
				sliceLen--
			}
			normalized = append(normalized, bm25Span{start: offset, end: offset + sliceLen})
			if offset+sliceLen >= item.end {
				break
			}
			offset += max(1, sliceLen-40)
		}
	}
	return normalized
}

func bm25Window(runes []rune, offsets []int, start, end int) bm25SentenceWindow {
	return bm25SentenceWindow{
		Text: string(runes[start:end]), UTF16Start: offsets[start],
		UTF16Length: offsets[end] - offsets[start],
	}
}
