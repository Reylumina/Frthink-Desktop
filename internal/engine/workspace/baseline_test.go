package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func newBaselineWorkspace(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	return New(st), st
}

func TestBaselineContinuationAnchors(t *testing.T) {
	prefixes := []struct {
		text  string
		units int
		want  string
	}{
		{"", 3, ""},
		{"abc", 0, ""},
		{"abc", -2, ""},
		{"abc", 2, "ab"},
		{"abc", 99, "abc"},
		{"中文测试", 2, "中文"},
		{"a😀b", 2, "a"},
		{"a😀b", 3, "a😀"},
		{"a😀b", 4, "a😀b"},
	}
	for _, tc := range prefixes {
		if got := UTF16Prefix(tc.text, tc.units); got != tc.want {
			t.Errorf("UTF16Prefix(%q,%d) = %q, want %q", tc.text, tc.units, got, tc.want)
		}
	}

	offsets := []struct {
		text  string
		units int
		want  int
	}{
		{"", 0, 0},
		{"abc", -1, 0},
		{"abc", 0, 0},
		{"abc", 2, 2},
		{"abc", 99, 3},
		{"a😀b", 1, 1},
		{"a😀b", 2, 1},
		{"a😀b", 3, 2},
		{"a😀b", 4, 3},
		{"a😀b", 99, 3},
	}
	for _, tc := range offsets {
		if got := RuneOffsetForUTF16(tc.text, tc.units); got != tc.want {
			t.Errorf("RuneOffsetForUTF16(%q,%d) = %d, want %d", tc.text, tc.units, got, tc.want)
		}
	}

	anchors := []struct {
		visible   string
		start     int
		anchor    int
		wantRune  int
		wantShown bool
	}{
		{"abcdef", 10, 10, 0, true},
		{"abcdef", 10, 13, 3, true},
		{"abcdef", 10, 16, 6, true},
		{"abcdef", 10, 9, 0, false},
		{"abcdef", 10, 17, 0, false},
		{"", 0, 0, 0, true},
		{"", 0, 1, 0, false},
		{"😀b", 0, 1, 0, true},
		{"😀b", 0, 2, 1, true},
		{"😀b", 0, 3, 2, true},
	}
	for _, tc := range anchors {
		runeOffset, visible := ResolveContinuationAnchor(tc.visible, tc.start, tc.anchor)
		if runeOffset != tc.wantRune || visible != tc.wantShown {
			t.Errorf("ResolveContinuationAnchor(%q,%d,%d) = (%d,%v), want (%d,%v)",
				tc.visible, tc.start, tc.anchor, runeOffset, visible, tc.wantRune, tc.wantShown)
		}
	}

	emptySum := sha256.Sum256(nil)
	if got := AnchorPrefixHash(""); got != hex.EncodeToString(emptySum[:]) {
		t.Fatalf("AnchorPrefixHash(empty) = %q", got)
	}
	abcSum := sha256.Sum256([]byte("abc"))
	if got := AnchorPrefixHash("abc"); got != hex.EncodeToString(abcSum[:]) || len(got) != 64 {
		t.Fatalf("AnchorPrefixHash(abc) = %q", got)
	}
}

func TestBaselineBodyInlineAndConflict(t *testing.T) {
	inline := []struct {
		pageCount int
		want      bool
	}{
		{-1, true}, {0, true}, {1, true}, {2, true}, {3, false}, {100, false},
	}
	for _, tc := range inline {
		if got := BodyInline(tc.pageCount); got != tc.want {
			t.Errorf("BodyInline(%d) = %v, want %v", tc.pageCount, got, tc.want)
		}
	}

	conflicts := []struct {
		name    string
		current string
		remote  string
		version int
		want    string
	}{
		{"both empty", "", "", 1, ""},
		{"blank current returns remote", "   ", "hello", 2, "hello"},
		{"appends marker on new line", "abc", "x", 1, "abc\n--- 远端同步冲突片段 (v1) ---\nx"},
		{"no double newline when current ends with newline", "abc\n", "x", 1, "abc\n--- 远端同步冲突片段 (v1) ---\nx"},
		{"normalizes remote newlines", "abc", "a\r\nb", 3, "abc\n--- 远端同步冲突片段 (v3) ---\na\nb"},
	}
	for _, tc := range conflicts {
		if got := AppendBodyConflict(tc.current, tc.remote, tc.version); got != tc.want {
			t.Errorf("AppendBodyConflict(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestBaselineBodyWindow(t *testing.T) {
	assertBaselineBodyWindowClone(t)
	assertBaselineBodyWindowLengths(t)
	assertBaselineBodyWindowJoin(t)
}

func assertBaselineBodyWindowClone(t *testing.T) {
	t.Helper()
	if got := (*BodyWindow)(nil).Clone(); !reflect.DeepEqual(got, BodyWindow{}) {
		t.Fatalf("nil Clone = %+v", got)
	}
	original := &BodyWindow{StartPage: 1, PageStarts: []int{0, 10}}
	cloned := original.Clone()
	cloned.PageStarts[0] = 99
	if original.PageStarts[0] != 0 {
		t.Fatalf("Clone aliased PageStarts: %v", original.PageStarts)
	}
	if got := (&BodyWindow{}).Clone(); !reflect.DeepEqual(got, BodyWindow{}) {
		t.Fatalf("zero Clone = %+v", got)
	}
}

func assertBaselineBodyWindowLengths(t *testing.T) {
	t.Helper()
	lengthCases := []struct {
		name  string
		win   *BodyWindow
		index int
		units int
		want  bool
	}{
		{"nil window", nil, 0, 10, false},
		{"negative index", &BodyWindow{StartPage: 2, PageSize: 10}, -1, 10, false},
		{"index at start page", &BodyWindow{StartPage: 2, PageSize: 10}, 2, 10, false},
		{"page size exact", &BodyWindow{StartPage: 2, StartUTF16: 25, PageSize: 10}, 0, 10, true},
		{"legacy page one unit short", &BodyWindow{StartPage: 2, StartUTF16: 25, PageSize: 10}, 0, 9, true},
		{"page size mismatch", &BodyWindow{StartPage: 2, StartUTF16: 25, PageSize: 10}, 0, 8, false},
		{"last prefix page uses utf16 start", &BodyWindow{StartPage: 2, StartUTF16: 25, PageSize: 10}, 1, 15, true},
		{"last prefix page mismatch", &BodyWindow{StartPage: 2, StartUTF16: 25, PageSize: 10}, 1, 14, false},
		{"page starts directory exact", &BodyWindow{StartPage: 2, StartUTF16: 25, PageSize: 10, PageStarts: []int{0, 10, 25, 35}}, 0, 10, true},
		{"page starts directory mismatch", &BodyWindow{StartPage: 2, StartUTF16: 25, PageSize: 10, PageStarts: []int{0, 10, 25, 35}}, 0, 9, false},
		{"page starts last prefix", &BodyWindow{StartPage: 2, StartUTF16: 25, PageSize: 10, PageStarts: []int{0, 10, 25, 35}}, 1, 15, true},
		{"page starts last prefix mismatch", &BodyWindow{StartPage: 2, StartUTF16: 25, PageSize: 10, PageStarts: []int{0, 10, 25, 35}}, 1, 14, false},
		{"default page size fallback", &BodyWindow{StartPage: 1, StartUTF16: BodyPageSize}, 0, BodyPageSize, true},
		{"default page size mismatch", &BodyWindow{StartPage: 1, StartUTF16: BodyPageSize}, 0, BodyPageSize - 1, false},
		{"directory start used for last prefix", &BodyWindow{StartPage: 3, StartUTF16: 30, PageSize: 10, PageStarts: []int{0, 10, 20}}, 2, 10, true},
		{"directory start mismatch", &BodyWindow{StartPage: 3, StartUTF16: 30, PageSize: 10, PageStarts: []int{0, 10, 20}}, 2, 11, false},
	}
	for _, tc := range lengthCases {
		if got := tc.win.PageLengthMatches(tc.index, tc.units); got != tc.want {
			t.Errorf("PageLengthMatches(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func assertBaselineBodyWindowJoin(t *testing.T) {
	t.Helper()
	if got, err := JoinManuscriptPrefix(nil, "p", nil, "tail"); err != nil || got != "tail" {
		t.Fatalf("JoinManuscriptPrefix(nil window) = %q, %v", got, err)
	}
	svc, st := newBaselineWorkspace(t)
	project := models.NewProject("Paged")
	if err := st.SaveProject(project); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	if err := st.SaveBody(project.ID, strings.Repeat("a", 3*BodyPageSize), nil); err != nil {
		t.Fatalf("SaveBody: %v", err)
	}
	meta, err := svc.LoadBodyMeta(project.ID)
	if err != nil || meta == nil {
		t.Fatalf("LoadBodyMeta = %+v, %v", meta, err)
	}
	window := &BodyWindow{
		StartPage: 2, StartUTF16: meta.PageStarts[2],
		PageStarts: meta.PageStarts, PageSize: meta.PageSize,
	}
	got, err := JoinManuscriptPrefix(svc, project.ID, window, "TAIL")
	if err != nil || got != strings.Repeat("a", meta.PageStarts[2])+"TAIL" {
		t.Fatalf("JoinManuscriptPrefix = len %d, err = %v", len(got), err)
	}
	if got, err := JoinManuscriptPrefix(svc, project.ID, &BodyWindow{}, "TAIL"); err != nil || got != "TAIL" {
		t.Fatalf("JoinManuscriptPrefix start page 0 = %q, %v", got, err)
	}
	if _, err := JoinManuscriptPrefix(svc, project.ID, &BodyWindow{StartPage: 2, StartUTF16: meta.PageStarts[2] - 1}, "TAIL"); err == nil {
		t.Fatalf("JoinManuscriptPrefix accepted mismatched UTF16 window")
	}
}

func TestBaselineServiceBasic(t *testing.T) {
	var nilService *Service
	assertBaselineNilServiceAccessors(t, nilService)
	assertBaselineNilServiceErrors(t, nilService)

	svc, st := newBaselineWorkspace(t)
	assertBaselineServiceStorage(t, svc, st)
	assertBaselineServiceTouch(t, svc, st)
	assertBaselineServiceSettings(t, svc)
	assertBaselineServiceConflict(t, svc, st)
}

func assertBaselineNilServiceAccessors(t *testing.T, nilService *Service) {
	t.Helper()
	if nilService.Store() != nil || nilService.Root() != "" {
		t.Fatalf("nil Service accessors = %v, %q", nilService.Store(), nilService.Root())
	}
	if stats, err := nilService.MeasureStorage(); err != nil || stats.Bytes != 0 {
		t.Fatalf("nil MeasureStorage = %+v, %v", stats, err)
	}
}

func assertBaselineNilServiceErrors(t *testing.T, nilService *Service) {
	t.Helper()
	if _, err := nilService.LoadSettings(); err == nil {
		t.Fatalf("nil LoadSettings returned nil error")
	}
	if err := nilService.SaveSettings(models.AppSettings{}); err == nil {
		t.Fatalf("nil SaveSettings returned nil error")
	}
	if err := nilService.SaveSettingsJSON([]byte("{}")); err == nil {
		t.Fatalf("nil SaveSettingsJSON returned nil error")
	}
	if _, err := nilService.LoadRemoteCoreConfig(); err == nil {
		t.Fatalf("nil LoadRemoteCoreConfig returned nil error")
	}
	if err := nilService.SaveRemoteCoreConfig(RemoteCoreConfig{}); err == nil {
		t.Fatalf("nil SaveRemoteCoreConfig returned nil error")
	}
	if err := nilService.MergeStoredBodyConflict("p", "x", 1); err == nil {
		t.Fatalf("nil MergeStoredBodyConflict returned nil error")
	}
	if touched, err := nilService.TouchProject(models.Project{ID: "p"}); err == nil || touched.ID != "p" {
		t.Fatalf("nil TouchProject = %+v, %v", touched, err)
	}
	if New(nil).Store() != nil || New(nil).Root() != "" {
		t.Fatalf("New(nil) accessors not empty")
	}
}

func assertBaselineServiceStorage(t *testing.T, svc *Service, st *store.Store) {
	t.Helper()
	if svc.Store() != st || svc.Root() != st.Root {
		t.Fatalf("service accessors = %p/%q", svc.Store(), svc.Root())
	}
	if stats, err := svc.MeasureStorage(); err != nil || stats.Bytes != 0 {
		t.Fatalf("empty MeasureStorage = %+v, %v", stats, err)
	}
	out := filepath.Join(st.Root, "out.bin")
	if err := svc.WriteBytesAtomic(out, []byte("hello")); err != nil {
		t.Fatalf("WriteBytesAtomic: %v", err)
	}
	if data, err := os.ReadFile(out); err != nil || string(data) != "hello" {
		t.Fatalf("written = %q, %v", data, err)
	}
	if stats, err := svc.MeasureStorage(); err != nil || stats.Bytes != 5 {
		t.Fatalf("MeasureStorage after write = %+v, %v", stats, err)
	}
	failPath := filepath.Join(st.Root, "fail.bin")
	writeErr := errors.New("write failed")
	if err := svc.WriteFileAtomic(failPath, func(io.Writer) error { return writeErr }); !errors.Is(err, writeErr) {
		t.Fatalf("WriteFileAtomic error = %v", err)
	}
	if _, err := os.Stat(failPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed atomic write left target: %v", err)
	}
}

func assertBaselineServiceTouch(t *testing.T, svc *Service, st *store.Store) {
	t.Helper()
	project := models.NewProject("Touch")
	if err := st.SaveProject(project); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	touched, err := svc.TouchProject(project)
	if err != nil || touched.Revision != 1 || touched.ID != project.ID {
		t.Fatalf("TouchProject = %+v, %v", touched, err)
	}
}

func assertBaselineServiceSettings(t *testing.T, svc *Service) {
	t.Helper()
	settings, err := svc.LoadSettings()
	if err != nil || settings.InputBudgetTokens != 131072 || settings.ReservedOutputTokens != 32768 {
		t.Fatalf("default LoadSettings = %+v, %v", settings, err)
	}
	if err := svc.SaveSettings(models.AppSettings{ActiveProviderID: "prov-1", PrimaryModel: "model-1"}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	loaded, err := svc.LoadSettings()
	if err != nil || loaded.ActiveProviderID != "prov-1" || loaded.PrimaryModel != "model-1" || loaded.InputBudgetTokens != 131072 {
		t.Fatalf("LoadSettings = %+v, %v", loaded, err)
	}
	if err := svc.SaveSettingsJSON([]byte(`{"activeProviderID":"prov-2","primaryModel":"model-2"}`)); err != nil {
		t.Fatalf("SaveSettingsJSON: %v", err)
	}
	loaded, err = svc.LoadSettings()
	if err != nil || loaded.ActiveProviderID != "prov-2" || loaded.PrimaryModel != "model-2" {
		t.Fatalf("LoadSettings after raw save = %+v, %v", loaded, err)
	}
}

func assertBaselineServiceConflict(t *testing.T, svc *Service, st *store.Store) {
	t.Helper()
	conflictProject := models.NewProject("Conflict")
	if err := st.SaveProject(conflictProject); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	if err := st.SavePayload(conflictProject.ID, models.ProjectPayload{Manuscript: "old"}); err != nil {
		t.Fatalf("SavePayload: %v", err)
	}
	if err := svc.MergeStoredBodyConflict(conflictProject.ID, "new", 2); err != nil {
		t.Fatalf("MergeStoredBodyConflict: %v", err)
	}
	payload, err := st.LoadPayload(conflictProject.ID)
	if err != nil {
		t.Fatalf("LoadPayload: %v", err)
	}
	if !strings.HasPrefix(payload.Manuscript, "old\n") ||
		!strings.Contains(payload.Manuscript, "--- 远端同步冲突片段 (v2) ---") ||
		!strings.Contains(payload.Manuscript, "new") {
		t.Fatalf("merged manuscript = %q", payload.Manuscript)
	}
	if payload.Chapters == nil {
		t.Fatalf("merged payload chapters is nil")
	}
	if err := svc.MergeStoredBodyConflict("", "x", 1); err == nil {
		t.Fatalf("MergeStoredBodyConflict accepted invalid project id")
	}
}

func TestBaselineSettingsWrappers(t *testing.T) {
	raw := assertBaselineBackupCorpusNode(t)
	dst := mergeBaselineBackupCorpus(t, raw)
	dst = assertBaselineMergeBackupCorpusNoops(t, dst, raw)
	dst = assertBaselineApplyBackupSettingsNoops(t, dst)
	assertBaselineApplyBackupSettingsValid(t, dst)
	assertBaselineMergeUniverseEntries(t)
}

func assertBaselineBackupCorpusNode(t *testing.T) []byte {
	t.Helper()
	if got := BackupCorpusNode(models.AppSettings{}); got != nil {
		t.Fatalf("BackupCorpusNode(empty) = %+v", got)
	}
	settings := models.AppSettings{
		CorpusEnabled: true,
		CorpusLibraries: []models.CorpusLibrary{{
			ID: "lib-1", Name: "Lib", Enabled: true,
			Entries: []models.CorpusEntry{{ID: "e1", Source: "src", Title: "T", Text: "txt", Category: "c"}},
		}},
	}
	node := BackupCorpusNode(settings)
	if node == nil || node.ID != "desktop-corpus" || len(node.Collections) != 1 {
		t.Fatalf("BackupCorpusNode = %+v", node)
	}
	child := node.Collections[0]
	if child.ID != "lib-1" || len(child.Entries) != 1 || child.Entries[0].Tags == nil || child.Entries[0].Origins == nil {
		t.Fatalf("corpus child = %+v", child)
	}
	raw, err := json.Marshal(node)
	if err != nil {
		t.Fatalf("marshal corpus node: %v", err)
	}
	return raw
}

func mergeBaselineBackupCorpus(t *testing.T, raw []byte) models.AppSettings {
	t.Helper()
	dst := models.AppSettings{}
	changed, err := MergeBackupCorpus(&dst, raw)
	if err != nil || !changed || len(dst.CorpusLibraries) != 1 || !dst.CorpusEnabled {
		t.Fatalf("MergeBackupCorpus = changed %v, err %v, dst %+v", changed, err, dst)
	}
	if dst.CorpusLibraries[0].ID != "lib-1" || len(dst.CorpusLibraries[0].Entries) != 1 || dst.CorpusLibraries[0].Entries[0].Text != "txt" {
		t.Fatalf("merged corpus = %+v", dst.CorpusLibraries)
	}
	return dst
}

func assertBaselineMergeBackupCorpusNoops(t *testing.T, dst models.AppSettings, raw []byte) models.AppSettings {
	t.Helper()
	if changed, err := MergeBackupCorpus(&dst, raw); err != nil || changed {
		t.Fatalf("second MergeBackupCorpus = changed %v, err %v", changed, err)
	}
	if changed, err := MergeBackupCorpus(&dst, nil); err != nil || changed {
		t.Fatalf("nil MergeBackupCorpus = %v, %v", changed, err)
	}
	if changed, err := MergeBackupCorpus(&dst, []byte("null")); err != nil || changed {
		t.Fatalf("null MergeBackupCorpus = %v, %v", changed, err)
	}
	if _, err := MergeBackupCorpus(&dst, []byte("{bad")); err == nil {
		t.Fatalf("invalid corpus JSON returned nil error")
	}
	if changed, err := MergeBackupCorpus(&dst, []byte("{}")); err != nil || changed {
		t.Fatalf("empty object MergeBackupCorpus = %v, %v", changed, err)
	}
	return dst
}

func assertBaselineApplyBackupSettingsNoops(t *testing.T, dst models.AppSettings) models.AppSettings {
	t.Helper()
	before := dst
	if err := ApplyBackupSettings(&dst, nil); err != nil || !reflect.DeepEqual(dst, before) {
		t.Fatalf("ApplyBackupSettings(nil) = %+v, %v", dst, err)
	}
	if err := ApplyBackupSettings(&dst, []byte("null")); err != nil || !reflect.DeepEqual(dst, before) {
		t.Fatalf("ApplyBackupSettings(null) = %+v, %v", dst, err)
	}
	return dst
}

func assertBaselineApplyBackupSettingsValid(t *testing.T, dst models.AppSettings) {
	t.Helper()
	if err := ApplyBackupSettings(&dst, []byte(`{"activeProviderID":"p2","reservedOutputTokens":1234,"primaryModel":"m1"}`)); err != nil {
		t.Fatalf("ApplyBackupSettings valid: %v", err)
	}
	if dst.ActiveProviderID != "android-default" || dst.ReservedOutputTokens != 1234 || dst.PrimaryModel != "m1" {
		t.Fatalf("applied settings = %+v", dst)
	}
	if len(dst.Providers) != 1 || dst.Providers[0].ID != "android-default" ||
		dst.Providers[0].Kind != models.ProviderOpenAICompatible || dst.Providers[0].Model != "m1" {
		t.Fatalf("legacy flat provider = %+v", dst.Providers)
	}
	if err := ApplyBackupSettings(&dst, []byte("{bad")); err == nil {
		t.Fatalf("ApplyBackupSettings invalid returned nil error")
	}
}

func assertBaselineMergeUniverseEntries(t *testing.T) {
	t.Helper()
	universe := &models.AppSettings{UniverseEntries: []models.UniverseEntry{{ID: "a"}}}
	if MergeUniverseEntries(universe, nil) {
		t.Fatalf("MergeUniverseEntries(nil) returned true")
	}
	if !MergeUniverseEntries(universe, []models.UniverseEntry{{ID: "a"}, {ID: "b"}, {ID: ""}}) {
		t.Fatalf("MergeUniverseEntries returned false")
	}
	if len(universe.UniverseEntries) != 3 {
		t.Fatalf("universe entries = %+v", universe.UniverseEntries)
	}
	if MergeUniverseEntries(universe, []models.UniverseEntry{{ID: "a"}, {ID: "b"}, {ID: ""}}) {
		t.Fatalf("duplicate MergeUniverseEntries returned true")
	}
}

func TestBaselineRemoteCoreConfig(t *testing.T) {
	wantNormalized := assertBaselineRemoteCoreModesAndNormalization(t)
	assertBaselineRemoteCoreEffectiveURLs(t)
	missingDir := assertBaselineRemoteCoreConfigMissingAndSave(t)
	assertBaselineRemoteCoreConfigRejectsBadJSON(t, missingDir)
	assertBaselineRemoteCoreConfigService(t)
	assertBaselineRemoteCoreConfigRoundTrip(t, wantNormalized)
}

func assertBaselineRemoteCoreModesAndNormalization(t *testing.T) RemoteCoreConfig {
	t.Helper()
	modes := []struct{ mode, want string }{
		{"", "lan"},
		{" LAN ", "lan"},
		{"Tailscale", "tailscale"},
		{"remote", "remote"},
		{"bogus", "lan"},
	}
	for _, tc := range modes {
		if got := (RemoteCoreConfig{Mode: tc.mode}).EffectiveMode(); got != tc.want {
			t.Errorf("EffectiveMode(%q) = %q, want %q", tc.mode, got, tc.want)
		}
	}

	normalized := RemoteCoreConfig{
		BaseURL:            " http://base/// ",
		Token:              " tok ",
		Enabled:            true,
		Mode:               " TAILSCALE ",
		ActiveLANProfileID: " p1 ",
		TailscaleBaseURL:   " http://ts/ ",
		RemoteBaseURL:      " http://remote// ",
		LauncherURL:        " http://launch/ ",
		LANProfiles:        []RemoteCoreProfile{{ID: " p1 ", Name: " Home ", BaseURL: " http://lan/ ", LauncherURL: " http://lan-launch// "}},
	}.Normalized()
	wantNormalized := RemoteCoreConfig{
		BaseURL:            "http://base",
		Token:              "tok",
		Enabled:            true,
		Mode:               "tailscale",
		ActiveLANProfileID: "p1",
		TailscaleBaseURL:   "http://ts",
		RemoteBaseURL:      "http://remote",
		LauncherURL:        "http://launch",
		LANProfiles:        []RemoteCoreProfile{{ID: "p1", Name: "Home", BaseURL: "http://lan", LauncherURL: "http://lan-launch"}},
	}
	if !reflect.DeepEqual(normalized, wantNormalized) {
		t.Fatalf("Normalized = %+v, want %+v", normalized, wantNormalized)
	}
	if got := (RemoteCoreConfig{Mode: " WEIRD "}).Normalized().Mode; got != "lan" {
		t.Fatalf("invalid mode normalized to %q, want lan", got)
	}
	if got := (RemoteCoreConfig{Mode: " "}).Normalized().Mode; got != "" {
		t.Fatalf("blank mode normalized to %q, want empty", got)
	}
	return wantNormalized
}

func assertBaselineRemoteCoreEffectiveURLs(t *testing.T) {
	t.Helper()
	profiles := []RemoteCoreProfile{
		{ID: "p1", BaseURL: "http://p1/", LauncherURL: "http://p1-launch/"},
		{ID: "p2", BaseURL: "http://p2/"},
	}
	baseURLs := []struct {
		name string
		cfg  RemoteCoreConfig
		want string
	}{
		{"zero", RemoteCoreConfig{}, ""},
		{"legacy base", RemoteCoreConfig{BaseURL: " http://base/ "}, "http://base"},
		{"tailscale configured", RemoteCoreConfig{BaseURL: "http://base", Mode: "tailscale", TailscaleBaseURL: "http://ts/"}, "http://ts"},
		{"tailscale fallback base", RemoteCoreConfig{BaseURL: "http://base", Mode: "tailscale"}, "http://base"},
		{"remote configured", RemoteCoreConfig{BaseURL: "http://base", Mode: "remote", RemoteBaseURL: "http://remote//"}, "http://remote"},
		{"remote fallback base", RemoteCoreConfig{BaseURL: "http://base", Mode: "remote"}, "http://base"},
		{"active lan profile", RemoteCoreConfig{BaseURL: "http://fallback", ActiveLANProfileID: "p2", LANProfiles: profiles}, "http://p2"},
		{"missing active profile uses base", RemoteCoreConfig{BaseURL: "http://fallback", ActiveLANProfileID: "missing", LANProfiles: profiles}, "http://fallback"},
		{"missing active profile uses first", RemoteCoreConfig{ActiveLANProfileID: "missing", LANProfiles: profiles}, "http://p1"},
		{"missing active without profiles", RemoteCoreConfig{ActiveLANProfileID: "missing"}, ""},
	}
	for _, tc := range baseURLs {
		if got := tc.cfg.EffectiveBaseURL(); got != tc.want {
			t.Errorf("EffectiveBaseURL(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}

	launchers := []struct {
		name string
		cfg  RemoteCoreConfig
		want string
	}{
		{"zero", RemoteCoreConfig{}, ""},
		{"active profile", RemoteCoreConfig{ActiveLANProfileID: "p1", LANProfiles: profiles}, "http://p1-launch"},
		{"fallback launcher", RemoteCoreConfig{ActiveLANProfileID: "p2", LauncherURL: "http://global/", LANProfiles: profiles}, "http://global"},
		{"non-lan ignores profile", RemoteCoreConfig{Mode: "tailscale", ActiveLANProfileID: "p1", LauncherURL: "http://global/", LANProfiles: profiles}, "http://global"},
		{"missing active profile", RemoteCoreConfig{ActiveLANProfileID: "missing", LauncherURL: "http://global/", LANProfiles: profiles}, "http://global"},
	}
	for _, tc := range launchers {
		if got := tc.cfg.EffectiveLauncherURL(); got != tc.want {
			t.Errorf("EffectiveLauncherURL(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func assertBaselineRemoteCoreConfigMissingAndSave(t *testing.T) string {
	t.Helper()
	if got, err := LoadRemoteCoreConfig(""); err != nil || !reflect.DeepEqual(got, RemoteCoreConfig{}) {
		t.Fatalf("LoadRemoteCoreConfig empty root = %+v, %v", got, err)
	}
	missingDir := t.TempDir()
	if got, err := LoadRemoteCoreConfig(missingDir); err != nil || !reflect.DeepEqual(got, RemoteCoreConfig{}) {
		t.Fatalf("LoadRemoteCoreConfig missing file = %+v, %v", got, err)
	}
	if err := SaveRemoteCoreConfig("", RemoteCoreConfig{}); err == nil {
		t.Fatalf("SaveRemoteCoreConfig empty root returned nil error")
	}
	if err := SaveRemoteCoreConfig(missingDir, RemoteCoreConfig{BaseURL: " http://core/ ", Token: " tok ", Enabled: true, Mode: " LAN "}); err != nil {
		t.Fatalf("SaveRemoteCoreConfig error = %v", err)
	}
	loaded, err := LoadRemoteCoreConfig(missingDir)
	if err != nil || loaded.BaseURL != "http://core" || loaded.Token != "tok" || !loaded.Enabled || loaded.Mode != "lan" {
		t.Fatalf("loaded remote core config = %+v, %v", loaded, err)
	}
	if _, err := os.Stat(filepath.Join(missingDir, remoteCoreConfigFile)); err != nil {
		t.Fatalf("remote core config file missing: %v", err)
	}
	return missingDir
}

func assertBaselineRemoteCoreConfigRejectsBadJSON(t *testing.T, missingDir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(missingDir, remoteCoreConfigFile), []byte("{bad"), 0o600); err != nil {
		t.Fatalf("write invalid config: %v", err)
	}
	if _, err := LoadRemoteCoreConfig(missingDir); err == nil {
		t.Fatalf("LoadRemoteCoreConfig accepted invalid JSON")
	}
}

func assertBaselineRemoteCoreConfigService(t *testing.T) {
	t.Helper()
	svc, _ := newBaselineWorkspace(t)
	if got, err := svc.LoadRemoteCoreConfig(); err != nil || !reflect.DeepEqual(got, RemoteCoreConfig{}) {
		t.Fatalf("Service.LoadRemoteCoreConfig fresh = %+v, %v", got, err)
	}
	if err := svc.SaveRemoteCoreConfig(RemoteCoreConfig{BaseURL: "http://svc/"}); err != nil {
		t.Fatalf("Service.SaveRemoteCoreConfig error = %v", err)
	}
	if got, err := svc.LoadRemoteCoreConfig(); err != nil || got.BaseURL != "http://svc" {
		t.Fatalf("Service.LoadRemoteCoreConfig = %+v, %v", got, err)
	}
}

func assertBaselineRemoteCoreConfigRoundTrip(t *testing.T, wantNormalized RemoteCoreConfig) {
	t.Helper()
	raw, err := json.Marshal(wantNormalized)
	if err != nil {
		t.Fatalf("marshal remote config: %v", err)
	}
	var decoded RemoteCoreConfig
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal remote config: %v", err)
	}
	if !reflect.DeepEqual(decoded, wantNormalized) {
		t.Fatalf("remote config roundtrip = %+v, want %+v", decoded, wantNormalized)
	}
}

func TestBaselineBodyPageCache(t *testing.T) {
	assertBaselineEmptyBodyPageCache(t)
	svc, project, cache := setupBaselineBodyPageCache(t)
	assertBaselineBodyPageCacheLoads(t, cache)
	assertBaselineBodyPageCacheRefsAndConfigure(t, svc, project, cache)
	assertBaselineBodyPageCacheEviction(t, svc, project)
}

func assertBaselineEmptyBodyPageCache(t *testing.T) {
	t.Helper()
	var nilCache *BodyPageCache
	if _, ok := nilCache.Load(0); ok {
		t.Fatalf("nil cache Load returned true")
	}
	zero := &BodyPageCache{}
	if zero.Len() != 0 {
		t.Fatalf("zero cache Len = %d", zero.Len())
	}
	if _, ok := zero.Load(0); ok {
		t.Fatalf("zero cache Load returned true")
	}
	if _, ok := zero.Load(-1); ok {
		t.Fatalf("zero cache Load(-1) returned true")
	}
	zero.Reset()
	if _, ok := zero.RefText(ReaderParagraphRef{StartPage: -1, UTF16: 0}, nil); ok {
		t.Fatalf("RefText accepted negative start page")
	}
	if _, ok := zero.RefText(ReaderParagraphRef{StartPage: 1, EndPage: 0, UTF16: 0}, []int{0, 1}); ok {
		t.Fatalf("RefText accepted end page before start page")
	}
	if _, ok := zero.RefText(ReaderParagraphRef{StartPage: 0, EndPage: 2, UTF16: 0}, []int{0, 1}); ok {
		t.Fatalf("RefText accepted end page outside prefix")
	}
}

func setupBaselineBodyPageCache(t *testing.T) (*Service, *models.Project, *BodyPageCache) {
	t.Helper()
	svc, st := newBaselineWorkspace(t)
	project := models.NewProject("Pages")
	if err := st.SaveProject(project); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	if _, err := st.SaveBodyWindow(project.ID, "aaa\nbbb\n", 0, 0, 0, nil); err != nil {
		t.Fatalf("SaveBodyWindow page 0: %v", err)
	}
	if _, err := st.SaveBodyWindow(project.ID, "ccc\nddd", 1, 8, 8, nil); err != nil {
		t.Fatalf("SaveBodyWindow page 1: %v", err)
	}

	cache := new(BodyPageCache).Configure(svc, project.ID, 2)
	if cache.Configure(svc, project.ID, 2) != cache {
		t.Fatalf("Configure did not return receiver")
	}
	return svc, &project, cache
}

func assertBaselineBodyPageCacheLoads(t *testing.T, cache *BodyPageCache) {
	t.Helper()
	page0, ok := cache.Load(0)
	if !ok || page0.Text != "aaa\nbbb\n" || len(page0.Paragraphs) != 2 || cache.Len() != 1 {
		t.Fatalf("Load(0) = %+v, ok=%v len=%d", page0, ok, cache.Len())
	}
	page1, ok := cache.Load(1)
	if !ok || page1.Text != "ccc\nddd" || len(page1.Paragraphs) != 2 || cache.Len() != 2 {
		t.Fatalf("Load(1) = %+v, ok=%v len=%d", page1, ok, cache.Len())
	}
	if _, ok := cache.Load(2); ok {
		t.Fatalf("Load(2) beyond page count returned true")
	}
}

func assertBaselineBodyPageCacheRefsAndConfigure(
	t *testing.T,
	svc *Service,
	project *models.Project,
	cache *BodyPageCache,
) {
	t.Helper()
	if got, ok := cache.RefText(ReaderParagraphRef{StartPage: 0, EndPage: 0, UTF16: 4}, []int{0, 8}); !ok || got != "bbb" {
		t.Fatalf("RefText single page = %q, %v", got, ok)
	}
	if _, ok := cache.RefText(ReaderParagraphRef{StartPage: 0, EndPage: 0, UTF16: 5}, []int{0, 8}); ok {
		t.Fatalf("RefText found paragraph at unknown offset")
	}
	if got, ok := cache.RefText(ReaderParagraphRef{StartPage: 0, EndPage: 1, UTF16: 8}, []int{0, 8}); !ok || got != "ccc" {
		t.Fatalf("RefText cross page = %q, %v", got, ok)
	}
	if cache.Configure(svc, project.ID, 2).Len() != 2 {
		t.Fatalf("Configure same binding cleared cache")
	}
	if cache.Configure(svc, "other-project", 2).Len() != 0 {
		t.Fatalf("Configure changed project did not clear cache")
	}
}

func assertBaselineBodyPageCacheEviction(t *testing.T, svc *Service, project *models.Project) {
	t.Helper()
	evicting := new(BodyPageCache).Configure(svc, project.ID, 1)
	if _, ok := evicting.Load(0); !ok {
		t.Fatalf("evicting Load(0) failed")
	}
	if _, ok := evicting.Load(1); !ok {
		t.Fatalf("evicting Load(1) failed")
	}
	if _, ok := evicting.entries[0]; ok || evicting.Len() != 1 {
		t.Fatalf("LRU did not evict page 0: entries=%v order=%v", evicting.entries, evicting.order)
	}
	if _, ok := evicting.Load(0); !ok {
		t.Fatalf("evicting reload Load(0) failed")
	}
	if _, ok := evicting.entries[1]; ok || evicting.Len() != 1 {
		t.Fatalf("LRU did not evict page 1 after reload: entries=%v order=%v", evicting.entries, evicting.order)
	}
}
