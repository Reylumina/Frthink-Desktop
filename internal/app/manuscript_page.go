package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// manuscriptPage is the full-screen manuscript, the desktop counterpart of the
// iOS 正文 page. The conversation owns the writer route; the paper gets its own
// page so both surfaces keep a readable measure and the chat never becomes a
// reading pane.
func (a *App) manuscriptPage(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开正文…").TextColor(deskPalette(c.Theme()).InkMuted)
		})
		return
	}
	s.Sync(a)
	a.syncBodyTypography(s)
	a.syncManuscriptStyles(s)
	theme := c.Theme()
	p := deskPalette(theme)
	s.EditorState.Theme = a.editorTheme(theme)
	narrow := isNarrow(c)
	// The manuscript is a white page edge to edge; the rail is the only chrome around it.
	ui.Column(c).Fill().Background(p.Sheet).Children(func() {
		a.manuscriptHeader(c, s, narrow)
		divider(c)
		a.manuscript(c, s, narrow)
	})
}

func (a *App) manuscriptHeader(c *ui.Context, s *Session, narrow bool) {
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().Padding(Space3, Space4).Gap(Space3).AlignItems(ui.Center).Children(func() {
		back := clickableBase(c).Label("返回码字机").Height(ControlHeightSmall).Padding(0, Space2).
			Gap(Space1).Radius(RadiusControl).Transition(motionHover)
		if back.Hovered() {
			back.Background(p.Hover)
		}
		back.Children(func() {
			ui.Icon(c, iconArrow).Size(15, 15).TextColor(p.InkMuted)
			ui.Text(c, "码字机").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		})
		if back.Clicked() {
			a.goBack("/write/" + s.Project.ID)
		}
		actionRule(c)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, s.Project.Title).FontSize(TypeUISize).FontWeight(600).MaxLines(1)
			meta := make([]string, 0, 4)
			if chapter, ok := chapterAtCursor(s); ok {
				meta = append(meta, chapter.Title)
			}
			meta = append(meta, fmt.Sprintf("%s 字", formatCount(s.WordCount)))
			if !narrow {
				meta = append(meta, saveLabel(s))
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(TypeCaptionSize).
				TextColor(p.InkMuted).MaxLines(1).FontFeatures("tnum")
		})
		if hasLineIndent(s.Editor.String()) {
			if quietButton(c, "去首行缩进").Clicked() {
				trimLineIndent(s, a)
			}
		}
	})
}

func hasLineIndent(text string) bool {
	for start := 0; start < len(text); {
		if text[start] == ' ' || text[start] == '\t' || strings.HasPrefix(text[start:], "\u3000") {
			return true
		}
		nl := strings.IndexByte(text[start:], '\n')
		if nl < 0 {
			break
		}
		start += nl + 1
	}
	return false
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
