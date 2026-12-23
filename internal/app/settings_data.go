package app

import (
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/version"
)

// Settings data tabs: archive & backup, storage & token usage, and about.

// settingsArchiveBody holds the per-book archive actions and the full backup.
func (a *App) settingsArchiveBody() {
	projects := a.visibleProjects(false)
	trashed := a.visibleProjects(true)
	settingsScroll(func() {
		moduleCard(moduleHead{Title: "书项目存档"}, func() {
			a.archiveProjectRow(projects)
			ui.Dynamic(func() {
				a.archiveProjectSignal().Get()
				project, ok := a.archiveProject(projects)
				ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
					secondaryButton("导出书项目").OnClick(func() {
						if ok {
							a.exportProject(project)
						} else {
							a.Toast("书架里还没有书项目")
						}
					})
					secondaryButton("导入书项目存档").OnClick(func() {
						a.ImportArchive()
					})
				})
			})
		})
		moduleCard(moduleHead{Title: "回收站", Hint: "到期自动删除。"}, func() {
			settingsValueRow("已保留", fmt.Sprintf("%d 本", len(trashed)))
			divider()
			a.trashRetentionRow()
		})
		moduleCard(moduleHead{Title: "全部项目", Hint: "每本书各导出一个 JSON。"}, func() {
			settingsValueRow("项目", fmt.Sprintf("%d 个（回收站 %d）", len(projects), len(trashed)))
			divider()
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				secondaryButton("批量导出书项目").OnClick(func() {
					a.exportAllProjects()
				})
			})
		})
		moduleCard(moduleHead{Title: "全量存档", Hint: "全部设置、资料与书项目写入一个 JSON。"}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				secondaryButton("导出全量存档").OnClick(func() {
					a.ExportFullBackup()
				})
				secondaryButton("导入全量存档").OnClick(func() {
					a.ImportFullBackup()
				})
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
func (a *App) trashRetentionRow() {
	c := ui.Current()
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
	ui.Row().Style(formRowStyle).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text("自动清理").Style(
				style.FontSize(TypeUISize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			)
			ui.Text("启动时清理过期项目。").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.MaxLines(1),
			)
		})
		ui.Column().Style(style.Width(140)).Children(func() { settingSelect(&choice, labels) })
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
func (a *App) archiveProjectRow(projects []models.Project) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		settingLabel("书项目")
		if len(projects) == 0 {
			ui.Text("书架里还没有书项目。").Style(
				style.FontSize(TypeSmallSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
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
			a.setArchiveProject(projects[0].ID)
		}
		selectField(&a.archiveProjectID, ids, func(id string) string { return labels[id] }, 0, ControlHeightComfort, func() {
			a.setArchiveProject(a.archiveProjectID)
		})
	})
}

func (a *App) archiveProjectSignal() *ui.Signal[string] {
	if a.archiveProjectSig == nil || a.archiveProjectSig.Peek() != a.archiveProjectID {
		a.archiveProjectSig = ui.NewSignal(a.archiveProjectID)
	}
	return a.archiveProjectSig
}

func (a *App) setArchiveProject(id string) {
	a.archiveProjectID = id
	if a.archiveProjectSig == nil {
		a.archiveProjectSig = ui.NewSignal(id)
	} else if a.archiveProjectSig.Peek() != id {
		a.archiveProjectSig.Set(id)
	}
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
func (a *App) settingsStorageBody() {
	c := ui.Current()
	projects := a.visibleProjects(false)
	trashed := a.visibleProjects(true)
	if !a.storageMeasured && !a.storageBusy {
		a.measureStorage()
	}
	settingsScroll(func() {
		moduleCard(moduleHead{Title: "软件占用"}, func() {
			value := formatBytes(a.storageBytes)
			if a.storageBusy {
				value = "计算中…"
			}
			settingsValueRow("目录占用", value)
			divider()
			settingsValueRow("书项目", fmt.Sprintf("%d 本（回收站 %d）", len(projects), len(trashed)))
			divider()
			ui.Row().Style(style.Width(style.Fill)).Children(func() {
				if a.storageBusy {
					ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
						ui.Text("正在扫描目录…").Style(
							style.FontSize(TypeCaptionSize),
							style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
						)
						skeletonBar().Style(style.Width(220))
					})
					return
				}
				textAction("重新计算").OnClick(func() {
					a.storageMeasured = false
					a.measureStorage()
				})
			})
		})
		a.tokenUsageCard()
		a.diagnosticsCard()
	})
}

func (a *App) settingsAboutBody() {
	c := ui.Current()
	settingsScroll(func() {
		moduleCard(moduleHead{Title: "关于"}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space4), style.Align(style.Center)).Children(func() {
				if a.icon != nil {
					ui.Image(func() ui.ImageSource { return a.icon }).Fit(ui.Cover).Style(style.Width(48), style.Height(48), style.Radius(RadiusSheet))
				}
				ui.Column().Style(style.Gap(Space1)).Children(func() {
					ui.Textf("%s v%s", version.AppName, version.Version).Style(
						style.FontSize(TypeTitleSize),
						style.FontWeight(600),
					)
					ui.Text("Power by Fr33").Style(
						style.FontSize(TypeUISize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					)
				})
			})
			ui.Text("本应用为 Android 版 Frthink（原作者 Fr33）的非官方桌面移植，原应用及其提示词版权归原作者所有。").Style(
				style.FontSize(TypeSmallSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.LineHeight(TypeSmallLine),
			)
		})
		a.settingsUpdateCard()
	})
}

func settingsValueRow(label, value string) {
	settingsValueRowDynamic(label, func() string { return value })
}

func settingsValueRowDynamic(label string, value func() string) {
	c := ui.Current()
	ui.Row().Style(formRowStyle).Children(func() {
		ui.Text(label).Style(
			style.FontSize(TypeUISize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			style.Grow(1),
		)
		ui.Text(value).Style(
			style.FontSize(TypeSmallSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			style.FontFeatures("tnum"),
		)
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
