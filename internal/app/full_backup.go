package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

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
	settings := cloneAppSettings(a.settings)
	projects := append([]models.Project(nil), a.projects...)
	for i := range projects {
		projects[i] = cloneProjectForExport(projects[i])
	}
	source := fullBackupSource{
		Projects:      projects,
		Settings:      settings,
		SettingsValue: backupSettingsObjectFrom(settings),
		CorpusValue:   backupCorpusNodeFrom(settings),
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
	for i := range projects {
		projects[i] = cloneProjectForExport(projects[i])
	}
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
				if err := store.WriteFileAtomic(path, func(w io.Writer) error {
					_, err := w.Write(data)
					return err
				}); err != nil {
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

type savedPath struct {
	path    string
	existed bool
	isDir   bool
	saved   string
}

type projectDirSnapshot struct {
	id       string
	existed  bool
	copyPath string
}

type fullImportTxn struct {
	store       *store.Store
	tempDir     string
	snapshotSeq int
	projects    []projectDirSnapshot
}

func (tx *fullImportTxn) nextSnapshot(label string) string {
	tx.snapshotSeq++
	return filepath.Join(tx.tempDir, fmt.Sprintf("%s-%04d", label, tx.snapshotSeq))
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
	for _, id := range ids {
		dir := st.ProjectDir(id)
		info, statErr := os.Stat(dir)
		switch {
		case statErr == nil:
			if !info.IsDir() {
				txn.close()
				return nil, fmt.Errorf("书项目路径不是目录：%s", dir)
			}
			copyPath := txn.nextSnapshot("project")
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

// capturePath streams a file or directory into the transaction's rollback
// area before an import overwrites it.
func (tx *fullImportTxn) capturePath(path string) (savedPath, error) {
	saved := tx.nextSnapshot("path")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return savedPath{path: path}, nil
	}
	if err != nil {
		return savedPath{}, err
	}
	if info.IsDir() {
		if err := copyDirTree(path, saved); err != nil {
			return savedPath{}, err
		}
		return savedPath{path: path, existed: true, isDir: true, saved: saved}, nil
	}
	if !info.Mode().IsRegular() {
		return savedPath{}, fmt.Errorf("无法备份非普通文件：%s", path)
	}
	if err := copyFileStreaming(path, saved); err != nil {
		return savedPath{}, err
	}
	return savedPath{path: path, existed: true, saved: saved}, nil
}

func (snap savedPath) restore() error {
	if snap.path == "" {
		return nil
	}
	if err := os.RemoveAll(snap.path); err != nil {
		return err
	}
	if !snap.existed {
		return nil
	}
	if snap.isDir {
		return copyDirTree(snap.saved, snap.path)
	}
	return copyFileStreaming(snap.saved, snap.path)
}

func (tx *fullImportTxn) rollbackResult(cause error, snapshots ...savedPath) error {
	var errs []error
	for _, item := range tx.projects {
		dir := tx.store.ProjectDir(item.id)
		if err := os.RemoveAll(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("清理书项目「%s」失败：%w", item.id, err))
		}
		if item.existed {
			if err := copyDirTree(item.copyPath, dir); err != nil {
				errs = append(errs, fmt.Errorf("恢复书项目「%s」失败：%w", item.id, err))
			}
		}
	}
	for _, snapshot := range slices.Backward(snapshots) {
		if err := snapshot.restore(); err != nil {
			errs = append(errs, fmt.Errorf("恢复 %s 失败：%w", snapshot.path, err))
		}
	}
	if len(errs) > 0 {
		return errors.Join(cause, fmt.Errorf("回滚未完全成功：%w", errors.Join(errs...)))
	}
	return cause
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
		if !entryInfo.Mode().IsRegular() {
			return fmt.Errorf("无法复制非普通文件：%s", from)
		}
		if err := copyFileStreaming(from, to); err != nil {
			return err
		}
	}
	return nil
}

func copyFileStreaming(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	return store.WriteFileAtomic(dst, func(w io.Writer) error {
		_, err := io.Copy(w, in)
		return err
	})
}

// backupSettingsObject starts from the iOS settings JSON and adds the keys
// Android reads. Extra keys are ignored by iOS and by desktop.
func (a *App) backupSettingsObject() map[string]any {
	return backupSettingsObjectFrom(cloneAppSettings(a.settings))
}

// backupSettingsObjectFrom builds the portable settings object from a snapshot
// whose nested slices are already private to this export.
func backupSettingsObjectFrom(settings models.AppSettings) map[string]any {
	data, _ := json.Marshal(settings)
	dict := map[string]any{}
	_ = json.Unmarshal(data, &dict)
	// Strip machine-local PC Core server configuration and device token so a
	// portable backup never leaks credentials or overwrites another device's bind setup.
	delete(dict, "coreDeviceToken")
	delete(dict, "coreServerEnabled")
	delete(dict, "coreServerPort")
	delete(dict, "coreBindMode")
	provider := settings.ActiveProvider()
	translationProvider := translationProviderFor(settings)
	dict["globalPreset"] = settings.GlobalPreset
	dict["aiFlavorRules"] = settings.AIFlavorRules
	dict["worldBuildInstruction"] = settings.WorldBuildInstruction
	dict["plotOutlineInstruction"] = settings.PlotOutlineInstruction
	dict["imitationInstruction"] = settings.ImitationInstruction
	dict["inputBudgetTokens"] = settings.InputBudgetTokens
	dict["outputBudgetTokens"] = settings.ReservedOutputTokens
	dict["autoConversationSummary"] = settings.AutoConversationSummary
	dict["conversationSummaryThresholdPercent"] = settings.ConversationSummaryThresholdPercent
	dict["excludeAssistantChatHistory"] = settings.ExcludeAssistantChatHistory
	dict["summaryModel"] = settings.SummaryModel
	dict["owner"] = settings.OwnerID
	dict["corpusEnabled"] = settings.CorpusEnabled
	dict["requireApproval"] = settings.RequireAgentApproval
	dict["requireWorldApproval"] = settings.RequireWorldApproval
	dict["supportModel"] = ""
	dict["availableModels"] = []string{}
	dict["modelCapabilities"] = []any{}
	dict["composerDraft"] = ""
	dict["apiConfigured"] = false
	dict["promptTokens"] = int64(0)
	dict["completionTokens"] = int64(0)
	dict["promptCacheHitTokens"] = settings.GlobalPromptCacheHitTokens
	dict["promptCacheMissTokens"] = settings.GlobalPromptCacheMissTokens
	dict["cacheMetricsRequests"] = settings.GlobalCacheMetricsRequests
	dict["credentials"] = []any{}
	dict["activeCredentialId"] = ""
	dict["agents"] = settings.Agents
	dict["skillProfiles"] = settings.SkillProfiles
	dict["readerFont"] = string(settings.ReaderFont)
	dict["aiFlavorRulesDraft"] = settings.AIFlavorRules
	dict["promptBlocks"] = []any{}
	motionFPS := string(settings.MotionFrameRate)
	if motionFPS == "" {
		if settings.LimitAnimationFrameRate {
			motionFPS = string(models.MotionFPS60)
		} else {
			motionFPS = string(models.MotionFPS120)
		}
	}
	dict["motionFrameRate"] = motionFPS
	dict["writingFontSize"] = int(settings.BodyFontSize)
	dict["readingFontSize"] = int(settings.BodyFontSize)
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
	skills := make([]map[string]any, 0, len(settings.Skills))
	for _, skill := range settings.Skills {
		skills = append(skills, map[string]any{
			"id": skill.ID, "name": skill.Name, "content": skill.Content,
			"prompt": skill.Content, "enabled": skill.Enabled,
		})
	}
	dict["skills"] = skills
	worldbooks := make([]map[string]any, 0)
	for _, entry := range settings.UniverseEntries {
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
	previous := a.settings
	next := cloneAppSettings(a.settings)
	if err := a.applyBackupSettings(&next, raw); err != nil {
		return err
	}
	return a.commitImportedSettings(previous, next, true)
}
