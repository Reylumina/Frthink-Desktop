package app

import (
	"fmt"
	"maps"
	"slices"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

// streamingImportJob wraps the core import job with the UI-only flag that the
// open book is one of the tombstoned projects and must be closed first.
type streamingImportJob struct {
	*workspace.ImportJob
	openDeleted bool
}

func (c *archiveController) prepareStreamingImport(
	plan *workspace.FullBackupPlan,
	existingTombstones []models.ProjectDeletionTombstone,
) (*streamingImportJob, error) {
	shared := c.app.sharedSources
	coreJob, err := c.app.ws.PrepareStreamingImport(plan, existingTombstones, workspace.LocalBackupState{
		OwnerID:          c.app.settings.OwnerID,
		SharedSourcesErr: shared.err,
		SharedSources:    shared.docs,
		SharedRunes:      shared.runes,
		SharedPreviews:   shared.previews,
		Projects:         c.app.shelf.projects,
	})
	if err != nil {
		return nil, err
	}
	job := &streamingImportJob{ImportJob: coreJob}
	if s := c.app.session; s != nil {
		job.openDeleted = slices.ContainsFunc(coreJob.DeleteProjects, func(project models.Project) bool {
			return project.ID == s.Project.ID
		})
	}
	return job, nil
}

func (c *archiveController) executeStreamingImport(
	plan *workspace.FullBackupPlan,
	job *streamingImportJob,
) ([]models.UniverseEntry, int, error) {
	return c.app.ws.ExecuteStreamingImport(plan, job.ImportJob)
}

// importFullBackupFile runs the streaming restore off the UI thread. The disk
// transaction keeps only the current book decoded; the UI thread snapshots
// local books, closes an open book that a tombstone deletes, and commits the
// merged settings, corpus and shared sources at the end.
func (c *archiveController) importFullBackupFile(path string) {
	reportPlanError := func(err error) {
		c.app.runOnUI(func() {
			c.app.Error("导入全量存档失败：" + err.Error())
			c.bumpRev()
		})
	}
	plan, err := c.app.ws.PlanFullImport(path)
	if err != nil {
		reportPlanError(err)
		return
	}
	defer func() { _ = plan.Close() }()
	existingTombstones, err := c.app.ws.LoadDeletionTombstones()
	if err != nil {
		reportPlanError(err)
		return
	}
	var job *streamingImportJob
	var prepareErr error
	c.app.runOnUI(func() {
		if c.fullImportBusy {
			prepareErr = fmt.Errorf("正在恢复全量存档，请稍候")
			return
		}
		c.fullImportBusy = true
		c.bumpRev()
		job, prepareErr = c.prepareStreamingImport(plan, existingTombstones)
		if prepareErr != nil {
			c.fullImportBusy = false
			c.bumpRev()
			return
		}
		if job.openDeleted {
			c.app.CloseProject()
		}
	})
	if c.app.closed.Load() {
		return
	}
	if prepareErr != nil {
		c.app.runOnUI(func() {
			c.app.Error("导入书项目失败：" + prepareErr.Error())
			c.app.Toast("全量存档未导入，本机项目与设置保持不变")
			c.bumpRev()
		})
		return
	}
	sharedEntries, imported, applyErr := c.executeStreamingImport(plan, job)
	c.app.runOnUI(func() {
		c.fullImportBusy = false
		if applyErr != nil {
			c.app.Error("导入书项目失败：" + applyErr.Error())
			c.app.Toast("全量存档未导入，本机项目与设置保持不变")
			c.bumpRev()
			return
		}
		if job.HasShared {
			shared := c.app.sharedSources
			shared.runes = maps.Clone(job.SharedRunes)
			shared.previews = maps.Clone(job.SharedPreviews)
			shared.publish(job.SharedCandidate)
		}
		c.app.shelf.RefreshProjects()
		c.app.shelf.setShowTrash(false)
		c.app.invalidateSidebar()
		affected := append(slices.Clone(job.DeletedIDs), plan.ProjectIDs()...)
		c.refreshImportedProjects(affected)
		settingsErr, corpusErr := c.app.mergeImportedSettings(plan.Header.Settings, plan.Header.CorpusLibrary, sharedEntries)
		switch {
		case settingsErr != nil && corpusErr != nil:
			c.app.Error(fmt.Sprintf("导入设置失败：%v；导入语料库失败：%v", settingsErr, corpusErr))
			c.app.Toast(fmt.Sprintf("全量存档已恢复，%d 本书，设置与语料库未完整合并", imported))
		case settingsErr != nil:
			c.app.Error("导入设置失败：" + settingsErr.Error())
			c.app.Toast(fmt.Sprintf("全量存档已恢复，%d 本书，设置未完整合并", imported))
		case corpusErr != nil:
			c.app.Error("导入语料库失败：" + corpusErr.Error())
			c.app.Toast(fmt.Sprintf("全量存档已恢复，%d 本书，语料库未完整合并", imported))
		default:
			c.app.Toast(fmt.Sprintf("全量存档已恢复，共 %d 本书", imported))
		}
		c.bumpRev()
	})
}
