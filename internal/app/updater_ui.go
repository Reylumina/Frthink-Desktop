package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/app/settingsview"
	"frthink/internal/core/models"
	"frthink/internal/kit"
	"frthink/internal/updater"
	"frthink/internal/version"
)

// autoUpdateCheckDelay keeps the launch check out of the first paint.
var autoUpdateCheckDelay = 3 * time.Second

type updateStage int

const (
	updateStageIdle updateStage = iota
	updateStageChecking
	updateStageUpToDate
	updateStageUnsupported
	updateStageAvailable
	updateStageDownloading
	updateStageReady
	updateStageError
)

// updateFailure remembers which action last failed, so the error callout can
// name it accurately and its retry button repeats that action.
type updateFailure int

const (
	updateFailureCheck updateFailure = iota
	updateFailureInstall
	updateFailureRelaunch
)

type updateController struct {
	host       updateHost
	stage      updateStage
	available  *updater.Candidate
	downloaded int64
	total      int64
	errText    string
	failure    updateFailure
	cancel     context.CancelFunc
	backend    updater.Backend
	updateRev  ui.Signal[uint64]
	checkTimer *time.Timer
	md         *markdown.Options
	themeFor   func(*ui.Theme) *markdown.Theme
}

type updateHost interface {
	controllerRuntimeHost
	settingsDocument() *models.AppSettings
	isClosed() bool
	Update(func())
	scheduleSettingsSave()
}

func newUpdateController(host updateHost, md *markdown.Options, themeFor func(*ui.Theme) *markdown.Theme) *updateController {
	return &updateController{host: host, md: md, themeFor: themeFor}
}

// revSignal returns the revision signal that wakes the update card.
func (u *updateController) revSignal() *ui.Signal[uint64] {
	return &u.updateRev
}

func (u *updateController) releaseBackend() updater.Backend {
	if u.backend != nil {
		return u.backend
	}
	u.backend = updater.NewReleaseBackend()
	return u.backend
}

func (u *updateController) stopTimer() {
	if u.checkTimer != nil {
		u.checkTimer.Stop()
		u.checkTimer = nil
	}
}

func (u *updateController) stop() {
	u.stopTimer()
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
}

// bumpRev refreshes the local update status and actions.
func (u *updateController) bumpRev() {
	rev := u.revSignal()
	rev.Set(rev.Peek() + 1)
}

// syncUI refreshes the update card and wakes the workspace rail only when its
// badge changes.
func (u *updateController) syncUI(previousNotice string) {
	u.bumpRev()
	if u.availableNotice() != previousNotice {
		u.host.invalidateSidebar()
	}
}

func (u *updateController) startCheck() {
	u.runCheck(false)
}

// StartAutoUpdateCheck runs one silent check after launch when the setting
// allows it. Network and API failures leave no visible state; only a newer
// release raises the sidebar notice.
func (u *updateController) StartAutoUpdateCheck() {
	if u.host.settingsDocument().DisableAutoUpdateCheck || u.stage != updateStageIdle || u.host.isClosed() {
		return
	}
	u.stopTimer()
	delay := autoUpdateCheckDelay
	if delay <= 0 {
		u.runCheck(true)
		return
	}
	u.checkTimer = time.AfterFunc(delay, func() {
		u.host.Update(func() {
			if u.host.isClosed() || u.host.settingsDocument().DisableAutoUpdateCheck || u.stage != updateStageIdle {
				return
			}
			u.runCheck(true)
		})
	})
}

// availableNotice returns the version to advertise in the sidebar, or empty
// when there is no pending update or the author deferred that version.
func (u *updateController) availableNotice() string {
	if u.available == nil {
		return ""
	}
	if u.stage != updateStageAvailable && u.stage != updateStageReady {
		return ""
	}
	if u.available.Version == u.host.settingsDocument().UpdateSkippedVersion {
		return ""
	}
	return u.available.Version
}

// OpenUpdates opens the About settings page where updates are managed.
func (u *updateController) OpenUpdates() {
	u.host.switchPage(settingsRoute(settingsTabAbout))
}

func (u *updateController) runCheck(silent bool) {
	if u.stage == updateStageChecking || u.stage == updateStageDownloading {
		return
	}
	backend := u.releaseBackend()
	if !backend.Enabled() {
		u.markUpdateUnsupported(silent)
		return
	}
	if u.cancel != nil {
		u.cancel()
	}
	ctx, cancel := context.WithCancel(u.host.lifecycleContext())
	u.cancel = cancel
	previous := u.availableNotice()
	u.stage = updateStageChecking
	u.errText = ""
	u.available = nil
	backend.SetMirror(u.host.settingsDocument().UpdateMirror)
	u.syncUI(previous)

	go func() {
		candidate, err := backend.Check(ctx)
		u.host.Update(func() {
			u.finishUpdateCheck(updateCheckResult{
				ctx:       ctx,
				cancel:    cancel,
				candidate: candidate,
				err:       err,
				silent:    silent,
			})
		})
	}()
}

type updateCheckResult struct {
	ctx       context.Context
	cancel    context.CancelFunc
	candidate *updater.Candidate
	err       error
	silent    bool
}

func (u *updateController) markUpdateUnsupported(silent bool) {
	if silent {
		return
	}
	previous := u.availableNotice()
	u.stage = updateStageUnsupported
	u.errText = ""
	u.syncUI(previous)
}

func (u *updateController) finishUpdateCheck(result updateCheckResult) {
	if result.ctx.Err() != nil {
		return
	}
	u.cancel = nil
	result.cancel()
	previous := u.availableNotice()
	if errors.Is(result.err, updater.ErrNoUpdatePublished) || (result.err == nil && result.candidate == nil) {
		u.stage = updateStageUpToDate
		u.syncUI(previous)
		return
	}
	if result.err != nil {
		u.recordUpdateCheckFailure(result, previous)
		return
	}
	u.stage = updateStageAvailable
	u.available = result.candidate
	u.syncUI(previous)
}

func (u *updateController) recordUpdateCheckFailure(result updateCheckResult, previous string) {
	if result.silent {
		u.stage = updateStageIdle
		u.errText = ""
		u.syncUI(previous)
		return
	}
	u.stage = updateStageError
	u.failure = updateFailureCheck
	u.errText = result.err.Error()
	u.syncUI(previous)
}

func (u *updateController) startInstall() {
	candidate := u.available
	if candidate == nil || candidate.Install == nil || u.stage == updateStageDownloading {
		return
	}
	if u.cancel != nil {
		u.cancel()
	}
	ctx, cancel := context.WithCancel(u.host.lifecycleContext())
	previous := u.availableNotice()
	u.cancel = cancel
	u.stage = updateStageDownloading
	u.downloaded = 0
	u.total = 0
	u.errText = ""
	u.syncUI(previous)

	go func() {
		err := candidate.Install(ctx, func(downloaded, total int64) {
			u.host.Update(func() {
				if ctx.Err() != nil {
					return
				}
				u.downloaded = downloaded
				u.total = total
				u.bumpRev()
			})
		})
		u.host.Update(func() {
			if ctx.Err() != nil {
				return
			}
			u.cancel = nil
			cancel()
			previous := u.availableNotice()
			if err != nil {
				u.stage = updateStageError
				u.failure = updateFailureInstall
				u.errText = err.Error()
				u.syncUI(previous)
				return
			}
			u.stage = updateStageReady
			u.syncUI(previous)
		})
	}()
}

// relaunch starts the downloaded installer. A launch failure keeps the card
// open and reports why, as a download failure does.
func (u *updateController) relaunch() {
	if err := u.releaseBackend().Relaunch(); err != nil {
		previous := u.availableNotice()
		u.stage = updateStageError
		u.failure = updateFailureRelaunch
		u.errText = err.Error()
		u.syncUI(previous)
	}
}

func (u *updateController) settingsCard() {
	c := ui.Current()
	settings := u.host.settingsDocument()
	moduleCard(moduleHead{Title: "软件更新"}, func() {
		settingsview.ValueRow("当前版本", "v"+version.Version)
		autoCheck := !settings.DisableAutoUpdateCheck
		settingsview.Switch(&autoCheck, "启动后自动检查更新", func() {
			settings.DisableAutoUpdateCheck = !autoCheck
			u.host.scheduleSettingsSave()
			u.bumpRev()
		})
		ui.Row().Style(kit.FormRowStyle).Children(func() {
			ui.Text("镜像加速").Style(
				style.FontSize(TypeUISize),
				style.TextColor(kit.DeskColor(c, func(p palette) style.Color { return p.Ink })),
				style.Width(72),
				style.NoShrink(true),
			)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				settingsview.TextInput(&settings.UpdateMirror, "镜像加速", "可选，留空自动选择", false, func() {
					u.host.scheduleSettingsSave()
				})
			})
		})
		ui.Dynamic(func() {
			u.revSignal().Get()
			u.cardStatus(c)
		})
	})
}

// cardStatus renders the update status, release notes and actions inside the
// card's local revision boundary.
func (u *updateController) cardStatus(c *ui.Context) {
	u.cardStatusView()
	if u.available != nil && strings.TrimSpace(u.available.Notes) != "" {
		ui.Text("更新日志").Style(
			style.FontSize(TypeCaptionSize),
			style.FontWeight(600),
			style.TextColor(kit.DeskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		md := u.md
		ui.Watch(c.Theme, func(theme, _ *ui.Theme) {
			md.Theme = u.themeFor(theme)
		})
		markdown.View(strings.TrimSpace(u.available.Notes), md)
	}
	u.cardActions()
}

// cardStatusView maps the updater stage onto the shared status primitives:
// semantic badges for states, a progress readout for downloads and an error
// callout for failures.
func (u *updateController) cardStatusView() {
	if u.stage == updateStageError {
		title, retry := u.errorPresentation()
		kit.ErrorCallout(title, u.errText, "重试", retry)
		return
	}
	spec, ok := u.statusSpec()
	if !ok {
		return
	}
	if u.stage == updateStageDownloading {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			updateStatusRow(spec)
			detail, fraction := u.downloadReadout()
			kit.ProgressReadout("下载进度", detail, fraction)
		})
		return
	}
	updateStatusRow(spec)
}

type updateStatusSpec struct {
	badge string
	tone  kit.StatusTone
	hint  string
}

func (u *updateController) statusSpec() (updateStatusSpec, bool) {
	switch u.stage {
	case updateStageChecking:
		return updateStatusSpec{badge: "检查中", tone: kit.StatusActive}, true
	case updateStageUpToDate:
		return updateStatusSpec{badge: "已是最新", tone: kit.StatusSuccess, hint: "当前已是最新版本"}, true
	case updateStageUnsupported:
		return updateStatusSpec{
			badge: "手动更新",
			tone:  kit.StatusWarning,
			hint:  "当前为便携版或开发版，请前往 Releases 页面手动更新。",
		}, true
	case updateStageAvailable:
		if u.available == nil {
			return updateStatusSpec{}, false
		}
		return updateStatusSpec{
			badge: "v" + u.available.Version + " 可用",
			tone:  kit.StatusActive,
		}, true
	case updateStageDownloading:
		return updateStatusSpec{badge: "下载中", tone: kit.StatusActive}, true
	case updateStageReady:
		return updateStatusSpec{
			badge: "已就绪",
			tone:  kit.StatusSuccess,
			hint:  "更新已下载，点击“立即重启更新”完成安装。",
		}, true
	default:
		return updateStatusSpec{}, false
	}
}

func updateStatusRow(spec updateStatusSpec) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(Space3),
		style.Align(style.Center),
	).Children(func() {
		kit.StatusBadge(spec.badge, spec.tone)
		if spec.hint == "" {
			return
		}
		ui.Text(spec.hint).Style(
			style.FontSize(TypeCaptionSize),
			style.LineHeight(TypeCaptionLine),
			style.MaxLines(2),
			style.Grow(1),
			style.TextColor(kit.DeskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
}

// downloadReadout formats the downloaded bytes and returns the fraction for
// the progress bar, or -1 while the total is still unknown.
func (u *updateController) downloadReadout() (string, float64) {
	const mb = float64(1 << 20)
	if u.total <= 0 {
		if u.downloaded > 0 {
			return fmt.Sprintf("%.1f MB", float64(u.downloaded)/mb), -1
		}
		return "", -1
	}
	return fmt.Sprintf("%.1f / %.1f MB",
		float64(u.downloaded)/mb,
		float64(u.total)/mb,
	), float64(u.downloaded) / float64(u.total)
}

func (u *updateController) errorPresentation() (string, func()) {
	switch u.failure {
	case updateFailureInstall:
		return "更新失败", u.startInstall
	case updateFailureRelaunch:
		return "启动安装程序失败", u.relaunch
	default:
		return "无法检查更新", u.startCheck
	}
}

func (u *updateController) cardActions() {
	if u.stage == updateStageError {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		switch u.stage {
		case updateStageChecking:
			kit.QuietButton("正在检查…").Disabled(true)
		case updateStageAvailable:
			kit.PrimaryButton("立即更新").OnClick(func() {
				u.startInstall()
			})
			kit.SecondaryButton("稍后").OnClick(func() {
				if u.available != nil {
					u.host.settingsDocument().UpdateSkippedVersion = u.available.Version
					u.host.scheduleSettingsSave()
					u.host.invalidateSidebar()
					u.host.Toast("已暂缓提示 v" + u.available.Version)
				}
			})
			kit.SecondaryButton("重新检查").OnClick(func() {
				u.startCheck()
			})
		case updateStageDownloading:
			kit.QuietButton("正在下载…").Disabled(true)
		case updateStageReady:
			kit.PrimaryButton("立即重启更新").OnClick(func() {
				u.relaunch()
			})
		default:
			kit.PrimaryButton("检查更新").OnClick(func() {
				u.startCheck()
			})
		}
	})
}
