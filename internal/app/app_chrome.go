package app

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
	"frthink/internal/version"
)

// BuildMenu composes the native application menu with the owning controllers.
func BuildMenu(a *App) *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "新建书项目", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.shelf.NewProject("")
			}},
			{Label: "导入书项目存档…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.archive.ImportArchive()
			}},
			{Label: "导入全量存档…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.archive.ImportFullBackup()
			}},
			{Label: "导出当前书…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.archive.exportCurrentProject()
			}},
			{Label: "导出全量存档…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.archive.ExportFullBackup()
			}},
			{Label: "关闭书项目", Accelerator: "CmdOrCtrl+W", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.shelf.CloseProject()
			}},
			mygo.Separator(),
			{Label: "设置", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ShowSettings()
			}},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

// DefaultSkills returns the built-in skills a new settings file starts with.
// Android v0.8.405 removed the legacy builtin-free-writing-agent skill (P01).
func DefaultSkills() []models.Skill {
	return []models.Skill{}
}

// shellBackground is the single studio-desk color drawn once on the root
// container so the title bar, sidebar rail, and outer margins around the
// floating folio sheet share one seamless layer with zero alpha seams.
func shellBackground() style.Color {
	c := ui.Current()
	p := deskPalette(c.Theme())
	if c.Vibrancy().Get() {
		return p.Shell.Alpha(0.82)
	}
	return p.Shell
}

func (a *App) windowBar() {
	kit.WindowTitleBar(kit.TitleBarOptions{
		Icon:         a.icon,
		Mark:         markLetter(),
		Title:        version.AppName,
		SubtitleFunc: a.windowCrumb,
		IsMaximized: func() bool {
			return a.window != nil && a.window.IsMaximized()
		},
		OnMinimize: func() {
			if a.window != nil {
				a.window.Minimize()
			}
		},
		OnToggleMaximize: func() {
			if a.window != nil {
				a.window.ToggleMaximize()
			}
		},
		OnClose: func() {
			if a.window != nil {
				a.window.Close()
			}
		},
	})
}

// windowCrumb names the surface, not the book. The rail's head row already
// carries the open book, so repeating the title here would say it twice.
func (a *App) windowCrumb() string {
	path := a.router.Path()
	switch {
	case path == "/library":
		return "书架"
	case path == "/settings" || strings.HasPrefix(path, "/materials/"):
		return "设置"
	case isBranchesRoute(path):
		return "分支"
	case path == "/universe":
		return "宇宙"
	case isWriteRoute(path):
		return "创作"
	case isManuscriptRoute(path):
		return "正文"
	case isReadRoute(path) || isTranslateRoute(path):
		return "阅读"
	case isWorldRoute(path):
		return "世界"
	case isPromptsRoute(path):
		return "提示词回看"
	}
	return "书架"
}

// toastViewport installs the native toast layer once per view, with the same
// pill look the app drew before: a quiet inverse capsule with a check mark,
// the message, and a close button.
func (a *App) toastViewport() {
	c := ui.Current()
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(
			style.Position(style.Absolute),
			style.Bottom(Space6),
			style.Right(Space6),
			style.Gap(Space3),
			style.Align(style.End),
		)
	}, func(t ui.ToastParts) {
		t.Root.Style(
			style.Direction(style.Horizontal),
			style.MaxWidth(356),
			style.Padding(Space2, Space3, Space2, Space4),
			style.Gap(Space2),
			style.Align(style.Center),
			style.Radius(RadiusPill),
			motionSurface,
			kit.ThemeStyle(c, func(th *ui.Theme, p design.Palette) style.Attr {
				bg, _, _, _, border := toastColors(th, p)
				dy, blur, shadow := design.Elevation(p, 2)
				return style.Of(
					style.Background(bg),
					style.Shadow(style.BoxShadow{X: 0, Y: dy, Blur: blur, Spread: 0, Color: shadow}),
					style.BorderWidth(1),
					style.BorderColor(border),
				)
			}),
		)
		t.Root.Children(func() {
			ui.Icon(iconCheck).Style(
				style.Width(15),
				style.Height(15),
				style.NoShrink(true),
				kit.DeskStyle(c, func(p design.Palette) style.Attr {
					return style.TextColor(p.Success)
				}),
			)
			ui.Text(t.Title).Style(
				style.FontSize(TypeSmallSize),
				style.FontWeight(500),
				style.MaxLines(2),
				kit.ThemeStyle(c, func(th *ui.Theme, p design.Palette) style.Attr {
					_, fg, _, _, _ := toastColors(th, p)
					return style.TextColor(fg)
				}),
			)
			closeBtn := t.CloseButton().Label("关闭提示").Style(
				style.Width(20),
				style.Height(20),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Radius(RadiusPill),
				style.Background(style.Transparent),
				kit.ThemeStyle(c, func(th *ui.Theme, p design.Palette) style.Attr {
					_, _, _, closeHover, _ := toastColors(th, p)
					return style.Hover(style.Background(closeHover))
				}),
				motionPress,
			)
			closeBtn.Children(func() {
				ui.Icon(iconX).Style(
					style.Width(12),
					style.Height(12),
					kit.ThemeStyle(c, func(th *ui.Theme, p design.Palette) style.Attr {
						_, _, closeColor, _, _ := toastColors(th, p)
						return style.TextColor(closeColor)
					}),
				)
			})
		})
	})
}

func toastColors(t *ui.Theme, p design.Palette) (bg, fg, closeColor, closeHover, border style.Color) {
	if t.Dark {
		return p.Sheet, p.Ink, p.InkMuted, p.Hover, p.Rule
	}
	return p.Inverse, p.OnInverse, p.OnInverse.Alpha(0.75), p.OnInverse.Alpha(0.14), p.OnInverse.Alpha(0.12)
}

// isNarrow reports the compact layout used on small or high-DPI screens.
func isNarrow() bool {
	c := ui.Current()
	width := c.Size().Peek().Width
	return width < 900
}

func (a *App) banner() {
	c := ui.Current()
	message := a.lastError.Get()
	if message == "" {
		return
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(Space2, Space4),
		style.Gap(Space2),
		style.Align(style.Center),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Background(p.Danger)
		}),
	).Children(func() {
		ui.Text(message).Style(
			style.FontSize(TypeSmallSize),
			style.Grow(1),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.TextColor(p.OnAccent)
			}),
		)
		// The banner paints on a danger fill, so its close control follows the
		// banner ink instead of the desk button kit.
		closeBtn := ui.Button("关闭").Style(
			style.Cursor(style.CursorPointer),
			style.Height(ControlHeightSmall),
			style.Padding(0, Space2),
			style.Radius(RadiusTight),
			style.Background(style.Transparent),
			style.BorderWidth(0),
			style.BorderColor(style.Transparent),
			style.FontSize(TypeCaptionSize),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.Of(
					style.TextColor(p.OnAccent),
					style.Hover(style.Background(p.OnAccent.Alpha(0.16))),
				)
			}),
			motionPress,
		)
		closeBtn.OnClick(func() {
			writeSignal(a, &a.lastError, "")
		})
	})
}

func currentChapterIndex(s *Session) int {
	if s == nil || s.Body == nil {
		return -1
	}
	return s.chapterIndexAtRuneOffset(s.Body.Cursor())
}

// sidebarMeta is the narrow line under a book in the rail: the two numbers that
// make a book distinguishable at 210 DIP, without the timestamp the shelf card
// already shows.
func sidebarMeta(project models.Project, counts map[string]int) string {
	count := 0
	if project.BodyCharacterCount != nil {
		count = *project.BodyCharacterCount
	}
	return textutil.FormatCount(count) + " 字" + branchLabel(project, counts)
}

// markLetter is the letter drawn in the window's brand mark when the icon has not
// loaded: the first letter of the product name, so a rename does not leave the old
// initial behind.
func markLetter() string {
	for _, r := range version.AppName {
		return strings.ToUpper(string(r))
	}
	return ""
}
