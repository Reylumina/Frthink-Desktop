package app

import (
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/version"
)

// Settings data tabs: archive & backup, storage & token usage, and about.

// settingsArchiveBody holds the per-book archive actions and the full backup.
func (a *App) settingsArchiveBody(c *ui.Context) {
	projects := a.visibleProjects(false)
	trashed := a.visibleProjects(true)
	settingsScroll(c, func() {
		moduleCard(c, moduleHead{Title: "书项目存档", Hint: "一本书的完整存档，可在另一台设备导入。"}, func() {
			a.archiveProjectRow(c, projects)
			ui.Row(c).FillWidth().Gap(Space2).Children(func() {
				if secondaryButton(c, "导出书项目").Clicked() {
					if project, ok := a.archiveProject(projects); ok {
						a.exportProject(project)
					} else {
						a.Toast("书架里还没有书项目")
					}
				}
				if secondaryButton(c, "导入书项目存档").Clicked() {
					a.ImportArchive()
				}
			})
		})
		moduleCard(c, moduleHead{Title: "回收站", Hint: "移入回收站的书先保留，到期后自动删除。"}, func() {
			settingsValueRow(c, "已保留", fmt.Sprintf("%d 本", len(trashed)))
			divider(c)
			a.trashRetentionRow(c)
		})
		moduleCard(c, moduleHead{Title: "全部项目", Hint: "对每本书执行单书导出，各写一个 JSON。"}, func() {
			settingsValueRow(c, "项目", fmt.Sprintf("%d 个（回收站 %d）", len(projects), len(trashed)))
			divider(c)
			ui.Row(c).FillWidth().Gap(Space2).Children(func() {
				if secondaryButton(c, "批量导出书项目").Clicked() {
					a.exportAllProjects()
				}
			})
		})
		moduleCard(c, moduleHead{Title: "全量存档", Hint: "设置、语料、共享资料、删除记录与全部书项目写入一个 JSON。"}, func() {
			ui.Row(c).FillWidth().Gap(Space2).Children(func() {
				if secondaryButton(c, "导出全量存档").Clicked() {
					a.ExportFullBackup()
				}
				if secondaryButton(c, "导入全量存档").Clicked() {
					a.ImportFullBackup()
				}
			})
		})
	})
}

// trashRetentionChoices are the retention windows the trash offers. Zero means
// the trash keeps everything until the author empties it, which is what an
// archive written before this setting existed keeps doing.
var trashRetentionChoices = []struct {
	label string
	days  int
}{
	{"不自动清理", 0},
	{"保留 7 天", 7},
	{"保留 14 天", 14},
	{"保留 30 天", 30},
}

// trashRetentionRow is the one control of the trash card: how long a deleted
// book stays restorable. The purge itself runs at startup, before a book can
// be opened, so this row never deletes anything while the author is looking.
func (a *App) trashRetentionRow(c *ui.Context) {
	p := deskPalette(c.Theme())
	labels := make([]string, 0, len(trashRetentionChoices))
	choice := ""
	for _, option := range trashRetentionChoices {
		labels = append(labels, option.label)
		if option.days == a.settings.TrashRetentionDays {
			choice = option.label
		}
	}
	if choice == "" {
		choice = labels[0]
	}
	ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Gap(Space3).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, "自动清理").FontSize(TypeUISize).TextColor(p.Ink)
			ui.Text(c, "启动时删除超过保留期的书项目与正文。").
				FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1)
		})
		ui.Column(c).Width(140).Children(func() { settingSelect(c, &choice, labels) })
	})
	for _, option := range trashRetentionChoices {
		if option.label == choice && option.days != a.settings.TrashRetentionDays {
			a.settings.TrashRetentionDays = option.days
			a.scheduleSettingsSave()
		}
	}
}

// archiveProjectRow selects the book a per-book archive acts on. The choice
// is an id, so a renamed book keeps its selection while the label follows the
// new title.
func (a *App) archiveProjectRow(c *ui.Context, projects []models.Project) {
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		settingLabel(c, "书项目")
		if len(projects) == 0 {
			ui.Text(c, "书架里还没有书项目。").FontSize(TypeSmallSize).
				TextColor(deskPalette(c.Theme()).InkMuted)
			return
		}
		counts := make(map[string]int, len(projects))
		titles := make([]string, len(projects))
		for i, project := range projects {
			title := project.Title
			if title == "" {
				title = "未命名"
			}
			titles[i] = title
			counts[title]++
		}
		ids := make([]string, 0, len(projects))
		labels := make(map[string]string, len(projects))
		dupIndex := make(map[string]int)
		hasSelected := false
		for i, project := range projects {
			ids = append(ids, project.ID)
			label := titles[i]
			if counts[label] > 1 {
				dupIndex[label]++
				label = fmt.Sprintf("%s（%d）", label, dupIndex[label])
			}
			labels[project.ID] = label
			if project.ID == a.archiveProjectID {
				hasSelected = true
			}
		}
		if !hasSelected {
			a.archiveProjectID = projects[0].ID
		}
		selectField(c, &a.archiveProjectID, ids, func(id string) string { return labels[id] }, 0, ControlHeightComfort)
	})
}

func (a *App) archiveProject(projects []models.Project) (models.Project, bool) {
	for _, project := range projects {
		if project.ID == a.archiveProjectID {
			return project, true
		}
	}
	if len(projects) == 0 {
		return models.Project{}, false
	}
	return projects[0], true
}

// settingsStorageBody reports directory usage, token consumption, and diagnostics.
func (a *App) settingsStorageBody(c *ui.Context) {
	projects := a.visibleProjects(false)
	trashed := a.visibleProjects(true)
	if !a.storageMeasured && !a.storageBusy {
		a.measureStorage()
	}
	settingsScroll(c, func() {
		moduleCard(c, moduleHead{Title: "软件占用", Hint: "只统计文件大小，不读取正文。"}, func() {
			value := formatBytes(a.storageBytes)
			if a.storageBusy {
				value = "计算中…"
			}
			settingsValueRow(c, "目录占用", value)
			divider(c)
			settingsValueRow(c, "书项目", fmt.Sprintf("%d 本（回收站 %d）", len(projects), len(trashed)))
			divider(c)
			ui.Row(c).FillWidth().Children(func() {
				if a.storageBusy {
					ui.Text(c, "正在扫描目录…").FontSize(TypeCaptionSize).TextColor(deskPalette(c.Theme()).InkTertiary)
					return
				}
				if textAction(c, "重新计算").Clicked() {
					a.storageMeasured = false
					a.measureStorage()
				}
			})
		})
		a.tokenUsageCard(c)
		a.diagnosticsCard(c)
	})
}

func (a *App) settingsAboutBody(c *ui.Context) {
	p := deskPalette(c.Theme())
	settingsScroll(c, func() {
		moduleCard(c, moduleHead{Title: "关于"}, func() {
			ui.Row(c).FillWidth().Gap(Space4).AlignItems(ui.Center).Children(func() {
				if a.icon != nil {
					ui.Image(c, a.icon).Size(48, 48).Fit(ui.Cover).Radius(RadiusSheet)
				}
				ui.Column(c).Gap(Space1).Children(func() {
					ui.Text(c, fmt.Sprintf("%s v%s", version.AppName, version.Version)).
						FontSize(TypeTitleSize).FontWeight(600)
					ui.Text(c, "Power by Fr33").FontSize(TypeUISize).TextColor(p.InkMuted)
				})
			})
			ui.Text(c, "本应用是 Android 版 Frthink（原作者 Fr33）的桌面移植，非官方版本。").
				FontSize(TypeSmallSize).TextColor(p.InkMuted).LineHeight(TypeCaptionLine)
			ui.Text(c, "原应用及其提示词由原作者创作，版权归原作者所有。").
				FontSize(TypeSmallSize).TextColor(p.InkMuted).LineHeight(TypeCaptionLine)
		})
	})
}

func settingsValueRow(c *ui.Context, label, value string) {
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Gap(Space3).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(TypeUISize).TextColor(p.Ink).Grow(1)
		ui.Text(c, value).FontSize(TypeSmallSize).TextColor(p.InkMuted).FontFeatures("tnum")
	})
}

// measureStorage walks the settings directory on a goroutine and posts the
// total back to the UI thread. The walk reads metadata only, so a library of a
// few hundred books costs a directory scan rather than a parse, and a stale run
// cannot overwrite the result of a newer one.
func (a *App) measureStorage() {
	a.storageRun++
	run := a.storageRun
	a.storageBusy = true
	root := a.store.Root
	go func() {
		var total int64
		_ = filepath.WalkDir(root, func(_ string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil //nolint:nilerr // one unreadable entry must not discard the total
			}
			if entry.IsDir() {
				return nil
			}
			if info, infoErr := entry.Info(); infoErr == nil {
				total += info.Size()
			}
			return nil
		})
		a.runOnUI(func() {
			if run != a.storageRun {
				return
			}
			a.storageBytes = total
			a.storageMeasured = true
			a.storageBusy = false
			a.Invalidate()
		})
	}()
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	value := float64(bytes)
	units := []string{"KB", "MB", "GB", "TB"}
	for _, name := range units {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.1f %s", value, name)
		}
	}
	return fmt.Sprintf("%.1f PB", value/unit)
}
