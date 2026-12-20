package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// fullBackupSource is the UI-thread snapshot a full export reads on its
// goroutine. Settings stay as the archive-shaped map because iOS, Android and
// the desktop write different key sets.
type fullBackupSource struct {
	Projects      []models.Project
	Settings      models.AppSettings
	ActiveID      string
	SettingsValue any
	CorpusValue   any
	Tombstones    []models.ProjectDeletionTombstone
	SharedSources []models.LocalSourceDocument
}

// ExportFullBackup writes settings, corpus, shared sources, tombstones and
// every book into one readable JSON file. The per-book batch below stays the
// way to export books one by one; this file is the migration unit.
func (a *App) ExportFullBackup() {
	a.SaveSession()
	if a.session != nil && (a.session.BodyError != "" || a.session.BodyWriteError != "") {
		a.Error("当前书正文读取异常，未生成备份")
		return
	}
	source, err := a.snapshotFullBackup()
	if err != nil {
		a.Error("读取删除记录失败，未生成备份：" + err.Error())
		return
	}
	a.Toast("正在打包全量存档…")
	a.showSaveFile("导出全量存档", exportName("FullBackup", exportStamp(), "json"), []string{"json"}, func(path string) {
		a.Toast("正在写出全量存档…")
		go func() {
			count, err := a.writeFullBackupFile(path, source)
			a.runOnUI(func() {
				if err != nil {
					a.Error("写入全量存档失败：" + err.Error())
					return
				}
				a.Toast(fmt.Sprintf("全量存档已导出，共 %d 本书", count))
			})
		}()
	})
}

// snapshotFullBackup copies what the goroutine needs while still on the UI
// thread. A tombstone read failure aborts the export rather than writing a
// backup that could resurrect a deleted book.
func (a *App) snapshotFullBackup() (fullBackupSource, error) {
	source := fullBackupSource{
		Projects:      append([]models.Project(nil), a.projects...),
		Settings:      cloneAppSettings(a.settings),
		SettingsValue: a.backupSettingsObject(),
		CorpusValue:   a.backupCorpusNode(),
		SharedSources: append([]models.LocalSourceDocument(nil), a.sharedSources...),
	}
	if a.session != nil {
		source.ActiveID = a.session.Project.ID
	}
	tombstones, err := a.store.LoadDeletionTombstones()
	if err != nil {
		return fullBackupSource{}, err
	}
	source.Tombstones = tombstones
	return source, nil
}

// fullBackupDocument reads every book and encodes the full archive. It only
// touches the store and the snapshot, so the export runs it on a goroutine.
func (a *App) fullBackupDocument(source fullBackupSource) ([]byte, int, error) {
	var buffer bytes.Buffer
	err := frarchive.WriteFullJSON(&buffer, a.fullBackupStream(source))
	if err != nil {
		return nil, 0, fmt.Errorf("生成全量存档失败：%w", err)
	}
	return buffer.Bytes(), len(source.Projects), nil
}

func (a *App) fullBackupStream(source fullBackupSource) frarchive.FullBackupStream {
	return frarchive.FullBackupStream{
		Settings:          source.SettingsValue,
		Corpus:            source.CorpusValue,
		ActiveProjectID:   source.ActiveID,
		Tombstones:        source.Tombstones,
		ProjectCount:      len(source.Projects),
		SharedSourceCount: len(source.SharedSources),
		ProjectAt: func(index int) (frarchive.ExportProject, error) {
			if index < 0 || index >= len(source.Projects) {
				return frarchive.ExportProject{}, fmt.Errorf("书项目索引越界：%d", index)
			}
			return readExportProject(a.store, source.Settings, source.Projects[index])
		},
		SharedSourceAt: func(index int) (models.LocalSourceDocument, error) {
			if index < 0 || index >= len(source.SharedSources) {
				return models.LocalSourceDocument{}, fmt.Errorf("共享资料索引越界：%d", index)
			}
			doc := source.SharedSources[index]
			if doc.Content == "" {
				content, err := a.store.LoadSharedSourceContent(doc.ID)
				if err != nil {
					return models.LocalSourceDocument{}, fmt.Errorf("读取共享资料「%s」失败：%w", doc.Name, err)
				}
				doc.Content = content
			}
			return doc, nil
		},
	}
}

// writeFullBackupFile streams every book straight to a temporary file beside
// the destination and renames it on success, so a full backup never holds the
// whole archive in memory.
func (a *App) writeFullBackupFile(path string, source fullBackupSource) (int, error) {
	err := store.WriteFileAtomic(path, func(w io.Writer) error {
		return frarchive.WriteFullJSON(w, a.fullBackupStream(source))
	})
	if err != nil {
		return 0, err
	}
	return len(source.Projects), nil
}

func (a *App) exportAllProjects() {
	a.SaveSession()
	if a.session != nil && (a.session.BodyError != "" || a.session.BodyWriteError != "") {
		a.Error("当前书正文读取异常，未生成备份")
		return
	}
	// Every book is read on a goroutine: the loop touches the store and the
	// already-snapshotted settings, so a shelf of a hundred books does not stop the
	// window while it runs.
	projects := append([]models.Project(nil), a.projects...)
	settings := cloneAppSettings(a.settings)
	a.showOpenFolder("选择批量导出文件夹", func(dir string) {
		a.Toast("正在批量导出…")
		go func() {
			stamp := exportStamp()
			written := 0
			for _, project := range projects {
				entry, err := readExportProject(a.store, settings, project)
				if err != nil {
					a.runOnUI(func() { a.Error(err.Error()) })
					return
				}
				data, err := frarchive.ExportProjectJSON(
					entry.Project, entry.Payload, entry.Universe, entry.Source,
					entry.Translations, entry.Narrative, entry.StoryGraph,
				)
				if err != nil {
					title := entry.Project.Title
					a.runOnUI(func() { a.Error("生成「" + title + "」失败：" + err.Error()) })
					return
				}
				path := uniqueExportPath(dir, exportName(entry.Project.Title, stamp, "json"))
				if err := os.WriteFile(path, data, 0o600); err != nil {
					title := entry.Project.Title
					a.runOnUI(func() { a.Error("写入「" + title + "」失败：" + err.Error()) })
					return
				}
				written++
			}
			a.runOnUI(func() {
				a.Toast(fmt.Sprintf("已导出 %d 本书到 %s", written, dir))
				a.Invalidate()
			})
		}()
	})
}

// readExportProject is the blocking half of one book's place in a full backup: every
// store read it needs, with the failure named after the book so a message says which
// one stopped the export.
func readExportProject(st *store.Store, settings models.AppSettings, project models.Project) (frarchive.ExportProject, error) {
	if project.CoverImagePayload == nil && project.CoverImageExternal {
		cover, err := st.LoadProjectCover(project.ID)
		if err != nil {
			return frarchive.ExportProject{}, fmt.Errorf("读取「%s」封面失败：%w", project.Title, err)
		}
		if cover != "" {
			project.CoverImagePayload = &cover
		}
	}
	if err := checkPayloadPresent(st, project); err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」失败，未生成不完整的备份：%w", project.Title, err)
	}
	payload, err := st.LoadPayload(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」失败，未生成不完整的备份：%w", project.Title, err)
	}
	if err := ensurePayloadBodyIn(st, &payload, project.ID); err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」正文失败，未生成不完整的备份：%w", project.Title, err)
	}
	source, err := st.LoadSource(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的翻译原文失败：%w", project.Title, err)
	}
	translations, err := st.LoadTranslations(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的译文失败：%w", project.Title, err)
	}
	narrativeData, err := st.LoadNarrative(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的剧情线失败：%w", project.Title, err)
	}
	graphData, err := st.LoadStoryGraph(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的剧情线失败：%w", project.Title, err)
	}
	return frarchive.ExportProject{
		Project:      project,
		Payload:      payload,
		Universe:     settings.EnabledUniverseEntries(payload.EnabledUniverseEntryIDs),
		Source:       source,
		Translations: translations,
		Narrative:    narrativeData,
		StoryGraph:   graphData,
	}, nil
}

// ImportFullBackup reads a full backup, adds its books and merges settings
// that the archive actually contains. Missing keys keep the local value.
func (a *App) ImportFullBackup() {
	if a.fullImportBusy {
		a.Toast("正在恢复全量存档，请稍候")
		return
	}
	a.showOpenFile("导入全量存档", []string{"json"}, func(path string) {
		a.Toast("正在恢复全量存档…")
		go func() {
			a.importFullBackupFile(path)
		}()
	})
}

// applyFullBackup applies the archive in dependency order: books and shared
// sources first, then settings and corpus. A rejected archive never reaches
// the configuration steps.
func (a *App) applyFullBackup(full frarchive.FullBackup) (imported int, applyErr, settingsErr, corpusErr error) {
	imported, applyErr = a.applyFullArchive(full)
	if applyErr != nil {
		return imported, applyErr, nil, nil
	}
	settingsErr = a.mergeBackupSettings(full.Settings)
	if settingsErr != nil {
		return imported, nil, settingsErr, nil
	}
	corpusErr = a.mergeBackupCorpus(full.CorpusLibrary)
	return imported, nil, nil, corpusErr
}

// applyFullArchive merges the archive's deletion tombstones before restoring
// books. A tombstone newer than the local book's last edit wins: the book is
// removed locally, matching the permanent delete on the other device. A local
// book edited after the delete is kept and its stale tombstone is cleared so
// it can still be imported later.
func (a *App) applyFullArchive(full frarchive.FullBackup) (int, error) {
	if len(full.SharedSources) > 0 && a.sharedSourcesErr != "" {
		return 0, fmt.Errorf("共享资料库无法读取，未覆盖原文件：%s", a.sharedSourcesErr)
	}
	sharedCandidate := a.sharedSources
	if len(full.SharedSources) > 0 {
		sharedCandidate = mergeSharedSources(a.sharedSources, full.SharedSources)
	}

	existingTombstones, err := a.store.LoadDeletionTombstones()
	if err != nil {
		return 0, err
	}
	mergedTombstones := previewMergedTombstones(existingTombstones, full.DeletionTombstones)
	tombstones := make(map[string]int64, len(mergedTombstones))
	for _, item := range mergedTombstones {
		tombstones[item.ProjectID] = item.MarkedAt
	}
	var clearTombstones []string
	var deleteProjects []models.Project
	for _, project := range append([]models.Project(nil), a.projects...) {
		item, ok := tombstones[project.ID]
		if !ok {
			continue
		}
		if project.UpdatedAt.Millis() > item {
			clearTombstones = append(clearTombstones, project.ID)
			delete(tombstones, project.ID)
			continue
		}
		deleteProjects = append(deleteProjects, project)
	}
	backups := make([]frarchive.Backup, 0, len(full.Projects))
	for _, backup := range full.Projects {
		if _, deleted := tombstones[backup.Project.ID]; deleted {
			continue
		}
		backups = append(backups, backup)
	}
	seenBackups := make(map[string]bool, len(backups))
	txnIDs := make([]string, 0, len(backups)+len(deleteProjects))
	seenTxnIDs := make(map[string]bool, len(backups)+len(deleteProjects))
	addTxnID := func(id string) {
		if !seenTxnIDs[id] {
			seenTxnIDs[id] = true
			txnIDs = append(txnIDs, id)
		}
	}
	for _, backup := range backups {
		id := backup.Project.ID
		if err := store.ValidProjectID(id); err != nil {
			return 0, fmt.Errorf("导入书项目 id 无效：%w", err)
		}
		if seenBackups[id] {
			return 0, fmt.Errorf("存档包含重复书项目：%s", id)
		}
		seenBackups[id] = true
		addTxnID(id)
	}
	deleteIDs := make(map[string]bool, len(deleteProjects))
	for _, project := range deleteProjects {
		if err := store.ValidProjectID(project.ID); err != nil {
			return 0, fmt.Errorf("待删除书项目 id 无效：%w", err)
		}
		deleteIDs[project.ID] = true
		addTxnID(project.ID)
	}
	if a.session != nil && deleteIDs[a.session.Project.ID] {
		a.CloseProject()
	}

	txn, err := beginFullImportTxn(a.store, txnIDs)
	if err != nil {
		return 0, err
	}
	defer txn.close()

	var sharedSnapshot *fileContentSnapshot
	if len(full.SharedSources) > 0 {
		snapshot, snapErr := captureFileContent(filepath.Join(a.store.Root, "shared-sources.json"))
		if snapErr != nil {
			return txn.rollbackResult(snapErr, nil, nil)
		}
		sharedSnapshot = &snapshot
	}
	var tombstoneSnapshot *fileContentSnapshot
	if len(full.DeletionTombstones) > 0 || len(clearTombstones) > 0 || len(deleteProjects) > 0 {
		snapshot, snapErr := captureFileContent(filepath.Join(a.store.Root, "deletion_tombstones.json"))
		if snapErr != nil {
			return txn.rollbackResult(snapErr, sharedSnapshot, nil)
		}
		tombstoneSnapshot = &snapshot
	}
	rollback := func(cause error) (int, error) {
		return txn.rollbackResult(cause, sharedSnapshot, tombstoneSnapshot)
	}

	sharedEntries, imported, err := writeFullArchiveProjects(a.store, a.settings.OwnerID, backups)
	if err != nil {
		return rollback(err)
	}
	if len(full.DeletionTombstones) > 0 || len(clearTombstones) > 0 || len(deleteProjects) > 0 {
		if _, err := a.store.MergeDeletionTombstones(full.DeletionTombstones); err != nil {
			return rollback(err)
		}
		for _, id := range clearTombstones {
			if err := a.store.ClearDeletionTombstone(id); err != nil {
				return rollback(err)
			}
		}
		for _, project := range deleteProjects {
			if err := a.store.DeleteProject(project.ID); err != nil {
				return rollback(err)
			}
		}
	}
	if len(full.SharedSources) > 0 {
		if err := a.store.SaveSharedSources(sharedCandidate); err != nil {
			return rollback(err)
		}
	}

	if len(full.SharedSources) > 0 {
		a.publishSharedSources(sharedCandidate)
	}
	a.mergeUniverse(sharedEntries)
	a.RefreshProjects()
	a.showTrash = false
	a.refreshImportedOpenProject(backups)
	return imported, nil
}

func previewMergedTombstones(existing, incoming []models.ProjectDeletionTombstone) []models.ProjectDeletionTombstone {
	items := append([]models.ProjectDeletionTombstone(nil), existing...)
	indexByID := make(map[string]int, len(items))
	for i := range items {
		indexByID[items[i].ProjectID] = i
	}
	for _, item := range incoming {
		if item.ProjectID == "" || item.MarkedAt <= 0 {
			continue
		}
		if i, ok := indexByID[item.ProjectID]; ok {
			if item.MarkedAt > items[i].MarkedAt {
				items[i].MarkedAt = item.MarkedAt
			}
			continue
		}
		items = append(items, item)
		indexByID[item.ProjectID] = len(items) - 1
	}
	return items
}

type fileContentSnapshot struct {
	path    string
	existed bool
	data    []byte
}

func captureFileContent(path string) (fileContentSnapshot, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return fileContentSnapshot{path: path}, nil
	}
	if err != nil {
		return fileContentSnapshot{}, err
	}
	return fileContentSnapshot{path: path, existed: true, data: data}, nil
}

func (f *fileContentSnapshot) restore() error {
	if f == nil {
		return nil
	}
	if !f.existed {
		err := os.Remove(f.path)
		if err == nil || os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(f.path, f.data, 0o600)
}

type projectDirSnapshot struct {
	id       string
	existed  bool
	copyPath string
}

type fullImportTxn struct {
	store    *store.Store
	tempDir  string
	projects []projectDirSnapshot
}

func beginFullImportTxn(st *store.Store, ids []string) (*fullImportTxn, error) {
	for _, id := range ids {
		if err := store.ValidProjectID(id); err != nil {
			return nil, fmt.Errorf("书项目 id 无效：%w", err)
		}
	}
	tempDir, err := os.MkdirTemp(st.Root, ".full-import-rollback-")
	if err != nil {
		return nil, err
	}
	txn := &fullImportTxn{store: st, tempDir: tempDir}
	for i, id := range ids {
		dir := st.ProjectDir(id)
		info, statErr := os.Stat(dir)
		switch {
		case statErr == nil:
			if !info.IsDir() {
				txn.close()
				return nil, fmt.Errorf("书项目路径不是目录：%s", dir)
			}
			copyPath := filepath.Join(tempDir, fmt.Sprintf("%04d", i))
			if err := copyDirTree(dir, copyPath); err != nil {
				txn.close()
				return nil, fmt.Errorf("备份书项目「%s」失败：%w", id, err)
			}
			txn.projects = append(txn.projects, projectDirSnapshot{id: id, existed: true, copyPath: copyPath})
		case os.IsNotExist(statErr):
			txn.projects = append(txn.projects, projectDirSnapshot{id: id})
		default:
			txn.close()
			return nil, statErr
		}
	}
	return txn, nil
}

func (tx *fullImportTxn) rollbackResult(cause error, shared, tombstones *fileContentSnapshot) (int, error) {
	var rollbackErr error
	for _, item := range tx.projects {
		dir := tx.store.ProjectDir(item.id)
		if err := os.RemoveAll(dir); err != nil && rollbackErr == nil {
			rollbackErr = err
		}
		if item.existed {
			if err := copyDirTree(item.copyPath, dir); err != nil && rollbackErr == nil {
				rollbackErr = fmt.Errorf("恢复书项目「%s」失败：%w", item.id, err)
			}
		}
	}
	for _, snapshot := range []*fileContentSnapshot{shared, tombstones} {
		if err := snapshot.restore(); err != nil && rollbackErr == nil {
			rollbackErr = err
		}
	}
	if rollbackErr != nil {
		return 0, fmt.Errorf("%w（回滚未完全成功：%v）", cause, rollbackErr)
	}
	return 0, cause
}

func (tx *fullImportTxn) close() {
	if tx.tempDir != "" {
		_ = os.RemoveAll(tx.tempDir)
		tx.tempDir = ""
	}
}

func copyDirTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("源路径不是目录：%s", src)
	}
	if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		from := filepath.Join(src, entry.Name())
		to := filepath.Join(dst, entry.Name())
		entryInfo, err := entry.Info()
		if err != nil {
			return err
		}
		if entryInfo.IsDir() {
			if err := copyDirTree(from, to); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		if err := os.WriteFile(to, data, entryInfo.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func writeFullArchiveProjects(st *store.Store, ownerID string, backups []frarchive.Backup) ([]models.UniverseEntry, int, error) {
	shared := make([]models.UniverseEntry, 0)
	imported := 0
	for _, backup := range backups {
		entries, err := writeFullArchiveProject(st, ownerID, backup)
		if err != nil {
			return nil, 0, err
		}
		shared = append(shared, entries...)
		imported++
	}
	return shared, imported, nil
}

func writeFullArchiveProject(st *store.Store, ownerID string, backup frarchive.Backup) ([]models.UniverseEntry, error) {
	project := backup.Project
	if err := st.SaveProject(project); err != nil {
		return nil, fmt.Errorf("保存书项目「%s」失败：%w", project.Title, err)
	}
	payload := backup.Payload
	if err := st.SavePayload(project.ID, payload); err != nil {
		return nil, fmt.Errorf("保存书项目「%s」载荷失败：%w", project.Title, err)
	}
	if backup.SourceText != "" {
		if err := st.SaveSource(project.ID, backup.SourceText); err != nil {
			return nil, fmt.Errorf("保存书项目「%s」翻译原文失败：%w", project.Title, err)
		}
	}
	if len(backup.Translations) > 0 {
		translations := make([]models.TranslationSegment, 0, len(backup.Translations))
		for _, segment := range backup.Translations {
			segment.Project = project.ID
			segment.Owner = ownerID
			if segment.ID == "" {
				segment.ID = models.NewID()
			}
			translations = append(translations, segment)
		}
		if err := st.SaveTranslations(project.ID, translations); err != nil {
			return nil, fmt.Errorf("保存书项目「%s」译文失败：%w", project.Title, err)
		}
	}
	if len(backup.Narrative) > 0 && string(backup.Narrative) != "null" {
		if err := st.SaveNarrative(project.ID, backup.Narrative); err != nil {
			return nil, fmt.Errorf("保存书项目「%s」剧情线失败：%w", project.Title, err)
		}
	}
	if len(backup.StoryGraph) > 0 && string(backup.StoryGraph) != "null" {
		if err := st.SaveStoryGraph(project.ID, backup.StoryGraph); err != nil {
			return nil, fmt.Errorf("保存书项目「%s」故事图失败：%w", project.Title, err)
		}
	}
	return backup.UniverseEntries, nil
}

// backupSettingsObject starts from the iOS settings JSON and adds the keys
// Android reads. Extra keys are ignored by iOS and by desktop.
func (a *App) backupSettingsObject() map[string]any {
	data, _ := json.Marshal(a.settings)
	dict := map[string]any{}
	_ = json.Unmarshal(data, &dict)
	// Strip machine-local PC Core server configuration and device token so a
	// portable backup never leaks credentials or overwrites another device's bind setup.
	delete(dict, "coreDeviceToken")
	delete(dict, "coreServerEnabled")
	delete(dict, "coreServerPort")
	delete(dict, "coreBindMode")
	provider := a.settings.ActiveProvider()
	translationProvider := a.translationProvider()
	dict["globalPreset"] = a.settings.GlobalPreset
	dict["aiFlavorRules"] = a.settings.AIFlavorRules
	dict["worldBuildInstruction"] = a.settings.WorldBuildInstruction
	dict["plotOutlineInstruction"] = a.settings.PlotOutlineInstruction
	dict["imitationInstruction"] = a.settings.ImitationInstruction
	dict["inputBudgetTokens"] = a.settings.InputBudgetTokens
	dict["outputBudgetTokens"] = a.settings.ReservedOutputTokens
	dict["autoConversationSummary"] = a.settings.AutoConversationSummary
	dict["conversationSummaryThresholdPercent"] = a.settings.ConversationSummaryThresholdPercent
	dict["excludeAssistantChatHistory"] = a.settings.ExcludeAssistantChatHistory
	dict["summaryModel"] = a.settings.SummaryModel
	dict["owner"] = a.settings.OwnerID
	dict["corpusEnabled"] = a.settings.CorpusEnabled
	dict["requireApproval"] = a.settings.RequireAgentApproval
	dict["requireWorldApproval"] = a.settings.RequireWorldApproval
	dict["supportModel"] = ""
	dict["availableModels"] = []string{}
	dict["modelCapabilities"] = []any{}
	dict["composerDraft"] = ""
	dict["apiConfigured"] = false
	dict["promptTokens"] = int64(0)
	dict["completionTokens"] = int64(0)
	dict["promptCacheHitTokens"] = a.settings.GlobalPromptCacheHitTokens
	dict["promptCacheMissTokens"] = a.settings.GlobalPromptCacheMissTokens
	dict["cacheMetricsRequests"] = a.settings.GlobalCacheMetricsRequests
	dict["credentials"] = []any{}
	dict["activeCredentialId"] = ""
	cloned := cloneAppSettings(a.settings)
	dict["agents"] = cloned.Agents
	dict["skillProfiles"] = cloned.SkillProfiles
	dict["readerFont"] = string(a.settings.ReaderFont)
	dict["aiFlavorRulesDraft"] = a.settings.AIFlavorRules
	dict["promptBlocks"] = []any{}
	motionFPS := string(a.settings.MotionFrameRate)
	if motionFPS == "" {
		if a.settings.LimitAnimationFrameRate {
			motionFPS = string(models.MotionFPS60)
		} else {
			motionFPS = string(models.MotionFPS120)
		}
	}
	dict["motionFrameRate"] = motionFPS
	dict["writingFontSize"] = int(a.settings.BodyFontSize)
	dict["readingFontSize"] = int(a.settings.BodyFontSize)
	dict["primaryModel"] = ""
	dict["writingModel"] = ""
	dict["translationModel"] = ""
	dict["baseUrl"] = ""
	dict["apiKey"] = ""
	dict["temperature"] = 0.2
	dict["maxTokens"] = 4096
	dict["useStream"] = true
	if provider != nil {
		model := provider.ResolvedModel()
		dict["primaryModel"] = model
		dict["writingModel"] = model
		dict["baseUrl"] = provider.BaseURLForDisplay()
		dict["apiConfigured"] = provider.BaseURLForDisplay() != "" && model != ""
		if model != "" {
			dict["availableModels"] = []string{model}
		}
		dict["temperature"] = provider.Temperature
		dict["maxTokens"] = provider.MaxTokens
		dict["useStream"] = provider.Stream
	}
	if translationProvider != nil {
		dict["supportModel"] = translationProvider.ResolvedModel()
		dict["translationModel"] = translationProvider.ResolvedModel()
	}
	skills := make([]map[string]any, 0, len(a.settings.Skills))
	for _, skill := range a.settings.Skills {
		skills = append(skills, map[string]any{
			"id": skill.ID, "name": skill.Name, "content": skill.Content,
			"prompt": skill.Content, "enabled": skill.Enabled,
		})
	}
	dict["skills"] = skills
	worldbooks := make([]map[string]any, 0)
	for _, entry := range a.settings.UniverseEntries {
		if entry.Kind != models.UniverseWorldbook {
			continue
		}
		worldbooks = append(worldbooks, map[string]any{
			"id": entry.ID, "title": entry.Title, "content": entry.Body,
			"keywords": "", "enabled": entry.Enabled, "dynamic": false,
		})
	}
	dict["worldbooks"] = worldbooks
	return dict
}

// mergeBackupSettings overlays only keys present in the archive. It starts
// from the local settings map, which avoids resetting fields an Android
// backup never writes.
func (a *App) mergeBackupSettings(raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	archived := map[string]any{}
	if err := json.Unmarshal(raw, &archived); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	localData, err := json.Marshal(a.settings)
	if err != nil {
		return err
	}
	local := map[string]any{}
	if err := json.Unmarshal(localData, &local); err != nil {
		return err
	}

	// Secrets never travel in an archive, and credential ids are machine-local,
	// so the import keeps this machine's credential list and lets the migration
	// below attach any provider the archive brought in.
	delete(archived, "credentials")
	delete(archived, "credentialSecrets")
	delete(archived, "activeCredentialId")
	delete(archived, "activeCredentialID")

	normalizeOutputBudget(archived, local)
	normalizeSkillEntries(archived)
	mergeFlatWorldbooks(archived, local)
	mergeArchivedKeys(archived, local)

	// Android provider aliases only fill what a provider record is missing, so an iOS
	// export keeps its richer records and an Android archive still arrives with a
	// provider that can be called.
	a.mergeFlatProviderFields(local, archived)
	reconcileActiveProvider(local, a.settings.ActiveProviderID)
	if err := a.replaceSettings(local); err != nil {
		return err
	}
	a.ensureCredentialProfiles()
	return nil
}
