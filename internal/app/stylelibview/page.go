// Package stylelibview renders the pure-Props Style Library workspace:
// learned style skills list, 8-dimension analysis inspector, learn-from-text
// panel, and skill/style import conversion panel.
package stylelibview

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// Selection is a reactive string selection readable and writable by the view.
type Selection interface {
	ui.Reader[string]
	Set(string)
}

// Props describes everything the style library view needs from its owner.
type Props struct {
	Styles      *ui.Store[[]models.StyleSkill]
	Selected    Selection
	StyleSearch *ui.Signal[string]
	BookStyleID *ui.Signal[string]
	HasSession  bool
	Narrow      bool

	LearnOpen      *ui.Signal[bool]
	LearningBusy   *ui.Signal[bool]
	LearningStage  *ui.Signal[string]
	LearningSource *ui.Signal[string]
	HasCheckpoint  *ui.Signal[bool]

	ImportOpen       *ui.Signal[bool]
	ImportMode       *ui.Signal[string]
	ImportText       *ui.Signal[string]
	ImportStripNames *ui.Signal[bool]
	ImportBusy       *ui.Signal[bool]
	ImportResult     *ui.Signal[*models.ImportedAsset]
	ImportError      *ui.Signal[string]

	OnSelect         func(id string)
	OnCreate         func()
	OnToggle         func(id string, enabled bool)
	OnMountForBook   func(id string)
	OnDelete         func(id string)
	OnConfirmDelete  func(prompt string, accept func())
	OnSave           func() bool
	OnStartLearn     func(source string)
	OnResumeLearn    func()
	OnUseCurrentBook func()
	OnRunImport      func(mode, raw string, stripNames bool)
	OnApplyImport    func(mode string, asset models.ImportedAsset)
	OnToast          func(text string)
}

func (p Props) withDefaults() Props {
	if p.Styles == nil {
		p.Styles = ui.NewStore([]models.StyleSkill{})
	}
	if p.Selected == nil {
		p.Selected = ui.NewSignal("")
	}
	if p.StyleSearch == nil {
		p.StyleSearch = ui.NewSignal("")
	}
	if p.BookStyleID == nil {
		p.BookStyleID = ui.NewSignal("")
	}
	if p.LearnOpen == nil {
		p.LearnOpen = ui.NewSignal(false)
	}
	if p.LearningBusy == nil {
		p.LearningBusy = ui.NewSignal(false)
	}
	if p.LearningStage == nil {
		p.LearningStage = ui.NewSignal("")
	}
	if p.LearningSource == nil {
		p.LearningSource = ui.NewSignal("")
	}
	if p.HasCheckpoint == nil {
		p.HasCheckpoint = ui.NewSignal(false)
	}
	if p.ImportOpen == nil {
		p.ImportOpen = ui.NewSignal(false)
	}
	if p.ImportMode == nil {
		p.ImportMode = ui.NewSignal("style")
	}
	if p.ImportText == nil {
		p.ImportText = ui.NewSignal("")
	}
	if p.ImportStripNames == nil {
		p.ImportStripNames = ui.NewSignal(true)
	}
	if p.ImportBusy == nil {
		p.ImportBusy = ui.NewSignal(false)
	}
	if p.ImportResult == nil {
		p.ImportResult = ui.NewSignal[*models.ImportedAsset](nil)
	}
	if p.ImportError == nil {
		p.ImportError = ui.NewSignal("")
	}
	return p
}

// Render draws the style library workspace.
func Render(p Props) {
	p = p.withDefaults()
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space4)).Children(func() {
		toolbar(p)
		ui.Show(func() bool { return p.LearnOpen.Get() }, func() {
			learnPanel(p)
		})
		ui.Show(func() bool { return p.ImportOpen.Get() }, func() {
			importPanel(p)
		})
		if p.Narrow {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space4)).Children(func() {
				kit.CardMaterial().Style(style.Padding(design.Space4)).Children(func() {
					styleList(p)
				})
				kit.CardMaterial().Style(style.Padding(design.Space4)).Children(func() {
					styleDetail(p)
				})
			})
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(design.Space4)).Children(func() {
			kit.CardMaterial().Style(style.Width(286), style.Padding(design.Space5), style.Overflow(style.Clip)).Children(func() {
				styleList(p)
			})
			kit.CardMaterial().Style(style.Grow(1), style.Padding(design.Space5), style.Gap(design.Space4), style.Overflow(style.Clip)).Children(func() {
				styleDetail(p)
			})
		})
	})
}

func toolbar(p Props) {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text("文风库").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600))
		ui.Spacer().Style(style.Grow(1))
		ui.Show(func() bool { return p.HasCheckpoint.Get() }, func() {
			kit.StatusPill("有未完成断点", kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Accent }))
		})
		kit.SecondaryButton("新建空白文风").OnClick(func() {
			if p.OnCreate != nil {
				p.OnCreate()
				return
			}
			s := models.StyleSkill{
				ID:        models.NewID(),
				Name:      "新文风",
				Enabled:   true,
				CreatedAt: models.Now(),
				UpdatedAt: models.Now(),
			}
			p.Styles.Update(func(list *[]models.StyleSkill) { *list = append(*list, s) })
			p.Selected.Set(s.ID)
		})
		kit.SecondaryButton("从正文学习文风").OnClick(func() {
			p.LearnOpen.Set(!p.LearnOpen.Peek())
		})
		kit.SecondaryButton("导入转换").OnClick(func() {
			p.ImportOpen.Set(!p.ImportOpen.Peek())
		})
	})
}

func styleList(p Props) {
	c := ui.Current()
	sel := ui.NewSelector(p.Selected)
	selectID := func(id string) {
		if p.OnSelect != nil {
			p.OnSelect(id)
			return
		}
		p.Selected.Set(id)
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		ui.Text("已收录文风").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
		ui.TextInput(p.StyleSearch).Label("筛选文风").Placeholder("搜索名称、摘要或标签…").Style(
			style.Width(style.Fill),
			style.FontSize(design.TypeCaptionSize),
		)
		ui.Show(func() bool { return len(p.Styles.Get()) == 0 }, func() {
			ui.Text("还没有文风条目，可从正文学习或导入转换。").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
		})
		ui.ForStore(p.Styles, func(s models.StyleSkill) string { return s.ID }, func(item *ui.Store[models.StyleSkill]) {
			snap := item.Peek()
			ui.Show(func() bool {
				return styleMatchesQuery(item.Get(), p.StyleSearch.Get())
			}, func() {
				enabled := item.Field(func(s *models.StyleSkill) *bool { return &s.Enabled })
				name := strings.TrimSpace(snap.Name)
				if name == "" {
					name = "未命名文风"
				}
				detail := textutil.Preview(snap.Summary, 48)
				if detail == "" {
					detail = textutil.Preview(snap.SkillPrompt, 48)
				}
				if detail == "" {
					detail = "未填写说明"
				}
				rowStyle := []style.Attr{
					style.Width(style.Fill),
					style.Padding(design.Space2, design.Space2),
					style.Gap(design.Space2),
					style.Align(style.Center),
					style.Radius(design.RadiusControl),
					kit.MotionHover,
					style.Dynamic(func() style.Attr {
						pal := design.For(c.Theme())
						if sel.Is(snap.ID) {
							return style.Background(pal.Selected)
						}
						return style.Hover(style.Background(pal.Hover))
					}),
				}
				ui.Row().Style(rowStyle...).Children(func() {
					kit.Clickable().Label(name).Style(
						style.Grow(1),
						style.MinWidth(0),
						style.Padding(0),
						style.Radius(design.RadiusTight),
					).AccessSelected(func() bool { return sel.Is(snap.ID) }).OnClick(func() {
						selectID(snap.ID)
					}).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
							ui.Row().Style(style.Gap(design.Space1), style.Align(style.Center)).Children(func() {
								ui.Text(name).Style(style.FontSize(design.TypeUISize), style.FontWeight(600), style.MaxLines(1))
								ui.Show(func() bool { return p.BookStyleID.Get() == snap.ID }, func() {
									kit.StatusPill("当前书", kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Accent }))
								})
							})
							ui.Text(detail).Style(
								style.FontSize(design.TypeCaptionSize),
								style.MaxLines(1),
								style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
							)
						})
					})
					sw := kit.Switch(enabled, "启用文风「"+name+"」")
					sw.OnChange(func() {
						if p.OnToggle != nil {
							p.OnToggle(snap.ID, enabled.Peek())
						}
					})
				})
			})
		})
	})
}

func styleDetail(p Props) {
	c := ui.Current()
	ui.DynamicOn(func() string { return p.Selected.Get() }, func(selectedID string) {
		list := p.Styles.Peek()
		idx := slices.IndexFunc(list, func(s models.StyleSkill) bool { return s.ID == selectedID })
		if idx < 0 {
			ui.Column().Style(style.Padding(design.Space8), style.Gap(design.Space2)).Children(func() {
				ui.Text("选择一个文风查看详情").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600))
				ui.Text("也可点击上方「从正文学习文风」或「导入转换」创建新的文风技能。").Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
				)
			})
			return
		}
		skill := list[idx]
		name := skill.Name
		summary := skill.Summary
		tags := strings.Join(skill.Tags, "、")
		prompt := skill.SkillPrompt
		avoid := strings.Join(skill.AvoidPatterns, "\n")

		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
			fieldLabel(c, "文风名称")
			kit.TextInput(&name).Label("文风名称").OnChange(func() {
				updateStyle(p.Styles, skill.ID, func(s *models.StyleSkill) { s.Name = name })
			})

			fieldLabel(c, "摘要")
			kit.TextInput(&summary).Label("摘要").OnChange(func() {
				updateStyle(p.Styles, skill.ID, func(s *models.StyleSkill) { s.Summary = summary })
			})

			fieldLabel(c, "标签（逗号或顿号分隔）")
			kit.TextInput(&tags).Label("标签").OnChange(func() {
				updateStyle(p.Styles, skill.ID, func(s *models.StyleSkill) { s.Tags = splitList(tags) })
			})

			analysisGrid(c, skill.Analysis)

			fieldLabel(c, "可执行文风指导（skillPrompt）")
			kit.TextArea(&prompt).Label("文风指导").Style(style.Height(150)).OnChange(func() {
				updateStyle(p.Styles, skill.ID, func(s *models.StyleSkill) { s.SkillPrompt = prompt })
			})

			fieldLabel(c, "规避表达（每行一条）")
			kit.TextArea(&avoid).Label("规避表达").Style(style.Height(90)).OnChange(func() {
				updateStyle(p.Styles, skill.ID, func(s *models.StyleSkill) { s.AvoidPatterns = splitLines(avoid) })
			})

			examplesSection(c, p, skill)

			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				if p.HasSession {
					ui.DynamicOn(func() bool { return p.BookStyleID.Get() == skill.ID }, func(mounted bool) {
						label := "挂载到当前书"
						if mounted {
							label = "取消当前书挂载"
						}
						kit.SecondaryButton(label).OnClick(func() {
							if p.OnMountForBook != nil {
								if mounted {
									p.OnMountForBook("")
								} else {
									p.OnMountForBook(skill.ID)
								}
							}
						})
					})
				}
				kit.SecondaryButton("保存").OnClick(func() {
					if p.OnSave != nil && p.OnSave() && p.OnToast != nil {
						p.OnToast("已保存文风")
					}
				})
				kit.DangerAction("删除文风").OnClick(func() {
					accept := func() {
						if p.OnDelete != nil {
							p.OnDelete(skill.ID)
						}
					}
					if p.OnConfirmDelete != nil {
						p.OnConfirmDelete(deletePrompt(skill.Name), accept)
					} else {
						accept()
					}
				})
			})
		})
	})
}

func analysisGrid(c *ui.Context, a models.StyleAnalysis) {
	items := []struct{ label, value string }{
		{"用词", a.Vocabulary},
		{"句式", a.Syntax},
		{"节奏", a.Rhythm},
		{"修辞", a.Rhetoric},
		{"描写", a.Description},
		{"质感", a.LanguageQuality},
		{"基调", a.Tone},
		{"标点", a.Punctuation},
	}
	hasAny := false
	for _, it := range items {
		if strings.TrimSpace(it.value) != "" {
			hasAny = true
			break
		}
	}
	if !hasAny {
		return
	}
	fieldLabel(c, "八维文学品读")
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Gap(design.Space1),
		style.Radius(design.RadiusControl),
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			return style.Of(style.Background(pal.Sheet), style.BorderWidth(1), style.BorderColor(pal.Rule))
		}),
	).Children(func() {
		for _, it := range items {
			if strings.TrimSpace(it.value) == "" {
				continue
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				ui.Text(it.label).Style(
					style.Width(48),
					style.FontSize(design.TypeCaptionSize),
					style.FontWeight(600),
					style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
				)
				ui.Text(it.value).Style(style.FontSize(design.TypeCaptionSize), style.Grow(1))
			})
		}
	})
}

func examplesSection(c *ui.Context, p Props, skill models.StyleSkill) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		fieldLabel(c, "对比范例")
		ui.Spacer().Style(style.Grow(1))
		kit.TextAction("添加范例").OnClick(func() {
			updateStyle(p.Styles, skill.ID, func(s *models.StyleSkill) {
				s.Examples = append(s.Examples, models.StyleExample{Title: "新范例"})
			})
			p.Selected.Set(skill.ID)
		})
	})
	if len(skill.Examples) == 0 {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		for i, ex := range skill.Examples {
			idx := i
			title := ex.Title
			orig := ex.Original
			styled := ex.Styled
			if styled == "" {
				styled = ex.EffectiveText()
			}
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(design.Space3),
				style.Gap(design.Space2),
				style.Radius(design.RadiusControl),
				kit.DeskStyle(c, func(pal design.Palette) style.Attr {
					return style.Of(style.Background(pal.Sheet), style.BorderWidth(1), style.BorderColor(pal.Rule))
				}),
			).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
					kit.TextInput(&title).Label("范例标题").Placeholder("范例标题").Style(style.Grow(1)).OnChange(func() {
						updateStyle(p.Styles, skill.ID, func(s *models.StyleSkill) {
							if idx < len(s.Examples) {
								s.Examples[idx].Title = title
							}
						})
					})
					kit.DangerAction("删除").OnClick(func() {
						updateStyle(p.Styles, skill.ID, func(s *models.StyleSkill) {
							if idx < len(s.Examples) {
								s.Examples = slices.Delete(s.Examples, idx, idx+1)
							}
						})
					})
				})
				kit.TextArea(&orig).Label("原句（可选）").Placeholder("原句（可选）").Style(style.Height(56)).OnChange(func() {
					updateStyle(p.Styles, skill.ID, func(s *models.StyleSkill) {
						if idx < len(s.Examples) {
							s.Examples[idx].Original = orig
						}
					})
				})
				kit.TextArea(&styled).Label("改写范例").Placeholder("目标文风改写范例").Style(style.Height(64)).OnChange(func() {
					updateStyle(p.Styles, skill.ID, func(s *models.StyleSkill) {
						if idx < len(s.Examples) {
							s.Examples[idx].Styled = styled
						}
					})
				})
				if note := ex.EffectiveNote(); note != "" {
					ui.Text("特征："+note).Style(
						style.FontSize(design.TypeCaptionSize),
						style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
					)
				}
			})
		}
	})
}

func styleMatchesQuery(s models.StyleSkill, raw string) bool {
	q := strings.ToLower(strings.TrimSpace(raw))
	if q == "" {
		return true
	}
	if strings.Contains(strings.ToLower(s.Name), q) || strings.Contains(strings.ToLower(s.Summary), q) {
		return true
	}
	for _, tag := range s.Tags {
		if strings.Contains(strings.ToLower(tag), q) {
			return true
		}
	}
	return false
}

func fieldLabel(c *ui.Context, text string) {
	ui.Text(text).Style(
		style.FontSize(design.TypeCaptionSize),
		style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
	)
}

func updateStyle(store *ui.Store[[]models.StyleSkill], id string, fn func(*models.StyleSkill)) {
	store.Update(func(list *[]models.StyleSkill) {
		for i := range *list {
			if (*list)[i].ID == id {
				fn(&(*list)[i])
				(*list)[i].UpdatedAt = models.Now()
				return
			}
		}
	})
}

func splitList(raw string) []string {
	var out []string
	for part := range strings.FieldsFuncSeq(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == '、'
	}) {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func splitLines(raw string) []string {
	var out []string
	for line := range strings.Lines(raw) {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func deletePrompt(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "删除这个文风？"
	}
	return "删除「" + name + "」？"
}
