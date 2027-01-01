package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// WorkbenchBarRow is the single 44 DIP row shared by every workbench header:
// Space6 horizontal inset, Space3 gap and center alignment.
func WorkbenchBarRow(body func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(design.ControlHeightRow),
		s.Padding(0, design.Space6),
		s.Align(s.Center),
		s.Gap(design.Space3),
	).Children(body)
}

// WorkbenchTopBar frames one workbench bar above the shared hairline. The
// children are scoped to the bar row, so callers cannot attach them to the
// surrounding column by accident.
func WorkbenchTopBar(body func()) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		WorkbenchBarRow(body)
		HairlineRule()
	})
}

// WorkbenchHeading is the one title/meta cluster shared by every workbench
// header: 16 pt semibold title with a 12 pt quiet meta line, aligned on one
// baseline and left edge.
func WorkbenchHeading[F s.StringValue, T ui.StringValue](font F, title T, meta string) {
	c := ui.Current()
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(design.Space3), s.Align(s.Baseline)).Children(func() {
		WorkbenchTitle(font, title)
		if meta != "" {
			WorkbenchMeta(c, meta)
		}
	})
}

// WorkbenchHeadingDynamic is WorkbenchHeading for a meta line that follows
// application signals, so only the meta text is remade as they change.
func WorkbenchHeadingDynamic[F s.StringValue, T ui.StringValue](font F, title T, meta func() string) {
	c := ui.Current()
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(design.Space3), s.Align(s.Baseline)).Children(func() {
		WorkbenchTitle(font, title)
		ui.Show(func() bool { return meta() != "" }, func() {
			WorkbenchMeta(c, meta)
		})
	})
}

// WorkbenchTitle draws the shared 16 pt semibold workbench title.
func WorkbenchTitle[F s.StringValue, T ui.StringValue](font F, title T) {
	ui.Text(title).Style(
		s.Font(font),
		s.FontSize(design.TypeHeadingSize),
		s.FontWeight(600),
		s.MaxLines(1),
		s.NoShrink(true),
	)
}

// WorkbenchMeta draws the quiet 12 pt metadata line beside a workbench title.
func WorkbenchMeta[V ui.StringValue](c *ui.Context, meta V) {
	ui.Text(meta).Style(
		s.FontSize(design.TypeCaptionSize),
		s.TextColor(DeskColor(c, func(p design.Palette) s.Color { return p.InkTertiary })),
		s.MaxLines(1),
		s.FontFeatures("tnum"),
	)
}

// WorkbenchActions is the trailing capsule/icon action cluster shared by every
// workbench header.
func WorkbenchActions(body func()) {
	ui.Row().Style(s.Gap(design.Space2), s.Align(s.Center)).Children(body)
}
