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

// replaceSettings decodes the merged map and saves it, keeping the local values
// that describe this machine rather than the one that made the backup.
func (a *App) replaceSettings(local map[string]json.RawMessage) error {
	previous := a.snapshot()
	merged, err := workspace.SettingsFromMergedMap(local, previous)
	if err != nil {
		return err
	}
	return a.settingsCtrl.commit(previous, merged, true)
}

func (a *App) backupCorpusNode() any {
	return workspace.BackupCorpusNode(a.snapshot())
}

func backupCorpusNodeFrom(settings models.AppSettings) any {
	return workspace.BackupCorpusNode(settings)
}

// applyBackupSettings overlays one archive settings object onto dst without
// writing the settings file. The caller commits the result once.
func (a *App) applyBackupSettings(dst *models.AppSettings, raw json.RawMessage) error {
	return workspace.ApplyBackupSettings(dst, raw)
}

func (a *App) mergeImportedSettings(
	settingsRaw, corpusRaw json.RawMessage,
	universe []models.UniverseEntry,
) (settingsErr, corpusErr error) {
	previous := a.snapshot()
	next := models.CloneAppSettings(previous)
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
	if err := a.settingsCtrl.commit(previous, next, true); err != nil {
		saveErr := fmt.Errorf("保存设置失败：%w", err)
		if settingsErr != nil {
			settingsErr = errors.Join(settingsErr, saveErr)
		} else {
			settingsErr = saveErr
		}
	}
	return settingsErr, corpusErr
}

// mergeBackupCorpus folds an archived corpus node into the settings and saves
// the result once.
func (a *App) mergeBackupCorpus(raw json.RawMessage) error {
	previous := a.snapshot()
	next := models.CloneAppSettings(previous)
	changed, err := workspace.MergeBackupCorpus(&next, raw)
	if err != nil || !changed {
		return err
	}
	return a.settingsCtrl.commit(previous, next, false)
}
