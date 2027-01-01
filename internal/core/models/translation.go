package models

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// PlannedTranslation is one translation unit. Hash is the cache key, so an
// unchanged sentence keeps its translation after surrounding text moves.
type PlannedTranslation struct {
	Index int
	Text  string
	Hash  string
}

// ManagedTranslationSegment is one translated chunk returned by a PC Core
// managed translation task.
type ManagedTranslationSegment struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// ManagedTranslationTask is the snapshot of a PC Core hosted translation task.
type ManagedTranslationTask struct {
	ID         string                      `json:"id,omitempty"`
	ClientID   string                      `json:"client_id"`
	ProjectID  string                      `json:"project_id"`
	Target     string                      `json:"target"`
	SourceHash string                      `json:"source_hash"`
	Model      string                      `json:"model"`
	Status     string                      `json:"status"`
	Completed  int                         `json:"completed"`
	Total      int                         `json:"total"`
	Error      string                      `json:"error"`
	Segments   []ManagedTranslationSegment `json:"segments"`
}

// ContentHash is the lowercase SHA-256 of the UTF-8 bytes, matching the
// ContentHash helper used by the Android client.
func ContentHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// TranslationCache indexes the newest payload for each source hash. Owner is
// intentionally ignored so a settings reset does not throw away reusable
// translations; writes still bind to the current owner.
func TranslationCache(segments []TranslationSegment, project string) map[string]string {
	return TranslationCacheForTarget(segments, project, DefaultTranslationTarget)
}

// TranslationCacheForTarget indexes the newest payload for each source hash for
// the given segment target (for example DefaultTranslationTarget or
// ManualTranslationTarget).
func TranslationCacheForTarget(segments []TranslationSegment, project, target string) map[string]string {
	cache := map[string]string{}
	latest := map[string]Date{}
	for _, item := range segments {
		if item.Project != project || item.Target != target || item.SourceHash == "" {
			continue
		}
		payload := strings.TrimSpace(item.Payload)
		if payload == "" {
			continue
		}
		if previous, ok := latest[item.SourceHash]; !ok || !item.UpdatedAt.Before(previous.Time) {
			cache[item.SourceHash] = payload
			latest[item.SourceHash] = item.UpdatedAt
		}
	}
	return cache
}

const (
	// ManagedTranslationMaxChunkCodePoints is the v0.8.405 hard cap per chunk.
	ManagedTranslationMaxChunkCodePoints = 400
	// ManagedTranslationLookbackCodePoints is the backward sentence-boundary
	// scan window within a 400-code-point chunk.
	ManagedTranslationLookbackCodePoints = 200
)

// ManagedTranslationChunks splits text into non-overlapping chunks of at most
// 400 Unicode code points, matching Android v0.8.405. When more than 400 code
// points remain, it scans backward across the last 200 code points ([200, 400])
// for '\n', '。', '！', '？', '.', '!', or '?' and cuts right after the
// boundary; otherwise it hard-cuts at 400 code points.
func ManagedTranslationChunks(text string) []string {
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	var chunks []string
	for pos := 0; pos < len(runes); {
		if len(runes)-pos <= ManagedTranslationMaxChunkCodePoints {
			chunks = append(chunks, string(runes[pos:]))
			break
		}
		limit := pos + ManagedTranslationMaxChunkCodePoints
		minIdx := limit - ManagedTranslationLookbackCodePoints
		cut := limit
		for i := limit - 1; i >= minIdx; i-- {
			if isManagedTranslationBoundary(runes[i]) {
				cut = i + 1
				break
			}
		}
		chunks = append(chunks, string(runes[pos:cut]))
		pos = cut
	}
	return chunks
}

func isManagedTranslationBoundary(r rune) bool {
	switch r {
	case '\n', '。', '！', '？', '.', '!', '?':
		return true
	}
	return false
}

// ManagedTranslationProjectID computes the v0.8.405 managed translation
// project_id as lowercase SHA-256 hex of "owner|project".
func ManagedTranslationProjectID(owner, project string) string {
	return ContentHash(owner + "|" + project)
}

// ManagedTranslationClientID computes the v0.8.405 managed translation
// client_id as lowercase SHA-256 hex of
// "owner|project|target|sourceHash|model|startIndex".
func ManagedTranslationClientID(owner, project, target, sourceHash, model string, startIndex int) string {
	return ContentHash(owner + "|" + project + "|" + target + "|" + sourceHash + "|" + model + "|" + strconv.Itoa(startIndex))
}
