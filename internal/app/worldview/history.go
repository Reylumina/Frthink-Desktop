package worldview

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// HistoryProps configures the world version history section.
type HistoryProps struct {
	Versions     []models.WorldVersionSnapshot
	ContentWidth float32
	OnRestore    func(id string)
}

// HistorySection renders automatic world snapshots with one-click rollback.
func HistorySection(p HistoryProps) {
	width := p.ContentWidth
	if width <= 0 {
		width = 900
	}
	ctx := ui.Current()
	muted := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(kit.FillScrollStyle).Children(func() {
		ui.Column().Style(
			style.Padding(design.Space4, 0, design.Space6, 0),
			style.Gap(design.Space4),
			style.Width(width),
			style.AlignSelf(style.Center),
		).Children(func() {
			if len(p.Versions) == 0 {
				ModuleCard(ModuleHead{
					Title: "历史版本",
					Hint:  "重型蒸馏、世界刷新或应用快照前会自动保存世界书版本。",
				}, func() {
					kit.EmptyState(kit.IconBookPages, "暂无历史版本", "执行世界刷新、重型蒸馏或应用提取结果后，这里会保留可回滚的快照。", "", nil)
				})
				return
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
				for i := range p.Versions {
					snap := &p.Versions[i]
					historyVersionCard(snap, muted, p.OnRestore)
				}
			})
		})
	})
}

func historyVersionCard(snap *models.WorldVersionSnapshot, muted func() style.Color, onRestore func(string)) {
	label := strings.TrimSpace(snap.Label)
	if label == "" {
		label = "历史世界版本"
	}
	id := snap.ID
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Gap(design.Space2),
				style.Align(style.Center),
				style.Wrap(true),
			).Children(func() {
				ui.Text(label).Style(
					style.FontSize(design.TypeUISize),
					style.FontWeight(600),
					style.Grow(1),
				)
				if !snap.CreatedAt.IsZero() {
					kit.StatusPill(snap.CreatedAt.Format("2006-01-02 15:04"), muted)
				}
				kit.SecondaryButton("回滚到此版本").OnClick(func() {
					if onRestore != nil {
						onRestore(id)
					}
				})
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
				kit.StatusPill(fmt.Sprintf("人物 %d", len(snap.World.Characters)), muted)
				kit.StatusPill(fmt.Sprintf("事件 %d", len(snap.World.Events)), muted)
				kit.StatusPill(fmt.Sprintf("世界书 %d", len(snap.World.WorldbookEntries)), muted)
			})
			if preview := worldVersionPreview(snap.World); preview != "" {
				ui.Text(preview).Style(
					style.FontSize(design.TypeCaptionSize),
					style.LineHeight(design.TypeCaptionLine),
					style.TextColor(muted()),
					style.MaxLines(2),
				)
			}
		})
	})
}

func worldVersionPreview(world models.WorldBook) string {
	for _, candidate := range []string{world.Setting, world.CurrentState, world.PlotOutline, world.StyleNotes, world.StyleTemplate} {
		if preview := textutil.Preview(strings.TrimSpace(candidate), 96); preview != "" {
			return preview
		}
	}
	return ""
}
