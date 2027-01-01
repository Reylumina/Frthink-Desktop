package pccore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"frthink/internal/core/enhance"
	"frthink/internal/core/models"
)

func TestBaselineBoundedCache(t *testing.T) {
	cache := checkBoundedCacheSetup(t)
	checkBoundedCacheReplacementAndBudget(t, &cache)
	checkBoundedCacheRemovalAndClear(t, &cache)
}

func checkBoundedCacheSetup(t *testing.T) boundedCache[string] {
	t.Helper()
	cache := newBoundedCache[string](2, func(v string) int { return len(v) })
	if len(cache.items) != 0 || cache.bytes != 0 {
		t.Fatalf("new cache = %+v", cache)
	}
	cache.put("a", "aa", 100)
	cache.put("b", "bb", 100)
	if len(cache.items) != 2 || cache.bytes != 4 {
		t.Fatalf("after two puts: items=%d bytes=%d", len(cache.items), cache.bytes)
	}
	cache.put("c", "cc", 100)
	if _, ok := cache.items["a"]; ok {
		t.Fatalf("oldest entry a was not evicted: %v", cache.order)
	}
	if len(cache.items) != 2 || cache.bytes != 4 {
		t.Fatalf("after eviction: items=%d bytes=%d", len(cache.items), cache.bytes)
	}
	return cache
}

func checkBoundedCacheReplacementAndBudget(t *testing.T, cache *boundedCache[string]) {
	t.Helper()
	cache.put("b", "bbbb", 100)
	if cache.items["b"] != "bbbb" || cache.bytes != 6 {
		t.Fatalf("replace did not update value/bytes: %+v bytes=%d", cache.items, cache.bytes)
	}
	cache.put("d", "dd", 3)
	if len(cache.items) != 1 || cache.items["d"] != "dd" || cache.bytes != 2 {
		t.Fatalf("byte budget eviction failed: items=%v bytes=%d", cache.items, cache.bytes)
	}
	cache.put("big", "0123456789", 1)
	if cache.items["big"] != "0123456789" || len(cache.items) != 1 {
		t.Fatalf("just-stored entry was evicted: %v", cache.items)
	}
}

func checkBoundedCacheRemovalAndClear(t *testing.T, cache *boundedCache[string]) {
	t.Helper()
	cache.remove("missing")
	cache.remove("big")
	if len(cache.items) != 0 || cache.bytes != 0 || len(cache.order) != 0 {
		t.Fatalf("remove failed: items=%v order=%v bytes=%d", cache.items, cache.order, cache.bytes)
	}
	cache.put("x", "x", 100)
	cache.clear()
	if len(cache.items) != 0 || cache.bytes != 0 || len(cache.order) != 0 {
		t.Fatalf("clear failed: %+v", cache)
	}
}

func TestBaselineHTTPHelpers(t *testing.T) {
	checkNormalizeBaseURL(t)
	t.Run("constructors", checkHTTPConstructors)
	t.Run("newJSONRequest", checkNewJSONRequest)
	t.Run("decodeJSONIfPresent", checkDecodeJSONIfPresent)
	t.Run("readBoundedBody", checkReadBoundedBody)
	t.Run("coreHTTPError", checkCoreHTTPError)
}

func checkNormalizeBaseURL(t *testing.T) {
	t.Helper()
	urls := []struct{ in, want string }{
		{"", ""},
		{" http://host/ ", "http://host"},
		{"http://host///", "http://host"},
		{"https://host/api/", "https://host/api"},
	}
	for _, tc := range urls {
		if got := normalizeBaseURL(tc.in); got != tc.want {
			t.Errorf("normalizeBaseURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func checkHTTPConstructors(t *testing.T) {
	client := NewClient(" http://core/ ", " tok ", nil)
	if client.baseURL != "http://core" || client.token != "tok" || client.http == nil || client.http.Timeout != 30*time.Second {
		t.Fatalf("NewClient = %+v", client)
	}
	custom := &http.Client{Timeout: time.Second}
	if NewClient("http://core", "", custom).http != custom {
		t.Fatalf("NewClient ignored injected http client")
	}

	distill := NewDistillClient("0.0.0.0:8080", " t ")
	if distill.baseURL != "http://127.0.0.1:8080" || distill.token != "t" || distill.http == nil {
		t.Fatalf("NewDistillClient wildcard = %+v", distill)
	}
	if got := NewDistillClient("[::]:9090", "").baseURL; got != "http://127.0.0.1:9090" {
		t.Fatalf("NewDistillClient ipv6 = %q", got)
	}
	if got := NewDistillClient(" 127.0.0.1:1234 ", "").baseURL; got != "http://127.0.0.1:1234" {
		t.Fatalf("NewDistillClient loopback = %q", got)
	}
	byURL := NewDistillClientURL(" http://host/a/ ", " tok ")
	if byURL.baseURL != "http://host/a" || byURL.token != "tok" {
		t.Fatalf("NewDistillClientURL = %+v", byURL)
	}
}

func checkNewJSONRequest(t *testing.T) {
	req, err := newJSONRequest(t.Context(), http.MethodPost, "http://host/path", "secret", []byte(`{"a":1}`), true)
	if err != nil {
		t.Fatalf("newJSONRequest error = %v", err)
	}
	if req.Method != http.MethodPost || req.Header.Get("Accept") != "application/json" ||
		req.Header.Get("Content-Type") != "application/json; charset=utf-8" ||
		req.Header.Get("Authorization") != "Bearer secret" {
		t.Fatalf("request = %+v headers=%v", req, req.Header)
	}
	plain, err := newJSONRequest(t.Context(), http.MethodGet, "http://host", "", nil, false)
	if err != nil {
		t.Fatalf("newJSONRequest plain error = %v", err)
	}
	if plain.Header.Get("Accept") != "" || plain.Header.Get("Content-Type") != "" || plain.Header.Get("Authorization") != "" || plain.Body != nil {
		t.Fatalf("plain request headers = %v body=%v", plain.Header, plain.Body)
	}
	if _, err := newJSONRequest(t.Context(), http.MethodGet, "http://[::1", "", nil, false); err == nil {
		t.Fatalf("newJSONRequest accepted invalid url")
	}
}

func checkDecodeJSONIfPresent(t *testing.T) {
	if err := decodeJSONIfPresent([]byte("{bad"), nil); err != nil {
		t.Fatalf("nil out returned error: %v", err)
	}
	var out struct {
		A int `json:"a"`
	}
	if err := decodeJSONIfPresent([]byte("  \n"), &out); err != nil || out.A != 0 {
		t.Fatalf("whitespace decode = %+v, err = %v", out, err)
	}
	if err := decodeJSONIfPresent([]byte(`{"a":7}`), &out); err != nil || out.A != 7 {
		t.Fatalf("valid decode = %+v, err = %v", out, err)
	}
	if err := decodeJSONIfPresent([]byte("{bad"), &out); err == nil {
		t.Fatalf("invalid JSON returned nil error")
	}
}

func checkReadBoundedBody(t *testing.T) {
	body := &trackingBody{reader: strings.NewReader("hello")}
	raw, err := readBoundedBody(&http.Response{Body: body})
	if err != nil || string(raw) != "hello" || !body.closed {
		t.Fatalf("raw = %q, err = %v, closed = %v", raw, err, body.closed)
	}
	failing := &trackingBody{reader: errReader{err: errors.New("read failed")}}
	if _, err := readBoundedBody(&http.Response{Body: failing}); err == nil || !failing.closed {
		t.Fatalf("failing read err = %v, closed = %v", err, failing.closed)
	}
}

func checkCoreHTTPError(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{`{"error":"e","detail":"d"}`, "PC Core GET /x 返回 500：d"},
		{`{"error":"e"}`, "PC Core GET /x 返回 500：e"},
		{`plain text`, "PC Core GET /x 返回 500：plain text"},
		{`{bad`, "PC Core GET /x 返回 500：{bad"},
		{``, "PC Core GET /x 返回 500："},
	}
	for _, tc := range cases {
		if got := coreHTTPError(http.MethodGet, "/x", 500, []byte(tc.raw)).Error(); got != tc.want {
			t.Errorf("coreHTTPError(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

type trackingBody struct {
	reader io.Reader
	closed bool
}

func (b *trackingBody) Read(p []byte) (int, error) { return b.reader.Read(p) }

func (b *trackingBody) Close() error {
	b.closed = true
	return nil
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

func TestBaselinePatchProtocol(t *testing.T) {
	sample := baselinePatchSample()
	t.Run("receipt parsing", checkPatchReceiptParsing)
	t.Run("headerValue", checkPatchHeaderValue)
	t.Run("encode and decode roundtrip", func(t *testing.T) { checkPatchDecodeRoundTrip(t, sample) })
	t.Run("decode errors", func(t *testing.T) { checkPatchDecodeErrors(t, sample) })
	t.Run("writePatch success", func(t *testing.T) { checkPatchWriteSuccess(t, sample) })
	t.Run("writePatch write failure", func(t *testing.T) { checkPatchWriteFailure(t, sample) })
}

func baselinePatchSample() models.VerifiedPatch {
	return models.VerifiedPatch{
		SchemaVersion: models.DistillationPatchSchemaVersion,
		SourceID:      "src-1",
		Cursor:        models.DistillationCursor{ProcessedUTF16: 10},
		Characters:    []models.CharacterPatch{{Name: "Alice", Identity: "id"}},
		Stats:         models.PatchStats{Rounds: 1},
	}
}

func encodeBaselinePatch(t *testing.T, patch models.VerifiedPatch) ([]byte, patchReceipt) {
	t.Helper()
	body, receipt, err := encodePatch(patch)
	if err != nil {
		t.Fatalf("encodePatch error = %v", err)
	}
	if receipt != newPatchReceipt(body) {
		t.Fatalf("receipt does not match encoded body")
	}
	return body, receipt
}

func validPatchHeader(receipt patchReceipt) http.Header {
	header := http.Header{}
	header.Set(patchTaskIDHeader, "task-1")
	header.Set(patchReceiptHeader, receipt.String())
	return header
}

func checkPatchReceiptParsing(t *testing.T) {
	body := []byte(`{"schemaVersion":"v1"}`)
	receipt := newPatchReceipt(body)
	sum := sha256.Sum256(body)
	if receipt.String() != hex.EncodeToString(sum[:]) {
		t.Fatalf("receipt = %q, want sha256 hex", receipt.String())
	}
	parsed, err := parsePatchReceipt(receipt.String())
	if err != nil || parsed != receipt {
		t.Fatalf("parsePatchReceipt = %v, err = %v", parsed, err)
	}
	withSuffix, err := parsePatchReceipt(receipt.String() + "extra")
	if err != nil || withSuffix != receipt {
		t.Fatalf("parsePatchReceipt with suffix = %v, err = %v", withSuffix, err)
	}
	for _, invalid := range []string{"", "abc", strings.Repeat("A", 64), strings.Repeat("g", 64), strings.Repeat("a", 63)} {
		if _, err := parsePatchReceipt(invalid); !errors.Is(err, errPatchInvalidReceipt) {
			t.Errorf("parsePatchReceipt(%q) error = %v, want invalid receipt", invalid, err)
		}
	}
}

func checkPatchHeaderValue(t *testing.T) {
	header := http.Header{}
	if _, err := headerValue(header, "X-Test"); !errors.Is(err, errPatchMissingHeader) {
		t.Fatalf("missing header error = %v", err)
	}
	header.Add("X-Test", "a")
	header.Add("X-Test", "b")
	if _, err := headerValue(header, "X-Test"); !errors.Is(err, errPatchDuplicateHeader) {
		t.Fatalf("duplicate header error = %v", err)
	}
	single := http.Header{}
	single.Set("X-Test", "v")
	if got, err := headerValue(single, "X-Test"); err != nil || got != "v" {
		t.Fatalf("headerValue = %q, err = %v", got, err)
	}
}

func checkPatchDecodeRoundTrip(t *testing.T, sample models.VerifiedPatch) {
	body, receipt := encodeBaselinePatch(t, sample)
	header := validPatchHeader(receipt)
	got, err := decodePatch("task-1", header, body)
	if err != nil {
		t.Fatalf("decodePatch error = %v", err)
	}
	if !reflect.DeepEqual(got, sample) {
		t.Fatalf("decoded = %+v, want %+v", got, sample)
	}
}

func checkPatchDecodeErrors(t *testing.T, sample models.VerifiedPatch) {
	body, receipt := encodeBaselinePatch(t, sample)
	missingTask := validPatchHeader(receipt)
	missingTask.Del(patchTaskIDHeader)
	if _, err := decodePatch("task-1", missingTask, body); !errors.Is(err, errPatchMissingHeader) {
		t.Errorf("missing task error = %v", err)
	}
	missingReceipt := validPatchHeader(receipt)
	missingReceipt.Del(patchReceiptHeader)
	if _, err := decodePatch("task-1", missingReceipt, body); !errors.Is(err, errPatchMissingHeader) {
		t.Errorf("missing receipt error = %v", err)
	}
	dupTask := validPatchHeader(receipt)
	dupTask.Add(patchTaskIDHeader, "task-1")
	if _, err := decodePatch("task-1", dupTask, body); !errors.Is(err, errPatchDuplicateHeader) {
		t.Errorf("duplicate task error = %v", err)
	}
	if _, err := decodePatch("task-2", validPatchHeader(receipt), body); !errors.Is(err, errPatchTaskMismatch) {
		t.Errorf("mismatched task error = %v", err)
	}
	badReceipt := validPatchHeader(receipt)
	badReceipt.Set(patchReceiptHeader, "not-a-receipt")
	if _, err := decodePatch("task-1", badReceipt, body); !errors.Is(err, errPatchInvalidReceipt) {
		t.Errorf("invalid receipt error = %v", err)
	}
	if _, err := decodePatch("task-1", validPatchHeader(receipt), append(body, ' ')); !errors.Is(err, errPatchReceiptMismatch) {
		t.Errorf("receipt mismatch error = %v", err)
	}

	invalidJSON := []byte("{not json")
	invalidHeader := http.Header{}
	invalidHeader.Set(patchTaskIDHeader, "task-1")
	invalidHeader.Set(patchReceiptHeader, newPatchReceipt(invalidJSON).String())
	if _, err := decodePatch("task-1", invalidHeader, invalidJSON); !errors.Is(err, errPatchInvalidJSON) {
		t.Errorf("invalid JSON error = %v", err)
	}
}

func checkPatchWriteSuccess(t *testing.T, sample models.VerifiedPatch) {
	recorder := httptest.NewRecorder()
	wrote, err := writePatch(recorder, "task-9", sample)
	if err != nil || !wrote {
		t.Fatalf("writePatch = %v, err = %v", wrote, err)
	}
	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("response code=%d headers=%v", recorder.Code, recorder.Header())
	}
	decoded, err := decodePatch("task-9", recorder.Header(), recorder.Body.Bytes())
	if err != nil || !reflect.DeepEqual(decoded, sample) {
		t.Fatalf("decode written patch = %+v, err = %v", decoded, err)
	}
}

func checkPatchWriteFailure(t *testing.T, sample models.VerifiedPatch) {
	wrote, err := writePatch(&failingResponseWriter{header: http.Header{}}, "task-9", sample)
	if !wrote || err == nil {
		t.Fatalf("writePatch failing writer = %v, err = %v", wrote, err)
	}
}

type failingResponseWriter struct{ header http.Header }

func (w *failingResponseWriter) Header() http.Header       { return w.header }
func (w *failingResponseWriter) WriteHeader(int)           {}
func (w *failingResponseWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestBaselinePatchHelpers(t *testing.T) {
	checkUTF16OffsetCases(t)
	checkQuoteRatios(t)
	t.Run("chapter evidences", checkChapterEvidences)
}

func checkUTF16OffsetCases(t *testing.T) {
	t.Helper()
	offsetCases := []struct {
		name      string
		text      string
		utf16     int
		runeIndex int
		units     int
	}{
		{"empty", "", 0, 0, 0},
		{"negative", "abc", -1, 0, 0},
		{"ascii start", "abc", 0, 0, 0},
		{"ascii middle", "abc", 2, 2, 2},
		{"ascii end", "abc", 3, 3, 3},
		{"ascii past end", "abc", 99, 3, 3},
		{"surrogate inside", "a😀中b", 2, 2, 3},
		{"surrogate after", "a😀中b", 3, 2, 3},
		{"cjk", "a😀中b", 4, 3, 4},
		{"full", "a😀中b", 5, 4, 5},
		{"utf16 past end", "a😀中b", 99, 4, 5},
	}
	for _, tc := range offsetCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RuneIndexForUTF16Offset(tc.text, tc.utf16); got != tc.runeIndex {
				t.Errorf("RuneIndexForUTF16Offset(%q,%d) = %d, want %d", tc.text, tc.utf16, got, tc.runeIndex)
			}
			if got := UTF16OffsetForRuneIndex(tc.text, tc.runeIndex); got != tc.units {
				t.Errorf("UTF16OffsetForRuneIndex(%q,%d) = %d, want %d", tc.text, tc.runeIndex, got, tc.units)
			}
		})
	}
	if got := UTF16OffsetForRuneIndex("a😀中b", 99); got != 5 {
		t.Fatalf("UTF16OffsetForRuneIndex past end = %d, want 5", got)
	}
}

func checkQuoteRatios(t *testing.T) {
	t.Helper()
	ratios := []struct {
		text string
		want float64
	}{
		{"", 0},
		{"abc", 0},
		{"“ab”", 0.5},
		{`"abc"`, 0.6},
		{"「你好」", 0.5},
		{"«a»", 1.0 / 3.0},
		{"『x』", 1.0 / 3.0},
		{"“a\nb", 1.0 / 3.0},
		{"  “a b”  ", 0.5},
	}
	for _, tc := range ratios {
		got := ComputeLocalQuoteRatio(tc.text)
		if math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("ComputeLocalQuoteRatio(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}

func checkChapterEvidences(t *testing.T) {
	if refs := ExtractChapterEvidences(""); refs != nil {
		t.Fatalf("empty text refs = %+v, want nil", refs)
	}
	single := ExtractChapterEvidences("hello world")
	if !baselineFallbackEvidenceOK(single) {
		t.Fatalf("fallback refs = %+v", single)
	}
	long := ExtractChapterEvidences(strings.Repeat("a", 100))
	if !baselineLongEvidenceOK(long) {
		t.Fatalf("long fallback = %+v", long)
	}
	withChapters := ExtractChapterEvidences("第一章 开始\n正文一\n\n第二章 继续\n正文二\n")
	if len(withChapters) != 2 {
		t.Fatalf("chapter refs = %+v", withChapters)
	}
	if !baselineChapterEvidenceOK(withChapters[0], 0, "第一章") {
		t.Fatalf("first chapter ref = %+v", withChapters[0])
	}
	if !baselineChapterEvidenceOK(withChapters[1], 1, "第二章") {
		t.Fatalf("second chapter ref = %+v", withChapters[1])
	}

	var builder strings.Builder
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&builder, "第%d章 标题\n正文\n", i)
	}
	capped := ExtractChapterEvidences(builder.String())
	if len(capped) != 24 {
		t.Fatalf("capped refs = %d, want 24", len(capped))
	}
}

func baselineFallbackEvidenceOK(refs []models.EvidenceRef) bool {
	return len(refs) == 1 && refs[0].StartUTF16 == 0 && refs[0].EndUTF16 == 11 &&
		refs[0].Quote == "hello world" && refs[0].EvidenceID != ""
}

func baselineLongEvidenceOK(refs []models.EvidenceRef) bool {
	return len(refs) == 1 && refs[0].EndUTF16 == 80 && len(refs[0].Quote) == 80
}

func baselineChapterEvidenceOK(ref models.EvidenceRef, index int, prefix string) bool {
	if index == 0 {
		return ref.StartUTF16 == 0 && strings.HasPrefix(ref.Quote, prefix)
	}
	return ref.StartUTF16 > 0 && strings.HasPrefix(ref.Quote, prefix)
}

func TestBaselineBuildVerifiedPatch(t *testing.T) {
	checkEmptyVerifiedPatch(t)
	checkSkippedChunkStats(t)
	baseline, results := baselineVerifiedPatchInputs()
	checkVerifiedPatchContent(t, baseline, results)
	checkVerifiedPatchCap(t, baseline, results)
}

func checkEmptyVerifiedPatch(t *testing.T) {
	t.Helper()
	empty := BuildVerifiedPatch(nil, nil, 0)
	if !baselineEmptyPatchHeaderOK(empty) {
		t.Fatalf("empty patch header = %+v", empty)
	}
	if !baselineEmptyPatchContentOK(empty) {
		t.Fatalf("empty patch content = %+v", empty)
	}
	if !baselineEmptyPatchStatsOK(empty.Stats) {
		t.Fatalf("empty stats = %+v", empty.Stats)
	}
	if _, err := time.Parse(time.RFC3339, empty.Stats.GeneratedAt); err != nil {
		t.Fatalf("GeneratedAt = %q, err = %v", empty.Stats.GeneratedAt, err)
	}
}

func baselineEmptyPatchHeaderOK(patch models.VerifiedPatch) bool {
	return patch.SchemaVersion == models.DistillationPatchSchemaVersion && patch.Cursor.ProcessedUTF16 == 0
}

func baselineEmptyPatchContentOK(patch models.VerifiedPatch) bool {
	return len(patch.Characters) == 0 && len(patch.PlotEvents) == 0 && patch.PlotOverview == "" &&
		len(patch.Relationships) == 0 && patch.Imitation == nil && len(patch.Conflicts) == 0
}

func baselineEmptyPatchStatsOK(stats models.PatchStats) bool {
	return stats.Rounds == 1 && stats.TotalChunkCount == 0 && stats.ValidChunkCount == 0 &&
		stats.EmptyChunkCount == 0 && stats.EffectiveChunkCoverage == 0 && stats.EvidenceCoverage == 1.0
}

func checkSkippedChunkStats(t *testing.T) {
	t.Helper()
	skipped := BuildVerifiedPatch([]models.WorldRefreshPayload{{NoAdditions: true}, {}}, nil, 4)
	if skipped.Stats.TotalChunkCount != 2 || skipped.Stats.ValidChunkCount != 0 || skipped.Stats.EmptyChunkCount != 2 ||
		skipped.Stats.EffectiveChunkCoverage != 0 || skipped.Cursor.ProcessedUTF16 != 4 {
		t.Fatalf("skipped chunks stats = %+v cursor=%+v", skipped.Stats, skipped.Cursor)
	}
}

func baselineVerifiedPatchInputs() (*models.DistillationBaseline, []models.WorldRefreshPayload) {
	baseline := &models.DistillationBaseline{
		SourceID:         "src-1",
		BaselineRevision: 7,
		SourceSHA256:     "sha-1",
		Characters:       []models.CharacterCard{{ID: "c1", Name: "Alice", Identity: "旧设定"}},
	}
	results := []models.WorldRefreshPayload{
		{
			Characters: []models.WorldRefreshCharacter{{Name: " Alice ", Identity: "新设定"}},
			Relations:  models.WorldStringList{" 朋友 ", "朋友", ""},
			StyleNotes: models.WorldProse(" 细腻 "),
			Techniques: models.WorldStringList{" 留白 "},
			PlotEvents: models.WorldProse("事件一"),
			Events:     models.WorldStringList{"事件二"},
			Promises:   models.WorldStringList{"承诺"},
			Unresolved: models.WorldStringList{"疑点"},
		},
		{
			Characters: []models.WorldRefreshCharacter{{Name: "Bob", Identity: "新人"}},
			Relations:  models.WorldStringList{"朋友"},
			StyleNotes: models.WorldProse("冷峻"),
			PlotEvents: models.WorldProse("事件一"),
		},
	}
	return baseline, results
}

func checkVerifiedPatchContent(t *testing.T, baseline *models.DistillationBaseline, results []models.WorldRefreshPayload) {
	t.Helper()
	patch := BuildVerifiedPatch(results, baseline, 10)
	checkVerifiedPatchFields(t, patch)
	checkVerifiedPatchPlotAndStats(t, patch)
}

func checkVerifiedPatchFields(t *testing.T, patch models.VerifiedPatch) {
	t.Helper()
	if !baselinePatchIdentityOK(patch) {
		t.Fatalf("baseline fields not copied: %+v", patch)
	}
	if len(patch.Characters) != 2 {
		t.Fatalf("characters = %+v", patch.Characters)
	}
	if !baselineExistingCharacterOK(patch.Characters[0]) {
		t.Fatalf("existing character patch = %+v", patch.Characters[0])
	}
	if !baselineNewCharacterOK(patch.Characters[1]) {
		t.Fatalf("new character patch = %+v", patch.Characters[1])
	}
	if !baselinePatchConflictsOK(patch.Conflicts) {
		t.Fatalf("conflicts = %+v", patch.Conflicts)
	}
	if !reflect.DeepEqual(patch.Relationships, []string{"朋友"}) {
		t.Fatalf("relationships = %+v", patch.Relationships)
	}
	if !baselineImitationOK(patch.Imitation) {
		t.Fatalf("imitation = %+v", patch.Imitation)
	}
}

func checkVerifiedPatchPlotAndStats(t *testing.T, patch models.VerifiedPatch) {
	t.Helper()
	wantOverview := "事件一；事件二；[伏笔/承诺] 承诺；[未解疑点] 疑点"
	if patch.PlotOverview != wantOverview || len(patch.PlotEvents) != 4 {
		t.Fatalf("plot overview = %q events=%d", patch.PlotOverview, len(patch.PlotEvents))
	}
	if patch.PlotEvents[2].Title != "[伏笔/承诺] 承诺" || patch.PlotEvents[3].Title != "[未解疑点] 疑点" {
		t.Fatalf("plot events = %+v", patch.PlotEvents)
	}
	if !baselineVerifiedPatchStatsOK(patch.Stats) {
		t.Fatalf("stats = %+v", patch.Stats)
	}
}

func baselinePatchIdentityOK(patch models.VerifiedPatch) bool {
	return patch.SourceID == "src-1" && patch.BaselineRevision == 7 &&
		patch.BaselineSHA256 == "sha-1" && patch.Cursor.ProcessedUTF16 == 10
}

func baselineExistingCharacterOK(char models.CharacterPatch) bool {
	return char.ID == "c1" && char.Name == "Alice" && char.Identity == "新设定"
}

func baselineNewCharacterOK(char models.CharacterPatch) bool {
	return char.Name == "Bob" && char.ID != ""
}

func baselinePatchConflictsOK(conflicts []models.ConflictCase) bool {
	return len(conflicts) == 1 && conflicts[0].Subject == "Alice" && conflicts[0].Priority == "high"
}

func baselineImitationOK(imitation *models.ImitationPatch) bool {
	return imitation != nil && imitation.TemplateAppend == "细腻\n技法：留白\n冷峻"
}

func baselineVerifiedPatchStatsOK(stats models.PatchStats) bool {
	return stats.TotalChunkCount == 2 && stats.ValidChunkCount == 2 && stats.EmptyChunkCount == 0 &&
		stats.EffectiveChunkCoverage == 1 && stats.HighOpenConflicts == 1 &&
		stats.VerifiedAtoms == 6 && stats.NewAtoms == 6
}

func checkVerifiedPatchCap(t *testing.T, baseline *models.DistillationBaseline, results []models.WorldRefreshPayload) {
	t.Helper()
	capped := BuildVerifiedPatch(results, &models.DistillationBaseline{
		Characters:    baseline.Characters,
		MaxCharacters: 1,
	}, 0)
	if len(capped.Characters) != 1 || capped.Characters[0].Name != "Alice" {
		t.Fatalf("capped characters = %+v", capped.Characters)
	}
}

func TestBaselineApplyVerifiedPatch(t *testing.T) {
	checkApplyVerifiedPatchBase(t)
	t.Run("conflicts", checkApplyVerifiedPatchConflicts)
}

func checkApplyVerifiedPatchBase(t *testing.T) {
	t.Helper()
	world := &models.WorldBook{}
	patch := models.VerifiedPatch{
		Characters: []models.CharacterPatch{{Name: "  ", Identity: "skip"}, {Name: "Alice", Identity: "id"}},
		PlotEvents: []models.PlotEventPatch{{Title: " "}, {Title: "Event", Scene: "scene"}},
		Imitation:  &models.ImitationPatch{TemplateAppend: "style"},
	}
	chars, events := ApplyVerifiedPatch(world, patch, false)
	if chars != 1 || events != 1 {
		t.Fatalf("added = (%d,%d), want (1,1)", chars, events)
	}
	if len(world.Characters) != 1 || world.Characters[0].Name != "Alice" || world.Characters[0].ID == "" {
		t.Fatalf("characters = %+v", world.Characters)
	}
	if len(world.Events) != 1 || world.Events[0].Title != "Event" || world.Events[0].Scene != "scene" {
		t.Fatalf("events = %+v", world.Events)
	}
	if !strings.Contains(world.StyleTemplate, "style") {
		t.Fatalf("style template = %q", world.StyleTemplate)
	}

	chars, events = ApplyVerifiedPatch(world, patch, false)
	if chars != 0 || events != 0 || len(world.Characters) != 1 || len(world.Events) != 1 {
		t.Fatalf("reapply added = (%d,%d) chars=%d events=%d", chars, events, len(world.Characters), len(world.Events))
	}
}

func checkApplyVerifiedPatchConflicts(t *testing.T) {
	conflictPatch := models.VerifiedPatch{
		Characters: []models.CharacterPatch{{Name: "Bob", Identity: "new"}},
		Conflicts:  []models.ConflictCase{{Subject: "Bob"}},
	}
	keep := &models.WorldBook{Characters: []models.CharacterCard{{ID: "c1", Name: "Bob", Identity: "old"}}}
	if added, _ := ApplyVerifiedPatch(keep, conflictPatch, false); added != 0 {
		t.Fatalf("conflict patch added %d characters", added)
	}
	if keep.Characters[0].Identity != "old" {
		t.Fatalf("conflict-protected identity = %q, want old", keep.Characters[0].Identity)
	}
	force := &models.WorldBook{Characters: []models.CharacterCard{{ID: "c1", Name: "Bob", Identity: "old"}}}
	if added, _ := ApplyVerifiedPatch(force, conflictPatch, true); added != 0 {
		t.Fatalf("forced patch added %d characters", added)
	}
	if force.Characters[0].Identity == "old" || !strings.Contains(force.Characters[0].Identity, "new") {
		t.Fatalf("forced identity = %q", force.Characters[0].Identity)
	}
}

func TestBaselineEnhancedAndLocalHelpers(t *testing.T) {
	checkEnhancedStepNormalization(t)
	t.Run("sanitizeEnhancedRequest", checkSanitizeEnhancedRequest)
	t.Run("retryable io errors", checkRetryableIOErrors)
	t.Run("poll policy", checkPollPolicy)
	t.Run("enhanced http errors", checkEnhancedHTTPErrors)
	t.Run("validAttemptID", checkValidAttemptID)
	t.Run("device token", checkDeviceToken)
}

func checkEnhancedStepNormalization(t *testing.T) {
	t.Helper()
	statuses := []struct{ in, want string }{
		{"DONE", "DONE"},
		{" done ", "DONE"},
		{"skipped", "SKIPPED"},
		{"Running", "RUNNING"},
		{"other", "PENDING"},
		{"", "PENDING"},
	}
	for _, tc := range statuses {
		if got := normalizeEnhancedStepStatus(tc.in); got != tc.want {
			t.Errorf("normalizeEnhancedStepStatus(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if got := normalizeEnhancedSteps(nil); len(got) != 0 {
		t.Fatalf("nil steps = %+v", got)
	}
	steps := normalizeEnhancedSteps([]EnhancedStep{
		{ID: " a ", Label: "L", Status: " done "},
		{ID: "  ", Label: "skip", Status: "DONE"},
		{ID: "b", Label: "M", Status: "weird"},
	})
	if len(steps) != 2 || steps[0] != (EnhancedStep{ID: "a", Label: "L", Status: "DONE"}) ||
		steps[1] != (EnhancedStep{ID: "b", Label: "M", Status: "PENDING"}) {
		t.Fatalf("normalizeEnhancedSteps = %+v", steps)
	}
}

func checkSanitizeEnhancedRequest(t *testing.T) {
	zero := sanitizeEnhancedRequest(EnhancedJobRequest{})
	if zero.RecentContext != "" || zero.StyleSkill != nil || zero.CorpusReferences != nil {
		t.Fatalf("zero sanitize = %+v", zero)
	}
	req := EnhancedJobRequest{
		RecentContext:    strings.Repeat("a", 35_001),
		StyleSkill:       &EnhancedStyleSkill{Examples: []string{"1", "2", "3", "4", "5", "6"}},
		CorpusReferences: [][]string{{strings.Repeat("b", 120_001)}},
	}
	out := sanitizeEnhancedRequest(req)
	if out.RecentContext != strings.Repeat("a", 35_000) {
		t.Fatalf("RecentContext length = %d", len(out.RecentContext))
	}
	if out.StyleSkill == nil || out.StyleSkill == req.StyleSkill || len(out.StyleSkill.Examples) != 5 {
		t.Fatalf("StyleSkill = %+v", out.StyleSkill)
	}
	if len(req.StyleSkill.Examples) != 6 {
		t.Fatalf("sanitize mutated original StyleSkill: %+v", req.StyleSkill)
	}
	if len(out.CorpusReferences) != 1 || len(out.CorpusReferences[0][0]) != 120_000 || len(req.CorpusReferences[0][0]) != 120_001 {
		t.Fatalf("CorpusReferences truncated = %d", len(out.CorpusReferences[0][0]))
	}
}

func checkRetryableIOErrors(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("connection closed"), true},
		{io.EOF, true},
		{errors.New("connection reset by peer"), true},
		{errors.New("broken pipe"), true},
		{errors.New("something else"), false},
	}
	for _, tc := range cases {
		if got := isRetryableIOError(tc.err); got != tc.want {
			t.Errorf("isRetryableIOError(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

func checkPollPolicy(t *testing.T) {
	def := DefaultPollPolicy()
	if def.InitialPollDelay != 600*time.Millisecond || def.MaxPollDelay != 2400*time.Millisecond ||
		def.MaxConsecutiveNotFound != 3 || def.MaxResendCount != 1 {
		t.Fatalf("DefaultPollPolicy = %+v", def)
	}
	if got := (PollPolicy{}).normalized(); got != (PollPolicy{
		InitialPollDelay: 600 * time.Millisecond, MaxPollDelay: 2400 * time.Millisecond,
		MaxConsecutiveNotFound: 3, MaxResendCount: 0,
	}) {
		t.Fatalf("zero normalized = %+v", got)
	}
	if got := (PollPolicy{MaxResendCount: -2}).normalized(); got.MaxResendCount != 0 {
		t.Fatalf("negative resend normalized = %+v", got)
	}
	custom := PollPolicy{InitialPollDelay: time.Second, MaxPollDelay: time.Minute, MaxConsecutiveNotFound: 9, MaxResendCount: 3}
	if got := custom.normalized(); got != custom {
		t.Fatalf("custom normalized = %+v, want %+v", got, custom)
	}
	transient := map[int]bool{408: true, 502: true, 503: true, 504: true, 200: false, 400: false, 404: false, 500: false}
	for code, want := range transient {
		if got := isTransientPollStatus(code); got != want {
			t.Errorf("isTransientPollStatus(%d) = %v, want %v", code, got, want)
		}
	}
}

func checkEnhancedHTTPErrors(t *testing.T) {
	cases := []struct {
		status int
		want   string
	}{
		{401, "Core 任务请求失败 HTTP 401，请检查连接凭据和权限"},
		{403, "Core 任务请求失败 HTTP 403，请检查连接凭据和权限"},
		{404, "Core 任务请求失败 HTTP 404，任务不存在或已过期，请重新发起"},
		{410, "Core 任务请求失败 HTTP 410，任务不存在或已过期，请重新发起"},
		{408, "Core 托管请求失败 HTTP 408"},
		{425, "Core 托管请求失败 HTTP 425"},
		{429, "Core 托管请求失败 HTTP 429"},
		{400, "Core 任务请求失败 HTTP 400，请检查请求配置"},
		{418, "Core 任务请求失败 HTTP 418，请检查请求配置"},
		{500, "Core 托管请求失败 HTTP 500"},
	}
	for _, tc := range cases {
		if got := ClassifyEnhancedHTTPError(tc.status); got != tc.want {
			t.Errorf("ClassifyEnhancedHTTPError(%d) = %q, want %q", tc.status, got, tc.want)
		}
	}
}

func checkValidAttemptID(t *testing.T) {
	cases := []struct {
		id   string
		want bool
	}{
		{"abc_123-XYZ", true},
		{strings.Repeat("a", 160), true},
		{strings.Repeat("a", 161), false},
		{"", false},
		{"a b", false},
		{"a/b", false},
		{"a.b", false},
		{"中文", false},
	}
	for _, tc := range cases {
		if got := validAttemptID(tc.id); got != tc.want {
			t.Errorf("validAttemptID(%q) = %v, want %v", tc.id, got, tc.want)
		}
	}
}

func checkDeviceToken(t *testing.T) {
	if MinDeviceTokenLen != 32 {
		t.Fatalf("MinDeviceTokenLen = %d, want 32", MinDeviceTokenLen)
	}
	first, err := GenerateDeviceToken()
	if err != nil {
		t.Fatalf("GenerateDeviceToken error = %v", err)
	}
	second, err := GenerateDeviceToken()
	if err != nil {
		t.Fatalf("GenerateDeviceToken second error = %v", err)
	}
	if len(first) != 48 || first == second {
		t.Fatalf("tokens = %q, %q", first, second)
	}
	if _, err := hex.DecodeString(first); err != nil {
		t.Fatalf("token is not hex: %v", err)
	}
}

func TestBaselineExtractCompletionText(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"empty", ``, ""},
		{"whitespace", "  \n", ""},
		{"null", `null`, ""},
		{"bare string", `"hello"`, "hello"},
		{"delta content", `{"choices":[{"delta":{"content":"dc"}}]}`, "dc"},
		{"delta text", `{"choices":[{"delta":{"text":"dt"}}]}`, "dt"},
		{"delta output text", `{"choices":[{"delta":{"output_text":"do"}}]}`, "do"},
		{"message content", `{"choices":[{"message":{"content":"mc"}}]}`, "mc"},
		{"message text", `{"choices":[{"message":{"text":"mt"}}]}`, "mt"},
		{"response text", `{"response":{"text":"rt"}}`, "rt"},
		{"response output text", `{"response":{"output_text":"ro"}}`, "ro"},
		{"top output text", `{"output_text":"ot"}`, "ot"},
		{"top output string", `{"output":"plain"}`, "plain"},
		{"output array skips reasoning", `{"output":[{"type":"analysis","text":"skip"},{"type":"message","text":"keep"}]}`, "keep"},
		{"response output array parts", `{"response":{"output":[{"type":"reasoning","text":"skip"},{"type":"message","content":[{"type":"output_text","text":"part"}]}]}}`, "part"},
		{"output array concat", `{"output":[{"type":"message","text":"a"},{"type":"message","content":"b"}]}`, "ab"},
		{"nested json string", `"{\"choices\":[{\"message\":{\"content\":\"inner\"}}]}"`, "inner"},
		{"empty choices", `{"choices":[]}`, ""},
		{"invalid json", `{bad`, ""},
		{"non-string scalar", `42`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractCompletionText(json.RawMessage(tc.raw)); got != tc.want {
				t.Fatalf("ExtractCompletionText(%s) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestBaselineJobAndSizeHelpers(t *testing.T) {
	binding := &models.DistillationJobBinding{ProjectKey: "p", VersionKey: "v", SelectionHash: "s", BaselineHash: "b"}
	if cloneJobBinding(nil) != nil {
		t.Fatalf("cloneJobBinding(nil) != nil")
	}
	cloned := cloneJobBinding(binding)
	if cloned == binding || *cloned != *binding {
		t.Fatalf("cloneJobBinding = %+v, want copy of %+v", cloned, binding)
	}
	cloned.ProjectKey = "mutated"
	if binding.ProjectKey != "p" {
		t.Fatalf("cloneJobBinding aliased original")
	}

	bindingCases := []struct {
		name string
		b    *models.DistillationJobBinding
		want bool
	}{
		{"nil", nil, true},
		{"zero", &models.DistillationJobBinding{}, false},
		{"whitespace", &models.DistillationJobBinding{ProjectKey: " ", VersionKey: "v", SelectionHash: "s", BaselineHash: "b"}, false},
		{"complete", binding, true},
	}
	for _, tc := range bindingCases {
		if got := validJobBinding(tc.b); got != tc.want {
			t.Errorf("validJobBinding(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}

	base := models.CreateJobRequest{SourceID: "s", ClientRequestID: "c", Mode: "m", ModelID: "x", WorkspaceProtocol: "p", Binding: binding}
	conflictCases := []struct {
		name string
		a, b models.CreateJobRequest
		want bool
	}{
		{"zero equal", models.CreateJobRequest{}, models.CreateJobRequest{}, false},
		{"equal with binding", base, base, false},
		{"different source", base, models.CreateJobRequest{SourceID: "other", ClientRequestID: "c", Mode: "m", ModelID: "x", WorkspaceProtocol: "p", Binding: binding}, true},
		{"different mode", base, models.CreateJobRequest{SourceID: "s", ClientRequestID: "c", Mode: "other", ModelID: "x", WorkspaceProtocol: "p", Binding: binding}, true},
		{"different model", base, models.CreateJobRequest{SourceID: "s", ClientRequestID: "c", Mode: "m", ModelID: "other", WorkspaceProtocol: "p", Binding: binding}, true},
		{"one binding missing", base, models.CreateJobRequest{SourceID: "s", ClientRequestID: "c", Mode: "m", ModelID: "x", WorkspaceProtocol: "p"}, true},
		{"different binding", base, models.CreateJobRequest{SourceID: "s", ClientRequestID: "c", Mode: "m", ModelID: "x", WorkspaceProtocol: "p", Binding: &models.DistillationJobBinding{ProjectKey: "other"}}, true},
	}
	for _, tc := range conflictCases {
		if got := jobRequestsConflict(tc.a, tc.b); got != tc.want {
			t.Errorf("jobRequestsConflict(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}

	if got := stringSliceBytes(nil); got != 0 {
		t.Fatalf("stringSliceBytes(nil) = %d", got)
	}
	if got := stringSliceBytes([]string{"a", "bc"}); got != 3 {
		t.Fatalf("stringSliceBytes = %d, want 3", got)
	}

	if got := patchStorageSize(models.VerifiedPatch{}); got != 192 {
		t.Fatalf("patchStorageSize(zero) = %d, want 192", got)
	}
	sized := models.VerifiedPatch{
		SchemaVersion:  "v1",
		SourceID:       "s",
		BaselineSHA256: "abc",
		Cursor:         models.DistillationCursor{PrefixHash: "p", PromptHash: "q"},
		Characters: []models.CharacterPatch{{
			ID: "i", Name: "n", Aliases: []string{"ab"}, EvidenceIDs: []string{"xyz"},
		}},
	}
	if got := patchStorageSize(sized); got != 367 {
		t.Fatalf("patchStorageSize(sized) = %d, want 367", got)
	}
	imitation := models.VerifiedPatch{Imitation: &models.ImitationPatch{
		TemplateAppend: "tt",
		Sections:       []models.ImitationSection{{Key: "k", Title: "T", Content: "C", EvidenceIDs: []string{"e"}}},
	}}
	if got := patchStorageSize(imitation); got != 326 {
		t.Fatalf("patchStorageSize(imitation) = %d, want 326", got)
	}
}

func TestBaselineTranslationAndWebSocketHelpers(t *testing.T) {
	checkTranslationRequestValidation(t)
	checkLowerHex64(t)
	checkWebSocketUpgrade(t)
}

func checkTranslationRequestValidation(t *testing.T) {
	t.Helper()
	hexID := strings.Repeat("a", 64)
	validChunks := []string{"a", "b"}
	validReqs := []struct {
		name string
		req  TranslationTaskRequest
	}{
		{"minimal", TranslationTaskRequest{ClientID: hexID}},
		{"with chunks", TranslationTaskRequest{ClientID: hexID, StartIndex: 5, Chunks: validChunks}},
		{"max start index no chunks", TranslationTaskRequest{ClientID: hexID, StartIndex: math.MaxInt}},
	}
	for _, tc := range validReqs {
		if err := validateTranslationRequest(tc.req); err != nil {
			t.Errorf("validateTranslationRequest(%s) error = %v", tc.name, err)
		}
	}
	invalidReqs := []struct {
		name string
		req  TranslationTaskRequest
	}{
		{"empty client", TranslationTaskRequest{}},
		{"short client", TranslationTaskRequest{ClientID: strings.Repeat("a", 63)}},
		{"negative start", TranslationTaskRequest{ClientID: hexID, StartIndex: -1}},
		{"overflow", TranslationTaskRequest{ClientID: hexID, StartIndex: math.MaxInt, Chunks: []string{"a"}}},
	}
	for _, tc := range invalidReqs {
		if err := validateTranslationRequest(tc.req); err == nil {
			t.Errorf("validateTranslationRequest(%s) returned nil error", tc.name)
		}
	}
}

func checkLowerHex64(t *testing.T) {
	t.Helper()
	hexID := strings.Repeat("a", 64)
	hexCases := []struct {
		in   string
		want bool
	}{
		{hexID, true},
		{strings.Repeat("0123456789abcdef", 4), true},
		{strings.Repeat("A", 64), false},
		{strings.Repeat("a", 63), false},
		{strings.Repeat("a", 65), false},
		{strings.Repeat("g", 64), false},
		{"", false},
	}
	for _, tc := range hexCases {
		if got := isLowerHex64(tc.in); got != tc.want {
			t.Errorf("isLowerHex64(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func checkWebSocketUpgrade(t *testing.T) {
	t.Helper()
	if got := computeWebSocketAccept("dGhlIHNhbXBsZSBub25jZQ=="); got != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatalf("computeWebSocketAccept = %q", got)
	}
	upgradeCases := []struct {
		name    string
		upgrade string
		key     string
		want    bool
	}{
		{"valid", "websocket", "key", true},
		{"case insensitive and spaced", " WebSocket ", "key", true},
		{"missing key", "websocket", "", false},
		{"other upgrade", "h2c", "key", false},
		{"empty", "", "", false},
	}
	for _, tc := range upgradeCases {
		req := httptest.NewRequest(http.MethodGet, "/v1/events", nil)
		if tc.upgrade != "" {
			req.Header.Set("Upgrade", tc.upgrade)
		}
		if tc.key != "" {
			req.Header.Set("Sec-WebSocket-Key", tc.key)
		}
		if got := isWebSocketUpgrade(req); got != tc.want {
			t.Errorf("isWebSocketUpgrade(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestBaselineJSONResponses(t *testing.T) {
	t.Run("decodeJSONBody", checkDecodeJSONBody)
	t.Run("writeJSON", checkWriteJSON)
	t.Run("writeJSONError", checkWriteJSONError)
}

func checkDecodeJSONBody(t *testing.T) {
	var out struct {
		Name string `json:"name"`
	}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"x"}`))
	if !decodeJSONBody(recorder, req, &out) || out.Name != "x" {
		t.Fatalf("decodeJSONBody valid = %+v", out)
	}
	recorder = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{bad`))
	if decodeJSONBody(recorder, req, &out) {
		t.Fatalf("decodeJSONBody accepted invalid JSON")
	}
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"error":"bad_request"`) {
		t.Fatalf("invalid JSON response code=%d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
	if decodeJSONBody(recorder, req, &out) || recorder.Code != http.StatusBadRequest {
		t.Fatalf("decodeJSONBody accepted empty body")
	}
}

func checkWriteJSON(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeJSON(recorder, http.StatusCreated, map[string]bool{"ok": true})
	if recorder.Code != http.StatusCreated || recorder.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("code=%d headers=%v", recorder.Code, recorder.Header())
	}
	var body map[string]bool
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || !body["ok"] {
		t.Fatalf("body = %s, err = %v", recorder.Body.String(), err)
	}
}

func checkWriteJSONError(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeJSONError(recorder, http.StatusNotFound, "not_found", "missing")
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if recorder.Code != http.StatusNotFound || body["error"] != "not_found" ||
		body["message"] != "missing" || body["detail"] != "missing" {
		t.Fatalf("response = %+v body=%v", recorder.Code, body)
	}
}

func TestBaselineJSONResponseGolden(t *testing.T) {
	type goldenResponse struct {
		OK    bool     `json:"ok"`
		Items []string `json:"items"`
	}
	cases := []struct {
		name  string
		file  string
		write func(*httptest.ResponseRecorder)
	}{
		{
			name: "writeJSON",
			file: "write_json.golden.json",
			write: func(recorder *httptest.ResponseRecorder) {
				writeJSON(recorder, http.StatusCreated, goldenResponse{
					OK:    true,
					Items: []string{"alpha", "beta"},
				})
			},
		},
		{
			name: "writeJSONError",
			file: "write_json_error.golden.json",
			write: func(recorder *httptest.ResponseRecorder) {
				writeJSONError(recorder, http.StatusNotFound, "not_found", "missing")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			tc.write(recorder)
			want, err := os.ReadFile(filepath.Join("testdata", tc.file))
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}
			if got := recorder.Body.String(); got != string(want) {
				t.Fatalf("golden %s mismatch:\n got: %s\nwant: %s", tc.file, got, want)
			}
		})
	}
}

type baselineEnhancedCall struct {
	role      models.ModelRole
	attemptID string
	prompt    string
}

type baselineEnhancedCaller struct {
	calls []baselineEnhancedCall
}

func (c *baselineEnhancedCaller) Call(
	_ context.Context,
	role models.ModelRole,
	messages []models.LLMMessage,
	attemptID string,
) (string, error) {
	var prompt strings.Builder
	for _, message := range messages {
		prompt.WriteString(message.Content)
	}
	c.calls = append(c.calls, baselineEnhancedCall{role: role, attemptID: attemptID, prompt: prompt.String()})
	if strings.HasPrefix(attemptID, "scene-draft-") {
		return "初稿正文。", nil
	}
	if role == models.ModelRoleStyleEdit {
		return "[]", nil
	}
	return "ready", nil
}

func baselineEnhancedJobRequest() EnhancedJobRequest {
	return EnhancedJobRequest{
		ClientRequestID:   "request-1",
		ProjectID:         "project-1",
		Mode:              "creative",
		UserPrompt:        "写作需求样例",
		ManuscriptBody:    "正文尾段样例",
		GlobalPersona:     "全局设定样例",
		Relationships:     "人物关系样例",
		CurrentState:      "当前状态样例",
		PlotSummary:       "剧情梗概样例",
		ImitationTemplate: "仿写模板样例",
		BookWorldbooks: []EnhancedWorldbookItem{
			{Title: "世界观", Content: "世界内容"},
			{Content: "无标题内容"},
		},
		CharactersSummary: "人物摘要样例",
		UniverseSkills:    [][]string{{"宇宙技能A"}, {" ", "宇宙技能B"}},
		GlobalSkills:      [][]string{{"全局技能A"}, {"全局技能B"}},
		StyleSkill:        &EnhancedStyleSkill{Summary: "风格摘要", SkillPrompt: "风格提示"},
		CorpusReferences:  [][]string{{"语料A"}, {"语料B"}},
		AIFlavorRules:     []string{"少用套话"},
		ForbiddenWords:    []string{"禁词A"},
		AIReviewEnabled:   true,
		MaxOutputTokens:   4096,
		WritingModel:      "model-writing",
		RerunMessageID:    "rerun-1",
		MentionedNPCs:     []string{" 陆明 ", " ", "苏晚"},
		MentionText:       "陆明和苏晚",
	}
}

func TestBaselineEnhancedRunnerMapping(t *testing.T) {
	checkEnhancedRunnerMapping(t)
	checkEnhancedRunnerNilCaller(t)
	checkEnhancedRunnerNilStepCallback(t)
}

func checkEnhancedRunnerMapping(t *testing.T) {
	caller := &baselineEnhancedCaller{}
	var observed [][]EnhancedStep
	runner := NewEnhancedRunnerFromCaller(caller)
	job, err := runner(t.Context(), baselineEnhancedJobRequest(), func(steps []EnhancedStep) {
		observed = append(observed, steps)
	})
	if err != nil {
		t.Fatalf("runner error: %v", err)
	}
	assertBaselineEnhancedJob(t, job)
	assertBaselineEnhancedPrompts(t, caller.calls)
	assertBaselineEnhancedSteps(t, observed)
}

func assertBaselineEnhancedJob(t *testing.T, job EnhancedJob) {
	t.Helper()
	if job.FinalText != "初稿正文。" || job.AdoptedRevision ||
		job.WritingModel != "model-writing" || job.RerunMessageID != "rerun-1" {
		t.Fatalf("job = %+v", job)
	}
	if len(job.Steps) != 7 {
		t.Fatalf("steps = %+v", job.Steps)
	}
	wantIDs := []string{"lookup", "plan", "npc0", "npc1", "draft", "revise", "vote"}
	for i, id := range wantIDs {
		if job.Steps[i].ID != id {
			t.Fatalf("step[%d] = %+v, want id %q", i, job.Steps[i], id)
		}
	}
	for _, step := range job.Steps {
		if step.Status != "DONE" {
			t.Fatalf("final step = %+v, want DONE", step)
		}
	}
}

func assertBaselineEnhancedPrompts(t *testing.T, calls []baselineEnhancedCall) {
	t.Helper()
	var combined strings.Builder
	draftCalls := 0
	for _, call := range calls {
		combined.WriteString(call.prompt)
		combined.WriteByte('\n')
		if strings.HasPrefix(call.attemptID, "scene-draft-") {
			draftCalls++
		}
	}
	if draftCalls != 1 {
		t.Fatalf("draft calls = %d, want 1", draftCalls)
	}
	prompts := combined.String()
	for _, fragment := range []string{
		"写作需求样例", "正文尾段样例", "全局设定样例", "人物关系样例",
		"当前状态样例", "剧情梗概样例", "仿写模板样例", "世界观: 世界内容",
		"无标题内容", "人物摘要样例", "宇宙技能A\n\n宇宙技能B",
		"全局技能A\n\n全局技能B", "风格摘要\n风格提示", "语料A\n\n语料B",
		"陆明", "苏晚", "【模式：发散创作】", "少用套话", "禁词A",
	} {
		if !strings.Contains(prompts, fragment) {
			t.Fatalf("prompts missing %q", fragment)
		}
	}
}

func assertBaselineEnhancedSteps(t *testing.T, observed [][]EnhancedStep) {
	t.Helper()
	if len(observed) == 0 {
		t.Fatal("onStep was never called")
	}
	allowed := map[string]bool{"PENDING": true, "RUNNING": true, "DONE": true, "SKIPPED": true}
	sawDone := false
	for _, steps := range observed {
		for _, step := range steps {
			if !allowed[step.Status] {
				t.Fatalf("unnormalized step status: %+v", step)
			}
			if step.Status == "DONE" {
				sawDone = true
			}
		}
	}
	if !sawDone {
		t.Fatal("onStep never reported DONE")
	}
}

func checkEnhancedRunnerNilCaller(t *testing.T) {
	job, err := NewEnhancedRunnerFromCaller(nil)(t.Context(), EnhancedJobRequest{}, nil)
	if err == nil || !strings.Contains(err.Error(), "增强写作缺少模型调用器") {
		t.Fatalf("nil caller error = %v", err)
	}
	if job.Steps == nil || len(job.Steps) != 0 {
		t.Fatalf("nil caller steps = %#v, want non-nil empty", job.Steps)
	}
}

func checkEnhancedRunnerNilStepCallback(t *testing.T) {
	job, err := NewEnhancedRunnerFromCaller(&baselineEnhancedCaller{})(
		t.Context(), baselineEnhancedJobRequest(), nil,
	)
	if err != nil || job.FinalText != "初稿正文。" {
		t.Fatalf("nil onStep job = %+v, err = %v", job, err)
	}
}

var _ enhance.Caller = (*baselineEnhancedCaller)(nil)
