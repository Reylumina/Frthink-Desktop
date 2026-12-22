package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// manuscriptPage is the full-screen manuscript, the desktop counterpart of the
// iOS 正文 page. The conversation owns the writer route; the paper gets its own
// page so both surfaces keep a readable measure and the chat never becomes a
// reading pane.
func (a *App) manuscriptPage(id string) {
	c := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("正在打开正文…").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	s.Sync(a)
	a.syncBodyTypography(s)
	a.syncManuscriptStyles(s)
	ui.Watch(c.Theme, func(theme, _ *ui.Theme) {
		if et := a.editorTheme(theme); s.EditorState.Theme != et {
			s.EditorState.Theme = et
			s.EditorState.Refresh()
		}
	})
	narrow := isNarrow()
	// The manuscript is a white page edge to edge; the rail is the only chrome around it.
	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(deskColor(c, func(p palette) style.Color { return p.Sheet })),
	).Children(func() {
		a.manuscriptHeader(s, narrow)
		divider()
		a.manuscript(s, narrow)
	})
}

func (a *App) manuscriptHeader(s *Session, narrow bool) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(Space3, Space4),
		style.Gap(Space3),
		style.Align(style.Center),
	).Children(func() {
		back := clickableBase().Label("返回码字机").Style(
			style.Height(ControlHeightSmall),
			style.Padding(0, Space2),
			style.Gap(Space1),
			style.Radius(RadiusControl),
			motionHover,
			deskStyle(c, func(p palette) style.Attr {
				return style.Hover(style.Background(p.Hover))
			}),
		)
		back.Children(func() {
			ui.Icon(iconArrow).Style(
				style.Width(15),
				style.Height(15),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Text("码字机").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		back.OnClick(func() {
			a.goBack("/write/" + s.Project.ID)
		})
		actionRule()
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(s.Project.Title).Style(style.FontSize(TypeUISize), style.FontWeight(600), style.MaxLines(1))
			ui.Dynamic(func() {
				meta := make([]string, 0, 4)
				if chapter, ok := chapterAtCursor(s); ok {
					meta = append(meta, chapter.Title)
				}
				meta = append(meta, fmt.Sprintf("%s 字", formatCount(s.WordCount)))
				if !narrow {
					meta = append(meta, saveLabel(s))
				}
				ui.Text(strings.Join(meta, " · ")).Style(
					style.FontSize(TypeCaptionSize),
					style.MaxLines(1),
					style.FontFeatures("tnum"),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
			})
		})
		if editorHasLineIndent(s) {
			quietButton("去首行缩进").OnClick(func() {
				trimLineIndent(s, a)
			})
		}
	})
}

func trimLineIndent(s *Session, a *App) {
	lines := strings.Split(s.Editor.String(), "\n")
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t\u3000")
		if trimmed != line {
			lines[i] = trimmed
			changed = true
		}
	}
	if !changed {
		return
	}
	s.Editor.Set(strings.Join(lines, "\n"))
	s.lineStylesSet = false
	s.Sync(a)
	s.Payload.Chapters = models.ScanChapters(s.Editor.String())
	s.scheduleSave(a)
	a.Toast("已去除首行缩进")
}
