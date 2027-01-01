package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// archiveController holds the backup archive selection and storage usage
// measurement state.
type archiveController struct {
	host          archiveHost
	shelf         archiveShelf
	sharedSources *sharedSourcesController
	settingsCtrl  *settingsController
	pcCore        *pcCoreController
	updater       *updateController
	fileDialog    *fileDialogController
	imports       *importState
	router        *ui.Router
	icon          func() ui.ImageSource
	// archiveProjectSig lets the archive actions follow the selected book
	// without rebuilding the settings page.
	archiveProjectSig ui.Signal[string]
	// rev wakes backup progress and status cards in place.
	rev ui.Signal[uint64]
	// storageRefresh makes the MyGo Async value fetch a fresh directory total.
	storageRefresh ui.Signal[uint64]
}

type archiveHost interface {
	controllerRuntimeHost
	sessionPersistenceHost
	translationRunHost
	settingsDocument() *models.AppSettings
	snapshot() models.AppSettings
	SaveSession()
	setSession(*Session)
	isClosed() bool
	scheduleSettingsSave()
	exportProject(models.Project)
}

type archiveShelf interface {
	RefreshProjects()
	setShowTrash(bool)
	OpenProject(models.Project)
	CloseProject()
	visibleProjects(bool) []models.Project
	projectSnapshot() []models.Project
	setPendingRoute(string)
}

func newArchiveController(
	host archiveHost,
	shelf archiveShelf,
	sharedSources *sharedSourcesController,
	settingsCtrl *settingsController,
	pcCore *pcCoreController,
	updater *updateController,
	fileDialog *fileDialogController,
	imports *importState,
	router *ui.Router,
	icon func() ui.ImageSource,
) *archiveController {
	return &archiveController{
		host:          host,
		shelf:         shelf,
		sharedSources: sharedSources,
		settingsCtrl:  settingsCtrl,
		pcCore:        pcCore,
		updater:       updater,
		fileDialog:    fileDialog,
		imports:       imports,
		router:        router,
		icon:          icon,
	}
}

func (c *archiveController) bumpRev() {
	writeSignal(c.host, &c.rev, c.rev.Peek()+1)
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
