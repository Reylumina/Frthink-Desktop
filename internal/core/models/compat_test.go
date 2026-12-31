package models

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// The archive reader has to accept a segment written by the Android backup,
// which stores the ordinal as index and the text as text, and a desktop local
// row, which stores segment and payload with a zh-CN target. A row that fails
// here costs the reader a cached translation.
func TestTranslationSegmentAcceptsBothRowShapes(t *testing.T) {
	var android TranslationSegment
	if err := json.Unmarshal([]byte(`{"project":"p1","index":3,"text":"雨停了","sourceHash":"h1"}`), &android); err != nil {
		t.Fatal(err)
	}
	if android.Segment != 3 || android.Payload != "雨停了" || android.Target != DefaultTranslationTarget {
		t.Fatalf("android row decoded as %+v", android)
	}
	if android.ID == "" {
		t.Fatalf("a row without an id was left without one")
	}
	if android.UpdatedAt.IsZero() {
		t.Fatalf("a row without a timestamp was left unset")
	}

	var desktop TranslationSegment
	if err := json.Unmarshal([]byte(`{"id":"s1","segment":4,"payload":"风停了","target":"zh-CN","updatedAt":"2026-11-29T05:04:05Z"}`), &desktop); err != nil {
		t.Fatal(err)
	}
	if desktop.Segment != 4 || desktop.Payload != "风停了" || desktop.Target != DefaultTranslationTarget {
		t.Fatalf("desktop row decoded as %+v", desktop)
	}
	if desktop.UpdatedAt.IsZero() || desktop.UpdatedAt.Year() != 2026 {
		t.Fatalf("updatedAt = %v", desktop.UpdatedAt)
	}
}

// A row with a broken hash must not fail the whole archive: the cache builder skips
// empty hashes, so the rest of the workspace still loads.
func TestTranslationSegmentKeepsARowWithoutSourceHash(t *testing.T) {
	var segment TranslationSegment
	if err := json.Unmarshal([]byte(`{"segment":0,"payload":"文本"}`), &segment); err != nil {
		t.Fatalf("a row without a hash rejected the archive: %v", err)
	}
	if segment.SourceHash != "" || segment.Payload != "文本" {
		t.Fatalf("segment = %+v", segment)
	}
}

func TestTranslationSegmentChunkHash(t *testing.T) {
	var segment TranslationSegment
	if err := json.Unmarshal([]byte(`{"sourceHash":"src-hash","chunkHash":"chunk-hash","segment":0,"payload":"译文"}`), &segment); err != nil {
		t.Fatal(err)
	}
	if segment.SourceHash != "src-hash" || segment.ChunkHash != "chunk-hash" {
		t.Fatalf("segment hashes = source %q chunk %q", segment.SourceHash, segment.ChunkHash)
	}

	var legacy TranslationSegment
	if err := json.Unmarshal([]byte(`{"sourceHash":"src-hash","segment":0,"payload":"译文"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.ChunkHash != "src-hash" {
		t.Fatalf("legacy ChunkHash = %q, want SourceHash fallback", legacy.ChunkHash)
	}

	created := NewTranslationSegment("owner", "project", "created-hash", 0, "译文")
	if created.ChunkHash != ContentHash("译文") {
		t.Fatalf("created ChunkHash = %q, want payload hash", created.ChunkHash)
	}
}

// Summary source keys are compared against the hash stored on Android, so the
// key format and the order-insensitive hash have to stay exactly as written.
func TestSummaryKeyFormatAndOrderInsensitiveHash(t *testing.T) {
	key := SummaryKey{}
	content := "让某人出海"
	messageKey := key.MessageKey("m1", content)
	if !strings.HasPrefix(messageKey, "user:m1:") {
		t.Fatalf("key = %q", messageKey)
	}
	if got := key.MessageID(messageKey); got != "m1" {
		t.Fatalf("id = %q", got)
	}
	if got := key.MessageID("assistant:m1:abc"); got != "" {
		t.Fatalf("a non-user key produced %q", got)
	}
	if got := key.MessageID("user:no-sha"); got != "" {
		t.Fatalf("a key without a hash produced %q", got)
	}

	a := key.SourceHash([]string{"user:b:2", "user:a:1", "user:b:2"})
	b := key.SourceHash([]string{"user:a:1", "user:b:2"})
	if a != b {
		t.Fatalf("hash depends on order or duplicates: %q vs %q", a, b)
	}
	if len(a) != 64 {
		t.Fatalf("hash = %q, want a sha256 hex digest", a)
	}
}

// Dates on the wire use ISO 8601 without fractional seconds; the reader still
// accepts a fraction written by an older build, but the desktop must not
// introduce one.
func TestDateRoundTripsWithoutFractionalSeconds(t *testing.T) {
	original := Date{Time: time.Date(2026, 11, 29, 5, 4, 5, 123456789, time.UTC)}
	encoded, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `"2026-11-29T05:04:05Z"` {
		t.Fatalf("encoded = %s", encoded)
	}

	var decoded Date
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Equal(original.Truncate(time.Second)) {
		t.Fatalf("decoded = %v", decoded)
	}

	// The reader still accepts a fraction written by an older client.
	var fractional Date
	if err := json.Unmarshal([]byte(`"2026-11-29T05:04:05.250Z"`), &fractional); err != nil {
		t.Fatalf("a fractional timestamp was rejected: %v", err)
	}
	if fractional.Nanosecond() != 250*int(time.Millisecond) {
		t.Fatalf("fractional = %v", fractional)
	}

	if err := json.Unmarshal([]byte(`"29/11/2026"`), &decoded); err == nil {
		t.Fatalf("a malformed date was accepted")
	}
}

// Character fields that must stay on one line collapse line breaks into the
// separator P11 asks for.
func TestSingleLineCollapsesLineBreaks(t *testing.T) {
	if got := SingleLine("第一行\n第二行\r\n第三行"); strings.ContainsAny(got, "\r\n") {
		t.Fatalf("SingleLine left a line break: %q", got)
	}
	if got := SingleLine("只有一行"); got != "只有一行" {
		t.Fatalf("SingleLine changed a single line: %q", got)
	}
}

// A payload written by an older build carries nulls where the current encoder
// writes empty arrays, so normalising it must fill every collection and repair
// the two offsets that outlived their scene.
func TestProjectPayloadNormalizeFillsCollectionsAndRepairsOffsets(t *testing.T) {
	var payload ProjectPayload
	payload.SceneBoundaryOffset = new(-12)
	payload.NarrativeSyncOffset = -5
	payload.Messages = []ChatMessage{{ID: "m1"}}

	payload.Normalize()

	if payload.Chapters == nil || payload.Messages == nil || payload.EnabledUniverseEntryIDs == nil ||
		payload.DeletedChatMessageIDs == nil || payload.RequestSnapshots == nil || payload.BodyAppendReceipts == nil {
		t.Fatalf("normalize left a nil collection: %+v", payload)
	}
	if payload.Messages[0].ContextMode != MessageContextNormal {
		t.Fatalf("context mode = %q", payload.Messages[0].ContextMode)
	}
	if payload.BodyPromptTailCodePoints != DefaultBodyPromptTailCodePoints {
		t.Fatalf("tail = %d", payload.BodyPromptTailCodePoints)
	}
	if payload.SceneBoundaryOffset != nil {
		t.Fatalf("a negative scene boundary survived: %d", *payload.SceneBoundaryOffset)
	}
	if payload.NarrativeSyncOffset != 0 {
		t.Fatalf("sync offset = %d", payload.NarrativeSyncOffset)
	}
}

// Reopening a book that was closed mid-reply must turn the stale generating id into
// an interrupted marker exactly once, so the transcript can say 已中断 instead of
// pretending the reply is still arriving.
func TestRecoverInterruptedGenerationMarksTheMessageOnce(t *testing.T) {
	payload := NewProjectPayload()
	payload.GeneratingMessageID = new("a1")

	if got := payload.RecoverInterruptedGeneration(); got != "a1" {
		t.Fatalf("recovered %q", got)
	}
	if payload.GeneratingMessageID != nil {
		t.Fatalf("the generating id survived recovery")
	}
	if len(payload.InterruptedMessageIDs) != 1 || payload.InterruptedMessageIDs[0] != "a1" {
		t.Fatalf("markers = %v", payload.InterruptedMessageIDs)
	}

	// A second recovery on the same payload adds nothing.
	payload.GeneratingMessageID = new("a1")
	payload.RecoverInterruptedGeneration()
	if len(payload.InterruptedMessageIDs) != 1 {
		t.Fatalf("markers duplicated: %v", payload.InterruptedMessageIDs)
	}

	payload.GeneratingMessageID = new("")
	if got := payload.RecoverInterruptedGeneration(); got != "" {
		t.Fatalf("an empty id produced %q", got)
	}
}
