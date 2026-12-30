package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestBodyTypographySharedAcrossProseSurfaces(t *testing.T) {
	a := newTestApp(t)
	a.settings.ReaderDisplayFontSize = 16
	a.settings.ReaderDisplayLineHeight = 1.8
	a.settings.ReaderDisplayParagraphGap = 10
	a.settings.ReaderFont = models.ReaderFontSerif

	typography := a.bodyTypography()
	if typography.Font != models.ReaderFontSerif ||
		typography.FontFamily != a.readerFontFamily() ||
		typography.FontSize != 16 ||
		typography.LineHeight != 1.8 ||
		typography.ParagraphGap != 10 {
		t.Fatalf("shared typography = %+v", typography)
	}

	look := bodyEditorLookFor(typography, nil)
	if look.font != typography.FontFamily || look.size != 16 ||
		look.lineHeight != 1.8 || look.paragraphGap != 10 {
		t.Fatalf("manuscript look = %+v", look)
	}

	theme := a.writer.chatMarkdownTheme(ui.LightTheme())
	if theme.Font != typography.FontFamily || theme.FontSize != 16 ||
		math.Abs(float64(theme.LineHeight-1.8)) > 0.001 ||
		math.Abs(float64(theme.BlockSpacing-10.0/16.0)) > 0.001 {
		t.Fatalf("markdown theme = font %q / size %.1f / line %.2f / block %.4f",
			theme.Font, theme.FontSize, theme.LineHeight, theme.BlockSpacing)
	}
}
