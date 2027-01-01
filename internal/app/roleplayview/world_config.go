package roleplayview

import (
	"cmp"
	"fmt"
	"path/filepath"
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
	var sameArea, crossArea []roleplay.Location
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

	ui.ScrollView().Scrollbars(true).KeepScrollbars(false).Style(kit.FillScrollStyle).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(design.Space4, design.Space6, design.Space6, design.Space6),
			style.Gap(design.Space4),
		).Children(func() {
			if len(sameArea) == 0 && len(crossArea) == 0 {
				kit.CardMaterial().Style(style.Width(style.Fill)).Children(func() {
					kit.EmptyState(
						kit.IconGlobe,
						"暂无可前往地点",
						"在演绎配置中添加更多地点后即可移动。",
						"前往演绎配置",
						func() { p.Tab.Set(TabConfig) },
					)
				})
				return
			}
			if len(sameArea) > 0 {
				renderDestinationGroup(p, world, "同一区域（即时）", sameArea)
			}
			if len(crossArea) > 0 {
				renderDestinationGroup(p, world, "跨区域", crossArea)
			}
		})
	})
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

	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
			ui.Text("基础配置").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
			kit.SwitchSignal(enabledSig, "演绎启用", func(on bool) {
				world.Enabled = on
				p.World.UpdateWorld(*world)
			})
			ui.Text("演绎启用").Style(style.FontSize(design.TypeSmallSize), kit.TextInk())
		})

		charOpts := make([]string, 0, len(characters)+1)
		charOpts = append(charOpts, "")
		for _, ch := range characters {
			charOpts = append(charOpts, ch.ID)
		}
		ui.Row().Style(kit.FormRowStyle).Children(func() {
			ui.Text("扮演角色").Style(style.Width(84), style.FontSize(design.TypeSmallSize), kit.TextMuted())
			prevChar := world.PlayerCharacterID
			kit.SelectField(&world.PlayerCharacterID, charOpts, func(id string) string {
				if id == "" {
					return "默认（主角视角）"
				}
				return characterName(characters, id)
			}, 0, design.ControlHeightComfort, func() {
				if world.PlayerCharacterID != prevChar {
					prevChar = world.PlayerCharacterID
					p.World.UpdateWorld(*world)
				}
			})
		})

		locOpts := make([]string, 0, len(world.Locations)+1)
		locOpts = append(locOpts, "")
		for _, loc := range world.Locations {
			locOpts = append(locOpts, loc.ID)
		}
		ui.Row().Style(kit.FormRowStyle).Children(func() {
			ui.Text("开局地点").Style(style.Width(84), style.FontSize(design.TypeSmallSize), kit.TextMuted())
			prevLoc := world.StartLocationID
			kit.SelectField(&world.StartLocationID, locOpts, func(id string) string {
				if id == "" {
					return "未指定"
				}
				return locationName(*world, id)
			}, 0, design.ControlHeightComfort, func() {
				if world.StartLocationID != prevLoc {
					prevLoc = world.StartLocationID
					p.World.UpdateWorld(*world)
				}
			})
		})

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
			world.GlobalRules = rulesSig.Peek()
			p.World.UpdateWorld(*world)
		})

		kit.Collapsible(fmt.Sprintf("后台记录（%d）", len(world.BackgroundRecords)), recordsOpen, func() {
			if len(world.BackgroundRecords) == 0 {
				ui.Text("暂无后台记录").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
				return
			}
			for _, rec := range world.BackgroundRecords {
				ui.Text(fmt.Sprintf("%s · %s", rec.Time, rec.Summary)).Style(
					style.FontSize(design.TypeCaptionSize),
					style.LineHeight(design.TypeCaptionLine),
					kit.TextMuted(),
				)
			}
		})
	})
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

	parentOpts := make([]string, 0, len(world.Locations))
	parentOpts = append(parentOpts, "")
	for _, other := range world.Locations {
		if other.ID != loc.ID {
			parentOpts = append(parentOpts, other.ID)
		}
	}

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space2),
		kit.BgField(),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			nf := ui.TextInput(nameSig).Placeholder("地点名称").Label("地点名称 " + loc.ID)
			kit.ApplyFieldSurface(nf, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeSmallSize), kit.TextInk())
			nf.OnChange(func() {
				loc.Name = nameSig.Peek()
				p.World.UpdateWorld(*world)
			})
			prevParent := loc.ParentID
			kit.SelectField(&loc.ParentID, parentOpts, func(id string) string {
				if id == "" {
					return "无上级区域"
				}
				return locationName(*world, id)
			}, 160, design.ControlHeight, func() {
				if loc.ParentID != prevParent {
					prevParent = loc.ParentID
					p.World.UpdateWorld(*world)
				}
			})
			kit.DangerAction("删除").Disabled(len(world.Locations) <= 1).OnClick(func() {
				if len(world.Locations) <= 1 {
					return
				}
				world.Locations = append(world.Locations[:idx], world.Locations[idx+1:]...)
				p.World.UpdateWorld(*world)
			})
		})
		df := ui.TextInput(descSig).Placeholder("地点描述或背景路径…").Label("地点描述 " + loc.ID)
		kit.ApplyFieldSurface(df, design.RadiusTight).Style(style.Width(style.Fill), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		df.OnChange(func() {
			loc.BackgroundPath = descSig.Peek()
			p.World.UpdateWorld(*world)
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			bgLabel := "未设置背景图"
			if bp := strings.TrimSpace(loc.BackgroundPath); bp != "" {
				bgLabel = filepath.Base(bp)
			}
			ui.Text(bgLabel).Style(
				style.Grow(1),
				style.FontSize(design.TypeCaptionSize),
				style.MaxLines(1),
				kit.TextMuted(),
			)
			kit.QuietButton("选择背景图").OnClick(func() {
				p.World.PickLocationBackground(idx)
			})
			if strings.TrimSpace(loc.BackgroundPath) != "" {
				kit.QuietButton("清除背景").OnClick(func() {
					loc.BackgroundPath = ""
					p.World.UpdateWorld(*world)
				})
			}
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			sf := ui.TextInput(spotsSig).Placeholder("藏身处（逗号分隔）").Label("藏身处 " + loc.ID)
			kit.ApplyFieldSurface(sf, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
			sf.OnChange(func() {
				loc.HidingSpots = parseHidingSpots(loc.ID, spotsSig.Peek())
				p.World.UpdateWorld(*world)
			})
			ff := ui.TextInput(facsSig).Placeholder("设施（逗号分隔）").Label("设施 " + loc.ID)
			kit.ApplyFieldSurface(ff, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
			ff.OnChange(func() {
				loc.Facilities = parseFacilities(loc.ID, facsSig.Peek())
				p.World.UpdateWorld(*world)
			})
		})
		renderLocationActionsSection(p, world, loc)
	})
}

func renderRoutesConfigCard(p Props, world *roleplay.World) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("路线").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
			kit.QuietButton("新建路线").Disabled(len(world.Locations) < 2).OnClick(func() {
				world.Routes = append(world.Routes, roleplay.Route{FromID: world.Locations[0].ID, ToID: world.Locations[1].ID, CostSlots: 1})
				p.World.UpdateWorld(*world)
			})
		})
		if len(world.Routes) == 0 {
			ui.Text("暂无路线").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
			return
		}
		locOpts := make([]string, len(world.Locations))
		for i, loc := range world.Locations {
			locOpts[i] = loc.ID
		}
		costOpts := []int{0, 1, 2, 3}
		for i := range world.Routes {
			r := &world.Routes[i]
			prevFrom, prevTo, prevCost := r.FromID, r.ToID, r.CostSlots
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				kit.SelectField(&r.FromID, locOpts, func(id string) string { return locationName(*world, id) }, 0, design.ControlHeight, func() {
					if r.FromID != prevFrom {
						prevFrom = r.FromID
						p.World.UpdateWorld(*world)
					}
				}).Style(style.Grow(1))
				ui.Text("→").Style(style.FontSize(design.TypeSmallSize), kit.TextMuted())
				kit.SelectField(&r.ToID, locOpts, func(id string) string { return locationName(*world, id) }, 0, design.ControlHeight, func() {
					if r.ToID != prevTo {
						prevTo = r.ToID
						p.World.UpdateWorld(*world)
					}
				}).Style(style.Grow(1))
				kit.SelectField(&r.CostSlots, costOpts, func(c int) string {
					if c == 0 {
						return "即时（0 时段）"
					}
					return fmt.Sprintf("跨 %d 时段", c)
				}, 140, design.ControlHeight, func() {
					if r.CostSlots != prevCost {
						prevCost = r.CostSlots
						p.World.UpdateWorld(*world)
					}
				})
				kit.DangerAction("删除").OnClick(func() {
					world.Routes = append(world.Routes[:i], world.Routes[i+1:]...)
					p.World.UpdateWorld(*world)
				})
			})
		}
	})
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
