package app

import (
	"encoding/json"
	"errors"
	"fmt"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

// The pure merge rules live in internal/core/archive so they can be tested
// without an App. This file applies merged documents through the settings
// service.

func (c *archiveController) mergeImportedSettings(
	settingsRaw, corpusRaw json.RawMessage,
	universe []models.UniverseEntry,
) (settingsErr, corpusErr error) {
	previous := c.host.snapshot()
	next := previous.Clone()
	changed := workspace.MergeUniverseEntries(&next, universe)
	if len(settingsRaw) > 0 && string(settingsRaw) != "null" {
		if err := workspace.ApplyBackupSettings(&next, settingsRaw); err != nil {
			settingsErr = err
		} else {
			changed = true
		}
	}
	corpusChanged, err := workspace.MergeBackupCorpus(&next, corpusRaw)
	if err != nil {
		corpusErr = err
	} else if corpusChanged {
		changed = true
	}
	if !changed {
		return settingsErr, corpusErr
	}
	if err := c.settingsCtrl.commit(previous, next, true); err != nil {
		saveErr := fmt.Errorf("保存设置失败：%w", err)
		if settingsErr != nil {
			settingsErr = errors.Join(settingsErr, saveErr)
		} else {
			settingsErr = saveErr
		}
	}
	return settingsErr, corpusErr
}
