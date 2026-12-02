package app

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// Opening a book must leave the anchor index built. The first send otherwise
// scans the whole manuscript with the entity regexps, which measures at about
// 280 ms for a 480k-character book.
func TestOpeningABookWarmsTheAnchorIndex(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("暖索引")
	s := a.session
	body := strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低。\n", 4000)
	s.Editor.Set(body)
	s.NarrativeState.EntityPages["p1"] = narrative.EntityPage{ID: "p1", Name: "某人", Enabled: true}
	a.SaveAll()
	project := s.Project

	a.loadProject(project)
	waitFor(t, "the anchor index is warmed", func() bool {
		return a.session != nil && a.session.AnchorCacheKey != ""
	})

	full, err := a.session.FullManuscript(a)
	if err != nil {
		t.Fatalf("full manuscript: %v", err)
	}
	warmed := a.session.AnchorCache
	if want := utf16Length(full); warmed.IndexedUTF16Length != want {
		t.Fatalf("the warmed index covers %d of %d UTF-16 units", warmed.IndexedUTF16Length, want)
	}
	// The send asks for the index with the same text, so it must reuse the warm one.
	if got := a.session.anchorIndexFor(full); got.Version != warmed.Version {
		t.Fatalf("the send rebuilt the index: version %d, warmed %d", got.Version, warmed.Version)
	}
}

// A send can win the race against the warm-up. Its index is the newer one and must
// not be replaced by the index assembled from the state at open time. The session is
// built directly so no warm-up from an open is still in flight: the old version of
// this test opened a book and then raced the goroutine that open started.
func TestWarmAnchorIndexDoesNotReplaceABuiltIndex(t *testing.T) {
	a := newTestApp(t)
	project := models.Project{ID: models.NewID(), Title: "暖索引"}
	s := NewSession(project, models.NewProjectPayload(), "", nil)
	s.Editor.Set(strings.Repeat("某人推门而入。\n", 200))
	s.anchorIndexFor(s.Editor.String())
	built, key := s.AnchorCache, s.AnchorCacheKey

	s.warmAnchorIndex(a)
	if s.AnchorCacheKey != key || s.AnchorCache.Version != built.Version {
		t.Fatalf("the warm-up replaced an index a send had already built")
	}
	if s.AnchorWarmBusy {
		t.Fatalf("the warm-up started although the index was already there")
	}
}
