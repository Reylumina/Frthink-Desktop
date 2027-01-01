package app

import (
	"frthink/internal/app/readerview"
	"frthink/internal/core/models"
)

// BodyTypography is the one typography source for prose surfaces: the reader,
// manuscript editor/preview, user bubbles, assistant replies and the appearance
// preview. Only the reader and manuscript editor/preview add the first-line indent.
func (s *settingsService) BodyTypography() readerview.Typography {
	typography := readerview.Typography{
		Font:         s.settings.ReaderFont,
		FontFamily:   fontFamilyFor(s.settings.ReaderFont),
		FontSize:     s.settings.EffectiveReaderFontSize(),
		LineHeight:   s.settings.EffectiveReaderLineHeight(),
		ParagraphGap: s.settings.EffectiveReaderParagraphGap(),
	}
	if typography.FontSize <= 0 {
		typography.FontSize = models.DefaultBodyFontSize
	}
	if typography.LineHeight <= 0 {
		typography.LineHeight = models.DefaultReaderLineHeight
	}
	if typography.ParagraphGap < 0 {
		typography.ParagraphGap = 0
	}
	return typography
}
