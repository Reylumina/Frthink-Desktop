package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	writerSplitDefaultWidth float32 = 460
	writerSplitMinWidth     float32 = 320
	writerSplitMaxWidth     float32 = 720
	writerSplitChatMinWidth float32 = 520
	writerSplitHandleWidth  float32 = 9
)

type writerSidebarMode int

const (
	writerSidebarAuto writerSidebarMode = iota
	writerSidebarOpen
	writerSidebarClosed
)

// writerLayoutState keeps the split's desired width, the widths layout
// actually gave each pane, and the conversation's measure input. MyGo's Split
// clamps the shown width to the available room while keeping the desired width
// in previewWidth, so widening the window restores the author's choice.
type writerLayoutState struct {
	previewWidth     *ui.Signal[float32]
	previewPaneWidth *ui.Signal[float32]
	chatPaneWidth    *ui.Signal[float32]
	sidebarMode      *ui.Signal[writerSidebarMode]
}

func newWriterLayoutState() writerLayoutState {
	return writerLayoutState{
		previewWidth:     ui.NewSignal(writerSplitDefaultWidth),
		previewPaneWidth: ui.NewSignal(writerSplitDefaultWidth),
		chatPaneWidth:    ui.NewSignal(float32(0)),
		sidebarMode:      ui.NewSignal(writerSidebarAuto),
	}
}

func newWriterController(a *App) *writerController {
	return &writerController{
		app:                  a,
		bodyMenuOpen:         ui.NewSignal(false),
		writerMaterialsOpen:  ui.NewSignal(false),
		writerMoreOpen:       ui.NewSignal(false),
		chatStatsOpen:        ui.NewSignal(false),
		modelMenuOpen:        ui.NewSignal(false),
		chatThinkingOpen:     map[string]bool{},
		chatReplyOpen:        map[string]bool{},
		enhancedNPCNotesOpen: map[string]bool{},
		planOpen:             ui.NewSignal(false),
		planGoalSig:          ui.NewSignal(""),
		planTargetWordsSig:   ui.NewSignal("6000"),
		planRevisionNoteSig:  ui.NewSignal(""),
		rev:                  newRevisionState(),
		rangeDrafts:          map[string]rangeDraft{},
		writerLayout:         newWriterLayoutState(),
	}
}

// paneWidthLayout publishes the width a pane was actually laid out at and
// stretches its child to fill that box. The header and the paper measure bind
// to the published width instead of recomputing shell geometry.
type paneWidthLayout struct {
	width *ui.Signal[float32]
	child ui.Element
}

func (l *paneWidthLayout) ContentSize() (float32, float32) {
	return 0, 0
}

func (l *paneWidthLayout) Place(w, h float32) {
	l.width.Set(w)
	l.child.Place(0, 0, w, h)
}

// writerSplit lays out the conversation and the manuscript pane with MyGo's
// Split. Dragging the divider resizes the visible pane on every pointer
// sample; the richtext editor only relayouts the paragraphs in view.
func (a *App) writerSplit(first, second func()) ui.Element {
	split := ui.Split(a.writer.writerLayout.previewWidth, first, func() {
		a.writerPreviewPane(second)
	}).Second().
		Reset(writerSplitDefaultWidth).
		Handle(writerSplitHandleWidth).
		Limits(ui.SplitLimits{
			FirstMin:  writerSplitChatMinWidth,
			SecondMin: writerSplitMinWidth,
			SecondMax: writerSplitMaxWidth,
		}).
		Label("调整对话与正文宽度")
	return split.Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
	)
}

func (a *App) writerPreviewPane(second func()) {
	root := ui.Box().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.MinWidth(0),
		style.MinHeight(0),
	)
	var content ui.Element
	root.Children(func() {
		content = ui.Box().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.MinWidth(0),
			style.MinHeight(0),
		)
		content.Children(second)
	})
	root.Placer(&paneWidthLayout{width: a.writer.writerLayout.previewPaneWidth, child: content})
}
