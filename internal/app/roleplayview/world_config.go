package roleplayview

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
	"frthink/internal/design"
	"frthink/internal/kit"
)

func renderMoveTab(p Props) {
	world := activeWorld(p)
	sameArea, crossArea := partitionMoveDestinations(world)
	view := moveDestinationsView{props: p, world: world, sameArea: sameArea, crossArea: crossArea}

	ui.ScrollView().Scrollbars(true).KeepScrollbars(false).Style(kit.FillScrollStyle).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(design.Space4, design.Space6, design.Space6, design.Space6),
			style.Gap(design.Space4),
		).Children(func() {
			view.render()
		})
	})
}

func partitionMoveDestinations(world roleplay.World) (sameArea, crossArea []roleplay.Location) {
	for _, loc := range world.Locations {
		if loc.ID == world.PlayerLocationID {
			continue
		}
		cost := roleplay.RouteCost(world, world.PlayerLocationID, loc.ID)
		if cost == 0 || roleplay.AreLocationsAdjacentHierarchy(world.Locations, world.PlayerLocationID, loc.ID) {
			sameArea = append(sameArea, loc)
		} else {
			crossArea = append(crossArea, loc)
		}
	}
	return sameArea, crossArea
}

type moveDestinationsView struct {
	props     Props
	world     roleplay.World
	sameArea  []roleplay.Location
	crossArea []roleplay.Location
}

func (v moveDestinationsView) render() {
	if len(v.sameArea) == 0 && len(v.crossArea) == 0 {
		kit.CardMaterial().Style(style.Width(style.Fill)).Children(func() {
			kit.EmptyState(
				kit.IconGlobe,
				"暂无可前往地点",
				"在演绎配置中添加更多地点后即可移动。",
				"前往演绎配置",
				func() { v.props.Tab.Set(TabConfig) },
			)
		})
		return
	}
	if len(v.sameArea) > 0 {
		renderDestinationGroup(v.props, v.world, "同一区域（即时）", v.sameArea)
	}
	if len(v.crossArea) > 0 {
		renderDestinationGroup(v.props, v.world, "跨区域", v.crossArea)
	}
}

func renderDestinationGroup(p Props, world roleplay.World, title string, dests []roleplay.Location) {
	c := ui.Current()
	kit.CardMaterial().Style(
		style.Width(style.Fill),
		style.Padding(design.Space4),
		style.Gap(design.Space3),
	).Children(func() {
		ui.Text(title).Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), kit.TextInk())
		for _, dest := range dests {
			destID := dest.ID
			cost := roleplay.RouteCost(world, world.PlayerLocationID, dest.ID)
			costLabel := "即时（0 时段）"
			if cost > 0 {
				costLabel = fmt.Sprintf("耗时 %d 时段", cost)
			}
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(design.Space2, design.Space3),
				style.Radius(design.RadiusControl),
				style.Gap(design.Space3),
				style.Align(style.Center),
				kit.BgField(),
			).Children(func() {
				ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
					ui.Text(cmp.Or(strings.TrimSpace(dest.Name), dest.ID)).Style(
						style.FontSize(design.TypeUISize),
						style.FontWeight(500),
						kit.TextInk(),
					)
					if d := strings.TrimSpace(dest.BackgroundPath); d != "" {
						ui.Text(d).Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())
					}
				})
				kit.StatusPill(costLabel, kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted }))
				kit.PrimaryButtonHeight("前往", design.ControlHeight).OnClick(func() {
					p.World.MoveTo(destID)
				})
			})
		}
	})
}

func renderConfigTab(p Props) {
	// Edit cloned drafts; the controller owns normalization and persistence.
	world := roleplay.CloneWorld(activeWorld(p))
	characters := models.CloneCharacterCards(p.Characters)
	recordsOpen := ui.NewSignal(false)

	ui.ScrollView().Scrollbars(true).KeepScrollbars(false).Style(kit.FillScrollStyle).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(design.Space4, design.Space6, design.Space6, design.Space6),
			style.Gap(design.Space4),
		).Children(func() {
			renderGeneralConfigCard(p, &world, characters, recordsOpen)
			renderLocationsConfigCard(p, &world)
			renderRoutesConfigCard(p, &world)
			renderDimsNumbersCard(p, &world, characters)
			renderVariablesConfigCard(p, &world)
			renderActionsConfigCard(p, &world)
			renderCastConfigCard(p, &world, characters)
			renderArcsEventsConfigCard(p, &world)
		})
	})
}

func renderGeneralConfigCard(p Props, world *roleplay.World, characters []models.CharacterCard, recordsOpen *ui.Signal[bool]) {
	enabledSig := ui.NewSignal(world.Enabled)
	rulesSig := ui.NewSignal(world.GlobalRules)
	view := generalConfigView{props: p, world: world}

	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		view.renderHeader(enabledSig)
		view.renderPlayerCharacterRow(characters)
		view.renderStartLocationRow()
		view.renderGlobalRulesField(rulesSig)
		kit.Collapsible(fmt.Sprintf("后台记录（%d）", len(world.BackgroundRecords)), recordsOpen, func() {
			renderBackgroundRecords(world.BackgroundRecords)
		})
	})
}

type generalConfigView struct {
	props Props
	world *roleplay.World
}

func (v generalConfigView) renderHeader(enabledSig *ui.Signal[bool]) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
		ui.Text("基础配置").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
		kit.SwitchSignal(enabledSig, "演绎启用", func(on bool) {
			v.world.Enabled = on
			v.props.World.UpdateWorld(*v.world)
		})
		ui.Text("演绎启用").Style(style.FontSize(design.TypeSmallSize), kit.TextInk())
	})
}

func (v generalConfigView) renderPlayerCharacterRow(characters []models.CharacterCard) {
	charOpts := append([]string{""}, optionIDs(characters, func(ch models.CharacterCard) string { return ch.ID })...)
	ui.Row().Style(kit.FormRowStyle).Children(func() {
		ui.Text("扮演角色").Style(style.Width(84), style.FontSize(design.TypeSmallSize), kit.TextMuted())
		prev := v.world.PlayerCharacterID
		kit.SelectField(&v.world.PlayerCharacterID, charOpts, func(id string) string {
			if id == "" {
				return "默认（主角视角）"
			}
			return characterName(characters, id)
		}, 0, design.ControlHeightComfort, func() {
			if v.world.PlayerCharacterID != prev {
				prev = v.world.PlayerCharacterID
				v.props.World.UpdateWorld(*v.world)
			}
		})
	})
}

func (v generalConfigView) renderStartLocationRow() {
	locOpts := append([]string{""}, optionIDs(v.world.Locations, func(loc roleplay.Location) string { return loc.ID })...)
	ui.Row().Style(kit.FormRowStyle).Children(func() {
		ui.Text("开局地点").Style(style.Width(84), style.FontSize(design.TypeSmallSize), kit.TextMuted())
		prev := v.world.StartLocationID
		kit.SelectField(&v.world.StartLocationID, locOpts, func(id string) string {
			if id == "" {
				return "未指定"
			}
			return locationName(*v.world, id)
		}, 0, design.ControlHeightComfort, func() {
			if v.world.StartLocationID != prev {
				prev = v.world.StartLocationID
				v.props.World.UpdateWorld(*v.world)
			}
		})
	})
}

func (v generalConfigView) renderGlobalRulesField(rulesSig *ui.Signal[string]) {
	ui.Text("全局规则").Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())
	area := ui.TextArea(rulesSig).Placeholder("输入世界运行的全局规则…").Label("全局规则")
	kit.ApplyFieldSurface(area, design.RadiusControl).Style(
		style.Width(style.Fill),
		style.MinHeight(80),
		style.Padding(design.Space2, design.Space3),
		style.FontSize(design.TypeSmallSize),
		kit.TextInk(),
	)
	area.OnChange(func() {
		v.world.GlobalRules = rulesSig.Peek()
		v.props.World.UpdateWorld(*v.world)
	})
}

func renderBackgroundRecords(records []roleplay.BackgroundRecord) {
	if len(records) == 0 {
		ui.Text("暂无后台记录").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
		return
	}
	for _, rec := range records {
		ui.Text(fmt.Sprintf("%s · %s", rec.Time, rec.Summary)).Style(
			style.FontSize(design.TypeCaptionSize),
			style.LineHeight(design.TypeCaptionLine),
			kit.TextMuted(),
		)
	}
}

func optionIDs[T any](items []T, id func(T) string) []string {
	options := make([]string, 0, len(items))
	for _, item := range items {
		options = append(options, id(item))
	}
	return options
}

func renderLocationsConfigCard(p Props, world *roleplay.World) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("演绎地图").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
			kit.QuietButton("从正文归纳").OnClick(func() {
				p.World.InferMapFromBook()
			})
			kit.PrimaryButtonHeight("新建地点", design.ControlHeight).OnClick(func() {
				id := fmt.Sprintf("loc:%d", len(world.Locations)+1)
				world.Locations = append(world.Locations, roleplay.Location{ID: id, Name: fmt.Sprintf("新地点 %d", len(world.Locations)+1)})
				p.World.UpdateWorld(*world)
			})
		})

		for i := range world.Locations {
			renderLocationRow(p, world, i)
		}
	})
}

func renderLocationRow(p Props, world *roleplay.World, idx int) {
	loc := &world.Locations[idx]
	nameSig := ui.NewSignal(loc.Name)
	descSig := ui.NewSignal(loc.BackgroundPath)
	spotsSig := ui.NewSignal(joinSpotNames(loc.HidingSpots))
	facsSig := ui.NewSignal(joinFacilityNames(loc.Facilities))
	view := locationRowView{props: p, world: world, loc: loc, index: idx}

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space2),
		kit.BgField(),
	).Children(func() {
		view.renderHeaderRow(nameSig)
		view.renderDescriptionField(descSig)
		view.renderBackgroundRow()
		view.renderTagsRow(spotsSig, facsSig)
		renderLocationActionsSection(view.props, view.world, view.loc)
	})
}

type locationRowView struct {
	props Props
	world *roleplay.World
	loc   *roleplay.Location
	index int
}

func (v locationRowView) parentOptions() []string {
	options := optionIDs(v.world.Locations, func(loc roleplay.Location) string { return loc.ID })
	return slices.DeleteFunc(options, func(id string) bool { return id == v.loc.ID })
}

func (v locationRowView) renderHeaderRow(nameSig *ui.Signal[string]) {
	parentOpts := v.parentOptions()
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		nf := ui.TextInput(nameSig).Placeholder("地点名称").Label("地点名称 " + v.loc.ID)
		kit.ApplyFieldSurface(nf, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeSmallSize), kit.TextInk())
		nf.OnChange(func() {
			v.loc.Name = nameSig.Peek()
			v.props.World.UpdateWorld(*v.world)
		})
		prevParent := v.loc.ParentID
		kit.SelectField(&v.loc.ParentID, parentOpts, func(id string) string {
			if id == "" {
				return "无上级区域"
			}
			return locationName(*v.world, id)
		}, 160, design.ControlHeight, func() {
			if v.loc.ParentID != prevParent {
				prevParent = v.loc.ParentID
				v.props.World.UpdateWorld(*v.world)
			}
		})
		kit.DangerAction("删除").Disabled(len(v.world.Locations) <= 1).OnClick(func() {
			if len(v.world.Locations) <= 1 {
				return
			}
			v.world.Locations = slices.Delete(v.world.Locations, v.index, v.index+1)
			v.props.World.UpdateWorld(*v.world)
		})
	})
}

func (v locationRowView) renderDescriptionField(descSig *ui.Signal[string]) {
	df := ui.TextInput(descSig).Placeholder("地点描述或背景路径…").Label("地点描述 " + v.loc.ID)
	kit.ApplyFieldSurface(df, design.RadiusTight).Style(style.Width(style.Fill), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
	df.OnChange(func() {
		v.loc.BackgroundPath = descSig.Peek()
		v.props.World.UpdateWorld(*v.world)
	})
}

func (v locationRowView) renderBackgroundRow() {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		bgLabel := "未设置背景图"
		if bp := strings.TrimSpace(v.loc.BackgroundPath); bp != "" {
			bgLabel = filepath.Base(bp)
		}
		ui.Text(bgLabel).Style(
			style.Grow(1),
			style.FontSize(design.TypeCaptionSize),
			style.MaxLines(1),
			kit.TextMuted(),
		)
		kit.QuietButton("选择背景图").OnClick(func() {
			v.props.World.PickLocationBackground(v.index)
		})
		if strings.TrimSpace(v.loc.BackgroundPath) != "" {
			kit.QuietButton("清除背景").OnClick(func() {
				v.loc.BackgroundPath = ""
				v.props.World.UpdateWorld(*v.world)
			})
		}
	})
}

func (v locationRowView) renderTagsRow(spotsSig, facsSig *ui.Signal[string]) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		sf := ui.TextInput(spotsSig).Placeholder("藏身处（逗号分隔）").Label("藏身处 " + v.loc.ID)
		kit.ApplyFieldSurface(sf, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		sf.OnChange(func() {
			v.loc.HidingSpots = parseHidingSpots(v.loc.ID, spotsSig.Peek())
			v.props.World.UpdateWorld(*v.world)
		})
		ff := ui.TextInput(facsSig).Placeholder("设施（逗号分隔）").Label("设施 " + v.loc.ID)
		kit.ApplyFieldSurface(ff, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		ff.OnChange(func() {
			v.loc.Facilities = parseFacilities(v.loc.ID, facsSig.Peek())
			v.props.World.UpdateWorld(*v.world)
		})
	})
}

func renderRoutesConfigCard(p Props, world *roleplay.World) {
	view := routesConfigView{
		props:   p,
		world:   world,
		locOpts: optionIDs(world.Locations, func(loc roleplay.Location) string { return loc.ID }),
	}
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		view.renderHeader()
		if len(world.Routes) == 0 {
			ui.Text("暂无路线").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
			return
		}
		for i := range world.Routes {
			view.renderRouteRow(i)
		}
	})
}

type routesConfigView struct {
	props   Props
	world   *roleplay.World
	locOpts []string
}

func (v routesConfigView) renderHeader() {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("路线").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
		kit.QuietButton("新建路线").Disabled(len(v.world.Locations) < 2).OnClick(func() {
			v.world.Routes = append(v.world.Routes, roleplay.Route{FromID: v.world.Locations[0].ID, ToID: v.world.Locations[1].ID, CostSlots: 1})
			v.props.World.UpdateWorld(*v.world)
		})
	})
}

func (v routesConfigView) renderRouteRow(index int) {
	row := routeRowView{
		routesConfigView: v,
		route:            &v.world.Routes[index],
		index:            index,
		prevFrom:         v.world.Routes[index].FromID,
		prevTo:           v.world.Routes[index].ToID,
		prevCost:         v.world.Routes[index].CostSlots,
	}
	costOpts := []int{0, 1, 2, 3}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.SelectField(&row.route.FromID, row.locOpts, func(id string) string { return locationName(*row.world, id) }, 0, design.ControlHeight, row.commitFrom).Style(style.Grow(1))
		ui.Text("→").Style(style.FontSize(design.TypeSmallSize), kit.TextMuted())
		kit.SelectField(&row.route.ToID, row.locOpts, func(id string) string { return locationName(*row.world, id) }, 0, design.ControlHeight, row.commitTo).Style(style.Grow(1))
		kit.SelectField(&row.route.CostSlots, costOpts, func(c int) string {
			if c == 0 {
				return "即时（0 时段）"
			}
			return fmt.Sprintf("跨 %d 时段", c)
		}, 140, design.ControlHeight, row.commitCost)
		kit.DangerAction("删除").OnClick(func() {
			row.world.Routes = slices.Delete(row.world.Routes, row.index, row.index+1)
			row.props.World.UpdateWorld(*row.world)
		})
	})
}

type routeRowView struct {
	routesConfigView
	route    *roleplay.Route
	index    int
	prevFrom string
	prevTo   string
	prevCost int
}

func (r *routeRowView) commitFrom() {
	if r.route.FromID != r.prevFrom {
		r.prevFrom = r.route.FromID
		r.props.World.UpdateWorld(*r.world)
	}
}

func (r *routeRowView) commitTo() {
	if r.route.ToID != r.prevTo {
		r.prevTo = r.route.ToID
		r.props.World.UpdateWorld(*r.world)
	}
}

func (r *routeRowView) commitCost() {
	if r.route.CostSlots != r.prevCost {
		r.prevCost = r.route.CostSlots
		r.props.World.UpdateWorld(*r.world)
	}
}

func renderDimsNumbersCard(p Props, world *roleplay.World, characters []models.CharacterCard) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("关系维度与数值").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
			kit.QuietButton("新建维度").OnClick(func() {
				id := fmt.Sprintf("dim:%d", len(world.Relationships.Dimensions)+1)
				world.Relationships.Dimensions = append(world.Relationships.Dimensions, roleplay.RelationshipDimension{ID: id, Name: "新维度", Initial: 0, Min: -100, Max: 100, MaxStep: 10})
				p.World.UpdateWorld(*world)
			})
			kit.QuietButton("新建数值").OnClick(func() {
				id := fmt.Sprintf("num:%d", len(world.Numbers)+1)
				world.Numbers = append(world.Numbers, roleplay.SceneNumber{ID: id, Name: "新数值", Value: 0, Min: 0, Max: 100})
				p.World.UpdateWorld(*world)
			})
		})

		for i := range world.Relationships.Dimensions {
			renderRelationshipDimensionCard(p, world, i)
		}

		for i := range world.Numbers {
			n := &world.Numbers[i]
			nameSig := ui.NewSignal(n.Name)
			valSig := ui.NewSignal(strconv.Itoa(n.Value))
			minSig := ui.NewSignal(strconv.Itoa(n.Min))
			maxSig := ui.NewSignal(strconv.Itoa(n.Max))
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				miniField(nameSig, "数值名", 110, &n.Name, world, p)
				miniIntField(valSig, "当前", &n.Value, world, p)
				miniIntField(minSig, "最小", &n.Min, world, p)
				miniIntField(maxSig, "最大", &n.Max, world, p)
				kit.DangerAction("删除").OnClick(func() {
					world.Numbers = append(world.Numbers[:i], world.Numbers[i+1:]...)
					p.World.UpdateWorld(*world)
				})
			})
		}
		renderRelationshipEdgesSection(p, world, characters)
	})
}

func renderRelationshipDimensionCard(p Props, world *roleplay.World, idx int) {
	d := &world.Relationships.Dimensions[idx]
	nameSig := ui.NewSignal(d.Name)
	initSig := ui.NewSignal(strconv.Itoa(d.Initial))
	minSig := ui.NewSignal(strconv.Itoa(d.Min))
	maxSig := ui.NewSignal(strconv.Itoa(d.Max))
	stepSig := ui.NewSignal(strconv.Itoa(d.MaxStep))
	riseSig := ui.NewSignal(d.RiseRule)
	fallSig := ui.NewSignal(d.FallRule)

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space2),
		kit.BgField(),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center), style.Wrap(true)).Children(func() {
			miniField(nameSig, "维度名", 110, &d.Name, world, p)
			miniIntField(initSig, "初始", &d.Initial, world, p)
			miniIntField(minSig, "最小", &d.Min, world, p)
			miniIntField(maxSig, "最大", &d.Max, world, p)
			miniIntField(stepSig, "步长", &d.MaxStep, world, p)
			kit.DangerAction("删除").OnClick(func() {
				world.Relationships.Dimensions = append(world.Relationships.Dimensions[:idx], world.Relationships.Dimensions[idx+1:]...)
				p.World.UpdateWorld(*world)
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			riseField := ui.TextInput(riseSig).Placeholder("升温规则").Label("升温规则 " + d.ID)
			kit.ApplyFieldSurface(riseField, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
			riseField.OnChange(func() {
				d.RiseRule = riseSig.Peek()
				p.World.UpdateWorld(*world)
			})
			fallField := ui.TextInput(fallSig).Placeholder("降温规则").Label("降温规则 " + d.ID)
			kit.ApplyFieldSurface(fallField, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
			fallField.OnChange(func() {
				d.FallRule = fallSig.Peek()
				p.World.UpdateWorld(*world)
			})
		})
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
				ui.Text(fmt.Sprintf("等级区间（%d）", len(d.Levels))).Style(style.FontSize(design.TypeCaptionSize), style.Grow(1), kit.TextMuted())
				kit.QuietButton("添加等级").OnClick(func() {
					id := fmt.Sprintf("%s:lv:%d", d.ID, len(d.Levels)+1)
					d.Levels = append(d.Levels, roleplay.RelationshipLevel{ID: id, Name: fmt.Sprintf("等级 %d", len(d.Levels)+1), Min: d.Min, Max: d.Max})
					p.World.UpdateWorld(*world)
				})
			})
			for j := range d.Levels {
				lv := &d.Levels[j]
				lvNameSig := ui.NewSignal(lv.Name)
				lvMinSig := ui.NewSignal(strconv.Itoa(lv.Min))
				lvMaxSig := ui.NewSignal(strconv.Itoa(lv.Max))
				ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
					miniField(lvNameSig, "等级名", 110, &lv.Name, world, p)
					miniIntField(lvMinSig, "下限", &lv.Min, world, p)
					miniIntField(lvMaxSig, "上限", &lv.Max, world, p)
					kit.DangerAction("删除等级").OnClick(func() {
						d.Levels = append(d.Levels[:j], d.Levels[j+1:]...)
						p.World.UpdateWorld(*world)
					})
				})
			}
		})
	})
}

func miniField(sig *ui.Signal[string], placeholder string, width float32, target *string, world *roleplay.World, p Props) {
	f := ui.TextInput(sig).Placeholder(placeholder).Label(placeholder)
	kit.ApplyFieldSurface(f, design.RadiusTight).Style(style.Width(width), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
	f.OnChange(func() {
		*target = sig.Peek()
		p.World.UpdateWorld(*world)
	})
}

func miniIntField(sig *ui.Signal[string], placeholder string, target *int, world *roleplay.World, p Props) {
	f := ui.TextInput(sig).Placeholder(placeholder).Label(placeholder)
	kit.ApplyFieldSurface(f, design.RadiusTight).Style(style.Width(68), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), style.FontFeatures("tnum"), kit.TextInk())
	f.OnChange(func() {
		if v, err := strconv.Atoi(strings.TrimSpace(sig.Peek())); err == nil {
			*target = v
			p.World.UpdateWorld(*world)
		}
	})
}

func joinSpotNames(spots []roleplay.HidingSpot) string {
	names := make([]string, 0, len(spots))
	for _, s := range spots {
		names = append(names, cmp.Or(strings.TrimSpace(s.Name), s.ID))
	}
	return strings.Join(names, ", ")
}

func joinFacilityNames(facs []roleplay.Facility) string {
	names := make([]string, 0, len(facs))
	for _, f := range facs {
		names = append(names, cmp.Or(strings.TrimSpace(f.Name), f.ID))
	}
	return strings.Join(names, ", ")
}

func parseHidingSpots(locID, raw string) []roleplay.HidingSpot {
	var out []roleplay.HidingSpot
	for part := range strings.SplitSeq(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		out = append(out, roleplay.HidingSpot{ID: fmt.Sprintf("%s:spot:%d", locID, len(out)+1), Name: name})
	}
	return out
}

func parseFacilities(locID, raw string) []roleplay.Facility {
	var out []roleplay.Facility
	for part := range strings.SplitSeq(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		out = append(out, roleplay.Facility{ID: fmt.Sprintf("%s:fac:%d", locID, len(out)+1), Name: name})
	}
	return out
}
