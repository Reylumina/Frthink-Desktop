package app

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/kit"
)

const (
	rewriteMaxTokens = 8192
	rewriteBefore    = 500
	rewriteAfter     = 300
)

func headRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func (a *App) beginRewrite(s *Session) {
	a.stopRewrite()
	sel := s.EditorState.Selection()
	start, end := sel.Anchor, sel.Head
	if start > end {
		start, end = end, start
	}
	body := s.Editor.String()
	version := s.Editor.Version()
	start = utf8Boundary(body, start)
	end = utf8Boundary(body, end)
	if start >= end {
		a.Toast("先在正文中选中要改写的片段")
		return
	}
	a.rewriteStartByte = start
	a.rewriteEndByte = end
	a.rewriteSelected = body[start:end]
	a.rewriteBefore = tailRunes(body[:start], rewriteBefore)
	a.rewriteAfter = headRunes(body[end:], rewriteAfter)
	a.rewriteInstruction = ""
	a.rewriteResult = ""
	a.rewriteError = ""
	a.rewriteLoading = false
	a.rewriteOpen = true
	a.rewriteVersion = version
	a.rewriteVersionSet = true
}

func tailRunes(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[len(runes)-limit:])
}

func (a *App) rewriteMessages(s *Session) []models.LLMMessage {
	system := []string{
		"你是中文小说编辑。只改写【待改写片段】，严格保留未要求改动的人物事实、视角、时态和上下文衔接。只输出改写后的片段本身，不要重复上下文、不要解释、不要加引号、不要 Markdown、不要复述要求。",
	}
	style := strings.TrimSpace(s.Payload.World.StyleTemplate)
	if style != "" {
		system = append(system, "【仿写模板】\n"+style)
	}
	flavor := strings.TrimSpace(a.settings.AIFlavorRules)
	if flavor != "" {
		system = append(system, "【文风与去 AI 规范】\n"+flavor)
	}

	sections := make([]string, 0, 4)
	if strings.TrimSpace(a.rewriteBefore) != "" {
		sections = append(sections, "【上文衔接（仅供衔接，勿重复输出）】\n"+a.rewriteBefore)
	}
	sections = append(sections, "【待改写片段】\n"+a.rewriteSelected)
	if strings.TrimSpace(a.rewriteAfter) != "" {
		sections = append(sections, "【下文衔接（仅供衔接，勿重复输出）】\n"+a.rewriteAfter)
	}
	instruction := strings.TrimSpace(a.rewriteInstruction)
	if instruction == "" {
		instruction = "保留原意和人物视角，让文字更自然、更有画面感。"
	}
	sections = append(sections, "【改写要求】\n"+instruction)
	return []models.LLMMessage{
		models.SystemMessage(strings.Join(system, "\n\n")),
		models.UserMessage(strings.Join(sections, "\n\n")),
	}
}

func (a *App) appendRewritePrompt(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	current := strings.TrimSpace(a.rewriteInstruction)
	if current == "" {
		a.rewriteInstruction = text
		return
	}
	if strings.Contains(current, text) {
		return
	}
	a.rewriteInstruction = current + "\n" + text
}

func (a *App) startRewrite(s *Session) {
	if a.rewriteLoading {
		return
	}
	provider, key, ok := a.readyProvider(a.settings.ActiveProvider())
	if !ok {
		return
	}
	messages := a.rewriteMessages(s)
	request := llm.NewRequest(provider.ResolvedModel(), messages)
	request.Stream = provider.Stream && a.settings.StreamByDefault
	request.Temperature = provider.Temperature
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens <= 0 || request.MaxTokens > rewriteMaxTokens {
		request.MaxTokens = rewriteMaxTokens
	}
	if request.MaxTokens < 1024 {
		request.MaxTokens = 1024
	}
	request.FailOnLength = true

	a.rewriteLoading = true
	a.rewriteError = ""
	a.rewriteResult = ""
	a.rewriteRun++
	run := a.rewriteRun
	ctx, cancel := context.WithCancel(context.Background())
	a.rewriteStop = cancel

	client := a.newProviderClient(provider, key)

	update := func(text string, loading bool, errText string) {
		a.Update(func() {
			if a.session != s || a.rewriteRun != run {
				return
			}
			if text != "" {
				a.rewriteResult = text
			}
			if errText != "" {
				a.rewriteError = errText
			}
			a.rewriteLoading = loading
			a.Invalidate()
		})
	}

	go func() {
		defer cancel()
		if !request.Stream {
			raw, err := client.Complete(ctx, request)
			if err != nil {
				if ctx.Err() == context.Canceled {
					update("", false, "")
					return
				}
				update("", false, "改写失败："+err.Error())
				return
			}
			update(strings.TrimSpace(raw), false, "")
			return
		}
		var result strings.Builder
		finished := false
		for event := range client.Stream(ctx, request) {
			switch event.Type {
			case llm.EventDelta:
				result.WriteString(event.Text)
				update(result.String(), true, "")
			case llm.EventFinished:
				finished = true
				update(strings.TrimSpace(result.String()), false, "")
			case llm.EventError:
				finished = true
				update("", false, "改写失败："+event.Err.Error())
			}
		}
		if !finished {
			if ctx.Err() == context.Canceled {
				update("", false, "")
				return
			}
			update(strings.TrimSpace(result.String()), false, "")
		}
	}()
}

func (a *App) stopRewrite() {
	a.rewriteVersionSet = false
	if a.rewriteStop != nil {
		a.rewriteStop()
		a.rewriteStop = nil
	}
	a.rewriteRun++
	a.rewriteLoading = false
}

func (a *App) applyRewrite(s *Session) {
	result := strings.TrimSpace(a.rewriteResult)
	if result == "" {
		a.rewriteError = "改写结果为空"
		return
	}
	body := s.Editor.String()
	if !a.rewriteVersionSet || a.rewriteVersion != s.Editor.Version() {
		a.rewriteVersionSet = false
		a.rewriteError = "正文已修改，选区已失效，请重新选择后再改写"
		return
	}
	start, end := a.rewriteStartByte, a.rewriteEndByte
	if start < 0 || end > len(body) || start >= end ||
		!utf8.ValidString(body[start:end]) || body[start:end] != a.rewriteSelected {
		a.rewriteError = "选区已变化，请重新选择后再改写"
		return
	}
	s.Editor.Edit(editorEdit(start, end, result))
	after := start + len(result)
	s.EditorState.SetSelections(editorSelection(after))
	s.scheduleSave(a)
	a.rewriteOpen = false
	a.rewriteResult = ""
	a.rewriteSelected = ""
	a.rewriteVersionSet = false
	a.Toast("已替换选区")
}

func (a *App) rewritePanel(c *ui.Context, s *Session, panel ui.Element) {
	p := deskPalette(c.Theme())
	panel = stylePopover(c, panel, 430, Space3)
	panel.Children(func() {
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "改写选中正文").FontSize(TypeUISize).FontWeight(600).Grow(1)
				if textAction(c, "收起").Clicked() {
					a.rewriteOpen = false
				}
			})
			ui.Text(c, a.rewriteSelected).FontSize(TypeCaptionSize).LineHeight(TypeBodyLine).TextColor(p.InkMuted).MaxLines(4)
			ui.Text(c, fmt.Sprintf("%d 字", len([]rune(a.rewriteSelected)))).FontSize(TypeCaptionSize).TextColor(p.InkMuted)

			ui.Text(c, "改写要求").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
			kit.TextArea(c, &a.rewriteInstruction).Height(70).Placeholder("例如：更克制、更具体")
			ui.Row(c).FillWidth().Gap(Space2).Children(func() {
				if textAction(c, "更简洁").Clicked() {
					a.appendRewritePrompt("在不删信息的前提下压缩句子，去掉空泛修饰。")
				}
				if textAction(c, "更有画面感").Clicked() {
					a.appendRewritePrompt("把抽象概括改成可感知的动作、声音和细节，不要堆形容词。")
				}
				if textAction(c, "只修病句").Clicked() {
					a.appendRewritePrompt("只修语病、错别字和指代不清，尽量保留原句。")
				}
			})

			if a.rewriteError != "" {
				ui.Text(c, a.rewriteError).TextColor(p.Danger).FontSize(TypeCaptionSize)
			}
			if a.rewriteLoading {
				ui.Text(c, "正在改写…").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
			}
			if a.rewriteResult != "" {
				ui.Text(c, "改写结果").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
				kit.TextArea(c, &a.rewriteResult).Height(130)
			}

			ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
				switch {
				case a.rewriteLoading:
					if textAction(c, "停止").Clicked() {
						a.stopRewrite()
					}
				case a.rewriteResult == "":
					if primaryButton(c, "开始改写").Clicked() {
						a.startRewrite(s)
					}
				default:
					if primaryButton(c, "替换选区").Clicked() {
						a.applyRewrite(s)
					}
					if textAction(c, "重新生成").Clicked() {
						a.startRewrite(s)
					}
				}
				ui.Spacer(c).Grow(1)
				if textAction(c, "取消").Clicked() {
					a.stopRewrite()
					a.rewriteOpen = false
				}
			})
		})
	})
}

func editorEdit(start, end int, text string) editor.Edit {
	return editor.Edit{Start: start, End: end, Text: text}
}

func editorSelection(at int) editor.Selection {
	return editor.Selection{Anchor: at, Head: at}
}
