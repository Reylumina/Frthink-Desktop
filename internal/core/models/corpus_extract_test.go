package models

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestCorpusLibraryCategories(t *testing.T) {
	library := CorpusLibrary{Entries: []CorpusEntry{
		{Category: " 景物 "},
		{Category: "景物"},
		{Category: ""},
		{Category: "   "},
		{Category: "动作"},
		{Category: "对白"},
	}}
	got := CorpusLibraryCategories(library)
	if want := []string{"景物", "动作", "对白"}; !slices.Equal(got, want) {
		t.Fatalf("categories = %q, want %q", got, want)
	}

	many := CorpusLibrary{Entries: make([]CorpusEntry, 0, CorpusMaxCategories+12)}
	for i := range CorpusMaxCategories + 12 {
		many.Entries = append(many.Entries, CorpusEntry{Category: "分类" + strconv.Itoa(i)})
	}
	if got := len(CorpusLibraryCategories(many)); got != CorpusMaxCategories {
		t.Fatalf("categories cap = %d, want %d", got, CorpusMaxCategories)
	}
}

func TestSplitCorpusFragments(t *testing.T) {
	if got := SplitCorpusFragments("  \n\n  ", 100); got != nil {
		t.Fatalf("empty text fragments = %q", got)
	}

	got := SplitCorpusFragments("第一段。\r\n\r\n第二段。\n\n \n\n第三段。", 100)
	want := []string{"第一段。\n\n第二段。\n\n第三段。"}
	if !slices.Equal(got, want) {
		t.Fatalf("grouped fragments = %q, want %q", got, want)
	}

	got = SplitCorpusFragments("一二三四五\n\n六七八", 6)
	if want := []string{"一二三四五", "六七八"}; !slices.Equal(got, want) {
		t.Fatalf("split fragments = %q, want %q", got, want)
	}

	got = SplitCorpusFragments(strings.Repeat("雨", 7), 3)
	if want := []string{"雨雨雨", "雨雨雨", "雨"}; !slices.Equal(got, want) {
		t.Fatalf("long paragraph fragments = %q, want %q", got, want)
	}

	got = SplitCorpusFragments(strings.Repeat("雨", CorpusFragmentMaxRunes+1), 0)
	if len(got) != 2 || len([]rune(got[0])) != CorpusFragmentMaxRunes || len([]rune(got[1])) != 1 {
		t.Fatalf("default fragment budget = %d pieces, want 2", len(got))
	}
}

func TestCollectSessionCorpusFragments(t *testing.T) {
	messages := []ChatMessage{
		{ID: "m1", Role: RoleUser, Variants: []string{"用户指令"}},
		{ID: "m2", Role: RoleAssistant, Variants: []string{"已处理。"}},
		{ID: "m3", Role: RoleAssistant, Variants: []string{"  "}},
		{ID: "m4", Role: RoleAssistant, Variants: []string{"第一段。\n\n第二段。"}},
		{ID: "m5", Role: RoleAssistant, Variants: []string{""}, SelectedVariant: 0},
	}
	fragments, keys := CollectSessionCorpusFragments(messages, []string{"msg:m2"})
	if want := []string{"第一段。\n\n第二段。"}; !slices.Equal(fragments, want) {
		t.Fatalf("fragments = %q, want %q", fragments, want)
	}
	if want := []string{"msg:m4"}; !slices.Equal(keys, want) {
		t.Fatalf("keys = %q, want %q", keys, want)
	}
}

func TestParseCorpusExtractionResponse(t *testing.T) {
	library := CorpusLibrary{
		ID: "lib-1",
		Entries: []CorpusEntry{
			{ID: "e-existing", Title: "旧句", Text: "雨落在铁皮屋顶上。"},
		},
		DeletedTextKeys: []string{CorpusTextKey("他推开木门。")},
	}
	raw := "好的，下面是结果：\n```json\n" + `{
		"entries": [
			{"source":"C0","title":"旧句重复","text":" 雨落在铁皮屋顶上。 ","category":"景物","tags":["雨"]},
			{"source":"C0","title":"已删除","text":"他推开木门。","category":"动作","tags":[]},
			{"source":"C0","title":"","text":"   ","category":"空","tags":[]},
			{"source":"C0","title":"海雾","text":"海雾从防波堤后面漫过来。","category":"环境描写","tags":["海雾","夜景"]},
			{"source":"C0","title":"海雾重复","text":"海雾从防波堤后面漫过来。","category":"环境描写","tags":[]},
			{"source":"C1","title":"引号从句","text":"他写 \"}\" 就停笔了。","category":"","tags":null}
		]
	}` + "\n```"

	entries, err := ParseCorpusExtractionResponse(raw, library, "book-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 new entries, got %d (%+v)", len(entries), entries)
	}
	first := entries[0]
	if first.Title != "海雾" || first.Category != "环境描写" || first.Source != "book-1" ||
		!slices.Equal(first.Tags, []string{"海雾", "夜景"}) || first.ID == "" || first.CreatedAt.IsZero() {
		t.Fatalf("unexpected first entry: %+v", first)
	}
	second := entries[1]
	if second.Title != "引号从句" || second.Category != "未分类" || second.Source != "book-1" ||
		second.Tags == nil || len(second.Tags) != 0 || second.Text != `他写 "}" 就停笔了。` {
		t.Fatalf("unexpected second entry: %+v", second)
	}

	entries, err = ParseCorpusExtractionResponse(
		`{"entries":[{"source":"C2","title":"","text":"另一句。","category":"","tags":null}]}`,
		CorpusLibrary{},
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Title != "摘录语料" || entries[0].Category != "未分类" ||
		entries[0].Source != "C2" || entries[0].Tags == nil {
		t.Fatalf("unexpected defaulted entry: %+v", entries)
	}
}

func TestParseCorpusExtractionResponseErrors(t *testing.T) {
	if _, err := ParseCorpusExtractionResponse("没有结构", CorpusLibrary{}, "book-1"); err == nil {
		t.Fatal("expected an error for a reply without a JSON object")
	}
	if _, err := ParseCorpusExtractionResponse(`{"entries":[}`, CorpusLibrary{}, "book-1"); err == nil {
		t.Fatal("expected an error for malformed JSON")
	}
}

func TestCorpusTextKey(t *testing.T) {
	cases := map[string]string{
		"":               "",
		"  ":             "",
		"  第一句\n\t第二句  ": "第一句 第二句",
		"雨落在  铁皮屋顶上。":    "雨落在 铁皮屋顶上。",
	}
	for input, want := range cases {
		if got := CorpusTextKey(input); got != want {
			t.Errorf("CorpusTextKey(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCorpusEntryMatchesSearch(t *testing.T) {
	entry := CorpusEntry{
		Title:    "Rain Night",
		Category: "环境描写",
		Text:     "雨落在铁皮屋顶上。",
		Tags:     []string{"夜景", "Mist"},
	}
	for _, query := range []string{"", "  ", "rain", "环境", "铁皮", "夜景", "mist"} {
		if !CorpusEntryMatchesSearch(entry, query) {
			t.Errorf("query %q did not match", query)
		}
	}
	for _, query := range []string{"动作", "sea", "对白"} {
		if CorpusEntryMatchesSearch(entry, query) {
			t.Errorf("query %q matched unexpectedly", query)
		}
	}
}
