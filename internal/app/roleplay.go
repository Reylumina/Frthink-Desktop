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
	app *App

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
	archive   roleplay.Archive
	loaded    bool
}

func newRoleplayController(a *App) *roleplayController {
	return &roleplayController{
		app: a, tab: ui.NewSignal(roleplayview.TabStage), phoneTab: ui.NewSignal(roleplayview.PhoneMessages),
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
	bumpRevSignal(c.app, c.rev)
}
func (c *roleplayController) setBusy(b bool, l string) {
	writeSignal(c.app, c.busy, b)
	writeSignal(c.app, c.busyLabel, l)
}

func (c *roleplayController) setStatus(m string) {
	writeSignal(c.app, c.errorText, "")
	writeSignal(c.app, c.statusText, m)
}

func (c *roleplayController) setError(m string) {
	writeSignal(c.app, c.statusText, "")
	writeSignal(c.app, c.errorText, m)
}

func (c *roleplayController) loadForProject(s *Session) {
	if s == nil || (c.loaded && c.projectID == s.Project.ID) {
		return
	}
	c.projectID = s.Project.ID
	c.loaded = true
	c.setStatus("")
	c.setError("")

	if c.app.ws != nil {
		arch, ok, err := c.app.ws.LoadRoleplayArchive(s.Project.ID)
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
	if arch == nil {
		return
	}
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

func (c *roleplayController) ensureSessionForAction(s *Session) *roleplay.Session {
	if sess := c.activeSessionPtr(); sess != nil {
		return sess
	}
	w := roleplay.CloneWorld(c.archive.World)
	if len(w.Locations) == 0 {
		w = roleplay.BootstrapWorldFromBook(s.Project.Title, s.Payload.World)
		c.archive.World = roleplay.CloneWorld(w)
	}
	sess := roleplay.NewSession("默认存档", w, w.PlayerCharacterID)
	roleplay.EnsureStartTurn(&sess)
	c.archive.Sessions = append(c.archive.Sessions, sess)
	c.archive.ActiveID = sess.ID
	return &c.archive.Sessions[len(c.archive.Sessions)-1]
}

func (c *roleplayController) saveArchive() {
	if c.projectID != "" && c.app.ws != nil {
		if err := c.app.ws.SaveRoleplayArchive(c.projectID, c.archive); err != nil {
			c.setError("保存演绎存档失败：" + err.Error())
			c.app.Toast("保存演绎存档失败：" + err.Error())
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

func (c *roleplayController) characterName(s *Session, id string) string {
	if s != nil {
		for _, ch := range s.Payload.World.Characters {
			if ch.ID == id {
				return cmp.Or(strings.TrimSpace(ch.Name), ch.ID)
			}
		}
	}
	if id == "" || id == "player" {
		return "我"
	}
	return id
}

func (c *roleplayController) page(id string) {
	s := c.app.session
	if s == nil || s.Project.ID != id {
		return
	}
	c.loadForProject(s)

	roleplayview.Render(roleplayview.Props{
		UIFont:             c.app.uiFontFamily(),
		ProjectTitle:       s.Project.Title,
		Narrow:             isNarrow() || c.app.pageWidth() < 760,
		ContentWidth:       c.app.contentWidth(),
		Archive:            &c.archive,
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
		OnBack:             func() { c.app.switchPage(routeWrite(s.Project.ID)) },
		OnNewSave:          func(title string) { c.newSave(title) },
		OnSelectSession:    c.selectSession,
		OnStop:             c.stopTask,
		OnSpeak: func(text string) {
			c.runTurn(s, "正在演绎发言…", roleplay.TurnRequest{Action: roleplay.ActionSpeak, ActorID: c.playerID(), Input: text}, true)
		},
		OnObserve: func() {
			c.runTurn(s, "正在观察场景…", roleplay.TurnRequest{Action: roleplay.ActionObserve, ActorID: c.playerID(), Input: "观察"}, false)
		},
		OnChooseOption: func(_, option string) {
			c.runTurn(s, "正在推进选择…", roleplay.TurnRequest{Action: roleplay.ActionAction, ActorID: c.playerID(), Input: option}, false)
		},
		OnSuggestedClick: func(act roleplay.SuggestedAction) {
			c.runTurn(s, "正在执行行动…", roleplay.TurnRequest{Action: roleplay.ActionAction, ActorID: c.playerID(), Input: act.Label, AdvanceSlot: act.AdvanceSlot}, false)
		},
		OnReplayTurn:       func(turnID string) { c.runReplay(s, turnID) },
		OnSwitchVariant:    c.switchVariant,
		OnAdvanceTime:      func(slots int) { c.advanceTime(s, slots) },
		OnResumeTransition: func() { c.runTransition(s, "", 0, true) },
		OnClearTransition: func() {
			if sess := c.activeSessionPtr(); sess != nil && sess.PendingTransition != nil {
				sess.PendingTransition = nil
				sess.Revision++
				c.setStatus("已取消待完成转场")
				c.saveArchive()
			}
		},
		OnPredictMove: func(destID string) { c.runTransition(s, destID, 0, false) },
		OnPredictTime: func(slots int) { c.runTransition(s, "", slots, false) },
		OnStepPlayback: func(turnID string, offset int) {
			if sess := c.activeSessionPtr(); sess != nil {
				sess.PlaybackTurnID, sess.PlaybackOffset = turnID, max(offset, 0)
				c.saveArchive()
			}
		},
		OnEnterStealth: func(spotID string) { c.stealth(s, spotID) },
		OnLeaveStealth: func() { c.stealth(s, "") },
		OnMovePosition: func(charID, locID string) { c.movePosition(s, charID, locID) },
		OnSummarize:    func() { c.runSummarize(s) },
		OnSelectPhonePeer: func(peerID string) {
			if sess := c.activeSessionPtr(); roleplay.MarkPhoneRead(sess, peerID) {
				c.saveArchive()
			}
		},
		OnSendPhoneMessage:       func(peerID, text string) { c.sendPhoneMessage(s, peerID, text) },
		OnRefreshMoments:         func() { c.runRefreshMoments(s) },
		OnPostMoment:             func(text string) { c.postMoment(s, text) },
		OnToggleMomentLike:       func(postID string) { c.toggleMomentLike(s, postID) },
		OnCommentMoment:          func(postID, replyTo, text string) { c.commentMoment(s, postID, replyTo, text) },
		OnMoveTo:                 func(destID string) { c.moveTo(s, destID) },
		OnInferMapFromBook:       func() { c.runInferMap(s) },
		OnWorldConfigChanged:     c.handleWorldConfigChanged,
		ResolveImage:             func(path string) ui.ImageSource { return c.app.shelf.localImageSource(path, 768) },
		OnPickLocationBackground: c.pickLocationBackground,
		OnPickCharacterPortrait:  func(charID string) { c.pickPortrait(s, charID, "") },
		OnPickVariantPortrait:    func(charID, variantID string) { c.pickPortrait(s, charID, variantID) },
		OnCharactersChanged:      func() { s.scheduleSave(c.app); c.bumpRev() },
		OnResolveBlockingEvent:   c.resolveBlockingEvent,
	})
}

func (c *roleplayController) newSave(title string) {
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

func (c *roleplayController) selectSession(sessionID string) {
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

func (c *roleplayController) stopTask() {
	c.task.Stop()
	c.setBusy(false, "")
	c.setStatus("已停止当前演绎任务")
}

func (c *roleplayController) prepareAITask(label string) (models.AppSettings, models.ProviderSetting, string, bool) {
	if c.task.Active() {
		c.setError("当前已有进行中的演绎任务，请稍候或先停止")
		return models.AppSettings{}, models.ProviderSetting{}, "", false
	}
	settings := c.app.settings.Clone()
	provider, key, ok := c.app.readyProvider(settings.ActiveProvider())
	if !ok {
		return models.AppSettings{}, models.ProviderSetting{}, "", false
	}
	c.setBusy(true, label)
	c.setStatus("")
	c.setError("")
	return settings, provider.Clone(), key, true
}

func (c *roleplayController) runSessionTask(s *Session, sess *roleplay.Session, label, cancelMsg, errPrefix, doneMsg string, work func(context.Context, models.AppSettings, models.ProviderSetting, string, *roleplay.Session) error, onApplied func()) {
	settings, prov, key, ok := c.prepareAITask(label)
	if !ok {
		return
	}
	snap := roleplay.CloneSession(*sess)
	sessID := snap.ID
	projectID := s.Project.ID

	runSlotTask(c.app, &c.task, taskrun.KindRoleplay, label, 0,
		func(ctx context.Context, _ uint64) (roleplay.Session, error) {
			if err := work(ctx, settings, prov, key, &snap); err != nil {
				return roleplay.Session{}, err
			}
			return snap, nil
		},
		func(res slotTaskResult[roleplay.Session]) {
			if !res.Current || c.projectID != projectID {
				return
			}
			c.setBusy(false, "")
			if res.Canceled {
				c.setStatus(cancelMsg)
				return
			}
			if res.Err != nil {
				c.setError(errPrefix + res.Err.Error())
				return
			}
			c.replaceSessionByID(sessID, res.Value)
			if onApplied != nil {
				onApplied()
			}
			c.setStatus(doneMsg)
			c.saveArchive()
		},
	)
}

func (c *roleplayController) runTurn(s *Session, label string, req roleplay.TurnRequest, clearInput bool) {
	sess := c.ensureSessionForAction(s)
	chars := models.CloneCharacterCards(s.Payload.World.Characters)
	wb := models.CloneWorldbookEntries(s.Payload.World.WorldbookEntries)
	c.runSessionTask(s, sess, label, "已停止当前演绎任务", "演绎失败：", "",
		func(ctx context.Context, settings models.AppSettings, prov models.ProviderSetting, key string, snap *roleplay.Session) error {
			_, _, err := c.app.ai.RunRoleplayTurn(ctx, settings, prov, key, snap, req, chars, wb)
			return err
		}, func() {
			if clearInput {
				writeSignal(c.app, c.input, "")
			}
		})
}

func (c *roleplayController) runReplay(s *Session, turnID string) {
	sess := c.activeSessionPtr()
	if sess == nil {
		return
	}
	chars := models.CloneCharacterCards(s.Payload.World.Characters)
	wb := models.CloneWorldbookEntries(s.Payload.World.WorldbookEntries)
	c.runSessionTask(s, sess, "正在重抽本回合…", "已取消重抽", "重抽失败：", "已生成新版本",
		func(ctx context.Context, settings models.AppSettings, prov models.ProviderSetting, key string, snap *roleplay.Session) error {
			_, err := c.app.ai.RunRoleplayReplay(ctx, settings, prov, key, snap, turnID, chars, wb)
			return err
		}, nil)
}

func (c *roleplayController) sendPhoneMessage(s *Session, peerID, text string) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return
	}
	if peerID == roleplayview.GroupChatPeerID {
		c.runTurn(s, "正在回复群聊…", roleplay.TurnRequest{Action: roleplay.ActionGroupChat, ActorID: c.playerID(), Input: trimmed}, false)
		writeSignal(c.app, c.phoneInput, "")
		return
	}
	ti := slices.IndexFunc(s.Payload.World.Characters, func(ch models.CharacterCard) bool { return ch.ID == peerID })
	if ti < 0 {
		c.setError("未找到对应的联系人")
		return
	}
	target := models.CloneCharacterCards([]models.CharacterCard{s.Payload.World.Characters[ti]})[0]
	sess := c.ensureSessionForAction(s)
	label := "正在等待 " + cmp.Or(strings.TrimSpace(target.Name), target.ID) + " 回复…"
	c.runSessionTask(s, sess, label, "已停止消息回复", "发送消息失败：", "",
		func(ctx context.Context, settings models.AppSettings, prov models.ProviderSetting, key string, snap *roleplay.Session) error {
			_, _, err := c.app.ai.RunRoleplayPhoneReply(ctx, settings, prov, key, snap, target, "phone", trimmed)
			return err
		}, func() { writeSignal(c.app, c.phoneInput, "") })
}

func (c *roleplayController) runRefreshMoments(s *Session) {
	sess := c.ensureSessionForAction(s)
	chars := models.CloneCharacterCards(s.Payload.World.Characters)

	c.runSessionTask(s, sess, "正在刷新朋友圈…", "已停止刷新朋友圈", "刷新朋友圈失败：", "朋友圈已更新",
		func(ctx context.Context, settings models.AppSettings, prov models.ProviderSetting, key string, snap *roleplay.Session) error {
			_, err := c.app.ai.RunRoleplayMoments(ctx, settings, prov, key, snap, chars)
			return err
		}, nil)
}

func (c *roleplayController) runSummarize(s *Session) {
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
	projectID := s.Project.ID

	runSlotTask(c.app, &c.task, taskrun.KindRoleplay, "正在生成剧情总结…", 0,
		func(ctx context.Context, _ uint64) (string, error) {
			return c.app.ai.RunRoleplaySummary(ctx, settings, prov, key, snap)
		},
		func(res slotTaskResult[string]) {
			if !res.Current || c.projectID != projectID {
				return
			}
			c.setBusy(false, "")
			if res.Canceled {
				c.setStatus("已停止剧情总结")
				return
			}
			if res.Err != nil {
				c.setError("生成剧情总结失败：" + res.Err.Error())
				return
			}
			writeSignal(c.app, c.summaryText, res.Value)
			writeSignal(c.app, c.summaryDialogOpen, true)
			c.setStatus("")
		},
	)
}

func (c *roleplayController) runInferMap(s *Session) {
	manuscript, err := s.FullManuscript(c.app)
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
	projectID := s.Project.ID
	bookTitle := s.Project.Title

	type mapResult struct {
		locations []roleplay.Location
		routes    []roleplay.Route
	}

	runSlotTask(c.app, &c.task, taskrun.KindRoleplay, "正在从正文归纳地图…", 0,
		func(ctx context.Context, _ uint64) (mapResult, error) {
			locs, routes, err := c.app.ai.RunRoleplayMapExtract(ctx, settings, prov, key, manuscript, bookTitle)
			return mapResult{locations: locs, routes: routes}, err
		},
		func(res slotTaskResult[mapResult]) {
			if !res.Current || c.projectID != projectID {
				return
			}
			c.setBusy(false, "")
			if res.Canceled {
				c.setStatus("已停止归纳地图")
				return
			}
			if res.Err != nil {
				c.setError("归纳地图失败：" + res.Err.Error())
				return
			}
			roleplay.MergeExtractedMap(&c.archive.World, res.Value.locations, res.Value.routes)
			if sess := c.activeSessionPtr(); sess != nil {
				roleplay.MergeExtractedMap(&sess.World, res.Value.locations, res.Value.routes)
			} else {
				c.ensureActiveSession(&c.archive)
			}
			c.setStatus(fmt.Sprintf("已归纳 %d 个地点、%d 条路线", len(res.Value.locations), len(res.Value.routes)))
			c.saveArchive()
		},
	)
}

func (c *roleplayController) mutateSession(s *Session, status string, fn func(*roleplay.Session) error) {
	sess := c.ensureSessionForAction(s)
	if err := fn(sess); err != nil {
		c.setError(err.Error())
		return
	}
	c.setStatus(status)
	c.saveArchive()
}

func (c *roleplayController) switchVariant(turnID string, variantIdx int) {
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
		c.app.confirm.ask("当前事件尚未处理", fmt.Sprintf("当前地点仍有未处理事件「%s」，确定仍要继续吗？", evTitle), false, run)
		return
	}
	run()
}

func (c *roleplayController) advanceTime(s *Session, slots int) {
	sess := c.ensureSessionForAction(s)
	c.guardBlocking(sess, func() {
		if _, err := roleplay.ApplyTimeAdvanceWithChars(sess, slots, s.Payload.World.Characters); err != nil {
			c.setError(err.Error())
			return
		}
		c.setStatus("时间推进至：" + sess.World.Clock.Label())
		c.saveArchive()
	})
}

func (c *roleplayController) runTransition(s *Session, destID string, slots int, resume bool) {
	sess := c.ensureSessionForAction(s)
	chars := models.CloneCharacterCards(s.Payload.World.Characters)
	wb := models.CloneWorldbookEntries(s.Payload.World.WorldbookEntries)
	c.runSessionTask(s, sess, "正在推演转场…", "已停止转场推演", "转场推演失败：", "", func(ctx context.Context, settings models.AppSettings, prov models.ProviderSetting, key string, snap *roleplay.Session) error {
		_, err := c.app.ai.RunRoleplayTransition(ctx, settings, prov, key, snap, destID, slots, resume, chars, wb)
		return err
	}, nil)
}

func (c *roleplayController) stealth(s *Session, spotID string) {
	status := "已进入藏身处"
	if trimmed := strings.TrimSpace(spotID); trimmed == "" || trimmed == "hide:leave" {
		status = "已离开藏身处"
	}
	c.mutateSession(s, status, func(sess *roleplay.Session) error {
		_, err := roleplay.ApplyStealth(sess, spotID)
		return err
	})
}

func (c *roleplayController) movePosition(s *Session, charID, locID string) {
	c.mutateSession(s, "已调整站位", func(sess *roleplay.Session) error {
		_, err := roleplay.ApplyManualPosition(sess, charID, locID)
		return err
	})
}

func (c *roleplayController) moveTo(s *Session, destID string) {
	sess := c.ensureSessionForAction(s)
	c.guardBlocking(sess, func() {
		if _, err := roleplay.ApplyMoveWithChars(sess, destID, s.Payload.World.Characters); err != nil {
			c.setError(err.Error())
			return
		}
		c.setStatus("")
		c.saveArchive()
	})
}

func (c *roleplayController) postMoment(s *Session, text string) {
	pid, name, sess := c.playerID(), c.characterName(s, c.playerID()), c.ensureSessionForAction(s)
	if _, err := roleplay.PostMoment(sess, pid, name, text, sess.World.PlayerLocationID); err != nil {
		c.setError(err.Error())
		return
	}
	writeSignal(c.app, c.momentInput, "")
	c.setStatus("已发布朋友圈")
	c.saveArchive()
}

func (c *roleplayController) toggleMomentLike(s *Session, postID string) {
	c.mutateSession(s, "", func(sess *roleplay.Session) error {
		_, err := roleplay.ToggleMomentLike(sess, postID, c.playerID())
		return err
	})
}

func (c *roleplayController) commentMoment(s *Session, postID, replyTo, text string) {
	pid, name := c.playerID(), c.characterName(s, c.playerID())
	c.mutateSession(s, "", func(sess *roleplay.Session) error {
		_, err := roleplay.AddMomentComment(sess, postID, pid, name, replyTo, text)
		return err
	})
}

func (c *roleplayController) handleWorldConfigChanged() {
	if sess := c.activeSessionPtr(); sess != nil {
		sess.World.Normalize()
		c.archive.World = roleplay.CloneWorld(sess.World)
	}
	c.archive.World.Normalize()
	c.saveArchive()
}

func (c *roleplayController) pickImage(accept func(string)) {
	c.app.fileDialog.showOpenFile("选择图片", []string{"png", "jpg", "jpeg", "webp"}, accept)
}

func (c *roleplayController) resolveBlockingEvent(eventID string) {
	if sess := c.activeSessionPtr(); sess != nil {
		roleplay.ResolveEvent(&sess.World, eventID)
	}
	roleplay.ResolveEvent(&c.archive.World, eventID)
	c.saveArchive()
}

func (c *roleplayController) pickLocationBackground(locIndex int) {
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

func (c *roleplayController) pickPortrait(s *Session, charID, variantID string) {
	c.pickImage(func(path string) {
		ci := slices.IndexFunc(s.Payload.World.Characters, func(ch models.CharacterCard) bool { return ch.ID == charID })
		if ci < 0 {
			return
		}
		if variantID == "" {
			s.Payload.World.Characters[ci].PortraitPath = path
		} else {
			vi := slices.IndexFunc(s.Payload.World.Characters[ci].PortraitVariants, func(pv models.PortraitVariant) bool { return pv.ID == variantID })
			if vi < 0 {
				return
			}
			s.Payload.World.Characters[ci].PortraitVariants[vi].PortraitPath = path
		}
		s.scheduleSave(c.app)
		c.bumpRev()
	})
}

func (c *roleplayController) replaceSessionByID(sessionID string, updated roleplay.Session) {
	if i := slices.IndexFunc(c.archive.Sessions, func(s roleplay.Session) bool { return s.ID == sessionID }); i >= 0 {
		c.archive.Sessions[i] = updated
	}
}
