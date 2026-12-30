package app

import (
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
	settingsview.ArchiveSection(settingsview.ArchiveProps{
		Rev:               &c.rev,
		ProjectRev:        c.archiveProjectSignal(),
		Projects:          projects,
		TrashedCount:      len(trashed),
		SelectedProjectID: func() string { return c.archiveProjectSignal().Peek() },
		OnSelectProject:   c.setArchiveProject,
		ResolveProject:    func() (models.Project, bool) { return c.archiveProject(projects) },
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
		FullImportBusy:      func() bool { return c.fullImportBusy },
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
	settingsview.StorageSection(settingsview.StorageProps{
		Rev:          &c.rev,
		ProjectCount: len(projects),
		TrashedCount: len(trashed),
		StorageBytes: func() int64 { return c.storageBytes },
		StorageBusy:  func() bool { return c.storageBusy },
		OnRecalc: func() {
			c.storageMeasured = false
			c.measureStorage()
			c.bumpRev()
		},
		UsageCard:   c.app.settingsCtrl.tokenUsageCard,
		Diagnostics: c.app.pcCoreCtrl.diagnosticsCard,
	})
}

func (c *archiveController) settingsAboutBody() {
	settingsview.AboutSection(settingsview.AboutProps{
		Icon:        c.app.icon,
		UpdaterCard: c.app.updater.settingsCard,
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
