package app

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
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
// Headless tests decode inline; a real window loads and decodes in the
// background and caches misses so a missing cover is not re-read every frame.
func (a *App) projectCoverSource(project models.Project) ui.ImageSource {
	key := "project:" + project.ID
	if project.CoverImagePayload != nil {
		return a.coverImageFor(key, *project.CoverImagePayload)
	}
	if !project.CoverImageExternal {
		return nil
	}
	if entry, ok := a.coverCache[key]; ok {
		if entry.state == coverReady {
			a.touchCoverOrder(key)
		}
		return entry.source
	}
	if a.store == nil {
		a.putCoverEntry(key, coverCacheEntry{state: coverFailed})
		return nil
	}
	if a.window == nil {
		entry := loadExternalCoverEntry(a.store, project.ID)
		a.putCoverEntry(key, entry)
		return entry.source
	}
	seq := a.nextCoverSeq()
	a.putCoverEntry(key, coverCacheEntry{state: coverLoading, seq: seq})
	st := a.store
	id := project.ID
	go func() {
		entry := loadExternalCoverEntry(st, id)
		a.runOnUI(func() {
			if a.closed.Load() {
				return
			}
			current, ok := a.coverCache[key]
			if !ok || current.state != coverLoading || current.seq != seq {
				return
			}
			a.replaceCoverEntry(key, entry)
			a.Invalidate()
		})
	}()
	return nil
}

// loadExternalCoverEntry is the blocking half of an external cover load: it
// reads the encrypted file and decodes the bitmap, touching no App state.
func loadExternalCoverEntry(st *store.Store, projectID string) coverCacheEntry {
	if st == nil {
		return coverCacheEntry{state: coverFailed}
	}
	raw, err := st.LoadProjectCover(projectID)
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
func (a *App) coverImageFor(key, raw string) ui.ImageSource {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		a.invalidateCover(key)
		return nil
	}
	if entry, ok := a.coverCache[key]; ok {
		if entry.state == coverReady {
			a.touchCoverOrder(key)
		}
		return entry.source
	}
	if a.window == nil {
		source, bytes := decodeCoverPayload(raw)
		if source == nil {
			a.putCoverEntry(key, coverCacheEntry{state: coverFailed})
			return nil
		}
		a.putCoverEntry(key, coverCacheEntry{state: coverReady, source: source, bytes: bytes})
		return source
	}
	seq := a.nextCoverSeq()
	a.putCoverEntry(key, coverCacheEntry{state: coverLoading, seq: seq})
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
			current, ok := a.coverCache[key]
			if !ok || current.state != coverLoading || current.seq != seq {
				return
			}
			a.replaceCoverEntry(key, entry)
			a.Invalidate()
		})
	}()
	return nil
}

func (a *App) nextCoverSeq() uint64 {
	a.coverSeq++
	return a.coverSeq
}

func (a *App) putCoverEntry(key string, entry coverCacheEntry) {
	if a.coverCache == nil {
		a.coverCache = map[string]coverCacheEntry{}
	}
	if old, ok := a.coverCache[key]; ok {
		a.coverBytes -= old.bytes
		delete(a.coverCache, key)
		a.removeCoverOrder(key)
	}
	for len(a.coverCache) >= maxCoverCacheEntries ||
		(a.coverBytes > 0 && a.coverBytes+entry.bytes > maxCoverCacheBytes) {
		if len(a.coverOrder) == 0 {
			break
		}
		oldest := a.coverOrder[0]
		a.coverOrder = a.coverOrder[1:]
		if old, ok := a.coverCache[oldest]; ok {
			a.coverBytes -= old.bytes
			delete(a.coverCache, oldest)
		}
	}
	a.coverCache[key] = entry
	a.coverOrder = append(a.coverOrder, key)
	a.coverBytes += entry.bytes
}

func (a *App) replaceCoverEntry(key string, entry coverCacheEntry) {
	a.putCoverEntry(key, entry)
}

func (a *App) removeCoverOrder(key string) {
	for i, existing := range a.coverOrder {
		if existing == key {
			copy(a.coverOrder[i:], a.coverOrder[i+1:])
			a.coverOrder = a.coverOrder[:len(a.coverOrder)-1]
			return
		}
	}
}

func (a *App) invalidateCover(key string) {
	if key == "" {
		return
	}
	if entry, ok := a.coverCache[key]; ok {
		a.coverBytes -= entry.bytes
		delete(a.coverCache, key)
	}
	a.removeCoverOrder(key)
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

// pruneCoverCache drops cached covers for books removed from the shelf or
// whose cover identity changed, keeping every unchanged bitmap warm.
func (a *App) pruneCoverCache(oldProjects, newProjects []models.Project) {
	oldByID := make(map[string]models.Project, len(oldProjects))
	for _, project := range oldProjects {
		oldByID[project.ID] = project
	}
	newByID := make(map[string]models.Project, len(newProjects))
	for _, project := range newProjects {
		newByID[project.ID] = project
	}
	for key := range a.coverCache {
		id := ""
		switch {
		case strings.HasPrefix(key, "project:"):
			id = strings.TrimPrefix(key, "project:")
		case strings.HasPrefix(key, "bookinfo:"):
			id = strings.TrimPrefix(key, "bookinfo:")
		default:
			continue
		}
		old, hadOld := oldByID[id]
		next, ok := newByID[id]
		if !ok || (hadOld && coverProjectChanged(old, next)) {
			a.invalidateCover(key)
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
