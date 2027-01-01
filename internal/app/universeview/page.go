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

// Source supplies the current universe entries and shared references.
type Source interface {
	Entries() []models.UniverseEntry
	Entry(id string) *models.UniverseEntry
	Enabled(entry models.UniverseEntry) bool
	SharedSources() []SharedSource
}

// NavigationActions handles leaving or opening related workspaces.
type NavigationActions interface {
	Back()
	OpenSkills()
	OpenCorpus()
	OpenShared(id string)
}

// EntryActions handles entry creation, selection, toggle, save and delete.
type EntryActions interface {
	Select(id string)
	NewEntry()
	Toggle(entry models.UniverseEntry, enabled bool)
	Save(entry *models.UniverseEntry)
	Delete(id, title string)
	Refresh()
}

// SharedActions handles shared-reference creation, import and linking.
type SharedActions interface {
	NewShared()
	ImportShared()
	ToggleShared(id string, enabled bool)
}

// Props describes everything the shared universe workspace needs from its owner.
type Props struct {
	UIFont       *ui.Signal[string]
	Narrow       bool
	ContentWidth float32

	Rev        *ui.Signal[uint64]
	Selected   Selection
	CreateOpen *ui.Signal[bool]

	HasSession bool

	SharedSourcesRev *ui.Signal[uint64]

	Source  Source
	Nav     NavigationActions
	Entries EntryActions
	Shared  SharedActions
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
	selection := p.Selected
	ui.Column().Style(kit.FillAreaStyle).Children(func() {
		header(p)
		shortcutBar(p)
		ui.Dynamic(func() {
			p.Rev.Get()
			entries := p.Source.Entries()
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
			kit.QuietButton("返回").OnClick(p.Nav.Back)
		})
	})
}

func shortcutBar(p Props) {
	ui.Row().Style(
		style.Width(p.ContentWidth),
		style.AlignSelf(style.Center),
		style.Padding(design.Space3, 0, 0, 0),
		style.Gap(design.Space2),
		style.Wrap(true),
		style.Align(style.Center),
	).Children(func() {
		kit.SecondaryButton("全局预设与 Skill / 文风库").OnClick(p.Nav.OpenSkills)
		kit.SecondaryButton("语料收集库").OnClick(p.Nav.OpenCorpus)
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
