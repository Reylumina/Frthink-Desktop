package app

import (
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
	projects := c.app.shelf.visibleProjects(false)
	trashed := c.app.shelf.visibleProjects(true)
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
			RetentionDays:     &c.app.settings.TrashRetentionDays,
			OnRetentionChange: c.app.scheduleSettingsSave,
			OnExportProject: func(project models.Project, ok bool) {
				if ok {
					c.app.exportProject(project)
				} else {
					c.app.Toast("书架里还没有书项目")
				}
			},
			OnImportArchive:     c.ImportArchive,
			OnExportAllProjects: c.exportAllProjects,
			OnExportFullBackup:  c.ExportFullBackup,
			OnImportFullBackup:  c.ImportFullBackup,
			FullImportBusy:      c.fullImportBusy,
		})
	})
}

func (c *archiveController) setArchiveProject(id string) {
	sig := c.archiveProjectSignal()
	if sig.Peek() == id {
		return
	}
	writeSignal(c.app, sig, id)
}

// settingsStorageBody reports directory usage, token consumption, and diagnostics.
func (c *archiveController) settingsStorageBody() {
	projects := c.app.shelf.visibleProjects(false)
	trashed := c.app.shelf.visibleProjects(true)
	if !c.storageMeasured && !c.storageBusy {
		c.measureStorage()
	}
	ui.Dynamic(func() {
		c.rev.Get()
		settingsview.StorageSection(settingsview.StorageProps{
			ProjectCount: len(projects),
			TrashedCount: len(trashed),
			StorageBytes: c.storageBytes,
			StorageBusy:  c.storageBusy,
			OnRecalc: func() {
				c.storageMeasured = false
				c.measureStorage()
				c.bumpRev()
			},
			UsageCard:   c.app.settingsCtrl.tokenUsageCard,
			Diagnostics: c.app.pcCoreCtrl.diagnosticsCard,
		})
	})
}

func (c *archiveController) settingsAboutBody() {
	ui.Dynamic(func() {
		c.rev.Get()
		report, _ := c.app.ws.ReadCrashReport()
		settingsview.AboutSection(settingsview.AboutProps{
			Icon:        c.app.icon,
			UpdaterCard: c.app.updater.settingsCard,
			CrashReport: report,
			OnCopyCrashReport: func() {
				if report == "" {
					return
				}
				if err := writeClipboard(report); err != nil {
					c.app.Toast("复制崩溃日志失败：" + err.Error())
					return
				}
				c.app.Toast("已复制崩溃日志")
			},
			OnClearCrashReport: func() {
				if err := c.app.ws.ClearCrashReport(); err != nil {
					c.app.Toast("清除崩溃日志失败：" + err.Error())
					return
				}
				c.app.Toast("已清除崩溃日志")
				c.bumpRev()
			},
		})
	})
}

// measureStorage walks the settings directory on a goroutine and posts the
// total back to the UI thread. The walk reads metadata only, so a library of a
// few hundred books costs a directory scan rather than a parse, and a stale run
// cannot overwrite the result of a newer one.
func (c *archiveController) measureStorage() {
	c.storageRun++
	run := c.storageRun
	c.storageBusy = true
	ws := c.app.ws
	go func() {
		stats, _ := ws.MeasureStorage()
		c.app.runOnUI(func() {
			if run != c.storageRun {
				return
			}
			c.storageBytes = stats.Bytes
			c.storageMeasured = true
			c.storageBusy = false
			c.bumpRev()
		})
	}()
}
