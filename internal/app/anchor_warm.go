package app

import (
	"sort"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// anchorKey identifies the inputs of the anchor index: the text that gets scanned
// and the entity names and aliases it looks for. A build is reused only when this
// key matches, so a warmed index and an index built during a send agree whenever
// they describe the same book.
func anchorKey(text string, pages []narrative.EntityPage) string {
	var key strings.Builder
	key.WriteString(models.ContentHash(text))
	for _, page := range pages {
		key.WriteString("\x1f")
		key.WriteString(page.ID)
		key.WriteString("\x1f")
		key.WriteString(page.Name)
		key.WriteString("\x1f")
		key.WriteString(strings.Join(page.Aliases, "\x1e"))
	}
	return key.String()
}

// enabledEntityPages returns the enabled entity pages in id order, the order the
// anchor index records them in.
func enabledEntityPages(all map[string]narrative.EntityPage) []narrative.EntityPage {
	pages := make([]narrative.EntityPage, 0, len(all))
	for _, page := range all {
		if page.Enabled {
			pages = append(pages, page)
		}
	}
	sort.SliceStable(pages, func(i, j int) bool { return pages[i].ID < pages[j].ID })
	return pages
}

// warmAnchorIndex builds the anchor index in the background so that the first send
// after opening a book does not pay the scan. Measure with BenchmarkRequestMessages:
// the first send costs about 280 ms for a 480k-character book and 36 ms after that,
// and a CPU profile puts the difference in RebuildAnchorIndex scanning the whole
// manuscript with the entity regexps. iOS runs prompt preparation in a separate
// phase with its own cancel button for the same reason; here only the index is
// warmed, because it is the only part of the assembly that scales with book size.
func (s *Session) warmAnchorIndex(a *App) {
	if s == nil || a == nil || s.AnchorWarmBusy || s.AnchorCacheKey != "" {
		return
	}
	s.AnchorWarmBusy = true
	editor := s.Editor.String()
	startPage := 0
	if s.BodyWindow != nil {
		startPage = s.BodyWindow.StartPage
	}
	base := 0
	if s.Payload.SceneBoundaryOffset != nil && *s.Payload.SceneBoundaryOffset > 0 {
		base = *s.Payload.SceneBoundaryOffset
	}
	pages := enabledEntityPages(s.NarrativeState.EntityPages)
	version := s.AnchorCache.Version
	projectID := s.Project.ID
	store := a.store
	go func() {
		text := editor
		if startPage > 0 {
			prefix, err := store.LoadBodyRange(projectID, 0, startPage)
			if err != nil {
				a.runOnUI(func() { s.AnchorWarmBusy = false })
				return
			}
			text = prefix + editor
		}
		if base > 0 {
			text = utf16Suffix(text, base)
		}
		key := anchorKey(text, pages)
		index := narrative.RebuildAnchorIndex([]string{text}, pages, version)
		a.runOnUI(func() {
			s.AnchorWarmBusy = false
			// Drop the result when the writer moved to another book, and keep whatever
			// a send has already built: this index was assembled from the state at
			// open time and must not replace a newer one.
			if a.session != s || s.AnchorCacheKey != "" {
				return
			}
			s.AnchorCache, s.AnchorCacheKey = index, key
		})
	}()
}
