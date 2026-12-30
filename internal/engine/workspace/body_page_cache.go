package workspace

import (
	"cmp"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

const (
	// PageCacheEntries is the default LRU capacity for interactive reader pages.
	PageCacheEntries = 6
	// SearchPageCacheEntries is the LRU capacity used by background reader search.
	SearchPageCacheEntries = 4
)

// ReaderParagraphRef identifies a paragraph stored in prefix pages before the
// editor window.
type ReaderParagraphRef struct {
	UTF16     int
	StartPage int
	EndPage   int
}

// ReaderPageEntry holds a decoded body page and its pre-split paragraphs.
type ReaderPageEntry struct {
	Text       string
	Paragraphs []models.Paragraph
}

// BodyPageCache is the bounded LRU of loaded body pages shared by the open
// session and the reader's background search. It owns both page decoding and
// paragraph resolution across page boundaries so callers only ask for text.
type BodyPageCache struct {
	ws        *Service
	projectID string
	limit     int
	entries   map[int]ReaderPageEntry
	order     []int
}

// Configure binds the cache to ws, projectID, and limit, clearing cached pages
// whenever any of those change.
func (c *BodyPageCache) Configure(ws *Service, projectID string, limit int) *BodyPageCache {
	if c.ws != ws || c.projectID != projectID || c.limit != limit {
		c.ws = ws
		c.projectID = projectID
		c.limit = limit
		c.entries = nil
		c.order = nil
	}
	return c
}

// Reset drops all cached pages.
func (c *BodyPageCache) Reset() {
	c.entries = nil
	c.order = nil
}

// Len reports how many pages are currently cached.
func (c *BodyPageCache) Len() int {
	return len(c.entries)
}

func (c *BodyPageCache) touch(page int) {
	for i, existing := range c.order {
		if existing == page {
			copy(c.order[i:], c.order[i+1:])
			c.order[len(c.order)-1] = page
			return
		}
	}
	c.order = append(c.order, page)
}

// Load returns the cached page entry for page or reads and decodes it from ws.
func (c *BodyPageCache) Load(page int) (ReaderPageEntry, bool) {
	if c == nil || c.ws == nil || page < 0 {
		return ReaderPageEntry{}, false
	}
	if entry, ok := c.entries[page]; ok {
		c.touch(page)
		return entry, true
	}
	text, exists, err := c.ws.LoadBodyPage(c.projectID, page)
	if err != nil || !exists {
		return ReaderPageEntry{}, false
	}
	entry := ReaderPageEntry{Text: text, Paragraphs: models.SplitParagraphs(text)}
	if c.entries == nil {
		c.entries = map[int]ReaderPageEntry{}
	}
	limit := max(c.limit, 1)
	for len(c.order) >= limit {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.entries, oldest)
	}
	c.entries[page] = entry
	c.order = append(c.order, page)
	return entry, true
}

// RefText resolves a paragraph reference across one or more prefix pages.
func (c *BodyPageCache) RefText(ref ReaderParagraphRef, prefixPages []int) (string, bool) {
	if ref.StartPage < 0 || ref.EndPage < ref.StartPage || ref.EndPage >= len(prefixPages) {
		return "", false
	}
	if ref.StartPage == ref.EndPage {
		entry, ok := c.Load(ref.StartPage)
		if !ok {
			return "", false
		}
		local := ref.UTF16 - prefixPages[ref.StartPage]
		return paragraphTextAt(entry.Paragraphs, local)
	}
	var builder strings.Builder
	for page := ref.StartPage; page <= ref.EndPage; page++ {
		entry, ok := c.Load(page)
		if !ok {
			return "", false
		}
		builder.WriteString(entry.Text)
	}
	local := ref.UTF16 - prefixPages[ref.StartPage]
	return paragraphTextAt(models.SplitParagraphs(builder.String()), local)
}

func paragraphTextAt(paragraphs []models.Paragraph, utf16 int) (string, bool) {
	index, found := slices.BinarySearchFunc(paragraphs, utf16, func(p models.Paragraph, target int) int {
		return cmp.Compare(p.UTF16, target)
	})
	if found {
		return paragraphs[index].Text, true
	}
	return "", false
}
