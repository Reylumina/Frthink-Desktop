// Package roleplayview renders the pure Props-driven free-form roleplay
// workbench aligned with Android v0.8.405.
package roleplayview

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// Tab identifies one of the four primary tabs in the roleplay workbench.
type Tab string

// Primary roleplay tabs in display order.
const (
	TabStage  Tab = "演出"
	TabPhone  Tab = "手机"
	TabMove   Tab = "地图与移动"
	TabConfig Tab = "演绎配置"
)

// GroupChatPeerID identifies the shared group chat thread in the phone view.
const GroupChatPeerID = "group"

// PhoneTab identifies the active sub-tab inside the phone view.
type PhoneTab string

// Phone sub-tabs in display order.
const (
	PhoneMessages PhoneTab = "消息"
	PhoneMoments  PhoneTab = "朋友圈"
)

var primaryTabItems = []kit.TabItem[Tab]{
	{Value: TabStage, Label: string(TabStage)},
	{Value: TabPhone, Label: string(TabPhone)},
	{Value: TabMove, Label: string(TabMove)},
	{Value: TabConfig, Label: string(TabConfig)},
}

// NavigationActions handles workbench-level navigation and session lifecycle.
type NavigationActions interface {
	Back()
	NewSave(string)
	SelectSession(string)
	Stop()
}

// StageActions handles direct stage interaction and scene mutations.
type StageActions interface {
	Speak(string)
	Observe()
	ChooseOption(string)
	SuggestedClick(roleplay.SuggestedAction)
	AdvanceTime(int)
	Summarize()
	MovePosition(charID, locationID string)
	SetStealth(spotID string)
}

// PlaybackActions handles replay, variants, transitions and paginated playback.
type PlaybackActions interface {
	ReplayTurn(turnID string)
	SwitchVariant(turnID string, variantIdx int)
	ResumeTransition()
	ClearTransition()
	PredictMove(destLocationID string)
	PredictTime(slots int)
	StepPlayback(turnID string, offset int)
}

// PhoneActions handles contacts, messages and moments.
type PhoneActions interface {
	SelectPhonePeer(peerID string)
	SendPhoneMessage(peerID, text string)
	RefreshMoments()
	PostMoment(text string)
	ToggleMomentLike(postID string)
	CommentMoment(postID, replyTo, text string)
}

// WorldActions handles movement, world editing and location image picking.
type WorldActions interface {
	MoveTo(destLocationID string)
	InferMapFromBook()
	UpdateWorld(roleplay.World)
	PickLocationBackground(locationIndex int)
	ResolveBlockingEvent(eventID string)
}

// CastActions handles cast editing, portrait picking and cast persistence.
type CastActions interface {
	UpdateCharacters([]models.CharacterCard)
	PickPortrait(charID, variantID string)
}

// ImageResolver resolves local image paths for the view.
type ImageResolver interface {
	ResolveImage(path string) ui.ImageSource
}

// Props describes everything the roleplay workbench needs from its owner.
type Props struct {
	UIFont       *ui.Signal[string]
	ProjectTitle string
	Narrow       bool
	ContentWidth float32

	Archive    roleplay.Archive
	Characters []models.CharacterCard
	PlayerID   string

	Tab         *ui.Signal[Tab]
	PhoneTab    *ui.Signal[PhoneTab]
	Rev         *ui.Signal[uint64]
	Busy        *ui.Signal[bool]
	BusyLabel   *ui.Signal[string]
	StatusText  *ui.Signal[string]
	ErrorText   *ui.Signal[string]
	Input       *ui.Signal[string]
	PhonePeerID *ui.Signal[string]
	PhoneInput  *ui.Signal[string]
	MomentInput *ui.Signal[string]
	GalgameMode *ui.Signal[bool]

	SummaryDialogOpen  *ui.Signal[bool]
	SummaryText        *ui.Signal[string]
	PositionDialogOpen *ui.Signal[bool]
	BranchDialogOpen   *ui.Signal[bool]
	BranchTitleInput   *ui.Signal[string]
	StealthDialogOpen  *ui.Signal[bool]

	Navigation NavigationActions
	Stage      StageActions
	Playback   PlaybackActions
	Phone      PhoneActions
	World      WorldActions
	Cast       CastActions
	Images     ImageResolver
}

// Render draws the roleplay workbench shell, header, tab bar, status/guard
// banners, active tab body, and lightweight modal dialogs.
func Render(p Props) {
	c := ui.Current()
	lastTab := p.Tab.Peek()
	ui.Column().Style(kit.FillAreaStyle, kit.BgPaper()).Children(func() {
		renderHeader(p)
		renderTabStrip(p)
		renderBanners(c, p)
		ui.Column().Style(
			style.Grow(1),
			style.MinHeight(0),
			style.Width(style.Fill),
		).Children(func() {
			col := ui.Column().Style(
				style.Grow(1),
				style.MinHeight(0),
				style.AlignSelf(style.Center),
				style.Width(style.Fill),
			)
			if p.ContentWidth > 0 {
				col.Style(style.MaxWidth(p.ContentWidth))
			}
			col.Children(func() {
				ui.Dynamic(func() {
					p.Rev.Get()
					active := p.Tab.Get()
					if active == TabPhone && lastTab != TabPhone {
						peerID := cmp.Or(p.PhonePeerID.Peek(), GroupChatPeerID)
						ui.AfterFrame(func() {
							p.Phone.SelectPhonePeer(peerID)
						})
					}
					lastTab = active
					ui.Column().Key("roleplay-tab:"+string(active)).Style(
						style.Grow(1),
						style.Height(style.Fill),
						style.MinHeight(0),
						kit.MotionTabSwap,
					).Children(func() {
						switch active {
						case TabPhone:
							renderPhoneTab(p)
						case TabMove:
							renderMoveTab(p)
						case TabConfig:
							renderConfigTab(p)
						default:
							renderStageTab(p)
						}
					})
				})
			})
		})
	})
	renderSummaryDialog(p)
	renderPositionDialog(p)
	renderBranchDialog(p)
	renderStealthDialog(p)
}

func renderHeader(p Props) {
	kit.WorkbenchTopBar(func() {
		kit.WorkbenchHeadingDynamic(p.UIFont, "自由演绎", func() string {
			p.Rev.Get()
			if p.Narrow {
				return ""
			}
			return headerMeta(p)
		})
		kit.WorkbenchActions(func() {
			kit.QuietButton("返回创作").OnClick(func() {
				p.Navigation.Back()
			})
			kit.PrimaryButtonHeight("新存档", design.ControlHeight).OnClick(func() {
				p.BranchTitleInput.Set("")
				p.BranchDialogOpen.Set(true)
			})
		})
	})
}

func headerMeta(p Props) string {
	parts := make([]string, 0, 3)
	if title := strings.TrimSpace(p.ProjectTitle); title != "" {
		parts = append(parts, title)
	}
	if sess := activeSession(p); sess != nil {
		if t := strings.TrimSpace(sess.Title); t != "" {
			parts = append(parts, t)
		}
		locName := locationName(sess.World, sess.World.PlayerLocationID)
		summary := sess.World.Clock.Label()
		if locName != "" {
			summary += " · " + locName
		}
		parts = append(parts, summary)
	} else if len(p.Archive.World.Locations) > 0 {
		parts = append(parts, p.Archive.World.Clock.Label())
	}
	return strings.Join(parts, " · ")
}

func renderTabStrip(p Props) {
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(design.Space1, design.Space6, 0, design.Space6),
			style.Align(style.Center),
		).Children(func() {
			kit.UnderlineTabs(p.Tab, primaryTabItems, "自由演绎分区")
		})
		kit.HairlineRule()
	})
}

func renderBanners(c *ui.Context, p Props) {
	ui.Dynamic(func() {
		p.Rev.Get()
		world := activeWorld(p)
		if len(world.Locations) == 0 {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(design.Space2, design.Space6),
				style.Gap(design.Space3),
				style.Align(style.Center),
				kit.DeskStyle(c, func(pal design.Palette) style.Attr {
					return style.Of(
						style.Background(pal.Warning.Alpha(0.10)),
						style.BorderWidth(0, 0, 1, 0),
						style.BorderColor(pal.Warning.Alpha(0.28)),
					)
				}),
			).Children(func() {
				kit.StatusDot(kit.StatusWarning)
				ui.Text("暂无可用场景，请先在演绎配置中建立地点或从正文归纳").Style(
					style.Grow(1),
					style.FontSize(design.TypeSmallSize),
					style.LineHeight(design.TypeSmallLine),
					kit.TextInk(),
				)
				kit.QuietButton("前往演绎配置").OnClick(func() {
					p.Tab.Set(TabConfig)
				})
				kit.PrimaryButtonHeight("从正文归纳", design.ControlHeight).OnClick(func() {
					p.World.InferMapFromBook()
				})
			})
		}
	})

	ui.Show(func() bool {
		return p.Busy.Get()
	}, func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(design.Space2, design.Space6),
			style.Gap(design.Space3),
			style.Align(style.Center),
			kit.DeskStyle(c, func(pal design.Palette) style.Attr {
				return style.Of(
					style.Background(pal.Accent.Alpha(0.08)),
					style.BorderWidth(0, 0, 1, 0),
					style.BorderColor(pal.Accent.Alpha(0.20)),
				)
			}),
		).Children(func() {
			kit.StatusDot(kit.StatusActive)
			ui.Text(func() string {
				return cmp.Or(strings.TrimSpace(p.BusyLabel.Get()), "正在演绎…")
			}).Style(
				style.Grow(1),
				style.FontSize(design.TypeSmallSize),
				style.LineHeight(design.TypeSmallLine),
				kit.TextInk(),
			)
			kit.QuietButton("停止").OnClick(func() {
				p.Navigation.Stop()
			})
		})
	})

	ui.Show(func() bool {
		return !p.Busy.Get() && (strings.TrimSpace(p.ErrorText.Get()) != "" || strings.TrimSpace(p.StatusText.Get()) != "")
	}, func() {
		ui.Dynamic(func() {
			errMsg := strings.TrimSpace(p.ErrorText.Get())
			statusMsg := strings.TrimSpace(p.StatusText.Get())
			if errMsg != "" {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(design.Space2, design.Space6, 0, design.Space6),
				).Children(func() {
					kit.ErrorCallout("操作未完成", errMsg, "", nil)
				})
				return
			}
			if statusMsg != "" {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(design.Space2, design.Space6),
					style.Gap(design.Space2),
					style.Align(style.Center),
					kit.DeskStyle(c, func(pal design.Palette) style.Attr {
						return style.Of(
							style.Background(pal.Field),
							style.BorderWidth(0, 0, 1, 0),
							style.BorderColor(pal.RuleSubtle),
						)
					}),
				).Children(func() {
					kit.StatusDot(kit.StatusNeutral)
					ui.Text(statusMsg).Style(
						style.Grow(1),
						style.FontSize(design.TypeCaptionSize),
						style.LineHeight(design.TypeCaptionLine),
						kit.TextMuted(),
					)
				})
			}
		})
	})
}

func activeSession(p Props) *roleplay.Session {
	if len(p.Archive.Sessions) == 0 {
		return nil
	}
	if p.Archive.ActiveID != "" {
		for i := range p.Archive.Sessions {
			if p.Archive.Sessions[i].ID == p.Archive.ActiveID {
				return &p.Archive.Sessions[i]
			}
		}
	}
	return &p.Archive.Sessions[0]
}

func activeWorld(p Props) roleplay.World {
	if sess := activeSession(p); sess != nil {
		return sess.World
	}
	return p.Archive.World
}

func effectivePlayerID(p Props) string {
	if id := strings.TrimSpace(p.PlayerID); id != "" {
		return id
	}
	w := activeWorld(p)
	if id := strings.TrimSpace(w.PlayerCharacterID); id != "" {
		return id
	}
	return "player"
}

func findLocationByID(world roleplay.World, id string) (roleplay.Location, bool) {
	for _, loc := range world.Locations {
		if loc.ID == id {
			return loc, true
		}
	}
	return roleplay.Location{}, false
}

func locationName(world roleplay.World, id string) string {
	if loc, ok := findLocationByID(world, id); ok {
		return cmp.Or(strings.TrimSpace(loc.Name), loc.ID)
	}
	return strings.TrimSpace(id)
}

func characterName(chars []models.CharacterCard, id string) string {
	for _, ch := range chars {
		if ch.ID == id {
			return cmp.Or(strings.TrimSpace(ch.Name), ch.ID)
		}
	}
	if id == "player" || id == "" {
		return "我"
	}
	return id
}

func resolvePortraitPath(chars []models.CharacterCard, speakerID, variant string) string {
	sid := strings.TrimSpace(speakerID)
	if sid == "" {
		return ""
	}
	var target *models.CharacterCard
	for i := range chars {
		if chars[i].ID == sid {
			target = &chars[i]
			break
		}
	}
	if target == nil {
		return ""
	}
	v := strings.TrimSpace(variant)
	if v != "" {
		for _, pv := range target.PortraitVariants {
			if (strings.EqualFold(strings.TrimSpace(pv.ID), v) || strings.EqualFold(strings.TrimSpace(pv.Label), v)) && strings.TrimSpace(pv.PortraitPath) != "" {
				return strings.TrimSpace(pv.PortraitPath)
			}
		}
	}
	return strings.TrimSpace(target.PortraitPath)
}

func sessionLabel(sess roleplay.Session) string {
	title := cmp.Or(strings.TrimSpace(sess.Title), "默认存档")
	return fmt.Sprintf("%s · %d 回合", title, len(sess.Turns))
}
