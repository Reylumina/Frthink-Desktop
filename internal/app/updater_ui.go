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
	cancel     context.CancelFunc
	backend    updater.Backend
	updateRev  *ui.Signal[uint64]
}

// revSignal lazily creates the revision signal that wakes the update card.
func (u *updateUIState) revSignal() *ui.Signal[uint64] {
	if u.updateRev == nil {
		u.updateRev = ui.NewSignal[uint64](0)
	}
	return u.updateRev
}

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
				a.update.errText = err.Error()
				a.syncUpdateUI(previous)
				return
			}
			a.update.stage = updateStageReady
			a.syncUpdateUI(previous)
		})
	}()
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
	if status := a.updateStatusText(); status != "" {
		if a.update.stage == updateStageError {
			kit.ErrorCallout("无法检查更新", a.update.errText, "重试", func() {
				a.startUpdateCheck()
			})
		} else {
			color := deskColor(c, func(p palette) style.Color {
				if a.update.stage == updateStageReady || a.update.stage == updateStageAvailable {
					return p.Accent
				}
				return p.InkMuted
			})
			ui.Text(status).Style(
				style.FontSize(TypeSmallSize),
				style.TextColor(color),
				style.LineHeight(TypeCaptionLine),
			)
		}
	}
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
				a.updater().Relaunch()
			})
		default:
			primaryButton("检查更新").OnClick(func() {
				a.startUpdateCheck()
			})
		}
	})
}

func (a *App) updateStatusText() string {
	switch a.update.stage {
	case updateStageChecking:
		return "正在检查更新…"
	case updateStageUpToDate:
		return "当前已是最新版本"
	case updateStageUnsupported:
		return "当前为便携版或开发版，请前往 Releases 页面手动更新。"
	case updateStageAvailable:
		if a.update.available != nil {
			return fmt.Sprintf("发现新版本 v%s", a.update.available.Version)
		}
		return ""
	case updateStageDownloading:
		if a.update.total > 0 {
			pct := int(a.update.downloaded * 100 / a.update.total)
			return fmt.Sprintf("正在下载更新（%d%% · %.1f / %.1f MB）…",
				pct, float64(a.update.downloaded)/(1<<20), float64(a.update.total)/(1<<20))
		}
		if a.update.downloaded > 0 {
			return fmt.Sprintf("正在下载更新（%.1f MB）…", float64(a.update.downloaded)/(1<<20))
		}
		return "正在下载更新…"
	case updateStageReady:
		return "更新已下载，点击安装并重启"
	case updateStageError:
		return a.update.errText
	default:
		return ""
	}
}
