package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/version"
)

func (a *App) windowBar(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	// The window controls occupy less than the platform band MyGo reserves
	// on Windows; 40 DIP keeps them clear without the empty strip a 64 DIP
	// bar leaves under them.
	height := float32(40)
	if bar.Height > height && bar.Height < 48 {
		height = bar.Height
	}
	barColor := t.Background
	if c.Vibrancy() {
		barColor = t.Background.Alpha(0.62)
	}
	ui.Row(c).FillWidth().Height(height).Background(barColor).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border.Alpha(0.65)).
		Padding(0, bar.Right+Space2, 0, bar.Left+10).
		DragWindow().AlignItems(ui.Center).Gap(Space2).Children(func() {
		if a.icon != nil {
			// The mark carries its own cream ground, which the title bar shares, so a
			// hairline tile keeps the shape readable at 18 DIP.
			ui.Box(c).Size(20, 20).Radius(RadiusMark).Border(1, t.Border).Padding(1, 1).
				Children(func() {
					ui.Image(c, a.icon).Size(18, 18).Fit(ui.Cover).Radius(RadiusMark)
				})
		} else {
			ui.Box(c).Size(18, 18).Radius(RadiusMark).Background(t.Accent).Center().Children(func() {
				ui.Text(c, markLetter()).FontSize(TypeCaptionSize).FontWeight(700).TextColor(t.AccentText)
			})
		}
		ui.Text(c, version.AppName).FontSize(TypeCaptionSize).FontWeight(600).TextColor(t.Text)
		if crumb := a.windowCrumb(); crumb != "" {
			ui.Text(c, "/").FontSize(TypeCaptionSize).TextColor(t.TextMuted.Alpha(0.65))
			ui.Text(c, crumb).FontSize(TypeCaptionSize).TextColor(t.TextMuted).MaxLines(1)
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
	if a.toast == "" {
		return
	}
	if time.Since(a.toastAt) >= 3*time.Second {
		a.toast = ""
		return
	}
	p := deskPalette(c.Theme())
	dy, blur, shadow := elevation(p, 2)
	ui.Row(c).Absolute().Bottom(Space6).Right(Space6).Padding(Space3, Space4).
		Gap(Space2).AlignItems(ui.Center).Radius(RadiusSheet).
		Material(glass.Glass{Clarity: 0.16, Tint: p.Sheet.Alpha(0.92)}).
		Border(1, p.Edge).Shadow(0, dy, blur, 0, shadow).
		Transition(motionOverlay).Children(func() {
		ui.Icon(c, iconCheck).Size(16, 16).TextColor(p.Success)
		ui.Text(c, a.toast).TextColor(p.Ink).FontSize(TypeSmallSize).FontWeight(500)
	})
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
	theme := c.Theme()
	ui.Row(c).FillWidth().Padding(Space2, Space4).Gap(Space2).Background(theme.Danger).Children(func() {
		ui.Text(c, a.lastError).TextColor(theme.AccentText).Grow(1)
		if ui.Button(c, "关闭").Padding(3, Space2).Radius(RadiusControl).
			Background(ui.Transparent).Border(0, ui.Transparent).
			TextColor(theme.AccentText).FontSize(TypeCaptionSize).Clicked() {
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
