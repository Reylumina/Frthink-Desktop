package narrative

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"frthink/internal/core/models"
)

// AnchorKind classifies a deterministic manuscript anchor.
type AnchorKind string

const (
	AnchorEntityMention   AnchorKind = "entityMention"
	AnchorLocation        AnchorKind = "location"
	AnchorArtifactOrCount AnchorKind = "artifactOrCount"
	AnchorTimeMarker      AnchorKind = "timeMarker"
)

// MechanicalAnchor is a deterministic UTF-16 location in the manuscript.
type MechanicalAnchor struct {
	ID                string         `json:"id"`
	Kind              AnchorKind     `json:"kind"`
	SurfaceText       string         `json:"surfaceText"`
	CanonicalEntityID *string        `json:"canonicalEntityID,omitempty"`
	Span              TextSpanAnchor `json:"span"`
}

// AnchorIndex is the manuscript-wide mechanical index. Queries must honor the
// causal limit so later text cannot leak into an earlier writing point.
type AnchorIndex struct {
	Version            uint64             `json:"version"`
	Anchors            []MechanicalAnchor `json:"anchors"`
	IndexedUTF16Length int                `json:"indexedUTF16Length"`
}

// AnchorsBefore returns anchors wholly before the UTF-16 causal limit.
func (i AnchorIndex) AnchorsBefore(limit *int) []MechanicalAnchor {
	if limit == nil {
		return append([]MechanicalAnchor(nil), i.Anchors...)
	}
	out := make([]MechanicalAnchor, 0, len(i.Anchors))
	for _, anchor := range i.Anchors {
		if anchor.Span.UTF16Start+anchor.Span.UTF16Length <= *limit {
			out = append(out, anchor)
		}
	}
	return out
}

// MatchingAnchors filters by surface quote or anchor quote, case-insensitively.
func (i AnchorIndex) MatchingAnchors(query string, limit *int) []MechanicalAnchor {
	needle := strings.ToLower(strings.TrimSpace(query))
	scoped := i.AnchorsBefore(limit)
	if needle == "" {
		return scoped
	}
	out := make([]MechanicalAnchor, 0, len(scoped))
	for _, anchor := range scoped {
		if strings.Contains(strings.ToLower(anchor.SurfaceText), needle) ||
			strings.Contains(strings.ToLower(anchor.Span.Quote), needle) {
			out = append(out, anchor)
		}
	}
	return out
}

var (
	mechanicalTimePattern     = regexp.MustCompile(`(第[零〇一二三四五六七八九十百千万0-9]+[章回节卷幕]|次日|当夜|翌日|是夜|黄昏|拂晓|子时|丑时|寅时|卯时|辰时|巳时|午时|未时|申时|酉时|戌时|亥时|三更|五更|[一二三四五六七八九十两0-9]+[日天月年岁][前后内]?)`)
	mechanicalArtifactPattern = regexp.MustCompile(`[一二三四五六七八九十两半百千0-9]+[枚把柄件张封卷册颗盏瓶坛箱袋块条支根道面][^\s，。！？；：、“”「」]{1,6}`)
)

type anchorByteRange struct {
	start int
	end   int
}

// ExtractMechanicalAnchors scans known entity names/aliases, time markers and
// counted artifact phrases. It returns no model-generated content.
func ExtractMechanicalAnchors(text string, knownEntities []EntityPage, pageIndex, baseUTF16Offset int) []MechanicalAnchor {
	if text == "" {
		return nil
	}
	type entityTerm struct {
		entityID string
		kind     AnchorKind
		term     string
	}
	terms := make([]entityTerm, 0, len(knownEntities))
	for _, page := range knownEntities {
		kind := AnchorEntityMention
		switch page.Kind {
		case EntityLocation:
			kind = AnchorLocation
		case EntityArtifact:
			kind = AnchorArtifactOrCount
		}
		allTerms := append([]string{page.Name}, page.Aliases...)
		for _, raw := range allTerms {
			term := strings.TrimSpace(raw)
			if len([]rune(term)) < 2 {
				continue
			}
			terms = append(terms, entityTerm{entityID: page.ID, kind: kind, term: term})
		}
	}
	sort.SliceStable(terms, func(i, j int) bool {
		left := len([]rune(terms[i].term))
		right := len([]rune(terms[j].term))
		if left != right {
			return left > right
		}
		return terms[i].term < terms[j].term
	})

	anchors := make([]MechanicalAnchor, 0)
	// Occupancy is a byte map rather than a list of ranges: the scan asks the question
	// once per match, and comparing against every earlier anchor made a dense page
	// quadratic.
	occupied := make([]bool, len(text))
	// Each scan below walks forward, so one cursor per scan converts every byte once
	// instead of converting the whole prefix for every match.
	appendEntity := func(entityID string, kind AnchorKind, start, end int, units *unitsCursor) {
		for index := start; index < end; index++ {
			if occupied[index] {
				return
			}
		}
		for index := start; index < end; index++ {
			occupied[index] = true
		}
		anchors = append(anchors, makeMechanicalAnchor(text, kind, text[start:end], &entityID,
			pageIndex, baseUTF16Offset, start, end, units))
	}
	entityUnits := &unitsCursor{text: text}
	for _, entry := range terms {
		search := 0
		for search < len(text) {
			index := strings.Index(text[search:], entry.term)
			if index < 0 {
				break
			}
			start := search + index
			end := start + len(entry.term)
			appendEntity(entry.entityID, entry.kind, start, end, entityUnits)
			search = start + max(1, len(entry.term))
		}
	}

	timeUnits := &unitsCursor{text: text}
	for _, match := range mechanicalTimePattern.FindAllStringIndex(text, -1) {
		anchors = append(anchors, makeMechanicalAnchor(text, AnchorTimeMarker, text[match[0]:match[1]], nil,
			pageIndex, baseUTF16Offset, match[0], match[1], timeUnits))
	}
	artifactUnits := &unitsCursor{text: text}
	for _, match := range mechanicalArtifactPattern.FindAllStringIndex(text, -1) {
		anchors = append(anchors, makeMechanicalAnchor(text, AnchorArtifactOrCount, text[match[0]:match[1]], nil,
			pageIndex, baseUTF16Offset, match[0], match[1], artifactUnits))
	}

	seen := make(map[string]bool, len(anchors))
	unique := anchors[:0]
	for _, anchor := range anchors {
		if seen[anchor.ID] {
			continue
		}
		seen[anchor.ID] = true
		unique = append(unique, anchor)
	}
	sort.SliceStable(unique, func(i, j int) bool {
		if unique[i].Span.UTF16Start != unique[j].Span.UTF16Start {
			return unique[i].Span.UTF16Start < unique[j].Span.UTF16Start
		}
		return unique[i].ID < unique[j].ID
	})
	return unique
}

// unitsCursor converts byte offsets to UTF-16 offsets while remembering where it
// stopped. Callers that scan forward convert each byte once, which removes the prefix
// conversion per match that made a dense page quadratic.
type unitsCursor struct {
	text  string
	byte  int
	units int
}

func (c *unitsCursor) unitsAt(target int) int {
	if target < c.byte {
		c.byte, c.units = 0, 0
	}
	for c.byte < target && c.byte < len(c.text) {
		r, size := utf8.DecodeRuneInString(c.text[c.byte:])
		if r >= 0x10000 {
			c.units += 2
		} else {
			c.units++
		}
		c.byte += size
	}
	return c.units
}

// contextWindow returns the text within units UTF-16 code units of the match, walked
// from the match itself so the cost depends on the window rather than the page.
func contextWindow(text string, start, end, units int) string {
	before := start
	for seen := 0; before > 0 && seen < units; seen++ {
		_, size := utf8.DecodeLastRuneInString(text[:before])
		before -= size
	}
	after := end
	for seen := 0; after < len(text) && seen < units; seen++ {
		_, size := utf8.DecodeRuneInString(text[after:])
		after += size
	}
	return text[before:after]
}

func makeMechanicalAnchor(text string, kind AnchorKind, surface string, entityID *string, pageIndex, baseOffset, start, end int, units *unitsCursor) MechanicalAnchor {
	relativeStart := units.unitsAt(start)
	length := units.unitsAt(end) - relativeStart
	// The context window is 24 units either side of the match, so it is walked from the
	// match instead of converting a unit offset into a byte offset by scanning the whole
	// page, which was the dominant cost of the scan.
	context := contextWindow(text, start, end, 24)
	span := NewTextSpanAnchor(pageIndex, baseOffset+relativeStart, length, surface, context)
	hash := models.ContentHash(string(kind) + ":" + surface)[:8]
	return MechanicalAnchor{
		ID: fmt.Sprintf("%s_%d_%s", kind, span.UTF16Start, hash), Kind: kind,
		SurfaceText: surface, CanonicalEntityID: entityID, Span: span,
	}
}

// RebuildAnchorIndex indexes the pages the caller has already split and
// returns a fresh version. The page size belongs to the splitter, not here.
func RebuildAnchorIndex(pages []string, knownEntities []EntityPage, previousVersion uint64) AnchorIndex {
	index := AnchorIndex{Version: previousVersion + 1, Anchors: []MechanicalAnchor{}}
	offset := 0
	for pageIndex, pageText := range pages {
		index.Anchors = append(index.Anchors, ExtractMechanicalAnchors(pageText, knownEntities, pageIndex, offset)...)
		offset += utf16Length(pageText)
	}
	index.IndexedUTF16Length = offset
	return index
}

// AppendAnchorPage replaces one page's anchors and advances the version.
func AppendAnchorPage(pageText string, pageIndex, baseUTF16Offset int, knownEntities []EntityPage, index *AnchorIndex) {
	if index == nil {
		return
	}
	pageAnchors := ExtractMechanicalAnchors(pageText, knownEntities, pageIndex, baseUTF16Offset)
	merged := make([]MechanicalAnchor, 0, len(index.Anchors)+len(pageAnchors))
	for _, anchor := range index.Anchors {
		if anchor.Span.PageIndex != pageIndex {
			merged = append(merged, anchor)
		}
	}
	merged = append(merged, pageAnchors...)
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Span.UTF16Start != merged[j].Span.UTF16Start {
			return merged[i].Span.UTF16Start < merged[j].Span.UTF16Start
		}
		return merged[i].ID < merged[j].ID
	})
	index.Anchors = merged
	if end := baseUTF16Offset + utf16Length(pageText); end > index.IndexedUTF16Length {
		index.IndexedUTF16Length = end
	}
	index.Version++
}
