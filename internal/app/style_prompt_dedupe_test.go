package app

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// A distilled sample lives in two places at once: the book's corpus library and
// the preserved style the writer reads. The prompt must carry it once, inside the
// style reference block, as WriterPromptBuilder arranges on iOS; sending the same
// passage twice costs tokens and gives the model a second copy of the author's
// prose to mistake for the previous ending.
func TestADistilledSampleIsSentOnce(t *testing.T) {
	centroid := models.CorpusEntry{
		ID: "style-centroid", Source: "distill-1", Category: "仿写样本",
		Title: "[场景:对白｜节奏:中] 用停顿推进试探。",
		Text:  "雨落在铁皮屋顶上，声音一阵密一阵疏。他数着木梁上的水痕，等她开口。“你回来了。”她说。",
	}
	scene := models.CorpusEntry{
		ID: "style-scene", Source: "distill-2", Category: "仿写样本",
		Title: "[场景:描写｜节奏:慢] 用光线收束一段。",
		Text:  "炉子里的火低下去，屋子暗了一层。窗纸上的光挪过半尺，他仍没有动。",
	}
	reference := models.CorpusEntry{
		ID: "ref-1", Source: "manual", Category: "比喻",
		Title: "比喻样本", Text: "月亮像一枚旧硬币，贴在排水沟上。",
	}

	a := newTestApp(t)
	a.NewProject("样章")
	a.session.Editor.Set("雨落在铁皮屋顶上。她推门进来，抖了抖伞上的水。")
	a.SaveAll()
	projectID := a.session.Project.ID
	a.settings.CorpusEnabled = true
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID: "lib-1", Name: "本书节选 · 样章", Enabled: true, ProjectID: &projectID,
		Entries: []models.CorpusEntry{centroid, scene, reference},
	}}
	a.session.NarrativeState.PreservedStyle = narrative.PreservedStyleDistillation{
		StyleTemplate:    "节奏与对白基线：短句为主。",
		CentroidExemplar: &centroid,
		Exemplars:        []models.CorpusEntry{centroid, scene},
	}

	messages := a.session.requestMessagesFor(a, nil)
	prompt := make([]string, 0, len(messages))
	for _, message := range messages {
		prompt = append(prompt, message.Content)
	}
	joined := strings.Join(prompt, "\n")

	if got := strings.Count(joined, "他数着木梁上的水痕"); got != 1 {
		t.Fatalf("the centroid sample appears %d times in the prompt", got)
	}
	if strings.Contains(joined, "# 本书节选 · 样章 / [场景:") {
		t.Fatalf("a distilled sample still has its corpus block")
	}
	if !strings.Contains(joined, "月亮像一枚旧硬币") {
		t.Fatalf("dropping the samples also dropped a corpus entry that is not a sample")
	}
	for _, id := range a.session.lastSourceIDs {
		if strings.HasPrefix(id, "corpus:lib-1:style-") {
			t.Fatalf("a sample is still reported as a corpus source: %q", id)
		}
	}
	if !containsSourceID(a.session.lastSourceIDs, "corpus:lib-1:ref-1") {
		t.Fatalf("the reference entry is missing from the sources: %v", a.session.lastSourceIDs)
	}
}

func containsSourceID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
