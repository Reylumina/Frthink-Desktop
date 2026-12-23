package models

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// chapterPattern is the Android chapter-title regex, kept byte-for-byte so the
// desktop and Android clients index the same headings.
var chapterPattern = regexp.MustCompile(`^(?:第[零〇一二三四五六七八九十百千万两0-9]+[章节回卷部篇](?:[：:]?[^，,。！？!?；;：:]{0,48})?|[一二三四五六七八九十百]+[、．.]\s*[^，,。！？!?；;：:]{1,48}|序章|楔子|尾声|后记|番外(?:篇)?(?:第?[零〇一二三四五六七八九十百千万两0-9]+)?|Chapter\s+\d+(?:\b.*)?)$`)

// IsChapterHeading reports whether line is a chapter-title line. Both the
// scanner and the writer use the same rule, so the contents rail and the
// manuscript agree on what a heading is.
func IsChapterHeading(line string) bool {
	line = strings.TrimSpace(line)
	return line != "" && utf8.RuneCountInString(line) <= 60 && chapterPattern.MatchString(line)
}

// ScanChapters returns the headings of a manuscript with UTF-16 offsets.
// A heading is a non-empty line of at most 60 characters that matches the
// original pattern. The offset points at the start of the line, including
// indentation, so stored chapter offsets stay compatible with Android.
func ScanChapters(text string) []Chapter {
	if text == "" {
		return []Chapter{}
	}
	chapters := make([]Chapter, 0)
	// The heading offset accumulates per line. Converting the prefix at every heading
	// made a saved book with a few hundred chapters cost tens of milliseconds.
	offset := 0
	for start := 0; start < len(text); {
		lineEnd := strings.IndexByte(text[start:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd += start
		}
		line := strings.TrimSpace(text[start:lineEnd])
		if IsChapterHeading(line) {
			chapters = append(chapters, Chapter{
				ID:       NewID(),
				Title:    line,
				Location: offset,
			})
		}
		if lineEnd >= len(text) {
			break
		}
		offset += UTF16Length(text[start : lineEnd+1])
		start = lineEnd + 1
	}
	return chapters
}

// Paragraph is one non-empty manuscript line and its UTF-16 offset.
type Paragraph struct {
	Text  string
	UTF16 int
}

// SplitParagraphs turns a manuscript into reader rows. Blank lines are
// dropped; each remaining line keeps its own row so a 500k-character book
// can be virtualized by ui.List.
func SplitParagraphs(text string) []Paragraph {
	if text == "" {
		return []Paragraph{}
	}
	paragraphs := make([]Paragraph, 0, strings.Count(text, "\n")+1)
	// The offset of a paragraph is the UTF-16 position of its raw line start, so it
	// accumulates: converting the whole prefix once per line made this quadratic, and
	// the reader rebuilds this index on every edit.
	offset := 0
	for start := 0; start < len(text); {
		lineEnd := strings.IndexByte(text[start:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd += start
		}
		line := strings.TrimSpace(text[start:lineEnd])
		if line != "" {
			paragraphs = append(paragraphs, Paragraph{
				Text:  line,
				UTF16: offset,
			})
		}
		if lineEnd >= len(text) {
			break
		}
		offset += UTF16Length(text[start : lineEnd+1])
		start = lineEnd + 1
	}
	return paragraphs
}

// UTF16Length counts UTF-16 code units, matching the offsets stored by the
// Android client. It counts in place rather than encoding: the paragraph
// index calls it per line and the writer calls it per save, so an allocation of two
// slices the size of the manuscript is not affordable.
func UTF16Length(text string) int {
	units := 0
	for _, r := range text {
		if r >= 0x10000 {
			units += 2
			continue
		}
		units++
	}
	return units
}
