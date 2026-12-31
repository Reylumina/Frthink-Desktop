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

var (
	scheduleSlots = []string{"上午", "下午", "傍晚", "深夜"}
	arcStatuses   = []string{"ACTIVE", "PAUSED", "COMPLETED"}
)

func renderCastConfigCard(p Props) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		ui.Text("演绎角色").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), kit.TextInk())
		if len(p.Characters) == 0 {
			ui.Text("暂无角色卡，请在世界设定中新建角色。").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
			return
		}
		world := activeWorld(p)
		for i := range p.Characters {
			renderCastCharacterRow(p, &p.Characters[i], world)
		}
	})
}

func renderCastCharacterRow(p Props, ch *models.CharacterCard, world roleplay.World) {
	charID := ch.ID
	intentSig := ui.NewSignal(ch.InitialIntent)
	variantsOpen := ui.NewSignal(false)
	scheduleOpen := ui.NewSignal(false)

	var portraitSrc ui.ImageSource
	if p.ResolveImage != nil && strings.TrimSpace(ch.PortraitPath) != "" {
		portraitSrc = p.ResolveImage(strings.TrimSpace(ch.PortraitPath))
	}

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space2),
		kit.BgField(),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space3), style.Align(style.Center)).Children(func() {
			if portraitSrc != nil {
				ui.Image(func() ui.ImageSource { return portraitSrc }).Fit(ui.Cover).Style(
					style.Width(40),
					style.Height(52),
					style.Radius(design.RadiusTight),
				)
			}
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(cmp.Or(strings.TrimSpace(ch.Name), ch.ID)).Style(
					style.FontSize(design.TypeSmallSize),
					style.FontWeight(600),
					kit.TextInk(),
				)
				if bp := strings.TrimSpace(ch.PortraitPath); bp != "" {
					ui.Text(filepath.Base(bp)).Style(style.FontSize(design.TypeCaptionSize), style.MaxLines(1), kit.TextMuted())
				} else {
					ui.Text("未设置立绘").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
				}
			})
			kit.QuietButton("选立绘").OnClick(func() {
				if p.OnPickCharacterPortrait != nil {
					p.OnPickCharacterPortrait(charID)
				}
			})
			if strings.TrimSpace(ch.PortraitPath) != "" {
				kit.QuietButton("清除").OnClick(func() {
					ch.PortraitPath = ""
					bumpCharacters(p)
				})
			}
		})

		intentField := ui.TextInput(intentSig).Placeholder("初始意图（进入演绎时的默认目标）").Label("初始意图 " + charID)
		kit.ApplyFieldSurface(intentField, design.RadiusTight).Style(
			style.Width(style.Fill),
			style.Height(design.ControlHeight),
			style.Padding(0, design.Space2),
			style.FontSize(design.TypeCaptionSize),
			kit.TextInk(),
		)
		intentField.OnChange(func() {
			ch.InitialIntent = intentSig.Peek()
			if p.OnCharactersChanged != nil {
				p.OnCharactersChanged()
			}
		})

		kit.Collapsible(fmt.Sprintf("差分立绘（%d）", len(ch.PortraitVariants)), variantsOpen, func() {
			for vi := range ch.PortraitVariants {
				renderPortraitVariantRow(p, ch, vi)
			}
			kit.QuietButton("添加差分").OnClick(func() {
				ch.PortraitVariants = append(ch.PortraitVariants, models.PortraitVariant{
					ID:    models.NewID(),
					Label: fmt.Sprintf("差分 %d", len(ch.PortraitVariants)+1),
				})
				bumpCharacters(p)
			})
		})

		kit.Collapsible(fmt.Sprintf("日程表（%d）", len(ch.Schedule)), scheduleOpen, func() {
			locOpts := make([]string, 0, len(world.Locations)+1)
			locOpts = append(locOpts, "")
			for _, loc := range world.Locations {
				locOpts = append(locOpts, loc.ID)
			}
			for si := range ch.Schedule {
				renderScheduleSlotRow(p, ch, si, world, locOpts)
			}
			kit.QuietButton("添加日程").OnClick(func() {
				ch.Schedule = append(ch.Schedule, models.CharacterScheduleSlot{Slot: "上午"})
				bumpCharacters(p)
			})
		})
	})
}

func renderPortraitVariantRow(p Props, ch *models.CharacterCard, idx int) {
	pv := &ch.PortraitVariants[idx]
	labelSig := ui.NewSignal(pv.Label)
	triggerSig := ui.NewSignal(pv.Trigger)
	charID, varID := ch.ID, pv.ID

	var src ui.ImageSource
	if p.ResolveImage != nil && strings.TrimSpace(pv.PortraitPath) != "" {
		src = p.ResolveImage(strings.TrimSpace(pv.PortraitPath))
	}

	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		if src != nil {
			ui.Image(func() ui.ImageSource { return src }).Fit(ui.Cover).Style(style.Width(28), style.Height(36), style.Radius(design.RadiusTight))
		}
		lf := ui.TextInput(labelSig).Placeholder("标签（如微笑）").Label("差分标签 " + varID)
		kit.ApplyFieldSurface(lf, design.RadiusTight).Style(style.Width(110), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		lf.OnChange(func() {
			pv.Label = labelSig.Peek()
			if p.OnCharactersChanged != nil {
				p.OnCharactersChanged()
			}
		})
		tf := ui.TextInput(triggerSig).Placeholder("触发条件").Label("差分触发 " + varID)
		kit.ApplyFieldSurface(tf, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		tf.OnChange(func() {
			pv.Trigger = triggerSig.Peek()
			if p.OnCharactersChanged != nil {
				p.OnCharactersChanged()
			}
		})
		kit.QuietButton("选图").OnClick(func() {
			if p.OnPickVariantPortrait != nil {
				p.OnPickVariantPortrait(charID, varID)
			}
		})
		kit.DangerAction("删除").OnClick(func() {
			ch.PortraitVariants = slices.Delete(ch.PortraitVariants, idx, idx+1)
			bumpCharacters(p)
		})
	})
}

func renderScheduleSlotRow(p Props, ch *models.CharacterCard, idx int, world roleplay.World, locOpts []string) {
	sc := &ch.Schedule[idx]
	actSig := ui.NewSignal(sc.Activity)
	prevSlot, prevLoc := sc.Slot, sc.LocationID

	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.SelectField(&sc.Slot, scheduleSlots, func(s string) string { return s }, 88, design.ControlHeight, func() {
			if sc.Slot != prevSlot {
				prevSlot = sc.Slot
				bumpCharacters(p)
			}
		})
		kit.SelectField(&sc.LocationID, locOpts, func(id string) string {
			if id == "" {
				return "未指定地点"
			}
			return locationName(world, id)
		}, 140, design.ControlHeight, func() {
			if sc.LocationID != prevLoc {
				prevLoc = sc.LocationID
				bumpCharacters(p)
			}
		})
		af := ui.TextInput(actSig).Placeholder("日程活动…").Label("日程活动 " + ch.ID)
		kit.ApplyFieldSurface(af, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		af.OnChange(func() {
			sc.Activity = actSig.Peek()
			if p.OnCharactersChanged != nil {
				p.OnCharactersChanged()
			}
		})
		kit.DangerAction("删除").OnClick(func() {
			ch.Schedule = slices.Delete(ch.Schedule, idx, idx+1)
			bumpCharacters(p)
		})
	})
}

func renderArcsEventsConfigCard(p Props, world *roleplay.World) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("剧情弧与预设事件").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
			kit.QuietButton("新建剧情弧").OnClick(func() {
				world.StoryArcs = append(world.StoryArcs, roleplay.StoryArc{
					ID:     fmt.Sprintf("arc:%d", len(world.StoryArcs)+1),
					Title:  fmt.Sprintf("新剧情弧 %d", len(world.StoryArcs)+1),
					Status: "ACTIVE",
				})
				bumpRev(p)
			})
			kit.QuietButton("新建事件").OnClick(func() {
				locID := world.PlayerLocationID
				if locID == "" && len(world.Locations) > 0 {
					locID = world.Locations[0].ID
				}
				world.PresetEvents = append(world.PresetEvents, roleplay.SceneEvent{
					ID:         fmt.Sprintf("ev:%d", len(world.PresetEvents)+1),
					Label:      fmt.Sprintf("新事件 %d", len(world.PresetEvents)+1),
					LocationID: locID,
				})
				bumpRev(p)
			})
		})

		if len(world.StoryArcs) == 0 && len(world.PresetEvents) == 0 {
			ui.Text("暂无剧情弧或预设事件").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
			return
		}
		for i := range world.StoryArcs {
			renderStoryArcRow(p, world, i)
		}
		for i := range world.PresetEvents {
			renderPresetEventRow(p, world, i)
		}
	})
}

func renderStoryArcRow(p Props, world *roleplay.World, idx int) {
	arc := &world.StoryArcs[idx]
	titleSig := ui.NewSignal(arc.Title)
	prevStatus := arc.Status

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space2),
		kit.BgField(),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			tf := ui.TextInput(titleSig).Placeholder("剧情弧标题").Label("剧情弧标题 " + arc.ID)
			kit.ApplyFieldSurface(tf, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeSmallSize), kit.TextInk())
			tf.OnChange(func() {
				arc.Title = titleSig.Peek()
				if p.OnWorldConfigChanged != nil {
					p.OnWorldConfigChanged()
				}
			})
			kit.SelectField(&arc.Status, arcStatuses, func(s string) string { return s }, 120, design.ControlHeight, func() {
				if arc.Status != prevStatus {
					prevStatus = arc.Status
					bumpRev(p)
				}
			})
			kit.QuietButton("加阶段").OnClick(func() {
				arc.Stages = append(arc.Stages, roleplay.ArcStage{
					ID:    fmt.Sprintf("%s:st:%d", arc.ID, len(arc.Stages)+1),
					Title: fmt.Sprintf("阶段 %d", len(arc.Stages)+1),
				})
				bumpRev(p)
			})
			kit.DangerAction("删除").OnClick(func() {
				world.StoryArcs = slices.Delete(world.StoryArcs, idx, idx+1)
				bumpRev(p)
			})
		})
		for si := range arc.Stages {
			st := &arc.Stages[si]
			stTitleSig := ui.NewSignal(st.Title)
			stGoalSig := ui.NewSignal(st.Goal)
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				sf := ui.TextInput(stTitleSig).Placeholder("阶段标题").Label("阶段标题 " + st.ID)
				kit.ApplyFieldSurface(sf, design.RadiusTight).Style(style.Width(130), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
				sf.OnChange(func() {
					st.Title = stTitleSig.Peek()
					if p.OnWorldConfigChanged != nil {
						p.OnWorldConfigChanged()
					}
				})
				gf := ui.TextInput(stGoalSig).Placeholder("阶段目标").Label("阶段目标 " + st.ID)
				kit.ApplyFieldSurface(gf, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
				gf.OnChange(func() {
					st.Goal = stGoalSig.Peek()
					if p.OnWorldConfigChanged != nil {
						p.OnWorldConfigChanged()
					}
				})
				kit.DangerAction("删除").OnClick(func() {
					arc.Stages = slices.Delete(arc.Stages, si, si+1)
					bumpRev(p)
				})
			})
		}
	})
}

func renderPresetEventRow(p Props, world *roleplay.World, idx int) {
	ev := &world.PresetEvents[idx]
	labelSig := ui.NewSignal(ev.Label)
	summarySig := ui.NewSignal(ev.Summary)
	resolved := slices.Contains(world.ResolvedEventIDs, ev.ID)
	resolvedSig := ui.NewSignal(resolved)
	prevLoc := ev.LocationID

	locOpts := make([]string, 0, len(world.Locations)+1)
	locOpts = append(locOpts, "")
	for _, loc := range world.Locations {
		locOpts = append(locOpts, loc.ID)
	}

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space2),
		kit.BgField(),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			lf := ui.TextInput(labelSig).Placeholder("事件标题").Label("事件标题 " + ev.ID)
			kit.ApplyFieldSurface(lf, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeSmallSize), kit.TextInk())
			lf.OnChange(func() {
				ev.Label = labelSig.Peek()
				if p.OnWorldConfigChanged != nil {
					p.OnWorldConfigChanged()
				}
			})
			kit.SelectField(&ev.LocationID, locOpts, func(id string) string {
				if id == "" {
					return "未指定地点"
				}
				return locationName(*world, id)
			}, 130, design.ControlHeight, func() {
				if ev.LocationID != prevLoc {
					prevLoc = ev.LocationID
					bumpRev(p)
				}
			})
			kit.SwitchSignal(resolvedSig, "已处理", func(on bool) {
				if on {
					roleplay.ResolveEvent(world, ev.ID)
				} else if ri := slices.Index(world.ResolvedEventIDs, ev.ID); ri >= 0 {
					world.ResolvedEventIDs = slices.Delete(world.ResolvedEventIDs, ri, ri+1)
				}
				bumpRev(p)
			})
			ui.Text("已处理").Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())
			kit.DangerAction("删除").OnClick(func() {
				world.PresetEvents = slices.Delete(world.PresetEvents, idx, idx+1)
				bumpRev(p)
			})
		})
		sf := ui.TextInput(summarySig).Placeholder("事件描述…").Label("事件描述 " + ev.ID)
		kit.ApplyFieldSurface(sf, design.RadiusTight).Style(style.Width(style.Fill), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		sf.OnChange(func() {
			ev.Summary = summarySig.Peek()
			if p.OnWorldConfigChanged != nil {
				p.OnWorldConfigChanged()
			}
		})
	})
}

func renderVariablesConfigCard(p Props, world *roleplay.World) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("变量").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
			kit.QuietButton("新建变量").OnClick(func() {
				id := fmt.Sprintf("var:%d", len(world.Variables)+1)
				world.Variables = append(world.Variables, roleplay.SceneVariable{
					ID:   id,
					Name: fmt.Sprintf("新变量 %d", len(world.Variables)+1),
				})
				bumpRev(p)
			})
		})
		if len(world.Variables) == 0 {
			ui.Text("暂无变量").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
			return
		}
		for i := range world.Variables {
			v := &world.Variables[i]
			nameSig := ui.NewSignal(v.Name)
			valSig := ui.NewSignal(v.Value)
			allowedSig := ui.NewSignal(strings.Join(v.Allowed, ", "))
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				miniField(nameSig, "变量名", 110, func(s string) { v.Name = s }, p)
				miniField(valSig, "当前值", 100, func(s string) { v.Value = s }, p)
				af := ui.TextInput(allowedSig).Placeholder("可选值（逗号分隔）").Label("变量可选值 " + v.ID)
				kit.ApplyFieldSurface(af, design.RadiusTight).Style(
					style.Grow(1),
					style.Height(design.ControlHeight),
					style.Padding(0, design.Space2),
					style.FontSize(design.TypeCaptionSize),
					kit.TextInk(),
				)
				af.OnChange(func() {
					v.Allowed = splitCommaList(allowedSig.Peek())
					if p.OnWorldConfigChanged != nil {
						p.OnWorldConfigChanged()
					}
				})
				kit.DangerAction("删除").OnClick(func() {
					world.Variables = slices.Delete(world.Variables, i, i+1)
					bumpRev(p)
				})
			})
		}
	})
}

func renderActionsConfigCard(p Props, world *roleplay.World) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("全局行动").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
			kit.QuietButton("新建全局行动").OnClick(func() {
				id := fmt.Sprintf("act:%d", len(world.GlobalActions)+1)
				world.GlobalActions = append(world.GlobalActions, roleplay.SceneAction{
					ID:    id,
					Label: fmt.Sprintf("新行动 %d", len(world.GlobalActions)+1),
				})
				bumpRev(p)
			})
		})
		if len(world.GlobalActions) == 0 {
			ui.Text("暂无全局行动").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
			return
		}
		for i := range world.GlobalActions {
			renderSceneActionRow(p, &world.GlobalActions[i], "全局行动", func() {
				world.GlobalActions = slices.Delete(world.GlobalActions, i, i+1)
				bumpRev(p)
			})
		}
	})
}

func renderLocationActionsSection(p Props, loc *roleplay.Location) {
	open := ui.NewSignal(len(loc.Actions) > 0)
	kit.Collapsible(fmt.Sprintf("局部行动（%d）", len(loc.Actions)), open, func() {
		for i := range loc.Actions {
			renderSceneActionRow(p, &loc.Actions[i], "局部行动", func() {
				loc.Actions = slices.Delete(loc.Actions, i, i+1)
				bumpRev(p)
			})
		}
		kit.QuietButton("添加行动").OnClick(func() {
			id := fmt.Sprintf("%s:act:%d", loc.ID, len(loc.Actions)+1)
			loc.Actions = append(loc.Actions, roleplay.SceneAction{
				ID:    id,
				Label: fmt.Sprintf("行动 %d", len(loc.Actions)+1),
			})
			bumpRev(p)
		})
	})
}

func renderSceneActionRow(p Props, act *roleplay.SceneAction, kind string, onDelete func()) {
	labelSig := ui.NewSignal(act.Label)
	descSig := ui.NewSignal(act.Description)
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		lf := ui.TextInput(labelSig).Placeholder("行动名称").Label(kind + "名称 " + act.ID)
		kit.ApplyFieldSurface(lf, design.RadiusTight).Style(
			style.Width(130),
			style.Height(design.ControlHeight),
			style.Padding(0, design.Space2),
			style.FontSize(design.TypeCaptionSize),
			kit.TextInk(),
		)
		lf.OnChange(func() {
			act.Label = labelSig.Peek()
			if p.OnWorldConfigChanged != nil {
				p.OnWorldConfigChanged()
			}
		})
		df := ui.TextInput(descSig).Placeholder("行动描述…").Label(kind + "描述 " + act.ID)
		kit.ApplyFieldSurface(df, design.RadiusTight).Style(
			style.Grow(1),
			style.Height(design.ControlHeight),
			style.Padding(0, design.Space2),
			style.FontSize(design.TypeCaptionSize),
			kit.TextInk(),
		)
		df.OnChange(func() {
			act.Description = descSig.Peek()
			if p.OnWorldConfigChanged != nil {
				p.OnWorldConfigChanged()
			}
		})
		kit.DangerAction("删除").OnClick(onDelete)
	})
}

func renderRelationshipEdgesSection(p Props, world *roleplay.World) {
	kit.HairlineRule()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text("关系初始边").Style(style.FontSize(design.TypeSmallSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
		kit.QuietButton("新建关系边").OnClick(func() {
			src, tgt := "", ""
			if len(p.Characters) > 0 {
				src = p.Characters[0].ID
			}
			if len(p.Characters) > 1 {
				tgt = p.Characters[1].ID
			}
			values := map[string]int{}
			if len(world.Relationships.Dimensions) > 0 {
				d := world.Relationships.Dimensions[0]
				values[d.ID] = d.Initial
			}
			world.Relationships.Edges = append(world.Relationships.Edges, roleplay.RelationshipEdge{
				SourceID: src,
				TargetID: tgt,
				Values:   values,
				Revealed: true,
			})
			bumpRev(p)
		})
	})
	if len(world.Relationships.Edges) == 0 {
		ui.Text("暂无关系初始边").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
		return
	}
	dimOpts := make([]string, len(world.Relationships.Dimensions))
	for i, d := range world.Relationships.Dimensions {
		dimOpts[i] = d.ID
	}
	dimLabel := func(id string) string {
		for _, d := range world.Relationships.Dimensions {
			if d.ID == id {
				return cmp.Or(strings.TrimSpace(d.Name), d.ID)
			}
		}
		return id
	}
	for i := range world.Relationships.Edges {
		edge := &world.Relationships.Edges[i]
		srcSig := ui.NewSignal(edge.SourceID)
		tgtSig := ui.NewSignal(edge.TargetID)
		dimID := ""
		if len(dimOpts) > 0 {
			dimID = dimOpts[0]
			for id := range edge.Values {
				if slices.Contains(dimOpts, id) {
					dimID = id
					break
				}
			}
		}
		val := 0
		if edge.Values != nil {
			val = edge.Values[dimID]
		}
		valSig := ui.NewSignal(strconv.Itoa(val))
		prevDim := dimID
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			miniField(srcSig, "起点角色", 100, func(s string) { edge.SourceID = s }, p)
			ui.Text("→").Style(style.FontSize(design.TypeSmallSize), kit.TextMuted())
			miniField(tgtSig, "目标角色", 100, func(s string) { edge.TargetID = s }, p)
			if len(dimOpts) > 0 {
				kit.SelectField(&dimID, dimOpts, dimLabel, 110, design.ControlHeight, func() {
					if dimID != prevDim {
						prevDim = dimID
						if edge.Values == nil {
							edge.Values = map[string]int{}
						}
						valSig.Set(strconv.Itoa(edge.Values[dimID]))
					}
				})
			}
			vf := ui.TextInput(valSig).Placeholder("初始值").Label("关系初始值")
			kit.ApplyFieldSurface(vf, design.RadiusTight).Style(
				style.Width(68),
				style.Height(design.ControlHeight),
				style.Padding(0, design.Space2),
				style.FontSize(design.TypeCaptionSize),
				style.FontFeatures("tnum"),
				kit.TextInk(),
			)
			vf.OnChange(func() {
				if v, err := strconv.Atoi(strings.TrimSpace(valSig.Peek())); err == nil {
					if edge.Values == nil {
						edge.Values = map[string]int{}
					}
					if dimID != "" {
						edge.Values[dimID] = v
					}
					if p.OnWorldConfigChanged != nil {
						p.OnWorldConfigChanged()
					}
				}
			})
			kit.DangerAction("删除").OnClick(func() {
				world.Relationships.Edges = slices.Delete(world.Relationships.Edges, i, i+1)
				bumpRev(p)
			})
		})
	}
}

func splitCommaList(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
