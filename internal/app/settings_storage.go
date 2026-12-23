package app

import "github.com/egoist/mygo/ui"

// storageArchiveState holds the backup archive selection and storage usage
// measurement state.
type storageArchiveState struct {
	archiveProjectID string
	// archiveProjectSig lets the archive actions follow the selected book
	// without rebuilding the settings page.
	archiveProjectSig *ui.Signal[string]
	storageBytes      int64
	storageMeasured   bool
	storageBusy       bool
	storageRun        int
	fullImportBusy    bool
}
