package app

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

var worldSections = []string{"概览", "世界书", "人物卡", "事件卡", "模板与规则"}

// worldPage edits the book's world book: setting, characters, events,
// worldbook entries and style rules.
func (a *App) worldPage(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开世界…").TextColor(deskPalette(c.Theme()).InkMuted)
		})
		return
	}
	if !validWorldSection(a.worldSection) {
		a.worldSection = worldSections[0]
	}
	narrow := isNarrow(c) || a.pageWidth(c) < 760
	// The whole page inherits paper from the folio sheet, like 创作 and 阅读, so the
	// three desks read as one product without square corners bleeding over the sheet.
	ui.Column(c).Fill().Children(func() {
		a.worldHeader(c, s, narrow, id)
		a.worldSubHeader(c, narrow)
		content := ui.Column(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Row(c).Grow(1).MinHeight(0).FillWidth().Width(a.contentWidth(c)).AlignSelf(ui.Center).
				AlignItems(ui.Stretch).Children(func() {
				a.worldSectionBody(c, s)
			})
		})
		if a.worldTask.active() {
			content.Disabled(true).DimDisabled(false)
		}
	})
}

// validWorldSection keeps a section name that no longer exists, as the corpus
// tab after its move to settings, from leaving the page on an untabbed default.
func validWorldSection(section string) bool {
	return slices.Contains(worldSections, section)
}

// worldSectionBody renders the section the tabs chose with a keyed spring swap.
func (a *App) worldSectionBody(c *ui.Context, s *Session) {
	ui.Column(c).Key("world-tab:" + a.worldSection).Grow(1).FillHeight().MinHeight(0).
		Transition(motionTabSwap).Children(func() {
		switch a.worldSection {
		case "人物卡":
			a.worldCharacters(c, s)
		case "事件卡":
			a.worldEvents(c, s)
		case "世界书":
			a.worldEntries(c, s)
		case "模板与规则":
			a.worldStyle(c, s)
		default:
			a.worldSetting(c, s)
		}
	})
}

func (a *App) worldHeader(c *ui.Context, s *Session, narrow bool, id string) {
	meta := ""
	if !narrow {
		meta = s.Project.Title
	}
	// The title bar and the section tabs form one header group; the hairline
	// sits under the tab strip instead of between the two rows.
	workbenchBarRow(c, func() {
		a.workbenchHeading(c, "世界", meta)
		workbenchActions(c, func() {
			if a.worldTask.active() {
				if quietButton(c, "停止").Clicked() {
					a.cancelWorldRefresh()
				}
			}
			if quietButton(c, "返回创作").Clicked() {
				s.SaveNow(a)
				a.goBack("/write/" + id)
			}
			if primaryButtonHeight(c, "保存", ControlHeight).Disabled(a.worldTask.active()).Clicked() {
				s.SaveNow(a)
				a.Toast("世界书已保存")
			}
		})
	})
}

// worldSubHeader holds the section tabs and refresh status in the same centered
// band as the page content, below the full-width workbench header.
func (a *App) worldSubHeader(c *ui.Context, narrow bool) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(Space2, Space6, 0, Space6).Children(func() {
			a.worldTabs(c, narrow)
		})
		divider(c)
		if a.worldTask.active() {
			ui.Column(c).FillWidth().Padding(Space2, Space6, 0, Space6).Gap(Space1).Children(func() {
				if a.worldRefresh != "" {
					ui.Text(c, a.worldRefresh).FontSize(TypeCaptionSize).LineHeight(TypeCaptionLine).
						TextColor(p.InkMuted).MaxLines(2)
				}
				skeletonBar(c).Width(240)
			})
		}
	})
}

func (a *App) worldTabs(c *ui.Context, narrow bool) {
	size := TypeUISize
	if narrow {
		size = TypeSmallSize
	}
	ui.Row(c).FillWidth().Gap(Space5).AlignItems(ui.Center).Wrap().Children(func() {
		for _, section := range worldSections {
			active := section == a.worldSection
			tab := underlineTab(c, section, active, size, ControlHeight, Space1)
			if tab.Clicked() && !active {
				a.worldSection = section
				a.Invalidate()
			}
		}
	})
}

func (a *App) clampIndex(index *int, length int) {
	if *index < 0 || *index >= length {
		*index = 0
	}
}

func (a *App) syncWorldKeys(entry models.WorldbookEntry) {
	a.worldKeysFor = entry.ID
	a.worldKeysDraft = strings.Join(entry.Keys, "，")
}

func splitKeys(text string) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n'
	})
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func preview(text string, limit int) string {
	if limit < 0 {
		limit = 0
	}
	if !strings.ContainsAny(text, "\r\n") {
		count := 0
		for offset := 0; offset < len(text); {
			if count == limit {
				return text[:offset] + "…"
			}
			_, size := utf8.DecodeRuneInString(text[offset:])
			if size == 0 {
				break
			}
			offset += size
			count++
		}
		return text
	}
	var b strings.Builder
	b.Grow(min(len(text), limit*3+3))
	runes := 0
	truncated := false
	writePart := func(part string) bool {
		for offset := 0; offset < len(part); {
			if runes >= limit {
				truncated = true
				return false
			}
			r, size := utf8.DecodeRuneInString(part[offset:])
			if size == 0 {
				break
			}
			b.WriteRune(r)
			offset += size
			runes++
		}
		return true
	}
	first := true
	start := 0
	for i := 0; i <= len(text); i++ {
		if i < len(text) && text[i] != '\r' && text[i] != '\n' {
			continue
		}
		part := strings.TrimSpace(text[start:i])
		start = i + 1
		if part == "" {
			continue
		}
		if !first && !writePart("；") {
			break
		}
		first = false
		if !writePart(part) {
			break
		}
	}
	if truncated {
		b.WriteString("…")
	}
	return b.String()
}

func (a *App) indexWidth(c *ui.Context) float32 {
	if isNarrow(c) {
		return 160
	}
	return 270
}

// detailWidth is the room the detail pane gets beside the index. It is measured
// from the content band the world page draws in, not from the window: the band is
// capped, so a wider window must not widen the fields past it.
func (a *App) detailWidth(c *ui.Context) float32 {
	value := a.contentWidth(c) - a.indexWidth(c) - Space5
	if value < 220 {
		value = 220
	}
	if value > 820 {
		value = 820
	}
	return value
}

func (a *App) contentWidth(c *ui.Context) float32 {
	value := a.pageWidth(c) - 48
	if value > 1120 {
		value = 1120
	}
	if value < 240 {
		value = 240
	}
	return value
}

// pageWidth is the room a routed page gets beside the rail. The rail has one
// fixed width; with it hidden the page owns the whole window.
func (a *App) pageWidth(c *ui.Context) float32 {
	width, _ := c.Size()
	if isNarrow(c) {
		return width - SidebarWidthNarrow
	}
	if a.railHidden {
		return width
	}
	return width - SidebarWidthWide
}

func (a *App) confirmDelete(message string, accept func()) {
	a.askConfirm("确认删除", message, true, accept)
}
