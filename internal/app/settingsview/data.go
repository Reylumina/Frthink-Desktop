package settingsview

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/version"
)

// TrashRetentionChoice is one retention window offered in the trash card.
type TrashRetentionChoice struct {
	Label string
	Days  int
}

// ArchiveProps configures the archive & backup settings tab.
type ArchiveProps struct {
	Projects            []models.Project
	TrashedCount        int
	SelectedProjectID   string
	Project             models.Project
	ProjectOK           bool
	OnSelectProject     func(id string)
	RetentionChoices    []TrashRetentionChoice
	RetentionDays       *int
	OnRetentionChange   func()
	OnExportProject     func(project models.Project, ok bool)
	OnImportArchive     func()
	OnExportAllProjects func()
	OnExportFullBackup  func()
	OnImportFullBackup  func()
	FullImportBusy      bool
}

// ArchiveSection renders the per-book archive, trash retention, batch export
// and full backup cards.
func ArchiveSection(p ArchiveProps) {
	SectionShell(func() {
		ModuleCard(ModuleHead{Title: "书项目存档"}, func() {
			archiveProjectRow(p)
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				kit.SecondaryButton("导出书项目").OnClick(func() {
					if p.OnExportProject != nil {
						p.OnExportProject(p.Project, p.ProjectOK)
					}
				})
				kit.SecondaryButton("导入书项目存档").OnClick(func() {
					if p.OnImportArchive != nil {
						p.OnImportArchive()
					}
				})
			})
		})
		ModuleCard(ModuleHead{Title: "回收站", Hint: "到期自动删除。"}, func() {
			ValueRow("已保留", fmt.Sprintf("%d 本", p.TrashedCount))
			kit.HairlineRule()
			trashRetentionRow(p.RetentionChoices, p.RetentionDays, p.OnRetentionChange)
		})
		ModuleCard(ModuleHead{Title: "全部项目", Hint: "每本书各导出一个 JSON。"}, func() {
			ValueRow("项目", fmt.Sprintf("%d 个（回收站 %d）", len(p.Projects), p.TrashedCount))
			kit.HairlineRule()
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				kit.SecondaryButton("批量导出书项目").OnClick(func() {
					if p.OnExportAllProjects != nil {
						p.OnExportAllProjects()
					}
				})
			})
		})
		ModuleCard(ModuleHead{Title: "全量存档", Hint: "全部设置、资料与书项目写入一个 JSON。"}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				kit.SecondaryButton("导出全量存档").OnClick(func() {
					if p.OnExportFullBackup != nil {
						p.OnExportFullBackup()
					}
				})
				kit.SecondaryButton("导入全量存档").OnClick(func() {
					if p.OnImportFullBackup != nil {
						p.OnImportFullBackup()
					}
				})
			})
			if p.FullImportBusy {
				ui.Text("正在恢复全量存档…").Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(ui.Current(), func(pal design.Palette) style.Color { return pal.InkMuted })),
				)
			}
		})
	})
}

func trashRetentionRow(choices []TrashRetentionChoice, days *int, onChange func()) {
	ctx := ui.Current()
	labels := make([]string, len(choices))
	choice := ""
	if len(choices) > 0 {
		choice = choices[0].Label
	}
	for i, option := range choices {
		labels[i] = option.Label
		if days != nil && option.Days == *days {
			choice = option.Label
		}
	}
	ui.Row().Style(kit.FormRowStyle).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text("自动清理").Style(
				style.FontSize(design.TypeUISize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Ink })),
			)
			ui.Text("启动时清理过期项目。").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.MaxLines(1),
			)
		})
		ui.Column().Style(style.Width(140)).Children(func() {
			Select(&choice, labels, func() {
				index := slices.IndexFunc(choices, func(option TrashRetentionChoice) bool {
					return option.Label == choice
				})
				if index >= 0 && days != nil && choices[index].Days != *days {
					*days = choices[index].Days
					if onChange != nil {
						onChange()
					}
				}
			})
		})
	})
}

func archiveProjectRow(p ArchiveProps) {
	ctx := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		Label("书项目")
		if len(p.Projects) == 0 {
			ui.Text("书架里还没有书项目。").Style(
				style.FontSize(design.TypeSmallSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
			return
		}
		counts := make(map[string]int, len(p.Projects))
		titles := make([]string, len(p.Projects))
		for i, project := range p.Projects {
			title := project.Title
			if title == "" {
				title = "未命名"
			}
			titles[i] = title
			counts[title]++
		}
		ids := make([]string, 0, len(p.Projects))
		labels := make(map[string]string, len(p.Projects))
		dupIndex := make(map[string]int)
		hasSelected := false
		current := p.SelectedProjectID
		for i, project := range p.Projects {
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
			current = p.Projects[0].ID
			if p.OnSelectProject != nil {
				p.OnSelectProject(current)
			}
		}
		selected := current
		kit.SelectField(&selected, ids, func(id string) string { return labels[id] }, 0, design.ControlHeightComfort, func() {
			if p.OnSelectProject != nil {
				p.OnSelectProject(selected)
			}
		})
	})
}

// StorageProps configures the storage & usage tab.
type StorageProps struct {
	ProjectCount int
	TrashedCount int
	Storage      *ui.Async[int64]
	OnRecalc     func()
	UsageCard    func()
	Diagnostics  func()
}

// StorageSection renders the directory usage card followed by token usage and
// diagnostics cards.
func StorageSection(p StorageProps) {
	SectionShell(func() {
		if p.Storage == nil {
			storageCard(p, 0, false)
		} else {
			ui.Errored(func(_ error, _ func()) {
				storageCard(p, 0, false)
			}, func() {
				ui.Loading(func() {
					storageCard(p, 0, true)
				}, func() {
					ui.Dynamic(func() {
						bytes := p.Storage.Get()
						busy := ui.IsPending(func() { p.Storage.Get() })
						storageCard(p, bytes, busy)
					})
				})
			})
		}
		if p.UsageCard != nil {
			p.UsageCard()
		}
		if p.Diagnostics != nil {
			p.Diagnostics()
		}
	})
}

func storageCard(p StorageProps, bytes int64, busy bool) {
	ctx := ui.Current()
	ModuleCard(ModuleHead{Title: "软件占用"}, func() {
		value := FormatBytes(bytes)
		if busy {
			value = "计算中…"
		}
		ValueRow("目录占用", value)
		kit.HairlineRule()
		ValueRow("书项目", fmt.Sprintf("%d 本（回收站 %d）", p.ProjectCount, p.TrashedCount))
		kit.HairlineRule()
		ui.Row().Style(style.Width(style.Fill)).Children(func() {
			if busy {
				ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
					ui.Text("正在扫描目录…").Style(
						style.FontSize(design.TypeCaptionSize),
						style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkTertiary })),
					)
					kit.SkeletonBar().Style(style.Width(220))
				})
				return
			}
			kit.TextAction("重新计算").OnClick(func() {
				if p.OnRecalc != nil {
					p.OnRecalc()
				}
			})
		})
	})
}

// AboutProps configures the about settings tab.
type AboutProps struct {
	Icon               ui.ImageSource
	UpdaterCard        func()
	CrashReport        string
	OnCopyCrashReport  func()
	OnClearCrashReport func()
}

// AboutSection renders the application attribution, updater and crash report cards.
func AboutSection(p AboutProps) {
	ctx := ui.Current()
	SectionShell(func() {
		ModuleCard(ModuleHead{Title: "关于"}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space4), style.Align(style.Center)).Children(func() {
				if p.Icon != nil {
					ui.Image(func() ui.ImageSource { return p.Icon }).Fit(ui.Cover).Style(
						style.Width(48),
						style.Height(48),
						style.Radius(design.RadiusSheet),
					)
				}
				ui.Column().Style(style.Gap(design.Space1)).Children(func() {
					ui.Textf("%s v%s", version.AppName, version.Version).Style(
						style.FontSize(design.TypeTitleSize),
						style.FontWeight(600),
					)
					ui.Text("Power by Fr33").Style(
						style.FontSize(design.TypeUISize),
						style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
					)
				})
			})
			ui.Text("本应用为 Android 版 Frthink（原作者 Fr33）的非官方桌面移植，原应用及其提示词版权归原作者所有。").Style(
				style.FontSize(design.TypeSmallSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.LineHeight(design.TypeSmallLine),
			)
		})
		if p.UpdaterCard != nil {
			p.UpdaterCard()
		}
		crashReportCard(p)
	})
}

func crashReportCard(p AboutProps) {
	ctx := ui.Current()
	muted := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })
	ModuleCard(ModuleHead{
		Title: "崩溃日志",
		Hint:  "记录最近一次启动或运行时捕获的异常堆栈（last_crash.txt）。",
		Actions: func() {
			if strings.TrimSpace(p.CrashReport) == "" {
				return
			}
			kit.SecondaryButton("复制日志").OnClick(func() {
				if p.OnCopyCrashReport != nil {
					p.OnCopyCrashReport()
				}
			})
			kit.DangerAction("清除日志").OnClick(func() {
				if p.OnClearCrashReport != nil {
					p.OnClearCrashReport()
				}
			})
		},
	}, func() {
		if strings.TrimSpace(p.CrashReport) == "" {
			ui.Text("暂无崩溃记录").Style(
				style.FontSize(design.TypeSmallSize),
				style.TextColor(muted),
			)
			return
		}
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(
			style.Width(style.Fill),
			style.MaxHeight(220),
			style.Padding(design.Space2, design.Space3),
			style.Radius(design.RadiusTight),
			style.Background(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Hover })),
		).Children(func() {
			ui.Text(p.CrashReport).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Ink })),
			)
		})
	})
}

// FormatBytes formats a byte count using base-1024 units.
func FormatBytes(bytes int64) string {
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
