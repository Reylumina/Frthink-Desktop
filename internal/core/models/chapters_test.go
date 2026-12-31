package models

import (
	"strings"
	"testing"
)

func TestScanChapters(t *testing.T) {
	text := "序章\n正文。\n第一章 开始\n第2章　夜航船\n第三回：风起\n第二段。\n番外1 旧梦\nChapter 12 The End\nprologue: dawn\n## 卷二\n普通句子。\n"
	chapters := ScanChapters(text)
	titles := make([]string, 0, len(chapters))
	for _, chapter := range chapters {
		titles = append(titles, chapter.Title)
	}
	want := []string{
		"序章",
		"第一章 开始",
		"第2章　夜航船",
		"第三回：风起",
		"番外1 旧梦",
		"Chapter 12 The End",
		"prologue: dawn",
		"## 卷二",
	}
	if strings.Join(titles, "|") != strings.Join(want, "|") {
		t.Fatalf("titles = %v, want %v", titles, want)
	}
	for _, chapter := range chapters {
		index := strings.Index(text, chapter.Title)
		if index < 0 {
			t.Fatalf("title %q not in text", chapter.Title)
		}
		if got := UTF16Length(text[:index]); chapter.Location != got {
			t.Fatalf("%q location = %d, want %d", chapter.Title, chapter.Location, got)
		}
	}
}

func TestScanChaptersSkipsLongLines(t *testing.T) {
	long := "第一章 " + strings.Repeat("很长的标题", 20)
	chapters := ScanChapters(long + "\n第一章 正常\n")
	if len(chapters) != 1 || chapters[0].Title != "第一章 正常" {
		t.Fatalf("chapters = %+v", chapters)
	}
}

func TestScanChaptersCRLF(t *testing.T) {
	chapters := ScanChapters("序章\r\n正文\r\n尾声\r\n")
	if len(chapters) != 2 || chapters[0].Title != "序章" || chapters[1].Title != "尾声" {
		t.Fatalf("chapters = %+v", chapters)
	}
	if chapters[1].Location != UTF16Length("序章\r\n正文\r\n") {
		t.Fatalf("location = %d", chapters[1].Location)
	}
}

func TestSplitParagraphs(t *testing.T) {
	text := "第一段\n\n第二段\n  第三段  \n"
	paragraphs := SplitParagraphs(text)
	if len(paragraphs) != 3 {
		t.Fatalf("paragraphs = %+v", paragraphs)
	}
	if paragraphs[0].Text != "第一段" || paragraphs[1].Text != "第二段" || paragraphs[2].Text != "第三段" {
		t.Fatalf("paragraphs = %+v", paragraphs)
	}
	if paragraphs[1].UTF16 != UTF16Length("第一段\n\n") {
		t.Fatalf("offset = %d", paragraphs[1].UTF16)
	}
}
