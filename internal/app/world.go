package app

import (
	"strings"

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
			ui.Text(c, "正在打开世界…").TextColor(c.Theme().TextMuted)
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
		// The masthead and its tabs are drawn in the content band, so they line up
		// with the fields below instead of running to the window's edges.
		ui.Column(c).FillWidth().Children(func() {
			ui.Column(c).Width(a.contentWidth(c)).AlignSelf(ui.Center).Children(func() {
				a.worldHeader(c, s, narrow, id)
			})
		})
		content := ui.Column(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Row(c).Grow(1).MinHeight(0).FillWidth().Width(a.contentWidth(c)).AlignSelf(ui.Center).
				AlignItems(ui.Stretch).Children(func() {
				a.worldSectionBody(c, s)
			})
		})
		if a.worldRefreshing {
			content.Disabled(true).DimDisabled(false)
		}
	})
}

// validWorldSection keeps a section name that no longer exists, as the corpus
// tab after its move to settings, from leaving the page on an untabbed default.
func validWorldSection(section string) bool {
	for _, candidate := range worldSections {
		if candidate == section {
			return true
		}
	}
	return false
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

// worldHeader is one layout for both widths. The sections are tabs rather than
// a dropdown: seven named destinations fit on a line and each is one click
// away, where a select hid the structure behind a press.
func (a *App) worldHeader(c *ui.Context, s *Session, narrow bool, id string) {
	p := deskPalette(c.Theme())
	// The horizontal inset is zero: the band itself is the content width, so the title,
	// the tabs and the fields below share one left edge.
	ui.Column(c).FillWidth().Padding(Space6, 0, 0, 0).Gap(Space2).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Gap(Space3).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, "世界").Font(a.uiFontFamily()).FontSize(pageTitleSize(c)).FontWeight(600).
					LineHeight(TypeTitleLine).LetterSpacing(-0.5).MaxLines(1)
				if !narrow && s.Project.Title != "" {
					ui.Text(c, s.Project.Title).FontSize(TypeSmallSize).TextColor(p.InkTertiary).MaxLines(1)
				}
			})
			if a.worldRefreshing {
				if quietButton(c, "停止").Clicked() {
					a.cancelWorldRefresh()
				}
			}
			if secondaryButton(c, "返回创作").Clicked() {
				s.SaveNow(a)
				a.goBack("/write/" + id)
			}
			if primaryButton(c, "保存").Disabled(a.worldRefreshing).Clicked() {
				s.SaveNow(a)
				a.Toast("世界书已保存")
			}
		})
		ui.Column(c).FillWidth().Children(func() {
			a.worldTabs(c, narrow)
			divider(c)
		})
		if a.worldRefreshing && a.worldRefresh != "" {
			ui.Text(c, a.worldRefresh).FontSize(TypeCaptionSize).LineHeight(TypeCaptionLine).
				TextColor(p.InkMuted).MaxLines(2)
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
	text = models.SingleLine(text)
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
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

// pageWidth is the room a routed page gets beside the rail. The rail is a
// Split, so the number follows the width the author dragged rather than the
// nominal 240 DIP constant; with the rail hidden the page owns the whole
// window.
func (a *App) pageWidth(c *ui.Context) float32 {
	width, _ := c.Size()
	if isNarrow(c) {
		return width - SidebarWidthNarrow
	}
	if a.railHidden {
		return width
	}
	return width - a.sidebarWidth
}

func (a *App) confirmDelete(message string, accept func()) {
	a.askConfirm("确认删除", message, true, accept)
}
