package app

import (
	"fmt"
	"path/filepath"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

type streamingImportJob struct {
	sharedCandidate    []models.LocalSourceDocument
	hasShared          bool
	incomingTombstones []models.ProjectDeletionTombstone
	clearTombstones    []string
	deleteProjects     []models.Project
	hasTombstoneWork   bool
	openDeleted        bool
	ownerID            string
}

func (a *App) prepareStreamingImport(
	plan *frarchive.FullBackupPlan,
	existingTombstones []models.ProjectDeletionTombstone,
) (*streamingImportJob, error) {
	header := plan.Header
	if len(header.SharedSources) > 0 && a.sharedSourcesErr != "" {
		return nil, fmt.Errorf("共享资料库无法读取，未覆盖原文件：%s", a.sharedSourcesErr)
	}
	job := &streamingImportJob{ownerID: a.settings.OwnerID}
	if len(header.SharedSources) > 0 {
		job.hasShared = true
		job.sharedCandidate = mergeSharedSources(a.sharedSources, header.SharedSources)
	}
	mergedTombstones := previewMergedTombstones(existingTombstones, header.DeletionTombstones)
	tombstones := make(map[string]int64, len(mergedTombstones))
	for _, item := range mergedTombstones {
		tombstones[item.ProjectID] = item.MarkedAt
	}
	for _, project := range append([]models.Project(nil), a.projects...) {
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

	var sharedSnapshot *fileContentSnapshot
	if job.hasShared {
		snapshot, snapErr := captureFileContent(filepath.Join(a.store.Root, "shared-sources.json"))
		if snapErr != nil {
			_, rollbackErr := txn.rollbackResult(snapErr, nil, nil)
			return nil, 0, rollbackErr
		}
		sharedSnapshot = &snapshot
	}
	var tombstoneSnapshot *fileContentSnapshot
	if job.hasTombstoneWork {
		snapshot, snapErr := captureFileContent(filepath.Join(a.store.Root, "deletion_tombstones.json"))
		if snapErr != nil {
			_, rollbackErr := txn.rollbackResult(snapErr, sharedSnapshot, nil)
			return nil, 0, rollbackErr
		}
		tombstoneSnapshot = &snapshot
	}
	rollback := func(cause error) ([]models.UniverseEntry, int, error) {
		_, err := txn.rollbackResult(cause, sharedSnapshot, tombstoneSnapshot)
		return nil, 0, err
	}

	shared := make([]models.UniverseEntry, 0)
	imported := 0
	if err := plan.EachProject(func(backup frarchive.Backup) error {
		entries, writeErr := writeFullArchiveProject(a.store, job.ownerID, backup)
		if writeErr != nil {
			return writeErr
		}
		shared = append(shared, entries...)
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
		if err := a.store.SaveSharedSources(job.sharedCandidate); err != nil {
			return rollback(err)
		}
	}
	return shared, imported, nil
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
			a.publishSharedSources(job.sharedCandidate)
		}
		a.mergeUniverse(sharedEntries)
		a.RefreshProjects()
		a.showTrash = false
		settingsErr := a.mergeBackupSettings(plan.Header.Settings)
		corpusErr := a.mergeBackupCorpus(plan.Header.CorpusLibrary)
		switch {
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
