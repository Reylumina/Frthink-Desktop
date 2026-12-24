package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// storageArchiveState holds the backup archive selection and storage usage
// measurement state.
type storageArchiveState struct {
	// archiveProjectSig lets the archive actions follow the selected book
	// without rebuilding the settings page.
	archiveProjectSig ui.Signal[string]
	storageBytes      int64
	storageMeasured   bool
	storageBusy       bool
	storageRun        int
	fullImportBusy    bool
}

func (s *storageArchiveState) archiveProjectSignal() *ui.Signal[string] {
	return &s.archiveProjectSig
}

func (s *storageArchiveState) archiveProject(projects []models.Project) (models.Project, bool) {
	selected := s.archiveProjectSig.Peek()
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
