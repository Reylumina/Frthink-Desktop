// Package sidebarview renders the workspace sidebar rail: the book switcher,
// workbench navigation, context slot (shelf or chapter TOC), and footer.
package sidebarview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// BookSwitcherName is the switcher's accessible name. The visible text is the
// open book, which changes as the writer moves between books, so tests and
// assistive technology share one stable label.
const BookSwitcherName = "书目切换器"

// Cover renders a book's cover artwork in sidebar rows.
type Cover interface {
	RenderCover(project models.Project, width, height float32)
}

// BookSwitcherActions handles the book switcher menu and the narrow rail's
// new-project button.
type BookSwitcherActions interface {
	OpenTrash()
	CreateProject()
	OpenProject(models.Project)
}

// UpdateActions opens the update management page from the sidebar notice.
type UpdateActions interface {
	OpenUpdates()
}

// DestinationActions navigates between the workbench's top-level sections.
type DestinationActions interface {
	OpenDestination(label, path string)
}

// AppearanceControl draws the light/dark/system cycling button.
type AppearanceControl interface {
	AppearanceButton()
}

// Props describes everything the sidebar rail needs from its owner.
type Props struct {
	Narrow      bool
	NarrowWidth float32
	UIFont      *ui.Signal[string]

	ActiveSection string

	HasSession    bool
	ActiveID      string
	ActiveProject models.Project
	ActiveTitle   string
	ActiveMeta    string

	WritePath    string
	ReadPath     string
	WorldPath    string
	RoleplayPath string

	ShowsChapters bool
	ContextKey    string

	UpdateNoticeLabel string

	VisibleProjects []models.Project

	Cover      Cover
	Books      BookSwitcherActions
	Updates    UpdateActions
	Nav        DestinationActions
	Appearance AppearanceControl

	Book  BookProps
	Shelf ShelfProps
	Tasks TasksProps
}

// Render builds either the narrow icon rail or the wide workspace sidebar.
func Render(p Props) {
	if p.Narrow {
		renderRail(p)
		return
	}
	// The rail is a stable column with four blocks: the open book, the
	// destinations, the context list and a two-row footer. Each fact appears
	// once — the title in the head row, the counts in the list that owns them.
	ui.Column().Style(style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(design.Space4, design.Space3, design.Space2, design.Space4)).Children(func() {
			renderBookSwitcher(p)
			renderWorkbench(p)
		})
		ui.Column().Key("sidebar-ctx:"+p.ContextKey).Style(
			style.Grow(1),
			style.MinHeight(0),
			style.Padding(design.Space2, design.Space3, 0, design.Space4),
			kit.MotionTabSwap,
		).Children(func() {
			if p.ShowsChapters {
				RenderBook(p.Book)
				return
			}
			RenderShelf(p.Shelf)
		})
		renderFooter(p)
	})
}

func renderBookSwitcher(p Props) {
	c := ui.Current()
	title := "还没有打开的书"
	if p.HasSession && p.ActiveTitle != "" {
		title = p.ActiveTitle
	}
	button := kit.Clickable().Label(BookSwitcherName).Style(
		style.Width(style.Fill),
		style.Height(design.ControlHeightRow),
		style.Padding(design.Space1, design.Space3),
		style.Gap(design.Space3),
		style.Align(style.Center),
		style.Radius(design.RadiusControl),
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			return style.Of(
				style.Background(pal.Sheet),
				style.BorderWidth(1),
				style.BorderColor(pal.Rule),
				style.Hover(style.Background(pal.Hover), style.BorderColor(pal.Edge)),
			)
		}),
		style.Pressed(style.Scale(0.985)),
		kit.MotionPress,
	)
	button.Description(title)
	button.Children(func() {
		if p.HasSession {
			p.Cover.RenderCover(p.ActiveProject, 24, 32)
		}
		ui.Text(title).Style(
			style.Font(p.UIFont),
			style.FontSize(design.TypeUISize),
			style.FontWeight(600),
			style.MaxLines(1),
			style.Grow(1),
		)
		if p.ActiveMeta != "" {
			ui.Text(p.ActiveMeta).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextTertiary(),
				style.MaxLines(1),
			)
		}
		ui.Icon(kit.IconChevron).Style(
			style.Width(15),
			style.Height(15),
			kit.TextMuted(),
		)
	})
	button.Menu(func(m *ui.Menu) {
		m.Item("回收站").OnClick(func() {
			p.Books.OpenTrash()
		})
		m.Item("新建书项目").OnClick(func() {
			p.Books.CreateProject()
		})
		m.Separator()
		for _, project := range p.VisibleProjects {
			label := project.Title
			if p.HasSession && p.ActiveID == project.ID {
				label = "● " + label
			}
			m.Item(label).OnClick(func() {
				p.Books.OpenProject(project)
			})
		}
	})
}

func renderWorkbench(p Props) {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3, 0, design.Space2, 0),
		style.Gap(design.Space1),
	).Children(func() {
		ui.Box().Style(style.Padding(0, design.Space2, design.Space1, design.Space2)).Children(func() {
			ui.Text("工作台").Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(500),
				kit.TextTertiary(),
				style.MaxLines(1),
			)
		})
		for _, dest := range workbenchDestinations(p) {
			renderNavRow(p, dest)
		}
	})
}

func renderFooter(p Props) {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3, design.Space3, design.Space4),
		style.Gap(design.Space2),
	).Children(func() {
		kit.HairlineRule()
		RenderTasks(p.Tasks)
		renderUpdateNotice(p)
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space1)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				renderNavRow(p, navDestination{key: "settings", label: "设置", path: "/settings"})
			})
			p.Appearance.AppearanceButton()
		})
	})
}

func renderRail(p Props) {
	ui.Column().Style(
		style.Width(p.NarrowWidth),
		style.Height(style.Fill),
		style.Padding(design.Space2, design.Space2),
		style.Gap(design.Space2),
	).Children(func() {
		newBook := kit.Clickable().Label("新建书项目").Style(
			style.Width(44),
			style.Height(36),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Radius(design.RadiusControl),
			style.Background(style.Transparent),
			kit.HoverBg(),
			style.Pressed(style.Scale(0.97)),
			kit.MotionPress,
		).Tooltip("新建书项目")
		newBook.Children(func() {
			ui.Icon(kit.IconPlus).Style(
				style.Width(18),
				style.Height(18),
				kit.TextAccent(),
			)
		})
		newBook.OnClick(func() {
			p.Books.CreateProject()
		})
		ui.Spacer().Style(style.Grow(1))
		for _, dest := range workbenchDestinations(p) {
			renderNavIcon(p, dest)
		}
		p.Appearance.AppearanceButton()
		RenderTasks(p.Tasks)
		renderRailUpdateNotice(p)
		renderNavIcon(p, navDestination{key: "settings", label: "设置", path: "/settings"})
	})
}

func renderUpdateNotice(p Props) {
	if p.UpdateNoticeLabel == "" {
		return
	}
	c := ui.Current()
	item := kit.Clickable().Label(p.UpdateNoticeLabel).Style(
		style.Width(style.Fill),
		style.Height(34),
		style.Padding(0, design.Space3),
		style.Gap(design.Space3),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Radius(design.RadiusControl),
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			return style.Hover(style.Background(pal.Selection))
		}),
		style.Pressed(style.Scale(0.985)),
		kit.MotionPress,
	).Tooltip("查看更新日志并更新")
	item.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
			ui.Box().Style(
				style.Width(22),
				style.Height(34),
				style.Justify(style.Center),
				style.Align(style.Start),
			).Children(func() {
				ui.Icon(kit.IconSpark).Style(
					style.Width(16),
					style.Height(16),
					kit.TextAccent(),
				)
			})
			ui.Text(p.UpdateNoticeLabel).Style(
				style.FontSize(design.TypeUISize),
				style.FontWeight(600),
				kit.TextAccent(),
				style.MaxLines(1),
				style.Grow(1),
			)
		})
	})
	item.OnClick(func() {
		p.Updates.OpenUpdates()
	})
}

func renderRailUpdateNotice(p Props) {
	if p.UpdateNoticeLabel == "" {
		return
	}
	c := ui.Current()
	item := kit.Clickable().Label(p.UpdateNoticeLabel).Style(
		style.Width(44),
		style.Height(36),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(design.RadiusControl),
		style.Background(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Selection })),
		style.Pressed(style.Scale(0.96)),
		kit.MotionPress,
	).Tooltip(p.UpdateNoticeLabel)
	item.Children(func() {
		ui.Icon(kit.IconSpark).Style(
			style.Width(18),
			style.Height(18),
			kit.TextAccent(),
		)
	})
	item.OnClick(func() {
		p.Updates.OpenUpdates()
	})
}
