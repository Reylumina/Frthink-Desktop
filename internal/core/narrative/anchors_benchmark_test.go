package narrative

import (
	"strings"
	"testing"
)

// denseAnchorPage builds a page of the size the anchor index handles, with entity
// mentions and time markers at a density real prose reaches on a scene page.
func denseAnchorPage() (string, []EntityPage) {
	names := []string{"某人", "沈砚", "某城", "灯芯"}
	entities := make([]EntityPage, 0, len(names))
	for _, name := range names {
		entities = append(entities, EntityPage{ID: name, Kind: EntityCharacter, Name: name})
	}
	var builder strings.Builder
	for builder.Len() < 60_000 {
		builder.WriteString("黄昏时分，某人与沈砚在某城的某门见面，铁皮屋顶上落着雨。")
		builder.WriteString("三年前的那一夜，灯芯换了两次，铜钱在桌上滚了一圈。风从门缝里进来。\n")
		for i := 0; i < 6; i++ {
			builder.WriteString("街上没有行人，只有雨声和水沟里的响声，远处的灯一盏一盏地灭下去。\n")
		}
	}
	return builder.String(), entities
}

// BenchmarkExtractMechanicalAnchors measures the anchor scan that runs when a book is
// opened and whenever the cache key misses.
func BenchmarkExtractMechanicalAnchors(b *testing.B) {
	text, entities := denseAnchorPage()
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(ExtractMechanicalAnchors(text, entities, 0, 0)) == 0 {
			b.Fatal("no anchors")
		}
	}
}

// extractAnchorsPerMatch reproduces the implementation this change replaced: the whole
// prefix is converted for every match, and occupancy is a list of ranges scanned per
// candidate. It exists so the benchmark reports a measured comparison rather than a
// claim.
func extractAnchorsPerMatch(text string, knownEntities []EntityPage, pageIndex, baseUTF16Offset int) []MechanicalAnchor {
	totalUTF16 := utf16Length(text)
	terms := make([]string, 0, len(knownEntities))
	for _, page := range knownEntities {
		terms = append(terms, page.Name)
	}
	anchors := make([]MechanicalAnchor, 0)
	occupied := make([]anchorByteRange, 0)
	appendEntity := func(entityID, kind string, start, end int) {
		for _, existing := range occupied {
			if start < existing.end && existing.start < end {
				return
			}
		}
		occupied = append(occupied, anchorByteRange{start: start, end: end})
		relativeStart := utf16Length(text[:start])
		length := utf16Length(text[start:end])
		contextStart := max(0, relativeStart-24)
		contextEnd := min(relativeStart+length+24, totalUTF16)
		context := text[byteAtUTF16(text, contextStart):byteAtUTF16(text, contextEnd)]
		span := NewTextSpanAnchor(pageIndex, baseUTF16Offset+relativeStart, length, text[start:end], context)
		anchors = append(anchors, MechanicalAnchor{Kind: AnchorKind(kind), Span: span, SurfaceText: text[start:end]})
	}
	for _, entry := range terms {
		search := 0
		for search < len(text) {
			index := strings.Index(text[search:], entry)
			if index < 0 {
				break
			}
			start := search + index
			end := start + len(entry)
			appendEntity(entry, string(AnchorEntityMention), start, end)
			search = start + max(1, len(entry))
		}
	}
	return anchors
}

// BenchmarkExtractMechanicalAnchorsPerMatch is the baseline named above.
func BenchmarkExtractMechanicalAnchorsPerMatch(b *testing.B) {
	text, entities := denseAnchorPage()
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(extractAnchorsPerMatch(text, entities, 0, 0)) == 0 {
			b.Fatal("no anchors")
		}
	}
}
