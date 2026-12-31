package corpusview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// libraryEditor edits the selected library's name, scope toggle, rules
// and lifetime.
func libraryEditor(p Props, library *models.CorpusLibrary, c *ui.Context) {
	ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.TextInput(&library.Name).Label("名称").Style(style.Grow(1)).OnChange(func() {
			p.Library.Save()
			p.LibraryName.Set(library.Name)
		})
		kit.Checkbox(&library.Enabled, "启用").OnChange(func() {
			p.Library.Save()
		})
		kit.DangerAction("删除语料库").OnClick(func() {
			p.Library.ConfirmDelete("删除「"+library.Name+"」？", func() {
				p.Library.DeleteLibrary(library.ID)
			})
		})
	})
	ui.Column().Style(style.Gap(design.Space1)).Children(func() {
		ui.Text("筛选规则").Style(
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			style.FontSize(design.TypeCaptionSize),
		)
		kit.TextArea(&library.Rules).Placeholder("给句子分类、筛选或改写…").Style(style.Height(90)).OnChange(func() {
			p.Library.Save()
		})
	})
}

// extractPanel runs AI extraction against the selected library.
func extractPanel(p Props, library *models.CorpusLibrary, c *ui.Context) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		ui.Text("AI 语料提取").Style(
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			style.FontSize(design.TypeCaptionSize),
		)
		kit.TextArea(p.ExtractDraft).Style(style.Height(72)).Placeholder(
			"粘贴小说片段或样章，按上方筛选规则由 AI 自动摘录原句…",
		)
		extracting := p.Source.Extracting()
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			if extracting {
				kit.Spinner(kit.SpinnerRing, 16).Label("AI 提取中")
			}
			extractLabel := "AI 提取片段"
			if extracting {
				extractLabel = "提取中…"
			}
			kit.SecondaryButton(extractLabel).Disabled(extracting).OnClick(func() {
				p.Extract.Extract(library.ID, *p.ExtractDraft)
			})
			if extracting {
				kit.QuietButton("停止提取").OnClick(func() {
					p.Extract.StopExtract()
				})
			}
			if p.HasSession {
				kit.QuietButton("从当前书对话提取").Disabled(extracting).OnClick(func() {
					p.Extract.ExtractSession(library.ID)
				})
			}
		})
	})
}
