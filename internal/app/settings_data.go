package app

import (
	"context"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/core/models"
)

// Settings data tabs: archive & backup, storage & token usage, and about.

var trashRetentionChoices = []settingsview.TrashRetentionChoice{
	{Label: "不自动清理", Days: 0},
	{Label: "保留 7 天", Days: 7},
	{Label: "保留 14 天", Days: 14},
	{Label: "保留 30 天", Days: 30},
}

// settingsArchiveBody holds the per-book archive actions and the full backup.
func (c *archiveController) settingsArchiveBody() {
	projects := c.shelf.visibleProjects(false)
	trashed := c.shelf.visibleProjects(true)
	ui.Dynamic(func() {
		c.rev.Get()
		selectedID := c.archiveProjectSignal().Get()
		project, ok := c.archiveProject(projects)
		settingsview.ArchiveSection(settingsview.ArchiveProps{
			Projects:          projects,
			TrashedCount:      len(trashed),
			SelectedProjectID: selectedID,
			Project:           project,
			ProjectOK:         ok,
			OnSelectProject:   c.setArchiveProject,
			RetentionChoices:  trashRetentionChoices,
			RetentionDays:     &c.host.settingsDocument().TrashRetentionDays,
			OnRetentionChange: c.host.scheduleSettingsSave,
			OnExportProject: func(project models.Project, ok bool) {
				if ok {
					c.host.exportProject(project)
				} else {
					c.host.Toast("书架里还没有书项目")
				}
			},
			OnImportArchive:     c.ImportArchive,
			OnExportAllProjects: c.exportAllProjects,
			OnExportFullBackup:  c.ExportFullBackup,
			OnImportFullBackup:  c.ImportFullBackup,
			FullImportBusy:      c.imports.busy,
		})
	})
}

func (c *archiveController) setArchiveProject(id string) {
	sig := c.archiveProjectSignal()
	if sig.Peek() == id {
		return
	}
	writeSignal(c.host, sig, id)
}

// settingsStorageBody reports directory usage, token consumption, and diagnostics.
func (c *archiveController) settingsStorageBody() {
	projects := c.shelf.visibleProjects(false)
	trashed := c.shelf.visibleProjects(true)
	storage := ui.NewAsync(c.storageRefresh.Get, func(ctx context.Context, _ uint64) (int64, error) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		ws := c.host.Workspace()
		if ws == nil {
			return 0, nil
		}
		stats, _ := ws.MeasureStorage()
		return stats.Bytes, nil
	})
	ui.Dynamic(func() {
		c.rev.Get()
		settingsview.StorageSection(settingsview.StorageProps{
			ProjectCount: len(projects),
			TrashedCount: len(trashed),
			Storage:      storage,
			OnRecalc: func() {
				writeSignal(c.host, &c.storageRefresh, c.storageRefresh.Peek()+1)
			},
			UsageCard:   c.settingsCtrl.tokenUsageCard,
			Diagnostics: c.pcCore.diagnosticsCard,
		})
	})
}

func (c *archiveController) settingsAboutBody() {
	ui.Dynamic(func() {
		c.rev.Get()
		report, _ := c.host.Workspace().ReadCrashReport()
		settingsview.AboutSection(settingsview.AboutProps{
			Icon:        c.icon(),
			UpdaterCard: c.updater.settingsCard,
			CrashReport: report,
			OnCopyCrashReport: func() {
				if report == "" {
					return
				}
				if err := writeClipboard(report); err != nil {
					c.host.Toast("复制崩溃日志失败：" + err.Error())
					return
				}
				c.host.Toast("已复制崩溃日志")
			},
			OnClearCrashReport: func() {
				if err := c.host.Workspace().ClearCrashReport(); err != nil {
					c.host.Toast("清除崩溃日志失败：" + err.Error())
					return
				}
				c.host.Toast("已清除崩溃日志")
				c.bumpRev()
			},
		})
	})
}
