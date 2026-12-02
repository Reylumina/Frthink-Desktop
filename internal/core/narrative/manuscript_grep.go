package narrative

import (
	"regexp"
	"strings"
)

// GrepMatch is one line hit with its UTF-16 span and surrounding lines.
type GrepMatch struct {
	PageIndex      int    `json:"pageIndex"`
	LineNumber     int    `json:"lineNumber"`
	UTF16Start     int    `json:"utf16Start"`
	UTF16Length    int    `json:"utf16Length"`
	MatchedText    string `json:"matchedText"`
	ContextSnippet string `json:"contextSnippet"`
}

// GrepManuscript searches visible pages strictly before causalLimit. It uses
// the first match per line and returns at most maxMatches hits.
func GrepManuscript(pages []string, pattern string, contextLines int, regex bool, causalLimit *int, maxMatches, pageSize int) []GrepMatch {
	query := strings.TrimSpace(pattern)
	if query == "" || maxMatches <= 0 {
		return nil
	}
	var matcher *regexp.Regexp
	var err error
	if regex {
		matcher, err = regexp.Compile(query)
	} else {
		matcher, err = regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	}
	if err != nil {
		return nil
	}
	contextLines = max(0, contextLines)
	matches := make([]GrepMatch, 0)
	pageStartUTF16 := 0
	for pageIndex, rawPage := range pages {
		rawLength := utf16Length(rawPage)
		if causalLimit != nil && pageStartUTF16 >= *causalLimit {
			break
		}
		visiblePage := rawPage
		if causalLimit != nil && pageStartUTF16+rawLength > *causalLimit {
			visiblePage = rawPage[:byteAtUTF16(rawPage, max(0, *causalLimit-pageStartUTF16))]
		}
		if visiblePage != "" {
			lines := splitLinesWithUTF16(visiblePage)
			for lineIndex, line := range lines {
				match := matcher.FindStringIndex(line.text)
				if match == nil {
					continue
				}
				contextStart := max(0, lineIndex-contextLines)
				contextEnd := min(len(lines)-1, lineIndex+contextLines)
				contextParts := make([]string, 0, contextEnd-contextStart+1)
				for index := contextStart; index <= contextEnd; index++ {
					contextParts = append(contextParts, lines[index].text)
				}
				matches = append(matches, GrepMatch{
					PageIndex: pageIndex, LineNumber: lineIndex + 1,
					UTF16Start:     pageStartUTF16 + line.utf16Start + utf16Length(line.text[:match[0]]),
					UTF16Length:    utf16Length(line.text[match[0]:match[1]]),
					MatchedText:    line.text[match[0]:match[1]],
					ContextSnippet: strings.Join(contextParts, "\n"),
				})
				if len(matches) >= maxMatches {
					return matches
				}
			}
		}
		pageStartUTF16 += rawLength
	}
	return matches
}

type manuscriptLine struct {
	text       string
	utf16Start int
}

func splitLinesWithUTF16(text string) []manuscriptLine {
	lines := make([]manuscriptLine, 0)
	start := 0
	units := 0
	for index, r := range text {
		if r == '\n' {
			line := text[start:index]
			lines = append(lines, manuscriptLine{text: line, utf16Start: units})
			units += utf16Length(line) + 1
			start = index + 1
		}
	}
	if start < len(text) {
		lines = append(lines, manuscriptLine{text: text[start:], utf16Start: units})
	}
	return lines
}
