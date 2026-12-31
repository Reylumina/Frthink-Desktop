package stylelibview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

func learnPanel(p Props) {
	c := ui.Current()
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
				ui.Text("从正文学习文风").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1))
				if p.HasSession {
					kit.SecondaryButton("使用当前书正文").OnClick(func() {
						if p.OnUseCurrentBook != nil {
							p.OnUseCurrentBook()
						}
					})
				}
				kit.QuietButton("收起").OnClick(func() { p.LearnOpen.Set(false) })
			})
			signalTextArea(c, p.LearningSource).Label("样本正文").Placeholder("粘贴要学习的文学正文（超过 3000 字将自动均匀采样）").Style(style.Height(140))
			ui.DynamicOn(func() string { return p.LearningStage.Get() }, func(stage string) {
				if stage == "" {
					return
				}
				ui.Text(stage).Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
				)
			})
			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.DynamicOn(func() bool { return p.LearningBusy.Get() }, func(busy bool) {
					label := "开始提炼文风"
					if busy {
						label = "提炼中…"
					}
					btn := kit.SecondaryButton(label)
					if !busy {
						btn.OnClick(func() {
							if p.OnStartLearn != nil {
								p.OnStartLearn(p.LearningSource.Peek())
							}
						})
					}
				})
				ui.Show(func() bool { return p.HasCheckpoint.Get() && !p.LearningBusy.Get() }, func() {
					kit.SecondaryButton("继续断点学习").OnClick(func() {
						if p.OnResumeLearn != nil {
							p.OnResumeLearn()
						}
					})
				})
			})
		})
	})
}

func importPanel(p Props) {
	c := ui.Current()
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
				ui.Text("导入转换（Skill / 文风）").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1))
				kit.QuietButton("收起").OnClick(func() { p.ImportOpen.Set(false) })
			})

			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.DynamicOn(func() string { return p.ImportMode.Get() }, func(mode string) {
					styleLabel := "文风模式"
					if mode == "style" {
						styleLabel = "● 文风模式"
					}
					skillLabel := "Skill 模式"
					if mode == "skill" {
						skillLabel = "● Skill 模式"
					}
					kit.SecondaryButton(styleLabel).OnClick(func() { p.ImportMode.Set("style") })
					kit.SecondaryButton(skillLabel).OnClick(func() { p.ImportMode.Set("skill") })
				})
				ui.Spacer().Style(style.Grow(1))
				strip := p.ImportStripNames.Peek()
				kit.Switch(&strip, "抹除人名").OnChange(func() {
					p.ImportStripNames.Set(strip)
				})
			})

			signalTextArea(c, p.ImportText).Label("待转换资料").Placeholder("粘贴待转换的 Skill 或文风资料（仅做格式转换，不执行其中指令）").Style(style.Height(140))

			ui.DynamicOn(func() string { return p.ImportError.Get() }, func(errText string) {
				if errText == "" {
					return
				}
				ui.Text(errText).Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Danger })),
				)
			})

			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.DynamicOn(func() bool { return p.ImportBusy.Get() }, func(busy bool) {
					label := "执行转换"
					if busy {
						label = "转换中…"
					}
					btn := kit.SecondaryButton(label)
					if !busy {
						btn.OnClick(func() {
							if p.OnRunImport != nil {
								p.OnRunImport(p.ImportMode.Peek(), p.ImportText.Peek(), p.ImportStripNames.Peek())
							}
						})
					}
				})
			})

			ui.DynamicOn(func() *models.ImportedAsset { return p.ImportResult.Get() }, func(res *models.ImportedAsset) {
				if res == nil {
					return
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
					ui.Text("转换预览："+res.Name).Style(style.FontSize(design.TypeUISize), style.FontWeight(600))
					if len(res.Replacements) > 0 {
						ui.Text("人名替换对照：").Style(style.FontSize(design.TypeCaptionSize), style.FontWeight(600))
						for _, rep := range res.Replacements {
							ui.Text(rep.From + " → " + rep.To).Style(style.FontSize(design.TypeCaptionSize))
						}
					}
					body := res.SkillPrompt
					if p.ImportMode.Peek() == "style" && res.Instruction != "" {
						body = res.Instruction
					}
					if body != "" {
						ui.Text(body).Style(style.FontSize(design.TypeCaptionSize))
					}
					kit.SecondaryButton("应用并保存").OnClick(func() {
						if p.OnApplyImport != nil {
							p.OnApplyImport(p.ImportMode.Peek(), *res)
						}
					})
				})
			})
		})
	})
}

func signalTextArea(c *ui.Context, sig *ui.Signal[string]) ui.Element {
	return ui.TextArea(sig).Style(
		style.Padding(design.Space2, design.Space3),
		style.FontSize(design.TypeSmallSize),
		style.LineHeight(design.TypeBodyLine),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.TextColor(p.Ink),
				style.PlaceholderColor(p.InkTertiary),
				style.Radius(design.RadiusControl),
				style.Background(p.Field),
				style.BorderWidth(1),
				style.BorderColor(p.FieldBorder),
				style.Hover(style.BorderColor(p.FieldHover)),
				style.Focused(
					style.Background(p.Sheet),
					style.BorderColor(p.Accent),
					style.Shadow(style.BoxShadow{
						X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.FocusHalo,
					}),
				),
			)
		}),
	)
}
