package app

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// ExportFullBackup writes settings, corpus, shared sources, tombstones and
// every book into one readable JSON file. The per-book batch below stays the
// way to export books one by one; this file is the migration unit.
func (a *App) ExportFullBackup() { a.archive.ExportFullBackup() }

// ExportFullBackup writes settings, corpus, shared sources, tombstones and
// every book into one readable JSON file. The per-book batch below stays the
// way to export books one by one; this file is the migration unit.
func (c *archiveController) ExportFullBackup() {
	c.app.SaveSession()
	if s := c.app.session; s != nil && (s.BodyError != "" || s.BodyWriteError != "") {
		c.app.Error("当前书正文读取异常，未生成备份")
		return
	}
	source, err := c.snapshotFullBackup()
	if err != nil {
		c.app.Error("读取删除记录失败，未生成备份：" + err.Error())
		return
	}
	c.app.Toast("正在打包全量存档…")
	c.app.fileDialog.showSaveFile("导出全量存档", exportName("FullBackup", exportStamp(), "json"), []string{"json"}, func(path string) {
		c.app.Toast("正在写出全量存档…")
		go func() {
			count, err := backup.WriteFile(path, c.app.store, source)
			c.app.runOnUI(func() {
				if err != nil {
					c.app.Error("写入全量存档失败：" + err.Error())
					return
				}
				c.app.Toast(fmt.Sprintf("全量存档已导出，共 %d 本书", count))
			})
		}()
	})
}

// snapshotFullBackup copies what the goroutine needs while still on the UI
// thread. A tombstone read failure aborts the export rather than writing a
// backup that could resurrect a deleted book.
func (c *archiveController) snapshotFullBackup() (backup.Source, error) {
	settings := c.app.snapshot()
	projects := slices.Clone(c.app.projects)
	for i := range projects {
		projects[i] = models.CloneProject(projects[i])
	}
	source := backup.Source{
		Projects:      projects,
		Settings:      settings,
		SettingsValue: backup.SettingsObject(settings),
		CorpusValue:   backupCorpusNodeFrom(settings),
		SharedSources: slices.Clone(c.app.sharedSources.docs),
	}
	if s := c.app.session; s != nil {
		source.ActiveID = s.Project.ID
	}
	tombstones, err := c.app.store.LoadDeletionTombstones()
	if err != nil {
		return backup.Source{}, err
	}
	source.Tombstones = tombstones
	return source, nil
}

func (c *archiveController) exportAllProjects() {
	c.app.SaveSession()
	if s := c.app.session; s != nil && (s.BodyError != "" || s.BodyWriteError != "") {
		c.app.Error("当前书正文读取异常，未生成备份")
		return
	}
	// Every book is read on a goroutine: the loop touches the store and the
	// already-snapshotted settings, so a shelf of a hundred books does not stop the
	// window while it runs.
	projects := slices.Clone(c.app.projects)
	for i := range projects {
		projects[i] = models.CloneProject(projects[i])
	}
	settings := c.app.snapshot()
	c.app.fileDialog.showOpenFolder("选择批量导出文件夹", func(dir string) {
		c.app.Toast("正在批量导出…")
		go func() {
			stamp := exportStamp()
			written := 0
			for _, project := range projects {
				entry, err := backup.ReadExportProject(c.app.store, settings, project)
				if err != nil {
					c.app.runOnUI(func() { c.app.Error(err.Error()) })
					return
				}
				data, err := frarchive.ExportProjectJSON(
					entry.Project, entry.Payload, entry.Universe, entry.Source,
					entry.Translations, entry.Narrative, entry.StoryGraph,
				)
				if err != nil {
					title := entry.Project.Title
					c.app.runOnUI(func() { c.app.Error("生成「" + title + "」失败：" + err.Error()) })
					return
				}
				path := uniqueExportPath(dir, exportName(entry.Project.Title, stamp, "json"))
				if err := store.WriteFileAtomic(path, func(w io.Writer) error {
					_, err := w.Write(data)
					return err
				}); err != nil {
					title := entry.Project.Title
					c.app.runOnUI(func() { c.app.Error("写入「" + title + "」失败：" + err.Error()) })
					return
				}
				written++
			}
			c.app.runOnUI(func() {
				c.app.Toast(fmt.Sprintf("已导出 %d 本书到 %s", written, dir))
				c.bumpRev()
			})
		}()
	})
}

// ImportFullBackup reads a full backup, adds its books and merges settings
// that the archive actually contains. Missing keys keep the local value.
func (a *App) ImportFullBackup() { a.archive.ImportFullBackup() }

// ImportFullBackup reads a full backup, adds its books and merges settings
// that the archive actually contains. Missing keys keep the local value.
func (c *archiveController) ImportFullBackup() {
	if c.fullImportBusy {
		c.app.Toast("正在恢复全量存档，请稍候")
		return
	}
	c.app.fileDialog.showOpenFile("导入全量存档", []string{"json"}, func(path string) {
		c.app.Toast("正在恢复全量存档…")
		go func() {
			c.importFullBackupFile(path)
		}()
	})
}

// mergeBackupSettings overlays only keys present in the archive. It starts
// from the local settings map, which avoids resetting fields an Android
// backup never writes.
func (c *archiveController) mergeBackupSettings(raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	previous := c.app.snapshot()
	next := models.CloneAppSettings(previous)
	if err := c.app.applyBackupSettings(&next, raw); err != nil {
		return err
	}
	return c.app.commit(previous, next, true)
}
