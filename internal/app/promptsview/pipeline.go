package promptsview

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// NormalizeBlockPreferences merges stored category preferences with the nine
// canonical prompt categories, filling missing entries in default order.
func NormalizeBlockPreferences(prefs []models.PromptBlockPreference) []models.PromptBlockPreference {
	defaults := prompts.AllPromptCategories()
	byCat := make(map[string]models.PromptBlockPreference, len(prefs))
	for _, pref := range prefs {
		if pref.Category != "" {
			byCat[pref.Category] = pref
		}
	}
	out := make([]models.PromptBlockPreference, 0, len(defaults))
	for i, cat := range defaults {
		key := string(cat)
		if existing, ok := byCat[key]; ok {
			out = append(out, existing)
			continue
		}
		out = append(out, models.PromptBlockPreference{
			Category: key,
			Enabled:  true,
			Order:    (i + 1) * 10,
		})
	}
	slices.SortStableFunc(out, func(a, b models.PromptBlockPreference) int {
		return a.Order - b.Order
	})
	for i := range out {
		out[i].Order = (i + 1) * 10
	}
	return out
}

func pipelinePanel(p Props, expanded *ui.Signal[bool]) {
	c := ui.Current()
	prefs := NormalizeBlockPreferences(p.BlockPreferences)
	ui.Column().Style(
		style.Width(p.ContentWidth),
		style.AlignSelf(style.Center),
		style.Padding(design.Space3, 0, 0, 0),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			toggle := kit.SecondaryButton("编译管线与分类（405）").OnClick(func() {
				expanded.Set(!expanded.Peek())
			})
			_ = toggle
			ui.DynamicOn(expanded.Get, func(open bool) {
				state := "已收起"
				if open {
					state = "已展开"
				}
				ui.Text(state).Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
				)
			})
			ui.Spacer().Style(style.Grow(1))
			kit.TextAction("恢复默认").OnClick(func() {
				if p.OnResetCategories != nil {
					p.OnResetCategories()
				}
			})
		})
		ui.Show(expanded.Get, func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(design.Space3),
				style.Gap(design.Space2),
				style.Radius(design.RadiusControl),
				kit.DeskCardStyle(c),
			).Children(func() {
				for i, pref := range prefs {
					pipelineCategoryRow(p, pref, i == 0, i == len(prefs)-1)
				}
			})
		})
	})
}

func pipelineCategoryRow(p Props, pref models.PromptBlockPreference, isFirst, isLast bool) {
	c := ui.Current()
	cat := prompts.PromptCategory(pref.Category)
	scope := prompts.DefaultScopeForCategory(cat)
	scopeLabel := prompts.ScopeLabel(scope)
	enabled := new(pref.Enabled)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Padding(design.Space1, design.Space2),
		style.Radius(design.RadiusTight),
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			return style.Background(pal.Sheet)
		}),
	).Children(func() {
		ui.Text(pref.Category).Style(style.FontSize(design.TypeSmallSize), style.FontWeight(600), style.Grow(1))
		scopeBadge(scopeLabel, scope)
		sw := kit.Switch(enabled, "启用分类「"+pref.Category+"」")
		sw.OnChange(func() {
			if p.OnToggleCategory != nil {
				p.OnToggleCategory(pref.Category, *enabled)
			}
		})
		upBtn := kit.TextAction("上移")
		if isFirst {
			upBtn.Disabled(true)
		}
		upBtn.OnClick(func() {
			if !isFirst && p.OnMoveCategory != nil {
				p.OnMoveCategory(pref.Category, -1)
			}
		})
		downBtn := kit.TextAction("下移")
		if isLast {
			downBtn.Disabled(true)
		}
		downBtn.OnClick(func() {
			if !isLast && p.OnMoveCategory != nil {
				p.OnMoveCategory(pref.Category, 1)
			}
		})
	})
}

func scopeBadge(label string, scope prompts.PromptScope) {
	c := ui.Current()
	ui.Text(label).Style(
		style.FontSize(design.TypeCaptionSize),
		style.FontWeight(600),
		style.Padding(1, design.Space2),
		style.Radius(design.RadiusTight),
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			switch scope {
			case prompts.ScopeCurrentTurn:
				return style.Of(style.Background(pal.Selected), style.TextColor(pal.Accent))
			case prompts.ScopeGlobal:
				return style.Of(style.Background(pal.Hover), style.TextColor(pal.Ink))
			default:
				return style.Of(style.Background(pal.Hover), style.TextColor(pal.InkMuted))
			}
		}),
	)
}

func sourceBadges(sourceIDs []string) {
	c := ui.Current()
	hasPOV := slices.Contains(sourceIDs, "task:writing-pov")
	if hasPOV {
		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			scopeBadge("叙事视角锁定 · 本轮", prompts.ScopeCurrentTurn)
			ui.Text("task:writing-pov").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
		})
	}
	sources := make([]string, 0, len(sourceIDs))
	for _, source := range sourceIDs {
		sources = append(sources, promptSourceLabel(source))
	}
	ui.Text("来源："+strings.Join(sources, " · ")).Style(
		style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
		style.FontSize(design.TypeCaptionSize),
	)
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(design.Space1)).Children(func() {
		for _, source := range sourceIDs {
			cat, scope := prompts.ResolveSourceCategoryAndScope(source)
			tag := promptSourceLabel(source)
			if cat != "" {
				tag = string(cat) + " · " + prompts.ScopeLabel(scope)
			}
			ui.Row().Style(
				style.Gap(design.Space1),
				style.Align(style.Center),
				style.Padding(1, design.Space2),
				style.Radius(design.RadiusTight),
				kit.DeskStyle(c, func(pal design.Palette) style.Attr {
					if source == "task:writing-pov" {
						return style.Of(style.Background(pal.Selected), style.TextColor(pal.Accent))
					}
					return style.Of(style.Background(pal.Hover), style.TextColor(pal.InkMuted))
				}),
			).Children(func() {
				ui.Text(tag).Style(style.FontSize(design.TypeCaptionSize))
			})
		}
	})
}
