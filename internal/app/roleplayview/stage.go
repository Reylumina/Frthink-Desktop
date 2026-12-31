package roleplayview

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/roleplay"
	"frthink/internal/design"
	"frthink/internal/kit"
)

func renderStageTab(p Props) {
	sess := activeSession(p)
	world := activeWorld(p)

	ui.Column().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Padding(design.Space3, design.Space6, design.Space4, design.Space6),
		style.Gap(design.Space3),
	).Children(func() {
		renderSessionStrip(p, sess)
		renderPendingTransitionBanner(ui.Current(), p, sess)
		renderSceneHeader(p, world)
		renderStageBody(p, sess)
		renderSceneActionChips(p, sess)
		renderSuggestedActions(p, sess)
		renderComposer(p, world)
	})
}

func renderSessionStrip(p Props, active *roleplay.Session) {
	c := ui.Current()
	var sessions []roleplay.Session
	if p.Archive != nil {
		sessions = p.Archive.Sessions
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Wrap(true),
	).Children(func() {
		for _, sess := range sessions {
			isActive := active != nil && sess.ID == active.ID
			id := sess.ID
			label := sessionLabel(sess)
			chip := kit.Clickable().Label(label).Style(
				style.Height(design.ControlHeightSmall),
				style.Padding(0, design.Space3),
				style.Radius(design.RadiusPill),
				style.Align(style.Center),
				kit.MotionHover,
				kit.DeskStyle(c, func(pal design.Palette) style.Attr {
					if isActive {
						return style.Of(
							style.Background(pal.Accent),
							style.TextColor(pal.OnAccent),
						)
					}
					return style.Of(
						style.Background(pal.Sheet),
						style.BorderWidth(1),
						style.BorderColor(pal.Rule),
						style.TextColor(pal.InkMuted),
						style.Hover(style.Background(pal.Hover), style.TextColor(pal.Ink)),
					)
				}),
			)
			chip.OnClick(func() {
				if p.OnSelectSession != nil {
					p.OnSelectSession(id)
				}
			})
			chip.Children(func() {
				ui.Text(label).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontFeatures("tnum"),
					style.MaxLines(1),
				)
			})
		}
		ui.Spacer().Style(style.Grow(1))
		renderPlaybackModeToggle(c, p)
		kit.QuietButton("新建分支").OnClick(func() {
			p.BranchTitleInput.Set("")
			p.BranchDialogOpen.Set(true)
		})
	})
}

func renderSceneHeader(p Props, world roleplay.World) {
	c := ui.Current()
	loc, hasLoc := findLocationByID(world, world.PlayerLocationID)
	locTitle := "未选定场景"
	if hasLoc {
		locTitle = cmp.Or(strings.TrimSpace(loc.Name), loc.ID)
	}
	var presentNames []string
	for _, ch := range p.Characters {
		if st, ok := world.CharacterStates[ch.ID]; ok && st.LocationID == world.PlayerLocationID && !st.Deceased {
			presentNames = append(presentNames, cmp.Or(strings.TrimSpace(ch.Name), ch.ID))
		}
	}

	kit.CardMaterial().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3, design.Space4),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Text(locTitle).Style(
				style.FontSize(design.TypeHeadingSize),
				style.FontWeight(600),
				kit.TextInk(),
			)
			kit.StatusPill(world.Clock.Label(), kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted }))
			if world.PlayerHiddenInSpotID != "" {
				spotLabel := "隐蔽中"
				for _, sp := range loc.HidingSpots {
					if sp.ID == world.PlayerHiddenInSpotID && strings.TrimSpace(sp.Name) != "" {
						spotLabel = "隐蔽中 · " + sp.Name
						break
					}
				}
				kit.StatusBadge(spotLabel, kit.StatusWarning)
				kit.QuietButton("离开藏身处").OnClick(func() {
					if p.OnLeaveStealth != nil {
						p.OnLeaveStealth()
					}
				})
			}
		})
		if hasLoc && strings.TrimSpace(loc.BackgroundPath) != "" {
			bgPath := strings.TrimSpace(loc.BackgroundPath)
			var bgSrc ui.ImageSource
			if p.ResolveImage != nil {
				bgSrc = p.ResolveImage(bgPath)
			}
			if bgSrc != nil {
				ui.Image(func() ui.ImageSource { return bgSrc }).Fit(ui.Cover).Style(
					style.Width(style.Fill),
					style.Height(148),
					style.Radius(design.RadiusSheet),
				)
			} else {
				ui.Text(bgPath).Style(
					style.FontSize(design.TypeCaptionSize),
					style.LineHeight(design.TypeCaptionLine),
					kit.TextMuted(),
				)
			}
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center), style.Wrap(true)).Children(func() {
			if len(presentNames) > 0 {
				ui.Text("在场：").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
				for _, name := range presentNames {
					kit.StatusPill(name, kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Ink }))
				}
			} else {
				ui.Text("在场：仅自己").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
			}
			for _, num := range world.Numbers {
				label := fmt.Sprintf("%s %d", cmp.Or(strings.TrimSpace(num.Name), num.ID), num.Value)
				kit.StatusPill(label, kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Accent }))
			}
			for _, v := range world.Variables {
				if strings.TrimSpace(v.Value) == "" {
					continue
				}
				label := fmt.Sprintf("%s：%s", cmp.Or(strings.TrimSpace(v.Name), v.ID), v.Value)
				kit.StatusPill(label, kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted }))
			}
		})
		renderSceneMetaChips(c, p, world)
	})
}

func renderSceneMetaChips(c *ui.Context, p Props, world roleplay.World) {
	var activeArcs []roleplay.StoryArc
	for _, arc := range world.StoryArcs {
		if strings.EqualFold(strings.TrimSpace(arc.Status), "ACTIVE") {
			activeArcs = append(activeArcs, arc)
		}
	}
	var openTopics []roleplay.DialogueTopic
	for _, t := range world.DialogueTopics {
		if !strings.EqualFold(strings.TrimSpace(t.Status), "RESOLVED") {
			openTopics = append(openTopics, t)
		}
	}
	blocking := roleplay.ActiveBlockingEvents(world)

	if len(activeArcs) > 0 || len(openTopics) > 0 {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center), style.Wrap(true)).Children(func() {
			for _, arc := range activeArcs {
				label := cmp.Or(strings.TrimSpace(arc.Title), arc.ID)
				if arc.ActiveStageIndex >= 0 && arc.ActiveStageIndex < len(arc.Stages) {
					if st := strings.TrimSpace(arc.Stages[arc.ActiveStageIndex].Title); st != "" {
						label += " · " + st
					}
				}
				kit.StatusPill("剧情："+label, kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Accent }))
			}
			if len(openTopics) > 0 {
				var names []string
				for i, t := range openTopics {
					if i >= 3 {
						break
					}
					names = append(names, cmp.Or(strings.TrimSpace(t.Title), t.ID))
				}
				topicLabel := fmt.Sprintf("待谈 %d：%s", len(openTopics), strings.Join(names, "、"))
				kit.StatusPill(topicLabel, kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted }))
			}
		})
	}
	for _, ev := range blocking {
		evID := ev.ID
		evLabel := cmp.Or(strings.TrimSpace(ev.Label), ev.ID)
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(design.Space1, design.Space2),
			style.Radius(design.RadiusControl),
			style.Gap(design.Space2),
			style.Align(style.Center),
			kit.DeskStyle(c, func(pal design.Palette) style.Attr {
				return style.Background(pal.Warning.Alpha(0.10))
			}),
		).Children(func() {
			kit.StatusBadge("待处理事件", kit.StatusWarning)
			ui.Text(evLabel).Style(
				style.Grow(1),
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(500),
				kit.TextInk(),
			)
			kit.QuietButton("标记已处理").OnClick(func() {
				if p.OnResolveBlockingEvent != nil {
					p.OnResolveBlockingEvent(evID)
				}
			})
		})
	}
}

func renderTranscript(p Props, sess *roleplay.Session) {
	ui.ScrollView().Scrollbars(true).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
	).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(0, design.Space1, design.Space4, 0),
			style.Gap(design.Space3),
		).Children(func() {
			if sess == nil || len(sess.Turns) == 0 {
				kit.CardMaterial().Style(style.Width(style.Fill)).Children(func() {
					kit.EmptyState(
						kit.IconSpark,
						"尚未开始演绎",
						"在下方输入台词点击「对话」，或点击「静观」让在场角色主动推进剧情。",
						"",
						nil,
					)
				})
				return
			}
			for _, turn := range sess.Turns {
				renderTurnCard(p, turn)
			}
		})
	})
}

func renderTurnCard(p Props, turn roleplay.Turn) {
	c := ui.Current()
	kit.CardMaterial().Style(
		style.Width(style.Fill),
		style.Padding(design.Space4),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.StatusBadge(turn.Action.Label(), kit.StatusNeutral)
			if strings.TrimSpace(turn.Input) != "" {
				ui.Text(turn.Input).Style(
					style.Grow(1),
					style.FontSize(design.TypeSmallSize),
					style.LineHeight(design.TypeSmallLine),
					style.FontWeight(500),
					kit.TextInk(),
				)
			}
			if turn.Locked {
				kit.StatusPill("已锁定", kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Warning }))
			}
		})

		if strings.TrimSpace(turn.Narration) != "" {
			ui.Text(turn.Narration).Style(
				style.Width(style.Fill),
				style.FontSize(design.TypeUISize),
				style.LineHeight(design.TypeBodyLine),
				kit.TextMuted(),
			)
		}

		if len(turn.Lines) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				for _, line := range turn.Lines {
					renderLineRow(c, p, line)
				}
			})
		}

		if len(turn.Components) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				for _, comp := range turn.Components {
					renderComponentBlock(c, p, turn.ID, comp)
				}
			})
		}

		if len(turn.Changes) > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space1), style.Wrap(true)).Children(func() {
				for _, ch := range turn.Changes {
					kit.StatusPill(ch, kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Accent }))
				}
			})
		}

		if turn.Action != roleplay.ActionStart {
			renderTurnFooter(p, turn)
		}
	})
}

func renderLineRow(c *ui.Context, p Props, line roleplay.Line) {
	speaker := cmp.Or(strings.TrimSpace(line.SpeakerName), strings.TrimSpace(line.SpeakerID), "旁白")
	var portraitSrc ui.ImageSource
	if p.ResolveImage != nil {
		if path := resolvePortraitPath(p.Characters, line.SpeakerID, line.PortraitVariant); path != "" {
			portraitSrc = p.ResolveImage(path)
		}
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space3),
		style.Align(style.Start),
		kit.BgField(),
	).Children(func() {
		if portraitSrc != nil {
			ui.Image(func() ui.ImageSource { return portraitSrc }).Fit(ui.Cover).Style(
				style.Width(52),
				style.Height(68),
				style.Radius(design.RadiusControl),
			)
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.Text(speaker).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontWeight(600),
					kit.TextInk(),
				)
				if v := strings.TrimSpace(line.PortraitVariant); v != "" {
					kit.StatusPill("[立绘] "+v, kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted }))
				}
			})
			ui.Text(line.Text).Style(
				style.Width(style.Fill),
				style.FontSize(design.TypeUISize),
				style.LineHeight(design.TypeBodyLine),
				kit.TextInk(),
			)
		})
	})
}

func renderComponentBlock(c *ui.Context, p Props, turnID string, comp roleplay.Component) {
	kindLabel := componentLabel(comp.Kind)
	title := cmp.Or(strings.TrimSpace(comp.Title), kindLabel)
	tone := kit.StatusNeutral
	switch comp.Kind {
	case roleplay.ComponentNotice:
		tone = kit.StatusWarning
	case roleplay.ComponentMessage:
		tone = kit.StatusActive
	case roleplay.ComponentItem:
		tone = kit.StatusSuccess
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space2),
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			return style.Of(
				style.Background(pal.Paper),
				style.BorderWidth(1),
				style.BorderColor(pal.Rule),
			)
		}),
	).Children(func() {
		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.StatusBadge(kindLabel, tone)
			if title != kindLabel {
				ui.Text(title).Style(
					style.FontSize(design.TypeSmallSize),
					style.FontWeight(600),
					kit.TextInk(),
				)
			}
		})
		if strings.TrimSpace(comp.Content) != "" {
			ui.Text(comp.Content).Style(
				style.Width(style.Fill),
				style.FontSize(design.TypeSmallSize),
				style.LineHeight(design.TypeSmallLine),
				kit.TextInk(),
			)
		}
		if comp.Kind == roleplay.ComponentChoice && len(comp.Options) > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
				for _, opt := range comp.Options {
					choice := opt
					kit.QuietButton(choice).OnClick(func() {
						if p.OnChooseOption != nil {
							p.OnChooseOption(turnID, choice)
						}
					})
				}
			})
		}
	})
}

func componentLabel(kind roleplay.ComponentKind) string {
	switch kind {
	case roleplay.ComponentMessage:
		return "消息"
	case roleplay.ComponentNotice:
		return "公告"
	case roleplay.ComponentDocument:
		return "文档"
	case roleplay.ComponentChoice:
		return "选择"
	case roleplay.ComponentItem:
		return "物品"
	default:
		return string(kind)
	}
}

func renderTurnFooter(p Props, turn roleplay.Turn) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		turnID := turn.ID
		kit.QuietButton("重新演绎").Disabled(turn.Locked).OnClick(func() {
			if p.OnReplayTurn != nil {
				p.OnReplayTurn(turnID)
			}
		})
		if n := len(turn.Variants); n > 1 {
			idx := min(max(turn.ActiveVariantIndex, 0), n-1)
			kit.QuietButton("<").Disabled(idx == 0).Label("上一版本").OnClick(func() {
				if p.OnSwitchVariant != nil {
					p.OnSwitchVariant(turnID, idx-1)
				}
			})
			ui.Text(fmt.Sprintf("%d/%d", idx+1, n)).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontFeatures("tnum"),
				kit.TextMuted(),
			)
			kit.QuietButton(">").Disabled(idx >= n-1).Label("下一版本").OnClick(func() {
				if p.OnSwitchVariant != nil {
					p.OnSwitchVariant(turnID, idx+1)
				}
			})
		}
	})
}

func renderSuggestedActions(p Props, sess *roleplay.Session) {
	if sess == nil || len(sess.Turns) == 0 {
		return
	}
	last := sess.Turns[len(sess.Turns)-1]
	if len(last.SuggestedActions) == 0 {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
		ui.Text("建议行动").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
		for _, act := range last.SuggestedActions {
			item := act
			kit.QuietButton(item.Label).OnClick(func() {
				if p.OnSuggestedClick != nil {
					p.OnSuggestedClick(item)
				}
			})
		}
	})
}

func renderComposer(p Props, world roleplay.World) {
	loc, hasLoc := findLocationByID(world, world.PlayerLocationID)
	hasHiding := hasLoc && len(loc.HidingSpots) > 0

	submitSpeak := func() {
		text := strings.TrimSpace(p.Input.Peek())
		if text == "" {
			return
		}
		if p.OnSpeak != nil {
			p.OnSpeak(text)
		}
	}

	kit.CardMaterial().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			field := ui.TextInput(p.Input).Placeholder("输入台词或动作…").OnSubmit(submitSpeak).Label("演绎输入")
			kit.ApplyFieldSurface(field, design.RadiusControl).Style(
				style.Grow(1),
				style.Height(design.ControlHeightComfort),
				style.Padding(0, design.Space3),
				style.FontSize(design.TypeUISize),
				kit.TextInk(),
			)
			kit.PrimaryButtonHeight("对话", design.ControlHeightComfort).OnClick(submitSpeak)
			kit.SecondaryButton("静观").Style(style.Height(design.ControlHeightComfort)).OnClick(func() {
				if p.OnObserve != nil {
					p.OnObserve()
				}
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
			kit.QuietButton("推进时间").OnClick(func() {
				if p.OnAdvanceTime != nil {
					p.OnAdvanceTime(1)
				}
			})
			kit.QuietButton("推演前进").OnClick(func() {
				if p.OnPredictTime != nil {
					p.OnPredictTime(1)
				}
			})
			if hasHiding {
				kit.QuietButton("隐蔽").OnClick(func() {
					if len(loc.HidingSpots) == 1 {
						if p.OnEnterStealth != nil {
							p.OnEnterStealth(loc.HidingSpots[0].ID)
						}
						return
					}
					p.StealthDialogOpen.Set(true)
				})
			}
			kit.QuietButton("调整站位").OnClick(func() {
				p.PositionDialogOpen.Set(true)
			})
			kit.QuietButton("整理剧情摘要").OnClick(func() {
				if p.OnSummarize != nil {
					p.OnSummarize()
				} else {
					p.SummaryDialogOpen.Set(true)
				}
			})
		})
	})
}

func renderSummaryDialog(p Props) {
	kit.ModalShell(p.SummaryDialogOpen, 480, func() {
		ui.Text("剧情摘要").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), kit.TextInk())
		ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(320)).Children(func() {
			ui.Text(func() string {
				return cmp.Or(strings.TrimSpace(p.SummaryText.Get()), "暂无可整理的剧情摘要。")
			}).Style(
				style.Width(style.Fill),
				style.FontSize(design.TypeSmallSize),
				style.LineHeight(design.TypeBodyLine),
				kit.TextInk(),
			)
		})
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
			kit.PrimaryButtonHeight("关闭", design.ControlHeight).OnClick(func() {
				p.SummaryDialogOpen.Set(false)
			})
		})
	})
}

func renderPositionDialog(p Props) {
	kit.ModalShell(p.PositionDialogOpen, 440, func() {
		ui.Dynamic(func() {
			p.Rev.Get()
			world := activeWorld(p)
			ui.Text("调整站位").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), kit.TextInk())
			if len(world.Locations) == 0 {
				ui.Text("暂无可用地点，请先在演绎配置中新建地点。").Style(style.FontSize(design.TypeSmallSize), kit.TextMuted())
				kit.QuietButton("关闭").OnClick(func() { p.PositionDialogOpen.Set(false) })
				return
			}
			charOptions := []string{"player"}
			for _, ch := range p.Characters {
				charOptions = append(charOptions, ch.ID)
			}
			selectedChar := charOptions[0]
			locOptions := make([]string, len(world.Locations))
			for i, loc := range world.Locations {
				locOptions[i] = loc.ID
			}
			selectedLoc := cmp.Or(world.PlayerLocationID, locOptions[0])
			ui.Text("角色").Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())
			kit.SelectField(&selectedChar, charOptions, func(id string) string {
				if id == "player" {
					return "玩家"
				}
				return characterName(p.Characters, id)
			}, 0, design.ControlHeightComfort)
			ui.Text("目标地点").Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())
			kit.SelectField(&selectedLoc, locOptions, func(id string) string {
				return locationName(world, id)
			}, 0, design.ControlHeightComfort)
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(design.Space2)).Children(func() {
				kit.QuietButton("取消").OnClick(func() { p.PositionDialogOpen.Set(false) })
				kit.PrimaryButtonHeight("确认调整", design.ControlHeight).OnClick(func() {
					if p.OnMovePosition != nil {
						p.OnMovePosition(selectedChar, selectedLoc)
					}
					p.PositionDialogOpen.Set(false)
				})
			})
		})
	})
}

func renderBranchDialog(p Props) {
	kit.ModalShell(p.BranchDialogOpen, 400, func() {
		ui.Text("新存档 / 分支").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), kit.TextInk())
		submit := func() {
			title := strings.TrimSpace(p.BranchTitleInput.Peek())
			if p.OnNewSave != nil {
				p.OnNewSave(title)
			}
			p.BranchDialogOpen.Set(false)
		}
		field := ui.TextInput(p.BranchTitleInput).Placeholder("输入存档或分支名称…").OnSubmit(submit).Label("存档名称")
		kit.ApplyFieldSurface(field, design.RadiusControl).Style(
			style.Width(style.Fill),
			style.Height(design.ControlHeightComfort),
			style.Padding(0, design.Space3),
			style.FontSize(design.TypeSmallSize),
			kit.TextInk(),
		)
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(design.Space2)).Children(func() {
			kit.QuietButton("取消").OnClick(func() { p.BranchDialogOpen.Set(false) })
			kit.PrimaryButtonHeight("创建", design.ControlHeight).OnClick(submit)
		})
	})
}

func renderStealthDialog(p Props) {
	kit.ModalShell(p.StealthDialogOpen, 380, func() {
		ui.Dynamic(func() {
			p.Rev.Get()
			world := activeWorld(p)
			loc, _ := findLocationByID(world, world.PlayerLocationID)
			ui.Text("选择藏身处").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), kit.TextInk())
			for _, sp := range loc.HidingSpots {
				spotID := sp.ID
				label := cmp.Or(strings.TrimSpace(sp.Name), sp.ID)
				kit.QuietButton(label).Style(style.Width(style.Fill)).OnClick(func() {
					if p.OnEnterStealth != nil {
						p.OnEnterStealth(spotID)
					}
					p.StealthDialogOpen.Set(false)
				})
			}
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
				kit.QuietButton("取消").OnClick(func() { p.StealthDialogOpen.Set(false) })
			})
		})
	})
}
