package narrative

import (
	"strings"
	"testing"
)

func TestIncrementalBM25CacheAndRecall(t *testing.T) {
	text := "某人把铜钥匙藏在旧码头。三更时，潮水退到石阶下。远处有人点了灯。\n" +
		strings.Repeat("夜风穿过空街，没有人说话。屋檐滴着水。", 6) + "\n" +
		"某人走上栈桥。"
	index := &IncrementalBM25Index{}
	if !index.UpdatePage(0, text, 0) {
		t.Fatal("first update should rebuild")
	}
	if index.CachedPageCount() != 1 {
		t.Fatalf("cached pages = %d", index.CachedPageCount())
	}
	if index.UpdatePage(0, text, 0) {
		t.Fatal("unchanged page should hit the cache")
	}
	active := "某人走上栈桥。"
	excerpts := index.Recall(
		[]string{"某人"}, "铜钥匙在哪里？", nil,
		utf16Length(active), 3, 600,
	)
	if len(excerpts) == 0 || !strings.Contains(excerpts[0].Text, "铜钥匙") {
		t.Fatalf("excerpts = %+v", excerpts)
	}
	if index.UpdatePage(0, text+"\n新的一页。", 0) != true {
		t.Fatal("edited page should rebuild")
	}
	index.RemovePages(0)
	if index.CachedPageCount() != 0 {
		t.Fatalf("pages after remove = %d", index.CachedPageCount())
	}
}

func TestIncrementalBM25HonorsCausalLimit(t *testing.T) {
	early := "某人把铜钥匙藏在旧码头。三更时，潮水退到石阶下。远处有人点了灯。"
	later := "后来他去了某门。城门已经关闭。守门人摇头。"
	index := &IncrementalBM25Index{}
	index.UpdatePage(0, early+later, 0)
	limit := utf16Length(early)
	excerpts := index.Recall([]string{"某门"}, "某门", &limit, 0, 3, 600)
	for _, excerpt := range excerpts {
		if strings.Contains(excerpt.Text, "某门") {
			t.Fatalf("future text leaked: %+v", excerpts)
		}
	}
}
