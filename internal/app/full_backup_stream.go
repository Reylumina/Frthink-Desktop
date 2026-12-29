package app

import (
	"fmt"
	"maps"
	"slices"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
)

// streamingImportJob wraps the core import job with the UI-only flag that the
// open book is one of the tombstoned projects and must be closed first.
type streamingImportJob struct {
	*backup.ImportJob
	openDeleted bool
}

func (a *App) prepareStreamingImport(
	plan *frarchive.FullBackupPlan,
	existingTombstones []models.ProjectDeletionTombstone,
) (*streamingImportJob, error) {
	coreJob, err := backup.PrepareImport(plan, existingTombstones, backup.LocalState{
		OwnerID:          a.settings.OwnerID,
		SharedSourcesErr: a.sharedSourcesErr,
		SharedSources:    a.sharedSources,
		SharedRunes:      a.sharedSourceRunes,
		SharedPreviews:   a.sharedSourcePrev,
		Projects:         a.projects,
	})
	if err != nil {
		return nil, err
	}
	job := &streamingImportJob{ImportJob: coreJob}
	if a.session != nil {
		job.openDeleted = slices.ContainsFunc(coreJob.DeleteProjects, func(project models.Project) bool {
			return project.ID == a.session.Project.ID
		})
	}
	return job, nil
}

func (a *App) executeStreamingImport(
	plan *frarchive.FullBackupPlan,
	job *streamingImportJob,
) ([]models.UniverseEntry, int, error) {
	return backup.ExecuteImport(a.store, plan, job.ImportJob)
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
		if job.HasShared {
			a.sharedSourceRunes = maps.Clone(job.SharedRunes)
			a.sharedSourcePrev = maps.Clone(job.SharedPreviews)
			a.publishSharedSources(job.SharedCandidate)
		}
		a.RefreshProjects()
		a.showTrash = false
		a.invalidateSidebar()
		affected := append(slices.Clone(job.DeletedIDs), plan.ProjectIDs()...)
		a.refreshImportedProjects(affected)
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
