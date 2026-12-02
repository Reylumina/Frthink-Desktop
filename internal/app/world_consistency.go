package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
	"frthink/internal/core/prompts"
)

// narrativeConsistency is the on-demand continuity audit of the manuscript tail. It is
// the desktop form of the iOS ConsistencyCheckWorkflow: five dimensions of contradiction,
// each with the evidence and the line it contradicts, checked only when asked because the
// request is a full model call.
func (a *App) narrativeConsistency(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Row(c).Gap(Space2).Children(func() {
		if a.consistencyBusy {
			keepOneLine(ui.Text(c, a.consistencyStatus).TextColor(p.InkMuted).FontSize(TypeCaptionSize).Grow(1), a.consistencyStatus)
			if quietButton(c, "停止").Clicked() {
				a.stopConsistency()
			}
			return
		}
		if quietButton(c, "审校当前末尾").Clicked() {
			a.startConsistency(s)
		}
		if a.consistencyStatus != "" {
			ui.Text(c, a.consistencyStatus).TextColor(p.InkMuted).FontSize(TypeCaptionSize).Grow(1)
		}
	})
	for _, issue := range a.consistencyIssues {
		ui.Column(c).Padding(Space3, Space3).Gap(Space1).Radius(RadiusSheet).Background(theme.Background).Children(func() {
			ui.Row(c).Gap(Space2).Children(func() {
				statusPillIn(c, issue.Severity, severityColor(theme, issue.Severity))
				ui.Text(c, issue.Category).TextColor(p.InkMuted).FontSize(TypeCaptionSize).Grow(1)
			})
			if issue.ContradictionQuote != "" {
				ui.Text(c, "正文："+issue.ContradictionQuote).FontSize(TypeCaptionSize)
			}
			if issue.FactQuote != "" {
				ui.Text(c, "依据："+issue.FactQuote).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
			}
			if issue.Reason != "" {
				ui.Text(c, issue.Reason).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
			}
		})
	}
}

// severityColor maps the audit's three levels onto the palette, so a high contradiction
// reads as a problem rather than as another metadata pill.
func severityColor(theme *ui.Theme, severity string) ui.Color {
	switch severity {
	case "高":
		return theme.Danger
	case "低":
		return theme.TextMuted
	default:
		return theme.Warning
	}
}

// startConsistency runs the audit off the UI thread: the manuscript read, the request and
// the parse all happen on the goroutine, and only the result comes back.
func (a *App) startConsistency(s *Session) {
	if s == nil {
		return
	}
	provider := a.settings.ActiveProvider()
	if provider == nil {
		a.Toast("先在设置里添加 AI 服务商")
		return
	}
	key := a.providerAPIKey(provider)
	if strings.TrimSpace(key) == "" {
		a.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}
	startPage := 0
	editorText := s.Editor.String()
	if s.BodyWindow != nil {
		startPage = s.BodyWindow.StartPage
	}
	a.consistencyBusy = true
	a.consistencyIssues = nil
	a.consistencyStatus = "正在审校…"
	a.consistencyRun++
	run := a.consistencyRun
	ctx, cancel := context.WithCancel(context.Background())
	a.consistencyStop = cancel
	client := a.newProviderClient(provider, key)
	// The check reads the world book, as the iOS workflow does: the enabled character cards
	// with their dynamic snapshot, and the plot threads still open.
	characters := prompts.ActiveCharacters(s.Payload.World)
	threads := make([]models.PlotThread, 0, len(s.Payload.World.OpenThreads))
	for _, thread := range s.Payload.World.OpenThreads {
		if thread.Status == models.PlotThreadOpen {
			threads = append(threads, thread)
		}
	}
	go func() {
		defer cancel()
		text, err := readManuscriptText(a.store, s.Project.ID, startPage, editorText)
		if err != nil {
			a.finishConsistency(run, nil, "读取正文失败："+err.Error())
			return
		}
		if strings.TrimSpace(text) == "" {
			a.finishConsistency(run, nil, "当前正文为空，无法执行一致性审校。")
			return
		}
		tail := manuscriptTail(text, narrative.ConsistencyTailCodePoints)
		terms := make([]string, 0, len(characters))
		for _, card := range characters {
			terms = append(terms, card.Name)
			terms = append(terms, card.Aliases...)
		}
		history := narrative.RecallHistoricalExcerpts(text, tail, terms, "", nil, 4, 900)
		excerpts := make([]string, 0, len(history))
		for _, excerpt := range history {
			excerpts = append(excerpts, excerpt.Text)
		}
		request := llmRequest(provider, narrative.BuildConsistencyMessages(tail, excerpts, characters, threads))
		raw, err := client.Complete(ctx, request)
		if err != nil {
			if ctx.Err() != nil {
				a.finishConsistency(run, nil, "审校已停止")
				return
			}
			a.finishConsistency(run, nil, "一致性审校请求失败："+err.Error())
			return
		}
		issues, err := narrative.ParseConsistencyIssues(raw)
		if err != nil {
			a.finishConsistency(run, nil, "一致性审校解析失败："+err.Error())
			return
		}
		a.finishConsistency(run, issues, narrative.ConsistencySummary(issues))
	}()
}

// finishConsistency installs the result when its run is still the current one.
func (a *App) finishConsistency(run int, issues []narrative.ConsistencyIssue, status string) {
	a.Update(func() {
		if a.consistencyRun != run {
			return
		}
		a.consistencyBusy = false
		a.consistencyStop = nil
		a.consistencyIssues = issues
		a.consistencyStatus = status
		if issues != nil {
			a.Toast(status)
		}
		a.Invalidate()
	})
}

func (a *App) stopConsistency() {
	if a.consistencyStop != nil {
		a.consistencyStop()
		a.consistencyStop = nil
	}
	a.consistencyRun++
	a.consistencyBusy = false
	a.consistencyStatus = "审校已停止"
}

// manuscriptTail keeps the last limit code points, which is the window the audit reads.
func manuscriptTail(text string, limit int) string {
	runes := []rune(text)
	if limit <= 0 || len(runes) <= limit {
		return text
	}
	return string(runes[len(runes)-limit:])
}

// llmRequest builds a non-streaming request for one of the supporting calls, which never
// stream because their whole answer has to parse.
func llmRequest(provider *models.ProviderSetting, messages []models.LLMMessage) llm.Request {
	request := llm.NewRequest(provider.ResolvedModel(), messages)
	request.Stream = false
	request.Temperature = 0.1
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens < 2048 {
		request.MaxTokens = 2048
	}
	request.FailOnLength = true
	return request
}

// activeProvider is unused
