package models

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	// CorpusFragmentMaxRunes is the paragraph budget for one extraction fragment.
	CorpusFragmentMaxRunes = 3000
	// CorpusMaxCategories caps the category hints sent with an extraction request.
	CorpusMaxCategories = 128
)

// CorpusExtractResult is the JSON envelope an extraction reply returns.
type CorpusExtractResult struct {
	Entries []struct {
		Source   string   `json:"source"`
		Title    string   `json:"title"`
		Text     string   `json:"text"`
		Category string   `json:"category"`
		Tags     []string `json:"tags"`
	} `json:"entries"`
}

// CorpusLibraryCategories returns the distinct trimmed categories already used
// in a library, in first-seen order.
func CorpusLibraryCategories(library CorpusLibrary) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, entry := range library.Entries {
		cat := strings.TrimSpace(entry.Category)
		if cat == "" || seen[cat] {
			continue
		}
		seen[cat] = true
		out = append(out, cat)
		if len(out) >= CorpusMaxCategories {
			break
		}
	}
	return out
}

// SplitCorpusFragments groups paragraphs within maxRunes and splits longer
// paragraphs into rune-bounded pieces, so each fragment fits one request.
func SplitCorpusFragments(text string, maxRunes int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if maxRunes <= 0 {
		maxRunes = CorpusFragmentMaxRunes
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	var out []string
	var buf strings.Builder
	bufRunes := 0
	flush := func() {
		if part := strings.TrimSpace(buf.String()); part != "" {
			out = append(out, part)
		}
		buf.Reset()
		bufRunes = 0
	}
	for para := range strings.SplitSeq(normalized, "\n\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		runes := []rune(para)
		if len(runes) > maxRunes {
			flush()
			for start := 0; start < len(runes); start += maxRunes {
				end := min(start+maxRunes, len(runes))
				if part := strings.TrimSpace(string(runes[start:end])); part != "" {
					out = append(out, part)
				}
			}
			continue
		}
		if bufRunes > 0 && bufRunes+len(runes)+2 > maxRunes {
			flush()
		}
		if buf.Len() > 0 {
			buf.WriteString("\n\n")
			bufRunes += 2
		}
		buf.WriteString(para)
		bufRunes += len(runes)
	}
	flush()
	return out
}

// CollectSessionCorpusFragments extracts unprocessed assistant messages into
// fragments and returns the processed message keys that produced them.
func CollectSessionCorpusFragments(messages []ChatMessage, processedKeys []string) ([]string, []string) {
	seen := make(map[string]bool, len(processedKeys))
	for _, key := range processedKeys {
		seen[key] = true
	}
	var fragments []string
	var keys []string
	for _, message := range messages {
		if message.Role != RoleAssistant {
			continue
		}
		key := "msg:" + message.ID
		if seen[key] {
			continue
		}
		content := strings.TrimSpace(message.Content())
		if content == "" {
			continue
		}
		fragments = append(fragments, SplitCorpusFragments(content, CorpusFragmentMaxRunes)...)
		keys = append(keys, key)
		seen[key] = true
		if len(fragments) >= CorpusMaxCategories {
			break
		}
	}
	return fragments, keys
}

// ParseCorpusExtractionResponse decodes the first JSON object in raw into new
// corpus entries, skipping blank text and anything already stored or deleted.
func ParseCorpusExtractionResponse(raw string, library CorpusLibrary, sourceLabel string) ([]CorpusEntry, error) {
	object, ok := extractFirstJSONObject(raw)
	if !ok {
		return nil, fmt.Errorf("响应里没有 JSON 对象")
	}
	var payload CorpusExtractResult
	if err := json.Unmarshal([]byte(object), &payload); err != nil {
		return nil, err
	}

	existing := make(map[string]bool, len(library.Entries)+len(library.DeletedTextKeys))
	for _, entry := range library.Entries {
		existing[CorpusTextKey(entry.Text)] = true
	}
	for _, deleted := range library.DeletedTextKeys {
		existing[deleted] = true
	}

	now := Now()
	out := make([]CorpusEntry, 0, len(payload.Entries))
	for _, item := range payload.Entries {
		text := strings.TrimSpace(item.Text)
		if text == "" {
			continue
		}
		key := CorpusTextKey(text)
		if existing[key] {
			continue
		}
		existing[key] = true
		title := strings.TrimSpace(item.Title)
		if title == "" {
			title = "摘录语料"
		}
		category := strings.TrimSpace(item.Category)
		if category == "" {
			category = "未分类"
		}
		tags := item.Tags
		if tags == nil {
			tags = []string{}
		}
		source := sourceLabel
		if source == "" {
			source = strings.TrimSpace(item.Source)
		}
		out = append(out, CorpusEntry{
			ID:        NewID(),
			Title:     title,
			Text:      text,
			Category:  category,
			Tags:      tags,
			Source:    source,
			CreatedAt: now,
		})
	}
	return out, nil
}

// CorpusTextKey normalizes a sentence for duplicate and tombstone checks.
func CorpusTextKey(text string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
}

// CorpusEntryMatchesSearch reports whether an entry matches a case-insensitive
// query over its title, category, text or tags.
func CorpusEntryMatchesSearch(entry CorpusEntry, query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	if strings.Contains(strings.ToLower(entry.Title), query) ||
		strings.Contains(strings.ToLower(entry.Category), query) ||
		strings.Contains(strings.ToLower(entry.Text), query) {
		return true
	}
	for _, tag := range entry.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	return false
}

// extractFirstJSONObject returns the first balanced JSON object in raw,
// ignoring braces inside strings, so prose or a fence around the reply does
// not break the scan.
func extractFirstJSONObject(raw string) (string, bool) {
	start := strings.IndexByte(raw, '{')
	if start < 0 {
		return "", false
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(raw); i++ {
		ch := raw[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return raw[start : i+1], true
			}
		}
	}
	return "", false
}
