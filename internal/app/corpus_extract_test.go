package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestParseCorpusExtractionResponse(t *testing.T) {
	library := models.CorpusLibrary{
		ID: "lib-1",
		Entries: []models.CorpusEntry{
			{ID: "e-existing", Title: "旧句", Text: "雨落在铁皮屋顶上。"},
		},
		DeletedTextKeys: []string{models.CorpusTextKey("他推开木门。")},
	}

	raw := "```json\n" + `{
		"entries": [
			{"source":"C0","title":"旧句重复","text":"雨落在铁皮屋顶上。","category":"景物","tags":["雨"]},
			{"source":"C0","title":"已删除","text":"他推开木门。","category":"动作","tags":[]},
			{"source":"C0","title":"","text":"   ","category":"空","tags":[]},
			{"source":"C0","title":"海雾","text":"海雾从防波堤后面漫过来，把路灯裹成一团浑黄的光。","category":"环境描写","tags":["海雾","夜景"]}
		]
	}` + "\n```"

	entries, err := models.ParseCorpusExtractionResponse(raw, library, "book-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 new entry, got %d (%+v)", len(entries), entries)
	}
	if entries[0].Title != "海雾" || entries[0].Category != "环境描写" || entries[0].Source != "book-1" {
		t.Fatalf("unexpected entry: %+v", entries[0])
	}
}

func TestCorpusSkipsProcessed(t *testing.T) {
	messages := []models.ChatMessage{
		{ID: "m1", Role: models.RoleUser, Variants: []string{"用户指令"}},
		{ID: "m2", Role: models.RoleAssistant, Variants: []string{"第一段已处理。"}},
		{ID: "m3", Role: models.RoleAssistant, Variants: []string{"第二段未处理。"}},
	}
	fragments, keys := models.CollectSessionCorpusFragments(messages, []string{"msg:m2"})
	if len(fragments) != 1 || fragments[0] != "第二段未处理。" {
		t.Fatalf("fragments = %+v", fragments)
	}
	if len(keys) != 1 || keys[0] != "msg:m3" {
		t.Fatalf("keys = %+v", keys)
	}
}

func TestCorpusSettingsExtractAndSearchUI(t *testing.T) {
	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID:      "lib-ui",
		Name:    "描写库",
		Enabled: true,
		Entries: []models.CorpusEntry{
			{ID: "e1", Title: "雨夜", Category: "环境", Text: "雨线把路灯拉成细碎的针。"},
			{ID: "e2", Title: "对白", Category: "口吻", Text: "“你先走，别回头。”"},
		},
	}}

	tt := ui.NewTester(a.View, 1280, 1400)
	tt.Frame()
	a.router.Push("/materials/corpus")
	settlePage(tt)

	countDeleteButtons := func() int {
		n := 0
		for _, text := range tt.Texts() {
			if text == "删除" {
				n++
			}
		}
		return n
	}

	if !tt.HasText("AI 语料提取") || !tt.HasText("AI 提取片段") {
		t.Fatalf("missing corpus extraction UI: %q", tt.Texts())
	}
	if countDeleteButtons() != 2 {
		t.Fatalf("expected 2 rendered corpus entries before filtering, got %d (%q)", countDeleteButtons(), tt.Texts())
	}

	a.corpusSearchSignal().Set("雨线")
	a.Invalidate()
	tt.Frame()
	if countDeleteButtons() != 1 || !tt.HasText("清除筛选") {
		t.Fatalf("search filter did not narrow corpus entries to 1, got %d (%q)", countDeleteButtons(), tt.Texts())
	}

	if err := tt.Click("清除筛选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if search := a.corpusSearchSignal().Peek(); search != "" || countDeleteButtons() != 2 {
		t.Fatalf("clear filter failed: search=%q count=%d", search, countDeleteButtons())
	}
}
