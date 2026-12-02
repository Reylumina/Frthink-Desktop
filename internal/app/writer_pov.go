package app

import (
	"sort"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/narrative"
)

func povLabel(s *Session) string {
	if s == nil || s.NarrativeState.ActivePOVCharacterID == nil {
		return "视角：全知"
	}
	page, ok := s.NarrativeState.EntityPages[*s.NarrativeState.ActivePOVCharacterID]
	if !ok || page.Name == "" {
		return "视角：全知"
	}
	return "视角：" + page.Name
}

func (a *App) setWriterPOV(s *Session, id string) {
	if id == "" {
		s.NarrativeState.ActivePOVCharacterID = nil
	} else {
		value := id
		s.NarrativeState.ActivePOVCharacterID = &value
	}
	s.NarrativeDirty = true
	s.SaveNarrativeNow(a)
	a.writerPOVOpen = false
	a.Invalidate()
}

func (a *App) writerPOVPanel(c *ui.Context, s *Session, panel ui.Element) {
	theme := c.Theme()
	panel = stylePopover(c, panel, 260, Space3)
	panel.Children(func() {
		ui.Column(c).FillWidth().Gap(Space1).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "叙事视角").FontSize(TypeUISize).FontWeight(600).Grow(1)
				if textAction(c, "收起").Clicked() {
					a.writerPOVOpen = false
				}
			})
			active := s.NarrativeState.ActivePOVCharacterID
			allSelected := active == nil
			allRow := clickableBase(c).Label("全知（不限）").FillWidth().Height(32).
				Padding(0, Space2).Radius(RadiusTight).Justify(ui.Start).Transition(motionPress)
			if allSelected {
				allRow.Background(theme.SurfaceHover)
			} else if allRow.Hovered() {
				allRow.Background(theme.SurfaceHover)
			}
			allRow.Children(func() {
				color := theme.TextMuted
				if allSelected {
					color = theme.Text
				}
				ui.Text(c, "全知（不限）").FontSize(TypeCaptionSize).TextColor(color)
			})
			if allRow.Clicked() {
				a.setWriterPOV(s, "")
			}

			pages := make([]narrative.EntityPage, 0)
			for _, page := range s.NarrativeState.EntityPages {
				if page.Kind == narrative.EntityCharacter && page.Enabled {
					pages = append(pages, page)
				}
			}
			sort.Slice(pages, func(i, j int) bool { return pages[i].Name < pages[j].Name })
			if len(pages) == 0 {
				ui.Text(c, "还没有启用的角色设定").FontSize(TypeCaptionSize).TextColor(theme.TextMuted).Padding(Space1, 2)
				return
			}
			for _, page := range pages {
				selected := active != nil && *active == page.ID
				row := clickableBase(c).Label(page.Name).FillWidth().Height(32).
					Padding(0, Space2).Radius(RadiusTight).Justify(ui.Start).Transition(motionPress)
				if selected {
					row.Background(theme.SurfaceHover)
				} else if row.Hovered() {
					row.Background(theme.SurfaceHover)
				}
				row.Children(func() {
					color := theme.TextMuted
					if selected {
						color = theme.Text
					}
					ui.Text(c, page.Name).FontSize(TypeCaptionSize).TextColor(color)
				})
				if row.Clicked() {
					a.setWriterPOV(s, page.ID)
				}
			}
		})
	})
}
