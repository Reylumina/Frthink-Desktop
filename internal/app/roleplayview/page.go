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

// Props describes all state, reactive signals, and callbacks required by Render.
type Props struct {
	UIFont       string
	ProjectTitle string
	Narrow       bool
	ContentWidth float32

	Archive    *roleplay.Archive
	Characters []models.CharacterCard
	PlayerID   string

	// Reactive UI state signals (initialized with defaults when nil).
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

	// Dialog signals (initialized with defaults when nil).
	SummaryDialogOpen  *ui.Signal[bool]
	SummaryText        *ui.Signal[string]
	PositionDialogOpen *ui.Signal[bool]
	BranchDialogOpen   *ui.Signal[bool]
	BranchTitleInput   *ui.Signal[string]
	StealthDialogOpen  *ui.Signal[bool]

	// Navigation and session callbacks.
	OnBack          func()
	OnNewSave       func(title string)
	OnSelectSession func(sessionID string)
	OnStop          func()

	// Stage turn callbacks.
	OnSpeak            func(text string)
	OnObserve          func()
	OnChooseOption     func(turnID, option string)
	OnSuggestedClick   func(action roleplay.SuggestedAction)
	OnReplayTurn       func(turnID string)
	OnSwitchVariant    func(turnID string, variantIdx int)
	OnAdvanceTime      func(slots int)
	OnResumeTransition func()
	OnClearTransition  func()
	OnPredictMove      func(destLocationID string)
	OnPredictTime      func(slots int)
	OnStepPlayback     func(turnID string, offset int)
	OnEnterStealth     func(spotID string)
	OnLeaveStealth     func()
	OnMovePosition     func(charID, locationID string)
	OnSummarize        func()

	// Phone and moments callbacks.
	OnSelectPhonePeer  func(peerID string)
	OnSendPhoneMessage func(peerID, text string)
	OnRefreshMoments   func()
	OnPostMoment       func(text string)
	OnToggleMomentLike func(postID string)
	OnCommentMoment    func(postID, replyTo, text string)

	// Map and world config callbacks.
	OnMoveTo             func(destLocationID string)
	OnInferMapFromBook   func()
	OnWorldConfigChanged func()

	// Local image resolution, pickers, cast persistence, and blocking events.
	ResolveImage             func(path string) ui.ImageSource
	OnPickLocationBackground func(locIndex int)
	OnPickCharacterPortrait  func(charID string)
	OnPickVariantPortrait    func(charID, variantID string)
	OnCharactersChanged      func()
	OnResolveBlockingEvent   func(eventID string)
}

// Render draws the roleplay workbench shell, header, tab bar, status/guard
// banners, active tab body, and lightweight modal dialogs.
func Render(p Props) {
	p = p.withDefaults()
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
					if active == TabPhone && lastTab != TabPhone && p.OnSelectPhonePeer != nil {
						peerID := cmp.Or(p.PhonePeerID.Peek(), GroupChatPeerID)
						ui.AfterFrame(func() {
							p.OnSelectPhonePeer(peerID)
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

func (p Props) withDefaults() Props {
	if p.UIFont == "" {
		p.UIFont = design.FontFamily
	}
	if p.Tab == nil {
		p.Tab = ui.NewSignal(TabStage)
	}
	if p.PhoneTab == nil {
		p.PhoneTab = ui.NewSignal(PhoneMessages)
	}
	if p.Rev == nil {
		p.Rev = ui.NewSignal[uint64](0)
	}
	if p.Busy == nil {
		p.Busy = ui.NewSignal(false)
	}
	if p.BusyLabel == nil {
		p.BusyLabel = ui.NewSignal("")
	}
	if p.StatusText == nil {
		p.StatusText = ui.NewSignal("")
	}
	if p.ErrorText == nil {
		p.ErrorText = ui.NewSignal("")
	}
	if p.Input == nil {
		p.Input = ui.NewSignal("")
	}
	if p.PhonePeerID == nil {
		p.PhonePeerID = ui.NewSignal(GroupChatPeerID)
	}
	if p.PhoneInput == nil {
		p.PhoneInput = ui.NewSignal("")
	}
	if p.MomentInput == nil {
		p.MomentInput = ui.NewSignal("")
	}
	if p.GalgameMode == nil {
		p.GalgameMode = ui.NewSignal(false)
	}
	if p.SummaryDialogOpen == nil {
		p.SummaryDialogOpen = ui.NewSignal(false)
	}
	if p.SummaryText == nil {
		p.SummaryText = ui.NewSignal("")
	}
	if p.PositionDialogOpen == nil {
		p.PositionDialogOpen = ui.NewSignal(false)
	}
	if p.BranchDialogOpen == nil {
		p.BranchDialogOpen = ui.NewSignal(false)
	}
	if p.BranchTitleInput == nil {
		p.BranchTitleInput = ui.NewSignal("")
	}
	if p.StealthDialogOpen == nil {
		p.StealthDialogOpen = ui.NewSignal(false)
	}
	return p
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
				if p.OnBack != nil {
					p.OnBack()
				}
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
	} else if p.Archive != nil && len(p.Archive.World.Locations) > 0 {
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
					if p.OnInferMapFromBook != nil {
						p.OnInferMapFromBook()
					}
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
				if p.OnStop != nil {
					p.OnStop()
				}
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
	if p.Archive == nil || len(p.Archive.Sessions) == 0 {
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
	if p.Archive != nil {
		return p.Archive.World
	}
	return roleplay.World{}
}

func activeWorldPtr(p Props) *roleplay.World {
	if sess := activeSession(p); sess != nil {
		return &sess.World
	}
	if p.Archive != nil {
		return &p.Archive.World
	}
	return nil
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

func bumpRev(p Props) {
	if p.Rev != nil {
		p.Rev.Set(p.Rev.Peek() + 1)
	}
	if p.OnWorldConfigChanged != nil {
		p.OnWorldConfigChanged()
	}
}

func bumpCharacters(p Props) {
	if p.Rev != nil {
		p.Rev.Set(p.Rev.Peek() + 1)
	}
	if p.OnCharactersChanged != nil {
		p.OnCharactersChanged()
	}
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
