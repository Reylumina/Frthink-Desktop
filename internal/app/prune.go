package app

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

func (a *App) beginPrune(s *Session, messageID string) {
	idx := s.messageIndex(messageID)
	if idx < 0 {
		return
	}
	message := &s.Payload.Messages[idx]
	summary := strings.TrimSpace(message.PrunedSummary)
	if summary == "" {
		summary = preview(message.Content(), 100)
	}
	a.pruneMessageID = messageID
	a.pruneDraft = summary
	a.pruneError = ""
	a.pruneDistilling = false
	a.pruneOpen = true
}

func (a *App) pruneMessage(s *Session) *models.ChatMessage {
	idx := s.messageIndex(a.pruneMessageID)
	if idx < 0 {
		return nil
	}
	return &s.Payload.Messages[idx]
}

func (a *App) savePrune(s *Session) {
	message := a.pruneMessage(s)
	if message == nil {
		a.pruneOpen = false
		return
	}
	summary := strings.TrimSpace(a.pruneDraft)
	if summary == "" {
		a.pruneError = "摘要不能为空"
		return
	}
	message.ContextMode = models.MessageContextSummaryOnly
	message.PrunedSummary = summary
	s.scheduleSave(a)
	a.pruneOpen = false
	a.Toast("已将这条消息改为仅发摘要")
}

func (a *App) restorePrune(s *Session) {
	message := a.pruneMessage(s)
	if message == nil {
		a.pruneOpen = false
		return
	}
	message.ContextMode = models.MessageContextNormal
	message.PrunedSummary = ""
	s.scheduleSave(a)
	a.pruneOpen = false
	a.Toast("已恢复发送原文")
}

func (a *App) excludePrune(s *Session) {
	message := a.pruneMessage(s)
	if message == nil {
		a.pruneOpen = false
		return
	}
	message.ContextMode = models.MessageContextExcluded
	message.PrunedSummary = ""
	s.scheduleSave(a)
	a.pruneOpen = false
	a.Toast("这条消息暂时不发给模型")
}

func (a *App) startPruneDistill(s *Session) {
	if a.pruneDistilling {
		return
	}
	message := a.pruneMessage(s)
	if message == nil {
		return
	}
	content := strings.TrimSpace(message.Content())
	if content == "" {
		a.pruneError = "这条消息没有内容"
		return
	}
	provider := a.settings.ActiveProvider()
	if provider == nil {
		a.pruneError = "先在设置里添加 AI 服务商"
		return
	}
	key := a.providerAPIKey(provider)
	if key == "" {
		a.pruneError = "先在设置里填写 " + provider.DisplayTitle() + " 的 API Key"
		return
	}
	request := llm.NewRequest(provider.ResolvedModel(), []models.LLMMessage{
		models.SystemMessage("将下列小说片段或对话轮次压缩为 1 至 2 句中性客观的事实摘要（80 字以内）。只写已发生的事件、时间节点、位置变化或状态结果，剥离感官修辞与情绪渲染；只输出摘要文本。"),
		models.UserMessage(tailRunes(content, 3000)),
	})
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = 256
	request.FailOnLength = false

	a.pruneDistilling = true
	a.pruneError = ""
	a.pruneRun++
	run := a.pruneRun
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	a.pruneStop = cancel
	client := a.newProviderClient(provider, key)
	go func() {
		defer cancel()
		raw, err := client.Complete(ctx, request)
		a.Update(func() {
			if a.session != s || a.pruneRun != run {
				return
			}
			a.pruneDistilling = false
			if err != nil {
				if ctx.Err() == context.Canceled {
					a.pruneError = "已停止提炼"
				} else {
					a.pruneError = "提炼失败：" + err.Error()
				}
				a.Invalidate()
				return
			}
			if text := strings.TrimSpace(raw); text != "" {
				a.pruneDraft = text
			}
			a.pruneError = ""
			a.Invalidate()
		})
	}()
}

func (a *App) stopPruneDistill() {
	if a.pruneStop != nil {
		a.pruneStop()
		a.pruneStop = nil
	}
	a.pruneRun++
	a.pruneDistilling = false
}

func (a *App) pruneDialog(c *ui.Context, s *Session) {
	theme := c.Theme()
	message := a.pruneMessage(s)
	if message == nil {
		a.pruneOpen = false
		return
	}
	ui.Column(c).Width(480).Gap(Space2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "折叠为摘要").FontSize(TypeHeadingSize).FontWeight(600).Grow(1)
			if textAction(c, "关闭").Clicked() {
				a.pruneOpen = false
			}
		})
		ui.Text(c, "本地对话原文保留，发给模型时用摘要替代这条消息。").FontSize(TypeCaptionSize).TextColor(theme.TextMuted)
		ui.Text(c, preview(message.Content(), 160)).FontSize(TypeCaptionSize).LineHeight(TypeBodyLine).
			TextColor(theme.TextMuted).MaxLines(4)
		ui.Text(c, "发给模型的前情摘要").FontSize(TypeCaptionSize).TextColor(theme.TextMuted)
		ui.TextArea(c, &a.pruneDraft).Height(96).Placeholder("用 1 至 2 句客观交代结果，去除感官与情绪渲染")
		if a.pruneDistilling {
			ui.Text(c, "正在提炼中性摘要…").FontSize(TypeCaptionSize).TextColor(theme.TextMuted)
		}
		if a.pruneError != "" {
			ui.Text(c, a.pruneError).FontSize(TypeCaptionSize).TextColor(theme.Danger)
		}
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			if a.pruneDistilling {
				if textAction(c, "停止").Clicked() {
					a.stopPruneDistill()
				}
			} else if textAction(c, "用轻模型提炼").Clicked() {
				a.startPruneDistill(s)
			}
			ui.Spacer(c).Grow(1)
			if message.ContextModeValue() != models.MessageContextNormal {
				if textAction(c, "恢复发送原文").Clicked() {
					a.restorePrune(s)
				}
			}
			if message.ContextModeValue() == models.MessageContextNormal {
				if textAction(c, "暂时不发送").Clicked() {
					a.excludePrune(s)
				}
			}
			if textAction(c, "取消").Clicked() {
				a.stopPruneDistill()
				a.pruneOpen = false
			}
			if primaryButton(c, "保存并仅发摘要").Clicked() {
				a.savePrune(s)
			}
		})
	})
}
