package models

// NormalizeBodyText converts Manuscript to the canonical single-newline body
// convention and remaps every stored body offset. base is the manuscript's
// absolute UTF-16 start: zero for a complete body, or the window start for a
// tail loaded from paged storage.
func (p *ProjectPayload) NormalizeBodyText(base int) BodyText {
	if p == nil {
		return BodyText{}
	}
	body := NormalizeBody(p.Manuscript)
	p.Manuscript = body.Text
	p.remapBodyOffsets(body, base)
	return body
}

func (p *ProjectPayload) remapBodyOffsets(body BodyText, base int) {
	if p == nil {
		return
	}
	mapOffset := func(offset int) int {
		if offset <= base {
			return offset
		}
		return base + body.MapUTF16(offset-base)
	}
	remapOptional := func(offset *int) {
		if offset != nil {
			*offset = mapOffset(*offset)
		}
	}

	remapOptional(p.ContinuationAnchor)
	remapOptional(p.SceneBoundaryOffset)
	p.ReaderOffset = mapOffset(p.ReaderOffset)
	p.ReaderBookmarkOffset = mapOffset(p.ReaderBookmarkOffset)
	for i := range p.Chapters {
		p.Chapters[i].Location = mapOffset(p.Chapters[i].Location)
	}

	normalizeReceipt := func(receipt *BodyAppendReceipt) {
		if receipt == nil {
			return
		}
		receipt.Location = mapOffset(receipt.Location)
		receipt.Text = NormalizeBodyFragment(receipt.Text)
	}
	for i := range p.BodyAppendReceipts {
		normalizeReceipt(&p.BodyAppendReceipts[i])
	}
	normalizeReceipt(p.LastBodyAppendUndo)
	normalizeReceipt(p.LastBodyAppendRedo)
}
