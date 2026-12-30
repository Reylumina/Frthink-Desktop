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
	Selected func() bool
}

// IndexRow renders one line of a world entity index: a bold name, one muted
// summary, and the selected or hovered fill marking where the detail pane is
// pointing. It is a button so keyboard focus and Enter select it like clicks.
func IndexRow(props IndexRowProps) ui.Element {
	c, name, detail, selected := props.Ctx, props.Name, props.Detail, props.Selected
	if c == nil {
		c = ui.Current()
	}
	if selected == nil {
		selected = func() bool { return false }
	}
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusControl),
		style.BorderWidth(1),
		style.BorderColor(style.Transparent),
		kit.MotionPress,
		style.Dynamic(func() style.Attr {
			p := design.For(c.Theme())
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
	row := kit.Clickable().Label(name).Style(rowStyle...).FocusRing(false).AccessSelected(selected)
	row.Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Gap(func() float32 {
				if selected() {
					return design.Space2
				}
				return 0
			}),
		).Children(func() {
			ui.Box().Style(
				style.Height(22),
				style.Radius(design.RadiusPill),
				style.Width(func() float32 {
					if selected() {
						return 3
					}
					return 0
				}),
				style.Background(func() style.Color {
					if selected() {
						return design.For(c.Theme()).Accent
					}
					return style.Transparent
				}),
			)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
				ui.Text(name).Style(
					style.FontSize(design.TypeUISize),
					style.FontWeight(func() style.Weight {
						if selected() {
							return style.Weight(600)
						}
						return style.Weight(500)
					}),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
				)
				ui.Text(detail).Style(
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
					style.FontSize(design.TypeCaptionSize),
					style.MaxLines(1),
				)
			})
		})
	})
	return row
}

// CreateRowProps configures the inline create input and action button.
type CreateRowProps struct {
	Draft       *string
	Placeholder string
	Action      string
	Fallback    string
	OnCreate    func(name string)
	OnChanged   func()
}

// CreateRow renders the name input and create button inside an index pane.
func CreateRow(props CreateRowProps) {
	draft := props.Draft
	if draft == nil {
		draft = new(string)
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.CompactTextInput(draft).Placeholder(props.Placeholder).Style(style.Grow(1))
		kit.QuietButton(props.Action).OnClick(func() {
			name := strings.TrimSpace(*draft)
			if name == "" {
				name = props.Fallback
			}
			if props.OnCreate != nil {
				props.OnCreate(name)
			}
			*draft = ""
			if props.OnChanged != nil {
				props.OnChanged()
			}
		})
	})
}

// IndexPaneProps configures the reusable world entity index column.
type IndexPaneProps struct {
	Title             string
	Hint              string
	Actions           func()
	QuerySig          *ui.Signal[string]
	SearchPlaceholder string
	IndexRev          *ui.Signal[uint64]
	Selected          *ui.Signal[int]
	Items             func(string) []int
	Item              func(index int) (id, name, detail string)
	OnSelect          func(index int)

	CreateDraft       *string
	CreatePlaceholder string
	CreateAction      string
	CreateFallback    string
	OnCreate          func(name string)
	OnChanged         func()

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
		if props.Actions != nil {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space3), style.Align(style.Center)).Children(props.Actions)
		}
		if props.QuerySig != nil {
			kit.SearchField(props.QuerySig, props.SearchPlaceholder).Style(style.Width(style.Fill))
		}
		CreateRow(CreateRowProps{
			Draft:       props.CreateDraft,
			Placeholder: props.CreatePlaceholder,
			Action:      props.CreateAction,
			Fallback:    props.CreateFallback,
			OnCreate:    props.OnCreate,
			OnChanged:   props.OnChanged,
		})
		kit.HairlineRule()
		renderList := func(queryText string) {
			ui.Dynamic(func() {
				if props.IndexRev != nil {
					props.IndexRev.Get()
				}
				var items []int
				if props.Items != nil {
					items = props.Items(queryText)
				}
				ui.List(items, func(i int) string {
					if props.Item == nil {
						return ""
					}
					id, _, _ := props.Item(i)
					return id
				}, func(idx int, _ ui.ListRow) {
					var name, detail string
					if props.Item != nil {
						_, name, detail = props.Item(idx)
					}
					row := IndexRow(IndexRowProps{
						Ctx:    ctx,
						Name:   name,
						Detail: textutil.Preview(detail, 28),
						Selected: func() bool {
							return sel.Is(idx)
						},
					})
					row.OnClick(func() {
						if props.OnSelect != nil {
							props.OnSelect(idx)
						}
					})
				}).RowLabel(func(i int) string {
					if props.Item == nil {
						return ""
					}
					_, name, _ := props.Item(i)
					return name
				}).Scrollbars(false).Style(style.Padding(design.Space1, 0, design.Space2, 0), style.Grow(1), style.MinHeight(0))
			})
		}
		if props.QuerySig == nil {
			renderList("")
			return
		}
		ui.Dynamic(func() {
			renderList(props.QuerySig.Get())
		})
	})
	if props.Narrow {
		pane.Style(style.Width(style.Fill), style.Height(260))
	} else {
		pane.Style(style.Width(props.IndexWidth), style.Height(style.Fill), style.MinHeight(0))
	}
}
