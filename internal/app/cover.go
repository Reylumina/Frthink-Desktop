package app

import (
	"encoding/base64"
	"strings"

	"github.com/egoist/mygo/ui"
)

// coverImage decodes and caches the base64 PNG/JPEG payload stored on a
// project. Decoding on every frame would be costly for a shelf of covers.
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
	}
	a.coverCache[raw] = source
	return source
}
