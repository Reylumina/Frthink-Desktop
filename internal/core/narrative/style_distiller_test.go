package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestAnalyzeStyleFingerprint(t *testing.T) {
	text := "夜风很冷。他停了一下。\n“走吧。”她说。\n雨落在铁皮上，声音很轻。"
	fingerprint := AnalyzeStyleFingerprint(text)
	if fingerprint.AverageSentenceLength <= 0 || fingerprint.AverageParagraphLength <= 0 {
		t.Fatalf("fingerprint = %+v", fingerprint)
	}
	if fingerprint.ShortSentenceRatio <= 0 {
		t.Fatalf("short ratio = %+v", fingerprint)
	}
	if fingerprint.DialogueRatio <= 0 {
		t.Fatalf("dialog ratio = %+v", fingerprint)
	}
	if !strings.Contains(fingerprint.SummaryLine(), "句均") || !strings.Contains(fingerprint.SummaryLine(), "对白占比") {
		t.Fatalf("summary = %q", fingerprint.SummaryLine())
	}
}

func TestSelectStyleExemplarsPicksDiverseWindows(t *testing.T) {
	paragraph := strings.Repeat("雨落在某城的铁皮屋顶上，声音短促。他握紧刀柄，没有回头。门后有人轻轻呼吸。", 3)
	text := strings.Join([]string{paragraph, paragraph, paragraph, paragraph, paragraph}, "\n")
	exemplars := SelectStyleExemplars(text, 2)
	if len(exemplars) != 2 {
		t.Fatalf("exemplars = %d", len(exemplars))
	}
	for _, exemplar := range exemplars {
		if len([]rune(exemplar)) < 180 {
			t.Fatalf("short exemplar = %q", exemplar)
		}
	}
}

func TestStyleReferenceSelectionAndWrapper(t *testing.T) {
	centroid := models.CorpusEntry{
		ID: "centroid", Title: "质心段·动作短句", Category: "仿写样本",
		Text: "雨声压在屋檐下。她没有回头。刀锋擦过石阶，发出短促的响声。",
	}
	scene := models.CorpusEntry{
		ID: "scene", Title: "对白样本", Category: "仿写样本",
		Text: "“你迟到了。”他把伞收起来。雨水顺着伞骨滴在门槛上。",
	}
	references := SelectStyleReferences([]models.CorpusEntry{centroid, scene}, 2, 0, "短句动作", "短句动作", true)
	if len(references) != 2 {
		t.Fatalf("references = %+v", references)
	}
	if references[0].Entry.ID != "centroid" || references[0].Technique != "质心段·动作短句" {
		t.Fatalf("centroid anchor = %+v", references)
	}
	block := BuildStyleReferenceBlock(references)
	if !strings.Contains(block, `do_not_continue="true"`) || !strings.Contains(block, "严禁续写") {
		t.Fatalf("block = %q", block)
	}
	if !strings.Contains(block, `index="2"`) {
		t.Fatalf("block index = %q", block)
	}
}

func TestBuildPreservedStyleExemplarBlock(t *testing.T) {
	style := PreservedStyleDistillation{
		CentroidExemplar: &models.CorpusEntry{
			ID: "centroid", Title: "质心段·动作短句",
			Text: "雨声压在屋檐下。她没有回头。刀锋擦过石阶，发出短促的响声。",
		},
		Exemplars: []models.CorpusEntry{
			{ID: "centroid", Title: "质心段·动作短句", Text: "雨声压在屋檐下。"},
			{ID: "scene", Title: "原著节选 1", Category: "仿写样本", Text: "“你迟到了。”他把伞收起来。雨水顺着伞骨滴在门槛上。"},
		},
	}
	block := BuildPreservedStyleExemplarBlock(style, "短句", "短句", 4_096)
	if !strings.Contains(block, `index="centroid"`) || !strings.Contains(block, "质心段·动作短句") {
		t.Fatalf("centroid block = %q", block)
	}
	if !strings.Contains(block, "保持本书的句式节奏") {
		t.Fatalf("scene technique missing: %q", block)
	}
}
