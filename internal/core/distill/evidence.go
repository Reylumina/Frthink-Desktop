// Package distill implements v0.8.405 Evidence-First Distillation v2: verbatim
// unique-quote verification, Quick Distillation 28-field resumable checkpointing
// with a hard 3-request quota, and Heavy Distillation multi-product helpers.
package distill

import (
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"frthink/internal/core/models"
)

// MaxQuoteRunes is the prompt-enforced maximum rune length for evidence quotes.
const MaxQuoteRunes = 80

// EvidenceStatus classifies the outcome of verifying one verbatim quote.
type EvidenceStatus string

// Quote verification outcomes.
const (
	EvidenceVerified  EvidenceStatus = "verified"
	EvidenceEmpty     EvidenceStatus = "empty"
	EvidenceTooLong   EvidenceStatus = "too_long"
	EvidenceNotFound  EvidenceStatus = "not_found"
	EvidenceAmbiguous EvidenceStatus = "ambiguous"
)

// EvidenceMatch holds the result and dual coordinates of verifying a quote
// against a manuscript body.
type EvidenceMatch struct {
	Status                EvidenceStatus `json:"status"`
	StartUTF16            int            `json:"startUtf16"`
	EndUTF16Exclusive     int            `json:"endUtf16Exclusive"`
	StartCodePoint        int            `json:"startCodePoint"`
	EndCodePointExclusive int            `json:"endCodePointExclusive"`
	PrefixHash            string         `json:"prefixHash,omitempty"`
	BodyHash              string         `json:"bodyHash,omitempty"`
	BodyLengthUTF16       int            `json:"bodyLengthUtf16"`
	BodyRevision          int            `json:"bodyRevision"`
	Reason                string         `json:"reason,omitempty"`
}

// OK reports whether the quote passed verbatim uniqueness verification.
func (m EvidenceMatch) OK() bool {
	return m.Status == EvidenceVerified
}

// VerifyReport summarizes evidence verification across a slice of facts.
type VerifyReport struct {
	Facts             []models.WorldEvidenceFact `json:"facts"`
	VerifiedCount     int                        `json:"verifiedCount"`
	UnverifiedCount   int                        `json:"unverifiedCount"`
	GapCount          int                        `json:"gapCount"`
	HighConflictCount int                        `json:"highConflictCount"`
	Diagnostics       []string                   `json:"diagnostics,omitempty"`
}

// VerifyQuote checks that quote is non-empty, at most MaxQuoteRunes runes, and
// appears verbatim exactly once inside body. On success it computes exact
// UTF-16 and Unicode code-point half-open offsets plus prefix/body SHA-256 hashes.
func VerifyQuote(body, quote string, bodyRevision int) EvidenceMatch {
	return verifyQuoteWithBody(body, quote, bodyRevision, fingerprintBody(body))
}

type bodyFingerprint struct {
	lengthUTF16 int
	sha256      string
}

func fingerprintBody(body string) bodyFingerprint {
	return bodyFingerprint{
		lengthUTF16: utf16Len(body),
		sha256:      models.SHA256Hex(body),
	}
}

func verifyQuoteWithBody(
	body, quote string,
	bodyRevision int,
	fingerprint bodyFingerprint,
) EvidenceMatch {
	bodyLenUTF16 := fingerprint.lengthUTF16
	bodyHash := fingerprint.sha256
	if strings.TrimSpace(quote) == "" {
		return EvidenceMatch{
			Status:                EvidenceEmpty,
			StartUTF16:            -1,
			EndUTF16Exclusive:     -1,
			StartCodePoint:        -1,
			EndCodePointExclusive: -1,
			BodyHash:              bodyHash,
			BodyLengthUTF16:       bodyLenUTF16,
			BodyRevision:          bodyRevision,
			Reason:                "引文为空",
		}
	}
	if utf8.RuneCountInString(quote) > MaxQuoteRunes {
		return EvidenceMatch{
			Status:                EvidenceTooLong,
			StartUTF16:            -1,
			EndUTF16Exclusive:     -1,
			StartCodePoint:        -1,
			EndCodePointExclusive: -1,
			BodyHash:              bodyHash,
			BodyLengthUTF16:       bodyLenUTF16,
			BodyRevision:          bodyRevision,
			Reason:                fmt.Sprintf("引文超过 %d 字上限", MaxQuoteRunes),
		}
	}
	idx := strings.Index(body, quote)
	if idx < 0 {
		return EvidenceMatch{
			Status:                EvidenceNotFound,
			StartUTF16:            -1,
			EndUTF16Exclusive:     -1,
			StartCodePoint:        -1,
			EndCodePointExclusive: -1,
			BodyHash:              bodyHash,
			BodyLengthUTF16:       bodyLenUTF16,
			BodyRevision:          bodyRevision,
			Reason:                "正文中未找到逐字引文",
		}
	}
	if next := idx + 1; next <= len(body) && strings.Contains(body[next:], quote) {
		return EvidenceMatch{
			Status:                EvidenceAmbiguous,
			StartUTF16:            -1,
			EndUTF16Exclusive:     -1,
			StartCodePoint:        -1,
			EndCodePointExclusive: -1,
			BodyHash:              bodyHash,
			BodyLengthUTF16:       bodyLenUTF16,
			BodyRevision:          bodyRevision,
			Reason:                "引文在正文中出现多次，不唯一",
		}
	}

	prefix := body[:idx]
	startCP := utf8.RuneCountInString(prefix)
	quoteCP := utf8.RuneCountInString(quote)
	startUTF16 := utf16Len(prefix)
	quoteUTF16 := utf16Len(quote)

	return EvidenceMatch{
		Status:                EvidenceVerified,
		StartUTF16:            startUTF16,
		EndUTF16Exclusive:     startUTF16 + quoteUTF16,
		StartCodePoint:        startCP,
		EndCodePointExclusive: startCP + quoteCP,
		PrefixHash:            models.SHA256Hex(prefix),
		BodyHash:              bodyHash,
		BodyLengthUTF16:       bodyLenUTF16,
		BodyRevision:          bodyRevision,
	}
}

// VerifyFacts verifies every fact in facts against body, checking verbatim
// quote uniqueness, knower grounding, and dependency/supersede/revoke links,
// returning updated fact copies along with counts and v0.8.405 review diagnostics.
func VerifyFacts(body string, facts []models.WorldEvidenceFact, bodyRevision int) VerifyReport {
	if len(facts) == 0 {
		return VerifyReport{Facts: []models.WorldEvidenceFact{}}
	}
	return verifyFactsWithBody(body, facts, bodyRevision, fingerprintBody(body))
}

func verifyFactsWithBody(
	body string,
	facts []models.WorldEvidenceFact,
	bodyRevision int,
	fingerprint bodyFingerprint,
) VerifyReport {
	out := VerifyReport{
		Facts: make([]models.WorldEvidenceFact, len(facts)),
	}
	idIndex := make(map[string]int, len(facts))
	for i, fact := range facts {
		verified := verifyEvidenceFact(body, fact, bodyRevision, fingerprint, &out)
		out.Facts[i] = verified
		if id := strings.TrimSpace(verified.ID); id != "" {
			idIndex[id] = i
		}
	}
	resolveFactRelations(&out, idIndex)
	summarizeVerifyReport(&out)
	return out
}

func verifyEvidenceFact(
	body string,
	fact models.WorldEvidenceFact,
	bodyRevision int,
	fingerprint bodyFingerprint,
	out *VerifyReport,
) models.WorldEvidenceFact {
	match := verifyQuoteWithBody(body, fact.Quote, bodyRevision, fingerprint)
	applyEvidenceMatch(&fact, match)
	if match.OK() {
		out.VerifiedCount++
		recordKnowerGaps(&fact, out)
		return fact
	}
	out.UnverifiedCount++
	out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("证据未通过:%s(%s)", fact.ID, match.Status))
	return fact
}

func applyEvidenceMatch(fact *models.WorldEvidenceFact, match EvidenceMatch) {
	fact.BodyHash = match.BodyHash
	fact.BodyLengthUTF16 = match.BodyLengthUTF16
	fact.BodyRevision = match.BodyRevision
	if !match.OK() {
		fact.Verified = false
		fact.Gap = true
		fact.StartUTF16 = 0
		fact.EndUTF16Exclusive = 0
		fact.StartCodePoint = 0
		fact.EndCodePointExclusive = 0
		fact.PrefixHash = ""
		return
	}
	fact.Verified = true
	fact.StartUTF16 = match.StartUTF16
	fact.EndUTF16Exclusive = match.EndUTF16Exclusive
	fact.StartCodePoint = match.StartCodePoint
	fact.EndCodePointExclusive = match.EndCodePointExclusive
	fact.PrefixHash = match.PrefixHash
}

func recordKnowerGaps(fact *models.WorldEvidenceFact, out *VerifyReport) {
	for _, knower := range fact.Knowers {
		name := strings.TrimSpace(knower.Name)
		if name == "" || strings.Contains(fact.Quote, name) {
			continue
		}
		fact.Gap = true
		out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("知情者未见于引文:%s(%s)", fact.ID, name))
	}
}

func resolveFactRelations(out *VerifyReport, idIndex map[string]int) {
	for i := range out.Facts {
		fact := &out.Facts[i]
		markFactConflict(out, idIndex, i, fact.Supersedes)
		for _, rev := range fact.Revokes {
			markFactConflict(out, idIndex, i, rev)
		}
		recordDependencyGaps(fact, i, out, idIndex)
	}
}

func markFactConflict(out *VerifyReport, idIndex map[string]int, index int, rawID string) {
	targetIdx, ok := idIndex[strings.TrimSpace(rawID)]
	if !ok || targetIdx == index {
		return
	}
	out.Facts[index].Conflict = true
	out.Facts[targetIdx].Conflict = true
}

func recordDependencyGaps(fact *models.WorldEvidenceFact, index int, out *VerifyReport, idIndex map[string]int) {
	for _, dep := range fact.DependsOn {
		depID := strings.TrimSpace(dep)
		if depID == "" {
			continue
		}
		targetIdx, ok := idIndex[depID]
		if ok && out.Facts[targetIdx].Verified {
			continue
		}
		out.Facts[index].Gap = true
		out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("证据依赖未满足:%s(%s)", fact.ID, depID))
	}
}

func summarizeVerifyReport(out *VerifyReport) {
	for _, fact := range out.Facts {
		if fact.Gap {
			out.GapCount++
		}
		if fact.Conflict {
			out.HighConflictCount++
		}
	}
	if out.UnverifiedCount > 0 {
		out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("证据未通过 %d 项", out.UnverifiedCount))
	}
	if out.GapCount > 0 {
		out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("仍有未解决缺口 %d 项", out.GapCount))
	}
	if out.HighConflictCount > 0 {
		out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("存在未解决的高优先级冲突 %d 项", out.HighConflictCount))
	}
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
