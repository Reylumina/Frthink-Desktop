package writerview

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// ReasoningActions records reasoning disclosure state.
type ReasoningActions interface {
	SetReasoningOpen(messageID string, open bool)
}

// ReplyActions handles reply collapse toggles and reasoning state.
type ReplyActions interface {
	ReasoningActions
	ToggleReply(messageID string, open *ui.Signal[bool])
}

// ReasoningSource supplies a message's reasoning text.
type ReasoningSource interface {
	Reasoning(messageID string) string
}

// ReplyHeaderProps configures the identity line and collapse toggle above an
// assistant reply.
type ReplyHeaderProps struct {
	MessageID    string
	Open         *ui.Signal[bool]
	ThinkingOpen *ui.Signal[bool]
	Streaming    bool
	Actions      ReplyActions
	Reasoning    ReasoningSource
}

// ReplyHeaderRow renders the "码字机" collapse toggle and optional reasoning
// trigger beside it.
func ReplyHeaderRow(props ReplyHeaderProps) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		toggle := kit.Clickable().Label(func() string {
			if props.Open.Get() {
				return "收起回复"
			}
			return "展开回复"
		}).Style(
			style.Height(design.ControlHeightSmall),
			style.Padding(0, design.Space1),
			style.Gap(design.Space2),
			style.Align(style.Center),
			style.Radius(design.RadiusTight),
			style.Background(style.Transparent),
			style.Pressed(style.Scale(0.97)),
			kit.MotionPress,
			kit.HoverBg(),
		)
		toggle.Children(func() {
			ui.Text("码字机").Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(600),
				style.MaxLines(1),
				style.NoShrink(true),
				kit.TextMuted(),
			)
			ui.Icon(kit.IconChevronRight).Style(
				style.Width(11),
				style.Height(11),
				style.Rotate(0),
				style.When(props.Open, style.Rotate(90)),
				kit.MotionSwitch,
				kit.TextTertiary(),
			)
		})
		toggle.OnClick(func() {
			props.Actions.ToggleReply(props.MessageID, props.Open)
		})
		renderReasoning := func() {
			if strings.TrimSpace(props.Reasoning.Reasoning(props.MessageID)) == "" {
				return
			}
			ReasoningTrigger(ReasoningTriggerProps{
				MessageID: props.MessageID,
				Open:      props.ThinkingOpen,
				Actions:   props.Actions,
			})
		}
		if props.Streaming {
			ui.Dynamic(renderReasoning)
		} else {
			renderReasoning()
		}
	})
}

// ReplySnippet renders the collapsed one-line preview of an assistant reply.
func ReplySnippet(key, snippet, fontFamily string, fontSize, lineHeight float32) {
	ui.Text(snippet).Key(key).Style(
		style.Font(fontFamily),
		style.FontSize(fontSize),
		style.LineHeight(lineHeight),
		style.Width(style.Fill),
		style.MaxLines(1),
		kit.TextMuted(),
	)
}

// MessageTokenLine renders the plain token count readout in a reply footer.
func MessageTokenLine(tokens int) {
	if tokens <= 0 {
		return
	}
	ui.Box().Style(
		style.Height(24),
		style.Align(style.Center),
		style.Justify(style.Center),
	).Children(func() {
		ui.Textf("%d token", tokens).Style(
			style.FontSize(design.TypeCaptionSize),
			style.LineHeight(design.TypeTightLine),
			style.FontFeatures("tnum"),
			style.Padding(0, 0, 2*design.TextOpticalRise, 0),
			kit.TextTertiary(),
		)
	})
}

// ReasoningTriggerProps configures the "思考过程" collapsible disclosure trigger.
type ReasoningTriggerProps struct {
	MessageID string
	Open      *ui.Signal[bool]
	Actions   ReasoningActions
}

// ReasoningTrigger opens a reply's thinking from the line above the answer.
func ReasoningTrigger(props ReasoningTriggerProps) {
	c := ui.Current()
	triggerStyle := []style.Attr{
		style.Height(design.ControlHeightSmall),
		style.Padding(0, design.Space2),
		style.Radius(design.RadiusTight),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
		kit.MotionHover,
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.Hover(style.Background(p.Hover)),
				style.When(props.Open, style.Background(p.Hover)),
			)
		}),
	}
	co := ui.CollapsibleBase(props.Open)
	trigger := co.Trigger.Label("思考过程").Group().Style(triggerStyle...)
	trigger.OnChange(func() {
		props.Actions.SetReasoningOpen(props.MessageID, props.Open.Peek())
	})
	trigger.Children(func() {
		ui.Text("思考过程").Style(
			style.FontSize(design.TypeCaptionSize),
			style.LineHeight(design.TypeCaptionLine),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.Of(
					style.TextColor(p.InkTertiary),
					style.GroupHover(style.TextColor(p.InkMuted)),
					style.When(props.Open, style.TextColor(p.InkMuted)),
				)
			}),
		)
	})
}

// ReasoningPanel renders the opened thinking in a quiet left-accented card.
func ReasoningPanel(key string, open *ui.Signal[bool], paragraphs []string, gap float32) {
	ui.Show(open, func() {
		c := ui.Current()
		ui.Row().Key(key).Style(
			style.Width(style.Fill),
			style.Padding(design.Space3),
			style.Gap(design.Space3),
			style.Radius(design.RadiusControl),
			style.Align(style.Stretch),
			kit.MotionSurface,
			kit.BgField(),
		).Children(func() {
			ui.Box().Style(
				style.Width(2),
				style.Height(style.Fill),
				style.Radius(design.RadiusPill),
				style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Focus })),
			)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ReasoningParagraphs(paragraphs, gap)
			})
		})
	})
}

// ReasoningParagraphs renders the paragraphs inside the thinking disclosure.
func ReasoningParagraphs(paragraphs []string, gap float32) {
	type indexedText struct {
		index int
		text  string
	}
	items := make([]indexedText, len(paragraphs))
	for i, text := range paragraphs {
		items[i] = indexedText{index: i, text: text}
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(gap)).Children(func() {
		ui.For(items, func(item indexedText) int { return item.index }, func(item indexedText) {
			ui.Text(item.text).Style(
				style.FontSize(design.TypeSmallSize),
				style.LineHeight(design.TypeSmallLine),
				kit.TextMuted(),
			)
		})
	})
}

// ReplyChapterHeader renders a chapter title opened by a bold-only first line.
func ReplyChapterHeader[F style.StringValue](title string, fontFamily F) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
		ui.Text(title).Style(
			style.Font(fontFamily),
			style.FontSize(design.TypeSubtitleSize),
			style.FontWeight(600),
			style.LineHeight(design.TypeSubtitleLine),
			kit.TextInk(),
		)
		SheetRule()
	})
}

// ProseParagraphs renders plain prose paragraphs with the active body typography.
func ProseParagraphs(paragraphs []string, fontFamily string, fontSize, lineHeight, gap float32) {
	type indexedText struct {
		index int
		text  string
	}
	items := make([]indexedText, len(paragraphs))
	for i, text := range paragraphs {
		items[i] = indexedText{index: i, text: text}
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(gap)).Children(func() {
		ui.For(items, func(item indexedText) int { return item.index }, func(item indexedText) {
			ui.Text(item.text).Style(
				style.Font(fontFamily),
				style.FontSize(fontSize),
				style.LineHeight(lineHeight),
				kit.TextInk(),
			)
		})
	})
}

// VariantActions switches a reply's selected variant.
type VariantActions interface {
	SelectVariant(messageID string, delta int)
}

// VariantPickerProps configures the reply branch switcher.
type VariantPickerProps struct {
	MessageID string
	Selected  int
	Total     int
	Actions   VariantActions
}

// VariantPicker renders the previous/next version switcher with drawn chevrons.
func VariantPicker(props VariantPickerProps) {
	variantStep(kit.IconChevronRight, 180, "上一版本", props.Actions, props.MessageID, -1)
	ui.Textf("%d/%d", props.Selected+1, props.Total).Style(
		style.FontSize(design.TypeCaptionSize),
		style.FontFeatures("tnum"),
		kit.TextTertiary(),
	)
	variantStep(kit.IconChevronRight, 0, "下一版本", props.Actions, props.MessageID, 1)
}

func variantStep(glyph *ui.SVG, rotation float32, label string, actions VariantActions, messageID string, delta int) {
	c := ui.Current()
	button := kit.Clickable().Label(label).Tooltip(label).Group().Style(
		style.Width(20),
		style.Height(20),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(design.RadiusTight),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
		kit.MotionHover,
		kit.HoverBg(),
	)
	button.Children(func() {
		ui.Icon(glyph).Style(
			style.Width(12),
			style.Height(12),
			style.Rotate(rotation),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.Of(
					style.TextColor(p.InkTertiary),
					style.GroupHover(style.TextColor(p.Ink)),
				)
			}),
		)
	})
	button.OnClick(func() {
		actions.SelectVariant(messageID, delta)
	})
}
