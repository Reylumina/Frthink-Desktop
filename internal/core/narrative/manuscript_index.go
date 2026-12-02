package narrative

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"frthink/internal/core/llm"
)

// ManuscriptExcerpt is one historical sentence/paragraph window returned by
// lexical recall. Index is the window's position in the scanned prefix.
type ManuscriptExcerpt struct {
	Index int
	Text  string
	Score float64
}

// RecallHistoricalExcerpts ports the non-incremental ManuscriptIndex fallback.
// It removes the active trailing window, honors the causal UTF-16 cutoff, and
// ranks historical paragraph windows with BM25 plus literal proper-noun hits.
func RecallHistoricalExcerpts(
	fullManuscript string,
	activeWindowText string,
	queryTerms []string,
	instructionText string,
	causalLimit *int,
	maxResults int,
	maxTokens int,
) []ManuscriptExcerpt {
	prefix := uncoveredHistoryPrefix(fullManuscript, activeWindowText, causalLimit)
	if strings.TrimSpace(prefix) == "" {
		return nil
	}
	windows := buildManuscriptWindows(prefix)
	if len(windows) == 0 {
		return nil
	}
	cleanedTerms := normalizedQueryTerms(queryTerms, instructionText)
	queryTokens := tokenizeManuscript(cleanedTermsText(cleanedTerms))
	if len(queryTokens) == 0 && len(cleanedTerms) == 0 {
		return nil
	}
	if maxResults <= 0 {
		maxResults = 3
	}
	if maxTokens <= 0 {
		maxTokens = 600
	}

	docTokens := make([][]string, len(windows))
	totalTokens := 0
	for index, window := range windows {
		docTokens[index] = tokenizeManuscript(window)
		totalTokens += len(docTokens[index])
	}
	docCount := float64(len(windows))
	avgLen := max(1.0, float64(totalTokens)/docCount)
	df := map[string]int{}
	for _, tokens := range docTokens {
		seen := map[string]bool{}
		for _, token := range tokens {
			if !seen[token] {
				seen[token] = true
				df[token]++
			}
		}
	}
	uniqueQueryTokens := uniqueStrings(queryTokens)
	const k1 = 1.5
	const b = 0.75

	scored := make([]ManuscriptExcerpt, 0)
	for index, window := range windows {
		tokens := docTokens[index]
		if len(tokens) == 0 {
			continue
		}
		tf := map[string]int{}
		for _, token := range tokens {
			tf[token]++
		}
		docLen := float64(len(tokens))
		score := 0.0
		for _, query := range uniqueQueryTokens {
			frequency := tf[query]
			if frequency == 0 {
				continue
			}
			n := float64(df[query])
			idf := math.Log((docCount-n+0.5)/(n+0.5) + 1)
			f := float64(frequency)
			denominator := f + k1*(1-b+b*(docLen/avgLen))
			score += idf * ((f * (k1 + 1)) / denominator)
		}
		lowerWindow := strings.ToLower(window)
		for _, term := range cleanedTerms {
			if len([]rune(term)) >= 2 && strings.Contains(lowerWindow, strings.ToLower(term)) {
				score += 2.5
			}
		}
		if score > 0.5 {
			if len(windows) > 1 {
				score += 0.05 * (float64(index) / float64(len(windows)-1))
			}
			scored = append(scored, ManuscriptExcerpt{Index: index, Text: window, Score: score})
		}
	}
	if len(scored) == 0 {
		return nil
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

// uncoveredHistoryPrefix returns the causal text before the active tail. The
// active tail is measured in code points, matching Swift's String.count.
func uncoveredHistoryPrefix(fullManuscript, activeWindowText string, causalLimit *int) string {
	causalText := fullManuscript
	if causalLimit != nil && *causalLimit > 0 && *causalLimit <= utf16Length(fullManuscript) {
		causalText = utf16Prefix(fullManuscript, *causalLimit)
	}
	fullRunes := []rune(strings.TrimSpace(causalText))
	activeRunes := len([]rune(activeWindowText))
	if len(fullRunes) <= activeRunes+80 {
		return ""
	}
	end := len(fullRunes) - activeRunes
	return strings.TrimSpace(string(fullRunes[:end]))
}

// buildManuscriptWindows groups short paragraphs and flattens long ones without
// punctuation, so one oversized window cannot consume the recall budget.
func buildManuscriptWindows(text string) []string {
	paragraphs := strings.Split(text, "\n")
	windows := make([]string, 0)
	buffer := ""
	for _, raw := range paragraphs {
		paragraph := strings.TrimSpace(raw)
		if paragraph == "" {
			continue
		}
		if len([]rune(paragraph)) > 420 {
			if buffer != "" {
				windows = append(windows, buffer)
				buffer = ""
			}
			windows = append(windows, splitLongManuscriptWindow(paragraph, 280, 240)...)
			continue
		}
		if buffer == "" {
			buffer = paragraph
			continue
		}
		if len([]rune(buffer))+len([]rune(paragraph))+1 <= 340 {
			buffer += "\n" + paragraph
		} else {
			windows = append(windows, buffer)
			buffer = paragraph
		}
	}
	if buffer != "" {
		windows = append(windows, buffer)
	}
	return windows
}

func splitLongManuscriptWindow(paragraph string, target, stride int) []string {
	runes := []rune(strings.TrimSpace(paragraph))
	if len(runes) == 0 {
		return nil
	}
	if target <= 0 {
		target = 280
	}
	if stride <= 0 || stride >= target {
		stride = target / 2
	}
	out := make([]string, 0, len(runes)/stride+1)
	for start := 0; start < len(runes); start += stride {
		end := min(len(runes), start+target)
		slice := strings.TrimSpace(string(runes[start:end]))
		if slice != "" {
			out = append(out, slice)
		}
		if end == len(runes) {
			break
		}
	}
	return out
}

func normalizedQueryTerms(terms []string, instructionText string) []string {
	raw := append([]string(nil), terms...)
	raw = append(raw, strings.FieldsFunc(instructionText, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r)
	})...)
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if len([]rune(trimmed)) < 2 {
			continue
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, trimmed)
	}
	return out
}

func cleanedTermsText(terms []string) string {
	return strings.Join(terms, " ")
}

// tokenizeManuscript emits lower-case ASCII words and CJK character bigrams.
// The bigram shape matches the iOS tokenizer and works without a dictionary.
func tokenizeManuscript(text string) []string {
	tokens := make([]string, 0)
	var ascii strings.Builder
	cjk := make([]rune, 0, 4)

	flushASCII := func() {
		word := ascii.String()
		if len(word) >= 2 {
			tokens = append(tokens, word)
		}
		ascii.Reset()
	}
	flushCJK := func() {
		if len(cjk) == 0 {
			return
		}
		if len(cjk) == 1 {
			tokens = append(tokens, string(cjk[0]))
		} else {
			for index := 0; index+1 < len(cjk); index++ {
				tokens = append(tokens, string(cjk[index:index+2]))
			}
		}
		cjk = cjk[:0]
	}

	for _, r := range text {
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			flushCJK()
			ascii.WriteRune(unicode.ToLower(r))
		case r >= 0x4E00 && r <= 0x9FFF:
			flushASCII()
			cjk = append(cjk, r)
		default:
			flushASCII()
			flushCJK()
		}
	}
	flushASCII()
	flushCJK()
	return tokens
}

func utf16Prefix(text string, units int) string {
	if units <= 0 {
		return ""
	}
	return text[:byteAtUTF16(text, units)]
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
