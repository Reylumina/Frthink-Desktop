package filedialog

import "github.com/egoist/mygo/ui"

// glyph renders one stroked icon from a shape list, matching the application's
// icon set so a picker and a page look like one product.
func glyph(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	iconFolder = glyph(`<path d="M3 6h6l2 2h10v11H3z"/>`)
	iconFile   = glyph(`<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v5h4"/>`)
	iconUp     = glyph(`<path d="M12 19V5M6 11l6-6 6 6"/>`)
	iconClose  = glyph(`<path d="m6 6 12 12M18 6 6 18"/>`)
)
