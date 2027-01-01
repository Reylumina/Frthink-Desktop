package app

import (
	"fmt"
	"slices"

	"frthink/internal/engine/workspace"
)

// ExportFullBackup writes settings, corpus, shared sources, tombstones and
// every book into one readable JSON file. The per-book batch below stays the
// way to export books one by one; this file is the migration unit.
func (c *archiveController) ExportFullBackup() {
	c.host.SaveSession()
	if s := c.host.Session(); s != nil && (s.BodyError != "" || s.BodyWriteError != "") {
		c.host.Error("当前书正文读取异常，未生成备份")
		return
	}
	source, err := c.snapshotFullBackup()
	if err != nil {
		c.host.Error("读取删除记录失败，未生成备份：" + err.Error())
		return
	}
	c.host.Toast("正在打包全量存档…")
	c.fileDialog.showSaveFile("导出全量存档", exportName("FullBackup", exportStamp(), "frthink"), []string{"frthink", "json"}, func(path string) {
		c.host.Toast("正在写出全量存档…")
		go func() {
			count, err := c.host.Workspace().WriteFullBackup(path, source)
			c.host.runOnUI(func() {
				if err != nil {
					c.host.Error("写入全量存档失败：" + err.Error())
					return
				}
				c.host.Toast(fmt.Sprintf("全量存档已导出，共 %d 本书", count))
			})
		}()
	})
}

// snapshotFullBackup copies what the goroutine needs while still on the UI
// thread. A tombstone read failure aborts the export rather than writing a
// backup that could resurrect a deleted book.
func (c *archiveController) snapshotFullBackup() (workspace.FullBackupSource, error) {
	settings := c.host.snapshot()
	projects := c.shelf.projectSnapshot()
	for i := range projects {
		projects[i] = projects[i].Clone()
	}
	source := workspace.FullBackupSource{
		Projects:      projects,
		Settings:      settings,
		SettingsValue: c.host.Workspace().SettingsObject(settings),
		CorpusValue:   workspace.BackupCorpusNode(settings),
		SharedSources: slices.Clone(c.sharedSources.docs),
	}
	if s := c.host.Session(); s != nil {
		source.ActiveID = s.Project.ID
	}
	tombstones, err := c.host.Workspace().LoadDeletionTombstones()
	if err != nil {
		return workspace.FullBackupSource{}, err
	}
	source.Tombstones = tombstones
	return source, nil
}

func (c *archiveController) exportAllProjects() {
	c.host.SaveSession()
	if s := c.host.Session(); s != nil && (s.BodyError != "" || s.BodyWriteError != "") {
		c.host.Error("当前书正文读取异常，未生成备份")
		return
	}
	// Every book is read on a goroutine: the loop touches the store and the
	// already-snapshotted settings, so a shelf of a hundred books does not stop the
	// window while it runs.
	projects := c.shelf.projectSnapshot()
	for i := range projects {
		projects[i] = projects[i].Clone()
	}
	settings := c.host.snapshot()
	c.fileDialog.showOpenFolder("选择批量导出文件夹", func(dir string) {
		c.host.Toast("正在批量导出…")
		go func() {
			stamp := exportStamp()
			written, failedTitle, phase, err := c.host.Workspace().ExportAllBooks(settings, projects, func(title string) string {
				return uniqueExportPath(dir, exportName(title, stamp, "json"))
			})
			if err != nil {
				c.host.runOnUI(func() {
					switch phase {
					case "encode":
						c.host.Error("生成「" + failedTitle + "」失败：" + err.Error())
					case "write":
						c.host.Error("写入「" + failedTitle + "」失败：" + err.Error())
					default:
						c.host.Error(err.Error())
					}
				})
				return
			}
			c.host.runOnUI(func() {
				c.host.Toast(fmt.Sprintf("已导出 %d 本书到 %s", written, dir))
				c.bumpRev()
			})
		}()
	})
}

// ImportFullBackup reads a full backup, adds its books and merges settings
// that the archive actually contains. Missing keys keep the local value.
func (c *archiveController) ImportFullBackup() {
	if c.imports.busy {
		c.host.Toast("正在恢复全量存档，请稍候")
		return
	}
	c.fileDialog.showOpenFile("导入全量存档", []string{"frthink", "json"}, func(path string) {
		c.host.Toast("正在恢复全量存档…")
		go func() {
			c.importFullBackupFile(path)
		}()
	})
}
