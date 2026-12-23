package app

import (
	"context"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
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

// rewriteState holds the inline rewrite popover's selection, stream buffer and
// background task.
type rewriteState struct {
	rewriteOpen *ui.Signal[bool]
	rewriteRev  *ui.Signal[uint64]
	// rewritePromptRev counts programmatic instruction edits from prompt chips,
	// so the stable instruction field refreshes without remaking on stream ticks.
	rewritePromptRev   uint64
	rewriteInstruction string
	rewriteResult      string
	rewriteSelected    string
	rewriteBefore      string
	rewriteAfter       string
	rewriteStartByte   int
	rewriteEndByte     int
	rewriteVersion     uint64
	rewriteVersionSet  bool
	rewriteError       string
	rewriteTask        bgTask
	rewriteStreamMu    sync.Mutex
	rewriteStreamBuf   []byte
	rewriteStreamSched bool
}

func (s *rewriteState) reset(a *App) {
	writeSignal(a, s.rewriteOpen, false)
	s.rewriteInstruction = ""
	s.rewriteResult = ""
	s.rewriteSelected = ""
	s.rewriteBefore = ""
	s.rewriteAfter = ""
	s.rewriteStartByte = 0
	s.rewriteEndByte = 0
	s.rewriteVersion = 0
	s.rewriteVersionSet = false
	s.rewriteError = ""
	s.rewriteStreamMu.Lock()
	s.rewriteStreamBuf = nil
	s.rewriteStreamSched = false
	s.rewriteStreamMu.Unlock()
}

// rewriteRevSignal is the revision shared by the rewrite popover's dynamic body.
func (a *App) rewriteRevSignal() *ui.Signal[uint64] {
	if a.rewriteRev == nil {
		a.rewriteRev = ui.NewSignal[uint64](0)
	}
	return a.rewriteRev
}

// invalidateRewrite wakes the rewrite popover without rebuilding the writer page.
func (a *App) invalidateRewrite() {
	sig := a.rewriteRevSignal()
	writeSignal(a, sig, sig.Peek()+1)
}

func headRunes(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	count := 0
	for offset := range text {
		if count == limit {
			return text[:offset]
		}
		count++
	}
	return text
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
	writeSignal(a, a.rewriteOpen, true)
	a.rewriteVersion = version
	a.rewriteVersionSet = true
}

func tailRunes(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	end := len(text)
	for range limit {
		if end == 0 {
			return text
		}
		_, size := utf8.DecodeLastRuneInString(text[:end])
		if size == 0 {
			return text
		}
		end -= size
	}
	return text[end:]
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
		a.rewritePromptRev++
		a.invalidateRewrite()
		return
	}
	if strings.Contains(current, text) {
		return
	}
	a.rewriteInstruction = current + "\n" + text
	a.rewritePromptRev++
	a.invalidateRewrite()
}

func (a *App) startRewrite(s *Session) {
	if a.rewriteTask.active() {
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

	a.rewriteError = ""
	a.rewriteResult = ""
	a.clearRewriteStream()
	ctx, run, cancel := a.rewriteTask.start(a.lifecycleContext())
	a.invalidateRewrite()

	client := a.newProviderClient(provider, key)

	finish := func(text string, errText string, cancelTask bool) {
		a.Update(func() {
			if a.session != s || !a.rewriteTask.current(run) {
				return
			}
			a.rewriteStreamMu.Lock()
			pending := a.rewriteStreamBuf
			a.rewriteStreamBuf = nil
			a.rewriteStreamSched = false
			a.rewriteStreamMu.Unlock()
			if len(pending) > 0 {
				a.rewriteResult += string(pending)
			}
			if text != "" {
				a.rewriteResult = text
			}
			if errText != "" {
				a.rewriteError = errText
			}
			if cancelTask {
				a.rewriteTask.finish(run)
			}
			a.invalidateRewrite()
		})
	}

	go func() {
		defer cancel()
		if !request.Stream {
			raw, err := client.Complete(ctx, request)
			if err != nil {
				if ctx.Err() == context.Canceled {
					finish("", "", true)
					return
				}
				finish("", "改写失败："+err.Error(), true)
				return
			}
			finish(strings.TrimSpace(raw), "", true)
			return
		}
		var result strings.Builder
		finished := false
		for event := range client.Stream(ctx, request) {
			switch event.Type {
			case llm.EventDelta:
				result.WriteString(event.Text)
				a.appendRewriteDelta(run, event.Text)
			case llm.EventFinished:
				finished = true
				finish(strings.TrimSpace(result.String()), "", true)
			case llm.EventError:
				finished = true
				finish("", "改写失败："+event.Err.Error(), true)
			}
		}
		if !finished {
			if ctx.Err() == context.Canceled {
				finish("", "", true)
				return
			}
			finish(strings.TrimSpace(result.String()), "", true)
		}
	}()
}

func (a *App) clearRewriteStream() {
	a.rewriteStreamMu.Lock()
	a.rewriteStreamBuf = nil
	a.rewriteStreamSched = false
	a.rewriteStreamMu.Unlock()
}

// appendRewriteDelta coalesces streamed deltas onto at most one UI update per
// frame, so a fast model does not concatenate the whole result per delta.
func (a *App) appendRewriteDelta(run uint64, text string) {
	if text == "" || !a.rewriteTask.current(run) {
		return
	}
	a.rewriteStreamMu.Lock()
	a.rewriteStreamBuf = append(a.rewriteStreamBuf, text...)
	if a.rewriteStreamSched {
		a.rewriteStreamMu.Unlock()
		return
	}
	a.rewriteStreamSched = true
	a.rewriteStreamMu.Unlock()
	a.Update(func() {
		if !a.rewriteTask.current(run) {
			return
		}
		a.rewriteStreamMu.Lock()
		pending := a.rewriteStreamBuf
		a.rewriteStreamBuf = nil
		a.rewriteStreamSched = false
		a.rewriteStreamMu.Unlock()
		if len(pending) == 0 {
			return
		}
		a.rewriteResult += string(pending)
		a.invalidateRewrite()
	})
}

func (a *App) stopRewrite() {
	a.rewriteVersionSet = false
	a.rewriteTask.stop()
	a.clearRewriteStream()
}

func (a *App) applyRewrite(s *Session) {
	result := strings.TrimSpace(a.rewriteResult)
	if result == "" {
		a.rewriteError = "改写结果为空"
		a.invalidateRewrite()
		return
	}
	body := s.Editor.String()
	if !a.rewriteVersionSet || a.rewriteVersion != s.Editor.Version() {
		a.rewriteVersionSet = false
		a.rewriteError = "正文已修改，选区已失效，请重新选择后再改写"
		a.invalidateRewrite()
		return
	}
	start, end := a.rewriteStartByte, a.rewriteEndByte
	if start < 0 || end > len(body) || start >= end ||
		!utf8.ValidString(body[start:end]) || body[start:end] != a.rewriteSelected {
		a.rewriteError = "选区已变化，请重新选择后再改写"
		a.invalidateRewrite()
		return
	}
	s.Editor.Edit(editorEdit(start, end, result))
	after := start + len(result)
	s.EditorState.SetSelections(editorSelection(after))
	s.scheduleSave(a)
	writeSignal(a, a.rewriteOpen, false)
	a.rewriteResult = ""
	a.rewriteSelected = ""
	a.rewriteVersionSet = false
	a.Toast("已替换选区")
	a.Invalidate()
}

func (a *App) rewritePanel(s *Session, panel ui.Element) {
	c := ui.Current()
	panel = stylePopover(panel, 430, Space3)
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("改写选中正文").Style(style.FontSize(TypeUISize), style.FontWeight(600), style.Grow(1))
				textAction("收起").OnClick(func() {
					writeSignal(a, a.rewriteOpen, false)
				})
			})
			ui.Text(a.rewriteSelected).Style(
				style.FontSize(TypeCaptionSize),
				style.LineHeight(TypeBodyLine),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.MaxLines(4),
			)
			ui.Textf("%d 字", utf8.RuneCountInString(a.rewriteSelected)).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)

			ui.Text("改写要求").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.DynamicOn(func() uint64 {
				a.rewriteRevSignal().Get()
				return a.rewritePromptRev
			}, func(uint64) {
				kit.TextArea(&a.rewriteInstruction).Style(style.Height(70)).Placeholder("例如：更克制、更具体")
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				textAction("更简洁").OnClick(func() {
					a.appendRewritePrompt("在不删信息的前提下压缩句子，去掉空泛修饰。")
				})
				textAction("更有画面感").OnClick(func() {
					a.appendRewritePrompt("把抽象概括改成可感知的动作、声音和细节，不要堆形容词。")
				})
				textAction("只修病句").OnClick(func() {
					a.appendRewritePrompt("只修语病、错别字和指代不清，尽量保留原句。")
				})
			})

			ui.Show(func() bool {
				a.rewriteRevSignal().Get()
				return a.rewriteError != ""
			}, func() {
				ui.Text(func() string {
					a.rewriteRevSignal().Get()
					return a.rewriteError
				}).Style(
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.Danger })),
					style.FontSize(TypeCaptionSize),
				)
			})
			ui.Show(func() bool {
				a.rewriteRevSignal().Get()
				return a.rewriteTask.active()
			}, func() {
				ui.Text("正在改写…").Style(
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					style.FontSize(TypeCaptionSize),
				)
			})
			ui.Show(func() bool {
				a.rewriteRevSignal().Get()
				return a.rewriteResult != ""
			}, func() {
				ui.Text("改写结果").Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
				ui.DynamicOn(func() string {
					a.rewriteRevSignal().Get()
					return a.rewriteResult
				}, func(string) {
					kit.TextArea(&a.rewriteResult).Style(style.Height(130))
				})
			})

			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
				ui.Show(func() bool {
					a.rewriteRevSignal().Get()
					return a.rewriteTask.active()
				}, func() {
					textAction("停止").OnClick(func() {
						a.stopRewrite()
						a.invalidateRewrite()
					})
				})
				ui.Show(func() bool {
					a.rewriteRevSignal().Get()
					return !a.rewriteTask.active() && a.rewriteResult == ""
				}, func() {
					primaryButton("开始改写").OnClick(func() {
						a.startRewrite(s)
					})
				})
				ui.Show(func() bool {
					a.rewriteRevSignal().Get()
					return !a.rewriteTask.active() && a.rewriteResult != ""
				}, func() {
					primaryButton("替换选区").OnClick(func() {
						a.applyRewrite(s)
					})
					textAction("重新生成").OnClick(func() {
						a.startRewrite(s)
					})
				})
				ui.Spacer().Style(style.Grow(1))
				textAction("取消").OnClick(func() {
					a.stopRewrite()
					writeSignal(a, a.rewriteOpen, false)
				})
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
