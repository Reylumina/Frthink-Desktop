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

type updateUIState struct {
	stage      updateStage
	available  *updater.Candidate
	downloaded int64
	total      int64
	errText    string
	failure    updateFailure
	cancel     context.CancelFunc
	backend    updater.Backend
	updateRev  ui.Signal[uint64]
}

// updateFailure remembers which action last failed, so the error callout can
// name it accurately and its retry button repeats that action.
type updateFailure int

const (
	updateFailureCheck updateFailure = iota
	updateFailureInstall
	updateFailureRelaunch
)

// revSignal returns the revision signal that wakes the update card.
func (u *updateUIState) revSignal() *ui.Signal[uint64] { return &u.updateRev }

func (a *App) updater() updater.Backend {
	if a.update.backend != nil {
		return a.update.backend
	}
	a.update.backend = updater.NewReleaseBackend()
	return a.update.backend
}

// bumpUpdateRev refreshes the local update status and actions.
func (a *App) bumpUpdateRev() {
	rev := a.update.revSignal()
	rev.Set(rev.Peek() + 1)
}

// syncUpdateUI refreshes the update card and wakes the workspace rail only
// when its badge changes.
func (a *App) syncUpdateUI(previousNotice string) {
	a.bumpUpdateRev()
	if a.availableUpdateNotice() != previousNotice {
		a.invalidateSidebar()
	}
}

func (a *App) startUpdateCheck() { a.runUpdateCheck(false) }

// StartAutoUpdateCheck runs one silent check after launch when the setting
// allows it. Network and API failures leave no visible state; only a newer
// release raises the sidebar notice.
func (a *App) StartAutoUpdateCheck() {
	if a.settings.DisableAutoUpdateCheck || a.update.stage != updateStageIdle || a.closed.Load() {
		return
	}
	if a.updateCheckTimer != nil {
		a.updateCheckTimer.Stop()
		a.updateCheckTimer = nil
	}
	delay := autoUpdateCheckDelay
	if delay <= 0 {
		a.runUpdateCheck(true)
		return
	}
	a.updateCheckTimer = time.AfterFunc(delay, func() {
		a.Update(func() {
			if a.closed.Load() || a.settings.DisableAutoUpdateCheck || a.update.stage != updateStageIdle {
				return
			}
			a.runUpdateCheck(true)
		})
	})
}

// availableUpdateNotice returns the version to advertise in the sidebar, or
// empty when there is no pending update or the author deferred that version.
func (a *App) availableUpdateNotice() string {
	if a.update.available == nil {
		return ""
	}
	if a.update.stage != updateStageAvailable && a.update.stage != updateStageReady {
		return ""
	}
	if a.update.available.Version == a.settings.UpdateSkippedVersion {
		return ""
	}
	return a.update.available.Version
}

func (a *App) runUpdateCheck(silent bool) {
	if a.update.stage == updateStageChecking || a.update.stage == updateStageDownloading {
		return
	}
	backend := a.updater()
	if !backend.Enabled() {
		if !silent {
			previous := a.availableUpdateNotice()
			a.update.stage = updateStageUnsupported
			a.update.errText = ""
			a.syncUpdateUI(previous)
		}
		return
	}
	if a.update.cancel != nil {
		a.update.cancel()
	}
	ctx, cancel := context.WithCancel(a.lifecycleContext())
	a.update.cancel = cancel
	previous := a.availableUpdateNotice()
	a.update.stage = updateStageChecking
	a.update.errText = ""
	a.update.available = nil
	backend.SetMirror(a.settings.UpdateMirror)
	a.syncUpdateUI(previous)

	go func() {
		candidate, err := backend.Check(ctx)
		a.Update(func() {
			if ctx.Err() != nil {
				return
			}
			a.update.cancel = nil
			cancel()
			previous := a.availableUpdateNotice()
			if errors.Is(err, updater.ErrNoUpdatePublished) || (err == nil && candidate == nil) {
				a.update.stage = updateStageUpToDate
				a.syncUpdateUI(previous)
				return
			}
			if err != nil {
				if silent {
					a.update.stage = updateStageIdle
					a.update.errText = ""
					a.syncUpdateUI(previous)
					return
				}
				a.update.stage = updateStageError
				a.update.failure = updateFailureCheck
				a.update.errText = err.Error()
				a.syncUpdateUI(previous)
				return
			}
			a.update.stage = updateStageAvailable
			a.update.available = candidate
			a.syncUpdateUI(previous)
		})
	}()
}

func (a *App) startUpdateInstall() {
	candidate := a.update.available
	if candidate == nil || candidate.Install == nil || a.update.stage == updateStageDownloading {
		return
	}
	if a.update.cancel != nil {
		a.update.cancel()
	}
	ctx, cancel := context.WithCancel(a.lifecycleContext())
	previous := a.availableUpdateNotice()
	a.update.cancel = cancel
	a.update.stage = updateStageDownloading
	a.update.downloaded = 0
	a.update.total = 0
	a.update.errText = ""
	a.syncUpdateUI(previous)

	go func() {
		err := candidate.Install(ctx, func(downloaded, total int64) {
			a.Update(func() {
				if ctx.Err() != nil {
					return
				}
				a.update.downloaded = downloaded
				a.update.total = total
				a.bumpUpdateRev()
			})
		})
		a.Update(func() {
			if ctx.Err() != nil {
				return
			}
			a.update.cancel = nil
			cancel()
			previous := a.availableUpdateNotice()
			if err != nil {
				a.update.stage = updateStageError
				a.update.failure = updateFailureInstall
				a.update.errText = err.Error()
				a.syncUpdateUI(previous)
				return
			}
			a.update.stage = updateStageReady
			a.syncUpdateUI(previous)
		})
	}()
}

// relaunchUpdate starts the downloaded installer. A launch failure keeps the
// card open and reports why, as a download failure does.
func (a *App) relaunchUpdate() {
	if err := a.updater().Relaunch(); err != nil {
		previous := a.availableUpdateNotice()
		a.update.stage = updateStageError
		a.update.failure = updateFailureRelaunch
		a.update.errText = err.Error()
		a.syncUpdateUI(previous)
	}
}

func (a *App) settingsUpdateCard() {
	c := ui.Current()
	moduleCard(moduleHead{Title: "软件更新"}, func() {
		settingsValueRow("当前版本", "v"+version.Version)
		autoCheck := !a.settings.DisableAutoUpdateCheck
		settingSwitch(&autoCheck, "启动后自动检查更新", func() {
			a.settings.DisableAutoUpdateCheck = !autoCheck
			a.scheduleSettingsSave()
			a.Invalidate()
		})
		ui.Row().Style(formRowStyle).Children(func() {
			ui.Text("镜像加速").Style(
				style.FontSize(TypeUISize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.Width(72),
				style.NoShrink(true),
			)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				settingTextInput(&a.settings.UpdateMirror, "镜像加速", "可选，留空自动选择", false, func() {
					a.scheduleSettingsSave()
				})
			})
		})
		ui.Dynamic(func() {
			a.update.revSignal().Get()
			a.updateCardStatus(c)
		})
	})
}

// updateCardStatus renders the update status, release notes and actions inside
// the card's local revision boundary.
func (a *App) updateCardStatus(c *ui.Context) {
	a.updateCardStatusView()
	if a.update.available != nil && strings.TrimSpace(a.update.available.Notes) != "" {
		ui.Text("更新日志").Style(
			style.FontSize(TypeCaptionSize),
			style.FontWeight(600),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		ui.Watch(c.Theme, func(theme, _ *ui.Theme) {
			a.md.Theme = a.chatMarkdownTheme(theme)
		})
		markdown.View(strings.TrimSpace(a.update.available.Notes), &a.md)
	}
	a.updateCardActions()
}

// updateCardStatusView maps the updater stage onto the shared status
// primitives: semantic badges for states, a progress readout for downloads and
// an error callout for failures.
func (a *App) updateCardStatusView() {
	if a.update.stage == updateStageError {
		title, retry := a.updateErrorPresentation()
		kit.ErrorCallout(title, a.update.errText, "重试", retry)
		return
	}
	spec, ok := a.updateStatusSpec()
	if !ok {
		return
	}
	if a.update.stage == updateStageDownloading {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			updateStatusRow(spec)
			detail, fraction := a.updateDownloadReadout()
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

func (a *App) updateStatusSpec() (updateStatusSpec, bool) {
	switch a.update.stage {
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
		if a.update.available == nil {
			return updateStatusSpec{}, false
		}
		return updateStatusSpec{
			badge: "v" + a.update.available.Version + " 可用",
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
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
}

// updateDownloadReadout formats the downloaded bytes and returns the fraction
// for the progress bar, or -1 while the total is still unknown.
func (a *App) updateDownloadReadout() (string, float64) {
	const mb = float64(1 << 20)
	if a.update.total <= 0 {
		if a.update.downloaded > 0 {
			return fmt.Sprintf("%.1f MB", float64(a.update.downloaded)/mb), -1
		}
		return "", -1
	}
	return fmt.Sprintf("%.1f / %.1f MB",
		float64(a.update.downloaded)/mb,
		float64(a.update.total)/mb,
	), float64(a.update.downloaded) / float64(a.update.total)
}

func (a *App) updateErrorPresentation() (string, func()) {
	switch a.update.failure {
	case updateFailureInstall:
		return "更新失败", a.startUpdateInstall
	case updateFailureRelaunch:
		return "启动安装程序失败", a.relaunchUpdate
	default:
		return "无法检查更新", a.startUpdateCheck
	}
}

func (a *App) updateCardActions() {
	if a.update.stage == updateStageError {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		switch a.update.stage {
		case updateStageChecking:
			quietButton("正在检查…").Disabled(true)
		case updateStageAvailable:
			primaryButton("立即更新").OnClick(func() {
				a.startUpdateInstall()
			})
			secondaryButton("稍后").OnClick(func() {
				if a.update.available != nil {
					a.settings.UpdateSkippedVersion = a.update.available.Version
					a.scheduleSettingsSave()
					a.invalidateSidebar()
					a.Toast("已暂缓提示 v" + a.update.available.Version)
				}
			})
			secondaryButton("重新检查").OnClick(func() {
				a.startUpdateCheck()
			})
		case updateStageDownloading:
			quietButton("正在下载…").Disabled(true)
		case updateStageReady:
			primaryButton("立即重启更新").OnClick(func() {
				a.relaunchUpdate()
			})
		default:
			primaryButton("检查更新").OnClick(func() {
				a.startUpdateCheck()
			})
		}
	})
}
