package app

import (
	"encoding/json"
	"fmt"
	"os"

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
	go func() {
		data, count, err := a.fullBackupDocument(source)
		a.runOnUI(func() {
			if err != nil {
				a.Error(err.Error())
				return
			}
			a.showSaveFile("导出全量存档", exportName("FullBackup", exportStamp(), "json"), []string{"json"}, func(path string) {
				a.Toast("正在写出全量存档…")
				go func() {
					err := os.WriteFile(path, data, 0o600)
					a.runOnUI(func() {
						if err != nil {
							a.Error("写入全量存档失败：" + err.Error())
							return
						}
						a.Toast(fmt.Sprintf("全量存档已导出，共 %d 本书", count))
					})
				}()
			})
		})
	}()
}

// snapshotFullBackup copies what the goroutine needs while still on the UI
// thread. A tombstone read failure aborts the export rather than writing a
// backup that could resurrect a deleted book.
func (a *App) snapshotFullBackup() (fullBackupSource, error) {
	source := fullBackupSource{
		Projects:      append([]models.Project(nil), a.projects...),
		Settings:      a.settings,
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
	entries := make([]frarchive.ExportProject, 0, len(source.Projects))
	for _, project := range source.Projects {
		entry, err := readExportProject(a.store, source.Settings, project)
		if err != nil {
			return nil, 0, err
		}
		entries = append(entries, entry)
	}
	data, err := frarchive.ExportFullJSON(
		source.SettingsValue, entries, source.ActiveID,
		source.CorpusValue, source.Tombstones, source.SharedSources,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("生成全量存档失败：%w", err)
	}
	return data, len(entries), nil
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
	settings := a.settings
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
	a.showOpenFile("导入全量存档", []string{"json", frarchive.FileExtension}, func(path string) {
		a.Toast("正在恢复全量存档…")
		go func() {
			full, err := frarchive.ReadFull(path)
			a.Update(func() {
				if err != nil {
					a.Error("导入全量存档失败：" + err.Error())
					a.Invalidate()
					return
				}
				imported, applyErr := a.applyFullArchive(full)
				settingsErr := a.mergeBackupSettings(full.Settings)
				corpusErr := a.mergeBackupCorpus(full.CorpusLibrary)
				switch {
				case applyErr != nil:
					a.Error("导入书项目失败：" + applyErr.Error())
					a.Toast(fmt.Sprintf("全量存档已恢复，%d 本书，设置合并状态需检查", imported))
				case settingsErr != nil:
					a.Error("导入设置失败：" + settingsErr.Error())
					a.Toast(fmt.Sprintf("全量存档已恢复，%d 本书，设置未完整合并", imported))
				case corpusErr != nil:
					a.Error("导入语料库失败：" + corpusErr.Error())
					a.Toast(fmt.Sprintf("全量存档已恢复，%d 本书，语料库未完整合并", imported))
				default:
					a.Toast(fmt.Sprintf("全量存档已恢复，共 %d 本书", imported))
				}
				a.Invalidate()
			})
		}()
	})
}

// applyFullArchive merges the archive's deletion tombstones before restoring
// books. A tombstone newer than the local book's last edit wins: the book is
// removed locally, matching the permanent delete on the other device. A local
// book edited after the delete is kept and its stale tombstone is cleared so
// it can still be imported later.
func (a *App) applyFullArchive(full frarchive.FullBackup) (int, error) {
	if len(full.SharedSources) > 0 {
		a.sharedSources = mergeSharedSources(a.sharedSources, full.SharedSources)
		if err := a.store.SaveSharedSources(a.sharedSources); err != nil {
			return 0, err
		}
	}
	merged, err := a.store.MergeDeletionTombstones(full.DeletionTombstones)
	if err != nil {
		return 0, err
	}
	tombstones := make(map[string]models.ProjectDeletionTombstone, len(merged))
	for _, item := range merged {
		tombstones[item.ProjectID] = item
	}
	for _, project := range append([]models.Project(nil), a.projects...) {
		item, ok := tombstones[project.ID]
		if !ok {
			continue
		}
		if project.UpdatedAt.Millis() > item.MarkedAt {
			_ = a.store.ClearDeletionTombstone(project.ID)
			delete(tombstones, project.ID)
			continue
		}
		if a.session != nil && a.session.Project.ID == project.ID {
			a.CloseProject()
		}
		if err := a.store.DeleteProject(project.ID); err != nil {
			return 0, err
		}
	}
	backups := make([]frarchive.Backup, 0, len(full.Projects))
	for _, backup := range full.Projects {
		if _, deleted := tombstones[backup.Project.ID]; deleted {
			continue
		}
		backups = append(backups, backup)
	}
	return a.applyArchive(backups)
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
	dict["agents"] = a.settings.Agents
	dict["skillProfiles"] = a.settings.SkillProfiles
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
