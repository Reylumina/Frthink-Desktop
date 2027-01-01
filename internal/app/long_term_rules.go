package app

import (
	"context"
	"strings"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/runtime"
)

// startUpdate is the desktop half of WorldRulesWorkflow: it folds the
// author's recent requests into the long-term rules log through P54/P55, and
// the log then travels in the writer prompt. The same call serves the manual
// "从最近对话归纳规则" action and the automatic pass after a reply.
func (c *rulesController) startUpdate(s *Session, selected []models.ChatMessage, auto bool) {
	if s == nil || c.host.Session() != s || c.task.Active() {
		return
	}
	settings := c.host.currentSettings().Clone()
	provider := settings.ActiveProvider()
	if provider == nil {
		c.setStatus("先在设置里添加 AI 服务商", auto)
		return
	}
	key := c.providers.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		c.setStatus("先在设置里填写 "+provider.DisplayTitle()+" 的 API Key", auto)
		return
	}
	if selected == nil {
		selected = workflow.PendingUserMessages(s.Payload.Messages, s.Payload.World.SummarizedMessageIDs, 12)
	}
	turns := make([]string, 0, len(selected))
	for _, message := range selected {
		if text := strings.TrimSpace(message.Content()); text != "" {
			turns = append(turns, text)
		}
	}
	if len(turns) == 0 {
		message := "还没有可整理的用户消息。先在码字机里提出写作要求，再来更新长期规则。"
		if len(s.Payload.Messages) > 0 {
			message = "没有新的用户消息可整理，已经整理过的对话不会重复发送。"
		}
		c.setStatus(message, auto)
		return
	}
	currentRules := s.Payload.World.LongTermRules
	if status := runtime.ValidateLongTermRules(settings, *provider, currentRules, turns); status != "" {
		c.setStatus(status, auto)
		return
	}

	c.auto = auto
	c.status = "正在归纳长期规则…"
	c.invalidate()
	keys := make([]string, 0, len(selected))
	for _, message := range selected {
		keys = append(keys, models.SummaryKey{}.MessageKey(message.ID, message.Content()))
	}
	providerCopy := provider.Clone()
	started := time.Now()
	runSlotTask(c.host, &c.task, taskrun.KindLongTermRules, "归纳长期规则", 120*time.Second, func(ctx context.Context, _ uint64) (string, error) {
		raw, _, err := c.host.providerRuntime().RunLongTermRules(ctx, settings, providerCopy, key, currentRules, turns)
		return raw, err
	}, func(res slotTaskResult[string]) {
		c.applyResult(s, res, keys, auto, started)
	})
}

func (c *rulesController) applyResult(
	s *Session,
	res slotTaskResult[string],
	keys []string,
	auto bool,
	started time.Time,
) {
	if !res.Current || c.host.Session() != s {
		c.invalidate()
		return
	}
	if res.Err != nil {
		if res.Canceled {
			c.host.taskRegistry().Cancel(taskrun.KindLongTermRules, res.Run)
			c.status = "已停止归纳"
		} else {
			c.host.taskRegistry().Fail(taskrun.KindLongTermRules, res.Run, res.Err.Error())
			c.status = "归纳失败：" + res.Err.Error()
			c.host.recordDiagnostic(models.DiagnosticEvent{
				Operation: "long_term_rules",
				Stage:     "complete",
				Result:    "error",
				Failure:   res.Err.Error(),
				ElapsedMs: time.Since(started).Milliseconds(),
			})
			if auto {
				c.host.Toast("归纳长期规则失败：" + res.Err.Error())
			}
		}
		c.invalidate()
		return
	}
	c.host.recordDiagnostic(models.DiagnosticEvent{
		Operation: "long_term_rules",
		Stage:     "complete",
		Result:    "ok",
		ElapsedMs: time.Since(started).Milliseconds(),
	})
	status, changed, markSaved := workflow.ApplyLongTermRulesText(&s.Payload.World, res.Value, keys, models.Now().Millis())
	c.host.taskRegistry().Complete(taskrun.KindLongTermRules, res.Run, status)
	c.status = status
	if markSaved {
		s.scheduleSave(c.host)
	}
	if changed {
		s.SaveNow(c.host)
		if !auto {
			c.host.Toast(status)
		}
	}
	c.invalidate()
}

func (c *rulesController) setStatus(message string, auto bool) {
	c.status = message
	c.invalidate()
	if !auto {
		c.host.Toast(message)
	}
}

func (c *rulesController) stopUpdate() {
	c.task.Stop()
	c.host.taskRegistry().Cancel(taskrun.KindLongTermRules, 0)
	c.status = "已停止归纳"
	c.invalidate()
}

// maybeAutoSummarize runs after a reply when the conversation has reached the
// configured share of the input budget. It is silent on success; a failure
// leaves the current log in place.
func (c *rulesController) maybeAutoSummarize(s *Session) {
	settings := c.host.currentSettings()
	if s == nil || c.host.Session() != s || !settings.AutoConversationSummary || c.task.Active() {
		return
	}
	provider := settings.ActiveProvider()
	if provider == nil || (c.providers.providerAPIKey(provider) == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay())) {
		return
	}
	if !workflow.ShouldAutoSummarize(settings, *provider, s.Payload.Messages) {
		return
	}
	pending := workflow.PendingUserMessages(s.Payload.Messages, s.Payload.World.SummarizedMessageIDs, 12)
	if len(pending) == 0 {
		return
	}
	c.startUpdate(s, pending, true)
}
