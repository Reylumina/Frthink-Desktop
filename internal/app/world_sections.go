package app

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// The world pages are forms, so their problem is the opposite of the narrative page: a
// column of labeled boxes with hairline rules between them reads as one wall. Each group
// of fields that answers one question gets its own card, and the card carries the heading
// worldSectionHead renders a world section header.

func (a *App) worldSetting(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	world := &s.Payload.World
	wide := !isNarrow(c) && a.pageWidth(c) >= 820
	ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0).Children(func() {
		ui.Column(c).Padding(Space4, 0, Space6, 0).Gap(Space4).Width(a.contentWidth(c)).AlignSelf(ui.Center).Children(func() {
			a.worldSettingSyncCard(c, s, p, wide)
			a.worldSettingSourcesCard(c, s, p)
			if !a.worldOverviewExpanded {
				return
			}
			a.worldSettingOverview(c, s, world, wide)
		})
	})
}

func (a *App) worldStyle(c *ui.Context, s *Session) {
	world := &s.Payload.World
	wide := !isNarrow(c) && a.pageWidth(c) >= 820
	ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0).Children(func() {
		ui.Column(c).Padding(Space4, 0, Space6, 0).Gap(Space4).Width(a.contentWidth(c)).AlignSelf(ui.Center).Children(func() {
			moduleCard(c, moduleHead{Title: "长期规则", Hint: "可由近期对话归纳更新。", Actions: func() {
				if a.rulesTask.active() {
					if textAction(c, "停止").Clicked() {
						a.stopLongTermRulesUpdate()
					}
				} else if textAction(c, "从最近对话归纳规则").Clicked() {
					a.startLongTermRulesUpdate(s, nil, false)
				}
			}}, func() {
				a.worldAreaField(c, s, "长期规则", &world.LongTermRules, 180, false)
				if a.rulesStatus != "" {
					ui.Text(c, a.rulesStatus).FontSize(TypeCaptionSize).
						TextColor(deskPalette(c.Theme()).InkMuted).MaxLines(2)
				}
			})
			if wide {
				ui.Row(c).FillWidth().Gap(Space4).AlignItems(ui.Stretch).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						a.worldAreaCard(c, s, moduleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, &world.StyleTemplate, 180)
					})
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						a.worldAreaCard(c, s, moduleHead{Title: "文风笔记", Hint: "可从正文提炼更新。", Actions: func() {
							if !a.worldTask.active() && textAction(c, "从正文提炼").Clicked() {
								a.startWorldRefresh(s)
							}
						}}, &world.StyleNotes, 180)
					})
				})
				return
			}
			a.worldAreaCard(c, s, moduleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, &world.StyleTemplate, 180)
			a.worldAreaCard(c, s, moduleHead{Title: "文风笔记", Hint: "可从正文提炼更新。", Actions: func() {
				if !a.worldTask.active() && textAction(c, "从正文提炼").Clicked() {
					a.startWorldRefresh(s)
				}
			}}, &world.StyleNotes, 140)
		})
	})
}

// worldAreaCard renders a single text field inside its own card.
// above the box is the card's title, so the box needs no second copy of the same words;
// the field keeps the title as its accessible name.
func (a *App) worldAreaCard(c *ui.Context, s *Session, head moduleHead, value *string, height float32) {
	moduleCard(c, head, func() {
		a.worldAreaField(c, s, head.Title, value, height, false)
	})
}

// worldIndexRow is one line of a world index: a bold name, one muted summary, and the
// selected or hovered fill that marks where the detail pane is pointing. It is a button
// rather than a clickable Column, so the row takes keyboard focus and Enter selects it
// as the pointer does; inside MyGo's List a plain Row is only a list item and the arrow
// keys have no selection to move.
func worldIndexRow(c *ui.Context, p palette, name, detail string, selected bool) ui.Element {
	row := clickableBase(c).Label(name).FillWidth().Padding(Space2, Space3).Radius(RadiusControl).
		Border(1, ui.Transparent).FocusRing(false).Transition(motionPress).AccessSelected(selected)
	if row.Pressed() {
		row.Scale(0.985, 0.985)
	}
	if selected {
		row.Background(p.Accent.Alpha(0.10)).BorderColor(p.Accent.Alpha(0.28))
	} else if row.Hovered() {
		row.Background(p.Hover)
	}
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			if selected {
				ui.Box(c).Width(3).Height(22).Radius(RadiusPill).Background(p.Accent)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(Space1).Children(func() {
				weight := 500
				if selected {
					weight = 600
				}
				ui.Text(c, name).FontSize(TypeUISize).FontWeight(weight).TextColor(p.Ink)
				ui.Text(c, detail).TextColor(p.InkMuted).FontSize(TypeCaptionSize).MaxLines(1)
			})
		})
	})
	return row
}

// worldIndexPane is the index column every world page shares: one card, one virtualized
// list, and the create control pinned under it.
func (a *App) worldIndexPane(c *ui.Context, head moduleHead, query *string, searchPlaceholder string, list *ui.ListState, count int, row func(i int), create func()) {
	// The actions move to their own row under the hint: beside the title they
	// squeeze it into a vertical stack of single characters.
	actions := head.Actions
	head.Actions = nil
	pane := modulePane(c, head, func() {
		if actions != nil {
			ui.Row(c).FillWidth().Gap(Space3).AlignItems(ui.Center).Children(actions)
		}
		if query != nil {
			kit.SearchField(c, query, searchPlaceholder).FillWidth()
		}
		create()
		divider(c)
		list.Selected = nil
		ui.List(c, list, count, row).Scrollbars(false).Padding(Space1, 0, Space2, 0).Grow(1).MinHeight(0)
	})
	if isNarrow(c) || a.pageWidth(c) < 760 {
		pane.FillWidth().Height(260)
	} else {
		pane.Width(a.indexWidth(c)).FillHeight().MinHeight(0)
	}
}

// worldCreateRow ends an index pane with a name input and create button.
func (a *App) worldCreateRow(c *ui.Context, draft *string, placeholder, action, fallback string, create func(name string)) {
	ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
		kit.CompactTextInput(c, draft).Placeholder(placeholder).Grow(1)
		if quietButton(c, action).Clicked() {
			name := strings.TrimSpace(*draft)
			if name == "" {
				name = fallback
			}
			create(name)
			*draft = ""
		}
	})
}

func (a *App) worldArea(c *ui.Context, s *Session, label string, value *string, height float32) {
	a.worldAreaField(c, s, label, value, height, true)
}

// worldAreaField is the textarea with an optional visible label. A field whose card
// already states the same words shows only the well; the label still names the control
// for assistive technology.
func (a *App) worldAreaField(c *ui.Context, s *Session, label string, value *string, height float32, showLabel bool) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Gap(Space1).Children(func() {
		if showLabel {
			ui.Text(c, label).FontSize(TypeSmallSize).LineHeight(TypeSmallLine).FontWeight(500).
				TextColor(p.InkMuted)
		}
		field := kit.TextArea(c, value).Label(label).Height(height).Clip().
			Placeholder("输入" + label + "…")
		if field.Changed() {
			s.scheduleSave(a)
		}
	})
}

func (a *App) importLocalSourceDocument(s *Session) {
	a.showOpenFile("导入本地参考资料", []string{"txt", "md", "markdown"}, func(path string) {
		data, err := readFileWithin(path, maxImportTextBytes, "本地资料")
		if err != nil {
			a.Error(err.Error())
			return
		}
		decoded, err := models.DecodeTextFile(data)
		if err != nil {
			a.Error("解码本地资料失败：" + err.Error())
			return
		}
		text := strings.TrimSpace(decoded)
		if text == "" {
			a.Toast("所选文件为空")
			return
		}
		name := filepath.Base(path)
		doc := models.LocalSourceDocument{
			ID:                   models.NewID(),
			Name:                 name,
			MediaType:            "text/plain",
			Content:              text,
			EnabledForPrompt:     true,
			SendWholeSource:      true,
			PromptStartCodePoint: -1,
			PromptEndCodePoint:   -1,
			ImportedAt:           models.Now().UnixMilli(),
		}
		s.Payload.LocalSourceDocuments = append(s.Payload.LocalSourceDocuments, doc)
		s.scheduleSave(a)
		a.Toast("已挂载本地资料：" + name)
		a.Invalidate()
	})
}

func (a *App) worldEmptyState(c *ui.Context, glyph *ui.SVG, title, subtitle, actionLabel string, onAction func()) {
	cardMaterial(c).FillWidth().Children(func() {
		emptyState(c, glyph, title, subtitle, actionLabel, onAction)
	})
}
