package models_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"frthink/internal/core/models"
)

type dateJSONCase struct {
	name       string
	raw        string
	wantZero   bool
	wantMillis int64
	wantJSON   string
	wantErr    bool
}

func TestDateJSON(t *testing.T) {
	const timestampMillis int64 = 1_714_979_289_000
	encoded, err := json.Marshal(models.DateFromMillis(timestampMillis))
	if err != nil {
		t.Fatalf("marshal DateFromMillis: %v", err)
	}
	if string(encoded) != `"2024-05-06T07:08:09Z"` {
		t.Fatalf("DateFromMillis JSON = %s", encoded)
	}

	tests := []dateJSONCase{
		{name: "null", raw: "null", wantZero: true},
		{name: "whole seconds", raw: `"2024-05-06T07:08:09Z"`, wantMillis: timestampMillis, wantJSON: `"2024-05-06T07:08:09Z"`},
		{name: "fractional trimmed", raw: `"2024-05-06T07:08:09.987654321Z"`, wantMillis: timestampMillis + 987, wantJSON: `"2024-05-06T07:08:09Z"`},
		{name: "invalid", raw: `"not-a-date"`, wantErr: true},
		{name: "non string", raw: "123", wantErr: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assertDateJSONCase(t, testCase)
		})
	}
	if got := (models.Date{Time: time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)}).Millis(); got != timestampMillis {
		t.Fatalf("UTC millis = %d, want %d", got, timestampMillis)
	}
}

func assertDateJSONCase(t *testing.T, testCase dateJSONCase) {
	t.Helper()
	var date models.Date
	err := json.Unmarshal([]byte(testCase.raw), &date)
	if (err != nil) != testCase.wantErr {
		t.Fatalf("error = %v, wantErr %v", err, testCase.wantErr)
	}
	if testCase.wantErr {
		return
	}
	if date.IsZero() != testCase.wantZero || !testCase.wantZero && date.Millis() != testCase.wantMillis {
		t.Fatalf("date = zero %v millis %d", date.IsZero(), date.Millis())
	}
	if testCase.wantJSON != "" {
		got, err := json.Marshal(date)
		if err != nil || string(got) != testCase.wantJSON {
			t.Fatalf("JSON = %s, error %v, want %s", got, err, testCase.wantJSON)
		}
	}
}

func TestTranslationBehaviors(t *testing.T) {
	t.Run("managed chunks", testManagedTranslationChunks)
	t.Run("cache", testTranslationCache)
	t.Run("glossary", testGlossary)
}

func testManagedTranslationChunks(t *testing.T) {
	boundaryText := strings.Repeat("a", 250) + "。" + strings.Repeat("b", 200)
	tests := []struct {
		name string
		text string
		want []string
	}{
		{name: "empty", text: "", want: nil},
		{name: "exact cap", text: strings.Repeat("x", 400), want: []string{strings.Repeat("x", 400)}},
		{name: "lookback boundary", text: boundaryText, want: []string{strings.Repeat("a", 250) + "。", strings.Repeat("b", 200)}},
		{name: "hard cut", text: strings.Repeat("b", 401), want: []string{strings.Repeat("b", 400), "b"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := models.ManagedTranslationChunks(testCase.text)
			if !slices.Equal(got, testCase.want) || testCase.want == nil && got != nil {
				t.Fatalf("chunks = %#v, want %#v", got, testCase.want)
			}
		})
	}
}

func testTranslationCache(t *testing.T) {
	segments := []models.TranslationSegment{
		{Project: "project-1", Target: models.DefaultTranslationTarget, SourceHash: "h1", Payload: "old", UpdatedAt: models.DateFromMillis(1)},
		{Project: "project-1", Target: models.DefaultTranslationTarget, SourceHash: "h1", Payload: " new ", UpdatedAt: models.DateFromMillis(2)},
		{Project: "project-2", Target: models.DefaultTranslationTarget, SourceHash: "h1", Payload: "other project", UpdatedAt: models.DateFromMillis(3)},
		{Project: "project-1", Target: models.ManualTranslationTarget, SourceHash: "h1", Payload: "manual", UpdatedAt: models.DateFromMillis(4)},
		{Project: "project-1", Target: models.DefaultTranslationTarget, SourceHash: "h2", Payload: "   ", UpdatedAt: models.DateFromMillis(5)},
	}
	tests := []struct {
		name    string
		project string
		target  string
		want    map[string]string
	}{
		{name: "default", project: "project-1", target: models.DefaultTranslationTarget, want: map[string]string{"h1": "new"}},
		{name: "manual", project: "project-1", target: models.ManualTranslationTarget, want: map[string]string{"h1": "manual"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := models.TranslationCacheForTarget(segments, testCase.project, testCase.target)
			if got == nil || !maps.Equal(got, testCase.want) {
				t.Fatalf("cache = %#v, want %#v", got, testCase.want)
			}
		})
	}
	if got := models.TranslationCache(nil, "project-1"); got == nil || len(got) != 0 {
		t.Fatalf("nil cache = %#v, want non-nil empty", got)
	}
}

func testGlossary(t *testing.T) {
	testGlossaryValidation(t)
	testGlossaryValues(t)
}

func testGlossaryValidation(t *testing.T) {
	const emptyMessage = "empty"
	const tooLongMessage = "too-long"
	validation := []struct {
		name     string
		raw      string
		want     string
		wantNote string
	}{
		{name: "trimmed", raw: "  term  ", want: "term"},
		{name: "max length", raw: strings.Repeat("词", models.MaxTranslationGlossaryTermRunes), want: strings.Repeat("词", models.MaxTranslationGlossaryTermRunes)},
		{name: "empty", raw: " \t ", wantNote: emptyMessage},
		{name: "too long", raw: strings.Repeat("词", models.MaxTranslationGlossaryTermRunes+1), wantNote: tooLongMessage},
		{name: "control", raw: "a\tb", wantNote: "词条不能包含控制字符"},
	}
	for _, testCase := range validation {
		t.Run(testCase.name, func(t *testing.T) {
			got, note := models.ValidateGlossaryTerm(testCase.raw, emptyMessage, tooLongMessage)
			if got != testCase.want || note != testCase.wantNote {
				t.Fatalf("ValidateGlossaryTerm = (%q, %q), want (%q, %q)", got, note, testCase.want, testCase.wantNote)
			}
		})
	}
}

func testGlossaryValues(t *testing.T) {
	testGlossaryParseValues(t)
	entries := []models.TranslationGlossaryEntry{
		{ID: "1", Source: "term", Target: "short"},
		{ID: "2", Source: "long term", Target: "long"},
		{ID: "3", Source: "term", Target: "duplicate"},
		{ID: "4", Source: "disabled", Target: "no", Enabled: new(false)},
	}
	testGlossaryJSONRoundTrip(t, entries)
	testGlossaryMatch(t, entries)
}

func testGlossaryParseValues(t *testing.T) {
	parsed := models.ParseGlossaryText(" sword = 剑 \r\nbadline\na=b=c\nsword=重复\n=empty\n")
	if len(parsed) != 2 || parsed[0].Source != "sword" || parsed[0].Target != "剑" || parsed[1].Source != "a" || parsed[1].Target != "b=c" || !parsed[0].IsEnabled() {
		t.Fatalf("ParseGlossaryText = %+v", parsed)
	}
	if got := models.ParseGlossaryText(" \r\n\t"); got != nil {
		t.Fatalf("empty glossary = %#v, want nil", got)
	}
	if got := models.NormalizeGlossary(nil); got != nil {
		t.Fatalf("NormalizeGlossary(nil) = %#v, want nil", got)
	}
}

func testGlossaryJSONRoundTrip(t *testing.T, entries []models.TranslationGlossaryEntry) {
	raw, err := json.Marshal(entries)
	if err != nil {
		t.Fatalf("marshal glossary: %v", err)
	}
	var decoded []models.TranslationGlossaryEntry
	if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded) != len(entries) || !decoded[0].IsEnabled() || decoded[3].IsEnabled() {
		t.Fatalf("glossary JSON round trip = %+v, error %v", decoded, err)
	}
}

func testGlossaryMatch(t *testing.T, entries []models.TranslationGlossaryEntry) {
	glossary := models.CompileGlossary(entries)
	hits := glossary.Match("long term and term", 0)
	if len(hits) != 2 || hits[0].Target != "long" || hits[1].Target != "short" {
		t.Fatalf("glossary hits = %+v", hits)
	}
	if hits := glossary.Match("term", 1); len(hits) != 1 || hits[0].Target != "short" {
		t.Fatalf("limited glossary hits = %+v", hits)
	}
}

func TestCorpusBehaviors(t *testing.T) {
	testCorpusCategories(t)
	testCorpusFragments(t)
	testCorpusParseErrors(t)
	testCorpusParseResults(t)
}

func testCorpusCategories(t *testing.T) {
	if got := models.CorpusLibraryCategories(models.CorpusLibrary{}); got == nil || len(got) != 0 {
		t.Fatalf("empty categories = %#v, want non-nil empty", got)
	}
	library := models.CorpusLibrary{Entries: []models.CorpusEntry{{Category: " A "}, {Category: ""}, {Category: "B"}, {Category: "A"}}}
	if got, want := models.CorpusLibraryCategories(library), []string{"A", "B"}; !slices.Equal(got, want) {
		t.Fatalf("categories = %#v, want %#v", got, want)
	}
}

func testCorpusFragments(t *testing.T) {
	fragments := []struct {
		name     string
		text     string
		maxRunes int
		want     []string
	}{
		{name: "empty", text: "", maxRunes: 10, want: nil},
		{name: "groups paragraphs", text: "one\n\ntwo", maxRunes: 20, want: []string{"one\n\ntwo"}},
		{name: "splits groups", text: "12345\n\n67890", maxRunes: 11, want: []string{"12345", "67890"}},
		{name: "splits long paragraph", text: "abcdef", maxRunes: 3, want: []string{"abc", "def"}},
		{name: "splits runes and uses default", text: "一二三四五", maxRunes: 0, want: []string{"一二三四五"}},
	}
	for _, testCase := range fragments {
		t.Run(testCase.name, func(t *testing.T) {
			got := models.SplitCorpusFragments(testCase.text, testCase.maxRunes)
			if !slices.Equal(got, testCase.want) || testCase.want == nil && got != nil {
				t.Fatalf("fragments = %#v, want %#v", got, testCase.want)
			}
		})
	}
}

func testCorpusParseErrors(t *testing.T) {
	for _, raw := range []string{"", "no json here", "{not-json}", `{"entries":[`} {
		if _, err := models.ParseCorpusExtractionResponse(raw, models.CorpusLibrary{}, ""); err == nil {
			t.Fatalf("ParseCorpusExtractionResponse(%q) succeeded", raw)
		}
	}
}

type corpusWantEntry struct {
	title    string
	text     string
	category string
	source   string
	tags     []string
}

func testCorpusParseResults(t *testing.T) {
	tests := []struct {
		name        string
		raw         string
		sourceLabel string
		library     models.CorpusLibrary
		want        []corpusWantEntry
	}{
		{
			name:        "defaults and deduplication",
			raw:         `prefix {"entries":[{"source":"from-item","text":"  alpha  ","tags":null},{"text":"alpha"},{"text":"   "}]}`,
			sourceLabel: "",
			library:     models.CorpusLibrary{},
			want:        []corpusWantEntry{{title: "摘录语料", text: "alpha", category: "未分类", source: "from-item", tags: []string{}}},
		},
		{
			name:        "skips existing and deleted",
			raw:         "```json\n{\"entries\":[{\"source\":\"item\",\"title\":\" Second \",\"text\":\" beta \",\"category\":\" C \",\"tags\":[\"t1\"]},{\"title\":\"Duplicate\",\"text\":\"beta\"},{\"title\":\"Old\",\"text\":\"existing\"},{\"title\":\"Gone\",\"text\":\"removed\"}]}\n```",
			sourceLabel: "book",
			library: models.CorpusLibrary{
				Entries:         []models.CorpusEntry{{Text: " existing "}},
				DeletedTextKeys: []string{models.CorpusTextKey(" removed ")},
			},
			want: []corpusWantEntry{{title: "Second", text: "beta", category: "C", source: "book", tags: []string{"t1"}}},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := models.ParseCorpusExtractionResponse(testCase.raw, testCase.library, testCase.sourceLabel)
			if err != nil {
				t.Fatalf("parse response: %v", err)
			}
			if len(got) != len(testCase.want) {
				t.Fatalf("entries = %+v, want %d", got, len(testCase.want))
			}
			for index, want := range testCase.want {
				entry := got[index]
				if entry.ID == "" || entry.CreatedAt.IsZero() || entry.Title != want.title || entry.Text != want.text ||
					entry.Category != want.category || entry.Source != want.source || entry.Tags == nil ||
					!slices.Equal(entry.Tags, want.tags) {
					t.Fatalf("entry %d = %+v, want %+v", index, entry, want)
				}
			}
		})
	}
}

func TestNormalizeBody(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      string
		wantRunes int
		wantUnits int
	}{
		{name: "empty", input: "", want: "", wantRunes: 0, wantUnits: 0},
		{name: "whitespace only", input: " \t\r\n", want: "", wantRunes: 0, wantUnits: 0},
		{name: "trailing newline", input: "a\r\n\r\nb\r\n", want: "a\nb\n", wantRunes: 4, wantUnits: 4},
		{name: "mixed newlines", input: "a\r\r\n\nb", want: "a\nb", wantRunes: 3, wantUnits: 3},
		{name: "utf16 width", input: "😀\n\n第二段", want: "😀\n第二段", wantRunes: 5, wantUnits: 6},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := models.NormalizeBody(testCase.input)
			if got.Text != testCase.want || got.RuneLen() != testCase.wantRunes || got.UTF16Len() != testCase.wantUnits {
				t.Fatalf("NormalizeBody = %q runes %d units %d, want %q %d %d", got.Text, got.RuneLen(), got.UTF16Len(), testCase.want, testCase.wantRunes, testCase.wantUnits)
			}
		})
	}
	body := models.NormalizeBody("😀\n\n第二段")
	for _, testCase := range []struct{ offset, want int }{{-1, 0}, {0, 0}, {2, 2}, {3, 3}, {4, 3}, {7, 6}, {99, 6}} {
		if got := body.MapUTF16(testCase.offset); got != testCase.want {
			t.Fatalf("MapUTF16(%d) = %d, want %d", testCase.offset, got, testCase.want)
		}
	}
	if got := (models.BodyText{}).MapUTF16(10); got != 0 {
		t.Fatalf("zero BodyText MapUTF16 = %d, want 0", got)
	}
}

func TestModelCatalog(t *testing.T) {
	tests := []struct {
		name           string
		kind           models.ProviderKind
		wantLatest     string
		model          string
		wantContextWin int
	}{
		{name: "deepseek", kind: models.ProviderDeepSeek, wantLatest: "deepseek-flash", model: "DeepSeek-Anything", wantContextWin: 1_000_000},
		{name: "anthropic", kind: models.ProviderAnthropic, wantLatest: "claude-opus-5-5", model: "Claude-Opus-5-5", wantContextWin: 1_000_000},
		{name: "anthropic old", kind: models.ProviderAnthropic, wantLatest: "claude-opus-5-5", model: "claude-opus-4-6", wantContextWin: 200_000},
		{name: "gemini", kind: models.ProviderGemini, wantLatest: "gemini-4-carbon", model: "unknown-gemini", wantContextWin: 1_000_000},
		{name: "zero", kind: "", wantLatest: "", model: "", wantContextWin: 0},
	}
	catalog := models.ModelCatalog{}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := catalog.LatestFor(testCase.kind); got != testCase.wantLatest {
				t.Fatalf("LatestFor(%q) = %q, want %q", testCase.kind, got, testCase.wantLatest)
			}
			if got := catalog.ContextWindow(testCase.model); got != testCase.wantContextWin {
				t.Fatalf("ContextWindow(%q) = %d, want %d", testCase.model, got, testCase.wantContextWin)
			}
		})
	}
}

func TestConfigJSONGolden(t *testing.T) {
	cases := []struct {
		name  string
		file  string
		value func() any
	}{
		{
			name: "project payload",
			file: "project_payload.golden.json",
			value: func() any {
				payload := models.NewProjectPayload()
				payload.SchemaVersion = models.CurrentProjectSchemaVersion
				payload.Manuscript = "第一章 开端\n\n正文。"
				payload.Chapters = []models.Chapter{{ID: "chapter-1", Title: "第一章 开端"}}
				payload.World.Setting = "浮空城"
				payload.Normalize()
				return payload
			},
		},
		{
			name: "provider setting",
			file: "provider_setting.golden.json",
			value: func() any {
				thinking := models.ThinkingHigh
				wire := models.WireResponses
				return models.ProviderSetting{
					ID:            "provider-1",
					Kind:          models.ProviderOpenAICompatible,
					BaseURL:       "https://api.example.test/v1",
					Model:         "example-model",
					Temperature:   0.3,
					MaxTokens:     4096,
					Stream:        true,
					Enabled:       true,
					CredentialID:  "profile-example",
					ThinkingLevel: &thinking,
					WireProtocol:  &wire,
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.MarshalIndent(tc.value(), "", "  ")
			if err != nil {
				t.Fatalf("marshal golden: %v", err)
			}
			got = append(got, '\n')
			want, err := os.ReadFile(filepath.Join("testdata", tc.file))
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}
			if string(got) != string(want) {
				t.Fatalf("golden %s mismatch:\n got: %s\nwant: %s", tc.file, got, want)
			}
		})
	}
}

func TestProjectPayloadNormalizeZeroValue(t *testing.T) {
	var payload models.ProjectPayload
	payload.Normalize()
	if payload.SchemaVersion != models.CurrentProjectSchemaVersion {
		t.Fatalf("schemaVersion = %d, want %d", payload.SchemaVersion, models.CurrentProjectSchemaVersion)
	}
	if payload.Chapters == nil || payload.Messages == nil ||
		payload.EnabledUniverseEntryIDs == nil || payload.SharedSourceIDs == nil ||
		payload.DeletedChatMessageIDs == nil || payload.RequestSnapshots == nil ||
		payload.BodyAppendReceipts == nil {
		t.Fatal("normalize left a top-level collection nil")
	}
	if payload.World.MaterialChunkHashes == nil || payload.World.MaterialSourceProgress == nil {
		t.Fatal("normalize left a world map nil")
	}
}

func TestWorldRefreshSnapshotMergeBaseline(t *testing.T) {
	base := models.WorldBook{
		Characters: []models.CharacterCard{
			{ID: "a", Name: "林舟", Identity: "旧身份", Aliases: []string{"阿舟"}},
			{ID: "b", Name: "将被删除", Identity: "旧"},
		},
		StyleNotes:  "旧规则",
		PlotOutline: "旧大纲",
	}
	baseline := models.SnapshotWorldRefreshBaseline(base)
	live := base
	live.Characters = slices.Clone(base.Characters[:1])
	live.Characters = append(live.Characters, models.CharacterCard{ID: "d", Name: "作者新增"})
	live.Characters[0].Identity += "\n现场编辑"
	live.StyleNotes = "旧规则\n现场规则"
	src := models.WorldBook{
		Characters: []models.CharacterCard{
			{ID: "a", Name: "林舟", Identity: "旧身份\n刷新新增", Personality: "新增性格", Aliases: []string{"新别称"}},
			{ID: "b", Name: "将被删除", Identity: "旧\n刷新"},
			{ID: "c", Name: "新人物", Identity: "新"},
		},
		StyleNotes:           "旧规则\n刷新规则",
		PlotOutline:          "旧大纲\n刷新大纲",
		AnalysisSourceHash:   "hash",
		RefreshedUpTo:        42,
		AnalysisSegmentCount: 2,
	}
	models.MergeWorldRefreshSnapshot(&live, src, baseline)
	if len(live.Characters) != 3 {
		t.Fatalf("merged live cards = %+v", live.Characters)
	}
	first := live.Characters[0]
	if first.Identity != "旧身份\n现场编辑\n刷新新增" {
		t.Fatalf("merged identity = %q", first.Identity)
	}
	if first.Personality != "新增性格" {
		t.Fatalf("merged personality = %q", first.Personality)
	}
	if !slices.Contains(first.Aliases, "新别称") {
		t.Fatalf("merged aliases = %v", first.Aliases)
	}
	if live.Characters[1].Name != "作者新增" {
		t.Fatalf("author card = %+v", live.Characters[1])
	}
	if live.Characters[2].Name != "新人物" {
		t.Fatalf("new card = %+v", live.Characters[2])
	}
	if live.StyleNotes != "旧规则\n现场规则\n刷新规则" {
		t.Fatalf("merged style notes = %q", live.StyleNotes)
	}
	if live.PlotOutline != "旧大纲\n刷新大纲" {
		t.Fatalf("merged plot = %q", live.PlotOutline)
	}
	if live.AnalysisSourceHash != "hash" {
		t.Fatalf("analysis hash = %q", live.AnalysisSourceHash)
	}
	if live.RefreshedUpTo != 42 {
		t.Fatalf("refreshed up to = %d", live.RefreshedUpTo)
	}
	if live.AnalysisSegmentCount != 2 {
		t.Fatalf("merged live metadata = %+v", live)
	}
}

func TestMergeConnectedCharactersBaseline(t *testing.T) {
	merged := models.MergeConnectedCharacters([]models.CharacterCard{
		{ID: "1", Name: "林舟", Aliases: []string{"阿舟"}, Identity: "侦探", VoiceSamples: []string{"低声"}},
		{ID: "2", Name: "苏白", Aliases: []string{"林舟"}, Goals: "查案"},
		{ID: "3", Name: "阿舟", Identity: "旧城"},
	})
	if len(merged) != 1 {
		t.Fatalf("merged connected characters = %+v", merged)
	}
	if merged[0].Name != "林舟" {
		t.Fatalf("merged name = %q", merged[0].Name)
	}
	if !slices.Equal(merged[0].Aliases, []string{"阿舟", "苏白"}) {
		t.Fatalf("merged aliases = %v", merged[0].Aliases)
	}
	if merged[0].Identity != "侦探\n旧城" {
		t.Fatalf("merged identity = %q", merged[0].Identity)
	}
	if merged[0].Goals != "查案" {
		t.Fatalf("merged goals = %q", merged[0].Goals)
	}
	if !slices.Equal(merged[0].VoiceSamples, []string{"低声"}) {
		t.Fatalf("merged voice samples = %v", merged[0].VoiceSamples)
	}
}
