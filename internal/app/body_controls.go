package app

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// bodyRangeValues defines the body-range slider choices. Zero means the whole
// manuscript; other entries are tail sizes in code points.
var bodyRangeValues = []int{
	0, 4_000, 8_000, 16_000, 32_000, 64_000, 128_000, 256_000, 500_000, 1_000_000,
}

func bodyCharacterCount(s *Session) int {
	if s == nil {
		return 0
	}
	if s.BodyWindow != nil {
		return s.BodyWindow.TotalCharacterCount
	}
	return s.Body.Len()
}

func bodyRangeIndex(p models.ProjectPayload) int {
	current := p.BodyPromptTailCodePoints
	if p.BodyPromptSendWhole {
		current = 0
	}
	best := 0
	bestDistance := int(^uint(0) >> 1)
	for i, value := range bodyRangeValues {
		distance := value - current
		if distance < 0 {
			distance = -distance
		}
		if distance < bestDistance {
			best, bestDistance = i, distance
		}
	}
	return best
}

func (c *writerController) thinkingStaticRow(shown models.ThinkingLevel) {
	ctx := ui.Current()
	thinking := shown != models.ThinkingOff
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2), style.Height(24)).Children(func() {
		ui.Text("思考").Style(
			style.FontSize(TypeMicroSize),
			style.Width(28),
			kit.TextMuted(),
		)
		ui.Spacer().Style(style.Grow(1))
		weight := 400
		if thinking {
			weight = 500
		}
		ui.Text(shown.DisplayName()).Style(
			style.FontSize(TypeMicroSize),
			style.FontWeight(style.Weight(weight)),
			style.TextAlign(style.End),
			kit.DeskStyle(ctx, func(p palette) style.Attr {
				color := p.InkMuted
				if thinking {
					color = p.Ink
				}
				return style.TextColor(color)
			}),
		)
	})
}

func (c *writerController) thinkingSliderRow(provider *models.ProviderSetting, levels []models.ThinkingLevel, index int) {
	ctx := ui.Current()
	a := c.app
	offIndex := slices.Index(levels, models.ThinkingOff)
	sig := ui.NewSignal(float64(index))
	levelAt := func() int { return thinkingLevelIndex(sig.Get(), len(levels)) }
	levelPeek := func() int { return thinkingLevelIndex(sig.Peek(), len(levels)) }
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
		ui.Text("思考").Style(
			style.FontSize(TypeMicroSize),
			style.Width(28),
			kit.TextMuted(),
		)
		kit.SliderSignal(sig, kit.SliderOptions{
			Lo: 0, Hi: float64(len(levels) - 1), Step: 1, Height: 24, TrackHeight: 4, Ticks: true,
		}, func() {
			next := levelPeek()
			if next == index {
				return
			}
			chosen := levels[next]
			provider.ThinkingLevel = &chosen
			a.scheduleSettingsSave()
			c.bumpComposerPill()
		}).Style(style.Grow(1)).Label("思考")
		ui.Text(func() string {
			return levels[levelAt()].DisplayName()
		}).Style(
			style.FontSize(TypeMicroSize),
			style.FontWeight(func() style.Weight {
				if levelAt() != offIndex {
					return style.Weight(500)
				}
				return style.Weight(400)
			}),
			style.TextColor(func() style.Color {
				p := deskPalette(ctx.Theme())
				if levelAt() != offIndex {
					return p.Ink
				}
				return p.InkMuted
			}),
			style.Width(52),
			style.TextAlign(style.End),
		)
	})
}

func thinkingLevelIndex(value float64, count int) int {
	return min(max(int(value+0.5), 0), count-1)
}

func compactChars(count int) string {
	switch {
	case count >= 1_000_000 && count%1_000_000 == 0:
		return fmt.Sprintf("%dM 字", count/1_000_000)
	case count >= 1_000 && count%1_000 == 0:
		return fmt.Sprintf("%dK 字", count/1_000)
	default:
		return fmt.Sprintf("%s 字", textutil.FormatCount(count))
	}
}

func bodyRangeLabel(s *Session) string {
	size := bodyCharacterCount(s)
	if s.Payload.BodyPromptStartCodePoint != nil && s.Payload.BodyPromptEndCodePoint != nil &&
		*s.Payload.BodyPromptStartCodePoint >= 0 && *s.Payload.BodyPromptStartCodePoint < *s.Payload.BodyPromptEndCodePoint {
		start := *s.Payload.BodyPromptStartCodePoint + 1
		end := *s.Payload.BodyPromptEndCodePoint
		if size > 0 && end > size {
			end = size
		}
		return fmt.Sprintf("正文第 %d–%d 字", start, end)
	}
	if s.Payload.BodyPromptSendWhole {
		return fmt.Sprintf("全文（%s 字）", textutil.FormatCount(size))
	}
	return fmt.Sprintf("末尾 %s / 正文 %s 字",
		compactChars(s.Payload.BodyPromptTailCodePoints), textutil.FormatCount(size))
}

func continuationAnchorLabel(s *Session) string {
	anchor := s.Payload.ContinuationAnchor
	if anchor == nil {
		return "未设置"
	}
	total := s.manuscriptOffset() + s.windowUTF16()
	if *anchor >= total {
		return "正文末尾"
	}
	return fmt.Sprintf("第 %s 字处", textutil.FormatCount(*anchor))
}

func (c *writerController) bodyMenuPanel(s *Session, panel ui.Element) {
	panel = kit.StylePopover(panel, 252, Space3)
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(func() {
			c.bodyMenuHeader()
			c.bodyRangeControls(s)
			kit.HairlineRule()
			c.continuationAnchorControls(s)
			c.bodyFileActions(s)
		})
	})
}

func (c *writerController) bodyMenuHeader() {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("正文").Style(style.FontSize(TypeSmallSize), style.FontWeight(600), style.Grow(1))
		kit.TextAction("收起").OnClick(func() {
			writeSignal(c.app, c.bodyMenuOpen, false)
		})
	})
}

func (c *writerController) bodyRangeControls(s *Session) {
	ctx := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
		bodyIdxSig := ui.NewSignal(float64(bodyRangeIndex(s.Payload)))
		ui.Row().Style(style.Width(style.Fill)).Children(func() {
			ui.Text("发送范围").Style(
				style.FontSize(TypeMicroSize),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				style.Grow(1),
			)
			ui.Text(func() string {
				c.writerControlsRev.Get()
				bodyIdxSig.Get()
				return bodyRangeLabel(s)
			}).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		settingsview.NotchSliderSignal(bodyIdxSig, 0, float64(len(bodyRangeValues)-1), 1, func() {
			c.applyBodyRange(s, int(bodyIdxSig.Peek()+0.5))
		})
		ui.Row().Style(style.Width(style.Fill)).Children(func() {
			ui.Text("发全文").Style(
				style.FontSize(TypeMicroSize),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				style.Grow(1),
			)
			ui.Text("末尾 1M 字").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		c.customBodyRangeControls(s, bodyIdxSig)
	})
}

func (c *writerController) customBodyRangeControls(s *Session, bodyIdxSig *ui.Signal[float64]) {
	a := c.app
	tailVal := strconv.Itoa(s.Payload.BodyPromptTailCodePoints)
	if s.Payload.BodyPromptTailCodePoints <= 0 {
		tailVal = strconv.Itoa(models.DefaultBodyPromptTailCodePoints)
	}
	tailSig := ui.NewSignal(tailVal)
	startVal, endVal := "", ""
	if s.Payload.BodyPromptStartCodePoint != nil {
		startVal = strconv.Itoa(*s.Payload.BodyPromptStartCodePoint + 1)
	}
	if s.Payload.BodyPromptEndCodePoint != nil {
		endVal = strconv.Itoa(*s.Payload.BodyPromptEndCodePoint)
	}
	startSig := ui.NewSignal(startVal)
	endSig := ui.NewSignal(endVal)

	ui.Row().Style(style.Width(style.Fill), style.Gap(Space1), style.Align(style.Center)).Children(func() {
		ui.TextInput(tailSig).Placeholder("1–1000000").Style(style.Grow(1), style.FontSize(TypeCaptionSize))
		kit.TextAction("应用").OnClick(func() {
			n, err := strconv.Atoi(strings.TrimSpace(tailSig.Peek()))
			if err != nil || n < 1 || n > 1_000_000 {
				a.Error("请输入 1–1,000,000 之间的字数")
				return
			}
			s.Payload.BodyPromptSendWhole = false
			s.Payload.BodyPromptTailCodePoints = n
			s.Payload.BodyPromptStartCodePoint = nil
			s.Payload.BodyPromptEndCodePoint = nil
			bodyIdxSig.Set(float64(bodyRangeIndex(s.Payload)))
			startSig.Set("")
			endSig.Set("")
			s.scheduleSave(a)
			bumpRevSignal(a, &c.writerControlsRev)
			a.Toast(fmt.Sprintf("已设为末尾 %s", compactChars(n)))
		})
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space1), style.Align(style.Center)).Children(func() {
		ui.TextInput(startSig).Placeholder("起始字").Style(style.Grow(1), style.FontSize(TypeCaptionSize))
		ui.TextInput(endSig).Placeholder("结束字").Style(style.Grow(1), style.FontSize(TypeCaptionSize))
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		kit.TextAction("应用区间").OnClick(func() {
			rawStart := strings.TrimSpace(startSig.Peek())
			rawEnd := strings.TrimSpace(endSig.Peek())
			start1, err1 := strconv.Atoi(rawStart)
			end1, err2 := strconv.Atoi(rawEnd)
			if err1 != nil || err2 != nil || start1 < 1 || end1 < start1 {
				a.Error("请输入有效的起始字和结束字（起始 >= 1 且结束 >= 起始）")
				return
			}
			start0 := start1 - 1
			s.Payload.BodyPromptSendWhole = false
			s.Payload.BodyPromptStartCodePoint = &start0
			s.Payload.BodyPromptEndCodePoint = &end1
			s.scheduleSave(a)
			bumpRevSignal(a, &c.writerControlsRev)
			a.Toast(fmt.Sprintf("已设为正文第 %d–%d 字", start1, end1))
		})
		kit.TextAction("清除区间").OnClick(func() {
			s.Payload.BodyPromptStartCodePoint = nil
			s.Payload.BodyPromptEndCodePoint = nil
			startSig.Set("")
			endSig.Set("")
			s.scheduleSave(a)
			bumpRevSignal(a, &c.writerControlsRev)
			a.Toast("已清除自定义区间")
		})
	})
}

func (c *writerController) continuationAnchorControls(s *Session) {
	a := c.app
	ui.Dynamic(func() {
		c.writerControlsRev.Get()
		ctx := ui.Current()
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			ui.Row().Style(style.Width(style.Fill)).Children(func() {
				ui.Text("续写锚点").Style(
					style.FontSize(TypeMicroSize),
					style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
					style.Grow(1),
				)
				ui.Text(continuationAnchorLabel(s)).Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				)
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				kit.TextAction("设为光标处").OnClick(func() {
					c.setContinuationAnchor(s)
				})
				if s.Payload.ContinuationAnchor != nil {
					kit.TextAction("跳到锚点").OnClick(func() {
						c.jumpToContinuationAnchor(s)
					})
				}
				kit.TextAction("取消锚点").Disabled(s.Payload.ContinuationAnchor == nil).OnClick(func() {
					s.Payload.ContinuationAnchor = nil
					s.Payload.ContinuationAnchorPrefixHash = ""
					s.scheduleSave(a)
					bumpRevSignal(a, &c.writerControlsRev)
					a.Toast("已取消续写锚点")
				})
			})
		})
	})
}

func (c *writerController) bodyFileActions(s *Session) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		kit.TextAction("导入正文…").OnClick(func() {
			writeSignal(c.app, c.bodyMenuOpen, false)
			c.importManuscript(s)
		})
		kit.TextAction("导出正文…").OnClick(func() {
			writeSignal(c.app, c.bodyMenuOpen, false)
			c.exportManuscript(s)
		})
	})
}

// applyBodyRange updates the payload and queues a save without rebuilding the
// page, so a slider drag never tears down the control under the pointer.
func (c *writerController) applyBodyRange(s *Session, index int) {
	a := c.app
	if index < 0 {
		index = 0
	}
	if index >= len(bodyRangeValues) {
		index = len(bodyRangeValues) - 1
	}
	value := bodyRangeValues[index]
	s.Payload.BodyPromptSendWhole = value == 0
	s.Payload.BodyPromptStartCodePoint = nil
	s.Payload.BodyPromptEndCodePoint = nil
	if value > 0 {
		s.Payload.BodyPromptTailCodePoints = value
	}
	s.scheduleSave(a)
}

func (c *writerController) setContinuationAnchor(s *Session) {
	a := c.app
	offset := s.manuscriptOffset() + s.Body.UTF16Prefix(s.Body.Cursor())
	total := s.manuscriptOffset() + s.Body.UTF16Len()
	offset = min(offset, total)
	s.Payload.ContinuationAnchor = &offset
	s.Payload.ContinuationAnchorPrefixHash = computeAnchorPrefixHash(a.ws, s)
	s.scheduleSave(a)
	bumpRevSignal(a, &c.writerControlsRev)
	if offset >= total {
		a.Toast("续写锚点已设在正文末尾")
		return
	}
	a.Toast(fmt.Sprintf("续写锚点已设在第 %s 字处", textutil.FormatCount(offset)))
}

func (c *writerController) jumpToContinuationAnchor(s *Session) {
	a := c.app
	if s == nil || s.Payload.ContinuationAnchor == nil {
		return
	}
	anchor := *s.Payload.ContinuationAnchor
	writeSignal(a, c.bodyMenuOpen, false)
	s.navigateManuscriptToLocation(a, anchor)
	if !c.focusMode.Peek() && !c.manuscriptPreviewVisible() {
		if !isNarrow() && a.pageWidth() >= 900 {
			c.writerLayout.sidebarMode.Set(writerSidebarOpen)
		} else {
			a.pushPage(routeManuscript(s.Project.ID))
		}
	}
}

func computeAnchorPrefixHash(ws *workspace.Service, s *Session) string {
	prefix := s.Body.String()
	cursor := s.Body.Cursor()
	if cursor <= 0 {
		prefix = ""
	} else {
		prefix = textutil.HeadRunes(prefix, cursor)
	}
	if s.manuscriptOffset() == 0 {
		return workspace.AnchorPrefixHash(prefix)
	}
	if s.BodyWindow != nil && ws != nil {
		if head, err := ws.LoadBodyRange(s.Project.ID, 0, s.BodyWindow.StartPage); err == nil {
			return workspace.AnchorPrefixHash(head + prefix)
		}
	}
	return ""
}

// importManuscript replaces the whole book body with a plain-text file. It
// resets the paged body window so every old page is rewritten or removed.
func (c *writerController) importManuscript(s *Session) {
	a := c.app
	a.fileDialog.showOpenFile("导入正文", []string{"txt", "md", "markdown"}, func(path string) {
		c.applyManuscriptFile(s, path)
	})
}

// applyManuscriptFile reads, decodes and normalizes the chosen file off the UI
// thread: a 12 MB text file costs far more than a frame, and the picker closes
// right before this runs.
func (c *writerController) applyManuscriptFile(s *Session, path string) {
	a := c.app
	go func() {
		text, err := readManuscriptFile(path)
		a.runOnUI(func() {
			if a.session != s {
				return
			}
			if err != nil {
				a.Error(err.Error())
				return
			}
			c.applyManuscript(s, text)
		})
	}()
}

// applyManuscript is the UI-thread half of the import: it replaces the body, clears the
// offsets that pointed into the old text and saves.
func (c *writerController) applyManuscript(s *Session, text string) {
	a := c.app
	text = models.NormalizeBody(text).Text
	s.BodyWindow = nil
	s.Body.Set(text)
	s.manuscript = manuscriptPosition{}
	s.revealManuscript(manuscriptPoint{offset: s.Body.Len(), align: style.End})
	s.Payload.ContinuationAnchor = nil
	s.Payload.ContinuationAnchorPrefixHash = ""
	s.Payload.SceneBoundaryOffset = nil
	s.Payload.NarrativeSyncOffset = 0
	s.Payload.LastBodyAppendUndo = nil
	s.Payload.LastBodyAppendRedo = nil
	s.Payload.Manuscript = s.Body.String()
	s.Payload.Chapters = models.ScanChapters(s.Payload.Manuscript)
	s.SaveNow(a)
	a.Toast(fmt.Sprintf("已导入正文，共 %s 字", textutil.FormatCount(bodyCharacterCount(s))))
}

// readManuscriptFile is the blocking half of the import: stat, size guard, read
// and decode, so the UI thread only receives the normalized text.
func readManuscriptFile(path string) (string, error) {
	data, err := readFileWithin(path, maxManuscriptBytes, "正文文件")
	if err != nil {
		return "", err
	}
	text, err := models.DecodeTextFile(data)
	if err != nil {
		return "", fmt.Errorf("读取文件失败：%w", err)
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("这个文件没有正文内容。")
	}
	return models.NormalizeBody(text).Text, nil
}

// exportManuscript writes the joined body, including unchanged prefix pages,
// as a UTF-8 plain-text file. The prefix comes from disk, so it is read on a
// goroutine; the manuscript window is captured first, on the UI thread that owns it.
func (c *writerController) exportManuscript(s *Session) {
	a := c.app
	s.SaveNow(a)
	if s.BodyError != "" || s.BodyWriteError != "" {
		a.Error("正文读取异常，未导出")
		return
	}
	ws := a.ws
	projectID := s.Project.ID
	editorText := s.Body.String()
	startPage := 0
	if s.BodyWindow != nil {
		startPage = s.BodyWindow.StartPage
	}
	a.Toast("正在导出正文…")
	go func() {
		text, err := readManuscriptText(ws, projectID, startPage, editorText)
		if err == nil {
			text = stripMarkdownForTXT(text)
		}
		a.runOnUI(func() {
			if err != nil {
				a.Error("读取正文失败：" + err.Error())
				return
			}
			if strings.TrimSpace(text) == "" {
				a.Error("当前作品暂无可导出的正文。")
				return
			}
			a.fileDialog.showSaveFile("导出正文", projectExportName(s.Project.Title, "txt"), []string{"txt"}, func(path string) {
				c.writeManuscriptExport(path, text)
			})
		})
	}()
}

func (c *writerController) writeManuscriptExport(path, text string) {
	a := c.app
	ws := a.ws
	go func() {
		err := ws.WriteFileAtomic(path, func(w io.Writer) error {
			_, err := io.WriteString(w, text)
			return err
		})
		a.runOnUI(func() {
			if err != nil {
				a.Error("写入正文失败：" + err.Error())
				return
			}
			a.Toast("已导出正文")
		})
	}()
}

// readManuscriptText joins the pages before the loaded window with the text the
// document holds. It reads the store only, so an export can run it off the UI thread.
func readManuscriptText(ws *workspace.Service, projectID string, startPage int, editorText string) (string, error) {
	if startPage <= 0 {
		return editorText, nil
	}
	prefix, err := ws.LoadBodyRange(projectID, 0, startPage)
	if err != nil {
		return "", err
	}
	return models.NormalizeBody(prefix + editorText).Text, nil
}
