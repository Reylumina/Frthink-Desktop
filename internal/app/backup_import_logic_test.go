package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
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
	existing, err := a.store.LoadDeletionTombstones()
	if err != nil {
		return 0, err
	}
	job, err := a.prepareStreamingImport(plan, existing)
	if err != nil {
		return 0, err
	}
	if job.openDeleted {
		a.CloseProject()
	}
	_, imported, err := a.executeStreamingImport(plan, job)
	return imported, err
}

func breakAppStoreWrites(t *testing.T, a *App) {
	t.Helper()
	blocked := filepath.Join(t.TempDir(), "blocked-root")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.store.Root = blocked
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
	a.sharedSources = []models.LocalSourceDocument{original}
	a.sharedSourcesErr = "共享资料文件损坏"
	a.sharedSourceDraft = original
	a.sharedSourceDraft.Name = "新名"
	a.sharedSourceDraft.Content = "新内容"
	a.sharedSourceIsNew = false

	a.saveSharedSourceDraft()

	if len(a.sharedSources) != 1 || a.sharedSources[0].Name != "旧名" || a.sharedSources[0].Content != "旧内容" {
		t.Fatalf("shared sources kept the unsaved edit: %+v", a.sharedSources)
	}
}

func TestDeleteSharedSourceRollsBackWhenSaveFails(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("引用共享资料的书")
	a.session.Payload.SharedSourceIDs = []string{"s1"}
	a.sharedSources = []models.LocalSourceDocument{{ID: "s1", Name: "资料", Content: "正文"}}
	a.sharedSourcesErr = "共享资料文件损坏"

	a.deleteSharedSource("s1")

	if len(a.sharedSources) != 1 || a.sharedSources[0].ID != "s1" {
		t.Fatalf("shared source disappeared after a failed save: %+v", a.sharedSources)
	}
	if len(a.session.Payload.SharedSourceIDs) != 1 || a.session.Payload.SharedSourceIDs[0] != "s1" {
		t.Fatalf("book link disappeared after a failed save: %+v", a.session.Payload.SharedSourceIDs)
	}
}

func TestApplyFullArchiveRollsBackSharedSourcesWhenSaveFails(t *testing.T) {
	a := newTestApp(t)
	a.sharedSources = []models.LocalSourceDocument{{
		ID: "s1", Name: "本地", Content: "本地内容", ImportedAt: 1,
	}}
	if err := os.MkdirAll(filepath.Join(a.store.Root, "shared-sources.json"), 0o755); err != nil {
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
	if len(a.sharedSources) != 1 || a.sharedSources[0].Content != "本地内容" {
		t.Fatalf("memory kept the failed shared-source merge: %+v", a.sharedSources)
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
		firstDir = filepath.Join(a.store.Root, "projects", ids[0])
		payloadDir = filepath.Join(a.store.Root, "projects", ids[1], "payload.json")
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
	a.sharedSourcesErr = "共享资料文件损坏"
	full := frarchive.FullBackup{
		SharedSources: []models.LocalSourceDocument{{ID: "s1", Content: "存档资料"}},
		Settings:      json.RawMessage(`{"globalPreset":"存档预设"}`),
		CorpusLibrary: json.RawMessage(`{"id":"c1","name":"存档语料","enabled":true,"entries":[{"id":"e1","title":"雨","text":"雨声。"}]}`),
	}
	path := writeFullBackupForTest(t, full)
	a.importFullBackupFile(path)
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
	if err := a.store.SaveProject(old); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SavePayload(old.ID, models.NewProjectPayload()); err != nil {
		t.Fatal(err)
	}
	a.RefreshProjects()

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
	a.importFullBackupFile(path)
	if a.lastError != "" {
		t.Fatalf("import reported %q", a.lastError)
	}
	if _, err := os.Stat(filepath.Join(a.store.Root, "projects", old.ID)); !os.IsNotExist(err) {
		t.Fatalf("tombstoned project still exists: %v", err)
	}
	if len(a.projects) != 1 || a.projects[0].Title != fresh.Title {
		t.Fatalf("projects after import = %+v", a.projects)
	}
	if len(a.sharedSources) != 1 || a.sharedSources[0].ID != "s1" {
		t.Fatalf("shared sources after import = %+v", a.sharedSources)
	}
	content, err := a.store.LoadSharedSourceContent("s1")
	if err != nil || content != "海雾。" {
		t.Fatalf("shared source content = %q err=%v", content, err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(a.store.Root, ".full-import-rollback-*")); len(leftovers) != 0 {
		t.Fatalf("rollback temp directories leaked: %v", leftovers)
	}
}

func TestBackupSettingsObjectTakesNestedSnapshots(t *testing.T) {
	a := newTestApp(t)
	a.settings.Agents = []models.AgentProfile{{ID: "a1", Name: "原代理"}}
	a.settings.SkillProfiles = []models.SkillProfile{{
		ID: "sp1", Name: "技能", BoundAgentIDs: []string{"a1"},
	}}
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID: "lib1",
		Entries: []models.CorpusEntry{{
			ID: "e1", Title: "雨", Text: "雨声。", Tags: []string{"原标签"},
		}},
	}}

	settingsObject := backup.SettingsObject(models.CloneAppSettings(a.settings))
	a.settings.Agents[0].Name = "改后代理"
	a.settings.SkillProfiles[0].BoundAgentIDs[0] = "改后绑定"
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
