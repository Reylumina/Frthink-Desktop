package app

import (
	"encoding/base64"
	"strings"

	"github.com/egoist/mygo/ui"
)

const maxCoverCacheEntries = 24

// coverImage decodes and caches the base64 PNG/JPEG payload stored on a
// project. Keyed by the immutable Go string so cache hits compare in O(1)
// pointer equality without re-hashing multi-megabyte payloads every frame, and
// evicts FIFO one entry at a time rather than clearing the whole cache.
func (a *App) coverImage(raw string) ui.ImageSource {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if source, ok := a.coverCache[raw]; ok {
		return source
	}
	payload := raw
	if marker := strings.Index(payload, "base64,"); marker >= 0 {
		payload = payload[marker+len("base64,"):]
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil
	}
	source, err := ui.DecodeImage(data)
	if err != nil || source == nil {
		return nil
	}
	if a.coverCache == nil {
		a.coverCache = map[string]ui.ImageSource{}
	} else if len(a.coverCache) >= maxCoverCacheEntries && len(a.coverOrder) > 0 {
		oldest := a.coverOrder[0]
		a.coverOrder = a.coverOrder[1:]
		delete(a.coverCache, oldest)
	}
	a.coverCache[raw] = source
	a.coverOrder = append(a.coverOrder, raw)
	return source
}
