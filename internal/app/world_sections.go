package app

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// The world pages are forms, so their problem is the opposite of the narrative page: a
// column of labeled boxes with hairline rules between them reads as one wall. Each group
// of fields that answers one question gets its own card, and the card carries the heading
// worldSectionHead renders a world section header.

func (c *worldController) worldSetting(s *Session) {
	world := &s.Payload.World
	wide := !isNarrow() && c.app.pageWidth() >= 820
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(fillScrollStyle).Children(func() {
		ui.Column().Style(
			style.Padding(Space4, 0, Space6, 0),
			style.Gap(Space4),
			style.Width(c.app.contentWidth()),
			style.AlignSelf(style.Center),
		).Children(func() {
			c.worldSettingSyncCard(s, wide)
			c.worldSettingSourcesCard(s)
			if !c.worldOverviewExpanded {
				return
			}
			c.worldSettingOverview(s, world, wide)
		})
	})
}

func (c *worldController) worldStyle(s *Session) {
	ctx := ui.Current()
	world := &s.Payload.World
	wide := !isNarrow() && c.app.pageWidth() >= 820
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(fillScrollStyle).Children(func() {
		ui.Column().Style(
			style.Padding(Space4, 0, Space6, 0),
			style.Gap(Space4),
			style.Width(c.app.contentWidth()),
			style.AlignSelf(style.Center),
		).Children(func() {
			ui.Dynamic(func() {
				c.app.rules.revSignal().Get()
				moduleCard(moduleHead{Title: "长期规则", Hint: "可由近期对话归纳更新。", Actions: func() {
					if c.app.rules.task.Active() {
						textAction("停止").OnClick(func() {
							c.app.rules.stopUpdate()
						})
					} else {
						textAction("从最近对话归纳规则").OnClick(func() {
							c.app.rules.startUpdate(s, nil, false)
						})
					}
				}}, func() {
					c.worldAreaField(s, "长期规则", &world.LongTermRules, 180, false)
					if status := c.app.rules.status; status != "" {
						ui.Text(status).Style(
							style.FontSize(TypeCaptionSize),
							style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
							style.MaxLines(2),
						)
					}
				})
			})
			if wide {
				ui.Row().Style(style.Width(style.Fill), style.Gap(Space4), style.Align(style.Stretch)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						c.worldAreaCard(s, moduleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, &world.StyleTemplate, 180)
					})
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						c.worldAreaCard(s, moduleHead{Title: "文风笔记", Hint: "可从正文提炼更新。", Actions: func() {
							ui.Show(func() bool {
								return !c.worldTaskActiveSig.Get()
							}, func() {
								textAction("从正文提炼").OnClick(func() {
									c.startWorldRefresh(s)
								})
							})
						}}, &world.StyleNotes, 180)
					})
				})
				return
			}
			c.worldAreaCard(s, moduleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, &world.StyleTemplate, 180)
			c.worldAreaCard(s, moduleHead{Title: "文风笔记", Hint: "可从正文提炼更新。", Actions: func() {
				ui.Show(func() bool {
					return !c.worldTaskActiveSig.Get()
				}, func() {
					textAction("从正文提炼").OnClick(func() {
						c.startWorldRefresh(s)
					})
				})
			}}, &world.StyleNotes, 140)
		})
	})
}

// worldAreaCard renders a single text field inside its own card.
// above the box is the card's title, so the box needs no second copy of the same words;
// the field keeps the title as its accessible name.
func (c *worldController) worldAreaCard(s *Session, head moduleHead, value *string, height float32) {
	moduleCard(head, func() {
		c.worldAreaField(s, head.Title, value, height, false)
	})
}

type worldIndexRowProps struct {
	ctx      *ui.Context
	name     string
	detail   string
	selected func() bool
}

// worldIndexRow is one line of a world index: a bold name, one muted summary, and the
// selected or hovered fill that marks where the detail pane is pointing. It is a button
// rather than a clickable Column, so the row takes keyboard focus and Enter selects it
// as the pointer does; inside MyGo's List a plain Row is only a list item and the arrow
// keys have no selection to move.
func worldIndexRow(props worldIndexRowProps) ui.Element {
	c, name, detail, selected := props.ctx, props.name, props.detail, props.selected
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Padding(Space2, Space3),
		style.Radius(RadiusControl),
		style.BorderWidth(1),
		style.BorderColor(style.Transparent),
		motionPress,
		style.Dynamic(func() style.Attr {
			p := deskPalette(c.Theme())
			attrs := style.Of(
				style.Hover(style.Background(p.Hover)),
				style.Pressed(style.Background(p.Pressed), style.Scale(0.985)),
			)
			if selected() {
				return style.Of(
					attrs,
					style.Background(p.Accent.Alpha(0.10)),
					style.BorderColor(p.Accent.Alpha(0.28)),
				)
			}
			return attrs
		}),
	}
	row := clickableBase().Label(name).Style(rowStyle...).FocusRing(false).AccessSelected(selected)
	row.Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Gap(func() float32 {
				if selected() {
					return Space2
				}
				return 0
			}),
		).Children(func() {
			ui.Box().Style(
				style.Height(22),
				style.Radius(RadiusPill),
				style.Width(func() float32 {
					if selected() {
						return 3
					}
					return 0
				}),
				style.Background(func() style.Color {
					if selected() {
						return deskPalette(c.Theme()).Accent
					}
					return style.Transparent
				}),
			)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space1)).Children(func() {
				ui.Text(name).Style(
					style.FontSize(TypeUISize),
					style.FontWeight(func() style.Weight {
						if selected() {
							return style.Weight(600)
						}
						return style.Weight(500)
					}),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				)
				ui.Text(detail).Style(
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					style.FontSize(TypeCaptionSize),
					style.MaxLines(1),
				)
			})
		})
	})
	return row
}

type worldIndexPaneProps struct {
	title             string
	hint              string
	actions           func()
	querySig          *ui.Signal[string]
	searchPlaceholder string
	items             func(string) []int
	key               func(int) string
	label             func(int) string
	row               func(int)
	create            func()
}

// worldIndexPane is the index column every world page shares: one card, one virtualized
// list, and the create control pinned under it.
func (c *worldController) worldIndexPane(props worldIndexPaneProps) {
	pane := modulePane(moduleHead{Title: props.title, Hint: props.hint}, func() {
		// Actions sit on their own row under the hint: beside the title they
		// squeeze it into a vertical stack of single characters.
		if props.actions != nil {
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space3), style.Align(style.Center)).Children(props.actions)
		}
		if props.querySig != nil {
			kit.SearchField(props.querySig, props.searchPlaceholder).Style(style.Width(style.Fill))
		}
		props.create()
		divider()
		list := func(queryText string) {
			ui.Dynamic(func() {
				c.worldIndexSignal().Get()
				ui.List(props.items(queryText), props.key, func(item int, _ ui.ListRow) {
					props.row(item)
				}).RowLabel(func(item int) string { return props.label(item) }).Scrollbars(false).Style(style.Padding(Space1, 0, Space2, 0), style.Grow(1), style.MinHeight(0))
			})
		}
		if props.querySig == nil {
			list("")
			return
		}
		ui.Dynamic(func() {
			list(props.querySig.Get())
		})
	})
	if isNarrow() || c.app.pageWidth() < 760 {
		pane.Style(style.Width(style.Fill), style.Height(260))
	} else {
		pane.Style(style.Width(c.app.indexWidth()), style.Height(style.Fill), style.MinHeight(0))
	}
}

type worldCreateRowProps struct {
	draft       *string
	placeholder string
	action      string
	fallback    string
	onCreate    func(name string)
}

// worldCreateRow ends an index pane with a name input and create button.
func (c *worldController) worldCreateRow(props worldCreateRowProps) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		kit.CompactTextInput(props.draft).Placeholder(props.placeholder).Style(style.Grow(1))
		quietButton(props.action).OnClick(func() {
			name := strings.TrimSpace(*props.draft)
			if name == "" {
				name = props.fallback
			}
			props.onCreate(name)
			*props.draft = ""
			c.invalidateWorld()
		})
	})
}

func (c *worldController) worldArea(s *Session, label string, value *string, height float32) {
	c.worldAreaField(s, label, value, height, true)
}

// worldAreaField is the textarea with an optional visible label. A field whose card
// already states the same words shows only the well; the label still names the control
// for assistive technology.
func (c *worldController) worldAreaField(s *Session, label string, value *string, height float32, showLabel bool) {
	ctx := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
		if showLabel {
			ui.Text(label).Style(
				style.FontSize(TypeSmallSize),
				style.LineHeight(TypeSmallLine),
				style.FontWeight(500),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
		}
		field := kit.TextArea(value).Label(label).Placeholder("输入"+label+"…").Style(style.Height(height), style.Overflow(style.Clip))
		field.OnChange(func() {
			s.scheduleSave(c.app)
		})
	})
}

func (c *worldController) importLocalSource(s *Session) {
	c.app.fileDialog.showOpenFile("导入本地参考资料", []string{"txt", "md", "markdown"}, func(path string) {
		data, err := readFileWithin(path, maxImportTextBytes, "本地资料")
		if err != nil {
			c.app.Error(err.Error())
			return
		}
		decoded, err := models.DecodeTextFile(data)
		if err != nil {
			c.app.Error("解码本地资料失败：" + err.Error())
			return
		}
		text := strings.TrimSpace(decoded)
		if text == "" {
			c.app.Toast("所选文件为空")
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
		s.scheduleSave(c.app)
		c.app.Toast("已挂载本地资料：" + name)
		c.invalidateWorld()
	})
}

func (c *worldController) worldEmptyState(glyph *ui.SVG, title, subtitle, actionLabel string, onAction func()) {
	cardMaterial().Style(style.Width(style.Fill)).Children(func() {
		emptyState(glyph, title, subtitle, actionLabel, onAction)
	})
}
