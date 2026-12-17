package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
	"frthink/internal/version"
)

// shellBackground is the single studio-desk color drawn once on the root
// container so the title bar, sidebar rail, and outer margins around the
// floating folio sheet share one seamless layer with zero alpha seams.
func shellBackground(c *ui.Context) ui.Color {
	p := deskPalette(c.Theme())
	if c.Vibrancy() {
		return p.Shell.Alpha(0.82)
	}
	return p.Shell
}

func (a *App) windowBar(c *ui.Context) {
	p := deskPalette(c.Theme())
	bar := c.TitleBar()
	// The window controls occupy less than the platform band MyGo reserves
	// on Windows; 40 DIP keeps them clear without the empty strip a 64 DIP
	// bar leaves under them.
	height := float32(40)
	if bar.Height > height && bar.Height < 48 {
		height = bar.Height
	}
	ui.Row(c).FillWidth().Height(height).
		Padding(0, bar.Right+Space2, 0, bar.Left+Space4).
		DragWindow().AlignItems(ui.Center).Gap(Space2).Children(func() {
		if a.icon != nil {
			ui.Box(c).Size(20, 20).Radius(RadiusMark).Border(1, p.Rule.Alpha(0.75)).Padding(1, 1).
				Children(func() {
					ui.Image(c, a.icon).Size(18, 18).Fit(ui.Cover).Radius(RadiusMark)
				})
		} else {
			ui.Box(c).Size(18, 18).Radius(RadiusMark).Background(p.Accent).Center().Children(func() {
				ui.Text(c, markLetter()).FontSize(TypeCaptionSize).FontWeight(700).TextColor(p.OnAccent)
			})
		}
		ui.Text(c, version.AppName).Font(a.uiFontFamily()).FontSize(TypeSmallSize).
			FontWeight(600).TextColor(p.Ink)
		if crumb := a.windowCrumb(); crumb != "" {
			ui.Text(c, "·").FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
			ui.Text(c, crumb).FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1)
		}
		ui.Spacer(c).Grow(1)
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

func (a *App) toastView(c *ui.Context) {
	now := time.Now()
	kept := a.toasts[:0]
	for _, item := range a.toasts {
		if now.Sub(item.at) < toastDuration {
			kept = append(kept, item)
		}
	}
	a.toasts = kept
	p := deskPalette(c.Theme())
	dy, blur, shadow := elevation(p, 2)
	items := append([]toastEntry(nil), a.toasts...)
	var dismissID uint64
	// The stack is built even when empty: its first toast then enters under a
	// parent that already existed, and its last one can exit before the stack
	// goes.
	ui.Column(c).Absolute().Bottom(Space6).Right(Space6).Gap(Space3).AlignItems(ui.End).Children(func() {
		for _, item := range items {
			dark := c.Theme().Dark
			bg := p.Inverse
			fg := p.OnInverse
			closeColor := p.OnInverse.Alpha(0.75)
			closeHover := p.OnInverse.Alpha(0.14)
			if dark {
				bg = p.Sheet
				fg = p.Ink
				closeColor = p.InkMuted
				closeHover = p.Hover
			}
			toast := ui.Row(c).Key(fmt.Sprintf("toast-%d", item.id)).MaxWidth(356).
				Padding(Space2, Space3, Space2, Space4).Gap(Space2).AlignItems(ui.Center).
				Radius(RadiusPill).Background(bg).
				Shadow(0, dy, blur, 0, shadow).
				Transition(motionOverlay)
			if dark {
				kit.ApplySurfaceBevel(toast, p, true)
			} else {
				toast.Border(1, p.OnInverse.Alpha(0.12))
			}
			toast.Children(func() {
				ui.Icon(c, iconCheck).Size(15, 15).TextColor(p.Success).Shrink(0)
				ui.Text(c, item.text).TextColor(fg).FontSize(TypeSmallSize).FontWeight(500).MaxLines(2)
				closeBtn := clickableBase(c).Label("关闭提示").Size(20, 20).Center().Radius(RadiusPill).
					Background(ui.Transparent).Transition(motionPress)
				if closeBtn.Hovered() {
					closeBtn.Background(closeHover)
				}
				closeBtn.Children(func() {
					ui.Icon(c, iconX).Size(12, 12).TextColor(closeColor)
				})
				if closeBtn.Clicked() {
					dismissID = item.id
				}
			})
		}
	})
	if dismissID != 0 {
		a.dismissToast(dismissID)
	}
}

// isNarrow reports the compact layout used on small or high-DPI screens.
func isNarrow(c *ui.Context) bool {
	width, _ := c.Size()
	return width < 900
}

func (a *App) banner(c *ui.Context) {
	if a.lastError == "" {
		return
	}
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().Padding(Space2, Space4).Gap(Space2).AlignItems(ui.Center).
		Background(p.Danger).Children(func() {
		ui.Text(c, a.lastError).FontSize(TypeSmallSize).TextColor(p.OnAccent).Grow(1)
		// The banner paints on a danger fill, so its close control follows the
		// banner ink instead of the desk button kit.
		closeBtn := ui.Button(c, "关闭").Cursor(ui.CursorPointer).Height(ControlHeightSmall).
			Padding(0, Space2).Radius(RadiusTight).
			Background(ui.Transparent).Border(0, ui.Transparent).
			TextColor(p.OnAccent).FontSize(TypeCaptionSize).Transition(motionPress)
		if closeBtn.Hovered() {
			closeBtn.Background(p.OnAccent.Alpha(0.16))
		}
		if closeBtn.Clicked() {
			a.lastError = ""
		}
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
