package narrative

import (
	"testing"
)

func TestMechanicalAnchors(t *testing.T) {
	page := NewEntityPage("c1", EntityCharacter, "某人")
	page.Aliases = []string{"小昭"}
	artifact := NewEntityPage("a1", EntityArtifact, "锈锚")
	text := "😀次日，某人把三枚铜钱放在某门，锈锚仍在。"
	anchors := ExtractMechanicalAnchors(text, []EntityPage{page, artifact}, 0, 0)
	kinds := map[AnchorKind]int{}
	for _, anchor := range anchors {
		kinds[anchor.Kind]++
		if anchor.SurfaceText == "某人" && anchor.Span.UTF16Start != 5 {
			t.Fatalf("entity offset = %+v", anchor)
		}
	}
	if kinds[AnchorEntityMention] == 0 || kinds[AnchorTimeMarker] == 0 || kinds[AnchorArtifactOrCount] < 2 {
		t.Fatalf("kinds = %+v anchors=%+v", kinds, anchors)
	}
}

func TestAnchorIndexCausalLimitAndPageAppend(t *testing.T) {
	page := NewEntityPage("c1", EntityCharacter, "某人")
	page.Aliases = []string{"小昭"}
	index := RebuildAnchorIndex([]string{"某人来了。", "某人离开。"}, []EntityPage{page}, 0)
	if index.Version != 1 || len(index.Anchors) != 2 || index.IndexedUTF16Length != 10 {
		t.Fatalf("index = %+v", index)
	}
	limit := 5
	before := index.AnchorsBefore(&limit)
	if len(before) != 1 || before[0].Span.PageIndex != 0 {
		t.Fatalf("before = %+v", before)
	}
	matching := index.MatchingAnchors("某人", &limit)
	if len(matching) != 1 {
		t.Fatalf("matching = %+v", matching)
	}
	AppendAnchorPage("小昭回来。", 1, 5, []EntityPage{page}, &index)
	if index.Version != 2 || index.IndexedUTF16Length != 10 {
		t.Fatalf("appended index = %+v", index)
	}
	found := false
	for _, anchor := range index.Anchors {
		if anchor.Span.PageIndex == 1 && anchor.Span.UTF16Start == 5 {
			found = true
		}
	}
	if !found {
		t.Fatalf("page anchor missing: %+v", index.Anchors)
	}
}
