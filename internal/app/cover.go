package app

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"

	"github.com/egoist/mygo/ui"
)

const maxCoverCacheEntries = 24

// coverImage decodes and caches the base64 PNG/JPEG payload stored on a
// project. Keyed by SHA-256 so large base64 payloads are not retained as map keys.
func (a *App) coverImage(raw string) ui.ImageSource {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	key := sha256.Sum256([]byte(raw))
	if source, ok := a.coverCache[key]; ok {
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
		a.coverCache = map[[32]byte]ui.ImageSource{}
	} else if len(a.coverCache) >= maxCoverCacheEntries {
		clear(a.coverCache)
	}
	a.coverCache[key] = source
	return source
}
