// Package stylelibview renders the pure-Props Style Library workspace:
// learned style skills list, 8-dimension analysis inspector, learn-from-text
// panel, and skill/style import conversion panel.
package stylelibview

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// Selection is a reactive string selection owned by the caller.
type Selection interface {
	ui.Reader[string]
}

// AnalysisView is the eight-dimension literary analysis shown in the inspector.
type AnalysisView struct {
	Vocabulary      string
	Syntax          string
	Rhythm          string
	Rhetoric        string
	Description     string
	LanguageQuality string
	Tone            string
	Punctuation     string
}

// ExampleView is one editable comparison example in a style draft.
type ExampleView struct {
	Title    string
	Original string
	Styled   string
	Text     string
	Features []string
	Note     string
	Detail   string
}

// SkillView is the controller-owned editable style draft rendered by the view.
type SkillView struct {
	ID            string
	Name          string
	Enabled       bool
	Summary       string
	Tags          string
	Analysis      AnalysisView
	SkillPrompt   string
	AvoidPatterns string
	Examples      []ExampleView
}

// ReplacementView is one anonymized name pair shown in the import preview.
type ReplacementView struct {
	From string
	To   string
}

// ImportPreview is the view-owned projection of a converted import result.
type ImportPreview struct {
	Name         string
	Replacements []ReplacementView
	SkillPrompt  string
	Instruction  string
}

// Import mode values select the conversion target.
const (
	ImportModeStyle = "style"
	ImportModeSkill = "skill"
)

// LibraryActions handles style-library list and detail operations.
type LibraryActions interface {
	Select(id string)
	Create()
	Toggle(id string, enabled bool)
	AddExample(id string)
	RemoveExample(id string, index int)
	MountForBook(id string)
	RequestDelete(id string)
	Save()
}

// LearningActions handles learning a style from manuscript text.
type LearningActions interface {
	UseCurrentBook()
	StartLearn(source string)
	ResumeLearn()
}

// ImportActions handles converting and applying imported skill/style assets.
type ImportActions interface {
	RunImport(mode, raw string, stripNames bool)
	ApplyImport()
}

// Props describes everything the style library view needs from its owner.
type Props struct {
	Styles      *ui.Store[[]SkillView]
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
	ImportResult     *ui.Signal[*ImportPreview]
	ImportError      *ui.Signal[string]

	Library  LibraryActions
	Learning LearningActions
	Import   ImportActions
}

// Render draws the style library workspace.
func Render(p Props) {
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
		kit.SecondaryButton("新建空白文风").OnClick(p.Library.Create)
		kit.SecondaryButton("从正文学习文风").OnClick(func() {
			p.LearnOpen.Update(func(open bool) bool { return !open })
		})
		kit.SecondaryButton("导入转换").OnClick(func() {
			p.ImportOpen.Update(func(open bool) bool { return !open })
		})
	})
}

func styleList(p Props) {
	c := ui.Current()
	sel := ui.NewSelector(p.Selected)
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
		ui.ForStore(p.Styles, func(s SkillView) string { return s.ID }, func(item *ui.Store[SkillView]) {
			styleRow(c, p, item, sel)
		})
	})
}

func styleRow(
	c *ui.Context,
	p Props,
	item *ui.Store[SkillView],
	sel *ui.Selector[string],
) {
	id := item.Select(func(s *SkillView) string { return s.ID })
	name := item.Select(func(s *SkillView) string { return styleDisplayName(s.Name) })
	detail := item.Select(func(s *SkillView) string { return styleRowDetail(*s) })
	matches := item.Select(func(s *SkillView) bool {
		return styleMatchesQuery(*s, p.StyleSearch.Get())
	})
	enabled := item.Field(func(s *SkillView) *bool { return &s.Enabled })
	switchLabel := item.Select(func(s *SkillView) string {
		return "启用文风「" + styleDisplayName(s.Name) + "」"
	})
	ui.Show(matches, func() {
		rowStyle := []style.Attr{
			style.Width(style.Fill),
			style.Padding(design.Space2, design.Space2),
			style.Gap(design.Space2),
			style.Align(style.Center),
			style.Radius(design.RadiusControl),
			kit.MotionHover,
			style.Dynamic(func() style.Attr {
				pal := design.For(c.Theme())
				if sel.Is(id.Get()) {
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
			).AccessSelected(func() bool { return sel.Is(id.Get()) }).OnClick(func() {
				p.Library.Select(id.Peek())
			}).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
					ui.Row().Style(style.Gap(design.Space1), style.Align(style.Center)).Children(func() {
						ui.Text(name).Style(style.FontSize(design.TypeUISize), style.FontWeight(600), style.MaxLines(1))
						ui.Show(func() bool { return p.BookStyleID.Get() == id.Get() }, func() {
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
			kit.Switch(enabled, "").Label(switchLabel).OnChange(func() {
				p.Library.Toggle(id.Peek(), enabled.Peek())
			})
		})
	})
}

func styleDisplayName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "未命名文风"
	}
	return name
}

func styleRowDetail(skill SkillView) string {
	detail := textutil.Preview(skill.Summary, 48)
	if detail == "" {
		detail = textutil.Preview(skill.SkillPrompt, 48)
	}
	if detail == "" {
		return "未填写说明"
	}
	return detail
}

func styleDetail(p Props) {
	c := ui.Current()
	ui.DynamicOn(func() string { return p.Selected.Get() }, func(selectedID string) {
		if selectedID == "" {
			styleDetailEmpty(c)
			return
		}
		skill := p.Styles.Field(func(list *[]SkillView) *SkillView {
			idx := slices.IndexFunc(*list, func(s SkillView) bool { return s.ID == selectedID })
			if idx < 0 {
				return nil
			}
			return &(*list)[idx]
		})
		exists := skill.Select(func(s *SkillView) bool { return s.ID == selectedID })
		ui.Show(exists, func() {
			styleDetailEditor(c, p, selectedID, skill)
		}, func() {
			styleDetailEmpty(c)
		})
	})
}

func styleDetailEmpty(c *ui.Context) {
	ui.Column().Style(style.Padding(design.Space8), style.Gap(design.Space2)).Children(func() {
		ui.Text("选择一个文风查看详情").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600))
		ui.Text("也可点击上方「从正文学习文风」或「导入转换」创建新的文风技能。").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
	})
}

func styleDetailEditor(
	c *ui.Context,
	p Props,
	selectedID string,
	skill *ui.Store[SkillView],
) {
	name := skill.Field(func(s *SkillView) *string { return &s.Name })
	summary := skill.Field(func(s *SkillView) *string { return &s.Summary })
	tags := skill.Field(func(s *SkillView) *string { return &s.Tags })
	prompt := skill.Field(func(s *SkillView) *string { return &s.SkillPrompt })
	avoid := skill.Field(func(s *SkillView) *string { return &s.AvoidPatterns })
	examples := skill.Field(func(s *SkillView) *[]ExampleView { return &s.Examples })
	analysis := skill.Select(func(s *SkillView) AnalysisView { return s.Analysis })

	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
		fieldLabel(c, "文风名称")
		kit.TextInput(name).Label("文风名称")

		fieldLabel(c, "摘要")
		kit.TextInput(summary).Label("摘要")

		fieldLabel(c, "标签（逗号或顿号分隔）")
		kit.TextInput(tags).Label("标签")

		ui.DynamicOn(analysis.Get, func(analysis AnalysisView) {
			analysisGrid(c, analysis)
		})

		fieldLabel(c, "可执行文风指导（skillPrompt）")
		kit.TextArea(prompt).
			Label("文风指导").
			Style(style.Height(150))

		fieldLabel(c, "规避表达（每行一条）")
		kit.TextArea(avoid).
			Label("规避表达").
			Style(style.Height(90))

		examplesSection(c, p, selectedID, examples)

		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			if p.HasSession {
				ui.DynamicOn(func() bool { return p.BookStyleID.Get() == selectedID }, func(mounted bool) {
					label := "挂载到当前书"
					if mounted {
						label = "取消当前书挂载"
					}
					kit.SecondaryButton(label).OnClick(func() {
						if mounted {
							p.Library.MountForBook("")
						} else {
							p.Library.MountForBook(selectedID)
						}
					})
				})
			}
			kit.SecondaryButton("保存").OnClick(p.Library.Save)
			kit.DangerAction("删除文风").OnClick(func() {
				p.Library.RequestDelete(selectedID)
			})
		})
	})
}

func analysisGrid(c *ui.Context, a AnalysisView) {
	type analysisItem struct{ label, value string }
	items := slices.DeleteFunc([]analysisItem{
		{"用词", a.Vocabulary},
		{"句式", a.Syntax},
		{"节奏", a.Rhythm},
		{"修辞", a.Rhetoric},
		{"描写", a.Description},
		{"质感", a.LanguageQuality},
		{"基调", a.Tone},
		{"标点", a.Punctuation},
	}, func(it analysisItem) bool {
		return strings.TrimSpace(it.value) == ""
	})
	if len(items) == 0 {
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

func examplesSection(
	c *ui.Context,
	p Props,
	selectedID string,
	examples *ui.Store[[]ExampleView],
) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		fieldLabel(c, "对比范例")
		ui.Spacer().Style(style.Grow(1))
		kit.TextAction("添加范例").OnClick(func() {
			p.Library.AddExample(selectedID)
		})
	})
	ui.DynamicOn(func() int { return len(examples.Get()) }, func(count int) {
		if count == 0 {
			return
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			for idx := range count {
				exampleCard{
					ctx:        c,
					props:      p,
					selectedID: selectedID,
					examples:   examples,
					index:      idx,
				}.render()
			}
		})
	})
}

type exampleCard struct {
	ctx        *ui.Context
	props      Props
	selectedID string
	examples   *ui.Store[[]ExampleView]
	index      int
}

func (card exampleCard) render() {
	example := card.examples.Field(func(list *[]ExampleView) *ExampleView {
		if card.index >= len(*list) {
			return nil
		}
		return &(*list)[card.index]
	})
	title := example.Field(func(e *ExampleView) *string { return &e.Title })
	original := example.Field(func(e *ExampleView) *string { return &e.Original })
	styled := example.Field(func(e *ExampleView) *string { return &e.Styled })
	note := example.Select(func(e *ExampleView) string {
		if e.Detail == "" {
			return ""
		}
		return "特征：" + e.Detail
	})
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Gap(design.Space2),
		style.Radius(design.RadiusControl),
		kit.DeskStyle(card.ctx, func(pal design.Palette) style.Attr {
			return style.Of(style.Background(pal.Sheet), style.BorderWidth(1), style.BorderColor(pal.Rule))
		}),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.TextInput(title).
				Label("范例标题").
				Placeholder("范例标题").
				Style(style.Grow(1))
			kit.DangerAction("删除").OnClick(func() {
				card.props.Library.RemoveExample(card.selectedID, card.index)
			})
		})
		kit.TextArea(original).
			Label("原句（可选）").
			Placeholder("原句（可选）").
			Style(style.Height(56))
		kit.TextArea(styled).
			Label("改写范例").
			Placeholder("目标文风改写范例").
			Style(style.Height(64))
		ui.DynamicOn(note.Get, func(text string) {
			if text == "" {
				return
			}
			ui.Text(text).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(card.ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
		})
	})
}

func styleMatchesQuery(s SkillView, raw string) bool {
	q := strings.ToLower(strings.TrimSpace(raw))
	if q == "" {
		return true
	}
	return strings.Contains(strings.ToLower(s.Name), q) ||
		strings.Contains(strings.ToLower(s.Summary), q) ||
		strings.Contains(strings.ToLower(s.Tags), q)
}

func fieldLabel(c *ui.Context, text string) {
	ui.Text(text).Style(
		style.FontSize(design.TypeCaptionSize),
		style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
	)
}
