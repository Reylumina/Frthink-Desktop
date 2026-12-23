package app

import (
	"encoding/json"
	"fmt"
	"io"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// ExportFullBackup writes settings, corpus, shared sources, tombstones and
// every book into one readable JSON file. The per-book batch below stays the
// way to export books one by one; this file is the migration unit.
func (a *App) ExportFullBackup() {
	a.SaveSession()
	if a.session != nil && (a.session.BodyError != "" || a.session.BodyWriteError != "") {
		a.Error("当前书正文读取异常，未生成备份")
		return
	}
	source, err := a.snapshotFullBackup()
	if err != nil {
		a.Error("读取删除记录失败，未生成备份：" + err.Error())
		return
	}
	a.Toast("正在打包全量存档…")
	a.showSaveFile("导出全量存档", exportName("FullBackup", exportStamp(), "json"), []string{"json"}, func(path string) {
		a.Toast("正在写出全量存档…")
		go func() {
			count, err := a.writeFullBackupFile(path, source)
			a.runOnUI(func() {
				if err != nil {
					a.Error("写入全量存档失败：" + err.Error())
					return
				}
				a.Toast(fmt.Sprintf("全量存档已导出，共 %d 本书", count))
			})
		}()
	})
}

// snapshotFullBackup copies what the goroutine needs while still on the UI
// thread. A tombstone read failure aborts the export rather than writing a
// backup that could resurrect a deleted book.
func (a *App) snapshotFullBackup() (backup.Source, error) {
	settings := cloneAppSettings(a.settings)
	projects := append([]models.Project(nil), a.projects...)
	for i := range projects {
		projects[i] = cloneProjectForExport(projects[i])
	}
	source := backup.Source{
		Projects:      projects,
		Settings:      settings,
		SettingsValue: backup.SettingsObject(settings),
		CorpusValue:   backupCorpusNodeFrom(settings),
		SharedSources: append([]models.LocalSourceDocument(nil), a.sharedSources...),
	}
	if a.session != nil {
		source.ActiveID = a.session.Project.ID
	}
	tombstones, err := a.store.LoadDeletionTombstones()
	if err != nil {
		return backup.Source{}, err
	}
	source.Tombstones = tombstones
	return source, nil
}

// fullBackupDocument and writeFullBackupFile stay on App as thin adapters so
// the export flow and existing app tests share the core encoder.
func (a *App) fullBackupDocument(source backup.Source) ([]byte, int, error) {
	return backup.Document(a.store, source)
}

// writeFullBackupFile streams every book straight to a temporary file beside
// the destination and renames it on success.
func (a *App) writeFullBackupFile(path string, source backup.Source) (int, error) {
	return backup.WriteFile(path, a.store, source)
}

func (a *App) exportAllProjects() {
	a.SaveSession()
	if a.session != nil && (a.session.BodyError != "" || a.session.BodyWriteError != "") {
		a.Error("当前书正文读取异常，未生成备份")
		return
	}
	// Every book is read on a goroutine: the loop touches the store and the
	// already-snapshotted settings, so a shelf of a hundred books does not stop the
	// window while it runs.
	projects := append([]models.Project(nil), a.projects...)
	for i := range projects {
		projects[i] = cloneProjectForExport(projects[i])
	}
	settings := cloneAppSettings(a.settings)
	a.showOpenFolder("选择批量导出文件夹", func(dir string) {
		a.Toast("正在批量导出…")
		go func() {
			stamp := exportStamp()
			written := 0
			for _, project := range projects {
				entry, err := readExportProject(a.store, settings, project)
				if err != nil {
					a.runOnUI(func() { a.Error(err.Error()) })
					return
				}
				data, err := frarchive.ExportProjectJSON(
					entry.Project, entry.Payload, entry.Universe, entry.Source,
					entry.Translations, entry.Narrative, entry.StoryGraph,
				)
				if err != nil {
					title := entry.Project.Title
					a.runOnUI(func() { a.Error("生成「" + title + "」失败：" + err.Error()) })
					return
				}
				path := uniqueExportPath(dir, exportName(entry.Project.Title, stamp, "json"))
				if err := store.WriteFileAtomic(path, func(w io.Writer) error {
					_, err := w.Write(data)
					return err
				}); err != nil {
					title := entry.Project.Title
					a.runOnUI(func() { a.Error("写入「" + title + "」失败：" + err.Error()) })
					return
				}
				written++
			}
			a.runOnUI(func() {
				a.Toast(fmt.Sprintf("已导出 %d 本书到 %s", written, dir))
				a.Invalidate()
			})
		}()
	})
}

// readExportProject keeps the package-level signature the single-book export
// and existing app tests call; the store reads live in core.
func readExportProject(st *store.Store, settings models.AppSettings, project models.Project) (frarchive.ExportProject, error) {
	return backup.ReadExportProject(st, settings, project)
}

// ImportFullBackup reads a full backup, adds its books and merges settings
// that the archive actually contains. Missing keys keep the local value.
func (a *App) ImportFullBackup() {
	if a.fullImportBusy {
		a.Toast("正在恢复全量存档，请稍候")
		return
	}
	a.showOpenFile("导入全量存档", []string{"json"}, func(path string) {
		a.Toast("正在恢复全量存档…")
		go func() {
			a.importFullBackupFile(path)
		}()
	})
}

// copyDirTree and copyFileStreaming keep the package-local helpers archive.go
// still calls; the implementation lives beside the full-backup rollback.
func copyDirTree(src, dst string) error {
	return backup.CopyDirTree(src, dst)
}

func copyFileStreaming(src, dst string) error {
	return backup.CopyFileStreaming(src, dst)
}

// backupSettingsObject builds the portable settings object from a private
// snapshot of the live settings.
func (a *App) backupSettingsObject() map[string]any {
	return backup.SettingsObject(cloneAppSettings(a.settings))
}

// mergeBackupSettings overlays only keys present in the archive. It starts
// from the local settings map, which avoids resetting fields an Android
// backup never writes.
func (a *App) mergeBackupSettings(raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	previous := a.settings
	next := cloneAppSettings(a.settings)
	if err := a.applyBackupSettings(&next, raw); err != nil {
		return err
	}
	return a.commitImportedSettings(previous, next, true)
}
