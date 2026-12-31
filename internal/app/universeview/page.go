// Package universeview renders the shared universe master-detail workspace:
// typed universe entries, the selected entry editor and the shared reference
// library.
package universeview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// SharedSource is one row in the app-wide reference library.
type SharedSource struct {
	ID         string
	Name       string
	Detail     string
	Linked     bool
	Selected   bool
	ShowSwitch bool
}

// Selection is a reactive string selection readable and writable by the view.
type Selection interface {
	ui.Reader[string]
	Set(string)
}

// Props describes everything the shared universe workspace needs from its
// owner.
type Props struct {
	UIFont       string
	Narrow       bool
	ContentWidth float32

	Rev        *ui.Signal[uint64]
	Selected   Selection
	CreateOpen *ui.Signal[bool]

	Entries    func() []models.UniverseEntry
	Entry      func(id string) *models.UniverseEntry
	Enabled    func(entry models.UniverseEntry) bool
	HasSession bool

	SharedSourcesRev *ui.Signal[uint64]
	SharedSources    func() []SharedSource

	OnBack          func()
	OnOpenSkills    func()
	OnOpenCorpus    func()
	OnSelect        func(id string)
	OnNewEntry      func()
	OnNewShared     func()
	OnImportShared  func()
	OnToggle        func(entry models.UniverseEntry, on bool)
	OnSave          func(entry *models.UniverseEntry)
	OnDelete        func(id string)
	OnConfirmDelete func(prompt string, accept func())
	OnChanged       func()
	OnToggleShared  func(id string, on bool)
	OnOpenShared    func(id string)
}

type paneHead struct {
	Title     string
	TitleFunc func() string
	Hint      string
	State     string
	Actions   func()
}

// Render draws the shared universe workspace: an index beside the selected
// entry's editor at wide widths, stacked at narrow widths.
func Render(p Props) {
	p = p.withDefaults()
	selection := p.Selected
	ui.Column().Style(kit.FillAreaStyle).Children(func() {
		header(p)
		shortcutBar(p)
		ui.Dynamic(func() {
			p.Rev.Get()
			entries := p.Entries()
			switch {
			case len(entries) == 0:
				emptyState(p, entries, selection)
			case p.Narrow:
				narrowLayout(p, entries, selection)
			default:
				wideLayout(p, entries, selection)
			}
		})
	})
}

// withDefaults fills the optional signals and callbacks so the page builders
// can assume a complete Props.
func (p Props) withDefaults() Props {
	if p.UIFont == "" {
		p.UIFont = design.FontFamily
	}
	if p.Rev == nil {
		p.Rev = ui.NewSignal[uint64](0)
	}
	if p.Selected == nil {
		p.Selected = ui.NewSignal("")
	}
	if p.CreateOpen == nil {
		p.CreateOpen = ui.NewSignal(false)
	}
	if p.SharedSourcesRev == nil {
		p.SharedSourcesRev = ui.NewSignal[uint64](0)
	}
	if p.Entries == nil {
		p.Entries = func() []models.UniverseEntry { return nil }
	}
	if p.Entry == nil {
		p.Entry = func(string) *models.UniverseEntry { return nil }
	}
	if p.Enabled == nil {
		p.Enabled = func(models.UniverseEntry) bool { return true }
	}
	return p
}

func emptyState(p Props, entries []models.UniverseEntry, selection Selection) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(
			style.Width(p.ContentWidth),
			style.AlignSelf(style.Center),
			style.Padding(design.Space5, 0, design.Space6, 0),
		).Children(func() {
			pane(paneHead{Title: "宇宙资料", Hint: "全局写作用，每本书可以单独启用。"},
				func() { list(p, entries, selection) }).Style(style.Width(style.Fill))
		})
	})
}

func narrowLayout(p Props, entries []models.UniverseEntry, selection Selection) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
		ui.Column().Style(
			style.Width(p.ContentWidth),
			style.AlignSelf(style.Center),
			style.Padding(design.Space4, 0, design.Space6, 0),
			style.Gap(design.Space3),
		).Children(func() {
			card(indexHead(p), func() { list(p, entries, selection) })
			card(editorHead(p, selection), func() {
				ui.Dynamic(func() { editor(p, selection.Get()) })
			})
		})
	})
}

func wideLayout(p Props, entries []models.UniverseEntry, selection Selection) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		ui.Row().Style(
			style.Width(p.ContentWidth),
			style.AlignSelf(style.Center),
			style.Padding(design.Space5, 0, design.Space6, 0),
			style.Gap(design.Space4),
			style.Align(style.Stretch),
		).Children(func() {
			pane(indexHead(p), func() { list(p, entries, selection) }).
				Style(style.Width(286), style.Height(style.Fill))
			pane(editorHead(p, selection), func() {
				ui.Dynamic(func() { editor(p, selection.Get()) })
			}).Style(style.Grow(1), style.Height(style.Fill))
		})
	})
}

func header(p Props) {
	meta := ""
	if !p.Narrow {
		meta = "全局预设、共享世界书与 Skill，跨书共用"
	}
	kit.WorkbenchTopBar(func() {
		kit.WorkbenchHeading(p.UIFont, "宇宙", meta)
		kit.WorkbenchActions(func() {
			kit.QuietButton("返回").OnClick(func() {
				if p.OnBack != nil {
					p.OnBack()
				}
			})
		})
	})
}

func shortcutBar(p Props) {
	if p.OnOpenSkills == nil && p.OnOpenCorpus == nil {
		return
	}
	ui.Row().Style(
		style.Width(p.ContentWidth),
		style.AlignSelf(style.Center),
		style.Padding(design.Space3, 0, 0, 0),
		style.Gap(design.Space2),
		style.Wrap(true),
		style.Align(style.Center),
	).Children(func() {
		if p.OnOpenSkills != nil {
			kit.SecondaryButton("全局预设与 Skill / 文风库").OnClick(p.OnOpenSkills)
		}
		if p.OnOpenCorpus != nil {
			kit.SecondaryButton("语料收集库").OnClick(p.OnOpenCorpus)
		}
	})
}

func card(head paneHead, body func()) {
	pane(head, body).Style(style.Width(style.Fill))
}

func pane(head paneHead, body func()) ui.Element {
	return kit.CardMaterial().Style(style.MinHeight(0), style.Padding(design.Space5)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(design.Space4)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(design.Space1)).Children(func() { paneHeader(head) })
			body()
		})
	})
}

func paneHeader(head paneHead) {
	c := ui.Current()
	if head.Title != "" || head.TitleFunc != nil {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
			title := ui.Text(head.Title)
			if head.TitleFunc != nil {
				title = ui.Text(head.TitleFunc)
			}
			title.Style(
				style.FontSize(design.TypeHeadingSize),
				style.FontWeight(600),
				style.LetterSpacing(-0.2),
				style.MaxLines(1),
				style.NoShrink(true),
			)
			if head.State != "" {
				kit.StatusPill(head.State, kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted }))
			}
			ui.Spacer().Style(style.Grow(1))
			if head.Actions != nil {
				head.Actions()
			}
		})
	}
	if head.Hint != "" {
		ui.Text(head.Hint).Style(
			style.FontSize(design.TypeSmallSize),
			style.MaxLines(1),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
	}
}
