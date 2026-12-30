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
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Accent })),
			)
			ui.Text("人物卡入库中…").Style(
				style.FontSize(TypeCaptionSize),
				style.Grow(1),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
			textAction("停止").OnClick(func() {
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
	key := c.app.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		c.app.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}

	ctx, run, cancel := c.ingestTask.Start(c.app.lifecycleContext())
	c.setIngestActive(true)
	c.app.tasks.Start(taskrun.KindCharacterIngest, run, "人物卡入库")
	providerCopy := *provider
	model := provider.ResolvedModel()
	maxTokens := provider.MaxTokens
	c.app.Toast("人物卡入库中…")

	go func() {
		defer cancel()
		client := c.app.newProviderClient(&providerCopy, key)
		card, err := workflow.ExtractCharacterCard(ctx, client, model, content, maxTokens)

		c.app.Update(func() {
			current := c.ingestTask.Current(run)
			if current {
				c.ingestTask.Finish(run)
				c.setIngestActive(false)
			}
			if c.app.session != s || !current {
				return
			}
			if ctx.Err() == context.Canceled {
				c.app.tasks.Cancel(taskrun.KindCharacterIngest, run)
				return
			}
			if err != nil {
				c.app.tasks.Fail(taskrun.KindCharacterIngest, run, err.Error())
				c.app.Error("人物卡提取失败：" + err.Error())
				return
			}
			c.app.tasks.Complete(taskrun.KindCharacterIngest, run, "已提取人物卡："+card.Name)
			summary := fmt.Sprintf("将从回复提取的人物卡「%s」写入世界书，是否批准？", card.Name)
			c.app.requestAgentApproval(agentApprovalWorld, summary, func() {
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
	}()
}
