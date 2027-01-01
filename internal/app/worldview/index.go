package worldview

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// IndexRowProps configures one row inside an entity index list.
type IndexRowProps struct {
	Ctx      *ui.Context
	Name     string
	Detail   string
	Selected *ui.Selector[int]
	Index    int
}

// IndexEntry is one projected row of a world entity index.
type IndexEntry struct {
	Index  int
	ID     string
	Name   string
	Detail string
}

// IndexRow renders one line of a world entity index: a bold name, one muted
// summary, and the selected or hovered fill marking where the detail pane is
// pointing. It is a button so keyboard focus and Enter select it like clicks.
func IndexRow(props IndexRowProps) ui.Element {
	view := indexRowView{
		ctx:      props.Ctx,
		name:     props.Name,
		detail:   props.Detail,
		selected: props.Selected,
		index:    props.Index,
	}
	row := kit.Clickable().Label(view.name).Style(view.styles()...).FocusRing(false).AccessSelected(view.isSelected)
	row.Children(view.renderBody)
	return row
}

type indexRowView struct {
	ctx      *ui.Context
	name     string
	detail   string
	selected *ui.Selector[int]
	index    int
}

func (v indexRowView) isSelected() bool {
	return v.selected != nil && v.selected.Is(v.index)
}

func (v indexRowView) styles() []style.Attr {
	return []style.Attr{
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusControl),
		style.BorderWidth(1),
		style.BorderColor(style.Transparent),
		kit.MotionPress,
		style.Dynamic(func() style.Attr {
			p := design.For(v.ctx.Theme())
			attrs := style.Of(
				style.Hover(style.Background(p.Hover)),
				style.Pressed(style.Background(p.Pressed), style.Scale(0.985)),
			)
			if v.isSelected() {
				return style.Of(
					attrs,
					style.Background(p.Accent.Alpha(0.10)),
					style.BorderColor(p.Accent.Alpha(0.28)),
				)
			}
			return attrs
		}),
	}
}

func (v indexRowView) renderBody() {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(func() float32 {
			if v.isSelected() {
				return design.Space2
			}
			return 0
		}),
	).Children(func() {
		v.renderLeadBar()
		v.renderTextBlock()
	})
}

func (v indexRowView) renderLeadBar() {
	ui.Box().Style(
		style.Height(22),
		style.Radius(design.RadiusPill),
		style.Width(func() float32 {
			if v.isSelected() {
				return 3
			}
			return 0
		}),
		style.Background(func() style.Color {
			if v.isSelected() {
				return design.For(v.ctx.Theme()).Accent
			}
			return style.Transparent
		}),
	)
}

func (v indexRowView) renderTextBlock() {
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
		ui.Text(v.name).Style(
			style.FontSize(design.TypeUISize),
			style.FontWeight(func() style.Weight {
				if v.isSelected() {
					return style.Weight(600)
				}
				return style.Weight(500)
			}),
			style.TextColor(kit.DeskColor(v.ctx, func(p design.Palette) style.Color { return p.Ink })),
		)
		ui.Text(v.detail).Style(
			style.TextColor(kit.DeskColor(v.ctx, func(p design.Palette) style.Color { return p.InkMuted })),
			style.FontSize(design.TypeCaptionSize),
			style.MaxLines(1),
		)
	})
}

// CreateRowProps configures the inline create input and action button.
type CreateRowProps struct {
	Draft       *string
	Placeholder string
	Action      string
	Fallback    string
	Actions     CreateEntityActions
}

// CreateRow renders the name input and create button inside an index pane.
func CreateRow(props CreateRowProps) {
	draft := props.Draft
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.CompactTextInput(draft).Placeholder(props.Placeholder).Style(style.Grow(1))
		kit.QuietButton(props.Action).OnClick(func() {
			name := strings.TrimSpace(*draft)
			if name == "" {
				name = props.Fallback
			}
			props.Actions.CreateEntity(name)
			*draft = ""
		})
	})
}

// IndexPaneProps configures the reusable world entity index column.
type IndexPaneProps struct {
	Title             string
	Hint              string
	Actions           EntityIndexActions
	QuerySig          *ui.Signal[string]
	SearchPlaceholder string
	Selected          *ui.Signal[int]
	Entries           *ui.Memo[[]IndexEntry]

	CreateDraft       *string
	CreatePlaceholder string
	CreateAction      string
	CreateFallback    string

	Narrow     bool
	IndexWidth float32
}

// IndexPane renders the shared world entity index: header, optional actions,
// search field, create row, and virtualized ui.Selector-driven list.
func IndexPane(props IndexPaneProps) {
	ctx := ui.Current()
	sel := ui.NewSelector(props.Selected)
	pane := ModulePane(ModuleHead{Title: props.Title, Hint: props.Hint}, func() {
		// Actions sit on their own row under the hint: beside the title they
		// squeeze it into a vertical stack of single characters.
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space3), style.Align(style.Center)).Children(props.Actions.RenderIndexActions)
		kit.SearchField(props.QuerySig, props.SearchPlaceholder).Style(style.Width(style.Fill))
		CreateRow(CreateRowProps{
			Draft:       props.CreateDraft,
			Placeholder: props.CreatePlaceholder,
			Action:      props.CreateAction,
			Fallback:    props.CreateFallback,
			Actions:     props.Actions,
		})
		kit.HairlineRule()
		ui.Dynamic(func() {
			entries := props.Entries.Get()
			ui.List(entries, func(entry IndexEntry) string {
				return entry.ID
			}, func(entry IndexEntry, _ ui.ListRow) {
				row := IndexRow(IndexRowProps{
					Ctx:      ctx,
					Name:     entry.Name,
					Detail:   textutil.Preview(entry.Detail, 28),
					Selected: sel,
					Index:    entry.Index,
				})
				row.OnClick(func() {
					props.Actions.SelectEntity(entry.Index)
				})
			}).RowLabel(func(entry IndexEntry) string {
				return entry.Name
			}).Scrollbars(false).Style(style.Padding(design.Space1, 0, design.Space2, 0), style.Grow(1), style.MinHeight(0))
		})
	})
	if props.Narrow {
		pane.Style(style.Width(style.Fill), style.Height(260))
	} else {
		pane.Style(style.Width(props.IndexWidth), style.Height(style.Fill), style.MinHeight(0))
	}
}
