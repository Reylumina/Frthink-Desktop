package app

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

const (
	maxCoverCacheEntries = 24
	maxCoverCacheBytes   = 24 << 20
	maxCoverDisplaySide  = 512
)

type coverState uint8

const (
	// coverReady is the zero value so existing tests and callers that seed a
	// decoded source directly keep working.
	coverReady coverState = iota
	coverLoading
	coverFailed
)

type coverCacheEntry struct {
	state  coverState
	source ui.ImageSource
	bytes  int
	seq    uint64
}

// localImageSource decodes and caches a local PNG/JPEG/WebP image file by path
// inside coverCache. Missing or unreadable files are cached as failures so
// subsequent frames do not re-read disk.
func (c *shelfController) localImageSource(path string, maxSide int) ui.ImageSource {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	if maxSide <= 0 {
		maxSide = maxCoverDisplaySide
	}
	key := "file:" + path
	if entry, ok := c.coverCache[key]; ok {
		if entry.state == coverReady {
			c.touchCoverOrder(key)
		}
		return entry.source
	}
	data, err := os.ReadFile(path)
	if err != nil {
		c.putCoverEntry(key, coverCacheEntry{state: coverFailed})
		return nil
	}
	source, err := ui.DecodeBitmapScaled(data, maxSide)
	if err != nil || source == nil {
		c.putCoverEntry(key, coverCacheEntry{state: coverFailed})
		return nil
	}
	width, height := ui.ImageSize(source)
	c.putCoverEntry(key, coverCacheEntry{
		state:  coverReady,
		source: source,
		bytes:  max(int(width*height)*4, 1),
	})
	return source
}

// coverImage decodes and caches a base64 PNG/JPEG payload. Covers are scaled to
// the largest shelf/dialog footprint and kept in a byte-bounded LRU instead of
// retaining full-resolution images.
func (c *shelfController) coverImage(raw string) ui.ImageSource {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(raw))
	key := string(sum[:])
	return c.coverImageFor(key, raw)
}

// projectCoverSource returns a shelf project's decoded cover, loading the
// encrypted external cover file only when the decoded bitmap is not cached.
// Headless tests decode inline; a real window loads and decodes in the
// background and caches misses so a missing cover is not re-read every frame.
func (c *shelfController) projectCoverSource(project models.Project) ui.ImageSource {
	a := c.app
	key := "project:" + project.ID
	if project.CoverImagePayload != nil {
		return c.coverImageFor(key, *project.CoverImagePayload)
	}
	if !project.CoverImageExternal {
		return nil
	}
	if entry, ok := c.coverCache[key]; ok {
		if entry.state == coverReady {
			c.touchCoverOrder(key)
		}
		return entry.source
	}
	if a.ws == nil {
		c.putCoverEntry(key, coverCacheEntry{state: coverFailed})
		return nil
	}
	if a.window == nil {
		entry := loadExternalCoverEntry(a.ws, project.ID)
		c.putCoverEntry(key, entry)
		return entry.source
	}
	seq := c.nextCoverSeq()
	c.putCoverEntry(key, coverCacheEntry{state: coverLoading, seq: seq})
	ws := a.ws
	id := project.ID
	go func() {
		entry := loadExternalCoverEntry(ws, id)
		a.runOnUI(func() {
			if a.closed.Load() {
				return
			}
			current, ok := c.coverCache[key]
			if !ok || current.state != coverLoading || current.seq != seq {
				return
			}
			c.replaceCoverEntry(key, entry)
			c.bumpCoverRev()
		})
	}()
	return nil
}

// loadExternalCoverEntry is the blocking half of an external cover load: it
// reads the encrypted file and decodes the bitmap, touching no App state.
func loadExternalCoverEntry(ws *workspace.Service, projectID string) coverCacheEntry {
	if ws == nil {
		return coverCacheEntry{state: coverFailed}
	}
	raw, err := ws.LoadCover(projectID)
	if err != nil || strings.TrimSpace(raw) == "" {
		return coverCacheEntry{state: coverFailed}
	}
	source, bytes := decodeCoverPayload(raw)
	if source == nil {
		return coverCacheEntry{state: coverFailed}
	}
	return coverCacheEntry{state: coverReady, source: source, bytes: bytes}
}

func decodeCoverPayload(raw string) (ui.ImageSource, int) {
	payload := strings.TrimSpace(raw)
	if payload == "" {
		return nil, 0
	}
	if marker := strings.Index(payload, "base64,"); marker >= 0 {
		payload = payload[marker+len("base64,"):]
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, 0
	}
	source, err := ui.DecodeBitmapScaled(data, maxCoverDisplaySide)
	if err != nil || source == nil {
		return nil, 0
	}
	width, height := ui.ImageSize(source)
	return source, max(int(width*height)*4, 1)
}

// coverImageFor caches one cover under a stable UI key such as
// "project:<id>". Callers invalidate that key when the stored cover changes.
func (c *shelfController) coverImageFor(key, raw string) ui.ImageSource {
	a := c.app
	raw = strings.TrimSpace(raw)
	if raw == "" {
		c.invalidateCover(key)
		return nil
	}
	if entry, ok := c.coverCache[key]; ok {
		if entry.state == coverReady {
			c.touchCoverOrder(key)
		}
		return entry.source
	}
	if a.window == nil {
		source, bytes := decodeCoverPayload(raw)
		if source == nil {
			c.putCoverEntry(key, coverCacheEntry{state: coverFailed})
			return nil
		}
		c.putCoverEntry(key, coverCacheEntry{state: coverReady, source: source, bytes: bytes})
		return source
	}
	seq := c.nextCoverSeq()
	c.putCoverEntry(key, coverCacheEntry{state: coverLoading, seq: seq})
	go func() {
		source, bytes := decodeCoverPayload(raw)
		entry := coverCacheEntry{state: coverFailed}
		if source != nil {
			entry = coverCacheEntry{state: coverReady, source: source, bytes: bytes}
		}
		a.runOnUI(func() {
			if a.closed.Load() {
				return
			}
			current, ok := c.coverCache[key]
			if !ok || current.state != coverLoading || current.seq != seq {
				return
			}
			c.replaceCoverEntry(key, entry)
			c.bumpCoverRev()
		})
	}()
	return nil
}

func (c *shelfController) nextCoverSeq() uint64 {
	c.coverSeq++
	return c.coverSeq
}

func (c *shelfController) putCoverEntry(key string, entry coverCacheEntry) {
	if c.coverCache == nil {
		c.coverCache = map[string]coverCacheEntry{}
	}
	if old, ok := c.coverCache[key]; ok {
		c.coverBytes -= old.bytes
		delete(c.coverCache, key)
		c.removeCoverOrder(key)
	}
	for len(c.coverCache) >= maxCoverCacheEntries ||
		(c.coverBytes > 0 && c.coverBytes+entry.bytes > maxCoverCacheBytes) {
		if len(c.coverOrder) == 0 {
			break
		}
		oldest := c.coverOrder[0]
		c.coverOrder = c.coverOrder[1:]
		if old, ok := c.coverCache[oldest]; ok {
			c.coverBytes -= old.bytes
			delete(c.coverCache, oldest)
		}
	}
	c.coverCache[key] = entry
	c.coverOrder = append(c.coverOrder, key)
	c.coverBytes += entry.bytes
}

func (c *shelfController) replaceCoverEntry(key string, entry coverCacheEntry) {
	c.putCoverEntry(key, entry)
}

func (c *shelfController) removeCoverOrder(key string) {
	for i, existing := range c.coverOrder {
		if existing == key {
			copy(c.coverOrder[i:], c.coverOrder[i+1:])
			c.coverOrder = c.coverOrder[:len(c.coverOrder)-1]
			return
		}
	}
}

func (c *shelfController) invalidateCover(key string) {
	if key == "" {
		return
	}
	if entry, ok := c.coverCache[key]; ok {
		c.coverBytes -= entry.bytes
		delete(c.coverCache, key)
	}
	c.removeCoverOrder(key)
}

func (c *shelfController) touchCoverOrder(key string) {
	for i, existing := range c.coverOrder {
		if existing == key {
			copy(c.coverOrder[i:], c.coverOrder[i+1:])
			c.coverOrder[len(c.coverOrder)-1] = key
			return
		}
	}
}

// pruneCoverCache drops cached covers for books removed from the shelf or
// whose cover identity changed, keeping every unchanged bitmap warm.
func (c *shelfController) pruneCoverCache(oldProjects, newProjects []models.Project) {
	oldByID := make(map[string]models.Project, len(oldProjects))
	for _, project := range oldProjects {
		oldByID[project.ID] = project
	}
	newByID := make(map[string]models.Project, len(newProjects))
	for _, project := range newProjects {
		newByID[project.ID] = project
	}
	for key := range c.coverCache {
		id := ""
		if rest, ok := strings.CutPrefix(key, "project:"); ok {
			id = rest
		} else if rest, ok := strings.CutPrefix(key, "bookinfo:"); ok {
			id = rest
		} else {
			continue
		}
		old, hadOld := oldByID[id]
		next, ok := newByID[id]
		if !ok || (hadOld && coverProjectChanged(old, next)) {
			c.invalidateCover(key)
		}
	}
}

func coverProjectChanged(old, next models.Project) bool {
	if old.CoverImageExternal != next.CoverImageExternal {
		return true
	}
	if (old.CoverImagePayload == nil) != (next.CoverImagePayload == nil) {
		return true
	}
	return old.CoverImagePayload != nil && *old.CoverImagePayload != *next.CoverImagePayload
}
