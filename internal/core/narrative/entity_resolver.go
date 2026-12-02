package narrative

import (
	"frthink/internal/core/models"
	"sort"
	"strings"
	"unicode"
)

// The lists and helpers here mirror `NarrativeEntityResolver` on iOS. They keep the
// entity archive deterministic: a chat reply may name 侍卫 or 老者 and the pass must not
// create a page for it, an alias that is only a pronoun must not be stored, and a second
// extraction must add sentences rather than replace the ones already recorded.

// genericRoleTerms are the unattributed titles that appear in every scene. A page for
// one of them would collect facts about several people at once.
var genericRoleTerms = map[string]bool{
	"师父": true, "师傅": true, "师兄": true, "师姐": true, "师弟": true, "师妹": true,
	"掌门": true, "掌柜": true, "小二": true, "店小二": true, "侍卫": true, "守卫": true,
	"护卫": true, "黑衣人": true, "蒙面人": true, "老者": true, "老人": true, "少年": true,
	"少女": true, "男子": true, "女子": true, "青年": true, "妇人": true, "父亲": true,
	"母亲": true, "父皇": true, "母后": true, "陛下": true, "殿下": true, "大人": true,
	"老爷": true, "夫人": true, "小姐": true, "公子": true, "姑娘": true, "老板": true,
	"大夫": true, "郎中": true, "船夫": true, "车夫": true, "路人": true, "旁人": true,
}

var pronounTerms = map[string]bool{
	"他": true, "她": true, "它": true, "我": true, "你": true, "您": true,
	"他们": true, "她们": true, "它们": true, "我们": true, "你们": true, "众人": true,
}

const comparisonPunctuation = "；;，,。！!？?、\n\r\t #-*“”\"‘’（）()【[]】：:—…"

// sentenceTerminators end a sentence for the splitter; trailing closers belong to the
// sentence they close.
const sentenceTerminators = "。！？!?；;"

const trailingClosers = "”」』’）)\"'】]"

// NormalizeEntityName lowercases a name, drops every space and folds the full-width
// punctuation that authors mix into their names.
func NormalizeEntityName(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	for _, r := range strings.ToLower(text) {
		if unicode.IsSpace(r) || r == '\u3000' {
			continue
		}
		switch r {
		case '（':
			out.WriteRune('(')
		case '）':
			out.WriteRune(')')
		case '－', '—', '–':
			out.WriteRune('-')
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// IsGenericRoleTerm reports whether a name is an unattributed title or a pronoun, which
// must not become a page or an alias.
func IsGenericRoleTerm(text string) bool {
	key := NormalizeEntityName(text)
	if key == "" {
		return true
	}
	return genericRoleTerms[key] || pronounTerms[key]
}

// SanitizedAliases drops empties, the canonical name itself and generic titles, keeping
// the first spelling of each normalized name.
func SanitizedAliases(aliases []string, canonicalName string) []string {
	canonical := NormalizeEntityName(canonicalName)
	seen := make(map[string]bool, len(aliases)+1)
	if canonical != "" {
		seen[canonical] = true
	}
	out := make([]string, 0, len(aliases))
	for _, raw := range aliases {
		trimmed := strings.TrimSpace(raw)
		key := NormalizeEntityName(trimmed)
		if key == "" || IsGenericRoleTerm(trimmed) || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, trimmed)
	}
	return out
}

// SplitSentences breaks text into paragraphs first and sentences second, so a decimal
// point inside a paragraph cannot invent a sentence. A terminator followed by a closing
// quote stays with the sentence it closes.
func SplitSentences(text string) []string {
	sentences := make([]string, 0, 8)
	for _, paragraph := range strings.Split(text, "\n") {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph == "" {
			continue
		}
		runes := []rune(paragraph)
		start := 0
		for index := 0; index < len(runes); index++ {
			if !strings.ContainsRune(sentenceTerminators, runes[index]) {
				continue
			}
			end := index + 1
			for end < len(runes) && strings.ContainsRune(trailingClosers, runes[end]) {
				end++
			}
			if piece := strings.TrimSpace(string(runes[start:end])); piece != "" {
				sentences = append(sentences, piece)
			}
			start = end
			index = end - 1
		}
		if piece := strings.TrimSpace(string(runes[start:])); piece != "" {
			sentences = append(sentences, piece)
		}
	}
	return sentences
}

// comparisonKey keeps only the characters that carry meaning, so a sentence recorded as
// 「他转身」 is not added again as 「他 转身。」.
func comparisonKey(text string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsSpace(r) || strings.ContainsRune(comparisonPunctuation, r) {
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

// joinSentences glues sentences back together, adding the full stop the splitter may have
// removed when the pieces came from separate sentences.
func joinSentences(sentences []string) string {
	var out strings.Builder
	for _, sentence := range sentences {
		if out.Len() > 0 {
			last := []rune(out.String())
			tail := last[len(last)-1]
			if !strings.ContainsRune(sentenceTerminators, tail) && !strings.ContainsRune(trailingClosers, tail) {
				out.WriteString("。")
			}
		}
		out.WriteString(sentence)
	}
	return out.String()
}

// AppendUniqueSentences keeps the recorded text and appends only the sentences of the
// incoming text that are not already there, which is how iOS stops a second extraction
// from overwriting the history a first one wrote. The sentences land on their own line.
func AppendUniqueSentences(existing, incoming string) string {
	return appendUniqueSentencesWithin(existing, incoming, "\n")
}

// appendUniqueSentencesWithin is the same rule with the separator chosen by the caller:
// an event's causal fields read as one paragraph, so they join without a line break.
func appendUniqueSentencesWithin(existing, incoming, separator string) string {
	oldText := strings.TrimSpace(existing)
	newText := strings.TrimSpace(incoming)
	if newText == "" {
		return existing
	}
	if oldText == "" {
		return newText
	}
	oldKey := comparisonKey(oldText)
	seen := make(map[string]bool, 4)
	additions := make([]string, 0, 4)
	for _, sentence := range SplitSentences(newText) {
		key := comparisonKey(sentence)
		if key == "" || strings.Contains(oldKey, key) || seen[key] {
			continue
		}
		seen[key] = true
		additions = append(additions, sentence)
	}
	if len(additions) == 0 {
		return existing
	}
	return oldText + separator + joinSentences(additions)
}

// TrimToSentenceBoundary cuts text to at most maxLength runes without leaving half a
// sentence, falling back to a soft break when the first sentence alone is too long.
func TrimToSentenceBoundary(text string, maxLength int) string {
	trimmed := strings.TrimSpace(text)
	if maxLength <= 0 || len([]rune(trimmed)) <= maxLength {
		return trimmed
	}
	sentences := SplitSentences(trimmed)
	kept := make([]string, 0, len(sentences))
	used := 0
	for _, sentence := range sentences {
		cost := len([]rune(sentence))
		if len(kept) > 0 {
			cost++
		}
		if used+cost > maxLength {
			break
		}
		kept = append(kept, sentence)
		used += cost
	}
	if len(kept) > 0 {
		return joinSentences(kept)
	}
	first := []rune(sentences[0])
	if len(first) <= maxLength {
		return string(first)
	}
	slice := first[:maxLength]
	softBreaks := "，,；;、：:"
	for index := len(slice) - 1; index >= maxLength/2; index-- {
		if strings.ContainsRune(softBreaks, slice[index]) {
			return strings.TrimSpace(string(slice[:index]))
		}
	}
	return string(slice)
}

// DeduplicateCrossFieldText keeps the sentences of primary that are neither repeated
// inside it nor already covered by a reference field, so identity, summary and voice do
// not copy each other.
func DeduplicateCrossFieldText(primary string, referenceTexts []string) string {
	clean := strings.TrimSpace(primary)
	if clean == "" {
		return ""
	}
	references := make([]string, 0, len(referenceTexts))
	for _, text := range referenceTexts {
		if key := comparisonKey(text); key != "" {
			references = append(references, key)
		}
	}
	seen := make(map[string]bool, 4)
	kept := make([]string, 0, 4)
	for _, sentence := range SplitSentences(clean) {
		key := comparisonKey(sentence)
		if key == "" || seen[key] {
			continue
		}
		covered := false
		for _, reference := range references {
			if strings.Contains(reference, key) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		seen[key] = true
		kept = append(kept, sentence)
	}
	if len(kept) == 0 {
		return ""
	}
	return joinSentences(kept)
}

// HasDuplicateSentencesAcrossFields reports whether identity, summary or voice already
// repeat a sentence, which is what the dedupe pass looks for.
func HasDuplicateSentencesAcrossFields(page EntityPage) bool {
	seen := make(map[string]bool, 8)
	for _, field := range []string{page.Identity, page.Summary, page.VoiceProfile} {
		for _, sentence := range SplitSentences(field) {
			key := comparisonKey(sentence)
			if key == "" {
				continue
			}
			if seen[key] {
				return true
			}
			seen[key] = true
		}
	}
	return false
}

// MergeEntityPage folds one page into another with the rules iOS uses when a dedupe pass
// decides two records are the same person: the preferred name wins when it is not a
// generic title, both sets of aliases are kept sans generic titles, and the text fields
// append instead of replacing.
func MergeEntityPage(target, source EntityPage, preferredName string, now models.Date) EntityPage {
	merged := target
	if name := strings.TrimSpace(preferredName); name != "" && !IsGenericRoleTerm(name) &&
		NormalizeEntityName(name) != NormalizeEntityName(target.Name) {
		merged.Name = name
	}
	extraNames := make([]string, 0, 2)
	for _, name := range []string{target.Name, source.Name} {
		if NormalizeEntityName(name) != NormalizeEntityName(merged.Name) {
			extraNames = append(extraNames, name)
		}
	}
	aliases := append([]string(nil), target.Aliases...)
	aliases = append(aliases, source.Aliases...)
	aliases = append(aliases, extraNames...)
	merged.Aliases = SanitizedAliases(aliases, merged.Name)
	merged.Identity = AppendUniqueSentences(target.Identity, source.Identity)
	merged.Summary = AppendUniqueSentences(target.Summary, source.Summary)
	if merged.Kind == EntityCharacter {
		merged.VoiceProfile = AppendUniqueSentences(target.VoiceProfile, source.VoiceProfile)
	}
	merged.HardBoundaries = dedupeStrings(append(append([]string(nil), target.HardBoundaries...), source.HardBoundaries...))
	merged.Enabled = target.Enabled || source.Enabled
	merged.UpdatedAt = now
	return merged
}

// sortPagesByUpdate orders pages newest first, the order a dedupe prompt lists them in.
func sortPagesByUpdate(pages []EntityPage) {
	sort.SliceStable(pages, func(i, j int) bool {
		if !pages[i].UpdatedAt.Equal(pages[j].UpdatedAt.Time) {
			return pages[i].UpdatedAt.After(pages[j].UpdatedAt.Time)
		}
		return pages[i].ID < pages[j].ID
	})
}

// DedupeCandidates returns up to limit existing pages, the ones sharing most characters
// with the new pages first, so a dedupe prompt reads the records most likely to be the
// same person.
func DedupeCandidates(existing, candidates []EntityPage, limit int) []EntityPage {
	out := append([]EntityPage(nil), existing...)
	if limit <= 0 || len(out) <= limit {
		sortPagesByUpdate(out)
		return out
	}
	wanted := make(map[rune]bool)
	for _, candidate := range candidates {
		for _, name := range append([]string{candidate.Name}, candidate.Aliases...) {
			for _, r := range NormalizeEntityName(name) {
				wanted[r] = true
			}
		}
	}
	overlap := func(page EntityPage) int {
		count := 0
		for _, r := range NormalizeEntityName(page.Name) {
			if wanted[r] {
				count++
			}
		}
		return count
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, right := overlap(out[i]), overlap(out[j])
		if left != right {
			return left > right
		}
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt.Time) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt.Time)
		}
		return out[i].ID < out[j].ID
	})
	return out[:limit]
}
