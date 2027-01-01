package models

import (
	"cmp"
	"encoding/json"
	"strings"
)

// PC Core binding. The port is the one the Android client expects by default;
// the modes are the values stored in settings and accepted by the server.
const (
	DefaultCoreServerPort = 8765
	CoreBindLAN           = "lan"
	CoreBindTailscale     = "tailscale"
	CoreBindLoopback      = "loopback"
)

// Skill is a reusable prompt fragment.
type Skill struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category,omitempty"`
	Content  string `json:"content"`
	Enabled  bool   `json:"enabled"`
}

// UniverseEntryKind is the kind of a shared universe entry.
type UniverseEntryKind string

// The kinds of entry a shared universe holds.
const (
	UniversePreset    UniverseEntryKind = "preset"
	UniverseWorldbook UniverseEntryKind = "worldbook"
	UniverseSkill     UniverseEntryKind = "skill"
)

// UniverseEntry is a globally shared preset, worldbook or skill.
type UniverseEntry struct {
	ID        string            `json:"id"`
	Title     string            `json:"title"`
	Body      string            `json:"body"`
	Kind      UniverseEntryKind `json:"kind"`
	Enabled   bool              `json:"enabled"`
	UpdatedAt Date              `json:"updatedAt"`
}

// UnmarshalJSON fills defaults for fields missing from older archives.
func (u *UniverseEntry) UnmarshalJSON(data []byte) error {
	type plain UniverseEntry
	var raw struct {
		plain
		Enabled *bool `json:"enabled"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*u = UniverseEntry(raw.plain)
	u.Enabled = true
	if raw.Enabled != nil {
		u.Enabled = *raw.Enabled
	}
	if u.Kind == "" {
		u.Kind = UniverseWorldbook
	}
	if u.ID == "" {
		u.ID = NewID()
	}
	if u.UpdatedAt.IsZero() {
		u.UpdatedAt = Now()
	}
	return nil
}

// CorpusLibrary is a flat collection of reusable expressions.
type CorpusLibrary struct {
	ID              string        `json:"id"`
	Name            string        `json:"name"`
	Entries         []CorpusEntry `json:"entries"`
	Enabled         bool          `json:"enabled"`
	CreatedAt       Date          `json:"createdAt"`
	Rules           string        `json:"rules"`
	ProcessedKeys   []string      `json:"processedKeys"`
	DeletedTextKeys []string      `json:"deletedTextKeys"`
	ClassifiedKeys  []string      `json:"classifiedKeys"`
	ProjectID       *string       `json:"projectID,omitempty"`
}

// ChatShortcut is a reusable quick-insert prompt snippet shown in the writer
// composer.
type ChatShortcut struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Text    string `json:"text"`
	Enabled bool   `json:"enabled"`
}

// AppSettings is the global settings document.
type AppSettings struct {
	Providers                []ProviderSetting       `json:"providers"`
	ActiveProviderID         string                  `json:"activeProviderID"`
	Credentials              []APICredentialProfile  `json:"credentials,omitempty"`
	CorpusEnabled            bool                    `json:"corpusEnabled"`
	OwnerID                  string                  `json:"ownerID"`
	StreamByDefault          bool                    `json:"streamByDefault"`
	NativeReadTools          bool                    `json:"nativeReadTools"`
	UniverseEntries          []UniverseEntry         `json:"universeEntries"`
	EnabledUniverseEntryIDs  []string                `json:"enabledUniverseEntryIDs"`
	GlobalPreset             string                  `json:"globalPreset"`
	GlobalPresetItems        []GlobalPresetItem      `json:"globalPresetItems,omitempty"`
	AIFlavorRules            string                  `json:"aiFlavorRules"`
	AIFlavorRuleItems        []AIFlavorRule          `json:"aiFlavorRuleItems,omitempty"`
	ForbiddenWords           []string                `json:"forbiddenWords,omitempty"`
	PromptBlockPreferences   []PromptBlockPreference `json:"promptBlockPreferences,omitempty"`
	ReinforceStyleAtTail     bool                    `json:"reinforceStyleAtTail"`
	SleepTimeStateSync       bool                    `json:"sleepTimeStateSync"`
	AutoSceneContextPruning  bool                    `json:"autoSceneContextPruning"`
	ReasoningContextPolicy   ReasoningContextPolicy  `json:"reasoningContextPolicy"`
	DynamicContextActivation bool                    `json:"dynamicContextActivation"`
	Skills                   []Skill                 `json:"skills"`
	StyleLibrary             StyleLibrary            `json:"styleLibrary,omitzero"`
	CorpusLibraries          []CorpusLibrary         `json:"corpusLibraries"`
	CharacterLibrary         []CharacterCard         `json:"characterLibrary,omitempty"`
	Theme                    AppTheme                `json:"theme"`
	// ThemeName selects one of the six palette families. It is optional and
	// additive: an archive written before the families existed has none, and
	// resolves to the neutral desk.
	ThemeName                 string  `json:"themeName,omitempty"`
	UpdateMirror              string  `json:"updateMirror,omitempty"`
	DisableAutoUpdateCheck    bool    `json:"disableAutoUpdateCheck,omitempty"`
	UpdateSkippedVersion      string  `json:"updateSkippedVersion,omitempty"`
	BodyFontSize              float64 `json:"bodyFontSize"`
	ReaderLineHeight          float64 `json:"readerLineHeight"`
	ParagraphGap              float64 `json:"paragraphGap"`
	ReaderDisplayFontSize     float64 `json:"readerDisplayFontSize,omitempty"`
	ReaderDisplayLineHeight   float64 `json:"readerDisplayLineHeight,omitempty"`
	ReaderDisplayParagraphGap float64 `json:"readerDisplayParagraphGap,omitempty"`
	ReaderDarkPage            bool    `json:"readerDarkPage"`
	ContextWindowTokens       int     `json:"contextWindowTokens"`
	InputBudgetTokens         int     `json:"inputBudgetTokens"`
	ReservedOutputTokens      int     `json:"reservedOutputTokens"`
	// The frame-rate pair comes from the Android client and is kept in backups
	// for parity. MyGo paints view animations at the display's rate and offers
	// no global cap, so the desktop app does not apply it.
	LimitAnimationFrameRate bool            `json:"limitAnimationFrameRate"`
	MotionFrameRate         MotionFrameRate `json:"motionFrameRate,omitempty"`
	HapticsEnabled          bool            `json:"hapticsEnabled"`
	// TrashRetentionDays is how long a trashed book stays restorable. Zero
	// means the trash is never purged automatically, which is what archives
	// written before this setting existed keep doing.
	TrashRetentionDays         int   `json:"trashRetentionDays"`
	TokenUsageTotal            int   `json:"tokenUsageTotal"`
	GlobalPromptCacheHitTokens int64 `json:"globalPromptCacheHitTokens,omitempty"`
	// UsageResetFloors is desktop-only: per project, how many messages existed
	// when the usage statistics were last reset. Readers that do not know the key
	// ignore it.
	UsageResetFloors                    map[string]int   `json:"usageResetFloors,omitempty"`
	GlobalPromptCacheMissTokens         int64            `json:"globalPromptCacheMissTokens,omitempty"`
	GlobalCacheMetricsRequests          int64            `json:"globalCacheMetricsRequests,omitempty"`
	TranslationProviderID               string           `json:"translationProviderID"`
	NarrativeSyncProviderID             string           `json:"narrativeSyncProviderID,omitempty"`
	PrimaryModel                        string           `json:"primaryModel,omitempty"`
	WritingModel                        string           `json:"writingModel,omitempty"`
	TranslationModel                    string           `json:"translationModel,omitempty"`
	StructureEditModel                  string           `json:"structureEditModel,omitempty"`
	StyleEditModel                      string           `json:"styleEditModel,omitempty"`
	WorldModel                          string           `json:"worldModel,omitempty"`
	SummaryModel                        string           `json:"summaryModel"`
	RoleplayModel                       string           `json:"roleplayModel,omitempty"`
	WorldBuildInstruction               string           `json:"worldBuildInstruction"`
	PlotOutlineInstruction              string           `json:"plotOutlineInstruction"`
	ImitationInstruction                string           `json:"imitationInstruction"`
	AutoConversationSummary             bool             `json:"autoConversationSummary"`
	ConversationSummaryThresholdPercent int              `json:"conversationSummaryThresholdPercent"`
	ExcludeAssistantChatHistory         bool             `json:"excludeAssistantChatHistory"`
	ChatShortcuts                       []ChatShortcut   `json:"chatShortcuts,omitempty"`
	FavoriteModelIDs                    []string         `json:"favoriteModelIds,omitempty"`
	ReaderFont                          ReaderFontChoice `json:"readerFont,omitempty"`
	UIFont                              ReaderFontChoice `json:"uiFont,omitempty"`

	// Writing agents and skill profiles kept for Android v0.8.405 parity.
	Agents               []AgentProfile `json:"agents,omitempty"`
	SkillProfiles        []SkillProfile `json:"skillProfiles,omitempty"`
	RequireAgentApproval bool           `json:"requireAgentApproval,omitempty"`
	RequireWorldApproval bool           `json:"requireWorldApproval,omitempty"`

	// PC Core local HTTP server settings for Android/LAN/Tailscale pairing.
	CoreServerEnabled        bool   `json:"coreServerEnabled,omitempty"`
	CoreServerPort           int    `json:"coreServerPort,omitempty"`
	CoreDeviceToken          string `json:"coreDeviceToken,omitempty"`
	CoreBindMode             string `json:"coreBindMode,omitempty"`
	HeavyDistillationBackend string `json:"heavyDistillationBackend,omitempty"`
}

// UnmarshalJSON supplies the default for settings documents written before
// autoSceneContextPruning existed. An absent field means on, which a plain
// bool would decode as off and silently stop scene pruning.
func (s *AppSettings) UnmarshalJSON(data []byte) error {
	type plain AppSettings
	next := plain{AutoSceneContextPruning: true, ParagraphGap: DefaultParagraphGap}
	if err := json.Unmarshal(data, &next); err != nil {
		return err
	}
	// ParagraphGap 0 is a valid choice, so an explicit zero must survive the
	// decode while a settings file written before the field existed still
	// starts at DefaultParagraphGap.
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err == nil {
		if raw, ok := keys["paragraphGap"]; ok {
			var gap float64
			if json.Unmarshal(raw, &gap) == nil {
				next.ParagraphGap = gap
			}
		}
	}
	*s = AppSettings(next)
	return nil
}

// All prose surfaces share one line height so paragraphs keep their rhythm
// across the reader, editor and conversation.
const (
	// MinReaderLineHeight is the tightest prose line spacing.
	MinReaderLineHeight = 1.2
	// MaxReaderLineHeight is the loosest prose line spacing.
	MaxReaderLineHeight = 2.0
	// DefaultReaderLineHeight is the default prose line spacing.
	DefaultReaderLineHeight = 1.7
	// DefaultParagraphGap is the space between body paragraphs in DIPs.
	DefaultParagraphGap = 8
)

// Body text spans 12 to 20 points and defaults to 15. The slider and stored
// setting share the range so older values cannot sit outside it.
const (
	// MinBodyFontSize is the smallest prose size.
	MinBodyFontSize = 12.0
	// MaxBodyFontSize is the largest prose size.
	MaxBodyFontSize = 20.0
	// DefaultBodyFontSize is the default prose size.
	DefaultBodyFontSize = 15.0
)

// MaxTrashRetentionDays caps the automatic trash purge at thirty days.
const MaxTrashRetentionDays = 30

// NewSettings returns the factory settings, including one provider per
// selectable kind.
func NewSettings() AppSettings {
	providers := make([]ProviderSetting, 0, len(SelectableProviderKinds()))
	for _, kind := range SelectableProviderKinds() {
		providers = append(providers, NewProviderSetting(kind))
	}
	active := ""
	if len(providers) > 0 {
		active = providers[0].ID
	}
	return AppSettings{
		Providers:                providers,
		ActiveProviderID:         active,
		OwnerID:                  NewID(),
		StreamByDefault:          true,
		UniverseEntries:          []UniverseEntry{},
		EnabledUniverseEntryIDs:  []string{},
		GlobalPresetItems:        []GlobalPresetItem{DefaultCompliancePresetItem()},
		ReinforceStyleAtTail:     true,
		SleepTimeStateSync:       true,
		AutoSceneContextPruning:  true,
		ReasoningContextPolicy:   ReasoningContextRecentTwo,
		DynamicContextActivation: true,
		Skills:                   []Skill{},
		CorpusLibraries:          []CorpusLibrary{},
		// Default to system appearance on the editorial desk.
		Theme:                               ThemeSystem,
		ThemeName:                           "editorial",
		BodyFontSize:                        DefaultBodyFontSize,
		ReaderLineHeight:                    DefaultReaderLineHeight,
		ParagraphGap:                        DefaultParagraphGap,
		InputBudgetTokens:                   131072,
		ReservedOutputTokens:                32768,
		HapticsEnabled:                      true,
		TrashRetentionDays:                  30,
		ConversationSummaryThresholdPercent: 95,
	}
}

func ensureSlice[T any](s *[]T) {
	if *s == nil {
		*s = []T{}
	}
}

func ensureMap[K comparable, V any](m *map[K]V) {
	if *m == nil {
		*m = map[K]V{}
	}
}

func clamp[T cmp.Ordered](v, lo, hi T) T {
	return min(max(v, lo), hi)
}

// Normalize fills nil collections, repairs IDs and clamps defaults.
func (s *AppSettings) Normalize() {
	s.normalizeProviders()
	ensureSlice(&s.UniverseEntries)
	ensureSlice(&s.EnabledUniverseEntryIDs)
	if len(s.GlobalPresetItems) == 0 {
		s.GlobalPresetItems = MigrateLegacyGlobalPreset(s.GlobalPreset)
	}
	if len(s.AIFlavorRuleItems) == 0 && strings.TrimSpace(s.AIFlavorRules) != "" {
		s.AIFlavorRuleItems = MigrateLegacyAIFlavorRules(s.AIFlavorRules)
	}
	ensureSlice(&s.GlobalPresetItems)
	ensureSlice(&s.AIFlavorRuleItems)
	ensureSlice(&s.ForbiddenWords)
	ensureSlice(&s.PromptBlockPreferences)
	ensureSlice(&s.Skills)
	s.StyleLibrary.Normalize()
	s.normalizeCorpusLibraries()
	s.normalizeCharacterLibrary()
	ensureSlice(&s.ChatShortcuts)
	if len(s.Agents) == 0 {
		s.Agents = DefaultAgentProfiles()
	}
	ensureSlice(&s.SkillProfiles)
	if s.OwnerID == "" {
		s.OwnerID = NewID()
	}
	s.ReasoningContextPolicy = cmp.Or(s.ReasoningContextPolicy, ReasoningContextRecentTwo)
	s.normalizeCoreServerDefaults()
	s.normalizeDisplayDefaults()
	s.normalizeBudgetDefaults()
	s.TrashRetentionDays = clamp(s.TrashRetentionDays, 0, MaxTrashRetentionDays)
}

func (s *AppSettings) normalizeProviders() {
	ensureSlice(&s.Providers)
	for i := range s.Providers {
		if s.Providers[i].ID == "" {
			s.Providers[i].ID = NewID()
		}
		s.Providers[i].normalizePresetURL()
	}
	if s.ActiveProviderID == "" && len(s.Providers) > 0 {
		s.ActiveProviderID = s.Providers[0].ID
	}
}

func (s *AppSettings) normalizeCorpusLibraries() {
	ensureSlice(&s.CorpusLibraries)
	for i := range s.CorpusLibraries {
		library := &s.CorpusLibraries[i]
		ensureSlice(&library.Entries)
		for j := range library.Entries {
			ensureSlice(&library.Entries[j].Tags)
		}
		ensureSlice(&library.ProcessedKeys)
		ensureSlice(&library.DeletedTextKeys)
		ensureSlice(&library.ClassifiedKeys)
	}
}

func (s *AppSettings) normalizeCharacterLibrary() {
	ensureSlice(&s.CharacterLibrary)
	for i := range s.CharacterLibrary {
		card := &s.CharacterLibrary[i]
		ensureSlice(&card.Aliases)
		ensureSlice(&card.CustomEntries)
		ensureSlice(&card.Memories)
		ensureSlice(&card.SnapshotConflicts)
	}
}

func (s *AppSettings) normalizeCoreServerDefaults() {
	if s.CoreServerPort <= 0 {
		s.CoreServerPort = DefaultCoreServerPort
	}
	s.CoreBindMode = cmp.Or(s.CoreBindMode, CoreBindLAN)
}

func (s *AppSettings) normalizeDisplayDefaults() {
	s.ReaderFont = cmp.Or(s.ReaderFont, ReaderFontSystemDefault)
	s.UIFont = cmp.Or(s.UIFont, ReaderFontSystemDefault)
	if s.LimitAnimationFrameRate {
		s.MotionFrameRate = cmp.Or(s.MotionFrameRate, MotionFPS60)
	} else {
		s.MotionFrameRate = cmp.Or(s.MotionFrameRate, MotionFPS120)
	}
	if s.BodyFontSize <= 0 {
		s.BodyFontSize = DefaultBodyFontSize
	}
	s.BodyFontSize = clamp(s.BodyFontSize, MinBodyFontSize, MaxBodyFontSize)
	if s.ReaderLineHeight <= 0 {
		s.ReaderLineHeight = DefaultReaderLineHeight
	}
	s.ReaderLineHeight = clamp(s.ReaderLineHeight, MinReaderLineHeight, MaxReaderLineHeight)
	s.ParagraphGap = max(s.ParagraphGap, 0)
	if s.ReaderDisplayFontSize > 0 {
		s.ReaderDisplayFontSize = clamp(s.ReaderDisplayFontSize, MinBodyFontSize, MaxBodyFontSize)
	}
	if s.ReaderDisplayLineHeight > 0 {
		s.ReaderDisplayLineHeight = clamp(s.ReaderDisplayLineHeight, MinReaderLineHeight, MaxReaderLineHeight)
	}
	s.ReaderDisplayParagraphGap = clamp(s.ReaderDisplayParagraphGap, 0, 32)
}

func (s *AppSettings) normalizeBudgetDefaults() {
	if s.InputBudgetTokens <= 0 {
		s.InputBudgetTokens = 131072
	}
	if s.ReservedOutputTokens <= 0 {
		s.ReservedOutputTokens = 32768
	}
}

// ActiveProvider returns the selected provider, or the first one.
func (s AppSettings) ActiveProvider() *ProviderSetting {
	for i := range s.Providers {
		if s.Providers[i].ID == s.ActiveProviderID {
			return &s.Providers[i]
		}
	}
	if len(s.Providers) > 0 {
		return &s.Providers[0]
	}
	return nil
}

// TranslationProvider returns the provider selected for translation, falling
// back to the active provider.
func (s AppSettings) TranslationProvider() *ProviderSetting {
	if s.TranslationProviderID != "" {
		for i := range s.Providers {
			if s.Providers[i].ID == s.TranslationProviderID {
				return &s.Providers[i]
			}
		}
	}
	return s.ActiveProvider()
}

// EnabledUniverseEntries returns the shared entries enabled both globally
// and for the given project.
func (s AppSettings) EnabledUniverseEntries(projectEntryIDs []string) []UniverseEntry {
	selected := make(map[string]struct{}, len(projectEntryIDs))
	for _, id := range projectEntryIDs {
		selected[id] = struct{}{}
	}
	out := make([]UniverseEntry, 0)
	for _, entry := range s.UniverseEntries {
		if !entry.Enabled {
			continue
		}
		if _, ok := selected[entry.ID]; ok {
			out = append(out, entry)
		}
	}
	return out
}
