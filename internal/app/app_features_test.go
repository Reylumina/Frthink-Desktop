package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
)

func TestReaderTextWidthFitsThePage(t *testing.T) {
	a := newTestApp(t)
	var page, width float32
	tt := ui.NewTester(func() {
		page = a.pageWidth()
		width = a.readerTextWidth(false)
	}, 1000, 800)
	tt.Frame()
	if width > page-56 || width > 680 || width < 260 {
		t.Fatalf("reader width = %.1f page = %.1f", width, page)
	}
}

func TestTranslationBatchUsesProvider(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, _ := io.ReadAll(r.Body)
		if len(body) == 0 {
			t.Error("empty request")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"译文"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
	}))
	defer server.Close()

	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = server.URL
	provider.Model = "test-model"
	provider.MaxTokens = 256
	a.settings.Providers = []models.ProviderSetting{provider}
	a.settings.ActiveProviderID = provider.ID
	a.settings.TranslationProviderID = provider.ID
	a.settings.OwnerID = "test-owner"
	a.apiKeys[provider.ID] = "test-key"

	a.session.SourceEditor.Set("Hello world. This sentence is long enough to stand alone in the translation plan.")
	a.session.RebuildTranslationPlan()
	if len(a.session.TranslationPlan) == 0 {
		t.Fatal("empty plan")
	}
	a.session.StartTranslation(a, []int{0}, false)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && (a.session.TranslationRunning || len(a.session.Translations) == 0) {
		time.Sleep(10 * time.Millisecond)
	}
	if requests.Load() == 0 {
		t.Fatal("no translation request")
	}
	if len(a.session.Translations) != 1 || a.session.Translations[0].Payload != "译文" {
		t.Fatalf("translations = %+v", a.session.Translations)
	}
	stored, err := a.store.LoadTranslations(a.session.Project.ID)
	if err != nil || len(stored) != 1 || stored[0].Payload != "译文" {
		t.Fatalf("stored = %+v, err = %v", stored, err)
	}
}

func TestTranslationReplanKeepsHashes(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	hashA := models.ContentHash("A")
	hashB := models.ContentHash("B")
	s.Translations = []models.TranslationSegment{
		models.NewTranslationSegment(a.settings.OwnerID, s.Project.ID, hashA, 0, "甲"),
		models.NewTranslationSegment(a.settings.OwnerID, s.Project.ID, hashB, 1, "乙"),
	}
	s.applyTranslation(models.PlannedTranslation{Index: 0, Text: "X", Hash: models.ContentHash("X")}, "新", a.settings.OwnerID)
	if len(s.Translations) != 3 {
		t.Fatalf("translations = %+v", s.Translations)
	}
	for _, segment := range s.Translations {
		if segment.SourceHash == hashA && segment.Payload != "甲" {
			t.Fatalf("A was overwritten: %+v", segment)
		}
		if segment.SourceHash == hashB && segment.Payload != "乙" {
			t.Fatalf("B was overwritten: %+v", segment)
		}
	}
}

func TestMergeFullBackupSettings(t *testing.T) {
	a := newTestApp(t)
	a.settings.GlobalPreset = "本地预设"
	a.settings.Theme = models.ThemeDark
	a.settings.ReservedOutputTokens = 1111
	owner := a.settings.OwnerID
	raw := []byte(`{
		"globalPreset":"导入预设",
		"outputBudgetTokens":2222,
		"theme":"light",
		"ownerID":"other-owner",
		"skills":[{"id":"s1","name":"语气","prompt":"保持冷静","enabled":true}],
		"worldbooks":[{"id":"w1","title":"港城","content":"浓雾常年不散","enabled":true}],
		"corpusLibraries":[]
	}`)
	if err := a.mergeBackupSettings(raw); err != nil {
		t.Fatal(err)
	}
	if a.settings.GlobalPreset != "导入预设" || a.settings.ReservedOutputTokens != 2222 {
		t.Fatalf("settings = %+v", a.settings)
	}
	if a.settings.Theme != models.ThemeDark || a.settings.OwnerID != owner {
		t.Fatalf("protected settings changed: %+v", a.settings)
	}
	if len(a.settings.Skills) != 1 || a.settings.Skills[0].Content != "保持冷静" {
		t.Fatalf("skills = %+v", a.settings.Skills)
	}
	found := false
	for _, entry := range a.settings.UniverseEntries {
		if entry.ID == "w1" && entry.Body == "浓雾常年不散" && entry.Kind == models.UniverseWorldbook {
			found = true
		}
	}
	if !found {
		t.Fatalf("worldbook not merged: %+v", a.settings.UniverseEntries)
	}
	corpus := []byte(`{"enabled":true,"collections":[{"id":"c1","name":"对白","entries":[{"id":"e1","title":"短句","text":"原句"}]}]}`)
	if err := a.mergeBackupCorpus(corpus); err != nil {
		t.Fatal(err)
	}
	if !a.settings.CorpusEnabled || len(a.settings.CorpusLibraries) != 1 || len(a.settings.CorpusLibraries[0].Entries) != 1 {
		t.Fatalf("corpus = %+v", a.settings.CorpusLibraries)
	}
}

func TestWorldRefreshWindowUsesInputBudget(t *testing.T) {
	a := newTestApp(t)
	a.settings.InputBudgetTokens = 32768
	a.settings.ReservedOutputTokens = 32768
	size, overlap, err := a.worldRefreshWindow("deepseek-flash", nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if size < 1000 || size > 30000 || overlap < 200 || overlap >= size/2 {
		t.Fatalf("size=%d overlap=%d", size, overlap)
	}
	a.settings.InputBudgetTokens = 8000
	smaller, smallOverlap, err := a.worldRefreshWindow("deepseek-flash", nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if smaller >= size || smallOverlap >= overlap {
		t.Fatalf("smaller=%d/%d size=%d/%d", smaller, smallOverlap, size, overlap)
	}
}

func TestWorldRefreshUsesProvider(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "某人在某城守夜") {
			t.Errorf("world refresh prompt missing manuscript: %s", body)
		}
		content, _ := json.Marshal(`{"characters":[{"name":"某人","identity":"守夜人","aliases":["阿昭"],"personal_memory":"守过三次夜","relationship_attitudes":"信任配角甲"}],"style_notes":"短句收束。","plot_events":"某人在某城守门。"}`)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%s},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`, content)
	}))
	defer server.Close()

	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = server.URL
	provider.Model = "test-model"
	provider.MaxTokens = 512
	a.settings.Providers = []models.ProviderSetting{provider}
	a.settings.ActiveProviderID = provider.ID
	a.apiKeys[provider.ID] = "test-key"
	text := "某人在某城守夜。门外有人停下。"
	a.session.Editor.Set(text)

	a.startWorldRefresh(a.session)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && a.worldTask.active() {
		time.Sleep(10 * time.Millisecond)
	}
	if requests.Load() == 0 || a.worldTask.active() {
		t.Fatalf("requests=%d refreshing=%v", requests.Load(), a.worldTask.active())
	}
	cards := a.session.Payload.World.Characters
	if len(cards) != 1 || cards[0].Name != "某人" || cards[0].Identity != "守夜人" ||
		cards[0].PersonalMemory != "守过三次夜" || cards[0].RelationshipAttitudes != "信任配角甲" {
		t.Fatalf("cards=%+v", cards)
	}
	if a.session.Payload.World.RefreshedUpTo != len([]rune(text)) {
		t.Fatalf("refreshedUpTo=%d want %d", a.session.Payload.World.RefreshedUpTo, len([]rune(text)))
	}
	if a.session.Payload.World.StyleNotes != "短句收束。" {
		t.Fatalf("style notes=%q", a.session.Payload.World.StyleNotes)
	}
	if len(a.session.Payload.World.AnalysisSegments) != 1 ||
		!a.session.Payload.World.AnalysisWorldRefreshComplete ||
		a.session.Payload.World.AnalysisSourceCodePointCount != len([]rune(text)) {
		t.Fatalf("analysis state=%+v", a.session.Payload.World)
	}
}

func TestWorldRefreshCanBeCancelled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
	}))
	defer server.Close()

	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = server.URL
	provider.Model = "test-model"
	provider.MaxTokens = 256
	a.settings.Providers = []models.ProviderSetting{provider}
	a.settings.ActiveProviderID = provider.ID
	a.apiKeys[provider.ID] = "test-key"
	a.session.Editor.Set("某人在某城守夜。")
	a.router.Push("/world/" + a.session.Project.ID)
	tt.Frame()

	a.startWorldRefresh(a.session)
	tt.Frame()
	if !tt.HasText("停止") {
		t.Fatalf("stop action missing; texts = %q", tt.Texts())
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !a.worldTask.active() {
		time.Sleep(5 * time.Millisecond)
	}
	if !a.worldTask.active() {
		t.Fatal("refresh did not start")
	}
	started := time.Now()
	a.cancelWorldRefresh()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && a.worldTask.active() {
		time.Sleep(5 * time.Millisecond)
	}
	if a.worldTask.active() {
		t.Fatal("refresh did not stop")
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("cancel took %s", elapsed)
	}
	if len(a.session.Payload.World.Characters) != 0 {
		t.Fatalf("cards=%+v", a.session.Payload.World.Characters)
	}
}

func TestWorldRefreshParseAndMerge(t *testing.T) {
	payload, err := parseWorldRefresh("```json\n{\"characters_list\":[{\"name\":\"某人\",\"aliases\":[\"阿昭\"]}],\"styleNotes\":\"短句。\"}\n```")
	if err != nil {
		t.Fatal(err)
	}
	world := models.WorldBook{Characters: []models.CharacterCard{models.NewCharacterCard("阿昭")}}
	added, updated := mergeWorldRefresh(&world, payload)
	if added != 0 || updated != 1 {
		t.Fatalf("added=%d updated=%d", added, updated)
	}
	if world.Characters[0].Name != "阿昭" || len(world.Characters[0].Aliases) != 0 {
		t.Fatalf("character=%+v", world.Characters[0])
	}
	if world.StyleNotes != "短句。" {
		t.Fatalf("style=%q", world.StyleNotes)
	}
	if _, err := parseWorldRefresh("no json here"); err == nil {
		t.Fatal("expected parse failure")
	}
	empty, err := parseWorldRefresh(`{"characters":[]}`)
	if err != nil || len(empty.Characters) != 0 {
		t.Fatalf("empty payload=%+v err=%v", empty, err)
	}
}

func TestWorldRefreshChunksResumeAndOverlap(t *testing.T) {
	text := strings.Repeat("雨", 45000)
	chunks := worldRefreshChunks(text, 0, 20000, 1200)
	if len(chunks) != 3 {
		t.Fatalf("chunks=%d", len(chunks))
	}
	totalRunes := len([]rune(text))
	if chunks[0].start != 0 || chunks[len(chunks)-1].end != totalRunes {
		t.Fatalf("chunks=%+v", chunks)
	}
	for i, chunk := range chunks {
		if chunk.end-chunk.start > 20000 {
			t.Fatalf("chunk %d too large: %d", i, chunk.end-chunk.start)
		}
		if got := len([]rune(chunk.textFrom(text))); got != chunk.end-chunk.start {
			t.Fatalf("chunk %d text has %d runes, range says %d", i, got, chunk.end-chunk.start)
		}
		if i > 0 && chunk.start >= chunks[i-1].end {
			t.Fatalf("chunk %d does not overlap: %+v", i, chunks)
		}
	}
	resumed := worldRefreshChunks(text, 19000, 20000, 1200)
	if len(resumed) == 0 || resumed[0].start != 19000 || resumed[len(resumed)-1].end != totalRunes {
		t.Fatalf("resumed=%+v", resumed)
	}
}

func TestWorldPageBuilds(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	if a.session == nil {
		t.Fatal("session was not created")
	}
	a.router.Push("/world/" + a.session.Project.ID)
	tt.Frame()
	if !tt.HasText("世界") || !tt.HasText("概览") || !tt.HasText("从正文提取设定") {
		t.Fatalf("world texts = %q", tt.Texts())
	}
	a.setWorldSection("人物卡")
	a.Invalidate()
	tt.Frame()
	if !tt.HasText("人物卡") {
		t.Fatalf("character section texts = %q", tt.Texts())
	}
	a.setWorldSection("世界书")
	a.Invalidate()
	tt.Frame()
	if !tt.HasText("世界书") {
		t.Fatalf("worldbook section texts = %q", tt.Texts())
	}
	a.setWorldSection("模板与规则")
	a.Invalidate()
	tt.Frame()
	if !tt.HasText("长期规则") || !tt.HasText("仿写模板") {
		t.Fatalf("style section texts = %q", tt.Texts())
	}
}

func TestArchiveImportAddsBook(t *testing.T) {
	a := newTestApp(t)
	project, err := a.store.CreateProject("原书")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := a.store.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	payload.Manuscript = "导入正文"
	translation := models.NewTranslationSegment("owner", project.ID, models.ContentHash("Source."), 0, "译文。")
	data, err := frarchive.ExportProjectJSON(project, payload, nil, "Source.", []models.TranslationSegment{translation}, json.RawMessage(`{"atNodeID":"n1"}`), json.RawMessage(`{"rootNodeID":"root"}`))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "book.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	backups, err := frarchive.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := a.applyArchive(backups)
	if err != nil {
		t.Fatal(err)
	}
	if imported != 1 {
		t.Fatalf("imported = %d", imported)
	}
	projects, err := a.store.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 2 {
		t.Fatalf("projects = %d", len(projects))
	}
	var importedID string
	for _, item := range projects {
		if item.Title == "原书" && item.ID != project.ID {
			importedID = item.ID
		}
	}
	if importedID == "" {
		t.Fatalf("imported book not found: %+v", projects)
	}
	loaded, err := a.store.LoadPayload(importedID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manuscript != "导入正文" {
		t.Fatalf("manuscript = %q", loaded.Manuscript)
	}
	source, err := a.store.LoadSource(importedID)
	if err != nil || source != "Source." {
		t.Fatalf("source = %q, err = %v", source, err)
	}
	translations, err := a.store.LoadTranslations(importedID)
	if err != nil || len(translations) != 1 || translations[0].Project != importedID || translations[0].Owner != a.settings.OwnerID {
		t.Fatalf("translations = %+v, err = %v", translations, err)
	}
	narrativeData, err := a.store.LoadNarrative(importedID)
	if err != nil || !strings.Contains(string(narrativeData), `"atNodeID": "n1"`) {
		t.Fatalf("narrative = %s, err = %v", narrativeData, err)
	}
	graphData, err := a.store.LoadStoryGraph(importedID)
	if err != nil || !strings.Contains(string(graphData), `"rootNodeID": "root"`) {
		t.Fatalf("story graph = %s, err = %v", graphData, err)
	}
}

func TestTranslationPageBuilds(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.session.SourceEditor.Set("第一句。第二句。这是一个足够长的句子，用来测试翻译分段列表。")
	a.session.RebuildTranslationPlan()
	a.router.Push("/translate/" + a.session.Project.ID)
	tt.Frame()
	if !tt.HasText("翻译") || !tt.HasText("翻译全部") || !tt.HasText("原文") {
		t.Fatalf("translation texts = %q", tt.Texts())
	}
	if len(a.session.TranslationPlan) == 0 {
		t.Fatal("plan is empty")
	}
	if !tt.HasText("第 1 段") {
		t.Fatalf("segment row missing; texts = %q", tt.Texts())
	}
	mid := ui.NewTester(a.View, 900, 700)
	mid.Frame()
	if !mid.HasText("翻译全部") || !mid.HasText("返回创作") {
		t.Fatalf("mid-width translation texts = %q", mid.Texts())
	}
}

func TestReaderAndTranslationShareTabs(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.session.Editor.Set("序章\n正文。\n")
	a.session.SaveNow(a)
	a.router.Push("/read/" + a.session.Project.ID)
	tt.Frame()
	if err := tt.Click("翻译"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/translate/"+a.session.Project.ID {
		t.Fatalf("translation tab path = %q", a.router.Path())
	}
}

func TestReaderPageBuilds(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.session.Editor.Set("序章\n正文。\n第一章 开始\n内容。\n")
	a.session.SaveNow(a)
	a.router.Push("/read/" + a.session.Project.ID)
	tt.Frame()
	if !tt.HasText("阅读") || !tt.HasText("目录") || !tt.HasText("序章") {
		t.Fatalf("reader texts = %q", tt.Texts())
	}
	a.session.SetReaderQuery("正文")
	tt.Frame()
	if len(a.session.ReaderMatches) != 1 {
		t.Fatalf("matches = %v", a.session.ReaderMatches)
	}
	mid := ui.NewTester(a.View, 900, 700)
	mid.Frame()
	if !mid.HasText("目录") || !mid.HasText("阅读") {
		t.Fatalf("mid-width reader texts = %q", mid.Texts())
	}
}

func TestReaderDisplayPopoverFontAndSwitch(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.session.Editor.Set("序章\n正文。\n")
	a.session.SaveNow(a)
	a.router.Push("/read/" + a.session.Project.ID)
	tt.Frame()

	if err := tt.Click("阅读显示"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, label := range []string{
		models.ReaderFontSystemDefault.Title(),
		models.ReaderFontWenkai.Title(),
		models.ReaderFontSerif.Title(),
		models.ReaderFontSans.Title(),
		"护眼深色纸张",
	} {
		if !tt.HasText(label) {
			t.Fatalf("expected %q in reader display popover, got %q", label, tt.Texts())
		}
	}
	rect, ok := tt.Find("护眼深色纸张")
	if !ok {
		t.Fatal("missing 护眼深色纸张 text node")
	}
	if rect.H > 28 {
		t.Fatalf("护眼深色纸张 wrapped vertically: height=%.1f", rect.H)
	}
	if err := tt.Click(models.ReaderFontWenkai.Title()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.ReaderFont != models.ReaderFontWenkai {
		t.Fatalf("ReaderFont = %q, want %q", a.settings.ReaderFont, models.ReaderFontWenkai)
	}
}
