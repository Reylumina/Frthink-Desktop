package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func newBaselineStore(t *testing.T) *Store {
	t.Helper()
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return st
}

func TestBaselineSaveBodyWindowRejectsInvalidParameters(t *testing.T) {
	st := newBaselineStore(t)
	parameterCases := []struct {
		name        string
		startPage   int
		windowStart int
		prefixRunes int
	}{
		{"negative start page", -1, 0, 0},
		{"negative window start", 0, -1, 0},
		{"negative prefix count", 0, 0, -1},
	}
	for _, tc := range parameterCases {
		_, err := st.SaveBodyWindow("project", "text", tc.startPage, tc.windowStart, tc.prefixRunes, nil)
		if err == nil {
			t.Errorf("%s: SaveBodyWindow returned nil error", tc.name)
		}
	}
	projectIDCases := []struct{ name, projectID string }{
		{"empty", ""},
		{"dot", "."},
		{"parent", ".."},
		{"slash", "a/b"},
		{"backslash", `a\b`},
	}
	for _, tc := range projectIDCases {
		meta, err := st.SaveBodyWindow(tc.projectID, "text", 0, 0, 0, nil)
		if err == nil || meta != nil {
			t.Errorf("%s: SaveBodyWindow = %+v, %v", tc.name, meta, err)
		}
		if st.HasBodyPages(tc.projectID) {
			t.Errorf("%s: invalid project id wrote pages", tc.name)
		}
	}
}

func TestBaselineSaveBodyWindowEmptyText(t *testing.T) {
	st := newBaselineStore(t)
	if err := st.SaveBody("project", "", nil); err != nil {
		t.Fatalf("SaveBody empty: %v", err)
	}
	meta, err := st.LoadBodyMeta("project")
	if err != nil || meta == nil {
		t.Fatalf("LoadBodyMeta = %+v, %v", meta, err)
	}
	if meta.PageCount != 0 || meta.UTF16Length != 0 || meta.CharacterCount != 0 {
		t.Fatalf("empty meta = %+v", meta)
	}
	if len(meta.PageStarts) != 0 || len(meta.PageHashes) != 0 {
		t.Fatalf("empty meta offsets = %v %v", meta.PageStarts, meta.PageHashes)
	}
	text, exists, err := st.LoadBody("project")
	if err != nil || !exists || text != "" {
		t.Fatalf("LoadBody empty = %q, %v, %v", text, exists, err)
	}
}

func TestBaselineSaveBodyWindowPaginatesAndReloads(t *testing.T) {
	st := newBaselineStore(t)
	tail := "😀end"
	text := strings.Repeat("a", BodyPageSize) + tail
	if err := st.SaveBody("project", text, nil); err != nil {
		t.Fatalf("SaveBody: %v", err)
	}
	meta, err := st.LoadBodyMeta("project")
	if err != nil || meta == nil {
		t.Fatalf("LoadBodyMeta = %+v, %v", meta, err)
	}
	assertBaselinePagedMeta(t, meta, tail)
	assertBaselinePagedLoads(t, st, text, tail)
	assertBaselinePagedShrink(t, st)
}

func assertBaselinePagedMeta(t *testing.T, meta *BodyMeta, tail string) {
	t.Helper()
	if meta.PageCount != 2 || meta.PageSize != BodyPageSize {
		t.Fatalf("meta page count/size = %d/%d", meta.PageCount, meta.PageSize)
	}
	if meta.UTF16Length != BodyPageSize+5 || meta.CharacterCount != BodyPageSize+4 {
		t.Fatalf("meta lengths = %d/%d", meta.UTF16Length, meta.CharacterCount)
	}
	if len(meta.PageStarts) != 2 || meta.PageStarts[0] != 0 || meta.PageStarts[1] != BodyPageSize {
		t.Fatalf("PageStarts = %v", meta.PageStarts)
	}
	if len(meta.PageHashes) != 2 || meta.PageHashes[0] != bodyPageHash(strings.Repeat("a", BodyPageSize)) {
		t.Fatalf("PageHashes = %v", meta.PageHashes)
	}
	if meta.PageHashes[1] != bodyPageHash(tail) {
		t.Fatalf("PageHashes[1] = %q", meta.PageHashes[1])
	}
}

func assertBaselinePagedLoads(t *testing.T, st *Store, text, tail string) {
	t.Helper()
	pages, err := st.LoadBodyPages("project", 0, 2)
	if err != nil || len(pages) != 2 || pages[1] != tail {
		t.Fatalf("LoadBodyPages = %q, %v", pages, err)
	}
	loaded, exists, err := st.LoadBody("project")
	if err != nil || !exists || loaded != text {
		t.Fatalf("LoadBody = len %d, %v, %v", len(loaded), exists, err)
	}
	ranged, err := st.LoadBodyRange("project", 1, 2)
	if err != nil || ranged != tail {
		t.Fatalf("LoadBodyRange = %q, %v", ranged, err)
	}
}

func assertBaselinePagedShrink(t *testing.T, st *Store) {
	t.Helper()
	if err := st.SaveBody("project", "", nil); err != nil {
		t.Fatalf("SaveBody shrink: %v", err)
	}
	if st.HasBodyPages("project") {
		t.Fatalf("empty SaveBody left obsolete pages behind")
	}
}

func TestBaselineSaveBodyWindowKeepsPrefixAndMergesChapters(t *testing.T) {
	st := newBaselineStore(t)
	prefix := strings.Repeat("a", BodyPageSize)
	text := strings.Repeat("a", BodyPageSize) + strings.Repeat("b", BodyPageSize) + strings.Repeat("c", BodyPageSize)
	oldChapters := []models.Chapter{
		{ID: "keep0", Title: "零", Location: 0},
		{ID: "keep100", Title: "一百", Location: 100},
		{ID: "drop", Title: "窗口内旧章", Location: BodyPageSize},
	}
	if err := st.SaveBody("project", text, oldChapters); err != nil {
		t.Fatalf("SaveBody: %v", err)
	}
	oldMeta, err := st.LoadBodyMeta("project")
	if err != nil || oldMeta == nil {
		t.Fatalf("LoadBodyMeta = %+v, %v", oldMeta, err)
	}
	windowText := strings.Repeat("x", BodyPageSize) + "y"
	newChapters := []models.Chapter{
		{ID: "new0", Title: "新零", Location: 0},
		{ID: "new1", Title: "新一", Location: 1},
	}
	meta, err := st.SaveBodyWindow("project", windowText, 1, BodyPageSize, BodyPageSize, newChapters)
	if err != nil || meta == nil {
		t.Fatalf("SaveBodyWindow = %+v, %v", meta, err)
	}
	assertBaselineWindowMeta(t, meta, oldMeta)
	assertBaselineWindowChapters(t, meta.Chapters)
	loaded, exists, err := st.LoadBody("project")
	if err != nil || !exists || loaded != prefix+windowText {
		t.Fatalf("LoadBody = len %d, %v, %v", len(loaded), exists, err)
	}
}

func assertBaselineWindowMeta(t *testing.T, meta, oldMeta *BodyMeta) {
	t.Helper()
	if meta.PageCount != 3 || meta.UTF16Length != 2*BodyPageSize+1 {
		t.Fatalf("window meta = %+v", meta)
	}
	if meta.CharacterCount != BodyPageSize+BodyPageSize+1 {
		t.Fatalf("window character count = %d", meta.CharacterCount)
	}
	if len(meta.PageStarts) != 3 || meta.PageStarts[0] != 0 ||
		meta.PageStarts[1] != BodyPageSize || meta.PageStarts[2] != 2*BodyPageSize {
		t.Fatalf("window PageStarts = %v", meta.PageStarts)
	}
	if len(meta.PageHashes) != 3 || meta.PageHashes[0] != oldMeta.PageHashes[0] {
		t.Fatalf("window PageHashes = %v", meta.PageHashes)
	}
	if meta.PageHashes[1] != bodyPageHash(strings.Repeat("x", BodyPageSize)) {
		t.Fatalf("window PageHashes[1] = %q", meta.PageHashes[1])
	}
}

func assertBaselineWindowChapters(t *testing.T, chapters []models.Chapter) {
	t.Helper()
	wantChapters := []models.Chapter{
		{ID: "keep0", Title: "零", Location: 0},
		{ID: "keep100", Title: "一百", Location: 100},
		{ID: "new0", Title: "新零", Location: BodyPageSize},
		{ID: "new1", Title: "新一", Location: BodyPageSize + 1},
	}
	if len(chapters) != len(wantChapters) {
		t.Fatalf("chapters = %+v", chapters)
	}
	for i := range wantChapters {
		if chapters[i] != wantChapters[i] {
			t.Fatalf("chapter %d = %+v, want %+v", i, chapters[i], wantChapters[i])
		}
	}
}

func TestBaselineSaveBodyWindowRemovesObsoletePages(t *testing.T) {
	st := newBaselineStore(t)
	text := strings.Repeat("a", BodyPageSize) + strings.Repeat("b", BodyPageSize) + strings.Repeat("c", BodyPageSize)
	if err := st.SaveBody("project", text, nil); err != nil {
		t.Fatalf("SaveBody: %v", err)
	}
	windowText := strings.Repeat("z", BodyPageSize)
	meta, err := st.SaveBodyWindow("project", windowText, 1, BodyPageSize, BodyPageSize, nil)
	if err != nil || meta == nil {
		t.Fatalf("SaveBodyWindow = %+v, %v", meta, err)
	}
	if meta.PageCount != 2 {
		t.Fatalf("PageCount = %d", meta.PageCount)
	}
	obsoletePath, err := st.bodyPagePath("project", 2)
	if err != nil {
		t.Fatalf("bodyPagePath: %v", err)
	}
	if _, err := os.Stat(obsoletePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("obsolete page 2 still present: %v", err)
	}
	loaded, exists, err := st.LoadBody("project")
	if err != nil || !exists || loaded != strings.Repeat("a", BodyPageSize)+windowText {
		t.Fatalf("LoadBody = len %d, %v, %v", len(loaded), exists, err)
	}
}

func TestBaselineSaveBodyWindowSkipsUnchangedPage(t *testing.T) {
	st := newBaselineStore(t)
	text := strings.Repeat("a", BodyPageSize) + "second"
	if err := st.SaveBody("project", text, nil); err != nil {
		t.Fatalf("SaveBody: %v", err)
	}
	pagePath, err := st.bodyPagePath("project", 1)
	if err != nil {
		t.Fatalf("bodyPagePath: %v", err)
	}
	if err := os.WriteFile(pagePath, []byte("tampered"), 0o644); err != nil {
		t.Fatalf("tamper page: %v", err)
	}
	meta, err := st.SaveBodyWindow("project", "second", 1, BodyPageSize, BodyPageSize, nil)
	if err != nil || meta == nil {
		t.Fatalf("SaveBodyWindow = %+v, %v", meta, err)
	}
	if _, err := st.LoadBodyRange("project", 1, 2); !errors.Is(err, ErrCorrupted) {
		t.Fatalf("LoadBodyRange error = %v, want ErrCorrupted", err)
	}
}

func TestBaselineSaveBodyWindowLegacyUnhashedPrefix(t *testing.T) {
	st := newBaselineStore(t)
	text := strings.Repeat("a", BodyPageSize) + "old"
	if err := st.SaveBody("project", text, nil); err != nil {
		t.Fatalf("SaveBody: %v", err)
	}
	meta, err := st.LoadBodyMeta("project")
	if err != nil || meta == nil {
		t.Fatalf("LoadBodyMeta = %+v, %v", meta, err)
	}
	meta.PageHashes = nil
	metaPath, err := st.bodyMetaPath("project")
	if err != nil {
		t.Fatalf("bodyMetaPath: %v", err)
	}
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal legacy meta: %v", err)
	}
	if err := st.writeEncryptedFile(metaPath, data); err != nil {
		t.Fatalf("write legacy meta: %v", err)
	}
	windowText := "new"
	updated, err := st.SaveBodyWindow("project", windowText, 1, BodyPageSize, BodyPageSize, nil)
	if err != nil || updated == nil {
		t.Fatalf("SaveBodyWindow = %+v, %v", updated, err)
	}
	if len(updated.PageHashes) != 0 {
		t.Fatalf("legacy window introduced hashes: %v", updated.PageHashes)
	}
	loaded, exists, err := st.LoadBody("project")
	if err != nil || !exists || loaded != strings.Repeat("a", BodyPageSize)+windowText {
		t.Fatalf("LoadBody legacy = len %d, %v, %v", len(loaded), exists, err)
	}
}

func TestBaselineSaveBodyWindowRejectsCorruptedMeta(t *testing.T) {
	st := newBaselineStore(t)
	metaPath, err := st.bodyMetaPath("project")
	if err != nil {
		t.Fatalf("bodyMetaPath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(metaPath), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(metaPath, []byte("{"), 0o644); err != nil {
		t.Fatalf("write meta: %v", err)
	}
	if _, err := st.SaveBodyWindow("project", "text", 0, 0, 0, nil); !errors.Is(err, ErrCorrupted) {
		t.Fatalf("SaveBodyWindow error = %v, want ErrCorrupted", err)
	}
}
