package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/roleplayview"
	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
	"frthink/internal/core/taskrun"
)

// roleplayController owns the free-form roleplay workbench state, reactive
// signals, encrypted archive persistence, and background AI tasks.
type roleplayController struct {
	host       roleplayHost
	confirm    *confirmController
	shelf      *shelfController
	fileDialog *fileDialogController

	tab                                                                           *ui.Signal[roleplayview.Tab]
	phoneTab                                                                      *ui.Signal[roleplayview.PhoneTab]
	rev                                                                           *ui.Signal[uint64]
	busy                                                                          *ui.Signal[bool]
	busyLabel, statusText, errorText, input, phonePeerID, phoneInput, momentInput *ui.Signal[string]
	summaryDialogOpen, positionDialogOpen, branchDialogOpen, stealthDialogOpen    *ui.Signal[bool]
	summaryText, branchTitleInput                                                 *ui.Signal[string]
	galgameMode                                                                   *ui.Signal[bool]

	task      taskrun.Slot
	projectID string
	session   *Session
	archive   roleplay.Archive
	loaded    bool
}

type roleplayHost interface {
	controllerRuntimeHost
	controllerAsyncHost
	sessionPersistenceHost
	pageWidth() float32
	contentWidth() float32
	uiFontSignal() *ui.Signal[string]
	settingsDocument() *models.AppSettings
	readyProvider(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
}

func newRoleplayController(host roleplayHost, shelf *shelfController, confirm *confirmController, fileDialog *fileDialogController) *roleplayController {
	return &roleplayController{
		host: host, shelf: shelf, confirm: confirm, fileDialog: fileDialog,
		tab: ui.NewSignal(roleplayview.TabStage), phoneTab: ui.NewSignal(roleplayview.PhoneMessages),
		rev: ui.NewSignal[uint64](0), busy: ui.NewSignal(false), galgameMode: ui.NewSignal(false),
		busyLabel: ui.NewSignal(""), statusText: ui.NewSignal(""), errorText: ui.NewSignal(""),
		input: ui.NewSignal(""), phonePeerID: ui.NewSignal(roleplayview.GroupChatPeerID),
		phoneInput: ui.NewSignal(""), momentInput: ui.NewSignal(""),
		summaryDialogOpen: ui.NewSignal(false), summaryText: ui.NewSignal(""),
		positionDialogOpen: ui.NewSignal(false), branchDialogOpen: ui.NewSignal(false),
		branchTitleInput: ui.NewSignal(""), stealthDialogOpen: ui.NewSignal(false),
	}
}

func (c *roleplayController) bumpRev() {
	bumpRevSignal(c.host, c.rev)
}

func (c *roleplayController) setBusy(b bool, l string) {
	writeSignal(c.host, c.busy, b)
	writeSignal(c.host, c.busyLabel, l)
}

func (c *roleplayController) setStatus(m string) {
	writeSignal(c.host, c.errorText, "")
	writeSignal(c.host, c.statusText, m)
}

func (c *roleplayController) setError(m string) {
	writeSignal(c.host, c.statusText, "")
	writeSignal(c.host, c.errorText, m)
}

func (c *roleplayController) loadForProject(s *Session) {
	c.session = s
	if c.loaded && c.projectID == s.Project.ID {
		return
	}
	c.projectID = s.Project.ID
	c.loaded = true
	c.setStatus("")
	c.setError("")

	if ws := c.host.Workspace(); ws != nil {
		arch, ok, err := ws.LoadRoleplayArchive(s.Project.ID)
		if err != nil {
			c.setError("读取演绎存档失败：" + err.Error())
		} else if ok {
			arch.Normalize()
			c.ensureActiveSession(&arch)
			c.archive = arch
			c.bumpRev()
			return
		}
	}

	arch := roleplay.Archive{
		FormatVersion: roleplay.ArchiveFormatV1,
		Sessions:      []roleplay.Session{},
		World:         roleplay.BootstrapWorldFromBook(s.Project.Title, s.Payload.World),
	}
	c.ensureActiveSession(&arch)
	arch.Normalize()
	c.archive = arch
	c.bumpRev()
}

func (c *roleplayController) ensureActiveSession(arch *roleplay.Archive) {
	if len(arch.Sessions) == 0 {
		if len(arch.World.Locations) == 0 {
			return
		}
		sess := roleplay.NewSession("默认存档", arch.World, arch.World.PlayerCharacterID)
		roleplay.EnsureStartTurn(&sess)
		arch.Sessions = append(arch.Sessions, sess)
		arch.ActiveID = sess.ID
		return
	}
	for i := range arch.Sessions {
		if arch.Sessions[i].ID == arch.ActiveID {
			return
		}
	}
	arch.ActiveID = arch.Sessions[0].ID
}

func (c *roleplayController) activeSessionPtr() *roleplay.Session {
	if len(c.archive.Sessions) == 0 {
		return nil
	}
	for i := range c.archive.Sessions {
		if c.archive.Sessions[i].ID == c.archive.ActiveID {
			return &c.archive.Sessions[i]
		}
	}
	return &c.archive.Sessions[0]
}

func (c *roleplayController) ensureSessionForAction() *roleplay.Session {
	if sess := c.activeSessionPtr(); sess != nil {
		return sess
	}
	w := roleplay.CloneWorld(c.archive.World)
	if len(w.Locations) == 0 {
		w = roleplay.BootstrapWorldFromBook(c.session.Project.Title, c.session.Payload.World)
		c.archive.World = roleplay.CloneWorld(w)
	}
	sess := roleplay.NewSession("默认存档", w, w.PlayerCharacterID)
	roleplay.EnsureStartTurn(&sess)
	c.archive.Sessions = append(c.archive.Sessions, sess)
	c.archive.ActiveID = sess.ID
	return &c.archive.Sessions[len(c.archive.Sessions)-1]
}

func (c *roleplayController) saveArchive() {
	if ws := c.host.Workspace(); c.projectID != "" && ws != nil {
		if err := ws.SaveRoleplayArchive(c.projectID, c.archive); err != nil {
			c.setError("保存演绎存档失败：" + err.Error())
			c.host.Toast("保存演绎存档失败：" + err.Error())
		}
	}
	c.bumpRev()
}

func (c *roleplayController) playerID() string {
	if sess := c.activeSessionPtr(); sess != nil {
		if id := cmp.Or(strings.TrimSpace(sess.PlayerCharacterID), strings.TrimSpace(sess.World.PlayerCharacterID)); id != "" {
			return id
		}
	}
	return cmp.Or(strings.TrimSpace(c.archive.World.PlayerCharacterID), "player")
}

func (c *roleplayController) characterName(id string) string {
	for _, ch := range c.session.Payload.World.Characters {
		if ch.ID == id {
			return cmp.Or(strings.TrimSpace(ch.Name), ch.ID)
		}
	}
	if id == "" || id == "player" {
		return "我"
	}
	return id
}

func (c *roleplayController) page(id string) {
	s := c.host.Session()
	if s == nil || s.Project.ID != id {
		return
	}
	c.loadForProject(s)

	roleplayview.Render(roleplayview.Props{
		UIFont:             c.host.uiFontSignal(),
		ProjectTitle:       s.Project.Title,
		Narrow:             isNarrow() || c.host.pageWidth() < 760,
		ContentWidth:       c.host.contentWidth(),
		Archive:            c.archive,
		Characters:         s.Payload.World.Characters,
		PlayerID:           c.playerID(),
		Tab:                c.tab,
		PhoneTab:           c.phoneTab,
		Rev:                c.rev,
		Busy:               c.busy,
		BusyLabel:          c.busyLabel,
		StatusText:         c.statusText,
		ErrorText:          c.errorText,
		Input:              c.input,
		PhonePeerID:        c.phonePeerID,
		PhoneInput:         c.phoneInput,
		MomentInput:        c.momentInput,
		SummaryDialogOpen:  c.summaryDialogOpen,
		SummaryText:        c.summaryText,
		PositionDialogOpen: c.positionDialogOpen,
		BranchDialogOpen:   c.branchDialogOpen,
		BranchTitleInput:   c.branchTitleInput,
		StealthDialogOpen:  c.stealthDialogOpen,
		GalgameMode:        c.galgameMode,
		Navigation:         c,
		Stage:              c,
		Playback:           c,
		Phone:              c,
		World:              c,
		Cast:               c,
		Images:             c,
	})
}

func (c *roleplayController) Back() {
	c.host.switchPage(routeWrite(c.projectID))
}

func (c *roleplayController) NewSave(title string) {
	if c.task.Active() {
		c.setError("当前书稿有进行中的演绎任务，请先停止后再切换")
		return
	}
	trimmed := cmp.Or(strings.TrimSpace(title), fmt.Sprintf("存档 %d", len(c.archive.Sessions)+1))
	if len(c.archive.Sessions) == 0 {
		sess := roleplay.NewSession(trimmed, c.archive.World, c.archive.World.PlayerCharacterID)
		roleplay.EnsureStartTurn(&sess)
		c.archive.Sessions = append(c.archive.Sessions, sess)
		c.archive.ActiveID = sess.ID
	} else {
		branch := roleplay.CreateBranch(&c.archive, trimmed)
		if idx := slices.IndexFunc(c.archive.Sessions, func(s roleplay.Session) bool { return s.ID == branch.ID }); idx >= 0 && len(c.archive.Sessions[idx].Turns) == 0 {
			roleplay.EnsureStartTurn(&c.archive.Sessions[idx])
		}
	}
	c.setStatus("已创建新存档：" + trimmed)
	c.saveArchive()
}

func (c *roleplayController) SelectSession(sessionID string) {
	if c.task.Active() {
		c.setError("当前书稿有进行中的演绎任务，请先停止后再切换")
		return
	}
	for i := range c.archive.Sessions {
		if c.archive.Sessions[i].ID == sessionID {
			c.archive.ActiveID = sessionID
			c.setStatus("已切换至：" + cmp.Or(strings.TrimSpace(c.archive.Sessions[i].Title), "默认存档"))
			c.saveArchive()
			return
		}
	}
}

func (c *roleplayController) Stop() {
	c.task.Stop()
	c.setBusy(false, "")
	c.setStatus("已停止当前演绎任务")
}

func (c *roleplayController) prepareAITask(label string) (models.AppSettings, models.ProviderSetting, string, bool) {
	if c.task.Active() {
		c.setError("当前已有进行中的演绎任务，请稍候或先停止")
		return models.AppSettings{}, models.ProviderSetting{}, "", false
	}
	settings := c.host.settingsDocument().Clone()
	provider, key, ok := c.host.readyProvider(settings.ActiveProvider())
	if !ok {
		return models.AppSettings{}, models.ProviderSetting{}, "", false
	}
	c.setBusy(true, label)
	c.setStatus("")
	c.setError("")
	return settings, provider.Clone(), key, true
}

func (c *roleplayController) taskResult[T any](res slotTaskResult[T], projectID, cancelMsg, errPrefix string) (T, bool) {
	if !res.Current || c.projectID != projectID {
		return res.Value, false
	}
	c.setBusy(false, "")
	switch {
	case res.Canceled:
		c.setStatus(cancelMsg)
		return res.Value, false
	case res.Err != nil:
		c.setError(errPrefix + res.Err.Error())
		return res.Value, false
	default:
		return res.Value, true
	}
}

func (c *roleplayController) runSessionTask(sess *roleplay.Session, label, cancelMsg, errPrefix, doneMsg string, work func(context.Context, models.AppSettings, models.ProviderSetting, string, *roleplay.Session) error, clearInput *ui.Signal[string]) {
	settings, prov, key, ok := c.prepareAITask(label)
	if !ok {
		return
	}
	snap := roleplay.CloneSession(*sess)
	sessID := snap.ID
	projectID := c.projectID

	runSlotTask(c.host, &c.task, taskrun.KindRoleplay, label, 0,
		func(ctx context.Context, _ uint64) (roleplay.Session, error) {
			if err := work(ctx, settings, prov, key, &snap); err != nil {
				return roleplay.Session{}, err
			}
			return snap, nil
		},
		func(res slotTaskResult[roleplay.Session]) {
			updated, ok := c.taskResult(res, projectID, cancelMsg, errPrefix)
			if !ok {
				return
			}
			c.replaceSessionByID(sessID, updated)
			if clearInput != nil {
				writeSignal(c.host, clearInput, "")
			}
			c.setStatus(doneMsg)
			c.saveArchive()
		},
	)
}

func (c *roleplayController) runTurn(label string, req roleplay.TurnRequest, clearInput *ui.Signal[string]) {
	sess := c.ensureSessionForAction()
	chars := models.CloneCharacterCards(c.session.Payload.World.Characters)
	wb := models.CloneWorldbookEntries(c.session.Payload.World.WorldbookEntries)
	c.runSessionTask(sess, label, "已停止当前演绎任务", "演绎失败：", "",
		func(ctx context.Context, settings models.AppSettings, prov models.ProviderSetting, key string, snap *roleplay.Session) error {
			_, _, err := c.host.providerRuntime().RunRoleplayTurn(ctx, settings, prov, key, snap, req, chars, wb)
			return err
		}, clearInput)
}

func (c *roleplayController) Speak(text string) {
	c.runTurn("正在演绎发言…", roleplay.TurnRequest{Action: roleplay.ActionSpeak, ActorID: c.playerID(), Input: text}, c.input)
}

func (c *roleplayController) Observe() {
	c.runTurn("正在观察场景…", roleplay.TurnRequest{Action: roleplay.ActionObserve, ActorID: c.playerID(), Input: "观察"}, nil)
}

func (c *roleplayController) ChooseOption(option string) {
	c.runTurn("正在推进选择…", roleplay.TurnRequest{Action: roleplay.ActionAction, ActorID: c.playerID(), Input: option}, nil)
}

func (c *roleplayController) SuggestedClick(act roleplay.SuggestedAction) {
	c.runTurn("正在执行行动…", roleplay.TurnRequest{Action: roleplay.ActionAction, ActorID: c.playerID(), Input: act.Label, AdvanceSlot: act.AdvanceSlot}, nil)
}

func (c *roleplayController) ReplayTurn(turnID string) {
	sess := c.activeSessionPtr()
	if sess == nil {
		return
	}
	chars := models.CloneCharacterCards(c.session.Payload.World.Characters)
	wb := models.CloneWorldbookEntries(c.session.Payload.World.WorldbookEntries)
	c.runSessionTask(sess, "正在重抽本回合…", "已取消重抽", "重抽失败：", "已生成新版本",
		func(ctx context.Context, settings models.AppSettings, prov models.ProviderSetting, key string, snap *roleplay.Session) error {
			_, err := c.host.providerRuntime().RunRoleplayReplay(ctx, settings, prov, key, snap, turnID, chars, wb)
			return err
		}, nil)
}

func (c *roleplayController) SendPhoneMessage(peerID, text string) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return
	}
	if peerID == roleplayview.GroupChatPeerID {
		c.runTurn("正在回复群聊…", roleplay.TurnRequest{Action: roleplay.ActionGroupChat, ActorID: c.playerID(), Input: trimmed}, nil)
		writeSignal(c.host, c.phoneInput, "")
		return
	}
	ti := slices.IndexFunc(c.session.Payload.World.Characters, func(ch models.CharacterCard) bool { return ch.ID == peerID })
	if ti < 0 {
		c.setError("未找到对应的联系人")
		return
	}
	target := models.CloneCharacterCards([]models.CharacterCard{c.session.Payload.World.Characters[ti]})[0]
	sess := c.ensureSessionForAction()
	label := "正在等待 " + cmp.Or(strings.TrimSpace(target.Name), target.ID) + " 回复…"
	c.runSessionTask(sess, label, "已停止消息回复", "发送消息失败：", "",
		func(ctx context.Context, settings models.AppSettings, prov models.ProviderSetting, key string, snap *roleplay.Session) error {
			_, _, err := c.host.providerRuntime().RunRoleplayPhoneReply(ctx, settings, prov, key, snap, target, "phone", trimmed)
			return err
		}, c.phoneInput)
}

func (c *roleplayController) SelectPhonePeer(peerID string) {
	if sess := c.activeSessionPtr(); roleplay.MarkPhoneRead(sess, peerID) {
		c.saveArchive()
	}
}

func (c *roleplayController) RefreshMoments() {
	sess := c.ensureSessionForAction()
	chars := models.CloneCharacterCards(c.session.Payload.World.Characters)

	c.runSessionTask(sess, "正在刷新朋友圈…", "已停止刷新朋友圈", "刷新朋友圈失败：", "朋友圈已更新",
		func(ctx context.Context, settings models.AppSettings, prov models.ProviderSetting, key string, snap *roleplay.Session) error {
			_, err := c.host.providerRuntime().RunRoleplayMoments(ctx, settings, prov, key, snap, chars)
			return err
		}, nil)
}

func (c *roleplayController) Summarize() {
	sess := c.activeSessionPtr()
	if sess == nil {
		c.setError("当前没有可总结的存档")
		return
	}
	settings, prov, key, ok := c.prepareAITask("正在生成剧情总结…")
	if !ok {
		return
	}
	snap := roleplay.CloneSession(*sess)
	projectID := c.projectID

	runSlotTask(c.host, &c.task, taskrun.KindRoleplay, "正在生成剧情总结…", 0,
		func(ctx context.Context, _ uint64) (string, error) {
			return c.host.providerRuntime().RunRoleplaySummary(ctx, settings, prov, key, snap)
		},
		func(res slotTaskResult[string]) {
			summary, ok := c.taskResult(res, projectID, "已停止剧情总结", "生成剧情总结失败：")
			if !ok {
				return
			}
			writeSignal(c.host, c.summaryText, summary)
			writeSignal(c.host, c.summaryDialogOpen, true)
			c.setStatus("")
		},
	)
}

func (c *roleplayController) InferMapFromBook() {
	manuscript, err := c.session.FullManuscript(c.host)
	if err != nil {
		c.setError("读取正文失败：" + err.Error())
		return
	}
	if strings.TrimSpace(manuscript) == "" {
		c.setError("当前正文为空，请先在演绎配置中手动建立地点")
		return
	}
	settings, prov, key, ok := c.prepareAITask("正在从正文归纳地图…")
	if !ok {
		return
	}
	projectID := c.projectID
	bookTitle := c.session.Project.Title

	type mapResult struct {
		locations []roleplay.Location
		routes    []roleplay.Route
	}

	runSlotTask(c.host, &c.task, taskrun.KindRoleplay, "正在从正文归纳地图…", 0,
		func(ctx context.Context, _ uint64) (mapResult, error) {
			locs, routes, err := c.host.providerRuntime().RunRoleplayMapExtract(ctx, settings, prov, key, manuscript, bookTitle)
			return mapResult{locations: locs, routes: routes}, err
		},
		func(res slotTaskResult[mapResult]) {
			extracted, ok := c.taskResult(res, projectID, "已停止归纳地图", "归纳地图失败：")
			if !ok {
				return
			}
			roleplay.MergeExtractedMap(&c.archive.World, extracted.locations, extracted.routes)
			if sess := c.activeSessionPtr(); sess != nil {
				roleplay.MergeExtractedMap(&sess.World, extracted.locations, extracted.routes)
			} else {
				c.ensureActiveSession(&c.archive)
			}
			c.setStatus(fmt.Sprintf("已归纳 %d 个地点、%d 条路线", len(extracted.locations), len(extracted.routes)))
			c.saveArchive()
		},
	)
}

func (c *roleplayController) SwitchVariant(turnID string, variantIdx int) {
	sess := c.activeSessionPtr()
	if sess == nil {
		return
	}
	if err := roleplay.SwitchVariant(sess, turnID, variantIdx); err != nil {
		c.setError(err.Error())
		return
	}
	c.setStatus("")
	c.saveArchive()
}

func (c *roleplayController) guardBlocking(sess *roleplay.Session, run func()) {
	if blocking := roleplay.ActiveBlockingEvents(sess.World); len(blocking) > 0 {
		evTitle := cmp.Or(strings.TrimSpace(blocking[0].Label), blocking[0].ID)
		c.confirm.ask("当前事件尚未处理", fmt.Sprintf("当前地点仍有未处理事件「%s」，确定仍要继续吗？", evTitle), false, run)
		return
	}
	run()
}

func (c *roleplayController) AdvanceTime(slots int) {
	sess := c.ensureSessionForAction()
	c.guardBlocking(sess, func() {
		if _, err := roleplay.ApplyTimeAdvanceWithChars(sess, slots, c.session.Payload.World.Characters); err != nil {
			c.setError(err.Error())
			return
		}
		c.setStatus("时间推进至：" + sess.World.Clock.Label())
		c.saveArchive()
	})
}

func (c *roleplayController) runTransition(destID string, slots int, resume bool) {
	sess := c.ensureSessionForAction()
	chars := models.CloneCharacterCards(c.session.Payload.World.Characters)
	wb := models.CloneWorldbookEntries(c.session.Payload.World.WorldbookEntries)
	c.runSessionTask(sess, "正在推演转场…", "已停止转场推演", "转场推演失败：", "", func(ctx context.Context, settings models.AppSettings, prov models.ProviderSetting, key string, snap *roleplay.Session) error {
		_, err := c.host.providerRuntime().RunRoleplayTransition(ctx, settings, prov, key, snap, destID, slots, resume, chars, wb)
		return err
	}, nil)
}

func (c *roleplayController) ResumeTransition() {
	c.runTransition("", 0, true)
}

func (c *roleplayController) ClearTransition() {
	if sess := c.activeSessionPtr(); sess != nil && sess.PendingTransition != nil {
		sess.PendingTransition = nil
		sess.Revision++
		c.setStatus("已取消待完成转场")
		c.saveArchive()
	}
}

func (c *roleplayController) PredictMove(destID string) {
	c.runTransition(destID, 0, false)
}

func (c *roleplayController) PredictTime(slots int) {
	c.runTransition("", slots, false)
}

func (c *roleplayController) StepPlayback(turnID string, offset int) {
	if sess := c.activeSessionPtr(); sess != nil {
		sess.PlaybackTurnID, sess.PlaybackOffset = turnID, max(offset, 0)
		c.saveArchive()
	}
}

func (c *roleplayController) SetStealth(spotID string) {
	status := "已进入藏身处"
	if trimmed := strings.TrimSpace(spotID); trimmed == "" || trimmed == "hide:leave" {
		status = "已离开藏身处"
	}
	sess := c.ensureSessionForAction()
	if _, err := roleplay.ApplyStealth(sess, spotID); err != nil {
		c.setError(err.Error())
		return
	}
	c.setStatus(status)
	c.saveArchive()
}

func (c *roleplayController) MovePosition(charID, locID string) {
	sess := c.ensureSessionForAction()
	if _, err := roleplay.ApplyManualPosition(sess, charID, locID); err != nil {
		c.setError(err.Error())
		return
	}
	c.setStatus("已调整站位")
	c.saveArchive()
}

func (c *roleplayController) MoveTo(destID string) {
	sess := c.ensureSessionForAction()
	c.guardBlocking(sess, func() {
		if _, err := roleplay.ApplyMoveWithChars(sess, destID, c.session.Payload.World.Characters); err != nil {
			c.setError(err.Error())
			return
		}
		c.setStatus("")
		c.saveArchive()
	})
}

func (c *roleplayController) PostMoment(text string) {
	pid, name, sess := c.playerID(), c.characterName(c.playerID()), c.ensureSessionForAction()
	if _, err := roleplay.PostMoment(sess, pid, name, text, sess.World.PlayerLocationID); err != nil {
		c.setError(err.Error())
		return
	}
	writeSignal(c.host, c.momentInput, "")
	c.setStatus("已发布朋友圈")
	c.saveArchive()
}

func (c *roleplayController) ToggleMomentLike(postID string) {
	sess := c.ensureSessionForAction()
	if _, err := roleplay.ToggleMomentLike(sess, postID, c.playerID()); err != nil {
		c.setError(err.Error())
		return
	}
	c.setStatus("")
	c.saveArchive()
}

func (c *roleplayController) CommentMoment(postID, replyTo, text string) {
	pid, name := c.playerID(), c.characterName(c.playerID())
	sess := c.ensureSessionForAction()
	if _, err := roleplay.AddMomentComment(sess, postID, pid, name, replyTo, text); err != nil {
		c.setError(err.Error())
		return
	}
	c.setStatus("")
	c.saveArchive()
}

func (c *roleplayController) UpdateWorld(world roleplay.World) {
	world.Normalize()
	if sess := c.activeSessionPtr(); sess != nil {
		sess.World = roleplay.CloneWorld(world)
	}
	c.archive.World = roleplay.CloneWorld(world)
	c.saveArchive()
}

func (c *roleplayController) UpdateCharacters(characters []models.CharacterCard) {
	c.session.Payload.World.Characters = models.CloneCharacterCards(characters)
	c.session.scheduleSave(c.host)
	c.bumpRev()
}

func (c *roleplayController) ResolveImage(path string) ui.ImageSource {
	return c.shelf.localImageSource(path, 768)
}

func (c *roleplayController) pickImage(accept func(string)) {
	c.fileDialog.showOpenFile("选择图片", []string{"png", "jpg", "jpeg", "webp"}, accept)
}

func (c *roleplayController) ResolveBlockingEvent(eventID string) {
	if sess := c.activeSessionPtr(); sess != nil {
		roleplay.ResolveEvent(&sess.World, eventID)
	}
	roleplay.ResolveEvent(&c.archive.World, eventID)
	c.saveArchive()
}

func (c *roleplayController) PickLocationBackground(locIndex int) {
	c.pickImage(func(path string) {
		if sess := c.activeSessionPtr(); sess != nil && locIndex >= 0 && locIndex < len(sess.World.Locations) {
			sess.World.Locations[locIndex].BackgroundPath = path
			c.archive.World = roleplay.CloneWorld(sess.World)
		} else if locIndex >= 0 && locIndex < len(c.archive.World.Locations) {
			c.archive.World.Locations[locIndex].BackgroundPath = path
		}
		c.saveArchive()
	})
}

func (c *roleplayController) PickPortrait(charID, variantID string) {
	c.pickImage(func(path string) {
		ci := slices.IndexFunc(c.session.Payload.World.Characters, func(ch models.CharacterCard) bool { return ch.ID == charID })
		if ci < 0 {
			return
		}
		if variantID == "" {
			c.session.Payload.World.Characters[ci].PortraitPath = path
		} else {
			vi := slices.IndexFunc(c.session.Payload.World.Characters[ci].PortraitVariants, func(pv models.PortraitVariant) bool { return pv.ID == variantID })
			if vi < 0 {
				return
			}
			c.session.Payload.World.Characters[ci].PortraitVariants[vi].PortraitPath = path
		}
		c.session.scheduleSave(c.host)
		c.bumpRev()
	})
}

func (c *roleplayController) replaceSessionByID(sessionID string, updated roleplay.Session) {
	if i := slices.IndexFunc(c.archive.Sessions, func(s roleplay.Session) bool { return s.ID == sessionID }); i >= 0 {
		c.archive.Sessions[i] = updated
	}
}
