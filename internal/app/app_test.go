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
	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
	"frthink/internal/core/store"
	"frthink/internal/design"
	"frthink/internal/version"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	root := t.TempDir()
	st, err := store.New(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := New(st)
	// A pending autosave would write into the temporary directory while the test ends,
	// which makes TempDir cleanup report "directory is not empty".
	t.Cleanup(func() {
		if a.session != nil {
			a.session.stopSaveTimer()
			// An in-flight autosave can land after the test ends and make the
			// temporary directory fail to remove; let it finish first.
			deadline := time.Now().Add(2 * time.Second)
			for a.session.saving && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
		}
		a.stopSettingsTimer()
	})
	return a
}

func TestShelfAndWriterBuild(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	if !tt.HasText(version.AppName) || !tt.HasText("书架") {
		t.Fatalf("shelf texts = %q", tt.Texts())
	}
	newBook(t, tt)
	tt.Frame()
	if !tt.HasText("码字机") {
		t.Fatalf("writer texts = %q", tt.Texts())
	}
	if !tt.HasText("发送") {
		t.Fatalf("composer missing; texts = %q", tt.Texts())
	}
	if a.session == nil {
		t.Fatal("session was not created")
	}
}

func TestReaderTextWidthFitsThePage(t *testing.T) {
	a := newTestApp(t)
	var page, width float32
	tt := ui.NewTester(func(c *ui.Context) {
		page = a.pageWidth(c)
		width = a.readerTextWidth(c, false)
	}, 1000, 800)
	tt.Frame()
	if width > page-56 || width > 680 || width < 260 {
		t.Fatalf("reader width = %.1f page = %.1f", width, page)
	}
}

func TestToastAppears(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	a.Toast("已保存")
	tt.Frame()
	if !tt.HasText("已保存") {
		t.Fatalf("toast texts = %q", tt.Texts())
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

func TestNarrativePageEditsState(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.router.Push("/narrative/" + a.session.Project.ID)
	tt.Frame()
	if !tt.HasText("剧情线") || !tt.HasText("写作规则") || !tt.HasText("词条与事实") {
		t.Fatalf("narrative texts = %q", tt.Texts())
	}

	a.narrativeDirective = "禁止现代网络流行语"
	if err := tt.Click("添加写作规则"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.narrativeEntityName = "某人"
	if err := tt.Click("记下"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.narrativeFactValue = "栈桥"
	clickOnLongPage(t, tt, "记录事实")
	a.narrativeThreadGoal = "锈锚"
	clickOnLongPage(t, tt, "新建伏笔")

	state := a.session.NarrativeState
	if len(state.DirectiveLedger.ActiveDirectives("", "", nil)) != 1 {
		t.Fatalf("directives = %+v", state.DirectiveLedger.Directives)
	}
	pages := sortedEntityPages(state)
	if len(pages) != 1 || len(state.FactsFor(pages[0].ID)) != 1 {
		t.Fatalf("pages = %+v facts = %+v", pages, state.ActiveFacts)
	}
	if fact := state.FactsFor(pages[0].ID)[0]; fact.Attribute != "location" {
		t.Fatalf("fact attribute = %q", fact.Attribute)
	}
	if len(state.Threads) != 1 {
		t.Fatalf("threads = %+v", state.Threads)
	}
	data, err := a.store.LoadNarrative(a.session.Project.ID)
	if err != nil || len(data) == 0 {
		t.Fatalf("narrative file = %s, err = %v", data, err)
	}
	graphData, err := a.store.LoadStoryGraph(a.session.Project.ID)
	if err != nil || len(graphData) == 0 {
		t.Fatalf("story graph file = %s, err = %v", graphData, err)
	}
	if len(a.session.NarrativeGraph.Nodes) < 5 {
		t.Fatalf("graph nodes = %d", len(a.session.NarrativeGraph.Nodes))
	}
	parent := a.session.NarrativeGraph.HeadNodeID
	a.session.BranchNarrative(a, parent, "夜探支线", "从当前头节点分叉")
	if len(a.session.NarrativeGraph.Nodes) != 6 {
		t.Fatalf("branch nodes = %d", len(a.session.NarrativeGraph.Nodes))
	}
	branchID := a.session.NarrativeGraph.HeadNodeID
	if branchID == parent || a.session.NarrativeGraph.Nodes[branchID].BranchLabel != "夜探支线" {
		t.Fatalf("branch = %+v", a.session.NarrativeGraph.Nodes[branchID])
	}
	a.session.CheckoutNarrative(a, parent)
	if a.session.NarrativeGraph.HeadNodeID != parent || len(a.session.NarrativeState.ActiveFacts) == 0 {
		t.Fatalf("checkout state = %+v head = %s", a.session.NarrativeState, a.session.NarrativeGraph.HeadNodeID)
	}
}

func TestNarrativeExtractionUsesProvider(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "只记录已经发生") {
			t.Errorf("extraction prompt missing: %s", body)
		}
		content, _ := json.Marshal(`{"todo":["下一章让某人出海"],"facts":[{"entity_id":"c1","attribute":"location","value":"栈桥","quote":"栈桥"}]}`)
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
	provider.MaxTokens = 256
	a.settings.Providers = []models.ProviderSetting{provider}
	a.settings.ActiveProviderID = provider.ID
	a.apiKeys[provider.ID] = "test-key"
	a.session.Editor.Set("某人走上栈桥。")

	before := len(a.session.NarrativeGraph.Nodes)
	a.extractNarrative(a.session)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && a.narrativeExtracting {
		time.Sleep(10 * time.Millisecond)
	}
	if requests.Load() == 0 {
		t.Fatal("no extraction request")
	}
	if a.narrativeExtracting {
		t.Fatal("extraction did not finish")
	}
	if len(a.session.NarrativeGraph.Nodes) != before+1 {
		t.Fatalf("nodes = %d", len(a.session.NarrativeGraph.Nodes))
	}
	facts := a.session.NarrativeState.ActiveFacts
	if len(facts) != 1 {
		t.Fatalf("facts = %+v", facts)
	}
	for _, fact := range facts {
		if fact.Authority != narrative.AuthorityCanon {
			t.Fatalf("fact = %+v", fact)
		}
	}
	if !strings.Contains(a.narrativeExtractStatus, "未采用计划 1") {
		t.Fatalf("status = %q", a.narrativeExtractStatus)
	}
}

func TestWriterRefoldsLongHistory(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	long := strings.Repeat("旧稿内容。", 900)
	history := make([]models.ChatMessage, 0, 16)
	for i := 0; i < 8; i++ {
		history = append(history, models.NewChatMessage(models.RoleUser, long))
		history = append(history, models.NewChatMessage(models.RoleAssistant, long))
	}
	messages := a.session.requestMessagesWithBudget(a, history, llm.Budget{
		ContextWindow: 128000, InputBudget: 12000, EffectiveInputBudget: 12000,
	})
	joined := ""
	for _, message := range messages {
		joined += message.Content + "\n"
	}
	if !strings.Contains(joined, "已折叠步骤") {
		t.Fatal("long history was not refolded")
	}
}

func TestWriterPromptIncludesLexicalPrefetch(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Payload.BodyPromptTailCodePoints = 100
	s.Editor.Set("某人把铜钥匙藏在旧码头。\n" + strings.Repeat("无关的天气。\n", 40) + "某人走上栈桥。")
	s.ApplyNarrative(a, narrative.PlotNodeDelta{
		EntityPageUpserts: []narrative.EntityPage{
			narrative.NewEntityPage("c1", narrative.EntityCharacter, "某人"),
		},
	})
	messages := s.requestMessagesFor(a, []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "铜钥匙在哪里？"),
	})
	joined := ""
	for _, message := range messages {
		joined += message.Content + "\n"
	}
	if !strings.Contains(joined, "自动预检早期正文片段") || !strings.Contains(joined, "铜钥匙") {
		t.Fatalf("lexical prefetch missing: %s", joined)
	}
}

func TestWriterPromptIncludesPreservedStyle(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Payload.World.StyleTemplate = "短句冷峻"
	s.Payload.World.StyleNotes = "少用形容词"
	centroid := models.CorpusEntry{
		ID: "centroid", Title: "质心段·动作短句", Category: "仿写样本",
		Text: "雨声压在屋檐下。她没有回头。刀锋擦过石阶。",
	}
	s.NarrativeState.PreservedStyle = narrative.PreservedStyleDistillation{
		StyleTemplate: "短句冷峻", StyleNotes: "少用形容词",
		CentroidExemplar: &centroid, Exemplars: []models.CorpusEntry{centroid},
	}
	messages := s.requestMessagesFor(a, []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "接着写"),
	})
	joined := ""
	for _, message := range messages {
		joined += message.Content + "\n"
	}
	for _, want := range []string{"【文风笔记】", "少用形容词", `index="centroid"`, "严禁续写"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("preserved style missing %q: %s", want, joined)
		}
	}
}

func TestEnsureNarrativeGraphSeedsLegacyWorld(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Payload.World.LongTermRules = "全书保持第一人称限知视角。"
	s.Payload.World.StyleTemplate = "短句冷峻"
	s.Payload.World.StyleNotes = "少用形容词"
	card := models.NewCharacterCard("某人")
	card.Identity = "旧书店店主"
	card.Goals = "找回密信"
	card.PersonalMemory = "某门大火那晚他在场。"
	s.Payload.World.Characters = []models.CharacterCard{card}
	s.Payload.World.WorldbookEntries = []models.WorldbookEntry{{
		ID: "lore1", Title: "雾港", Body: "常年浓雾。", Enabled: true, UpdatedAt: models.Now(),
	}}
	s.Payload.World.OpenThreads = []models.PlotThread{{
		ID: "t1", Title: "密信", Obligation: "送到某门", RelatedCharacters: []string{"某人"},
		Status: models.PlotThreadOpen, UpdatedAt: models.Now(),
	}}

	s.EnsureNarrativeGraph(a)
	state := s.NarrativeState
	if len(state.EntityPages) != 2 || len(state.DirectiveLedger.Directives) != 1 {
		t.Fatalf("state = entities=%d directives=%d", len(state.EntityPages), len(state.DirectiveLedger.Directives))
	}
	if len(state.ActiveFacts) == 0 || len(state.EpistemicBeliefs) != 1 || len(state.Threads) != 1 {
		t.Fatalf("state = facts=%d beliefs=%d threads=%d", len(state.ActiveFacts), len(state.EpistemicBeliefs), len(state.Threads))
	}
	if state.PreservedStyle.StyleTemplate != "短句冷峻" || state.PreservedStyle.StyleNotes != "少用形容词" {
		t.Fatalf("style = %+v", state.PreservedStyle)
	}
	if len(s.NarrativeGraph.Nodes[s.NarrativeGraph.RootNodeID].Delta.EntityPageUpserts) != 2 {
		t.Fatalf("root delta was not seeded")
	}
	narrativeData, err := a.store.LoadNarrative(s.Project.ID)
	if err != nil || !strings.Contains(string(narrativeData), "某人") {
		t.Fatalf("narrative was not saved: %s err=%v", narrativeData, err)
	}
	before := len(state.EntityPages)
	s.EnsureNarrativeGraph(a)
	if len(s.NarrativeState.EntityPages) != before {
		t.Fatalf("legacy seed ran twice")
	}
}

func TestWriterRunsNativeReadToolLoop(t *testing.T) {
	var requests atomic.Int32
	var sawToolResult atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := requests.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "grep_manuscript") {
			t.Errorf("tool declaration missing: %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		if count == 1 {
			_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"","tool_calls":[{"id":"call_1","function":{"name":"grep_manuscript","arguments":"{\"pattern\":\"栈桥\"}"}}]},"finish_reason":"tool_calls"}]}`)
			return
		}
		if strings.Contains(string(body), "tool_call_id") && strings.Contains(string(body), "栈桥") {
			sawToolResult.Store(true)
		}
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"某人在栈桥停下。"},"finish_reason":"stop"}]}`)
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
	a.settings.NativeReadTools = true
	a.apiKeys[provider.ID] = "test-key"
	a.session.Editor.Set("某人走上栈桥。")
	a.session.Draft = "接下去"
	a.session.Send(a)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && a.session.Streaming {
		time.Sleep(10 * time.Millisecond)
	}
	if a.session.Streaming {
		t.Fatal("tool generation did not finish")
	}
	if requests.Load() < 2 {
		t.Fatalf("requests = %d", requests.Load())
	}
	if !sawToolResult.Load() {
		t.Fatal("second request did not carry the tool result")
	}
	last := a.session.Payload.Messages[len(a.session.Payload.Messages)-1]
	if !strings.Contains(last.Content(), "栈桥停下") {
		t.Fatalf("final content = %q", last.Content())
	}
}

func TestNarrativeSelfCheckAndCleanup(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	page := narrative.NewEntityPage(models.NewID(), narrative.EntityCharacter, "某人")
	page.Summary = strings.Repeat("长", 401)
	page.HardBoundaries = []string{"不杀人", "不杀人"}
	s.ApplyNarrative(a, narrative.PlotNodeDelta{EntityPageUpserts: []narrative.EntityPage{page}})
	s.Editor.Set(strings.Repeat("夜风穿过空街。", 10) + "某种程度某种程度某种程度某种程度")
	a.router.Push("/style/" + s.Project.ID)
	settlePage(tt)
	clickOnLongPage(t, tt, "检查末尾行文")
	if s.StyleReport == nil || len(s.StyleReport.FlaggedSpans) == 0 {
		t.Fatalf("style report = %+v", s.StyleReport)
	}
	narrativeData, err := a.store.LoadNarrative(s.Project.ID)
	if err != nil || !strings.Contains(string(narrativeData), "latestStyleLint") {
		t.Fatalf("style report was not persisted: %s err=%v", narrativeData, err)
	}
	a.router.Push("/audit/" + s.Project.ID)
	settlePage(tt)
	if err := tt.Click("开始核查"); err != nil {
		t.Fatal(err)
	}
	if s.DreamingReport == nil {
		t.Fatal("no audit report")
	}
	foundBloat := false
	for _, finding := range s.DreamingReport.Findings {
		if finding.Kind == narrative.DreamingEntityPageBloat {
			foundBloat = true
		}
	}
	if !foundBloat {
		t.Fatalf("findings = %+v", s.DreamingReport.Findings)
	}
	before := len(s.NarrativeGraph.Nodes)
	if err := tt.Click(fmt.Sprintf("一键安全整理（%d 项）", len(s.DreamingReport.Findings))); err != nil {
		t.Fatal(err)
	}
	if len(s.NarrativeGraph.Nodes) != before+1 {
		t.Fatalf("nodes = %d", len(s.NarrativeGraph.Nodes))
	}
	if len([]rune(s.NarrativeState.EntityPages[page.ID].Summary)) != 360 {
		t.Fatalf("summary = %d", len([]rune(s.NarrativeState.EntityPages[page.ID].Summary)))
	}
}

func TestBodyWindowSaveAndReopen(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	text := strings.Repeat("甲", store.BodyPageSize*2) + "旧尾部"
	s.Editor.Set(text)
	s.SaveNow(a)
	project := s.Project
	a.CloseProject()
	a.loadProject(project)
	s = a.session
	if s.BodyWindow == nil {
		t.Fatal("large book did not open as a window")
	}
	if s.WordCount != len([]rune(text)) {
		t.Fatalf("word count = %d", s.WordCount)
	}
	if len(s.Editor.String()) >= len(text) {
		t.Fatalf("editor loaded the whole book: %d", len(s.Editor.String()))
	}
	full, err := s.FullManuscript(a)
	if err != nil || full != text {
		t.Fatalf("full len=%d err=%v", len(full), err)
	}
	if s.BodyWindow.StartPage > 0 {
		before := len([]rune(s.Editor.String()))
		s.LoadEarlierPage(a)
		if s.BodyWindow.StartPage != 0 || len([]rune(s.Editor.String())) <= before {
			t.Fatalf("earlier page was not loaded: start=%d", s.BodyWindow.StartPage)
		}
		if full, err := s.FullManuscript(a); err != nil || full != text {
			t.Fatalf("full after loading earlier page len=%d err=%v", len(full), err)
		}
	}
	if err := a.ensurePayloadBody(&s.Payload, project.ID); err != nil || s.Payload.Manuscript != text {
		t.Fatalf("export body len=%d err=%v", len(s.Payload.Manuscript), err)
	}
	s.Payload.Manuscript = ""
	s.Editor.Set(s.Editor.String() + "新结尾")
	s.SaveNow(a)
	a.CloseProject()
	a.loadProject(project)
	full, err = a.session.FullManuscript(a)
	if err != nil || full != text+"新结尾" {
		t.Fatalf("after reopen len=%d err=%v tail=%q", len(full), err, full[len(full)-20:])
	}
}

func TestBodyWindowBlocksSaveWhenPagesCorrupt(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Editor.Set(strings.Repeat("甲", store.BodyPageSize*3))
	s.SaveNow(a)
	project := s.Project
	a.CloseProject()
	if err := os.Remove(filepath.Join(a.store.ProjectDir(project.ID), "body.meta.json")); err != nil {
		t.Fatal(err)
	}
	a.loadProject(project)
	if a.session.BodyError == "" {
		t.Fatal("missing meta was not reported")
	}
	a.session.SaveNow(a)
	page, exists, err := a.store.LoadBodyPage(project.ID, 0)
	if err != nil || !exists || page == "" {
		t.Fatalf("page was lost exists=%v err=%v", exists, err)
	}
}

func TestNarrativeEntityExtractionUsesProvider(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "设定整理编辑") {
			t.Errorf("entity prompt missing: %s", body)
		}
		content, _ := json.Marshal(`{"entities":[{"kind":"character","name":"某人","summary":"守夜人","voice_profile":"低沉"}]}`)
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
	provider.MaxTokens = 256
	a.settings.Providers = []models.ProviderSetting{provider}
	a.settings.ActiveProviderID = provider.ID
	a.apiKeys[provider.ID] = "test-key"
	a.session.Editor.Set("某人是守夜人。")

	before := len(a.session.NarrativeGraph.Nodes)
	a.extractNarrativeEntities(a.session)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && a.entityExtracting {
		time.Sleep(10 * time.Millisecond)
	}
	if requests.Load() == 0 || a.entityExtracting {
		t.Fatalf("requests=%d extracting=%v", requests.Load(), a.entityExtracting)
	}
	pages := sortedEntityPages(a.session.NarrativeState)
	if len(pages) != 1 || pages[0].Name != "某人" || pages[0].Summary != "守夜人" {
		t.Fatalf("pages = %+v", pages)
	}
	if len(a.session.NarrativeGraph.Nodes) != before+1 || !strings.Contains(a.entityExtractStatus, "新增 1") {
		t.Fatalf("nodes=%d status=%q", len(a.session.NarrativeGraph.Nodes), a.entityExtractStatus)
	}
}

func TestStoryChoiceGenerationUsesProvider(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"temperature":0.75`) {
			t.Errorf("choice temperature missing: %s", body)
		}
		content, _ := json.Marshal(`{"choices":[{"title":"截停城门","direction":"某人扣住绞盘","tension_hook":"守卒示警","involved_entity_ids":["c1"]},{"title":"交出密信","direction":"某人把信交给旧友"}]}`)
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
	provider.MaxTokens = 256
	a.settings.Providers = []models.ProviderSetting{provider}
	a.settings.ActiveProviderID = provider.ID
	a.apiKeys[provider.ID] = "test-key"
	a.session.Editor.Set("某人站在城门前。")
	a.storyChoicesOpen = true
	a.suggestStoryChoices(a.session)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && a.storyChoicesLoading {
		time.Sleep(10 * time.Millisecond)
	}
	if requests.Load() == 0 || a.storyChoicesLoading || len(a.storyChoices) != 2 {
		t.Fatalf("requests=%d loading=%v choices=%+v", requests.Load(), a.storyChoicesLoading, a.storyChoices)
	}
	tt.Frame()
	if !tt.HasText("剧情走向") || !tt.HasText("截停城门") || !tt.HasText("直接续写") {
		t.Fatalf("choice panel texts = %q", tt.Texts())
	}
	narrow := ui.NewTester(a.View, 640, 430)
	narrow.Frame()
	if !narrow.HasText("剧情走向") || !narrow.HasText("直接续写") {
		t.Fatalf("narrow choice panel texts = %q", narrow.Texts())
	}
	if narrow.HasText("发送") {
		t.Fatal("narrow choice panel should own the conversation area")
	}
}

func TestSettingsOpensSkillsAsASecondaryPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/settings")
	tt.Frame()
	if err := tt.Click("提示词与资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/materials" {
		t.Fatalf("writing section path = %q", a.router.Path())
	}
	if !tt.HasText("全局写作基准") || !tt.HasText("语料收集库") {
		t.Fatalf("writing overview texts = %q", tt.Texts())
	}
	if err := tt.Click("全局预设与技能"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/materials/skills" {
		t.Fatalf("skills page path = %q", a.router.Path())
	}
	if !tt.HasText("全局预设") {
		t.Fatalf("skills page texts = %q", tt.Texts())
	}
	a.router.Replace("/settings")
	tt.Frame()
	if a.router.Path() != "/settings" {
		t.Fatalf("model section path = %q", a.router.Path())
	}
}

func TestUniverseAndSkillsPages(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.settings.UniverseEntries = []models.UniverseEntry{{
		ID: "universe-test", Title: "某城约定", Kind: models.UniversePreset,
		Body: "第三人称限知。", Enabled: true, UpdatedAt: models.Now(),
	}}
	a.universeSelected = "universe-test"
	a.router.Replace("/universe")
	tt.Frame()
	if !tt.HasText("宇宙") || !tt.HasText("新建宇宙资料") || !tt.HasText("全局预设") {
		t.Fatalf("universe texts = %q", tt.Texts())
	}
	before := len(a.settings.UniverseEntries)
	if err := tt.Click("新建宇宙资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.settings.UniverseEntries) != before+1 || a.universeSelected == "" {
		t.Fatalf("entries=%d selected=%q", len(a.settings.UniverseEntries), a.universeSelected)
	}
	entry := a.universeEntry(a.universeSelected)
	if entry == nil {
		t.Fatal("new universe entry missing")
	}
	entry.Title = "雨夜约定"
	a.saveUniverseEntry(entry)
	a.toggleUniverseEntry(*entry, true)
	if !containsString(a.session.Payload.EnabledUniverseEntryIDs, a.universeSelected) {
		t.Fatal("universe entry was not enabled for the open project")
	}

	a.skillsSelected = ""
	a.router.Replace("/materials/skills")
	tt.Frame()
	if !tt.HasText("全局预设与技能") || !tt.HasText("全局预设") || !tt.HasText("去 AI 味规则") {
		t.Fatalf("skills texts = %q", tt.Texts())
	}
	skillsBefore := len(a.settings.Skills)
	if err := tt.Click("新建技能"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.settings.Skills) != skillsBefore+1 {
		t.Fatalf("skills=%d want %d", len(a.settings.Skills), skillsBefore+1)
	}
}

func TestGlobalLibraryPagesWithoutBook(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/universe")
	tt.Frame()
	if !tt.HasText("还没有宇宙资料") || !tt.HasText("新建宇宙资料") {
		t.Fatalf("universe empty texts = %q", tt.Texts())
	}
	a.router.Replace("/materials/skills")
	tt.Frame()
	if !tt.HasText("全局预设与技能") || !tt.HasText("全局预设") {
		t.Fatalf("skills texts = %q", tt.Texts())
	}
}

func TestWorldRefreshWindowUsesInputBudget(t *testing.T) {
	a := newTestApp(t)
	a.settings.InputBudgetTokens = 32768
	a.settings.ReservedOutputTokens = 30000
	size, overlap, err := a.worldRefreshWindow(models.ProviderSetting{Model: "deepseek-flash"}, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if size < 1000 || size > 30000 || overlap < 200 || overlap >= size/2 {
		t.Fatalf("size=%d overlap=%d", size, overlap)
	}
	a.settings.InputBudgetTokens = 8000
	smaller, smallOverlap, err := a.worldRefreshWindow(models.ProviderSetting{Model: "deepseek-flash"}, nil, "", "")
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
	for time.Now().Before(deadline) && a.worldRefreshing {
		time.Sleep(10 * time.Millisecond)
	}
	if requests.Load() == 0 || a.worldRefreshing {
		t.Fatalf("requests=%d refreshing=%v", requests.Load(), a.worldRefreshing)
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
	for time.Now().Before(deadline) && !a.worldRefreshing {
		time.Sleep(5 * time.Millisecond)
	}
	if !a.worldRefreshing {
		t.Fatal("refresh did not start")
	}
	started := time.Now()
	a.cancelWorldRefresh()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && a.worldRefreshing {
		time.Sleep(5 * time.Millisecond)
	}
	if a.worldRefreshing {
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
	runes := []rune(text)
	chunks := worldRefreshChunks(runes, 0, 20000, 1200)
	if len(chunks) != 3 {
		t.Fatalf("chunks=%d", len(chunks))
	}
	if chunks[0].start != 0 || chunks[len(chunks)-1].end != len(runes) {
		t.Fatalf("chunks=%+v", chunks)
	}
	for i, chunk := range chunks {
		if chunk.end-chunk.start > 20000 {
			t.Fatalf("chunk %d too large: %d", i, chunk.end-chunk.start)
		}
		if i > 0 && chunk.start >= chunks[i-1].end {
			t.Fatalf("chunk %d does not overlap: %+v", i, chunks)
		}
	}
	resumed := worldRefreshChunks(runes, 19000, 20000, 1200)
	if len(resumed) == 0 || resumed[0].start != 19000 || resumed[len(resumed)-1].end != len(runes) {
		t.Fatalf("resumed=%+v", resumed)
	}
}

func TestPyramidConsolidationOffline(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.ApplyNarrative(a, narrative.PlotNodeDelta{PyramidPatch: &narrative.NarrativePyramidPatch{
		AddedRecentSceneCards: []string{"一", "二", "三", "四", "五", "六"},
	}})
	a.router.Push("/narrative/" + s.Project.ID)
	tt.Frame()
	if !tt.HasText("长篇记忆") {
		t.Fatalf("pyramid section missing: %q", tt.Texts())
	}
	a.consolidatePyramid(s, false)
	if len(s.NarrativeState.Pyramid.RecentSceneCards) != 2 || len(s.NarrativeState.Pyramid.ClosedPlotlines) != 1 {
		t.Fatalf("pyramid = %+v", s.NarrativeState.Pyramid)
	}
	if !strings.Contains(a.pyramidConsolidateStatus, "离线摘要") {
		t.Fatalf("status = %q", a.pyramidConsolidateStatus)
	}
}

func TestNarrativeEntityDraftEditsPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	page := narrative.NewEntityPage("c1", narrative.EntityCharacter, "某人")
	s.ApplyNarrative(a, narrative.PlotNodeDelta{EntityPageUpserts: []narrative.EntityPage{page}})
	a.router.Push("/narrative/" + s.Project.ID)
	tt.Frame()
	if err := tt.Click("改词条"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.narrativeEntityAliases = "阿昭、小昭"
	a.narrativeEntitySummary = "配角甲，夜里当值"
	a.narrativeEntityIdentity = "某门守夜人"
	a.narrativeEntityVoice = "低沉"
	a.narrativeEntityBoundaries = "不杀人\n不放行"
	clickOnLongPage(t, tt, "保存")
	edited := s.NarrativeState.EntityPages["c1"]
	if edited.Summary != "配角甲，夜里当值" || edited.Identity != "某门守夜人" ||
		edited.VoiceProfile != "低沉" || len(edited.Aliases) != 2 || len(edited.HardBoundaries) != 2 {
		t.Fatalf("edited = %+v", edited)
	}
}

func TestWriterPromptIncludesNarrativeCone(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	page := narrative.NewEntityPage("c1", narrative.EntityCharacter, "某人")
	s.ApplyNarrative(a, narrative.PlotNodeDelta{
		DirectiveAdds: []narrative.AuthorDirective{
			narrative.NewAuthorDirective("不要出现现代科技", narrative.GlobalScope(), nil, "d1", models.Now()),
		},
		EntityPageUpserts: []narrative.EntityPage{page},
		FactEvents: []narrative.WorldFactEvent{{
			ID: "f1", EntityID: "c1", Attribute: "location", Value: "某门",
			NodeID: "manual", Authority: narrative.AuthorityAuthor,
		}},
		ThreadEvents: []narrative.ProspectiveThreadEvent{{
			ID: "te1", ThreadID: "t1", Kind: narrative.ThreadPlant,
			Goal: stringPtrForTest("交出密信"), Authority: narrative.AuthorityAuthor, NodeID: "manual",
		}, {
			ID: "te2", ThreadID: "t1", Kind: narrative.ThreadPromoteReady,
			Authority: narrative.AuthorityAuthor, NodeID: "manual",
		}},
	})
	s.NarrativeState.ActivePOVCharacterID = stringPtrForTest("c1")
	s.NarrativeState.Pyramid.VolumeOneLiners = []string{"第一卷 浓雾"}
	messages := s.requestMessagesFor(a, []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "某人在某门等谁？"),
	})
	joined := ""
	for _, message := range messages {
		joined += message.Content + "\n"
	}
	for _, want := range []string{"叙事上下文", "不要出现现代科技", "全书实体与伏笔索引目录", "[实体:character/c1] 某人", "全书卷纲脉络", "第一卷 浓雾", "某门", "交出密信"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("prompt missing %q", want)
		}
	}
}

func stringPtrForTest(value string) *string { return &value }

func TestSettingsPageBuilds(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.ShowSettings()
	tt.Frame()
	if !tt.HasText("设置") || !tt.HasText("AI服务商") {
		t.Fatalf("settings texts = %q", tt.Texts())
	}
	if !tt.HasText("DeepSeek") {
		t.Fatalf("provider list missing; texts = %q", tt.Texts())
	}
	if tt.HasText("思考档位") {
		t.Fatalf("thinking level still sits in settings; texts = %q", tt.Texts())
	}
}

// The settings list follows the iOS categories and order: connection, prompts,
// archive, storage, appearance and about. Each category has its own page, so
// the archive and version controls do not sit in the footer of every page.
func TestSettingsCategoriesFollowTheIOSList(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.ShowSettings()
	tt.Frame()
	for _, label := range []string{"连接与模型", "提示词与资料", "存档与备份", "存储与用量", "外观与交互", "关于"} {
		if !tt.HasText(label) {
			t.Fatalf("settings rail is missing %q: %q", label, tt.Texts())
		}
	}
	pages := []struct {
		path string
		want string
	}{
		{"/archive", "导出全部书项目"},
		{"/storage", "累计消耗"},
		{"/about", "Power by Fr33"},
	}
	for _, page := range pages {
		a.router.Replace(page.path)
		settlePage(tt)
		if !tt.HasText(page.want) {
			t.Fatalf("%s texts = %q", page.path, tt.Texts())
		}
	}
}

func TestThinkingLevelSitsInComposer(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	if !tt.HasText("思考") || !tt.HasText("模型与思考") {
		t.Fatalf("composer texts = %q", tt.Texts())
	}
	if err := tt.Click("模型与思考"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("思考") || !tt.HasText("最高") || !tt.HasText("温度") {
		t.Fatalf("model panel texts = %q", tt.Texts())
	}
	if err := tt.Click("最高"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if provider := a.settings.ActiveProvider(); provider == nil || provider.EffectiveThinkingLevel() != models.ThinkingMax {
		t.Fatalf("thinking level = %+v", provider)
	}
}

func TestSettingsOwnsCorpusAndDiagnostics(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.router.Push("/world/" + a.session.Project.ID)
	settlePage(tt)
	if tt.HasText("语料收集库") {
		t.Fatalf("world still owns the corpus tab: %q", tt.Texts())
	}
	a.worldSection = "剧情线"
	tt.Frame()
	if tt.HasText("看一遍文风") {
		t.Fatalf("narrative still owns the diagnostics card: %q", tt.Texts())
	}
	a.router.Replace("/materials")
	settlePage(tt)
	if !tt.HasText("语料收集库") || !tt.HasText("写作行为") {
		t.Fatalf("settings writing tab texts = %q", tt.Texts())
	}
	if tt.HasText("内部工具") || tt.HasText("看一遍文风") {
		t.Fatalf("settings still owns book diagnostics: %q", tt.Texts())
	}
	a.router.Push("/world/" + a.session.Project.ID)
	settlePage(tt)
	if !tt.HasText("世界核查") {
		t.Fatalf("world header has no audit entry: %q", tt.Texts())
	}
	a.router.Push("/audit/" + a.session.Project.ID)
	settlePage(tt)
	if !tt.HasText("世界核查") || !tt.HasText("开始核查") {
		t.Fatalf("audit page texts = %q", tt.Texts())
	}
	a.router.Push("/style/" + a.session.Project.ID)
	settlePage(tt)
	if !tt.HasText("行文观感") || !tt.HasText("检查末尾行文") {
		t.Fatalf("style page texts = %q", tt.Texts())
	}
}

func TestStreamingHasOneSwitch(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.ShowSettings()
	settlePage(tt)
	provider := a.settings.ActiveProvider()
	if provider == nil {
		t.Fatal("no active provider")
	}
	// The provider page must not carry a second streaming control.
	if switches := accessWithRoleAndName(tt, ui.RoleSwitch, "流式输出"); len(switches) != 0 {
		t.Fatalf("provider page still has a stream switch: %+v", switches)
	}
	provider.Stream = true
	a.settings.StreamByDefault = false
	a.router.Replace("/materials")
	settlePage(tt)
	switches := accessWithRoleAndName(tt, ui.RoleSwitch, "默认流式输出")
	if len(switches) != 1 || switches[0].Checked {
		t.Fatalf("stream switch = %+v", switches)
	}
	if err := tt.Click("默认流式输出"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !provider.Stream || !a.settings.StreamByDefault {
		t.Fatalf("stream = provider %v / global %v", provider.Stream, a.settings.StreamByDefault)
	}
	a.router.Replace("/appearance")
	settlePage(tt)
	if tt.HasText("默认流式输出") {
		t.Fatalf("appearance still repeats the stream switch: %q", tt.Texts())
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
	if !tt.HasText("世界") || !tt.HasText("故事设定") || !tt.HasText("从正文提取设定") {
		t.Fatalf("world texts = %q", tt.Texts())
	}
	a.worldSection = "人物"
	tt.Frame()
	if !tt.HasText("人物卡") {
		t.Fatalf("character section texts = %q", tt.Texts())
	}
	a.worldSection = "世界书"
	tt.Frame()
	if !tt.HasText("世界书") {
		t.Fatalf("worldbook section texts = %q", tt.Texts())
	}
	a.worldSection = "剧情线"
	tt.Frame()
	if !tt.HasText("写作规则") || !tt.HasText("词条与事实") {
		t.Fatalf("narrative section texts = %q", tt.Texts())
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
	data, err := frarchive.Export(project, payload, nil, "Source.", []models.TranslationSegment{translation}, json.RawMessage(`{"atNodeID":"n1"}`), json.RawMessage(`{"rootNodeID":"root"}`))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "book.frthink")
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
	if err != nil || !strings.Contains(string(narrativeData), `"atNodeID":"n1"`) {
		t.Fatalf("narrative = %s, err = %v", narrativeData, err)
	}
	graphData, err := a.store.LoadStoryGraph(importedID)
	if err != nil || !strings.Contains(string(graphData), `"rootNodeID":"root"`) {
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

func TestCorpusSectionBuilds(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.router.Push("/materials/corpus")
	settlePage(tt)
	if !tt.HasText("语料收集库") || !tt.HasText("新建语料库") {
		t.Fatalf("corpus texts = %q", tt.Texts())
	}
	a.newCorpusName = "测试语料"
	if err := tt.Click("新建语料库"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.settings.CorpusLibraries) != 1 || a.settings.CorpusLibraries[0].Name != "测试语料" {
		t.Fatalf("libraries = %+v", a.settings.CorpusLibraries)
	}
}

func TestBodyTypographyDefaults(t *testing.T) {
	settings := models.NewSettings()
	if settings.BodyFontSize != 14 || settings.ReaderLineHeight != 1.3 || settings.ParagraphGap != 6 {
		t.Fatalf("typography = %.0f / %.1f / %.0f", settings.BodyFontSize, settings.ReaderLineHeight, settings.ParagraphGap)
	}
}

func TestBodyRangeIndex(t *testing.T) {
	payload := models.NewProjectPayload()
	if got := bodyRangeIndex(payload); got != 1 {
		t.Fatalf("default index = %d, want nearest 4K", got)
	}
	payload.BodyPromptSendWhole = true
	if got := bodyRangeIndex(payload); got != 0 {
		t.Fatalf("whole index = %d", got)
	}
}

func TestBranchesPageListsRootAndBranch(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	original := a.session.Project
	a.CreateBranch(original)
	branch := a.Branches(original)[0]
	if branch.ID == original.ID {
		branch = a.Branches(original)[1]
	}
	a.router.Push("/branches/" + original.ID)
	tt.Frame()
	if !tt.HasText("新建分支") || !tt.HasText("分支") {
		t.Fatalf("branch page = %q", tt.Texts())
	}
	// Both drafts are listed with a marker on the one being viewed.
	if !tt.HasText(original.Title) {
		t.Fatalf("the main draft is missing: %q", tt.Texts())
	}
	if !tt.HasText(branch.Title) {
		t.Fatalf("the branch is missing: %q", tt.Texts())
	}
	if !tt.HasText("当前") {
		t.Fatalf("no current marker: %q", tt.Texts())
	}
	if len(accessWithRoleAndName(tt, ui.RoleButton, branch.Title)) == 0 {
		t.Fatalf("the branch row is not one focusable control: %q", tt.Texts())
	}

	// The whole row opens a draft; its 打开 text is an affordance, not a second control.
	if err := tt.Click(branch.Title); err != nil {
		t.Fatal(err)
	}
	if a.session == nil || a.session.Project.ID != branch.ID {
		t.Fatalf("open did not switch drafts: %+v", a.session)
	}
}

func TestBookInfoUpdatesProjectAndSession(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	project := a.session.Project
	a.beginBookInfo(project)
	a.bookTitleDraft = "新书名"
	a.bookSynopsisDraft = "新的简介"
	a.saveBookInfo()
	if a.bookInfoOpen {
		t.Fatal("dialog stayed open")
	}
	if a.session.Project.Title != "新书名" || a.session.Project.Synopsis != "新的简介" {
		t.Fatalf("session = %+v", a.session.Project)
	}
	var found bool
	for _, item := range a.projects {
		if item.ID == project.ID {
			found = item.Title == "新书名" && item.Synopsis == "新的简介"
		}
	}
	if !found {
		t.Fatalf("project not updated: %+v", a.projects)
	}
}

func TestSidebarShowsPausedSave(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.session.BodyError = "正文页损坏"
	tt.Frame()
	if !tt.HasText("保存已暂停") {
		t.Fatalf("sidebar footer = %q", tt.Texts())
	}
}

func TestShelfTrashActionRoutesFromWriter(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	if !openBookSwitcher(t, tt) {
		t.Fatal("the wide writer lost its book switcher")
	}
	if err := tt.ChooseMenuItem("回收站"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/library" || !a.showTrash {
		t.Fatalf("path = %q trash = %v", a.router.Path(), a.showTrash)
	}
}

func TestBranchAndTrashLifecycle(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.session.Editor.Set("原书正文")
	a.session.SaveNow(a)
	original := a.session.Project
	a.CreateBranch(original)
	if len(a.visibleProjects(false)) != 2 {
		t.Fatalf("active = %d", len(a.visibleProjects(false)))
	}
	var branch models.Project
	for _, project := range a.projects {
		if project.ID != original.ID {
			branch = project
		}
	}
	if branch.Title != original.Title+" · 分支 1" {
		t.Fatalf("branch title = %q", branch.Title)
	}
	if len(a.Branches(original)) != 2 {
		t.Fatalf("branches = %d", len(a.Branches(original)))
	}
	if label := branchLabel(branch, a.branchCounts); label != " · 2 条分支" {
		t.Fatalf("branch label = %q counts = %+v", label, a.branchCounts)
	}
	branchPayload, err := a.store.LoadPayload(branch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if branchPayload.Manuscript != "" {
		t.Fatalf("branch manuscript = %q", branchPayload.Manuscript)
	}
	a.TrashProject(original)
	if len(a.visibleProjects(false)) != 1 || len(a.visibleProjects(true)) != 1 {
		t.Fatalf("active=%d trash=%d", len(a.visibleProjects(false)), len(a.visibleProjects(true)))
	}
	a.RestoreProject(original)
	if len(a.visibleProjects(false)) != 2 || len(a.visibleProjects(true)) != 0 {
		t.Fatalf("restore active=%d trash=%d", len(a.visibleProjects(false)), len(a.visibleProjects(true)))
	}
	a.DeleteProjectForever(branch)
	if len(a.visibleProjects(false)) != 1 {
		t.Fatalf("delete active=%d", len(a.visibleProjects(false)))
	}
}

func TestChatVariantsAndDelete(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	user := models.NewChatMessage(models.RoleUser, "写一段")
	assistant := models.NewChatMessage(models.RoleAssistant, "第一版")
	assistant.AddVariant("第二版")
	assistant.SelectedVariant = 0
	a.session.Payload.Messages = []models.ChatMessage{user, assistant}
	a.session.SelectVariant(a, assistant.ID, 1)
	if got := a.session.Payload.Messages[1].Content(); got != "第二版" {
		t.Fatalf("selected variant = %q", got)
	}
	a.session.DeleteMessage(a, user.ID)
	if len(a.session.Payload.Messages) != 1 {
		t.Fatalf("messages = %d", len(a.session.Payload.Messages))
	}
	if !containsString(a.session.Payload.DeletedChatMessageIDs, user.ID) {
		t.Fatal("deleted message was not recorded")
	}
}

func TestPromptReviewBuilds(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.session.Payload.RequestSnapshots = []models.RequestSnapshot{{
		ID: "snap-1", CreatedAt: models.Now(), ModelID: "test-model",
		SourceIDs:            []string{"body:authoritative"},
		Messages:             []models.LLMMessage{{Role: "user", Content: "写一段开头"}},
		EstimatedInputTokens: 20, InputBudgetTokens: 30000,
	}}
	a.router.Push("/prompts/" + a.session.Project.ID)
	tt.Frame()
	if !tt.HasText("提示词回看") || !tt.HasText("test-model") || !tt.HasText("写一段开头") {
		t.Fatalf("prompt texts = %q", tt.Texts())
	}
}

func TestNarrowLayoutBuilds(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 640, 430)
	tt.Frame()
	if !tt.HasText("书架") {
		t.Fatalf("shelf texts = %q", tt.Texts())
	}
	newBook(t, tt)
	tt.Frame()
	if !tt.HasText("码字机") || !tt.HasText("发送") {
		t.Fatalf("narrow writer texts = %q", tt.Texts())
	}
	a.ShowSettings()
	tt.Frame()
	if !tt.HasText("服务地址") || !tt.HasText("保存设置") || !tt.HasText("存档与备份") {
		t.Fatalf("narrow settings texts = %q", tt.Texts())
	}
	a.router.Replace("/archive")
	tt.Frame()
	if !tt.HasText("导出全部书项目") || !tt.HasText("导入全量存档") {
		t.Fatalf("narrow archive texts = %q", tt.Texts())
	}
}

// The product is drawn on 暖陶纸感, so a settings document that names no family
// must resolve to it rather than to a neutral desk: a fresh install and an older
// archive both land there.
func TestAnUnnamedThemeResolvesToTheEditorialDesk(t *testing.T) {
	a := newTestApp(t)
	a.settings.ThemeName = ""
	a.settings.Theme = models.ThemeSystem
	a.applyDefaultTheme()

	if a.settings.ThemeName != string(design.ThemeEditorial) {
		t.Fatalf("theme name = %q", a.settings.ThemeName)
	}
	if fresh := models.NewSettings(); fresh.Theme != models.ThemeLight {
		t.Fatalf("a new settings document opens in %q", fresh.Theme)
	}
}
