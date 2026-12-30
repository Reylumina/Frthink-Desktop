package app

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/version"
)

// Settings data tabs: archive & backup, storage & token usage, and about.

// settingsArchiveBody holds the per-book archive actions and the full backup.
func (c *archiveController) settingsArchiveBody() {
	projects := c.app.visibleProjects(false)
	trashed := c.app.visibleProjects(true)
	settingsScroll(func() {
		moduleCard(moduleHead{Title: "书项目存档"}, func() {
			c.archiveProjectRow(projects)
			ui.Dynamic(func() {
				c.archiveProjectSignal().Get()
				project, ok := c.archiveProject(projects)
				ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
					secondaryButton("导出书项目").OnClick(func() {
						if ok {
							c.app.exportProject(project)
						} else {
							c.app.Toast("书架里还没有书项目")
						}
					})
					secondaryButton("导入书项目存档").OnClick(func() {
						c.ImportArchive()
					})
				})
			})
		})
		moduleCard(moduleHead{Title: "回收站", Hint: "到期自动删除。"}, func() {
			settingsValueRow("已保留", fmt.Sprintf("%d 本", len(trashed)))
			divider()
			c.trashRetentionRow()
		})
		moduleCard(moduleHead{Title: "全部项目", Hint: "每本书各导出一个 JSON。"}, func() {
			settingsValueRow("项目", fmt.Sprintf("%d 个（回收站 %d）", len(projects), len(trashed)))
			divider()
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				secondaryButton("批量导出书项目").OnClick(func() {
					c.exportAllProjects()
				})
			})
		})
		moduleCard(moduleHead{Title: "全量存档", Hint: "全部设置、资料与书项目写入一个 JSON。"}, func() {
			ui.Dynamic(func() {
				c.rev.Get()
				ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
					secondaryButton("导出全量存档").OnClick(func() {
						c.ExportFullBackup()
					})
					secondaryButton("导入全量存档").OnClick(func() {
						c.ImportFullBackup()
					})
				})
				if c.fullImportBusy {
					ui.Text("正在恢复全量存档…").Style(
						style.FontSize(TypeCaptionSize),
						style.TextColor(deskColor(ui.Current(), func(p palette) style.Color { return p.InkMuted })),
					)
				}
			})
		})
	})
}

// trashRetentionChoices are the retention windows the trash offers. Zero means
// the trash keeps everything until the author empties it, which is what an
// archive written before this setting existed keeps doing.
type trashRetentionChoice struct {
	label string
	days  int
}

var trashRetentionChoices = []trashRetentionChoice{
	{label: "不自动清理", days: 0},
	{label: "保留 7 天", days: 7},
	{label: "保留 14 天", days: 14},
	{label: "保留 30 天", days: 30},
}

// trashRetentionRow is the one control of the trash card: how long a deleted
// book stays restorable. The purge itself runs at startup, before a book can
// be opened, so this row never deletes anything while the author is looking.
func (c *archiveController) trashRetentionRow() {
	ctx := ui.Current()
	settings := &c.app.settings
	labels := make([]string, len(trashRetentionChoices))
	choice := trashRetentionChoices[0].label
	for i, option := range trashRetentionChoices {
		labels[i] = option.label
		if option.days == settings.TrashRetentionDays {
			choice = option.label
		}
	}
	ui.Row().Style(formRowStyle).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text("自动清理").Style(
				style.FontSize(TypeUISize),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
			)
			ui.Text("启动时清理过期项目。").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				style.MaxLines(1),
			)
		})
		ui.Column().Style(style.Width(140)).Children(func() {
			settingSelect(&choice, labels, func() {
				index := slices.IndexFunc(trashRetentionChoices, func(option trashRetentionChoice) bool {
					return option.label == choice
				})
				if index >= 0 && trashRetentionChoices[index].days != settings.TrashRetentionDays {
					settings.TrashRetentionDays = trashRetentionChoices[index].days
					c.app.scheduleSettingsSave()
				}
			})
		})
	})
}

// archiveProjectRow selects the book a per-book archive acts on. The choice
// is an id, so a renamed book keeps its selection while the label follows the
// new title.
func (c *archiveController) archiveProjectRow(projects []models.Project) {
	ctx := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		settingLabel("书项目")
		if len(projects) == 0 {
			ui.Text("书架里还没有书项目。").Style(
				style.FontSize(TypeSmallSize),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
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
		current := c.archiveProjectSignal().Peek()
		for i, project := range projects {
			ids = append(ids, project.ID)
			label := titles[i]
			if counts[label] > 1 {
				dupIndex[label]++
				label = fmt.Sprintf("%s（%d）", label, dupIndex[label])
			}
			labels[project.ID] = label
			if project.ID == current {
				hasSelected = true
			}
		}
		if !hasSelected {
			c.setArchiveProject(projects[0].ID)
		}
		selected := c.archiveProjectSignal().Peek()
		selectField(&selected, ids, func(id string) string { return labels[id] }, 0, ControlHeightComfort, func() {
			c.setArchiveProject(selected)
		})
	})
}

func (c *archiveController) setArchiveProject(id string) {
	sig := c.archiveProjectSignal()
	if sig.Peek() == id {
		return
	}
	writeSignal(c.app, sig, id)
}

// settingsStorageBody reports directory usage, token consumption, and diagnostics.
func (c *archiveController) settingsStorageBody() {
	ctx := ui.Current()
	projects := c.app.visibleProjects(false)
	trashed := c.app.visibleProjects(true)
	if !c.storageMeasured && !c.storageBusy {
		c.measureStorage()
	}
	settingsScroll(func() {
		moduleCard(moduleHead{Title: "软件占用"}, func() {
			ui.Dynamic(func() {
				c.rev.Get()
				value := formatBytes(c.storageBytes)
				if c.storageBusy {
					value = "计算中…"
				}
				settingsValueRow("目录占用", value)
				divider()
				settingsValueRow("书项目", fmt.Sprintf("%d 本（回收站 %d）", len(projects), len(trashed)))
				divider()
				ui.Row().Style(style.Width(style.Fill)).Children(func() {
					if c.storageBusy {
						ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
							ui.Text("正在扫描目录…").Style(
								style.FontSize(TypeCaptionSize),
								style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkTertiary })),
							)
							skeletonBar().Style(style.Width(220))
						})
						return
					}
					textAction("重新计算").OnClick(func() {
						c.storageMeasured = false
						c.measureStorage()
						c.bumpRev()
					})
				})
			})
		})
		c.app.tokenUsageCard()
		c.app.pcCoreCtrl.diagnosticsCard()
	})
}

func (c *archiveController) settingsAboutBody() {
	ctx := ui.Current()
	settingsScroll(func() {
		moduleCard(moduleHead{Title: "关于"}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space4), style.Align(style.Center)).Children(func() {
				if icon := c.app.icon; icon != nil {
					ui.Image(func() ui.ImageSource { return icon }).Fit(ui.Cover).Style(style.Width(48), style.Height(48), style.Radius(RadiusSheet))
				}
				ui.Column().Style(style.Gap(Space1)).Children(func() {
					ui.Textf("%s v%s", version.AppName, version.Version).Style(
						style.FontSize(TypeTitleSize),
						style.FontWeight(600),
					)
					ui.Text("Power by Fr33").Style(
						style.FontSize(TypeUISize),
						style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
					)
				})
			})
			ui.Text("本应用为 Android 版 Frthink（原作者 Fr33）的非官方桌面移植，原应用及其提示词版权归原作者所有。").Style(
				style.FontSize(TypeSmallSize),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				style.LineHeight(TypeSmallLine),
			)
		})
		c.app.updater.settingsCard()
	})
}

func settingsValueRow(label, value string) {
	settingsValueRowDynamic(label, func() string { return value })
}

func settingsValueRowDynamic(label string, value func() string) {
	ctx := ui.Current()
	ui.Row().Style(formRowStyle).Children(func() {
		ui.Text(label).Style(
			style.FontSize(TypeUISize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
			style.Grow(1),
		)
		ui.Text(value).Style(
			style.FontSize(TypeSmallSize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			style.FontFeatures("tnum"),
		)
	})
}

// measureStorage walks the settings directory on a goroutine and posts the
// total back to the UI thread. The walk reads metadata only, so a library of a
// few hundred books costs a directory scan rather than a parse, and a stale run
// cannot overwrite the result of a newer one.
func (c *archiveController) measureStorage() {
	c.storageRun++
	run := c.storageRun
	c.storageBusy = true
	root := c.app.store.Root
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
		c.app.runOnUI(func() {
			if run != c.storageRun {
				return
			}
			c.storageBytes = total
			c.storageMeasured = true
			c.storageBusy = false
			c.bumpRev()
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
