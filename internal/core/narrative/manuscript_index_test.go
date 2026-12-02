package narrative

import (
	"strings"
	"testing"
)

func TestTokenizeManuscriptCJKBigrams(t *testing.T) {
	got := tokenizeManuscript("某人走上栈桥 old-town 7")
	want := []string{"某人", "人走", "走上", "上栈", "栈桥", "old", "town"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("tokens = %v, want %v", got, want)
	}
}

func TestRecallHistoricalExcerptsExcludesActiveTail(t *testing.T) {
	full := "某人把铜钥匙藏在旧码头。\n" + strings.Repeat("无关的天气描写。\n", 8) + "某人走上栈桥。"
	excerpts := RecallHistoricalExcerpts(full, "某人走上栈桥。", []string{"某人"}, "铜钥匙在哪里？", nil, 3, 600)
	if len(excerpts) == 0 {
		t.Fatal("no historical excerpt")
	}
	joined := ""
	for _, excerpt := range excerpts {
		joined += excerpt.Text
	}
	if !strings.Contains(joined, "铜钥匙") {
		t.Fatalf("excerpts = %+v", excerpts)
	}
	if strings.Contains(joined, "栈桥") {
		t.Fatalf("active tail leaked: %+v", excerpts)
	}
}

func TestBuildLexicalPrefetchWithAnchors(t *testing.T) {
	manuscript := "三更时，某人把铜钥匙藏在旧码头。\n" + strings.Repeat("夜里没有风。\n", 12) + "某人走上栈桥。"
	page := NewEntityPage("c1", EntityCharacter, "某人")
	state := MaterializedNarrativeState{EntityPages: map[string]EntityPage{"c1": page}}
	index := RebuildAnchorIndex([]string{manuscript}, []EntityPage{page}, 0)
	section := BuildLexicalPrefetchSection(
		state, map[string]bool{"c1": true}, manuscript, "某人走上栈桥。",
		"铜钥匙还在吗？三更", "铜钥匙还在吗？三更", nil, index, false, 4_000,
	)
	if !strings.Contains(section, "【自动预检早期正文片段】") {
		t.Fatalf("section = %q", section)
	}
	if !strings.Contains(section, "铜钥匙") {
		t.Fatalf("section missing recalled detail: %q", section)
	}
	if !strings.Contains(section, "【关联细节锚点】") || !strings.Contains(section, "[timeMarker] 三更") {
		t.Fatalf("section missing anchors: %q", section)
	}
	if strings.Contains(section, "栈桥") {
		t.Fatalf("active tail leaked into prefetch: %q", section)
	}
}

func TestLexicalPrefetchHonorsCausalLimit(t *testing.T) {
	early := "某人把铜钥匙藏在旧码头。"
	later := "后来他去了某门。"
	manuscript := early + later
	limit := utf16Length(early)
	excerpts := RecallHistoricalExcerpts(manuscript, "", []string{"某门"}, "某门", &limit, 3, 600)
	for _, excerpt := range excerpts {
		if strings.Contains(excerpt.Text, "某门") {
			t.Fatalf("future text leaked: %+v", excerpts)
		}
	}
}
