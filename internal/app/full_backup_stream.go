package app

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"unicode/utf8"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

type streamingImportJob struct {
	sharedCandidate    []models.LocalSourceDocument
	sharedRunes        map[string]int
	sharedPreviews     map[string]string
	localSources       []models.LocalSourceDocument
	localRunes         map[string]int
	localPreviews      map[string]string
	hasShared          bool
	incomingTombstones []models.ProjectDeletionTombstone
	clearTombstones    []string
	deleteProjects     []models.Project
	deletedIDs         []string
	hasTombstoneWork   bool
	openDeleted        bool
	ownerID            string
}

func (a *App) prepareStreamingImport(
	plan *frarchive.FullBackupPlan,
	existingTombstones []models.ProjectDeletionTombstone,
) (*streamingImportJob, error) {
	header := plan.Header
	if header.SharedSourceCount > 0 && a.sharedSourcesErr != "" {
		return nil, fmt.Errorf("共享资料库无法读取，未覆盖原文件：%s", a.sharedSourcesErr)
	}
	job := &streamingImportJob{ownerID: a.settings.OwnerID}
	if header.SharedSourceCount > 0 {
		job.hasShared = true
		job.localSources = slices.Clone(a.sharedSources)
		job.localRunes = maps.Clone(a.sharedSourceRunes)
		job.localPreviews = maps.Clone(a.sharedSourcePrev)
	}
	mergedTombstones := previewMergedTombstones(existingTombstones, header.DeletionTombstones)
	tombstones := make(map[string]int64, len(mergedTombstones))
	for _, item := range mergedTombstones {
		tombstones[item.ProjectID] = item.MarkedAt
	}
	for _, project := range slices.Clone(a.projects) {
		markedAt, ok := tombstones[project.ID]
		if !ok {
			continue
		}
		if project.UpdatedAt.Millis() > markedAt {
			job.clearTombstones = append(job.clearTombstones, project.ID)
			delete(tombstones, project.ID)
			continue
		}
		if err := store.ValidProjectID(project.ID); err != nil {
			return nil, fmt.Errorf("待删除书项目 id 无效：%w", err)
		}
		job.deleteProjects = append(job.deleteProjects, project)
		job.deletedIDs = append(job.deletedIDs, project.ID)
	}
	job.incomingTombstones = header.DeletionTombstones
	job.hasTombstoneWork = len(header.DeletionTombstones) > 0 ||
		len(job.clearTombstones) > 0 || len(job.deleteProjects) > 0
	if a.session != nil {
		for _, project := range job.deleteProjects {
			if project.ID == a.session.Project.ID {
				job.openDeleted = true
				break
			}
		}
	}
	return job, nil
}

func (a *App) executeStreamingImport(
	plan *frarchive.FullBackupPlan,
	job *streamingImportJob,
) ([]models.UniverseEntry, int, error) {
	txnIDs := make([]string, 0, len(job.deleteProjects)+plan.KeptProjects())
	seen := make(map[string]bool, cap(txnIDs))
	for _, project := range job.deleteProjects {
		if !seen[project.ID] {
			seen[project.ID] = true
			txnIDs = append(txnIDs, project.ID)
		}
	}
	for _, id := range plan.ProjectIDs() {
		if !seen[id] {
			seen[id] = true
			txnIDs = append(txnIDs, id)
		}
	}
	txn, err := beginFullImportTxn(a.store, txnIDs)
	if err != nil {
		return nil, 0, err
	}
	defer txn.close()

	var snapshots []savedPath
	capture := func(path string) error {
		snapshot, snapErr := txn.capturePath(path)
		if snapErr != nil {
			return snapErr
		}
		snapshots = append(snapshots, snapshot)
		return nil
	}
	if job.hasShared {
		if err := capture(filepath.Join(a.store.Root, "shared-sources.json")); err != nil {
			return nil, 0, txn.rollbackResult(err, snapshots...)
		}
		if err := capture(filepath.Join(a.store.Root, "shared-sources")); err != nil {
			return nil, 0, txn.rollbackResult(err, snapshots...)
		}
	}
	if job.hasTombstoneWork {
		if err := capture(filepath.Join(a.store.Root, "deletion_tombstones.json")); err != nil {
			return nil, 0, txn.rollbackResult(err, snapshots...)
		}
	}
	rollback := func(cause error) ([]models.UniverseEntry, int, error) {
		return nil, 0, txn.rollbackResult(cause, snapshots...)
	}

	shared := make([]models.UniverseEntry, 0)
	imported := 0
	if err := plan.EachProject(func(backup frarchive.Backup) error {
		if err := writeImportedBook(a.store, job.ownerID, backup); err != nil {
			return err
		}
		shared = append(shared, backup.UniverseEntries...)
		imported++
		return nil
	}); err != nil {
		return rollback(err)
	}
	if job.hasTombstoneWork {
		if _, err := a.store.MergeDeletionTombstones(job.incomingTombstones); err != nil {
			return rollback(err)
		}
		for _, id := range job.clearTombstones {
			if err := a.store.ClearDeletionTombstone(id); err != nil {
				return rollback(err)
			}
		}
		for _, project := range job.deleteProjects {
			if err := a.store.DeleteProject(project.ID); err != nil {
				return rollback(err)
			}
		}
	}
	if job.hasShared {
		if err := a.importSharedSources(plan, job); err != nil {
			return rollback(err)
		}
	}
	return shared, imported, nil
}

// importSharedSources writes each archive document's content to its own store
// file while only keeping metadata in memory, then writes the merged index.
func (a *App) importSharedSources(plan *frarchive.FullBackupPlan, job *streamingImportJob) error {
	candidate := slices.Clone(job.localSources)
	byID := make(map[string]int, len(candidate))
	for i := range candidate {
		if candidate[i].ID == "" {
			candidate[i].ID = models.NewID()
		}
		byID[candidate[i].ID] = i
	}
	runes := maps.Clone(job.localRunes)
	if runes == nil {
		runes = make(map[string]int, len(candidate))
	}
	previews := maps.Clone(job.localPreviews)
	if previews == nil {
		previews = make(map[string]string, len(candidate))
	}
	for i := range candidate {
		doc := &candidate[i]
		if doc.Content != "" {
			runes[doc.ID] = utf8.RuneCountInString(doc.Content)
			previews[doc.ID] = preview(doc.Content, 70)
			continue
		}
		if _, ok := runes[doc.ID]; !ok {
			runes[doc.ID] = 0
			previews[doc.ID] = ""
		}
	}
	if err := plan.EachSharedSource(func(doc models.LocalSourceDocument) error {
		if doc.ID == "" {
			doc.ID = models.NewID()
		}
		content := doc.Content
		doc.Content = ""
		if index, ok := byID[doc.ID]; ok {
			if doc.ImportedAt <= candidate[index].ImportedAt {
				return nil
			}
			if err := a.storeSharedSourceContent(doc.ID, content, runes, previews); err != nil {
				return err
			}
			candidate[index] = doc
			return nil
		}
		if err := a.storeSharedSourceContent(doc.ID, content, runes, previews); err != nil {
			return err
		}
		byID[doc.ID] = len(candidate)
		candidate = append(candidate, doc)
		return nil
	}); err != nil {
		return err
	}
	if err := a.store.SaveSharedSourcesWithStats(candidate, runes, previews); err != nil {
		return err
	}
	job.sharedCandidate = candidate
	job.sharedRunes = runes
	job.sharedPreviews = previews
	return nil
}

func (a *App) storeSharedSourceContent(id, content string, runes map[string]int, previews map[string]string) error {
	count, previewText, err := a.store.SaveSharedSourceContent(id, content)
	if err != nil {
		return err
	}
	runes[id] = count
	previews[id] = previewText
	return nil
}

// importFullBackupFile runs the streaming restore off the UI thread. The disk
// transaction keeps only the current book decoded; the UI thread snapshots
// local books, closes an open book that a tombstone deletes, and commits the
// merged settings, corpus and shared sources at the end.
func (a *App) importFullBackupFile(path string) {
	reportPlanError := func(err error) {
		a.runOnUI(func() {
			a.Error("导入全量存档失败：" + err.Error())
			a.Invalidate()
		})
	}
	plan, err := frarchive.PlanFullImport(path)
	if err != nil {
		reportPlanError(err)
		return
	}
	defer func() { _ = plan.Close() }()
	existingTombstones, err := a.store.LoadDeletionTombstones()
	if err != nil {
		reportPlanError(err)
		return
	}
	var job *streamingImportJob
	var prepareErr error
	a.runOnUI(func() {
		if a.fullImportBusy {
			prepareErr = fmt.Errorf("正在恢复全量存档，请稍候")
			return
		}
		a.fullImportBusy = true
		job, prepareErr = a.prepareStreamingImport(plan, existingTombstones)
		if prepareErr != nil {
			a.fullImportBusy = false
			return
		}
		if job.openDeleted {
			a.CloseProject()
		}
	})
	if a.closed.Load() {
		return
	}
	if prepareErr != nil {
		a.runOnUI(func() {
			a.Error("导入书项目失败：" + prepareErr.Error())
			a.Toast("全量存档未导入，本机项目与设置保持不变")
			a.Invalidate()
		})
		return
	}
	sharedEntries, imported, applyErr := a.executeStreamingImport(plan, job)
	a.runOnUI(func() {
		a.fullImportBusy = false
		if applyErr != nil {
			a.Error("导入书项目失败：" + applyErr.Error())
			a.Toast("全量存档未导入，本机项目与设置保持不变")
			a.Invalidate()
			return
		}
		if job.hasShared {
			a.sharedSourceRunes = maps.Clone(job.sharedRunes)
			a.sharedSourcePrev = maps.Clone(job.sharedPreviews)
			a.publishSharedSources(job.sharedCandidate)
		}
		a.RefreshProjects()
		a.showTrash = false
		a.invalidateSidebar()
		affected := append(slices.Clone(job.deletedIDs), plan.ProjectIDs()...)
		a.refreshImportedOpenProjectIDs(affected)
		settingsErr, corpusErr := a.mergeImportedSettings(plan.Header.Settings, plan.Header.CorpusLibrary, sharedEntries)
		switch {
		case settingsErr != nil && corpusErr != nil:
			a.Error(fmt.Sprintf("导入设置失败：%v；导入语料库失败：%v", settingsErr, corpusErr))
			a.Toast(fmt.Sprintf("全量存档已恢复，%d 本书，设置与语料库未完整合并", imported))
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
}
