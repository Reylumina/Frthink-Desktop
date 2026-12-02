package app

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// bodyRangeValues mirrors the iOS body-range slider. Zero means the whole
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
	return utf8.RuneCountInString(s.Editor.String())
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

func compactChars(count int) string {
	switch {
	case count >= 1_000_000 && count%1_000_000 == 0:
		return fmt.Sprintf("%dM 字", count/1_000_000)
	case count >= 1_000 && count%1_000 == 0:
		return fmt.Sprintf("%dK 字", count/1_000)
	default:
		return fmt.Sprintf("%s 字", formatCount(count))
	}
}

func bodyRangeLabel(s *Session) string {
	size := bodyCharacterCount(s)
	if s.Payload.BodyPromptSendWhole {
		return fmt.Sprintf("全文（%s 字）", formatCount(size))
	}
	return fmt.Sprintf("末尾 %s / 正文 %s 字",
		compactChars(s.Payload.BodyPromptTailCodePoints), formatCount(size))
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
	return fmt.Sprintf("第 %s 字处", formatCount(*anchor))
}

func sceneBoundaryLabel(s *Session) string {
	boundary := s.Payload.SceneBoundaryOffset
	if boundary == nil || *boundary <= 0 {
		return "不限"
	}
	return fmt.Sprintf("第 %s 字起", formatCount(*boundary))
}

func (a *App) setSceneBoundary(s *Session, atEnd bool) {
	body := s.Editor.String()
	var offset int
	if atEnd {
		offset = s.manuscriptOffset() + utf16Length(body)
	} else {
		cursor := s.EditorState.Cursor()
		if cursor < 0 {
			cursor = 0
		}
		if cursor > len(body) {
			cursor = len(body)
		}
		offset = s.manuscriptOffset() + utf16Length(body[:cursor])
	}
	if offset <= 0 {
		s.Payload.SceneBoundaryOffset = nil
	} else {
		s.Payload.SceneBoundaryOffset = &offset
	}
	s.scheduleSave(a)
	if offset <= 0 {
		a.Toast("已取消换场起点")
		return
	}
	a.Toast(fmt.Sprintf("换场起点已设在第 %s 字", formatCount(offset)))
}

func (a *App) bodyMenuPanel(c *ui.Context, s *Session, panel ui.Element) {
	p := deskPalette(c.Theme())
	panel = stylePopover(c, panel, 252, Space3)
	panel.Children(func() {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "正文").FontSize(TypeSmallSize).FontWeight(600).Grow(1)
				if textAction(c, "收起").Clicked() {
					a.bodyMenuOpen = false
				}
			})

			ui.Column(c).FillWidth().Gap(Space1).Children(func() {
				ui.Row(c).FillWidth().Children(func() {
					ui.Text(c, "发送范围").FontSize(TypeMicroSize).TextColor(p.InkMuted).Grow(1)
					ui.Text(c, bodyRangeLabel(s)).FontSize(TypeCaptionSize).TextColor(p.InkMuted)
				})
				index := float64(bodyRangeIndex(s.Payload))
				notchSlider(c, &index, 0, float64(len(bodyRangeValues)-1), 1)
				if next := int(index + 0.5); next != bodyRangeIndex(s.Payload) {
					a.setBodyRange(s, next)
				}
				ui.Row(c).FillWidth().Children(func() {
					ui.Text(c, "发全文").FontSize(TypeMicroSize).TextColor(p.InkMuted).Grow(1)
					ui.Text(c, "末尾 1M 字").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
				})
			})

			divider(c)

			ui.Column(c).FillWidth().Gap(Space2).Children(func() {
				ui.Row(c).FillWidth().Children(func() {
					ui.Text(c, "续写锚点").FontSize(TypeMicroSize).TextColor(p.InkMuted).Grow(1)
					ui.Text(c, continuationAnchorLabel(s)).FontSize(TypeCaptionSize).TextColor(p.InkMuted)
				})
				ui.Row(c).FillWidth().Gap(Space2).Children(func() {
					if textAction(c, "设为光标处").Clicked() {
						a.setContinuationAnchor(s)
					}
					if textAction(c, "取消锚点").Disabled(s.Payload.ContinuationAnchor == nil).Clicked() {
						s.Payload.ContinuationAnchor = nil
						s.scheduleSave(a)
						a.Toast("已取消续写锚点")
					}
				})
			})

			divider(c)

			ui.Column(c).FillWidth().Gap(Space2).Children(func() {
				ui.Row(c).FillWidth().Children(func() {
					ui.Text(c, "换场起点").FontSize(TypeMicroSize).TextColor(p.InkMuted).Grow(1)
					ui.Text(c, sceneBoundaryLabel(s)).FontSize(TypeCaptionSize).TextColor(p.InkMuted)
				})
				ui.Row(c).FillWidth().Gap(Space2).Children(func() {
					if textAction(c, "设为文末").Clicked() {
						a.setSceneBoundary(s, true)
					}
					if textAction(c, "从光标起").Clicked() {
						a.setSceneBoundary(s, false)
					}
					if textAction(c, "取消换场").Disabled(s.Payload.SceneBoundaryOffset == nil).Clicked() {
						s.Payload.SceneBoundaryOffset = nil
						s.scheduleSave(a)
						a.Toast("已取消换场起点")
					}
				})
			})

			divider(c)

			ui.Row(c).FillWidth().Gap(Space2).Children(func() {
				if textAction(c, "导入正文…").Clicked() {
					a.bodyMenuOpen = false
					a.importManuscript(s)
				}
				if textAction(c, "导出正文…").Clicked() {
					a.bodyMenuOpen = false
					a.exportManuscript(s)
				}
			})
		})
	})
}

func (a *App) setBodyRange(s *Session, index int) {
	if index < 0 {
		index = 0
	}
	if index >= len(bodyRangeValues) {
		index = len(bodyRangeValues) - 1
	}
	value := bodyRangeValues[index]
	s.Payload.BodyPromptSendWhole = value == 0
	if value > 0 {
		s.Payload.BodyPromptTailCodePoints = value
	}
	s.scheduleSave(a)
}

func (a *App) setContinuationAnchor(s *Session) {
	text := s.Editor.String()
	cursor := s.EditorState.Cursor()
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(text) {
		cursor = len(text)
	}
	offset := s.manuscriptOffset() + utf16Length(text[:cursor])
	total := s.manuscriptOffset() + utf16Length(text)
	if offset > total {
		offset = total
	}
	s.Payload.ContinuationAnchor = &offset
	s.scheduleSave(a)
	if offset >= total {
		a.Toast("续写锚点已设在正文末尾")
		return
	}
	a.Toast(fmt.Sprintf("续写锚点已设在第 %s 字处", formatCount(offset)))
}

// importManuscript replaces the whole book body with a plain-text file. It
// resets the paged body window so every old page is rewritten or removed.
func (a *App) importManuscript(s *Session) {
	a.showOpenFile("导入正文", []string{"txt", "md", "markdown"}, func(path string) {
		a.applyManuscriptFile(s, path)
	})
}

// applyManuscriptFile reads the chosen file off the UI thread: a 12 MB text file, its
// decode and the chapter scan cost far more than a frame, and the picker closes right
// before this runs, so doing the work here froze the window the author just used.
func (a *App) applyManuscriptFile(s *Session, path string) {
	go func() {
		text, chapters, err := readManuscriptFile(path)
		a.runOnUI(func() {
			if a.session != s {
				return
			}
			if err != nil {
				a.Error(err.Error())
				return
			}
			a.applyManuscript(s, text, chapters)
		})
	}()
}

// applyManuscript is the UI-thread half of the import: it replaces the body, clears the
// offsets that pointed into the old text and saves.
func (a *App) applyManuscript(s *Session, text string, chapters []models.Chapter) {
	s.BodyWindow = nil
	s.Editor.Set(text)
	s.Payload.ContinuationAnchor = nil
	s.Payload.SceneBoundaryOffset = nil
	s.Payload.NarrativeSyncOffset = 0
	s.Payload.LastBodyAppendUndo = nil
	s.Payload.LastBodyAppendRedo = nil
	s.Payload.Manuscript = text
	s.Payload.Chapters = chapters
	s.SaveNow(a)
	a.Toast(fmt.Sprintf("已导入正文，共 %s 字", formatCount(bodyCharacterCount(s))))
}

// readManuscriptFile is the blocking half of the import: stat, size guard, read,
// decode and the chapter scan, so the UI thread only receives the result.
func readManuscriptFile(path string) (string, []models.Chapter, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", nil, fmt.Errorf("读取文件信息失败：%w", err)
	}
	const maxBytes = 12 * 1024 * 1024
	if info.Size() > maxBytes {
		return "", nil, fmt.Errorf("正文文件过大（超过 12 MB）")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", nil, fmt.Errorf("读取文件失败：%w", err)
	}
	text, err := models.DecodeTextFile(data)
	if err != nil {
		return "", nil, fmt.Errorf("读取文件失败：%w", err)
	}
	if strings.TrimSpace(text) == "" {
		return "", nil, fmt.Errorf("这个文件没有正文内容。")
	}
	return text, models.ScanChapters(text), nil
}

// exportManuscript writes the joined body, including unchanged prefix pages,
// as a UTF-8 plain-text file. The prefix comes from disk, so it is read on a
// goroutine; the editor's window is captured first, on the UI thread that owns it.
func (a *App) exportManuscript(s *Session) {
	s.SaveNow(a)
	if s.BodyError != "" || s.BodyWriteError != "" {
		a.Error("正文读取异常，未导出")
		return
	}
	st := a.store
	projectID := s.Project.ID
	editorText := s.Editor.String()
	startPage := 0
	if s.BodyWindow != nil {
		startPage = s.BodyWindow.StartPage
	}
	a.Toast("正在导出正文…")
	go func() {
		text, err := readManuscriptText(st, projectID, startPage, editorText)
		a.runOnUI(func() {
			if err != nil {
				a.Error("读取正文失败：" + err.Error())
				return
			}
			if strings.TrimSpace(text) == "" {
				a.Error("当前作品暂无可导出的正文。")
				return
			}
			a.showSaveFile("导出正文", safeFileName(s.Project.Title)+".txt", []string{"txt"}, func(path string) {
				go func() {
					err := os.WriteFile(path, []byte(text), 0o644)
					a.runOnUI(func() {
						if err != nil {
							a.Error("写入正文失败：" + err.Error())
							return
						}
						a.Toast("已导出正文")
					})
				}()
			})
		})
	}()
}

// readManuscriptText joins the pages before the editor's window with the text the
// editor holds. It reads the store only, so an export can run it off the UI thread.
func readManuscriptText(st *store.Store, projectID string, startPage int, editorText string) (string, error) {
	if startPage <= 0 {
		return editorText, nil
	}
	prefix, err := st.LoadBodyRange(projectID, 0, startPage)
	if err != nil {
		return "", err
	}
	return prefix + editorText, nil
}
