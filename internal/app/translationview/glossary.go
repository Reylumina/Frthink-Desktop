package translationview

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

const glossarySpecNote = "每侧最多 64 字，重复原文以第一条为准，每段最多命中 16 条"

func glossaryCard(p Props) {
	open := p.GlossaryOpen
	if open == nil {
		open = ui.NewSignal(false)
	}
	srcSig := p.GlossarySource
	if srcSig == nil {
		srcSig = ui.NewSignal("")
	}
	dstSig := p.GlossaryTarget
	if dstSig == nil {
		dstSig = ui.NewSignal("")
	}

	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space3, design.Space4)).Children(func() {
		label := fmt.Sprintf("词表 %d", len(p.Glossary))
		kit.Collapsible(label, open, func() {
			ui.Text(glossarySpecNote).Style(
				kit.TextTertiary(),
				style.FontSize(design.TypeCaptionSize),
				style.Width(style.Fill),
			)
			glossaryAddForm(p, srcSig, dstSig)
			if p.GlossaryError != "" {
				c := ui.Current()
				ui.Text(p.GlossaryError).Style(
					style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Danger })),
					style.FontSize(design.TypeCaptionSize),
					style.Width(style.Fill),
				)
			}
			glossaryEntryList(p)
		})
	})
}

func glossaryAddForm(p Props, srcSig, dstSig *ui.Signal[string]) {
	submit := func() {
		if p.OnAddGlossary == nil {
			return
		}
		source := srcSig.Peek()
		target := dstSig.Peek()
		if ok := p.OnAddGlossary(source, target); ok {
			srcSig.Set("")
			dstSig.Set("")
		}
	}

	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
	).Children(func() {
		glossaryInput(srcSig, "原文", "词表原文", submit)
		glossaryInput(dstSig, "译文", "词表译文", submit)
		addBtn := kit.SecondaryButton("添加").Disabled(p.Running)
		if !p.Running {
			addBtn.OnClick(submit)
		}
	})
}

func glossaryInput(sig *ui.Signal[string], placeholder, label string, onSubmit func()) ui.Element {
	field := ui.TextInput(sig).
		OnSubmit(onSubmit).
		Placeholder(placeholder).
		Label(label).
		Style(
			style.Height(design.ControlHeight),
			style.Padding(0, design.Space2),
			style.FontSize(design.TypeSmallSize),
			kit.TextInk(),
			style.Grow(1),
			style.MinWidth(0),
		)
	return kit.ApplyFieldSurface(field, design.RadiusTight)
}

func glossaryEntryList(p Props) {
	if len(p.Glossary) == 0 {
		ui.Text("暂无词表词条。").Style(
			kit.TextMuted(),
			style.FontSize(design.TypeCaptionSize),
		)
		return
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Gap(design.Space1),
	).Children(func() {
		for _, entry := range p.Glossary {
			glossaryEntryRow(p, entry)
		}
	})
}

func glossaryEntryRow(p Props, entry models.TranslationGlossaryEntry) {
	enabled := ui.NewSignal(entry.IsEnabled())
	id := entry.ID
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Padding(design.Space1, 0),
	).Children(func() {
		kit.CheckboxSignal(enabled, entry.Source+" 译为 "+entry.Target, func(on bool) {
			if p.OnToggleGlossary != nil {
				p.OnToggleGlossary(id, on)
			}
		})
		ui.Text(entry.Source+" → "+entry.Target).Style(
			style.FontSize(design.TypeSmallSize),
			kit.TextInk(),
			style.Grow(1),
			style.MinWidth(0),
			style.SingleLine(true),
		)
		removeBtn := kit.DangerAction("移除").Disabled(p.Running)
		if !p.Running && p.OnRemoveGlossary != nil {
			removeBtn.OnClick(func() {
				p.OnRemoveGlossary(id)
			})
		}
	})
}

// ValidateGlossaryInput checks a candidate entry before adding it to a book's
// glossary. It returns trimmed source/target text and an empty error string on
// success.
func ValidateGlossaryInput(existing []models.TranslationGlossaryEntry, rawSource, rawTarget string) (string, string, string) {
	source, errMsg := models.ValidateTranslationGlossaryTerm(rawSource, "请填写原文", "原文最多 64 个字符")
	if errMsg != "" {
		return "", "", errMsg
	}
	target, errMsg := models.ValidateTranslationGlossaryTerm(rawTarget, "请填写译名", "译名最多 64 个字符")
	if errMsg != "" {
		return "", "", errMsg
	}
	if slices.ContainsFunc(existing, func(entry models.TranslationGlossaryEntry) bool {
		return entry.Source == source
	}) {
		return "", "", "该原文已存在"
	}
	return source, target, ""
}
