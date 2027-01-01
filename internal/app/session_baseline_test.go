package app

import (
	"maps"
	"slices"
	"testing"
	"unicode/utf8"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

const (
	baselineSessionManuscript  = "第一章 开端\n\n第一段。\n第二章 转折\n第二段。"
	baselineSessionBody        = "第一章 开端\n第一段。\n第二章 转折\n第二段。"
	baselineSessionSource      = "源文第一段。\n源文第二段。"
	baselineSessionDraft       = "尚未发送的创作指令"
	baselineSessionTranslation = "译文第一段。\n译文第二段。"
)

func TestBaselineNewSessionZeroAndEmptyInputs(t *testing.T) {
	cases := []struct {
		name                string
		chapters            []models.Chapter
		translations        []models.TranslationSegment
		wantNilChapters     bool
		wantNilTranslations bool
	}{
		{name: "nil inputs", wantNilChapters: true, wantNilTranslations: true},
		{
			name:         "empty inputs",
			chapters:     []models.Chapter{},
			translations: []models.TranslationSegment{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := models.ProjectPayload{Chapters: tc.chapters}
			session := NewSession(models.Project{}, payload, "", tc.translations)
			assertBaselineZeroSession(t, session)
			assertBaselineZeroCollections(t, session, tc.wantNilChapters, tc.wantNilTranslations)
		})
	}
}

func assertBaselineZeroSession(t *testing.T, session *Session) {
	t.Helper()
	if session == nil {
		t.Fatal("NewSession returned nil")
	}
	if session.ChatScroll == nil {
		t.Fatal("ChatScroll is nil")
	}
	assertBaselineZeroIdentity(t, session)
	assertBaselineZeroDocument(t, session)
	assertBaselineSessionDocuments(t, session)
	assertBaselineZeroTranslator(t, session)
}

func assertBaselineZeroIdentity(t *testing.T, session *Session) {
	t.Helper()
	if session.Project != (models.Project{}) {
		t.Fatalf("project = %+v, want zero value", session.Project)
	}
	if session.Payload.SchemaVersion != 0 || session.Payload.Manuscript != "" ||
		session.Payload.ComposerDraft != "" {
		t.Fatalf("payload not zeroed: schema=%d manuscript=%q draft=%q",
			session.Payload.SchemaVersion, session.Payload.Manuscript, session.Payload.ComposerDraft)
	}
}

func assertBaselineZeroDocument(t *testing.T, session *Session) {
	t.Helper()
	if session.Body == nil || session.Body.Len() != 0 || session.Body.String() != "" {
		t.Fatalf("body = %v, want empty document", session.Body)
	}
	if session.WordCount != 0 || session.draftText() != "" {
		t.Fatalf("word count = %d, draft = %q, want zero values", session.WordCount, session.draftText())
	}
}

func assertBaselineZeroTranslator(t *testing.T, session *Session) {
	t.Helper()
	if session.translator.TranslationRunning || session.translator.TranslationError != "" ||
		session.translator.TranslationTotal != 0 || session.translator.TranslationDone != 0 {
		t.Fatalf("translator not zeroed: running=%v error=%q total=%d done=%d",
			session.translator.TranslationRunning, session.translator.TranslationError,
			session.translator.TranslationTotal, session.translator.TranslationDone)
	}
}

func assertBaselineSessionDocuments(t *testing.T, session *Session) {
	t.Helper()
	if session.reader == nil || session.reader.session != session {
		t.Fatalf("reader = %+v, want session-owned reader", session.reader)
	}
	if session.translator == nil || session.translator.session != session {
		t.Fatalf("translator = %+v, want session-owned translator", session.translator)
	}
	if session.translator.Source == nil || session.translator.SourceScroll == nil {
		t.Fatal("translator source and scroll state must be initialized")
	}
}

func assertBaselineZeroCollections(t *testing.T, session *Session, wantNilChapters, wantNilTranslations bool) {
	t.Helper()
	if (session.Payload.Chapters == nil) != wantNilChapters || len(session.Payload.Chapters) != 0 {
		t.Fatalf("chapters = %#v, want nil=%v and empty", session.Payload.Chapters, wantNilChapters)
	}
	if (session.translator.Translations == nil) != wantNilTranslations ||
		len(session.translator.Translations) != 0 {
		t.Fatalf("translations = %#v, want nil=%v and empty",
			session.translator.Translations, wantNilTranslations)
	}
	if len(session.reader.ReaderParagraphs) != 0 {
		t.Fatalf("reader paragraphs = %#v, want empty", session.reader.ReaderParagraphs)
	}
	if session.translator.TranslationPlan == nil || len(session.translator.TranslationPlan) != 0 {
		t.Fatalf("translation plan = %#v, want initialized empty slice", session.translator.TranslationPlan)
	}
	assertBaselineEmptyMaps(t, session)
}

func assertBaselineEmptyMaps(t *testing.T, session *Session) {
	t.Helper()
	if session.tokenCache == nil || len(session.tokenCache) != 0 {
		t.Fatalf("token cache = %#v, want initialized empty map", session.tokenCache)
	}
	if session.translator.TranslationCache == nil || len(session.translator.TranslationCache) != 0 {
		t.Fatalf("translation cache = %#v, want initialized empty map", session.translator.TranslationCache)
	}
	if session.translator.translationIndex == nil || len(session.translator.translationIndex) != 0 {
		t.Fatalf("translation index = %#v, want initialized empty map", session.translator.translationIndex)
	}
	if session.translator.translationPlanCount == nil || len(session.translator.translationPlanCount) != 0 {
		t.Fatalf("translation plan count = %#v, want initialized empty map",
			session.translator.translationPlanCount)
	}
}

func baselinePopulatedSessionInputs() (models.Project, models.ProjectPayload, string, []models.TranslationSegment) {
	project := models.Project{ID: "project-baseline", Title: "基线测试书", Revision: 3}
	hash := models.ContentHash(baselineSessionSource)
	translations := []models.TranslationSegment{{
		ID:         "translation-baseline",
		Owner:      "owner-baseline",
		Project:    project.ID,
		Target:     models.DefaultTranslationTarget,
		SourceHash: hash,
		ChunkHash:  hash,
		Segment:    0,
		Payload:    baselineSessionTranslation,
		UpdatedAt:  models.Now(),
	}}
	payload := models.ProjectPayload{
		SchemaVersion: models.CurrentProjectSchemaVersion,
		Manuscript:    baselineSessionManuscript,
		ComposerDraft: baselineSessionDraft,
	}
	return project, payload, baselineSessionSource, translations
}

func TestBaselineNewSessionPopulated(t *testing.T) {
	project, payload, source, translations := baselinePopulatedSessionInputs()
	session := NewSession(project, payload, source, translations)

	assertBaselinePopulatedSession(t, session)
	assertBaselinePopulatedChapters(t, session.Payload.Chapters)
	assertBaselinePopulatedTranslations(t, session)
	assertBaselineTranslationsUnchanged(t, translations)
}

func assertBaselinePopulatedSession(t *testing.T, session *Session) {
	t.Helper()
	if session.Project.ID != "project-baseline" || session.Project.Title != "基线测试书" {
		t.Fatalf("project = %+v, want populated baseline project", session.Project)
	}
	if session.Body.String() != baselineSessionBody {
		t.Fatalf("body = %q, want %q", session.Body.String(), baselineSessionBody)
	}
	if session.WordCount != utf8.RuneCountInString(baselineSessionBody) ||
		session.WordCount != session.Body.Len() {
		t.Fatalf("word count = %d, body length = %d, want %d",
			session.WordCount, session.Body.Len(), utf8.RuneCountInString(baselineSessionBody))
	}
	if session.Payload.Manuscript != baselineSessionManuscript || session.Payload.ComposerDraft != baselineSessionDraft {
		t.Fatalf("payload not preserved: manuscript=%q draft=%q",
			session.Payload.Manuscript, session.Payload.ComposerDraft)
	}
	if session.draftText() != baselineSessionDraft {
		t.Fatalf("restored draft = %q, want %q", session.draftText(), baselineSessionDraft)
	}
	assertBaselineSessionDocuments(t, session)
	if session.translator.Source.String() != baselineSessionSource {
		t.Fatalf("source = %q, want %q", session.translator.Source.String(), baselineSessionSource)
	}
}

func assertBaselinePopulatedChapters(t *testing.T, chapters []models.Chapter) {
	t.Helper()
	wantTitles := []string{"第一章 开端", "第二章 转折"}
	scanned := models.ScanChapters(baselineSessionBody)
	if len(chapters) != len(wantTitles) || len(scanned) != len(wantTitles) {
		t.Fatalf("chapters = %+v, want %d scanned chapters", chapters, len(wantTitles))
	}
	for index, title := range wantTitles {
		chapter := chapters[index]
		if chapter.ID == "" || chapter.Title != title || chapter.Location != scanned[index].Location {
			t.Fatalf("chapter %d = %+v, want title %q at %d",
				index, chapter, title, scanned[index].Location)
		}
	}
}

func assertBaselinePopulatedTranslations(t *testing.T, session *Session) {
	t.Helper()
	hash := models.ContentHash(baselineSessionSource)
	if len(session.translator.Translations) != 1 ||
		session.translator.Translations[0].ID != "translation-baseline" {
		t.Fatalf("translations = %+v, want one populated segment", session.translator.Translations)
	}
	if len(session.translator.TranslationPlan) != 1 {
		t.Fatalf("translation plan = %+v, want one plan item", session.translator.TranslationPlan)
	}
	item := session.translator.TranslationPlan[0]
	if item.Index != 0 || item.Text != baselineSessionSource || item.Hash != hash {
		t.Fatalf("translation plan item = %+v, want source hash %q", item, hash)
	}
	if session.translator.TranslationCache[hash] != baselineSessionTranslation {
		t.Fatalf("translation cache = %#v, want payload for %q",
			session.translator.TranslationCache, hash)
	}
	if session.translator.TranslationTotal != 1 || session.translator.TranslationDone != 1 ||
		session.translator.TranslationError != "" {
		t.Fatalf("translation status = total %d done %d error %q, want 1/1/empty",
			session.translator.TranslationTotal, session.translator.TranslationDone,
			session.translator.TranslationError)
	}
	if index, ok := session.translator.translationIndex[hash]; !ok || index != 0 {
		t.Fatalf("translation index = %#v, want hash %q at 0", session.translator.translationIndex, hash)
	}
	if session.translator.translationPlanCount[hash] != 1 {
		t.Fatalf("translation plan count = %#v, want one item for %q",
			session.translator.translationPlanCount, hash)
	}
}

func assertBaselineTranslationsUnchanged(t *testing.T, translations []models.TranslationSegment) {
	t.Helper()
	if len(translations) != 1 || translations[0].ID != "translation-baseline" ||
		translations[0].Payload != baselineSessionTranslation {
		t.Fatalf("input translations mutated: %+v", translations)
	}
}

func TestBaselineNewSessionKeepsProvidedChapters(t *testing.T) {
	chapters := []models.Chapter{{ID: "provided-chapter", Title: "外传", Location: 7}}
	payload := models.ProjectPayload{Manuscript: baselineSessionManuscript, Chapters: chapters}
	session := NewSession(models.Project{}, payload, "", nil)

	if len(session.Payload.Chapters) != 1 {
		t.Fatalf("chapters = %+v, want provided chapter preserved", session.Payload.Chapters)
	}
	chapter := session.Payload.Chapters[0]
	if chapter.ID != "provided-chapter" || chapter.Title != "外传" || chapter.Location != 7 {
		t.Fatalf("chapter = %+v, want provided chapter unchanged", chapter)
	}
}

func TestBaselineNewSessionDeterministic(t *testing.T) {
	project, payload, source, translations := baselinePopulatedSessionInputs()
	first := NewSession(project, payload, source, translations)
	second := NewSession(project, payload, source, translations)

	assertBaselineEquivalentSessions(t, first, second)
}

func assertBaselineEquivalentSessions(t *testing.T, first, second *Session) {
	t.Helper()
	if first.Project != second.Project {
		t.Fatalf("projects differ: %+v vs %+v", first.Project, second.Project)
	}
	if first.Body.String() != second.Body.String() || first.WordCount != second.WordCount ||
		first.draftText() != second.draftText() {
		t.Fatalf("session text differs: %q/%d/%q vs %q/%d/%q",
			first.Body.String(), first.WordCount, first.draftText(),
			second.Body.String(), second.WordCount, second.draftText())
	}
	assertBaselineEquivalentChapters(t, first.Payload.Chapters, second.Payload.Chapters)
	if first.translator.Source.String() != second.translator.Source.String() ||
		first.translator.TranslationTotal != second.translator.TranslationTotal ||
		first.translator.TranslationDone != second.translator.TranslationDone {
		t.Fatal("translator initialization differs between identical sessions")
	}
	if !maps.Equal(first.translator.TranslationCache, second.translator.TranslationCache) ||
		!slices.Equal(first.translator.TranslationPlan, second.translator.TranslationPlan) {
		t.Fatal("translation plan or cache differs between identical sessions")
	}
}

func assertBaselineEquivalentChapters(t *testing.T, first, second []models.Chapter) {
	t.Helper()
	if len(first) != len(second) {
		t.Fatalf("chapter count differs: %d vs %d", len(first), len(second))
	}
	for index := range first {
		if first[index].Title != second[index].Title ||
			first[index].Location != second[index].Location {
			t.Fatalf("chapter %d differs: %+v vs %+v", index, first[index], second[index])
		}
	}
}

type baselineHost struct {
	ws           *workspace.Service
	window       *mygo.Window
	session      *Session
	errors       []string
	toasts       []string
	pushes       []string
	backs        []string
	exports      []models.Project
	fonts        []models.ReaderFontChoice
	displaySizes []float64
	bumps        []*ui.Signal[uint64]
	updates      int
	settingsSave int
}

func (h *baselineHost) Error(message string)          { h.errors = append(h.errors, message) }
func (h *baselineHost) invalidateSidebar()            {}
func (h *baselineHost) replaceProject(models.Project) {}
func (h *baselineHost) Workspace() *workspace.Service { return h.ws }
func (h *baselineHost) Update(fn func()) {
	h.updates++
	fn()
}
func (h *baselineHost) Window() *mygo.Window { return h.window }
func (h *baselineHost) Session() *Session    { return h.session }
func (h *baselineHost) Toast(message string) { h.toasts = append(h.toasts, message) }
func (h *baselineHost) runOnUI(fn func())    { fn() }
func (h *baselineHost) bumpSignal(sig *ui.Signal[uint64]) {
	h.bumps = append(h.bumps, sig)
	sig.Set(sig.Peek() + 1)
}
func (h *baselineHost) pushPage(path string) { h.pushes = append(h.pushes, path) }
func (h *baselineHost) goBack(route string)  { h.backs = append(h.backs, route) }
func (h *baselineHost) exportProjectBody(project models.Project) {
	h.exports = append(h.exports, project)
}
func (h *baselineHost) scheduleSettingsSave() { h.settingsSave++ }
func (h *baselineHost) setReaderFont(choice models.ReaderFontChoice) {
	h.fonts = append(h.fonts, choice)
}

func (h *baselineHost) setReaderDisplayTypography(size, _, _ float64) {
	h.displaySizes = append(h.displaySizes, size)
}

func TestBaselineSessionHostBoundaries(t *testing.T) {
	t.Run("body host", checkBaselineSessionBodyHost)
	t.Run("reader host", checkBaselineSessionReaderHost)
}

func checkBaselineSessionBodyHost(t *testing.T) {
	session := NewSession(models.Project{ID: "project-host"}, models.ProjectPayload{Manuscript: "正文尾段"}, "", nil)
	host := &baselineHost{session: session}
	t.Cleanup(session.stopSaveTimer)
	got, err := session.FullManuscript(host)
	if err != nil || got != "正文尾段" {
		t.Fatalf("FullManuscript = %q, %v", got, err)
	}
	session.BodyWindow = &workspace.BodyWindow{StartPage: 1}
	session.BodyError = "磁盘损坏"
	session.LoadEarlierPage(host)
	if len(host.errors) != 1 || session.bodyExpandError == "" {
		t.Fatalf("LoadEarlierPage errors = %v, bodyExpandError = %q", host.errors, session.bodyExpandError)
	}
	if !session.reportBodyExpansionProblem(host, workspace.BodyExpansionResult{Toast: "已有更早正文"}) {
		t.Fatal("reportBodyExpansionProblem ignored toast")
	}
	if len(host.toasts) != 1 {
		t.Fatalf("toasts = %v", host.toasts)
	}
}

func checkBaselineSessionReaderHost(t *testing.T) {
	session := NewSession(models.Project{ID: "project-reader"}, models.ProjectPayload{Manuscript: "第一段。"}, "", nil)
	var window mygo.Window
	host := &baselineHost{window: &window, session: session}
	session.reader.host = host
	t.Cleanup(session.stopSaveTimer)
	r := session.reader
	r.ToggleChapters()
	if !r.ReaderShowChapters || len(host.bumps) != 1 {
		t.Fatalf("ToggleChapters = %v bumps=%d", r.ReaderShowChapters, len(host.bumps))
	}
	r.SelectReaderFont("custom")
	r.DisplayTypography(18, 1.8, 10)
	if len(host.fonts) != 1 || host.fonts[0] != "custom" ||
		len(host.displaySizes) != 1 || host.displaySizes[0] != 18 || host.settingsSave != 2 {
		t.Fatalf("typography host state = fonts %v sizes %v saves %d", host.fonts, host.displaySizes, host.settingsSave)
	}
	r.SetBookmark()
	if len(session.Payload.ReaderBookmarks) != 1 || len(host.toasts) != 1 {
		t.Fatalf("SetBookmark bookmarks=%v toasts=%v", session.Payload.ReaderBookmarks, host.toasts)
	}
	r.ClearBookmark()
	if len(session.Payload.ReaderBookmarks) != 0 || len(host.toasts) != 2 {
		t.Fatalf("ClearBookmark bookmarks=%v toasts=%v", session.Payload.ReaderBookmarks, host.toasts)
	}
	r.ExportBody()
	r.GoTranslate()
	if len(host.exports) != 1 || len(host.pushes) != 1 || host.pushes[0] != routeTranslate(session.Project.ID) {
		t.Fatalf("reader navigation exports=%v pushes=%v", host.exports, host.pushes)
	}
}
