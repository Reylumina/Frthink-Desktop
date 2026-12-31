package app

import (
	"encoding/json"
	"fmt"
	"slices"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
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
	c.app.fileDialog.showSaveFile("导出全量存档", exportName("FullBackup", exportStamp(), "frthink"), []string{"frthink", "json"}, func(path string) {
		c.app.Toast("正在写出全量存档…")
		go func() {
			count, err := c.app.ws.WriteFullBackup(path, source)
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
func (c *archiveController) snapshotFullBackup() (workspace.FullBackupSource, error) {
	settings := c.app.snapshot()
	projects := slices.Clone(c.app.shelf.projects)
	for i := range projects {
		projects[i] = models.CloneProject(projects[i])
	}
	source := workspace.FullBackupSource{
		Projects:      projects,
		Settings:      settings,
		SettingsValue: c.app.ws.SettingsObject(settings),
		CorpusValue:   backupCorpusNodeFrom(settings),
		SharedSources: slices.Clone(c.app.sharedSources.docs),
	}
	if s := c.app.session; s != nil {
		source.ActiveID = s.Project.ID
	}
	tombstones, err := c.app.ws.LoadDeletionTombstones()
	if err != nil {
		return workspace.FullBackupSource{}, err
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
	projects := slices.Clone(c.app.shelf.projects)
	for i := range projects {
		projects[i] = models.CloneProject(projects[i])
	}
	settings := c.app.snapshot()
	c.app.fileDialog.showOpenFolder("选择批量导出文件夹", func(dir string) {
		c.app.Toast("正在批量导出…")
		go func() {
			stamp := exportStamp()
			written, failedTitle, phase, err := c.app.ws.ExportAllBooks(settings, projects, func(title string) string {
				return uniqueExportPath(dir, exportName(title, stamp, "json"))
			})
			if err != nil {
				c.app.runOnUI(func() {
					switch phase {
					case "encode":
						c.app.Error("生成「" + failedTitle + "」失败：" + err.Error())
					case "write":
						c.app.Error("写入「" + failedTitle + "」失败：" + err.Error())
					default:
						c.app.Error(err.Error())
					}
				})
				return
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
	c.app.fileDialog.showOpenFile("导入全量存档", []string{"frthink", "json"}, func(path string) {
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
	return c.app.settingsCtrl.commit(previous, next, true)
}
