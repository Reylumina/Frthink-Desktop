package roleplayview

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/roleplay"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// renderPendingTransitionBanner displays the unfinished transition prompt at the
// top of Stage with resume ("继续前往") and cancel ("取消转场") actions.
func renderPendingTransitionBanner(c *ui.Context, p Props, sess *roleplay.Session) {
	if sess == nil || sess.PendingTransition == nil {
		return
	}
	pt := sess.PendingTransition
	destLabel := "推进时段"
	if destID := strings.TrimSpace(pt.DestinationID); destID != "" && destID != sess.World.PlayerLocationID {
		destLabel = "前往 " + locationName(sess.World, destID)
	}
	detail := destLabel
	if pt.AdvanceSlots > 0 {
		detail += fmt.Sprintf("（剩余 %d 时段）", pt.AdvanceSlots)
	}
	if reason := strings.TrimSpace(pt.Reason); reason != "" {
		detail += " · " + reason
	}

	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Wrap(true),
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			return style.Of(
				style.Background(pal.Warning.Alpha(0.10)),
				style.BorderWidth(1),
				style.BorderColor(pal.Warning.Alpha(0.30)),
			)
		}),
	).Children(func() {
		kit.StatusBadge("待完成转场", kit.StatusWarning)
		ui.Text(detail).Style(
			style.Grow(1),
			style.FontSize(design.TypeSmallSize),
			style.LineHeight(design.TypeSmallLine),
			kit.TextInk(),
		)
		kit.PrimaryButtonHeight("继续前往", design.ControlHeightSmall).OnClick(func() {
			if p.OnResumeTransition != nil {
				p.OnResumeTransition()
			}
		})
		kit.QuietButton("取消转场").OnClick(func() {
			if p.OnClearTransition != nil {
				p.OnClearTransition()
			}
		})
	})
}

// renderStageBody reactively switches between the list transcript and Galgame
// paginated playback when GalgameMode changes.
func renderStageBody(p Props, sess *roleplay.Session) {
	ui.Dynamic(func() {
		if p.GalgameMode != nil && p.GalgameMode.Get() {
			renderGalgameStage(p, sess)
		} else {
			renderTranscript(p, sess)
		}
	})
}

// renderPlaybackModeToggle renders the compact segmented switch between list
// transcript mode ("列表模式") and Galgame paginated playback ("演出翻页").
func renderPlaybackModeToggle(c *ui.Context, p Props) {
	ui.Dynamic(func() {
		galgame := p.GalgameMode != nil && p.GalgameMode.Get()
		ui.Row().Style(
			style.Height(design.ControlHeightSmall),
			style.Padding(2),
			style.Radius(design.RadiusPill),
			style.Gap(2),
			style.Align(style.Center),
			kit.DeskStyle(c, func(pal design.Palette) style.Attr {
				return style.Of(
					style.Background(pal.Sheet),
					style.BorderWidth(1),
					style.BorderColor(pal.Rule),
				)
			}),
		).Children(func() {
			renderModeChip(c, "列表模式", !galgame, func() {
				if p.GalgameMode != nil {
					p.GalgameMode.Set(false)
				}
			})
			renderModeChip(c, "演出翻页", galgame, func() {
				if p.GalgameMode != nil {
					p.GalgameMode.Set(true)
				}
			})
		})
	})
}

func renderModeChip(c *ui.Context, label string, active bool, onClick func()) {
	chip := kit.Clickable().Label(label).Style(
		style.Height(design.ControlHeightSmall-4),
		style.Padding(0, design.Space2),
		style.Radius(design.RadiusPill),
		style.Align(style.Center),
		kit.MotionHover,
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			if active {
				return style.Of(
					style.Background(pal.Accent),
					style.TextColor(pal.OnAccent),
				)
			}
			return style.Of(
				style.TextColor(pal.InkMuted),
				style.Hover(style.Background(pal.Hover), style.TextColor(pal.Ink)),
			)
		}),
	)
	chip.OnClick(onClick)
	chip.Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeCaptionSize),
			style.MaxLines(1),
		)
	})
}

func renderGalgameStage(p Props, sess *roleplay.Session) {
	c := ui.Current()
	turn, ok := activePlaybackTurn(sess)
	if !ok {
		kit.CardMaterial().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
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

	pages := roleplay.BuildPerformancePages(turn, 1)
	if len(pages) == 0 {
		kit.CardMaterial().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
			kit.EmptyState(kit.IconSpark, "当前回合暂无可翻页台词", "切换回「列表模式」查看完整回合记录。", "", nil)
		})
		return
	}

	offset := 0
	if sess.PlaybackTurnID == turn.ID {
		offset = min(max(sess.PlaybackOffset, 0), len(pages)-1)
	}
	page := pages[offset]
	line := page.Lines[0]
	speaker := cmp.Or(strings.TrimSpace(line.SpeakerName), strings.TrimSpace(line.SpeakerID), "旁白")

	var portraitSrc ui.ImageSource
	if p.ResolveImage != nil {
		if path := resolvePortraitPath(p.Characters, line.SpeakerID, line.PortraitVariant); path != "" {
			portraitSrc = p.ResolveImage(path)
		}
	}

	step := func(nextOffset int) {
		clamped := min(max(nextOffset, 0), len(pages)-1)
		sess.PlaybackTurnID = turn.ID
		sess.PlaybackOffset = clamped
		if p.OnStepPlayback != nil {
			p.OnStepPlayback(turn.ID, clamped)
		}
		if p.Rev != nil {
			p.Rev.Set(p.Rev.Peek() + 1)
		}
	}

	ui.Column().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Justify(style.Center),
	).Children(func() {
		kit.CardMaterial().Style(
			style.Width(style.Fill),
			style.Padding(design.Space4),
			style.Gap(design.Space4),
		).Children(func() {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Gap(design.Space4),
				style.Align(style.Start),
			).Children(func() {
				if portraitSrc != nil {
					ui.Image(func() ui.ImageSource { return portraitSrc }).Fit(ui.Cover).Style(
						style.Width(96),
						style.Height(128),
						style.Radius(design.RadiusSheet),
					)
				}
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space2)).Children(func() {
					ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
						kit.StatusBadge(turn.Action.Label(), kit.StatusNeutral)
						ui.Text(speaker).Style(
							style.FontSize(design.TypeHeadingSize),
							style.FontWeight(600),
							kit.TextInk(),
						)
						if v := strings.TrimSpace(line.PortraitVariant); v != "" {
							kit.StatusPill("[立绘] "+v, kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted }))
						}
					})
					ui.Text(line.Text).Style(
						style.Width(style.Fill),
						style.MinHeight(64),
						style.FontSize(design.TypeUISize),
						style.LineHeight(design.TypeBodyLine),
						kit.TextInk(),
					)
				})
			})

			ui.Row().Style(
				style.Width(style.Fill),
				style.Gap(design.Space2),
				style.Align(style.Center),
				style.Wrap(true),
			).Children(func() {
				ui.Text(fmt.Sprintf("第 %d/%d 页", offset+1, len(pages))).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontFeatures("tnum"),
					kit.TextMuted(),
				)
				ui.Spacer().Style(style.Grow(1))
				kit.QuietButton("上一句").Disabled(offset <= 0).OnClick(func() { step(offset - 1) })
				kit.PrimaryButtonHeight("下一句", design.ControlHeightSmall).Disabled(offset >= len(pages)-1).OnClick(func() { step(offset + 1) })
				kit.QuietButton("跳至末尾").Disabled(offset >= len(pages)-1).OnClick(func() { step(len(pages) - 1) })
			})
		})
	})
}

func activePlaybackTurn(sess *roleplay.Session) (roleplay.Turn, bool) {
	if sess == nil || len(sess.Turns) == 0 {
		return roleplay.Turn{}, false
	}
	if id := strings.TrimSpace(sess.PlaybackTurnID); id != "" {
		for _, t := range sess.Turns {
			if t.ID == id {
				return t, true
			}
		}
	}
	for _, t := range slices.Backward(sess.Turns) {
		if len(roleplay.BuildPerformancePages(t, 1)) > 0 {
			return t, true
		}
	}
	return sess.Turns[len(sess.Turns)-1], true
}

// renderSceneActionChips renders clickable chips for the current location's
// actions, global actions, and facilities above the suggested actions row.
func renderSceneActionChips(p Props, sess *roleplay.Session) {
	if sess == nil {
		return
	}
	world := sess.World
	loc, hasLoc := findLocationByID(world, world.PlayerLocationID)
	var actions []roleplay.SceneAction
	if hasLoc {
		for _, act := range loc.Actions {
			if !act.Disabled && strings.TrimSpace(act.Label) != "" {
				actions = append(actions, act)
			}
		}
	}
	for _, act := range world.GlobalActions {
		if !act.Disabled && strings.TrimSpace(act.Label) != "" {
			actions = append(actions, act)
		}
	}
	var facilities []roleplay.Facility
	if hasLoc {
		for _, fac := range loc.Facilities {
			if strings.TrimSpace(fac.Name) != "" {
				facilities = append(facilities, fac)
			}
		}
	}
	if len(actions) == 0 && len(facilities) == 0 {
		return
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		if len(actions) > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
				ui.Text("场景行动").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
				for _, act := range actions {
					item := act
					kit.QuietButton(item.Label).OnClick(func() {
						if p.OnSuggestedClick != nil {
							p.OnSuggestedClick(roleplay.SuggestedAction{
								Label:       item.Label,
								AdvanceSlot: item.AdvanceSlot,
							})
						}
					})
				}
			})
		}
		if len(facilities) > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
				ui.Text("设施").Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
				for _, fac := range facilities {
					name := strings.TrimSpace(fac.Name)
					kit.QuietButton(name).OnClick(func() {
						if p.OnSuggestedClick != nil {
							p.OnSuggestedClick(roleplay.SuggestedAction{
								Label: "查看设施：" + name,
							})
						}
					})
				}
			})
		}
	})
}
