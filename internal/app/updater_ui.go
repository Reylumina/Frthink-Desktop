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
	"frthink/internal/version"
)

type updateUIState struct {
	stage      updateStage
	available  *updateCandidate
	downloaded int64
	total      int64
	errText    string
	cancel     context.CancelFunc
	backend    updateBackend
}

func (a *App) updater() updateBackend {
	if a.update.backend != nil {
		return a.update.backend
	}
	a.update.backend = &releaseUpdateBackend{client: newUpdateHTTPClient()}
	return a.update.backend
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
	if a.update.available.version == a.settings.UpdateSkippedVersion {
		return ""
	}
	return a.update.available.version
}

func (a *App) runUpdateCheck(silent bool) {
	if a.update.stage == updateStageChecking || a.update.stage == updateStageDownloading {
		return
	}
	backend := a.updater()
	if !backend.Enabled() {
		if !silent {
			a.update.stage = updateStageUnsupported
			a.update.errText = ""
			a.invalidateSidebar()
			a.Invalidate()
		}
		return
	}
	if a.update.cancel != nil {
		a.update.cancel()
	}
	ctx, cancel := context.WithCancel(a.lifecycleContext())
	a.update.cancel = cancel
	a.update.stage = updateStageChecking
	a.update.errText = ""
	a.update.available = nil
	backend.SetMirror(a.settings.UpdateMirror)
	a.invalidateSidebar()
	a.Invalidate()

	go func() {
		candidate, err := backend.Check(ctx)
		a.Update(func() {
			if ctx.Err() != nil {
				return
			}
			a.update.cancel = nil
			cancel()
			if errors.Is(err, errNoUpdatePublished) || (err == nil && candidate == nil) {
				a.update.stage = updateStageUpToDate
				a.invalidateSidebar()
				a.Invalidate()
				return
			}
			if err != nil {
				if silent {
					a.update.stage = updateStageIdle
					a.update.errText = ""
					a.invalidateSidebar()
					a.Invalidate()
					return
				}
				a.update.stage = updateStageError
				a.update.errText = err.Error()
				a.invalidateSidebar()
				a.Invalidate()
				return
			}
			a.update.stage = updateStageAvailable
			a.update.available = candidate
			a.invalidateSidebar()
			a.Invalidate()
		})
	}()
}

func (a *App) startUpdateInstall() {
	candidate := a.update.available
	if candidate == nil || candidate.install == nil || a.update.stage == updateStageDownloading {
		return
	}
	if a.update.cancel != nil {
		a.update.cancel()
	}
	ctx, cancel := context.WithCancel(a.lifecycleContext())
	a.update.cancel = cancel
	a.update.stage = updateStageDownloading
	a.update.downloaded = 0
	a.update.total = 0
	a.update.errText = ""
	a.invalidateSidebar()
	a.Invalidate()

	go func() {
		err := candidate.install(ctx, func(downloaded, total int64) {
			a.Update(func() {
				if ctx.Err() != nil {
					return
				}
				a.update.downloaded = downloaded
				a.update.total = total
				a.Invalidate()
			})
		})
		a.Update(func() {
			if ctx.Err() != nil {
				return
			}
			a.update.cancel = nil
			cancel()
			if err != nil {
				a.update.stage = updateStageError
				a.update.errText = err.Error()
				a.invalidateSidebar()
				a.Invalidate()
				return
			}
			a.update.stage = updateStageReady
			a.invalidateSidebar()
			a.Invalidate()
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
		if a.update.available != nil && strings.TrimSpace(a.update.available.notes) != "" {
			ui.Text("更新日志").Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Watch(c.Theme, func(theme, _ *ui.Theme) {
				a.md.Theme = a.chatMarkdownTheme(theme)
			})
			markdown.View(strings.TrimSpace(a.update.available.notes), &a.md)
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
						a.settings.UpdateSkippedVersion = a.update.available.version
						a.scheduleSettingsSave()
						a.invalidateSidebar()
						a.Invalidate()
						a.Toast("已暂缓提示 v" + a.update.available.version)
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
			return fmt.Sprintf("发现新版本 v%s", a.update.available.version)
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
