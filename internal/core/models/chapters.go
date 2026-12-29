package models

import (
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	chNum   = `[零〇一二三四五六七八九十百千万两0-9]+`
	chUnit  = `[章节回卷部篇]`
	chTitle = `[^，,。！？!?；;：:]{0,48}`
)

// chapterPattern matches common Chinese and English chapter headings while
// allowing optional spaces (including fullwidth spaces) between tokens.
var chapterPattern = regexp.MustCompile(
	`^(?:` +
		`第\s*` + chNum + `\s*` + chUnit + `(?:\s*[：:]?\s*` + chTitle + `)?|` +
		`[一二三四五六七八九十百]+\s*[、．.]\s*[^，,。！？!?；;：:]{1,48}|` +
		`序\s*章(?:\s*[：:]?\s*` + chTitle + `)?|` +
		`楔\s*子(?:\s*[：:]?\s*` + chTitle + `)?|` +
		`尾\s*声(?:\s*[：:]?\s*` + chTitle + `)?|` +
		`后\s*记(?:\s*[：:]?\s*` + chTitle + `)?|` +
		`番\s*外(?:\s*篇)?(?:\s*第?\s*` + chNum + `)?(?:\s*[：:]?\s*` + chTitle + `)?|` +
		`Chapter\s+\d+(?:\b.*)?` +
		`)$`,
)

// IsChapterHeading reports whether line is a chapter-title line. Both the
// scanner and the writer use the same rule, so the contents rail and the
// manuscript agree on what a heading is.
func IsChapterHeading(line string) bool {
	line = strings.TrimSpace(line)
	return line != "" && utf8.RuneCountInString(line) <= 60 && chapterPattern.MatchString(line)
}

// forEachLine visits every trimmed non-empty line in text along with the
// UTF-16 offset of the raw line start (including indentation).
func forEachLine(text string, fn func(line string, utf16Offset int)) {
	offset := 0
	for line := range strings.Lines(text) {
		content, _ := strings.CutSuffix(line, "\n")
		if trimmed := strings.TrimSpace(content); trimmed != "" {
			fn(trimmed, offset)
		}
		offset += UTF16Length(line)
	}
}

// ScanChapters returns the headings of a manuscript with UTF-16 offsets.
// The offset points at the start of the raw line, including indentation.
func ScanChapters(text string) []Chapter {
	if text == "" {
		return []Chapter{}
	}
	chapters := make([]Chapter, 0)
	forEachLine(text, func(line string, offset int) {
		if IsChapterHeading(line) {
			chapters = append(chapters, Chapter{
				ID:       NewID(),
				Title:    line,
				Location: offset,
			})
		}
	})
	return chapters
}

// Paragraph is one non-empty manuscript line and its UTF-16 offset.
type Paragraph struct {
	Text  string
	UTF16 int
}

// SplitParagraphs turns stored or legacy manuscript text into reader rows. Blank
// lines are ignored; each remaining line keeps its own row so a 500k-character
// book can be virtualized by ui.List.
func SplitParagraphs(text string) []Paragraph {
	if text == "" {
		return []Paragraph{}
	}
	paragraphs := make([]Paragraph, 0, strings.Count(text, "\n")+1)
	forEachLine(text, func(line string, offset int) {
		paragraphs = append(paragraphs, Paragraph{
			Text:  line,
			UTF16: offset,
		})
	})
	return paragraphs
}

// UTF16Length counts UTF-16 code units, matching the offsets stored by the
// Android client. It counts in place without allocating.
func UTF16Length(text string) int {
	units := 0
	for _, r := range text {
		units += utf16.RuneLen(r)
	}
	return units
}
