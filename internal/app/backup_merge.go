package app

import (
	"encoding/json"
	"errors"
	"fmt"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
)

// The pure merge rules live in internal/core/archive so they can be tested
// without an App. This file only commits a merged settings document and rolls
// the in-memory copy back when the write fails.

// replaceSettings decodes the merged map and saves it, keeping the local values
// that describe this machine rather than the one that made the backup.
func (a *App) replaceSettings(local map[string]json.RawMessage) error {
	merged, err := frarchive.SettingsFromMergedMap(local, a.settings)
	if err != nil {
		return err
	}
	return a.commitImportedSettings(a.settings, merged, true)
}

func (a *App) backupCorpusNode() any {
	return frarchive.BackupCorpusNode(a.settings)
}

func backupCorpusNodeFrom(settings models.AppSettings) any {
	return frarchive.BackupCorpusNode(settings)
}

// applyBackupSettings overlays one archive settings object onto dst without
// writing the settings file. The caller commits the result once.
func (a *App) applyBackupSettings(dst *models.AppSettings, raw json.RawMessage) error {
	return frarchive.ApplyBackupSettings(dst, raw)
}

// commitImportedSettings installs next and writes it once. A failed write puts
// back the previous in-memory settings and refreshes the PC Core snapshot.
func (a *App) commitImportedSettings(previous, next models.AppSettings, reconcile bool) error {
	a.settings = next
	if reconcile {
		a.reconcileCredentials()
	}
	if err := a.saveSettingsNow(); err != nil {
		a.settings = previous
		a.refreshCoreRuntime()
		return err
	}
	return nil
}

func (a *App) mergeImportedSettings(
	settingsRaw, corpusRaw json.RawMessage,
	universe []models.UniverseEntry,
) (settingsErr, corpusErr error) {
	previous := a.settings
	next := models.CloneAppSettings(a.settings)
	changed := frarchive.MergeUniverseEntries(&next, universe)
	if len(settingsRaw) > 0 && string(settingsRaw) != "null" {
		if err := frarchive.ApplyBackupSettings(&next, settingsRaw); err != nil {
			settingsErr = err
		} else {
			changed = true
		}
	}
	corpusChanged, err := frarchive.MergeBackupCorpus(&next, corpusRaw)
	if err != nil {
		corpusErr = err
	} else if corpusChanged {
		changed = true
	}
	if !changed {
		return settingsErr, corpusErr
	}
	if err := a.commitImportedSettings(previous, next, true); err != nil {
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
	previous := a.settings
	next := models.CloneAppSettings(a.settings)
	changed, err := frarchive.MergeBackupCorpus(&next, raw)
	if err != nil || !changed {
		return err
	}
	return a.commitImportedSettings(previous, next, false)
}
