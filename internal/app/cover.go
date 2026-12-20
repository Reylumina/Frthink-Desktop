package app

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

const (
	maxCoverCacheEntries = 24
	maxCoverCacheBytes   = 24 << 20
	maxCoverDisplaySide  = 512
)

type coverCacheEntry struct {
	source ui.ImageSource
	bytes  int
}

// coverImage decodes and caches a base64 PNG/JPEG payload. Covers are scaled to
// the largest shelf/dialog footprint and kept in a byte-bounded LRU instead of
// retaining full-resolution images.
func (a *App) coverImage(raw string) ui.ImageSource {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(raw))
	key := string(sum[:])
	return a.coverImageFor(key, raw)
}

// projectCoverSource returns a shelf project's decoded cover, loading the
// encrypted external cover file only when the decoded bitmap is not cached.
func (a *App) projectCoverSource(project models.Project) ui.ImageSource {
	key := "project:" + project.ID
	if project.CoverImagePayload != nil {
		return a.coverImageFor(key, *project.CoverImagePayload)
	}
	if !project.CoverImageExternal {
		return nil
	}
	if entry, ok := a.coverCache[key]; ok {
		a.touchCoverOrder(key)
		return entry.source
	}
	if a.store == nil {
		return nil
	}
	raw, err := a.store.LoadProjectCover(project.ID)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	return a.coverImageFor(key, raw)
}

// coverImageFor caches one cover under a stable UI key such as
// "project:<id>". Callers invalidate that key when the stored cover changes.
func (a *App) coverImageFor(key, raw string) ui.ImageSource {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		a.invalidateCover(key)
		return nil
	}
	if entry, ok := a.coverCache[key]; ok {
		a.touchCoverOrder(key)
		return entry.source
	}
	payload := raw
	if marker := strings.Index(payload, "base64,"); marker >= 0 {
		payload = payload[marker+len("base64,"):]
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil
	}
	source, err := ui.DecodeBitmapScaled(data, maxCoverDisplaySide)
	if err != nil || source == nil {
		return nil
	}
	width, height := ui.ImageSize(source)
	bytes := max(int(width*height)*4, 1)
	if a.coverCache == nil {
		a.coverCache = map[string]coverCacheEntry{}
	}
	for len(a.coverCache) >= maxCoverCacheEntries ||
		(a.coverBytes > 0 && a.coverBytes+bytes > maxCoverCacheBytes) {
		if len(a.coverOrder) == 0 {
			break
		}
		oldest := a.coverOrder[0]
		a.coverOrder = a.coverOrder[1:]
		if entry, ok := a.coverCache[oldest]; ok {
			a.coverBytes -= entry.bytes
			delete(a.coverCache, oldest)
		}
	}
	a.coverCache[key] = coverCacheEntry{source: source, bytes: bytes}
	a.coverOrder = append(a.coverOrder, key)
	a.coverBytes += bytes
	return source
}

func (a *App) invalidateCover(key string) {
	if key == "" {
		return
	}
	if entry, ok := a.coverCache[key]; ok {
		a.coverBytes -= entry.bytes
		delete(a.coverCache, key)
	}
	for i, existing := range a.coverOrder {
		if existing == key {
			copy(a.coverOrder[i:], a.coverOrder[i+1:])
			a.coverOrder = a.coverOrder[:len(a.coverOrder)-1]
			return
		}
	}
}

func (a *App) clearCoverCache() {
	a.coverCache = map[string]coverCacheEntry{}
	a.coverOrder = nil
	a.coverBytes = 0
}

func (a *App) touchCoverOrder(key string) {
	for i, existing := range a.coverOrder {
		if existing == key {
			copy(a.coverOrder[i:], a.coverOrder[i+1:])
			a.coverOrder[len(a.coverOrder)-1] = key
			return
		}
	}
}
