package settingsview

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

func pcCoreRemoteSection(p PCCoreCardProps) {
	ctx := ui.Current()
	remoteURL := stringValueOrNew(p.RemoteURL)
	remoteToken := stringValueOrNew(p.RemoteToken)
	mode := normalizedRemoteMode(p.RemoteMode)
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
		pcCoreRemoteHeader(ctx, p)
		pcCoreRemoteModeButtons(p, mode)
		pcCoreRemoteAddressField(p, mode, remoteURL)
		pcCoreRemoteLauncherField(p)
		pcCoreRemoteTokenField(remoteToken)
		pcCoreRemoteActionButtons(p)
		pcCoreRemoteError(p)
		pcCoreRemoteModels(p)
		pcCoreRemoteTasks(p)
	})
}

func stringValueOrNew(value *string) *string {
	if value != nil {
		return value
	}
	return new(string)
}

func stringValueOrFallback(value, fallback *string) *string {
	if value != nil {
		return value
	}
	return fallback
}

func normalizedRemoteMode(raw string) string {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode != "tailscale" && mode != "remote" {
		return "lan"
	}
	return mode
}

func pcCoreRemoteHeader(ctx *ui.Context, p PCCoreCardProps) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text("连接远端 PC Core").Style(
			style.FontSize(design.TypeUISize),
			style.FontWeight(600),
			kit.TextInk(),
			style.Grow(1),
		)
		if p.RemoteStatus != "" {
			kit.StatusPill(p.RemoteStatus, kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Success }))
		}
	})
}

func pcCoreRemoteModeButtons(p PCCoreCardProps, mode string) {
	modes := []struct{ key, label string }{
		{"lan", "局域网"},
		{"tailscale", "Tailscale"},
		{"remote", "中继"},
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		for _, m := range modes {
			btn := kit.SecondaryButton(m.label)
			if m.key == mode {
				btn = kit.PrimaryButton(m.label)
			}
			key := m.key
			btn.OnClick(func() {
				if p.RemoteActions != nil {
					p.RemoteActions.ChangeRemoteMode(key)
				}
			})
		}
	})
}

func pcCoreRemoteAddressField(p PCCoreCardProps, mode string, remoteURL *string) {
	switch mode {
	case "tailscale":
		pcCoreRemoteAddressInput(
			"Tailscale 地址",
			"http://100.x.y.z:19888",
			stringValueOrFallback(p.RemoteTailscaleURL, remoteURL),
		)
	case "remote":
		pcCoreRemoteAddressInput(
			"中继地址",
			"https://core.example.com",
			stringValueOrFallback(p.RemoteRelayURL, remoteURL),
		)
	default:
		pcCoreRemoteAddressInput("远端地址（URL）", "http://192.168.1.10:19888", remoteURL)
		pcCoreRemoteLANProfiles(p)
	}
}

func pcCoreRemoteAddressInput(label, placeholder string, value *string) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		Label(label)
		TextInput(value, label, placeholder, false)
	})
}

func pcCoreRemoteLauncherField(p PCCoreCardProps) {
	if p.RemoteLauncherURL == nil {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		Label("Launcher 地址（可选）")
		TextInput(p.RemoteLauncherURL, "Launcher 地址（可选）", "http://192.168.1.10:19889", false)
	})
}

func pcCoreRemoteTokenField(token *string) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		Label("访问令牌（Token）")
		TextInput(token, "访问令牌（Token）", "远端设备令牌", true)
	})
}

func pcCoreRemoteActionButtons(p PCCoreCardProps) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
		kit.SecondaryButton("保存连接").Disabled(p.RemoteBusy).OnClick(func() {
			if p.RemoteActions != nil {
				p.RemoteActions.SaveRemote()
			}
		})
		kit.SecondaryButton("测试连接").Disabled(p.RemoteBusy).OnClick(func() {
			if p.RemoteActions != nil {
				p.RemoteActions.TestRemote()
			}
		})
		kit.SecondaryButton("刷新本地模型").Disabled(p.RemoteBusy).OnClick(func() {
			if p.RemoteActions != nil {
				p.RemoteActions.RefreshRemoteModels()
			}
		})
		kit.SecondaryButton("刷新托管任务").Disabled(p.RemoteBusy).OnClick(func() {
			if p.RemoteActions != nil {
				p.RemoteActions.RefreshRemoteTasks()
			}
		})
	})
}

func pcCoreRemoteError(p PCCoreCardProps) {
	if p.RemoteError == "" {
		return
	}
	ui.Text(p.RemoteError).Style(
		style.FontSize(design.TypeCaptionSize),
		kit.TextDanger(),
	)
}

func pcCoreRemoteModels(p PCCoreCardProps) {
	if len(p.RemoteModels) == 0 {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		Label(fmt.Sprintf("已发现本地模型（%d）", len(p.RemoteModels)))
		for _, modelID := range p.RemoteModels {
			id := modelID
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
				ui.Text(id).Style(
					style.FontSize(design.TypeSmallSize),
					kit.TextInk(),
					style.Grow(1),
					style.MaxLines(1),
				)
				kit.TextAction("复制模型").OnClick(func() {
					if p.RemoteActions != nil {
						p.RemoteActions.CopyRemoteModel(id)
					}
				})
			})
		}
	})
}

func pcCoreRemoteTasks(p PCCoreCardProps) {
	if len(p.RemoteTasks) == 0 {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		Label(fmt.Sprintf("远端托管任务（%d）", len(p.RemoteTasks)))
		for _, task := range p.RemoteTasks {
			pcCoreRemoteTaskRow(task, p.RemoteBusy, p.RemoteTaskActions)
		}
	})
}

func pcCoreRemoteLANProfiles(p PCCoreCardProps) {
	if len(p.RemoteLANProfiles) == 0 && p.RemoteActions == nil {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		pcCoreRemoteLANHeader(p.RemoteActions)
		for _, prof := range p.RemoteLANProfiles {
			pcCoreRemoteLANProfileRow(prof, p.RemoteActions)
		}
	})
}

func pcCoreRemoteLANHeader(actions PCCoreRemoteActions) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text("局域网地址组").Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted(), style.Grow(1))
		if actions != nil {
			kit.TextAction("添加地址").OnClick(func() {
				actions.AddRemoteLAN()
			})
		}
	})
}

func pcCoreRemoteLANProfileRow(prof RemoteLANProfileItem, actions PCCoreRemoteActions) {
	id := prof.ID
	label := strings.TrimSpace(prof.Name)
	if label == "" {
		label = prof.BaseURL
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text(label).Style(style.FontSize(design.TypeSmallSize), kit.TextInk(), style.MaxLines(1))
		ui.Text(prof.BaseURL).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextMuted(),
			style.FontFeatures("tnum"),
			style.MaxLines(1),
			style.Grow(1),
		)
		if prof.Active {
			kit.StatusBadge("当前", kit.StatusSuccess)
		} else if actions != nil {
			kit.TextAction("选用").OnClick(func() {
				actions.SelectRemoteLAN(id)
			})
		}
		if actions != nil {
			kit.TextAction("删除地址").OnClick(func() {
				actions.DeleteRemoteLAN(id)
			})
		}
	})
}

func pcCoreRemoteTaskRow(
	task RemoteTaskItem,
	busy bool,
	actions PCCoreRemoteTaskActions,
) {
	shortID := task.ID
	if len(shortID) > 10 {
		shortID = shortID[:10]
	}
	status := strings.ToLower(strings.TrimSpace(task.Status))
	ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text(shortID).Style(style.FontSize(design.TypeSmallSize), kit.TextInk(), style.FontFeatures("tnum"))
			kit.StatusBadge(cmpStatusLabel(task.Status), remoteTaskStatusTone(status))
			ui.Textf("%d/%d", task.Completed, task.Total).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextMuted(),
				style.FontFeatures("tnum"),
				style.Grow(1),
			)
			pcCoreRemoteTaskControls(task.ID, status, busy, actions)
		})
		if task.Error != "" {
			ui.Text(task.Error).Style(style.FontSize(design.TypeCaptionSize), kit.TextDanger(), style.MaxLines(2))
		}
	})
}

func remoteTaskStatusTone(status string) kit.StatusTone {
	switch status {
	case "completed", "done":
		return kit.StatusSuccess
	case "failed", "error":
		return kit.StatusDanger
	case "paused":
		return kit.StatusWarning
	default:
		return kit.StatusNeutral
	}
}

func pcCoreRemoteTaskControls(
	taskID, status string,
	busy bool,
	actions PCCoreRemoteTaskActions,
) {
	switch status {
	case "paused":
		kit.TextAction("继续").Disabled(busy).OnClick(func() {
			if actions != nil {
				actions.ResumeRemoteTask(taskID)
			}
		})
	case "running", "queued", "pending", "starting":
		kit.TextAction("暂停").Disabled(busy).OnClick(func() {
			if actions != nil {
				actions.PauseRemoteTask(taskID)
			}
		})
	}
	kit.TextAction("删除").OnClick(func() {
		if actions != nil {
			actions.DeleteRemoteTask(taskID)
		}
	})
}

func cmpStatusLabel(status string) string {
	s := strings.TrimSpace(status)
	if s == "" {
		return "unknown"
	}
	return s
}
