package backup

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func TestFullBackupRoundTrip(t *testing.T) {
	sourceStore, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := sourceStore.CreateProject("第一本")
	if err != nil {
		t.Fatal(err)
	}
	second, err := sourceStore.CreateProject("第二本")
	if err != nil {
		t.Fatal(err)
	}
	firstPayload, err := sourceStore.LoadPayload(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	firstPayload.Manuscript = "第一本的正文。"
	firstPayload.EnabledUniverseEntryIDs = []string{"u1"}
	if err := sourceStore.SavePayload(first.ID, firstPayload); err != nil {
		t.Fatal(err)
	}
	secondPayload, err := sourceStore.LoadPayload(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	secondPayload.Manuscript = "第二本的正文。"
	if err := sourceStore.SavePayload(second.ID, secondPayload); err != nil {
		t.Fatal(err)
	}
	if err := sourceStore.SaveSource(first.ID, "First source."); err != nil {
		t.Fatal(err)
	}
	if err := sourceStore.SaveTranslations(first.ID, []models.TranslationSegment{
		models.NewTranslationSegment("owner-1", first.ID, models.ContentHash("First source."), 0, "第一段译文。"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := sourceStore.SaveNarrative(first.ID, []byte(`{"beats":["开场"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := sourceStore.SaveStoryGraph(first.ID, []byte(`{"nodes":["n1"]}`)); err != nil {
		t.Fatal(err)
	}

	settings := models.NewSettings()
	settings.GlobalPreset = "全量预设"
	settings.CoreDeviceToken = "device-token-must-not-export"
	settings.CoreServerEnabled = true
	settings.CoreBindMode = "lan"
	settings.UniverseEntries = []models.UniverseEntry{{
		ID: "u1", Title: "世界设定", Body: "海雾。", Kind: models.UniverseWorldbook, Enabled: true,
	}}
	settings.CorpusLibraries = []models.CorpusLibrary{{
		ID: "lib-1", Name: "语料", Enabled: true,
		Entries: []models.CorpusEntry{{ID: "e1", Title: "雨", Text: "雨声。"}},
	}}

	sharedContent := "海雾常年不散。\n第二段。"
	sharedRunes, sharedPreview, err := sourceStore.SaveSharedSourceContent("shared-1", sharedContent)
	if err != nil {
		t.Fatal(err)
	}
	sharedDoc := models.LocalSourceDocument{
		ID: "shared-1", Name: "设定集", EnabledForPrompt: true, SendWholeSource: true,
		PromptStartCodePoint: -1, PromptEndCodePoint: -1, ImportedAt: 10,
	}
	if err := sourceStore.SaveSharedSourcesWithStats(
		[]models.LocalSourceDocument{sharedDoc},
		map[string]int{"shared-1": sharedRunes},
		map[string]string{"shared-1": sharedPreview},
	); err != nil {
		t.Fatal(err)
	}
	meta, err := sourceStore.LoadSharedSourcesMeta()
	if err != nil {
		t.Fatal(err)
	}
	snapshot := Source{
		Projects:      []models.Project{first, second},
		Settings:      settings,
		ActiveID:      first.ID,
		SettingsValue: SettingsObject(settings),
		CorpusValue:   frarchive.BackupCorpusNode(settings),
		Tombstones:    []models.ProjectDeletionTombstone{{ProjectID: models.NewID(), MarkedAt: 1700000000000}},
		SharedSources: meta.Documents,
	}

	data, countBooks, err := Document(sourceStore, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if countBooks != 2 {
		t.Fatalf("exported %d books, want 2", countBooks)
	}
	parsed, err := frarchive.ParseFull(data)
	if err != nil {
		t.Fatalf("exported archive does not parse: %v", err)
	}
	if len(parsed.Projects) != 2 || len(parsed.SharedSources) != 1 || len(parsed.DeletionTombstones) != 1 {
		t.Fatalf("parsed archive projects=%d shared=%d tombstones=%d",
			len(parsed.Projects), len(parsed.SharedSources), len(parsed.DeletionTombstones))
	}
	if parsed.SharedSources[0].Content != sharedContent {
		t.Fatalf("shared source content = %q", parsed.SharedSources[0].Content)
	}
	var parsedSettings map[string]any
	if err := json.Unmarshal(parsed.Settings, &parsedSettings); err != nil {
		t.Fatal(err)
	}
	if parsedSettings["globalPreset"] != "全量预设" {
		t.Fatalf("settings = %+v", parsedSettings)
	}
	for _, key := range []string{"coreDeviceToken", "coreServerEnabled", "coreServerPort", "coreBindMode"} {
		if _, ok := parsedSettings[key]; ok {
			t.Fatalf("settings leaked machine-local key %q", key)
		}
	}
	if !json.Valid(parsed.CorpusLibrary) || parsed.CorpusLibrary == nil {
		t.Fatalf("corpus library = %s", parsed.CorpusLibrary)
	}

	path := filepath.Join(t.TempDir(), "full.json")
	written, err := WriteFile(path, sourceStore, snapshot)
	if err != nil || written != 2 {
		t.Fatalf("WriteFile count=%d err=%v", written, err)
	}
	plan, err := frarchive.PlanFullImport(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = plan.Close() }()

	targetStore, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	job, err := PrepareImport(plan, nil, LocalState{OwnerID: "owner-1"})
	if err != nil {
		t.Fatal(err)
	}
	universe, imported, err := ExecuteImport(targetStore, plan, job)
	if err != nil {
		t.Fatal(err)
	}
	if imported != 2 {
		t.Fatalf("imported %d books, want 2", imported)
	}
	if len(universe) != 1 || universe[0].ID != "u1" {
		t.Fatalf("imported universe = %+v", universe)
	}
	projects, err := targetStore.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	byTitle := make(map[string]models.Project, len(projects))
	for _, project := range projects {
		byTitle[project.Title] = project
	}
	for title, want := range map[string]string{"第一本": "第一本的正文。", "第二本": "第二本的正文。"} {
		project, ok := byTitle[title]
		if !ok {
			t.Fatalf("imported projects missing %q: %+v", title, projects)
		}
		payload, err := targetStore.LoadPayload(project.ID)
		if err != nil {
			t.Fatal(err)
		}
		if payload.Manuscript != want {
			t.Fatalf("%q manuscript = %q, want %q", title, payload.Manuscript, want)
		}
	}
	firstImported := byTitle["第一本"]
	sourceText, err := targetStore.LoadSource(firstImported.ID)
	if err != nil || sourceText != "First source." {
		t.Fatalf("imported source = %q err=%v", sourceText, err)
	}
	translations, err := targetStore.LoadTranslations(firstImported.ID)
	if err != nil || len(translations) != 1 || translations[0].Payload != "第一段译文。" {
		t.Fatalf("imported translations = %+v err=%v", translations, err)
	}
	narrative, err := targetStore.LoadNarrative(firstImported.ID)
	if err != nil || compactJSON(t, narrative) != `{"beats":["开场"]}` {
		t.Fatalf("imported narrative = %s err=%v", narrative, err)
	}
	graph, err := targetStore.LoadStoryGraph(firstImported.ID)
	if err != nil || compactJSON(t, graph) != `{"nodes":["n1"]}` {
		t.Fatalf("imported story graph = %s err=%v", graph, err)
	}
	targetMeta, err := targetStore.LoadSharedSourcesMeta()
	if err != nil || len(targetMeta.Documents) != 1 || targetMeta.Documents[0].Name != "设定集" {
		t.Fatalf("imported shared metadata = %+v err=%v", targetMeta, err)
	}
	content, err := targetStore.LoadSharedSourceContent("shared-1")
	if err != nil || content != sharedContent {
		t.Fatalf("imported shared content = %q err=%v", content, err)
	}
	if len(job.SharedCandidate) != 1 || job.SharedCandidate[0].Name != "设定集" {
		t.Fatalf("job shared candidate = %+v", job.SharedCandidate)
	}
}

func compactJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var compacted bytes.Buffer
	if err := json.Compact(&compacted, raw); err != nil {
		t.Fatal(err)
	}
	return compacted.String()
}

func exportFullBackupForTest(
	t *testing.T,
	st *store.Store,
	settings models.AppSettings,
	projects []models.Project,
	shared []models.LocalSourceDocument,
	tombstones []models.ProjectDeletionTombstone,
) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "full.json")
	source := Source{
		Projects:      projects,
		Settings:      settings,
		SettingsValue: SettingsObject(settings),
		CorpusValue:   frarchive.BackupCorpusNode(settings),
		Tombstones:    tombstones,
		SharedSources: shared,
	}
	if _, err := WriteFile(path, st, source); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportRollsBackProjectDirsOnFailure(t *testing.T) {
	sourceStore, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := sourceStore.CreateProject("先导入的书")
	if err != nil {
		t.Fatal(err)
	}
	second, err := sourceStore.CreateProject("第二本失败")
	if err != nil {
		t.Fatal(err)
	}
	path := exportFullBackupForTest(t, sourceStore, models.NewSettings(), []models.Project{first, second}, nil, nil)
	plan, err := frarchive.PlanFullImport(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = plan.Close() }()
	ids := plan.ProjectIDs()
	if len(ids) != 2 {
		t.Fatalf("plan project ids = %v", ids)
	}

	targetStore, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	firstDir := targetStore.ProjectDir(ids[0])
	marker := filepath.Join(firstDir, "sentinel.txt")
	if err := os.MkdirAll(firstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	payloadDir := filepath.Join(targetStore.ProjectDir(ids[1]), "payload.json")
	if err := os.MkdirAll(payloadDir, 0o755); err != nil {
		t.Fatal(err)
	}

	job, err := PrepareImport(plan, nil, LocalState{OwnerID: "owner-1"})
	if err != nil {
		t.Fatal(err)
	}
	shared, imported, err := ExecuteImport(targetStore, plan, job)
	if err == nil {
		t.Fatal("import succeeded with a blocked payload path")
	}
	if len(shared) != 0 || imported != 0 {
		t.Fatalf("failed import returned shared=%+v imported=%d", shared, imported)
	}
	if data, readErr := os.ReadFile(marker); readErr != nil || string(data) != "keep" {
		t.Fatalf("pre-existing project directory was not restored: data=%q err=%v", data, readErr)
	}
	if info, err := os.Stat(payloadDir); err != nil || !info.IsDir() {
		t.Fatalf("pre-existing payload path was not restored: info=%v err=%v", info, err)
	}
	if _, err := os.Stat(filepath.Join(firstDir, "project.json")); !os.IsNotExist(err) {
		t.Fatalf("first imported project was left behind: stat err = %v", err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(targetStore.Root, ".full-import-rollback-*")); len(leftovers) != 0 {
		t.Fatalf("rollback temp directories leaked: %v", leftovers)
	}
}

func TestImportRestoresSharedSourcesOnFailure(t *testing.T) {
	sourceStore, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := sourceStore.CreateProject("新书")
	if err != nil {
		t.Fatal(err)
	}
	archiveDocs := []models.LocalSourceDocument{{
		ID: "shared-1", Name: "存档", Content: "存档内容", ImportedAt: 2,
	}}
	path := exportFullBackupForTest(t, sourceStore, models.NewSettings(), []models.Project{project}, archiveDocs, nil)

	targetStore, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	localDocs := []models.LocalSourceDocument{{ID: "shared-1", Name: "本地", ImportedAt: 1}}
	runes, previewText, err := targetStore.SaveSharedSourceContent("shared-1", "本地内容")
	if err != nil {
		t.Fatal(err)
	}
	if err := targetStore.SaveSharedSourcesWithStats(
		localDocs,
		map[string]int{"shared-1": runes},
		map[string]string{"shared-1": previewText},
	); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(targetStore.Root, "shared-sources.json")
	if err := os.Remove(indexPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(indexPath, 0o755); err != nil {
		t.Fatal(err)
	}

	plan, err := frarchive.PlanFullImport(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = plan.Close() }()
	job, err := PrepareImport(plan, nil, LocalState{
		OwnerID:        "owner-1",
		SharedSources:  localDocs,
		SharedRunes:    map[string]int{"shared-1": runes},
		SharedPreviews: map[string]string{"shared-1": previewText},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !job.HasShared {
		t.Fatal("import job did not schedule shared-source work")
	}
	_, imported, err := ExecuteImport(targetStore, plan, job)
	if err == nil {
		t.Fatal("import succeeded despite a blocked shared-source index")
	}
	if imported != 0 {
		t.Fatalf("failed import counted %d books", imported)
	}
	for _, id := range plan.ProjectIDs() {
		if _, statErr := os.Stat(targetStore.ProjectDir(id)); !os.IsNotExist(statErr) {
			t.Fatalf("failed import left project %q behind: %v", id, statErr)
		}
	}
	content, err := targetStore.LoadSharedSourceContent("shared-1")
	if err != nil || content != "本地内容" {
		t.Fatalf("local shared source content = %q err=%v", content, err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(targetStore.Root, ".full-import-rollback-*")); len(leftovers) != 0 {
		t.Fatalf("rollback temp directories leaked: %v", leftovers)
	}
}

func TestSettingsObjectPreservesSevenRolesAndPromptBlocks(t *testing.T) {
	settings := models.NewSettings()
	settings.Providers = []models.ProviderSetting{{
		ID:          "prov-1",
		Kind:        models.ProviderOpenAICompatible,
		BaseURL:     "https://api.example.com/v1",
		Model:       "provider-default",
		Temperature: 0.7,
		MaxTokens:   4096,
		Stream:      true,
		Enabled:     true,
	}}
	settings.ActiveProviderID = "prov-1"
	settings.PrimaryModel = "author-model"
	settings.WritingModel = "writing-model"
	settings.TranslationModel = "trans-model"
	settings.StructureEditModel = "struct-model"
	settings.StyleEditModel = "style-model"
	settings.WorldModel = "world-model"
	settings.RoleplayModel = "rp-model"
	settings.SummaryModel = "summary-model"
	settings.StreamByDefault = false
	settings.Theme = models.ThemeDark
	settings.PromptBlockPreferences = []models.PromptBlockPreference{
		{Category: "CHARACTER_CARD", Enabled: true, Order: 1},
	}

	got := SettingsObject(settings)

	want := map[string]string{
		"primaryModel":       "author-model",
		"writingModel":       "writing-model",
		"translationModel":   "trans-model",
		"structureEditModel": "struct-model",
		"styleEditModel":     "style-model",
		"worldModel":         "world-model",
		"roleplayModel":      "rp-model",
		"summaryModel":       "summary-model",
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s = %#v, want %q", k, got[k], w)
		}
	}
	if got["streamingResponses"] != false {
		t.Errorf("streamingResponses = %#v, want false", got["streamingResponses"])
	}
	if got["darkThemeEnabled"] != true {
		t.Errorf("darkThemeEnabled = %#v, want true", got["darkThemeEnabled"])
	}
	blocks, ok := got["promptBlocks"].([]models.PromptBlockPreference)
	if !ok || len(blocks) != 1 || blocks[0].Category != "CHARACTER_CARD" {
		t.Errorf("promptBlocks = %#v, want 1 CHARACTER_CARD entry", got["promptBlocks"])
	}

	// Empty primary/writing/translation fall back to provider default.
	settings.PrimaryModel = ""
	settings.WritingModel = ""
	settings.TranslationModel = ""
	gotFallback := SettingsObject(settings)
	if gotFallback["primaryModel"] != "provider-default" {
		t.Errorf("fallback primaryModel = %#v, want provider-default", gotFallback["primaryModel"])
	}
	if gotFallback["writingModel"] != "provider-default" {
		t.Errorf("fallback writingModel = %#v, want provider-default", gotFallback["writingModel"])
	}
	if gotFallback["translationModel"] != "provider-default" {
		t.Errorf("fallback translationModel = %#v, want provider-default", gotFallback["translationModel"])
	}
}

func TestRoleplayArchiveRoundTripThroughStore(t *testing.T) {
	cipher, err := store.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(t.TempDir(), cipher)
	if err != nil {
		t.Fatal(err)
	}
	rawRP := json.RawMessage(`{"formatVersion":2,"activeId":"s1","sessions":[{"id":"s1"}]}`)
	project := models.NewProject("Roleplay Book")
	payload := models.NewProjectPayload()
	payload.Manuscript = "正文"
	b := frarchive.Backup{
		Project:         project,
		Payload:         payload,
		RoleplayArchive: rawRP,
	}
	if err := WriteImportedBook(st, "owner-1", b); err != nil {
		t.Fatalf("WriteImportedBook: %v", err)
	}
	exported, err := ReadExportProject(st, models.NewSettings(), project)
	if err != nil {
		t.Fatalf("ReadExportProject: %v", err)
	}
	if string(exported.RoleplayArchive) != string(rawRP) {
		t.Fatalf("RoleplayArchive = %s, want %s", exported.RoleplayArchive, rawRP)
	}
	data, err := frarchive.ExportProjectWithRoleplayJSON(
		exported.Project, exported.Payload, exported.Universe,
		exported.Source, exported.Translations, exported.Narrative,
		exported.StoryGraph, exported.RoleplayArchive,
	)
	if err != nil {
		t.Fatalf("ExportProjectWithRoleplayJSON: %v", err)
	}
	parsed, err := frarchive.Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("parsed len = %d, want 1", len(parsed))
	}
	var got struct {
		FormatVersion int    `json:"formatVersion"`
		ActiveID      string `json:"activeId"`
		Sessions      []struct {
			ID string `json:"id"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(parsed[0].RoleplayArchive, &got); err != nil {
		t.Fatalf("unmarshal RoleplayArchive: %v", err)
	}
	if got.FormatVersion != 1 || got.ActiveID != "s1" || len(got.Sessions) != 1 || got.Sessions[0].ID != "s1" {
		t.Fatalf("parsed RoleplayArchive = %+v, raw=%s", got, parsed[0].RoleplayArchive)
	}
}

func TestSettingsObjectIncludesSkillCategory(t *testing.T) {
	settings := models.NewSettings()
	settings.Skills = []models.Skill{{
		ID:       "sk-1",
		Name:     "冷硬派",
		Content:  "短句推进",
		Category: "style",
		Enabled:  true,
	}}
	got := SettingsObject(settings)
	skills, ok := got["skills"].([]map[string]any)
	if !ok || len(skills) != 1 {
		t.Fatalf("skills = %#v, want 1 item", got["skills"])
	}
	if skills[0]["category"] != "style" {
		t.Fatalf("skill category = %#v, want %q", skills[0]["category"], "style")
	}
}
