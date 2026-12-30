package app

import (
	"context"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/kit"
)

// rewriteController holds the inline rewrite popover's selection, stream
// buffer and background task.
type rewriteController struct {
	app  *App
	open *ui.Signal[bool]
	rev  ui.Signal[uint64]
	// promptRev counts programmatic instruction edits from prompt chips,
	// so the stable instruction field refreshes without remaking on stream ticks.
	promptRev   uint64
	instruction string
	result      string
	selected    string
	before      string
	after       string
	selStart    int
	selEnd      int
	version     uint64
	versionSet  bool
	errText     string
	task        taskrun.Slot
	streamMu    sync.Mutex
	streamBuf   []byte
	streamSched bool
}

func newRewriteController(a *App) *rewriteController {
	return &rewriteController{
		app:  a,
		open: ui.NewSignal(false),
	}
}

func (c *rewriteController) setOpen(open bool) {
	if c.open == nil {
		return
	}
	postSignal(c.app, func() {
		c.open.Set(open)
	})
}

func (c *rewriteController) reset() {
	c.setOpen(false)
	c.instruction = ""
	c.result = ""
	c.selected = ""
	c.before = ""
	c.after = ""
	c.selStart = 0
	c.selEnd = 0
	c.version = 0
	c.versionSet = false
	c.errText = ""
	c.clearStream()
}

// revSignal is the revision shared by the rewrite popover's dynamic body.
func (c *rewriteController) revSignal() *ui.Signal[uint64] { return &c.rev }

// invalidate wakes the rewrite popover without rebuilding the writer page.
func (c *rewriteController) invalidate() {
	sig := c.revSignal()
	postSignal(c.app, func() {
		sig.Set(sig.Peek() + 1)
	})
}

func (c *rewriteController) begin(s *Session) {
	c.stop()
	start, end := s.Body.Selection()
	if start > end {
		start, end = end, start
	}
	if start >= end {
		c.app.Toast("先在正文中选中要改写的片段")
		return
	}
	text := s.Body.Snapshot()
	version := s.Body.Version()
	c.selStart = start
	c.selEnd = end
	c.selected = text.Slice(start, end).String()
	c.before = text.Slice(max(0, start-workflow.RewriteBeforeRunes), start).String()
	c.after = text.Slice(end, min(end+workflow.RewriteAfterRunes, text.Len())).String()
	c.instruction = ""
	c.result = ""
	c.errText = ""
	c.setOpen(true)
	c.version = version
	c.versionSet = true
}

func (c *rewriteController) messages(s *Session) []models.LLMMessage {
	return workflow.RewriteMessages(c.input(s))
}

func (c *rewriteController) input(s *Session) workflow.RewriteInput {
	return workflow.RewriteInput{
		Selected:      c.selected,
		Before:        c.before,
		After:         c.after,
		Instruction:   c.instruction,
		StyleTemplate: s.Payload.World.StyleTemplate,
		FlavorRules:   c.app.snapshot().EffectiveAIFlavorRules(),
	}
}

func (c *rewriteController) appendPrompt(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	current := strings.TrimSpace(c.instruction)
	if current == "" {
		c.instruction = text
		c.promptRev++
		c.invalidate()
		return
	}
	if strings.Contains(current, text) {
		return
	}
	c.instruction = current + "\n" + text
	c.promptRev++
	c.invalidate()
}

func (c *rewriteController) start(s *Session) {
	if c.task.Active() {
		return
	}
	settings := &c.app.settings
	provider, key, ok := c.app.readyProvider(settings.ActiveProvider())
	if !ok {
		return
	}
	in := c.input(s)
	streamByDefault := settings.StreamByDefault

	c.errText = ""
	c.result = ""
	c.clearStream()
	ctx, run, cancel := c.task.Start(c.app.lifecycleContext())
	c.app.tasks.Start(taskrun.KindRewrite, run, "改写选中正文")
	c.invalidate()

	finish := func(text string, errText string, canceled bool) {
		c.app.Update(func() {
			if c.app.session != s || !c.task.Current(run) {
				return
			}
			c.streamMu.Lock()
			pending := c.streamBuf
			c.streamBuf = nil
			c.streamSched = false
			c.streamMu.Unlock()
			if len(pending) > 0 {
				c.result += string(pending)
			}
			if text != "" {
				c.result = text
			}
			if errText != "" {
				c.errText = errText
			}
			c.task.Finish(run)
			switch {
			case canceled:
				c.app.tasks.Cancel(taskrun.KindRewrite, run)
			case errText != "":
				c.app.tasks.Fail(taskrun.KindRewrite, run, errText)
			default:
				c.app.tasks.Complete(taskrun.KindRewrite, run, "改写完成")
			}
			c.invalidate()
		})
	}

	providerCopy := *provider
	settingsCopy := c.app.settings
	go func() {
		defer cancel()
		text, err := c.app.ai.RunRewrite(ctx, settingsCopy, providerCopy, key, streamByDefault, in, func(delta string) {
			c.appendDelta(run, delta)
		})
		if err != nil {
			if ctx.Err() == context.Canceled {
				finish("", "", true)
				return
			}
			finish("", "改写失败："+err.Error(), false)
			return
		}
		finish(text, "", false)
	}()
}

func (c *rewriteController) clearStream() {
	c.streamMu.Lock()
	c.streamBuf = nil
	c.streamSched = false
	c.streamMu.Unlock()
}

// appendDelta coalesces streamed deltas onto at most one UI update per
// frame, so a fast model does not concatenate the whole result per delta.
func (c *rewriteController) appendDelta(run uint64, text string) {
	if text == "" || !c.task.Current(run) {
		return
	}
	c.streamMu.Lock()
	c.streamBuf = append(c.streamBuf, text...)
	if c.streamSched {
		c.streamMu.Unlock()
		return
	}
	c.streamSched = true
	c.streamMu.Unlock()
	c.app.Update(func() {
		if !c.task.Current(run) {
			return
		}
		c.streamMu.Lock()
		pending := c.streamBuf
		c.streamBuf = nil
		c.streamSched = false
		c.streamMu.Unlock()
		if len(pending) == 0 {
			return
		}
		c.result += string(pending)
		c.invalidate()
	})
}

func (c *rewriteController) stop() {
	c.versionSet = false
	c.task.Stop()
	c.app.tasks.Cancel(taskrun.KindRewrite, 0)
	c.clearStream()
}

func (c *rewriteController) apply(s *Session) {
	result := strings.TrimSpace(c.result)
	if result == "" {
		c.errText = "改写结果为空"
		c.invalidate()
		return
	}
	if !c.versionSet || c.version != s.Body.Version() {
		c.versionSet = false
		c.errText = "正文已修改，选区已失效，请重新选择后再改写"
		c.invalidate()
		return
	}
	start, end := c.selStart, c.selEnd
	text := s.Body.Snapshot()
	if start < 0 || end > text.Len() || start >= end ||
		text.Slice(start, end).String() != c.selected {
		c.errText = "选区已变化，请重新选择后再改写"
		c.invalidate()
		return
	}
	s.Body.ReplaceRange("改写", start, end, result, true)
	s.scheduleSave(c.app)
	c.setOpen(false)
	c.result = ""
	c.selected = ""
	c.versionSet = false
	c.app.Toast("已替换选区")
	bumpRevSignal(c.app, &s.saveStatusRev)
}

func (c *rewriteController) panel(s *Session, panel ui.Element) {
	ctx := ui.Current()
	rev := c.revSignal()
	panel = stylePopover(panel, 430, Space3)
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("改写选中正文").Style(style.FontSize(TypeUISize), style.FontWeight(600), style.Grow(1))
				kit.TextAction("收起").OnClick(func() {
					c.setOpen(false)
				})
			})
			ui.Text(c.selected).Style(
				style.FontSize(TypeCaptionSize),
				style.LineHeight(TypeBodyLine),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				style.MaxLines(4),
			)
			ui.Textf("%d 字", utf8.RuneCountInString(c.selected)).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)

			ui.Text("改写要求").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.DynamicOn(func() uint64 {
				rev.Get()
				return c.promptRev
			}, func(uint64) {
				kit.TextArea(&c.instruction).Style(style.Height(70)).Placeholder("例如：更克制、更具体")
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				kit.TextAction("更简洁").OnClick(func() {
					c.appendPrompt("在不删信息的前提下压缩句子，去掉空泛修饰。")
				})
				kit.TextAction("更有画面感").OnClick(func() {
					c.appendPrompt("把抽象概括改成可感知的动作、声音和细节，不要堆形容词。")
				})
				kit.TextAction("只修病句").OnClick(func() {
					c.appendPrompt("只修语病、错别字和指代不清，尽量保留原句。")
				})
			})

			ui.Show(func() bool {
				rev.Get()
				return c.errText != ""
			}, func() {
				ui.Text(func() string {
					rev.Get()
					return c.errText
				}).Style(
					style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.Danger })),
					style.FontSize(TypeCaptionSize),
				)
			})
			ui.Show(func() bool {
				rev.Get()
				return c.task.Active()
			}, func() {
				ui.Text("正在改写…").Style(
					style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
					style.FontSize(TypeCaptionSize),
				)
			})
			ui.Show(func() bool {
				rev.Get()
				return c.result != ""
			}, func() {
				ui.Text("改写结果").Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				)
				ui.DynamicOn(func() string {
					rev.Get()
					return c.result
				}, func(string) {
					kit.TextArea(&c.result).Style(style.Height(130))
				})
			})

			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
				ui.Show(func() bool {
					rev.Get()
					return c.task.Active()
				}, func() {
					kit.TextAction("停止").OnClick(func() {
						c.stop()
						c.invalidate()
					})
				})
				ui.Show(func() bool {
					rev.Get()
					return !c.task.Active() && c.result == ""
				}, func() {
					kit.PrimaryButton("开始改写").OnClick(func() {
						c.start(s)
					})
				})
				ui.Show(func() bool {
					rev.Get()
					return !c.task.Active() && c.result != ""
				}, func() {
					kit.PrimaryButton("替换选区").OnClick(func() {
						c.apply(s)
					})
					kit.TextAction("重新生成").OnClick(func() {
						c.start(s)
					})
				})
				ui.Spacer().Style(style.Grow(1))
				kit.TextAction("取消").OnClick(func() {
					c.stop()
					c.setOpen(false)
				})
			})
		})
	})
}
