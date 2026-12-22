package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/version"
)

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
		Icon:     a.icon,
		Mark:     markLetter(),
		Title:    version.AppName,
		Subtitle: a.windowCrumb(),
		Font:     a.uiFontFamily(),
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
			a.invalidateWindowBar()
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
	case path == "/settings" || path == "/appearance" || path == "/archive" || path == "/storage" ||
		path == "/about" || strings.HasPrefix(path, "/materials"), strings.HasPrefix(path, "/skills"):
		return "设置"
	case strings.HasPrefix(path, "/branches/"):
		return "分支"
	case path == "/universe":
		return "宇宙"
	case strings.HasPrefix(path, "/write/"):
		return "创作"
	case strings.HasPrefix(path, "/manuscript/"):
		return "正文"
	case strings.HasPrefix(path, "/read/") || strings.HasPrefix(path, "/translate/"):
		return "阅读"
	case strings.HasPrefix(path, "/world/"):
		return "世界"
	case strings.HasPrefix(path, "/prompts/"):
		return "提示词回看"
	}
	return "书架"
}

func (a *App) toastView() {
	c := ui.Current()
	items := append([]toastEntry(nil), a.toasts...)
	// The stack is built even when empty: its first toast then enters under a
	// parent that already existed, and its last one can exit before the stack
	// goes.
	ui.Column().Style(
		style.Position(style.Absolute),
		style.Bottom(Space6),
		style.Right(Space6),
		style.Gap(Space3),
		style.Align(style.End),
	).Children(func() {
		for _, item := range items {
			toast := ui.Row().Key(fmt.Sprintf("toast-%d", item.id)).Style(
				style.MaxWidth(356),
				style.Padding(Space2, Space3, Space2, Space4),
				style.Gap(Space2),
				style.Align(style.Center),
				style.Radius(RadiusPill),
				motionOverlay,
				themeStyle(c, func(t *ui.Theme, p design.Palette) style.Attr {
					bg, _, _, _, border := toastColors(t, p)
					dy, blur, shadow := design.Elevation(p, 2)
					return style.Of(
						style.Background(bg),
						style.Shadow(style.BoxShadow{X: 0, Y: dy, Blur: blur, Spread: 0, Color: shadow}),
						style.BorderWidth(1),
						style.BorderColor(border),
					)
				}),
			)
			toast.Children(func() {
				ui.Icon(iconCheck).Style(
					style.Width(15),
					style.Height(15),
					style.NoShrink(true),
					deskStyle(c, func(p design.Palette) style.Attr {
						return style.TextColor(p.Success)
					}),
				)
				ui.Text(item.text).Style(
					style.FontSize(TypeSmallSize),
					style.FontWeight(500),
					style.MaxLines(2),
					themeStyle(c, func(t *ui.Theme, p design.Palette) style.Attr {
						_, fg, _, _, _ := toastColors(t, p)
						return style.TextColor(fg)
					}),
				)
				closeBtn := clickableBase().Label("关闭提示").Style(
					style.Width(20),
					style.Height(20),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(RadiusPill),
					style.Background(style.Transparent),
					themeStyle(c, func(t *ui.Theme, p design.Palette) style.Attr {
						_, _, _, closeHover, _ := toastColors(t, p)
						return style.Hover(style.Background(closeHover))
					}),
					motionPress,
				)
				closeBtn.Children(func() {
					ui.Icon(iconX).Style(
						style.Width(12),
						style.Height(12),
						themeStyle(c, func(t *ui.Theme, p design.Palette) style.Attr {
							_, _, closeColor, _, _ := toastColors(t, p)
							return style.TextColor(closeColor)
						}),
					)
				})
				closeBtn.OnClick(func() {
					a.dismissToast(item.id)
				})
			})
		}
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
	if a.lastError == "" {
		return
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(Space2, Space4),
		style.Gap(Space2),
		style.Align(style.Center),
		deskStyle(c, func(p design.Palette) style.Attr {
			return style.Background(p.Danger)
		}),
	).Children(func() {
		ui.Text(a.lastError).Style(
			style.FontSize(TypeSmallSize),
			style.Grow(1),
			deskStyle(c, func(p design.Palette) style.Attr {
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
			deskStyle(c, func(p design.Palette) style.Attr {
				return style.Of(
					style.TextColor(p.OnAccent),
					style.Hover(style.Background(p.OnAccent.Alpha(0.16))),
				)
			}),
			motionPress,
		)
		closeBtn.OnClick(func() {
			a.lastError = ""
			a.Invalidate()
		})
	})
}

func currentChapterIndex(s *Session) int {
	offsets := s.chapterByteOffsets()
	cursor := s.EditorState.Cursor()
	index := -1
	for i, offset := range offsets {
		if offset < 0 {
			continue
		}
		if offset > cursor {
			break
		}
		index = i
	}
	return index
}

func shelfSubtitle(project models.Project) string {
	count := 0
	if project.BodyCharacterCount != nil {
		count = *project.BodyCharacterCount
	}
	return fmt.Sprintf("%s 字 · %s", formatCount(count), project.UpdatedAt.Format("01-02 15:04"))
}

// sidebarMeta is the narrow line under a book in the rail: the two numbers that
// make a book distinguishable at 210 DIP, without the timestamp the shelf card
// already shows.
func sidebarMeta(project models.Project, counts map[string]int) string {
	count := 0
	if project.BodyCharacterCount != nil {
		count = *project.BodyCharacterCount
	}
	return formatCount(count) + " 字" + branchLabel(project, counts)
}

func formatCount(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f 万", float64(n)/10000)
	}
	return fmt.Sprintf("%d", n)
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
