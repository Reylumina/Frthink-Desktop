// Package narrative holds the deterministic data model behind Frthink's
// narrative workspace. It mirrors the Swift value types so a workspace can
// be written and read without a UI or network client.
package narrative

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"frthink/internal/core/models"
)

// TextSpanAnchor binds a fact or quote to a page and UTF-16 range in the
// manuscript.
type TextSpanAnchor struct {
	PageIndex     int    `json:"pageIndex"`
	UTF16Start    int    `json:"utf16Start"`
	UTF16Length   int    `json:"utf16Length"`
	Quote         string `json:"quote"`
	ParagraphHash string `json:"paragraphHash"`
}

// NewTextSpanAnchor hashes the paragraph, or the quote when no paragraph is
// supplied, to the first 16 hex characters as Swift's SummaryKey does.
func NewTextSpanAnchor(pageIndex, utf16Start, utf16Length int, quote, paragraph string) TextSpanAnchor {
	basis := strings.TrimSpace(paragraph)
	if basis == "" {
		basis = strings.TrimSpace(quote)
	}
	return TextSpanAnchor{
		PageIndex:     max(pageIndex, 0),
		UTF16Start:    max(utf16Start, 0),
		UTF16Length:   max(utf16Length, 0),
		Quote:         quote,
		ParagraphHash: models.ContentHash(basis)[:16],
	}
}

// AuthorityRank decides which value wins when two facts share a slot.
type AuthorityRank int

const (
	AuthorityInferred AuthorityRank = 1
	AuthorityCanon    AuthorityRank = 2
	AuthorityAuthor   AuthorityRank = 3
)

// DirectiveScope limits an author rule to the whole book, a volume, a branch
// or one entity. Its JSON shape follows Swift's synthesized enum encoding:
// {"global":{}} or {"volume":{"id":"..."}}.
type DirectiveScope struct {
	Kind ScopeKind
	ID   string
}

type ScopeKind string

const (
	ScopeGlobal ScopeKind = "global"
	ScopeVolume ScopeKind = "volume"
	ScopeBranch ScopeKind = "branch"
	ScopeEntity ScopeKind = "entity"
)

func GlobalScope() DirectiveScope          { return DirectiveScope{Kind: ScopeGlobal} }
func VolumeScope(id string) DirectiveScope { return DirectiveScope{Kind: ScopeVolume, ID: id} }
func BranchScope(id string) DirectiveScope { return DirectiveScope{Kind: ScopeBranch, ID: id} }
func EntityScope(id string) DirectiveScope { return DirectiveScope{Kind: ScopeEntity, ID: id} }

func (s DirectiveScope) AppliesTo(volumeID, branchID string, entityIDs map[string]bool) bool {
	switch s.Kind {
	case ScopeGlobal:
		return true
	case ScopeVolume:
		return s.ID == volumeID
	case ScopeBranch:
		return s.ID == branchID
	case ScopeEntity:
		return entityIDs[s.ID]
	default:
		return false
	}
}

func (s DirectiveScope) MarshalJSON() ([]byte, error) {
	if s.Kind == ScopeGlobal || s.Kind == "" {
		return []byte(`{"global":{}}`), nil
	}
	value, err := json.Marshal(map[string]string{"id": s.ID})
	if err != nil {
		return nil, err
	}
	key, err := json.Marshal(string(s.Kind))
	if err != nil {
		return nil, err
	}
	return []byte(fmt.Sprintf(`{%s:%s}`, key, value)), nil
}

func (s *DirectiveScope) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if kind, ok := raw["kind"]; ok {
		var value string
		if err := json.Unmarshal(kind, &value); err != nil {
			return err
		}
		s.Kind = ScopeKind(value)
		if id, ok := raw["id"]; ok {
			_ = json.Unmarshal(id, &s.ID)
		}
		return nil
	}
	for key, value := range raw {
		s.Kind = ScopeKind(key)
		if s.Kind == ScopeGlobal {
			s.ID = ""
			return nil
		}
		var body struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(value, &body); err != nil {
			return err
		}
		s.ID = body.ID
		return nil
	}
	return fmt.Errorf("empty directive scope")
}

type DirectiveStatus string

const (
	DirectiveActive     DirectiveStatus = "active"
	DirectiveSuperseded DirectiveStatus = "superseded"
)

// AuthorDirective is one verbatim rule. Superseding keeps the old record so
// the event chain stays auditable.
type AuthorDirective struct {
	ID             string          `json:"id"`
	VerbatimRule   string          `json:"verbatimRule"`
	Scope          DirectiveScope  `json:"scope"`
	SourceNodeID   *string         `json:"sourceNodeID,omitempty"`
	Status         DirectiveStatus `json:"status"`
	SupersededByID *string         `json:"supersededByID,omitempty"`
	CreatedAt      models.Date     `json:"createdAt"`
	UpdatedAt      models.Date     `json:"updatedAt"`
}

// NewAuthorDirective creates an active rule at now.
func NewAuthorDirective(rule string, scope DirectiveScope, sourceNodeID *string, id string, now models.Date) AuthorDirective {
	if id == "" {
		id = models.NewID()
	}
	if now.IsZero() {
		now = models.Now()
	}
	return AuthorDirective{
		ID: id, VerbatimRule: rule, Scope: scope, SourceNodeID: sourceNodeID,
		Status: DirectiveActive, CreatedAt: now, UpdatedAt: now,
	}
}

// AuthorDirectiveLedger keeps every rule, including superseded ones.
type AuthorDirectiveLedger struct {
	Directives []AuthorDirective `json:"directives"`
}

func (l AuthorDirectiveLedger) ActiveDirectives(volumeID, branchID string, entityIDs map[string]bool) []AuthorDirective {
	out := make([]AuthorDirective, 0, len(l.Directives))
	for _, directive := range l.Directives {
		if directive.Status != DirectiveActive {
			continue
		}
		if strings.TrimSpace(directive.VerbatimRule) == "" {
			continue
		}
		if directive.Scope.AppliesTo(volumeID, branchID, entityIDs) {
			out = append(out, directive)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt.Time) {
			return out[i].CreatedAt.Before(out[j].CreatedAt.Time)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// AppendVerbatim returns the existing active rule when the same scope already
// contains exactly the same text. The caller can compare IDs to detect a
// duplicate.
func (l *AuthorDirectiveLedger) AppendVerbatim(rule string, scope DirectiveScope, sourceNodeID *string, id string, now models.Date) AuthorDirective {
	trimmed := strings.TrimSpace(rule)
	for _, directive := range l.Directives {
		if directive.Status == DirectiveActive && directive.Scope == scope && directive.VerbatimRule == trimmed {
			return directive
		}
	}
	if id == "" {
		id = models.NewID()
	}
	if now.IsZero() {
		now = models.Now()
	}
	directive := AuthorDirective{
		ID: id, VerbatimRule: trimmed, Scope: scope, SourceNodeID: sourceNodeID,
		Status: DirectiveActive, CreatedAt: now, UpdatedAt: now,
	}
	l.Directives = append(l.Directives, directive)
	return directive
}

// Supersede marks targetID as replaced. A replacement is appended when its
// id is not already present.
func (l *AuthorDirectiveLedger) Supersede(targetID string, replacement *AuthorDirective, now models.Date) bool {
	index := -1
	for i := range l.Directives {
		if l.Directives[i].ID == targetID {
			index = i
			break
		}
	}
	if index < 0 {
		return false
	}
	if now.IsZero() {
		now = models.Now()
	}
	l.Directives[index].Status = DirectiveSuperseded
	l.Directives[index].UpdatedAt = now
	if replacement == nil || strings.TrimSpace(replacement.VerbatimRule) == "" {
		l.Directives[index].SupersededByID = nil
		return true
	}
	clean := *replacement
	clean.VerbatimRule = strings.TrimSpace(clean.VerbatimRule)
	if clean.ID == "" {
		clean.ID = models.NewID()
	}
	l.Directives[index].SupersededByID = &clean.ID
	found := false
	for _, directive := range l.Directives {
		if directive.ID == clean.ID {
			found = true
			break
		}
	}
	if !found {
		l.Directives = append(l.Directives, clean)
	}
	return true
}

func (l AuthorDirectiveLedger) RenderedAuthorityBlock(volumeID, branchID string, entityIDs map[string]bool) string {
	directives := l.ActiveDirectives(volumeID, branchID, entityIDs)
	if len(directives) == 0 {
		return ""
	}
	lines := make([]string, 0, len(directives))
	for i, directive := range directives {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, directive.VerbatimRule))
	}
	return strings.Join(lines, "\n")
}
