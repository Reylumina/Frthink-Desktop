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

func renderCastConfigCard(p Props, world *roleplay.World, characters []models.CharacterCard) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		ui.Text("演绎角色").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), kit.TextInk())
		if len(characters) == 0 {
			ui.Text("暂无角色卡，请在世界设定中新建角色。").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
			return
		}
		for i := range characters {
			renderCastCharacterRow(p, world, characters, i)
		}
	})
}

func renderCastCharacterRow(p Props, world *roleplay.World, characters []models.CharacterCard, idx int) {
	ch := &characters[idx]
	intentSig := ui.NewSignal(ch.InitialIntent)
	variantsOpen := ui.NewSignal(false)
	scheduleOpen := ui.NewSignal(false)
	var portraitSrc ui.ImageSource
	if path := strings.TrimSpace(ch.PortraitPath); path != "" {
		portraitSrc = p.Images.ResolveImage(path)
	}
	view := castCharacterView{
		props:       p,
		world:       world,
		characters:  characters,
		index:       idx,
		portraitSrc: portraitSrc,
	}

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space2),
		kit.BgField(),
	).Children(func() {
		view.renderHeader()
		view.renderIntentField(intentSig)
		view.renderVariantsCollapsible(variantsOpen)
		view.renderScheduleCollapsible(scheduleOpen)
	})
}

type castCharacterView struct {
	props       Props
	world       *roleplay.World
	characters  []models.CharacterCard
	index       int
	portraitSrc ui.ImageSource
}

func (v castCharacterView) character() *models.CharacterCard {
	return &v.characters[v.index]
}

func (v castCharacterView) renderHeader() {
	ch := v.character()
	charID := ch.ID
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space3), style.Align(style.Center)).Children(func() {
		if v.portraitSrc != nil {
			ui.Image(func() ui.ImageSource { return v.portraitSrc }).Fit(ui.Cover).Style(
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
			v.props.Cast.PickPortrait(charID, "")
		})
		if strings.TrimSpace(ch.PortraitPath) != "" {
			kit.QuietButton("清除").OnClick(func() {
				ch.PortraitPath = ""
				v.props.Cast.UpdateCharacters(v.characters)
			})
		}
	})
}

func (v castCharacterView) renderIntentField(intentSig *ui.Signal[string]) {
	ch := v.character()
	intentField := ui.TextInput(intentSig).Placeholder("初始意图（进入演绎时的默认目标）").Label("初始意图 " + ch.ID)
	kit.ApplyFieldSurface(intentField, design.RadiusTight).Style(
		style.Width(style.Fill),
		style.Height(design.ControlHeight),
		style.Padding(0, design.Space2),
		style.FontSize(design.TypeCaptionSize),
		kit.TextInk(),
	)
	intentField.OnChange(func() {
		ch.InitialIntent = intentSig.Peek()
		v.props.Cast.UpdateCharacters(v.characters)
	})
}

func (v castCharacterView) renderVariantsCollapsible(open *ui.Signal[bool]) {
	ch := v.character()
	kit.Collapsible(fmt.Sprintf("差分立绘（%d）", len(ch.PortraitVariants)), open, func() {
		for vi := range ch.PortraitVariants {
			renderPortraitVariantRow(v.props, v.characters, v.index, vi)
		}
		kit.QuietButton("添加差分").OnClick(func() {
			ch.PortraitVariants = append(ch.PortraitVariants, models.PortraitVariant{
				ID:    models.NewID(),
				Label: fmt.Sprintf("差分 %d", len(ch.PortraitVariants)+1),
			})
			v.props.Cast.UpdateCharacters(v.characters)
		})
	})
}

func (v castCharacterView) renderScheduleCollapsible(open *ui.Signal[bool]) {
	ch := v.character()
	kit.Collapsible(fmt.Sprintf("日程表（%d）", len(ch.Schedule)), open, func() {
		locOpts := append([]string{""}, optionIDs(v.world.Locations, func(loc roleplay.Location) string { return loc.ID })...)
		for si := range ch.Schedule {
			renderScheduleSlotRow(v.props, v.world, v.characters, v.index, si, locOpts)
		}
		kit.QuietButton("添加日程").OnClick(func() {
			ch.Schedule = append(ch.Schedule, models.CharacterScheduleSlot{Slot: "上午"})
			v.props.Cast.UpdateCharacters(v.characters)
		})
	})
}

func renderPortraitVariantRow(p Props, characters []models.CharacterCard, charIdx, idx int) {
	ch := &characters[charIdx]
	pv := &ch.PortraitVariants[idx]
	labelSig := ui.NewSignal(pv.Label)
	triggerSig := ui.NewSignal(pv.Trigger)
	charID, varID := ch.ID, pv.ID

	var src ui.ImageSource
	if path := strings.TrimSpace(pv.PortraitPath); path != "" {
		src = p.Images.ResolveImage(path)
	}

	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		if src != nil {
			ui.Image(func() ui.ImageSource { return src }).Fit(ui.Cover).Style(style.Width(28), style.Height(36), style.Radius(design.RadiusTight))
		}
		lf := ui.TextInput(labelSig).Placeholder("标签（如微笑）").Label("差分标签 " + varID)
		kit.ApplyFieldSurface(lf, design.RadiusTight).Style(style.Width(110), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		lf.OnChange(func() {
			pv.Label = labelSig.Peek()
			p.Cast.UpdateCharacters(characters)
		})
		tf := ui.TextInput(triggerSig).Placeholder("触发条件").Label("差分触发 " + varID)
		kit.ApplyFieldSurface(tf, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		tf.OnChange(func() {
			pv.Trigger = triggerSig.Peek()
			p.Cast.UpdateCharacters(characters)
		})
		kit.QuietButton("选图").OnClick(func() {
			p.Cast.PickPortrait(charID, varID)
		})
		kit.DangerAction("删除").OnClick(func() {
			ch.PortraitVariants = slices.Delete(ch.PortraitVariants, idx, idx+1)
			p.Cast.UpdateCharacters(characters)
		})
	})
}

func renderScheduleSlotRow(p Props, world *roleplay.World, characters []models.CharacterCard, charIdx, idx int, locOpts []string) {
	ch := &characters[charIdx]
	sc := &ch.Schedule[idx]
	actSig := ui.NewSignal(sc.Activity)
	prevSlot, prevLoc := sc.Slot, sc.LocationID

	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.SelectField(&sc.Slot, scheduleSlots, func(s string) string { return s }, 88, design.ControlHeight, func() {
			if sc.Slot != prevSlot {
				prevSlot = sc.Slot
				p.Cast.UpdateCharacters(characters)
			}
		})
		kit.SelectField(&sc.LocationID, locOpts, func(id string) string {
			if id == "" {
				return "未指定地点"
			}
			return locationName(*world, id)
		}, 140, design.ControlHeight, func() {
			if sc.LocationID != prevLoc {
				prevLoc = sc.LocationID
				p.Cast.UpdateCharacters(characters)
			}
		})
		af := ui.TextInput(actSig).Placeholder("日程活动…").Label("日程活动 " + ch.ID)
		kit.ApplyFieldSurface(af, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		af.OnChange(func() {
			sc.Activity = actSig.Peek()
			p.Cast.UpdateCharacters(characters)
		})
		kit.DangerAction("删除").OnClick(func() {
			ch.Schedule = slices.Delete(ch.Schedule, idx, idx+1)
			p.Cast.UpdateCharacters(characters)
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
				p.World.UpdateWorld(*world)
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
				p.World.UpdateWorld(*world)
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
				p.World.UpdateWorld(*world)
			})
			kit.SelectField(&arc.Status, arcStatuses, func(s string) string { return s }, 120, design.ControlHeight, func() {
				if arc.Status != prevStatus {
					prevStatus = arc.Status
					p.World.UpdateWorld(*world)
				}
			})
			kit.QuietButton("加阶段").OnClick(func() {
				arc.Stages = append(arc.Stages, roleplay.ArcStage{
					ID:    fmt.Sprintf("%s:st:%d", arc.ID, len(arc.Stages)+1),
					Title: fmt.Sprintf("阶段 %d", len(arc.Stages)+1),
				})
				p.World.UpdateWorld(*world)
			})
			kit.DangerAction("删除").OnClick(func() {
				world.StoryArcs = slices.Delete(world.StoryArcs, idx, idx+1)
				p.World.UpdateWorld(*world)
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
					p.World.UpdateWorld(*world)
				})
				gf := ui.TextInput(stGoalSig).Placeholder("阶段目标").Label("阶段目标 " + st.ID)
				kit.ApplyFieldSurface(gf, design.RadiusTight).Style(style.Grow(1), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
				gf.OnChange(func() {
					st.Goal = stGoalSig.Peek()
					p.World.UpdateWorld(*world)
				})
				kit.DangerAction("删除").OnClick(func() {
					arc.Stages = slices.Delete(arc.Stages, si, si+1)
					p.World.UpdateWorld(*world)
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
				p.World.UpdateWorld(*world)
			})
			kit.SelectField(&ev.LocationID, locOpts, func(id string) string {
				if id == "" {
					return "未指定地点"
				}
				return locationName(*world, id)
			}, 130, design.ControlHeight, func() {
				if ev.LocationID != prevLoc {
					prevLoc = ev.LocationID
					p.World.UpdateWorld(*world)
				}
			})
			kit.SwitchSignal(resolvedSig, "已处理", func(on bool) {
				if on {
					roleplay.ResolveEvent(world, ev.ID)
				} else if ri := slices.Index(world.ResolvedEventIDs, ev.ID); ri >= 0 {
					world.ResolvedEventIDs = slices.Delete(world.ResolvedEventIDs, ri, ri+1)
				}
				p.World.UpdateWorld(*world)
			})
			ui.Text("已处理").Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())
			kit.DangerAction("删除").OnClick(func() {
				world.PresetEvents = slices.Delete(world.PresetEvents, idx, idx+1)
				p.World.UpdateWorld(*world)
			})
		})
		sf := ui.TextInput(summarySig).Placeholder("事件描述…").Label("事件描述 " + ev.ID)
		kit.ApplyFieldSurface(sf, design.RadiusTight).Style(style.Width(style.Fill), style.Height(design.ControlHeight), style.Padding(0, design.Space2), style.FontSize(design.TypeCaptionSize), kit.TextInk())
		sf.OnChange(func() {
			ev.Summary = summarySig.Peek()
			p.World.UpdateWorld(*world)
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
				p.World.UpdateWorld(*world)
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
				miniField(nameSig, "变量名", 110, &v.Name, world, p)
				miniField(valSig, "当前值", 100, &v.Value, world, p)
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
					p.World.UpdateWorld(*world)
				})
				kit.DangerAction("删除").OnClick(func() {
					world.Variables = slices.Delete(world.Variables, i, i+1)
					p.World.UpdateWorld(*world)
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
				p.World.UpdateWorld(*world)
			})
		})
		if len(world.GlobalActions) == 0 {
			ui.Text("暂无全局行动").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
			return
		}
		for i := range world.GlobalActions {
			renderSceneActionRow(p, world, &world.GlobalActions, i, "全局行动")
		}
	})
}

func renderLocationActionsSection(p Props, world *roleplay.World, loc *roleplay.Location) {
	open := ui.NewSignal(len(loc.Actions) > 0)
	kit.Collapsible(fmt.Sprintf("局部行动（%d）", len(loc.Actions)), open, func() {
		for i := range loc.Actions {
			renderSceneActionRow(p, world, &loc.Actions, i, "局部行动")
		}
		kit.QuietButton("添加行动").OnClick(func() {
			id := fmt.Sprintf("%s:act:%d", loc.ID, len(loc.Actions)+1)
			loc.Actions = append(loc.Actions, roleplay.SceneAction{
				ID:    id,
				Label: fmt.Sprintf("行动 %d", len(loc.Actions)+1),
			})
			p.World.UpdateWorld(*world)
		})
	})
}

func renderSceneActionRow(p Props, world *roleplay.World, items *[]roleplay.SceneAction, idx int, kind string) {
	act := &(*items)[idx]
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
			p.World.UpdateWorld(*world)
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
			p.World.UpdateWorld(*world)
		})
		kit.DangerAction("删除").OnClick(func() {
			*items = slices.Delete(*items, idx, idx+1)
			p.World.UpdateWorld(*world)
		})
	})
}

func renderRelationshipEdgesSection(p Props, world *roleplay.World, characters []models.CharacterCard) {
	renderRelationshipEdgesHeader(p, world, characters)
	if len(world.Relationships.Edges) == 0 {
		ui.Text("暂无关系初始边").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
		return
	}
	dimOpts := relationshipDimensionIDs(world.Relationships.Dimensions)
	dimLabel := relationshipDimensionLabeler(world.Relationships.Dimensions)
	for i := range world.Relationships.Edges {
		renderRelationshipEdgeRow(p, world, i, dimOpts, dimLabel)
	}
}

func renderRelationshipEdgesHeader(p Props, world *roleplay.World, characters []models.CharacterCard) {
	kit.HairlineRule()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text("关系初始边").Style(style.FontSize(design.TypeSmallSize), style.FontWeight(600), style.Grow(1), kit.TextInk())
		kit.QuietButton("新建关系边").OnClick(func() {
			appendRelationshipEdge(p, world, characters)
		})
	})
}

func appendRelationshipEdge(p Props, world *roleplay.World, characters []models.CharacterCard) {
	src, tgt := "", ""
	if len(characters) > 0 {
		src = characters[0].ID
	}
	if len(characters) > 1 {
		tgt = characters[1].ID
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
	p.World.UpdateWorld(*world)
}

func relationshipDimensionIDs(dims []roleplay.RelationshipDimension) []string {
	dimOpts := make([]string, len(dims))
	for i, d := range dims {
		dimOpts[i] = d.ID
	}
	return dimOpts
}

func relationshipDimensionLabeler(dims []roleplay.RelationshipDimension) func(string) string {
	return func(id string) string {
		for _, d := range dims {
			if d.ID == id {
				return cmp.Or(strings.TrimSpace(d.Name), d.ID)
			}
		}
		return id
	}
}

func relationshipEdgeDimension(edge *roleplay.RelationshipEdge, dimOpts []string) string {
	if len(dimOpts) == 0 {
		return ""
	}
	for id := range edge.Values {
		if slices.Contains(dimOpts, id) {
			return id
		}
	}
	return dimOpts[0]
}

func renderRelationshipEdgeRow(p Props, world *roleplay.World, idx int, dimOpts []string, dimLabel func(string) string) {
	edge := &world.Relationships.Edges[idx]
	srcSig := ui.NewSignal(edge.SourceID)
	tgtSig := ui.NewSignal(edge.TargetID)
	dimID := relationshipEdgeDimension(edge, dimOpts)
	valSig := ui.NewSignal(strconv.Itoa(edge.Values[dimID]))
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		miniField(srcSig, "起点角色", 100, &edge.SourceID, world, p)
		ui.Text("→").Style(style.FontSize(design.TypeSmallSize), kit.TextMuted())
		miniField(tgtSig, "目标角色", 100, &edge.TargetID, world, p)
		renderRelationshipEdgeDimensionSelect(edge, dimOpts, dimLabel, &dimID, valSig)
		renderRelationshipEdgeValueInput(p, world, edge, &dimID, valSig)
		kit.DangerAction("删除").OnClick(func() {
			world.Relationships.Edges = slices.Delete(world.Relationships.Edges, idx, idx+1)
			p.World.UpdateWorld(*world)
		})
	})
}

func renderRelationshipEdgeDimensionSelect(edge *roleplay.RelationshipEdge, dimOpts []string, dimLabel func(string) string, dimID *string, valSig *ui.Signal[string]) {
	if len(dimOpts) == 0 {
		return
	}
	prevDim := *dimID
	kit.SelectField(dimID, dimOpts, dimLabel, 110, design.ControlHeight, func() {
		if *dimID != prevDim {
			prevDim = *dimID
			if edge.Values == nil {
				edge.Values = map[string]int{}
			}
			valSig.Set(strconv.Itoa(edge.Values[*dimID]))
		}
	})
}

func renderRelationshipEdgeValueInput(p Props, world *roleplay.World, edge *roleplay.RelationshipEdge, dimID *string, valSig *ui.Signal[string]) {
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
			if *dimID != "" {
				edge.Values[*dimID] = v
			}
			p.World.UpdateWorld(*world)
		}
	})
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
