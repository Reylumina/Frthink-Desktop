package roleplayview

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
	"frthink/internal/design"
	"frthink/internal/kit"
)

var phoneSubTabItems = []kit.TabItem[PhoneTab]{
	{Value: PhoneMessages, Label: string(PhoneMessages)},
	{Value: PhoneMoments, Label: string(PhoneMoments)},
}

func renderPhoneTab(p Props) {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Padding(design.Space3, design.Space6, design.Space4, design.Space6),
		style.Gap(design.Space3),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
			kit.SegmentedTabs(p.PhoneTab, phoneSubTabItems, "手机分区")
			ui.Spacer().Style(style.Grow(1))
			ui.Show(func() bool {
				return p.PhoneTab.Get() == PhoneMoments
			}, func() {
				kit.QuietButton("刷新朋友圈").OnClick(func() {
					p.Phone.RefreshMoments()
				})
			})
		})
		ui.Dynamic(func() {
			if p.PhoneTab.Get() == PhoneMoments {
				renderMomentsView(p)
				return
			}
			renderMessagesView(p)
		})
	})
}

func renderMessagesView(p Props) {
	world := activeWorld(p)
	playerID := effectivePlayerID(p)
	unreadCounts := countUnreadByPeer(world.Mailbox, playerID)
	conversation := phoneConversation{
		props:        p,
		world:        world,
		playerID:     playerID,
		unreadCounts: unreadCounts,
	}

	ui.Row().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Gap(design.Space4),
		style.Align(style.Stretch),
	).Children(func() {
		renderPhoneContactRail(p, phoneContacts(p.Characters), unreadCounts)
		conversation.renderCard()
	})
}

type phoneContact struct {
	id    string
	label string
}

func phoneContacts(characters []models.CharacterCard) []phoneContact {
	contacts := make([]phoneContact, 0, 1+len(characters))
	contacts = append(contacts, phoneContact{id: GroupChatPeerID, label: "群聊"})
	for _, ch := range characters {
		contacts = append(contacts, phoneContact{id: ch.ID, label: cmp.Or(strings.TrimSpace(ch.Name), ch.ID)})
	}
	return contacts
}

func renderPhoneContactRail(p Props, contacts []phoneContact, unreadCounts map[string]int) {
	kit.CardMaterial().Style(
		style.Width(220),
		style.MinHeight(0),
		style.Padding(design.Space2),
	).Children(func() {
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(kit.FillScrollStyle).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
				for _, contact := range contacts {
					renderContactItem(p, contact.id, contact.label, unreadCounts[contact.id])
				}
			})
		})
	})
}

type phoneConversation struct {
	props        Props
	world        roleplay.World
	playerID     string
	unreadCounts map[string]int
}

func (v phoneConversation) renderCard() {
	kit.CardMaterial().Style(
		style.Grow(1),
		style.MinWidth(0),
		style.MinHeight(0),
		style.Padding(design.Space4),
		style.Gap(design.Space3),
	).Children(func() {
		ui.Dynamic(func() {
			v.renderPane()
		})
	})
}

func (v phoneConversation) renderPane() {
	peerID := cmp.Or(v.props.PhonePeerID.Get(), GroupChatPeerID)
	renderPhoneConversationHeader(v.props, peerID, v.unreadCounts[peerID])
	v.renderMessageList(peerID)
	renderPhoneComposer(v.props, peerID)
}

func renderPhoneConversationHeader(p Props, peerID string, unread int) {
	title := "群聊"
	if peerID != GroupChatPeerID {
		title = characterName(p.Characters, peerID)
	}
	ui.Text(title).Style(
		style.FontSize(design.TypeHeadingSize),
		style.FontWeight(600),
		kit.TextInk(),
	)
	kit.HairlineRule()
	if peerID != GroupChatPeerID {
		renderContactDetailCard(p, peerID, unread)
	}
}

func (v phoneConversation) renderMessageList(peerID string) {
	msgs := filterMessagesForPeer(v.world.Mailbox, peerID)
	ui.ScrollView().Scrollbars(true).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
	).Children(func() {
		if len(msgs) == 0 {
			kit.EmptyState(kit.IconBook, "暂无消息", "发送一条消息开始联系。", "", nil)
			return
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			for _, msg := range msgs {
				renderMessageBubble(v.props, msg, v.playerID)
			}
		})
	})
}

func renderPhoneComposer(p Props, peerID string) {
	send := func() {
		text := strings.TrimSpace(p.PhoneInput.Peek())
		if text == "" {
			return
		}
		p.Phone.SendPhoneMessage(peerID, text)
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		field := ui.TextInput(p.PhoneInput).Placeholder("点击发送消息…").OnSubmit(send).Label("手机消息输入")
		kit.ApplyFieldSurface(field, design.RadiusControl).Style(
			style.Grow(1),
			style.Height(design.ControlHeightComfort),
			style.Padding(0, design.Space3),
			style.FontSize(design.TypeSmallSize),
			kit.TextInk(),
		)
		kit.PrimaryButtonHeight("发送消息", design.ControlHeightComfort).OnClick(send)
	})
}

func renderContactItem(p Props, peerID, label string, unread int) {
	c := ui.Current()
	row := kit.Clickable().Label(label).Style(
		style.Width(style.Fill),
		style.Height(design.ControlHeightComfort),
		style.Padding(0, design.Space3),
		style.Radius(design.RadiusControl),
		style.Align(style.Center),
		style.Gap(design.Space2),
		kit.MotionHover,
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			if cmp.Or(p.PhonePeerID.Get(), GroupChatPeerID) == peerID {
				return style.Background(pal.Selected)
			}
			return style.Of(
				style.Background(style.Transparent),
				style.Hover(style.Background(pal.Hover)),
			)
		}),
	)
	row.OnClick(func() {
		p.PhonePeerID.Set(peerID)
		p.Phone.SelectPhonePeer(peerID)
	})
	row.Children(func() {
		ui.Text(label).Style(
			style.Grow(1),
			style.FontSize(design.TypeSmallSize),
			style.MaxLines(1),
			kit.TextInk(),
		)
		if unread > 0 {
			kit.StatusBadge(fmt.Sprintf("%d", unread), kit.StatusActive)
		}
	})
}

func renderMessageBubble(p Props, msg roleplay.PhoneMessage, playerID string) {
	c := ui.Current()
	outbound := msg.Sender == playerID || msg.Sender == "player"
	align := style.Start
	if outbound {
		align = style.End
	}
	senderName := characterName(p.Characters, msg.Sender)
	if outbound {
		senderName = "我"
	}

	ui.Column().Style(style.Width(style.Fill), style.Align(align), style.Gap(2)).Children(func() {
		meta := senderName
		if strings.TrimSpace(msg.Time) != "" {
			meta += " · " + msg.Time
		}
		ui.Text(meta).Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
		ui.Box().Style(
			style.Padding(design.Space2, design.Space3),
			style.Radius(design.RadiusControl),
			style.MaxWidth(420),
			kit.DeskStyle(c, func(pal design.Palette) style.Attr {
				if outbound {
					return style.Of(
						style.Background(pal.Accent),
						style.TextColor(pal.OnAccent),
					)
				}
				return style.Of(
					style.Background(pal.Field),
					style.TextColor(pal.Ink),
				)
			}),
		).Children(func() {
			ui.Text(msg.Text).Style(
				style.FontSize(design.TypeSmallSize),
				style.LineHeight(design.TypeSmallLine),
			)
		})
	})
}

func renderMomentsView(p Props) {
	world := activeWorld(p)
	playerID := effectivePlayerID(p)

	ui.Column().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Gap(design.Space3),
	).Children(func() {
		// Compose new moment card.
		kit.CardMaterial().Style(
			style.Width(style.Fill),
			style.Padding(design.Space3),
			style.Gap(design.Space2),
		).Children(func() {
			publish := func() {
				text := strings.TrimSpace(p.MomentInput.Peek())
				if text == "" {
					return
				}
				p.Phone.PostMoment(text)
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				field := ui.TextInput(p.MomentInput).Placeholder("这一刻的想法…").OnSubmit(publish).Label("发表朋友圈")
				kit.ApplyFieldSurface(field, design.RadiusControl).Style(
					style.Grow(1),
					style.Height(design.ControlHeightComfort),
					style.Padding(0, design.Space3),
					style.FontSize(design.TypeSmallSize),
					kit.TextInk(),
				)
				kit.PrimaryButtonHeight("发表", design.ControlHeightComfort).OnClick(publish)
			})
		})

		ui.ScrollView().Scrollbars(true).KeepScrollbars(false).Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinHeight(0),
		).Children(func() {
			if len(world.Moments) == 0 {
				kit.CardMaterial().Style(style.Width(style.Fill)).Children(func() {
					kit.EmptyState(
						kit.IconSpark,
						"还没有朋友圈动态，点上方刷新或发一条",
						"",
						"",
						nil,
					)
				})
				return
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
				for _, post := range world.Moments {
					renderMomentCard(p, post, playerID)
				}
			})
		})
	})
}

func renderMomentCard(p Props, post roleplay.MomentPost, playerID string) {
	view := momentCardView{ctx: ui.Current(), props: p, post: post, playerID: playerID}
	likeLabel := view.likeLabel()
	commentSig := ui.NewSignal("")
	replyToSig := ui.NewSignal("")

	kit.CardMaterial().Style(
		style.Width(style.Fill),
		style.Padding(design.Space4),
		style.Gap(design.Space2),
	).Children(func() {
		view.renderHeader(likeLabel)
		renderMomentBody(view.post)
		renderMomentComments(view.post.Comments)
		view.renderReplyChoices(replyToSig)
		view.renderComposer(commentSig, replyToSig)
	})
}

type momentCardView struct {
	ctx      *ui.Context
	props    Props
	post     roleplay.MomentPost
	playerID string
}

func (v momentCardView) likeLabel() string {
	label := "赞"
	if slices.Contains(v.post.LikedBy, v.playerID) || slices.Contains(v.post.LikedBy, "player") {
		label = "已赞"
	}
	return fmt.Sprintf("%s (%d)", label, len(v.post.LikedBy))
}

func (v momentCardView) renderHeader(likeLabel string) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		ui.Text(cmp.Or(strings.TrimSpace(v.post.AuthorName), v.post.AuthorID)).Style(
			style.FontSize(design.TypeUISize),
			style.FontWeight(600),
			kit.TextInk(),
		)
		if strings.TrimSpace(v.post.Time) != "" {
			ui.Text(v.post.Time).Style(style.FontSize(design.TypeCaptionSize), kit.TextTertiary())
		}
		if strings.TrimSpace(v.post.Location) != "" {
			kit.StatusPill(v.post.Location, kit.DeskColor(v.ctx, func(pal design.Palette) style.Color { return pal.InkMuted }))
		}
		ui.Spacer().Style(style.Grow(1))
		kit.QuietButton(likeLabel).OnClick(func() {
			v.props.Phone.ToggleMomentLike(v.post.ID)
		})
	})
}

func renderMomentBody(post roleplay.MomentPost) {
	ui.Text(post.Text).Style(
		style.Width(style.Fill),
		style.FontSize(design.TypeUISize),
		style.LineHeight(design.TypeBodyLine),
		kit.TextInk(),
	)
}

func renderMomentComments(comments []roleplay.MomentComment) {
	if len(comments) == 0 {
		return
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space1),
		kit.BgField(),
	).Children(func() {
		for _, cm := range comments {
			ui.Text(momentCommentHead(cm)+"："+cm.Text).Style(
				style.Width(style.Fill),
				style.FontSize(design.TypeCaptionSize),
				style.LineHeight(design.TypeCaptionLine),
				kit.TextInk(),
			)
		}
	})
}

func momentCommentHead(cm roleplay.MomentComment) string {
	head := cmp.Or(strings.TrimSpace(cm.AuthorName), cm.AuthorID)
	if reply := strings.TrimSpace(cm.ReplyToAuthorName); reply != "" {
		head += " 回复 " + reply
	}
	return head
}

func (v momentCardView) renderReplyChoices(replyToSig *ui.Signal[string]) {
	targets := momentReplyTargets(v.post, v.playerID)
	if len(targets) == 0 {
		return
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Wrap(true),
	).Children(func() {
		ui.Text("回复对象").Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextTertiary(),
		)
		replyTargetChip("不指定回复", "", replyToSig)
		for _, name := range targets {
			replyTargetChip("回复 "+name, name, replyToSig)
		}
	})
}

func (v momentCardView) renderComposer(commentSig, replyToSig *ui.Signal[string]) {
	sendComment := func() {
		text := strings.TrimSpace(commentSig.Peek())
		if text == "" {
			return
		}
		v.props.Phone.CommentMoment(v.post.ID, strings.TrimSpace(replyToSig.Peek()), text)
		commentSig.Set("")
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		field := ui.TextInput(commentSig).Placeholder("写下评论…").OnSubmit(sendComment).Label("评论 " + v.post.ID)
		kit.ApplyFieldSurface(field, design.RadiusTight).Style(
			style.Grow(1),
			style.Height(design.ControlHeight),
			style.Padding(0, design.Space3),
			style.FontSize(design.TypeCaptionSize),
			kit.TextInk(),
		)
		kit.QuietButton("评论").OnClick(sendComment)
	})
}

func renderContactDetailCard(p Props, peerID string, unread int) {
	c := ui.Current()
	world := activeWorld(p)
	name := characterName(p.Characters, peerID)
	card, hasCard := findCharacterCard(p.Characters, peerID)
	state, hasState := world.CharacterStates[peerID]
	muted := kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })
	active := kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Accent })
	danger := kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Danger })

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Radius(design.RadiusControl),
		style.Gap(design.Space2),
		kit.BgField(),
	).Children(func() {
		renderContactDetailHeader(name, unread, hasState, state, muted, active, danger)
		details := contactDetailLines(world, card, hasCard, state, hasState, name)
		if len(details) == 0 {
			ui.Text("暂无更多角色状态").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(muted),
			)
			return
		}
		renderContactDetailPills(details, muted)
	})
}

func findCharacterCard(characters []models.CharacterCard, id string) (models.CharacterCard, bool) {
	if index := slices.IndexFunc(characters, func(ch models.CharacterCard) bool { return ch.ID == id }); index >= 0 {
		return characters[index], true
	}
	return models.CharacterCard{}, false
}

func renderContactDetailHeader(name string, unread int, hasState bool, state roleplay.CharacterState, muted, active, danger func() style.Color) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Wrap(true),
	).Children(func() {
		ui.Text(name).Style(
			style.FontSize(design.TypeUISize),
			style.FontWeight(600),
			kit.TextInk(),
		)
		unreadColor := muted
		if unread > 0 {
			unreadColor = active
		}
		kit.StatusPill(fmt.Sprintf("未读 %d 条", unread), unreadColor)
		if hasState && state.Deceased {
			kit.StatusPill("已故", danger)
		}
		if hasState && state.Locked {
			kit.StatusPill("锁定", muted)
		}
	})
}

func contactDetailLines(world roleplay.World, card models.CharacterCard, hasCard bool, state roleplay.CharacterState, hasState bool, name string) []string {
	details := make([]string, 0, 8)
	if hasCard {
		if identity := strings.TrimSpace(card.Identity); identity != "" {
			details = append(details, "身份："+identity)
		}
	}
	if hasState {
		details = append(details, characterStateDetails(world, state)...)
	} else if summary := characterSnapshotSummary(card, name); summary != "" {
		details = append(details, summary)
	}
	return details
}

func characterStateDetails(world roleplay.World, state roleplay.CharacterState) []string {
	details := make([]string, 0, 6)
	if loc := strings.TrimSpace(state.LocationID); loc != "" {
		details = append(details, "位置："+locationName(world, loc))
	}
	if mood := strings.TrimSpace(state.Mood); mood != "" {
		details = append(details, "心情："+mood)
	}
	if tags := joinNonEmpty(state.StatusTags, "、"); tags != "" {
		details = append(details, "状态："+tags)
	}
	if intent := strings.TrimSpace(state.CurrentIntent); intent != "" {
		details = append(details, "意图："+intent)
	}
	if activity := strings.TrimSpace(state.DailyActivity); activity != "" {
		details = append(details, "日程："+activity)
	}
	if state.Affection != 0 || state.Trust != 0 {
		details = append(details, fmt.Sprintf("好感 %d · 信任 %d", state.Affection, state.Trust))
	}
	return details
}

func characterSnapshotSummary(card models.CharacterCard, name string) string {
	if card.DynamicSnapshot == nil {
		return ""
	}
	summary := strings.TrimSpace(card.DynamicSnapshot.RenderedSummary(name))
	if summary == "" {
		return ""
	}
	return strings.TrimPrefix(summary, "• ")
}

func renderContactDetailPills(details []string, muted func() style.Color) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Wrap(true),
	).Children(func() {
		for _, detail := range details {
			kit.StatusPill(detail, muted)
		}
	})
}

func momentReplyTargets(post roleplay.MomentPost, playerID string) []string {
	out := make([]string, 0, 1+len(post.Comments))
	add := func(authorID, authorName string) {
		if authorID != "" && authorID == playerID {
			return
		}
		name := strings.TrimSpace(authorName)
		if name == "" {
			name = strings.TrimSpace(authorID)
		}
		if name == "" || slices.Contains(out, name) {
			return
		}
		out = append(out, name)
	}
	add(strings.TrimSpace(post.AuthorID), post.AuthorName)
	for _, comment := range post.Comments {
		add(strings.TrimSpace(comment.AuthorID), comment.AuthorName)
	}
	return out
}

func replyTargetChip(label, target string, selected *ui.Signal[string]) ui.Element {
	c := ui.Current()
	active := func() bool { return selected.Get() == target }
	attrs := []style.Attr{
		style.Height(24),
		style.Padding(0, design.Space2),
		style.Radius(design.RadiusPill),
		style.Align(style.Center),
		style.Justify(style.Center),
		kit.MotionHover,
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			if active() {
				return style.Of(
					style.Background(pal.Accent.Alpha(0.12)),
					style.BorderWidth(1),
					style.BorderColor(pal.Accent),
				)
			}
			return style.Of(
				style.Background(pal.Paper),
				style.BorderWidth(1),
				style.BorderColor(pal.Rule),
				style.Hover(style.Background(pal.Hover)),
			)
		}),
	}
	btn := kit.Clickable().Label(label).FocusRing(false).AccessSelected(active).Style(attrs...)
	btn.OnClick(func() {
		selected.Set(target)
	})
	btn.Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeCaptionSize),
			style.MaxLines(1),
			kit.DeskStyle(c, func(pal design.Palette) style.Attr {
				if active() {
					return style.Of(style.FontWeight(600), style.TextColor(pal.Accent))
				}
				return style.TextColor(pal.InkMuted)
			}),
		)
	})
	return btn
}

func joinNonEmpty(values []string, sep string) string {
	filtered := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			filtered = append(filtered, trimmed)
		}
	}
	return strings.Join(filtered, sep)
}

func countUnreadByPeer(mailbox []roleplay.PhoneMessage, playerID string) map[string]int {
	counts := map[string]int{}
	for _, msg := range mailbox {
		if msg.Read {
			continue
		}
		if msg.Recipient == GroupChatPeerID {
			counts[GroupChatPeerID]++
		} else if msg.Sender != playerID && msg.Sender != "player" {
			counts[msg.Sender]++
		}
	}
	return counts
}

func filterMessagesForPeer(mailbox []roleplay.PhoneMessage, peerID string) []roleplay.PhoneMessage {
	out := slices.DeleteFunc(slices.Clone(mailbox), func(msg roleplay.PhoneMessage) bool {
		return !messageVisibleToPeer(msg, peerID)
	})
	if len(out) == 0 {
		return nil
	}
	return out
}

func messageVisibleToPeer(msg roleplay.PhoneMessage, peerID string) bool {
	if peerID == GroupChatPeerID {
		return msg.Recipient == GroupChatPeerID
	}
	return msg.Recipient != GroupChatPeerID && (msg.Sender == peerID || msg.Recipient == peerID)
}
