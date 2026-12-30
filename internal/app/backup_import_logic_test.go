package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func writeFullBackupForTest(t *testing.T, full frarchive.FullBackup) string {
	t.Helper()
	settings := any(json.RawMessage(`{}`))
	if len(full.Settings) > 0 && string(full.Settings) != "null" {
		settings = full.Settings
	}
	var corpus any
	if len(full.CorpusLibrary) > 0 && string(full.CorpusLibrary) != "null" {
		corpus = full.CorpusLibrary
	}
	projects := make([]frarchive.ExportProject, 0, len(full.Projects))
	for _, backup := range full.Projects {
		projects = append(projects, frarchive.ExportProject{
			Project:      backup.Project,
			Payload:      backup.Payload,
			Universe:     backup.UniverseEntries,
			Source:       backup.SourceText,
			Translations: backup.Translations,
			Narrative:    backup.Narrative,
			StoryGraph:   backup.StoryGraph,
		})
	}
	data, err := frarchive.ExportFullJSON(
		settings, projects, full.ActiveProjectID, corpus,
		full.DeletionTombstones, full.SharedSources,
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "full.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runStreamingImportForTest(
	t *testing.T,
	a *App,
	path string,
	before func(*frarchive.FullBackupPlan),
) (int, error) {
	t.Helper()
	plan, err := frarchive.PlanFullImport(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = plan.Close() }()
	if before != nil {
		before(plan)
	}
	existing, err := a.ws.Store().LoadDeletionTombstones()
	if err != nil {
		return 0, err
	}
	job, err := a.archive.prepareStreamingImport(plan, existing)
	if err != nil {
		return 0, err
	}
	if job.openDeleted {
		a.CloseProject()
	}
	_, imported, err := a.archive.executeStreamingImport(plan, job)
	return imported, err
}

func breakAppStoreWrites(t *testing.T, a *App) {
	t.Helper()
	blocked := filepath.Join(t.TempDir(), "blocked-root")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.ws.Store().Root = blocked
}

func TestReplaceSettingsRollsBackWhenSaveFails(t *testing.T) {
	a := newTestApp(t)
	a.settings.GlobalPreset = "本地预设"
	breakAppStoreWrites(t, a)

	err := a.replaceSettings(map[string]json.RawMessage{"globalPreset": json.RawMessage(`"存档预设"`)})
	if err == nil {
		t.Fatal("replaceSettings succeeded despite blocked settings writes")
	}
	if a.settings.GlobalPreset != "本地预设" {
		t.Fatalf("memory kept failed settings: %q", a.settings.GlobalPreset)
	}
}

func TestMergeBackupCorpusRollsBackWhenSaveFails(t *testing.T) {
	a := newTestApp(t)
	a.settings.CorpusEnabled = false
	a.settings.CorpusLibraries = nil
	breakAppStoreWrites(t, a)

	raw, err := json.Marshal(map[string]any{
		"id": "imported", "name": "导入语料", "enabled": true,
		"entries": []any{map[string]any{"id": "e1", "title": "雨", "text": "雨声。"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.mergeBackupCorpus(raw); err == nil {
		t.Fatal("mergeBackupCorpus succeeded despite blocked settings writes")
	}
	if a.settings.CorpusEnabled {
		t.Fatal("memory enabled the corpus after a failed save")
	}
	if len(a.settings.CorpusLibraries) != 0 {
		t.Fatalf("memory kept corpus libraries after a failed save: %+v", a.settings.CorpusLibraries)
	}
}

func TestSharedSourceEditRollsBackWhenSaveFails(t *testing.T) {
	a := newTestApp(t)
	original := models.LocalSourceDocument{
		ID: "s1", Name: "旧名", Content: "旧内容",
		SendWholeSource: true, PromptStartCodePoint: -1, PromptEndCodePoint: -1,
	}
	a.sharedSources.docs = []models.LocalSourceDocument{original}
	a.sharedSources.err = "共享资料文件损坏"
	a.sharedSources.draft = original
	a.sharedSources.draft.Name = "新名"
	a.sharedSources.draft.Content = "新内容"
	a.sharedSources.isNew = false

	a.sharedSources.saveDraft()

	if len(a.sharedSources.docs) != 1 || a.sharedSources.docs[0].Name != "旧名" || a.sharedSources.docs[0].Content != "旧内容" {
		t.Fatalf("shared sources kept the unsaved edit: %+v", a.sharedSources.docs)
	}
}

func TestDeleteSharedSourceRollsBackWhenSaveFails(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("引用共享资料的书")
	a.session.Payload.SharedSourceIDs = []string{"s1"}
	a.sharedSources.docs = []models.LocalSourceDocument{{ID: "s1", Name: "资料", Content: "正文"}}
	a.sharedSources.err = "共享资料文件损坏"

	a.sharedSources.delete("s1")

	if len(a.sharedSources.docs) != 1 || a.sharedSources.docs[0].ID != "s1" {
		t.Fatalf("shared source disappeared after a failed save: %+v", a.sharedSources.docs)
	}
	if len(a.session.Payload.SharedSourceIDs) != 1 || a.session.Payload.SharedSourceIDs[0] != "s1" {
		t.Fatalf("book link disappeared after a failed save: %+v", a.session.Payload.SharedSourceIDs)
	}
}

func TestApplyFullArchiveRollsBackSharedSourcesWhenSaveFails(t *testing.T) {
	a := newTestApp(t)
	a.sharedSources.docs = []models.LocalSourceDocument{{
		ID: "s1", Name: "本地", Content: "本地内容", ImportedAt: 1,
	}}
	if err := os.MkdirAll(filepath.Join(a.ws.Store().Root, "shared-sources.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	full := frarchive.FullBackup{
		SharedSources: []models.LocalSourceDocument{{
			ID: "s1", Name: "存档", Content: "存档内容", ImportedAt: 2,
		}},
	}
	path := writeFullBackupForTest(t, full)
	if _, err := runStreamingImportForTest(t, a, path, nil); err == nil {
		t.Fatal("streaming import succeeded despite blocked shared-source writes")
	}
	if len(a.sharedSources.docs) != 1 || a.sharedSources.docs[0].Content != "本地内容" {
		t.Fatalf("memory kept the failed shared-source merge: %+v", a.sharedSources.docs)
	}
}

func TestApplyFullArchiveRestoresProjectDirsWhenImportFails(t *testing.T) {
	a := newTestApp(t)
	first := models.NewProject("先导入的书")
	second := models.NewProject("第二本失败")
	full := frarchive.FullBackup{
		Projects: []frarchive.Backup{
			{Project: first, Payload: models.NewProjectPayload()},
			{Project: second, Payload: models.NewProjectPayload()},
		},
	}
	path := writeFullBackupForTest(t, full)
	var firstDir, payloadDir, marker string
	_, err := runStreamingImportForTest(t, a, path, func(plan *frarchive.FullBackupPlan) {
		ids := plan.ProjectIDs()
		if len(ids) != 2 {
			t.Fatalf("plan project ids = %v", ids)
		}
		firstDir = filepath.Join(a.ws.Store().Root, "projects", ids[0])
		payloadDir = filepath.Join(a.ws.Store().Root, "projects", ids[1], "payload.json")
		marker = filepath.Join(firstDir, "sentinel.txt")
		if err := os.MkdirAll(firstDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(marker, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(payloadDir, 0o755); err != nil {
			t.Fatal(err)
		}
	})
	if err == nil {
		t.Fatal("streaming import succeeded with a blocked payload path")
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
}

func TestApplyFullBackupStopsConfigMergeWhenArchiveRejected(t *testing.T) {
	a := newTestApp(t)
	a.settings.GlobalPreset = "本地预设"
	a.settings.CorpusEnabled = false
	a.settings.CorpusLibraries = nil
	a.sharedSources.err = "共享资料文件损坏"
	full := frarchive.FullBackup{
		SharedSources: []models.LocalSourceDocument{{ID: "s1", Content: "存档资料"}},
		Settings:      json.RawMessage(`{"globalPreset":"存档预设"}`),
		CorpusLibrary: json.RawMessage(`{"id":"c1","name":"存档语料","enabled":true,"entries":[{"id":"e1","title":"雨","text":"雨声。"}]}`),
	}
	path := writeFullBackupForTest(t, full)
	a.archive.importFullBackupFile(path)
	if a.lastError == "" {
		t.Fatal("archive was not rejected")
	}
	if a.settings.GlobalPreset != "本地预设" || a.settings.CorpusEnabled || len(a.settings.CorpusLibraries) != 0 {
		t.Fatalf("settings changed after rejected archive: preset=%q corpus=%v libs=%+v",
			a.settings.GlobalPreset, a.settings.CorpusEnabled, a.settings.CorpusLibraries)
	}
}

func TestApplyFullArchiveImportsBooksAndDeletesTombstonedLocalProject(t *testing.T) {
	a := newTestApp(t)
	old := models.NewProject("本地旧书")
	if err := a.ws.Store().SaveProject(old); err != nil {
		t.Fatal(err)
	}
	if err := a.ws.Store().SavePayload(old.ID, models.NewProjectPayload()); err != nil {
		t.Fatal(err)
	}
	a.shelf.RefreshProjects()

	fresh := models.NewProject("存档新书")
	full := frarchive.FullBackup{
		Projects: []frarchive.Backup{{
			Project: fresh,
			Payload: models.NewProjectPayload(),
		}},
		DeletionTombstones: []models.ProjectDeletionTombstone{{
			ProjectID: old.ID,
			MarkedAt:  models.Now().UnixMilli() + 1000,
		}},
		SharedSources: []models.LocalSourceDocument{{
			ID: "s1", Name: "共享", Content: "海雾。", ImportedAt: 10,
		}},
	}
	path := writeFullBackupForTest(t, full)
	a.archive.importFullBackupFile(path)
	if a.lastError != "" {
		t.Fatalf("import reported %q", a.lastError)
	}
	if _, err := os.Stat(filepath.Join(a.ws.Store().Root, "projects", old.ID)); !os.IsNotExist(err) {
		t.Fatalf("tombstoned project still exists: %v", err)
	}
	if len(a.shelf.projects) != 1 || a.shelf.projects[0].Title != fresh.Title {
		t.Fatalf("projects after import = %+v", a.shelf.projects)
	}
	if len(a.sharedSources.docs) != 1 || a.sharedSources.docs[0].ID != "s1" {
		t.Fatalf("shared sources after import = %+v", a.sharedSources.docs)
	}
	content, err := a.ws.Store().LoadSharedSourceContent("s1")
	if err != nil || content != "海雾。" {
		t.Fatalf("shared source content = %q err=%v", content, err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(a.ws.Store().Root, ".full-import-rollback-*")); len(leftovers) != 0 {
		t.Fatalf("rollback temp directories leaked: %v", leftovers)
	}
}

func TestBackupSettingsObjectTakesNestedSnapshots(t *testing.T) {
	a := newTestApp(t)
	a.agents.Set([]models.AgentProfile{{ID: "a1", Name: "原代理"}})
	a.skillProfiles.Set([]models.SkillProfile{{
		ID: "sp1", Name: "技能", BoundAgentIDs: []string{"a1"},
	}})
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID: "lib1",
		Entries: []models.CorpusEntry{{
			ID: "e1", Title: "雨", Text: "雨声。", Tags: []string{"原标签"},
		}},
	}}

	settingsObject := backup.SettingsObject(a.snapshot())
	a.agents.Update(func(list *[]models.AgentProfile) {
		(*list)[0].Name = "改后代理"
	})
	a.skillProfiles.Update(func(list *[]models.SkillProfile) {
		(*list)[0].BoundAgentIDs[0] = "改后绑定"
	})
	a.settings.CorpusLibraries[0].Entries[0].Tags[0] = "改后标签"

	raw, err := json.Marshal(settingsObject)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Agents          []models.AgentProfile  `json:"agents"`
		SkillProfiles   []models.SkillProfile  `json:"skillProfiles"`
		CorpusLibraries []models.CorpusLibrary `json:"corpusLibraries"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Agents) != 1 || snapshot.Agents[0].Name != "原代理" {
		t.Fatalf("agents snapshot aliased live settings: %+v", snapshot.Agents)
	}
	if len(snapshot.SkillProfiles) != 1 || len(snapshot.SkillProfiles[0].BoundAgentIDs) != 1 ||
		snapshot.SkillProfiles[0].BoundAgentIDs[0] != "a1" {
		t.Fatalf("skillProfiles snapshot aliased live settings: %+v", snapshot.SkillProfiles)
	}
	if len(snapshot.CorpusLibraries) != 1 || len(snapshot.CorpusLibraries[0].Entries) != 1 ||
		len(snapshot.CorpusLibraries[0].Entries[0].Tags) != 1 ||
		snapshot.CorpusLibraries[0].Entries[0].Tags[0] != "原标签" {
		t.Fatalf("corpus snapshot aliased live settings: %+v", snapshot.CorpusLibraries)
	}
}

func TestArchiveRollback(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("原稿")
	if err != nil {
		t.Fatal(err)
	}
	original := models.NewProjectPayload()
	original.Manuscript = "原稿正文"
	if err := st.SavePayload(project.ID, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(st.ProjectDir(project.ID), "source.txt"), 0o755); err != nil {
		t.Fatal(err)
	}

	archive := frarchive.Backup{
		Project:    project,
		Payload:    models.NewProjectPayload(),
		SourceText: "新原文",
		UniverseEntries: []models.UniverseEntry{
			{ID: "failed-entry", Kind: models.UniversePreset, Title: "失败项"},
		},
	}
	archive.Project.Title = "覆盖稿"
	archive.Payload.Manuscript = "覆盖正文"

	shared, imported, err := backup.ImportBooks(st, "owner-1", []frarchive.Backup{archive})
	if err == nil {
		t.Fatal("expected source write to fail")
	}
	if imported != 0 || len(shared) != 0 {
		t.Fatalf("failed import counted: imported=%d shared=%+v", imported, shared)
	}

	loaded, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatalf("original payload was not restored: %v", err)
	}
	if loaded.Manuscript != "原稿正文" {
		t.Fatalf("manuscript = %q, want original", loaded.Manuscript)
	}
	projects, err := st.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].Title != "原稿" {
		t.Fatalf("project metadata was not restored: %+v", projects)
	}
}

func TestArchiveSkipsFailed(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	good := models.NewProject("好书")
	bad := models.NewProject("坏书")
	if err := os.MkdirAll(filepath.Join(st.ProjectDir(bad.ID), "source.txt"), 0o755); err != nil {
		t.Fatal(err)
	}

	backups := []frarchive.Backup{
		{
			Project:         good,
			Payload:         models.NewProjectPayload(),
			UniverseEntries: []models.UniverseEntry{{ID: "good-entry"}},
		},
		{
			Project:         bad,
			Payload:         models.NewProjectPayload(),
			SourceText:      "无法写入",
			UniverseEntries: []models.UniverseEntry{{ID: "bad-entry"}},
		},
	}

	shared, imported, err := backup.ImportBooks(st, "owner-1", backups)
	if err == nil {
		t.Fatal("expected second project to fail")
	}
	if imported != 1 || len(shared) != 1 || shared[0].ID != "good-entry" {
		t.Fatalf("imported=%d shared=%+v", imported, shared)
	}
	if exists, err := st.HasPayload(bad.ID); err != nil || exists {
		t.Fatalf("failed new project left a payload: exists=%v err=%v", exists, err)
	}
	if _, err := st.LoadPayload(bad.ID); !errors.Is(err, store.ErrPayloadMissing) {
		t.Fatalf("failed new project LoadPayload err = %v, want ErrPayloadMissing", err)
	}
	projects, err := st.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].ID != good.ID {
		t.Fatalf("projects = %+v, want only the successful book", projects)
	}
}
