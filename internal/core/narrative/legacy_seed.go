package narrative

import (
	"strconv"
	"strings"

	"frthink/internal/core/models"
)

// LegacySeedReport summarizes one world-to-narrative migration.
type LegacySeedReport struct {
	EntityCount    int
	DirectiveCount int
	FactCount      int
	ThreadCount    int
	ExemplarCount  int
}

// SeedLegacyWorld converts the legacy world book into the initial narrative
// delta and preserved style. It is deterministic and does not call a model.
func SeedLegacyWorld(
	world models.WorldBook,
	assistantSupplement string,
	rootID string,
	now models.Date,
) (PlotNodeDelta, PreservedStyleDistillation, LegacySeedReport) {
	if rootID == "" {
		rootID = "root"
	}
	if now.IsZero() {
		now = models.Now()
	}
	source := rootID
	delta := PlotNodeDelta{
		DirectiveAdds: []AuthorDirective{}, EntityPageUpserts: []EntityPage{},
		FactEvents: []WorldFactEvent{}, EpistemicBeliefs: []EpistemicBelief{},
		ThreadEvents: []ProspectiveThreadEvent{},
	}
	delta.DirectiveAdds = append(delta.DirectiveAdds, legacyDirectives(world, assistantSupplement, source, now)...)
	seeder := &legacySeeder{
		delta:    &delta,
		rootID:   rootID,
		now:      now,
		usedIDs:  map[string]bool{},
		nameToID: map[string]string{},
	}
	seeder.seedCharacters(world.Characters)
	seeder.seedWorldbookEntries(world.WorldbookEntries)
	seeder.seedThreads(world.OpenThreads)
	style := legacyStyle(world)
	return delta, style, LegacySeedReport{
		DirectiveCount: len(delta.DirectiveAdds),
		EntityCount:    len(delta.EntityPageUpserts),
		FactCount:      len(delta.FactEvents),
		ThreadCount:    len(world.OpenThreads),
		ExemplarCount:  len(style.Exemplars),
	}
}

// legacyDirectives turns the world book's standing rules into author
// directives. The placeholder the editor writes for an empty rule is skipped, so
// a fresh book does not seed a rule that says nothing.
func legacyDirectives(world models.WorldBook, assistantSupplement, source string, now models.Date) []AuthorDirective {
	directives := make([]AuthorDirective, 0, 2)
	if rules := strings.TrimSpace(world.LongTermRules); rules != "" && rules != "暂无长期规则。" {
		directives = append(directives, NewAuthorDirective(rules, GlobalScope(), &source, "import_long_term_rules", now))
	}
	if supplement := strings.TrimSpace(assistantSupplement); supplement != "" {
		directives = append(directives, NewAuthorDirective(supplement, GlobalScope(), &source, "import_assistant_supplement", now))
	}
	return directives
}

// legacySeeder writes the imported world into one delta. It keeps the id and
// name maps because a thread names its characters by name, and the names must
// resolve to the ids the character pass just minted.
type legacySeeder struct {
	delta    *PlotNodeDelta
	rootID   string
	now      models.Date
	usedIDs  map[string]bool
	nameToID map[string]string
}

func (s *legacySeeder) addFact(entityID, id, attribute, value string, authority AuthorityRank, created models.Date) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	s.delta.FactEvents = append(s.delta.FactEvents, WorldFactEvent{
		ID: "import_" + entityID + "_" + id, EntityID: entityID,
		Attribute: attribute, Value: value,
		NodeID: s.rootID, Authority: authority, CreatedAt: created,
	})
}

func (s *legacySeeder) seedCharacters(cards []models.CharacterCard) {
	for index, card := range cards {
		name := strings.TrimSpace(card.Name)
		if name == "" {
			continue
		}
		entityID := legacySeedID(card.ID, "char_"+name+"_"+strconv.Itoa(index), s.usedIDs, "char_")
		s.nameToID[name] = entityID
		for _, alias := range card.Aliases {
			clean := strings.TrimSpace(alias)
			if clean == "" {
				continue
			}
			if _, exists := s.nameToID[clean]; !exists {
				s.nameToID[clean] = entityID
			}
		}
		s.delta.EntityPageUpserts = append(s.delta.EntityPageUpserts, EntityPage{
			ID: entityID, Kind: EntityCharacter, Name: name,
			Aliases: append([]string(nil), card.Aliases...), Identity: strings.TrimSpace(card.Identity),
			VoiceProfile: strings.TrimSpace(card.Voice), HardBoundaries: splitLegacyList(card.Boundaries),
			ConflictWarnings: append([]string(nil), card.SnapshotConflicts...),
			CurrentFactIDs:   []string{}, Enabled: card.IsEnabled(), UpdatedAt: card.UpdatedAt,
		})
		s.addFact(entityID, "goal", "goal", card.Goals, AuthorityAuthor, s.now)
		s.addFact(entityID, "personality", "personality", card.Personality, AuthorityAuthor, s.now)
		s.addFact(entityID, "relation", "relation", card.RelationshipAttitudes, AuthorityAuthor, s.now)
		if snapshot := card.DynamicSnapshot; snapshot != nil {
			created := snapshot.UpdatedAt
			if created.IsZero() {
				created = s.now
			}
			s.addFact(entityID, "loc", "location", snapshot.Location, AuthorityCanon, created)
			s.addFact(entityID, "cond", "condition", snapshot.Condition, AuthorityCanon, created)
			s.addFact(entityID, "poss", "possession", strings.Join(snapshot.Possessions, "、"), AuthorityCanon, created)
		}
		if memory := strings.TrimSpace(card.PersonalMemory); memory != "" {
			s.delta.EpistemicBeliefs = append(s.delta.EpistemicBeliefs, EpistemicBelief{
				ID: "import_" + entityID + "_memory", CharacterID: entityID,
				Topic: "个人记忆", BelievedTruth: memory, KnowsSecret: true,
				Authority: AuthorityAuthor, UpdatedAtNodeID: s.rootID, UpdatedAt: card.UpdatedAt,
			})
		}
	}
}

func (s *legacySeeder) seedWorldbookEntries(entries []models.WorldbookEntry) {
	for index, entry := range entries {
		if !entry.Enabled {
			continue
		}
		body := strings.TrimSpace(entry.Body)
		if body == "" {
			continue
		}
		entityID := legacySeedID(entry.ID, "lore_"+entry.Title+"_"+strconv.Itoa(index), s.usedIDs, "lore_")
		title := strings.TrimSpace(entry.Title)
		if title == "" {
			title = "未命名设定"
		}
		s.delta.EntityPageUpserts = append(s.delta.EntityPageUpserts, EntityPage{
			ID: entityID, Kind: EntityLore, Name: title,
			Aliases: append([]string(nil), entry.Keys...), Identity: body,
			CurrentFactIDs: []string{}, HardBoundaries: []string{},
			Enabled: true, UpdatedAt: entry.UpdatedAt,
		})
	}
}

func (s *legacySeeder) seedThreads(threads []models.PlotThread) {
	for _, thread := range threads {
		goal := threadGoal(thread)
		if goal == "" {
			continue
		}
		event := ProspectiveThreadEvent{
			ID: "import_plant_" + thread.ID, ThreadID: thread.ID, Kind: ThreadPlant,
			Goal: &goal, Recurrence: recurrenceOnce(), RelatedEntityIDs: s.relatedIDs(thread.RelatedCharacters),
			Authority: AuthorityCanon, NodeID: s.rootID, CreatedAt: thread.UpdatedAt,
		}
		if context := strings.TrimSpace(thread.PlantedContext); context != "" {
			event.ActivationCue = &context
			anchor := NewTextSpanAnchor(0, 0, utf16Length(context), context, context)
			event.EvidenceAnchor = &anchor
		}
		s.delta.ThreadEvents = append(s.delta.ThreadEvents, event)
		if thread.Status == models.PlotThreadResolved {
			s.delta.ThreadEvents = append(s.delta.ThreadEvents, ProspectiveThreadEvent{
				ID: "import_sat_" + thread.ID, ThreadID: thread.ID, Kind: ThreadMarkSatisfied,
				Authority: AuthorityCanon, NodeID: s.rootID, CreatedAt: thread.UpdatedAt,
			})
		}
	}
}

// relatedIDs resolves the names a thread mentions to imported entity ids. A name
// that never matched a character stays as written, because dropping it would
// silently lose the only link the author gave.
func (s *legacySeeder) relatedIDs(names []string) []string {
	related := make([]string, 0, len(names))
	for _, name := range names {
		clean := strings.TrimSpace(name)
		if clean == "" {
			continue
		}
		if entityID, ok := s.nameToID[clean]; ok {
			related = append(related, entityID)
			continue
		}
		related = append(related, clean)
	}
	return related
}

// threadGoal joins a thread's title and obligation, since a thread carried over
// from the old world book may have only one of the two.
func threadGoal(thread models.PlotThread) string {
	title := strings.TrimSpace(thread.Title)
	obligation := strings.TrimSpace(thread.Obligation)
	switch {
	case title == "":
		return obligation
	case obligation == "":
		return title
	}
	return title + "：" + obligation
}

// legacyStyle keeps the author's style template, notes and the imitation samples
// that can still be used as exemplars. The first sample doubles as the centroid.
func legacyStyle(world models.WorldBook) PreservedStyleDistillation {
	style := PreservedStyleDistillation{
		StyleTemplate: world.StyleTemplate, StyleNotes: world.StyleNotes,
		Exemplars: []models.CorpusEntry{},
	}
	for _, entry := range world.Corpus {
		if entry.Category == "仿写样本" && strings.TrimSpace(entry.Text) != "" {
			style.Exemplars = append(style.Exemplars, entry)
		}
	}
	if len(style.Exemplars) > 0 {
		centroid := style.Exemplars[0]
		style.CentroidExemplar = &centroid
	}
	return style
}

func legacySeedID(preferred, basis string, used map[string]bool, prefix string) string {
	id := strings.TrimSpace(preferred)
	if id == "" || used[id] {
		hash := models.ContentHash(basis)
		if len(hash) > 12 {
			hash = hash[:12]
		}
		id = prefix + hash
		for used[id] {
			id += "_x"
		}
	}
	used[id] = true
	return id
}

func splitLegacyList(value string) []string {
	out := make([]string, 0)
	for _, item := range strings.FieldsFunc(value, func(r rune) bool {
		return r == '\n' || r == '，' || r == ',' || r == '、' || r == ';' || r == '；'
	}) {
		if clean := strings.TrimSpace(item); clean != "" {
			out = append(out, clean)
		}
	}
	return out
}

func recurrenceOnce() *RecurrenceKind {
	value := RecurrenceOnce
	return &value
}
