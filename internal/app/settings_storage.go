package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// archiveController holds the backup archive selection and storage usage
// measurement state.
type archiveController struct {
	app *App
	// archiveProjectSig lets the archive actions follow the selected book
	// without rebuilding the settings page.
	archiveProjectSig ui.Signal[string]
	// rev wakes backup progress, status, and storage cards in place.
	rev             ui.Signal[uint64]
	storageBytes    int64
	storageMeasured bool
	storageBusy     bool
	storageRun      int
	fullImportBusy  bool
}

func newArchiveController(a *App) *archiveController {
	return &archiveController{app: a}
}

func (c *archiveController) bumpRev() {
	writeSignal(c.app, &c.rev, c.rev.Peek()+1)
}

func (c *archiveController) archiveProjectSignal() *ui.Signal[string] {
	return &c.archiveProjectSig
}

func (c *archiveController) archiveProject(projects []models.Project) (models.Project, bool) {
	selected := c.archiveProjectSig.Peek()
	for _, project := range projects {
		if project.ID == selected {
			return project, true
		}
	}
	if len(projects) == 0 {
		return models.Project{}, false
	}
	return projects[0], true
}
