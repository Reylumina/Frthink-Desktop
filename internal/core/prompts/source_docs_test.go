package prompts

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestLocalSourceDocumentsEnterPromptPrefix(t *testing.T) {
	docs := []models.LocalSourceDocument{
		{
			ID:                   "doc-1",
			Name:                 "港城年表.md",
			Content:              "零一二三四五六七八九",
			EnabledForPrompt:     true,
			SendWholeSource:      false,
			PromptStartCodePoint: 2,
			PromptEndCodePoint:   6,
		},
		{
			ID:               "doc-off",
			Name:             "未启用.txt",
			Content:          "不应该出现",
			EnabledForPrompt: false,
			SendWholeSource:  true,
		},
	}

	assembly := FromSimple(models.NewWorldBook(), "正文").WithSourceDocuments(docs)
	ids := assembly.SourceIDs()
	if len(ids) != 3 || ids[0] != "task:writing-pov" || ids[1] != "body:authoritative" || ids[2] != "sourceDoc:doc-1" {
		t.Fatalf("SourceIDs = %+v", ids)
	}

	blocks := WritingBlocks(assembly)
	joined := ""
	for _, b := range blocks {
		joined += b.Body + "\n"
	}
	if !strings.Contains(joined, "二三四五") || strings.Contains(joined, "不应该出现") {
		t.Fatalf("blocks = %q", joined)
	}
}
