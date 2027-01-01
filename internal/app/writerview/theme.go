package writerview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// MarkdownTypography holds the body typography values shared between the
// manuscript, reader, and writer chat transcript.
type MarkdownTypography struct {
	FontFamily   string
	FontSize     float32
	LineHeight   float32
	ParagraphGap float32
}

// ChatMarkdownTheme builds a markdown theme aligned with the active palette
// and body typography so chat replies read like the prose around them.
func ChatMarkdownTheme(t *ui.Theme, typography MarkdownTypography) *markdown.Theme {
	p := design.For(t)
	theme := markdown.DefaultTheme(t)
	size := typography.FontSize
	theme.Font = typography.FontFamily
	theme.FontSize = size
	theme.LineHeight = typography.LineHeight
	theme.BlockSpacing = typography.ParagraphGap / size
	theme.Text = p.Ink
	theme.Muted = p.InkMuted
	theme.Link = p.Accent
	theme.Strong = p.Ink
	theme.StrongWeight = 600
	theme.Headings[0] = markdown.HeadingStyle{Size: 1.45, Weight: 600, Top: 0.9, Bottom: 0.5, Rule: true}
	theme.Headings[1] = markdown.HeadingStyle{Size: 1.2, Weight: 600, Top: 0.7, Bottom: 0.35}
	theme.Rule = p.Rule
	theme.QuoteBar = p.Accent.Alpha(0.55)
	theme.QuoteText = p.InkMuted
	theme.Code = p.Ink
	theme.CodeBackground = p.Field
	theme.CodeBlockBackground = p.Field
	theme.CodeBlockBorder = p.Rule
	theme.CodeBlockRadius = 6
	theme.TableBorder = p.Rule
	theme.TableHeader = p.Field
	theme.TableStripe = p.Field.Alpha(0.45)
	theme.Mark = p.Accent.Alpha(0.22)
	theme.Checkbox = p.Accent
	return theme
}

// PromptActions applies a starter prompt to the writer composer.
type PromptActions interface {
	UseStarterPrompt(prompt string)
}

// StarterPromptChip renders one clickable prompt suggestion pill on the empty
// writer transcript.
func StarterPromptChip(prompt string, actions PromptActions) {
	ctx := ui.Current()
	chip := kit.Clickable().Label(prompt).Style(
		style.Padding(design.Space1, design.Space3),
		style.Radius(design.RadiusPill),
		kit.MotionPress,
		kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
				style.Hover(style.Background(p.Hover), style.BorderColor(p.Edge)),
				style.Pressed(style.Background(p.Pressed), style.Scale(0.97)),
			)
		}),
	)
	chip.Children(func() {
		ui.Text(prompt).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextMuted(),
		)
	})
	chip.OnClick(func() {
		actions.UseStarterPrompt(prompt)
	})
}
