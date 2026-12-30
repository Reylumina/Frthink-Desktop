package app

import (
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

const (
	pageCacheEntries       = 6
	searchPageCacheEntries = 4
)

type readerParagraphRef struct {
	utf16     int
	startPage int
	endPage   int
}

type readerPageEntry struct {
	text       string
	paragraphs []models.Paragraph
}

// bodyPageCache is the bounded LRU of loaded body pages shared by the open
// session and the reader's background search. It owns both page decoding and
// paragraph resolution across page boundaries so callers only ask for text.
type bodyPageCache struct {
	ws        *workspace.Service
	projectID string
	limit     int
	entries   map[int]readerPageEntry
	order     []int
}

func (c *bodyPageCache) configure(ws *workspace.Service, projectID string, limit int) *bodyPageCache {
	if c.ws != ws || c.projectID != projectID || c.limit != limit {
		c.ws = ws
		c.projectID = projectID
		c.limit = limit
		c.entries = nil
		c.order = nil
	}
	return c
}

func (c *bodyPageCache) reset() {
	c.entries = nil
	c.order = nil
}

func (c *bodyPageCache) touch(page int) {
	for i, existing := range c.order {
		if existing == page {
			copy(c.order[i:], c.order[i+1:])
			c.order[len(c.order)-1] = page
			return
		}
	}
	c.order = append(c.order, page)
}

func (c *bodyPageCache) load(page int) (readerPageEntry, bool) {
	if c == nil || c.ws == nil || page < 0 {
		return readerPageEntry{}, false
	}
	if entry, ok := c.entries[page]; ok {
		c.touch(page)
		return entry, true
	}
	text, exists, err := c.ws.LoadBodyPage(c.projectID, page)
	if err != nil || !exists {
		return readerPageEntry{}, false
	}
	entry := readerPageEntry{text: text, paragraphs: models.SplitParagraphs(text)}
	if c.entries == nil {
		c.entries = map[int]readerPageEntry{}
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

func (c *bodyPageCache) refText(ref readerParagraphRef, prefixPages []int) (string, bool) {
	if ref.startPage < 0 || ref.endPage < ref.startPage || ref.endPage >= len(prefixPages) {
		return "", false
	}
	if ref.startPage == ref.endPage {
		entry, ok := c.load(ref.startPage)
		if !ok {
			return "", false
		}
		local := ref.utf16 - prefixPages[ref.startPage]
		return readerParagraphTextAt(entry.paragraphs, local)
	}
	var builder strings.Builder
	for page := ref.startPage; page <= ref.endPage; page++ {
		entry, ok := c.load(page)
		if !ok {
			return "", false
		}
		builder.WriteString(entry.text)
	}
	local := ref.utf16 - prefixPages[ref.startPage]
	return readerParagraphTextAt(models.SplitParagraphs(builder.String()), local)
}
