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
	shared := c.sharedSources
	coreJob, err := c.host.Workspace().PrepareStreamingImport(plan, existingTombstones, workspace.LocalBackupState{
		OwnerID:          c.host.settingsDocument().OwnerID,
		SharedSourcesErr: shared.err,
		SharedSources:    shared.docs,
		SharedRunes:      shared.runes,
		SharedPreviews:   shared.previews,
		Projects:         c.shelf.projectSnapshot(),
	})
	if err != nil {
		return nil, err
	}
	job := &streamingImportJob{ImportJob: coreJob}
	if s := c.host.Session(); s != nil {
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
	return c.host.Workspace().ExecuteStreamingImport(plan, job.ImportJob)
}

// importFullBackupFile runs the streaming restore off the UI thread. The disk
// transaction keeps only the current book decoded; the UI thread snapshots
// local books, closes an open book that a tombstone deletes, and commits the
// merged settings, corpus and shared sources at the end.
func (c *archiveController) importFullBackupFile(path string) {
	plan, err := c.host.Workspace().PlanFullImport(path)
	if err != nil {
		c.reportPlanError(err)
		return
	}
	defer func() { _ = plan.Close() }()
	existingTombstones, err := c.host.Workspace().LoadDeletionTombstones()
	if err != nil {
		c.reportPlanError(err)
		return
	}
	job, prepareErr := c.prepareImportJob(plan, existingTombstones)
	if c.host.isClosed() {
		return
	}
	if prepareErr != nil {
		c.host.runOnUI(func() {
			c.host.Error("导入书项目失败：" + prepareErr.Error())
			c.host.Toast("全量存档未导入，本机项目与设置保持不变")
			c.bumpRev()
		})
		return
	}
	sharedEntries, imported, applyErr := c.executeStreamingImport(plan, job)
	c.host.runOnUI(func() {
		c.finishStreamingImport(streamingImportOutcome{
			plan:          plan,
			job:           job,
			sharedEntries: sharedEntries,
			imported:      imported,
			applyErr:      applyErr,
		})
	})
}

func (c *archiveController) reportPlanError(err error) {
	c.host.runOnUI(func() {
		c.host.Error("导入全量存档失败：" + err.Error())
		c.bumpRev()
	})
}

func (c *archiveController) prepareImportJob(plan *workspace.FullBackupPlan, tombstones []models.ProjectDeletionTombstone) (job *streamingImportJob, prepareErr error) {
	c.host.runOnUI(func() {
		if c.imports.busy {
			prepareErr = fmt.Errorf("正在恢复全量存档，请稍候")
			return
		}
		c.imports.busy = true
		c.bumpRev()
		job, prepareErr = c.prepareStreamingImport(plan, tombstones)
		if prepareErr != nil {
			c.imports.busy = false
			c.bumpRev()
			return
		}
		if job.openDeleted {
			c.shelf.CloseProject()
		}
	})
	return job, prepareErr
}

type streamingImportOutcome struct {
	plan          *workspace.FullBackupPlan
	job           *streamingImportJob
	sharedEntries []models.UniverseEntry
	imported      int
	applyErr      error
}

func (c *archiveController) finishStreamingImport(outcome streamingImportOutcome) {
	c.imports.busy = false
	if outcome.applyErr != nil {
		c.host.Error("导入书项目失败：" + outcome.applyErr.Error())
		c.host.Toast("全量存档未导入，本机项目与设置保持不变")
		c.bumpRev()
		return
	}
	c.applyStreamingImportShared(outcome.job)
	c.shelf.RefreshProjects()
	c.shelf.setShowTrash(false)
	c.host.invalidateSidebar()
	affected := append(slices.Clone(outcome.job.DeletedIDs), outcome.plan.ProjectIDs()...)
	c.refreshImportedProjects(affected)
	settingsErr, corpusErr := c.mergeImportedSettings(outcome.plan.Settings, outcome.plan.CorpusLibrary, outcome.sharedEntries)
	c.reportImportMerge(outcome.imported, settingsErr, corpusErr)
	c.bumpRev()
}

func (c *archiveController) applyStreamingImportShared(job *streamingImportJob) {
	if !job.HasShared {
		return
	}
	shared := c.sharedSources
	shared.runes = maps.Clone(job.SharedRunes)
	shared.previews = maps.Clone(job.SharedPreviews)
	shared.publish(job.SharedCandidate)
}

func (c *archiveController) reportImportMerge(imported int, settingsErr, corpusErr error) {
	switch {
	case settingsErr != nil && corpusErr != nil:
		c.host.Error(fmt.Sprintf("导入设置失败：%v；导入语料库失败：%v", settingsErr, corpusErr))
		c.host.Toast(fmt.Sprintf("全量存档已恢复，%d 本书，设置与语料库未完整合并", imported))
	case settingsErr != nil:
		c.host.Error("导入设置失败：" + settingsErr.Error())
		c.host.Toast(fmt.Sprintf("全量存档已恢复，%d 本书，设置未完整合并", imported))
	case corpusErr != nil:
		c.host.Error("导入语料库失败：" + corpusErr.Error())
		c.host.Toast(fmt.Sprintf("全量存档已恢复，%d 本书，语料库未完整合并", imported))
	default:
		c.host.Toast(fmt.Sprintf("全量存档已恢复，共 %d 本书", imported))
	}
}
