package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/kit"
)

// stopCharacterIngest cancels the in-flight extraction and invalidates its
// callback so a late reply cannot land after the stop.
func (c *worldController) stopCharacterIngest() {
	c.ingestTask.Stop()
	c.setIngestActive(false)
	c.app.tasks.Cancel(taskrun.KindCharacterIngest, 0)
	c.app.Toast("已停止人物卡入库")
}

// characterIngestRow shows the in-flight extraction above the composer.
func (c *worldController) characterIngestRow() {
	ui.Show(func() bool {
		return c.ingestActiveSig.Get()
	}, func() {
		ctx := ui.Current()
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			ui.Icon(iconSpark).Style(
				style.Width(12),
				style.Height(12),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.Accent })),
			)
			ui.Text("人物卡入库中…").Style(
				style.FontSize(TypeCaptionSize),
				style.Grow(1),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
			kit.TextAction("停止").OnClick(func() {
				c.stopCharacterIngest()
			})
		})
	})
}

// ingestCharacterCard asks the active provider to turn one writer reply into
// a character card through the create_character_card tool.
func (c *worldController) ingestCharacterCard(s *Session, message models.ChatMessage) {
	if s == nil || c.ingestTask.Active() {
		return
	}
	content := strings.TrimSpace(message.Content())
	if content == "" {
		c.app.Toast("这条回复没有可提取的正文")
		return
	}
	provider := c.app.settings.ActiveProvider()
	if provider == nil {
		c.app.Toast("先在设置里添加 AI 服务商")
		return
	}
	key := c.app.providerCtrl.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		c.app.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}

	c.setIngestActive(true)
	providerCopy := provider.Clone()
	settingsCopy := c.app.settings.Clone()
	c.app.Toast("人物卡入库中…")

	runSlotTask(c.app, &c.ingestTask, taskrun.KindCharacterIngest, "人物卡入库", 0, func(ctx context.Context, _ uint64) (models.CharacterCard, error) {
		return c.app.providerRuntime().ExtractCharacterCard(ctx, settingsCopy, providerCopy, key, content)
	}, func(res slotTaskResult[models.CharacterCard]) {
		if res.Current {
			c.setIngestActive(false)
		}
		if c.app.session != s || !res.Current {
			return
		}
		if res.Canceled {
			c.app.tasks.Cancel(taskrun.KindCharacterIngest, res.Run)
			return
		}
		if res.Err != nil {
			c.app.tasks.Fail(taskrun.KindCharacterIngest, res.Run, res.Err.Error())
			c.app.Error("人物卡提取失败：" + res.Err.Error())
			return
		}
		card := res.Value
		c.app.tasks.Complete(taskrun.KindCharacterIngest, res.Run, "已提取人物卡："+card.Name)
		summary := fmt.Sprintf("将从回复提取的人物卡「%s」写入世界书，是否批准？", card.Name)
		c.app.settingsCtrl.requestAgentApproval(agentApprovalWorld, summary, func() {
			if c.app.session != s {
				return
			}
			card, updated := workflow.MergeCharacterCard(&s.Payload.World, card)
			s.SaveNow(c.app)
			c.invalidateWorld()
			if updated {
				c.app.Toast("已更新人物卡：" + card.Name)
			} else {
				c.app.Toast("已提取人物卡：" + card.Name)
			}
		})
	})
}
