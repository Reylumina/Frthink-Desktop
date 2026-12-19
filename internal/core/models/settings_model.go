package models

import (
	"encoding/json"
)

// PC Core binding. The port is the one the Android client expects by default;
// the modes are the values stored in settings and accepted by the server.
const (
	DefaultCoreServerPort = 8765
	CoreBindLAN           = "lan"
	CoreBindTailscale     = "tailscale"
	CoreBindLoopback      = "loopback"
)

// Skill is a reusable prompt fragment (P04).
type Skill struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Enabled bool   `json:"enabled"`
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

// UnmarshalJSON defaults Enabled to true for old archives.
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

// ChatShortcut mirrors Android v0.8.213's ChatShortcut: a reusable quick-insert
// prompt snippet shown in the writer composer.
type ChatShortcut struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Text    string `json:"text"`
	Enabled bool   `json:"enabled"`
}

// AppSettings is the global settings document.
type AppSettings struct {
	Providers                []ProviderSetting      `json:"providers"`
	ActiveProviderID         string                 `json:"activeProviderID"`
	Credentials              []APICredentialProfile `json:"credentials,omitempty"`
	CorpusEnabled            bool                   `json:"corpusEnabled"`
	OwnerID                  string                 `json:"ownerID"`
	StreamByDefault          bool                   `json:"streamByDefault"`
	NativeReadTools          bool                   `json:"nativeReadTools"`
	UniverseEntries          []UniverseEntry        `json:"universeEntries"`
	EnabledUniverseEntryIDs  []string               `json:"enabledUniverseEntryIDs"`
	GlobalPreset             string                 `json:"globalPreset"`
	AIFlavorRules            string                 `json:"aiFlavorRules"`
	ReinforceStyleAtTail     bool                   `json:"reinforceStyleAtTail"`
	SleepTimeStateSync       bool                   `json:"sleepTimeStateSync"`
	AutoSceneContextPruning  bool                   `json:"autoSceneContextPruning"`
	ReasoningContextPolicy   ReasoningContextPolicy `json:"reasoningContextPolicy"`
	DynamicContextActivation bool                   `json:"dynamicContextActivation"`
	Skills                   []Skill                `json:"skills"`
	CorpusLibraries          []CorpusLibrary        `json:"corpusLibraries"`
	CharacterLibrary         []CharacterCard        `json:"characterLibrary,omitempty"`
	Theme                    AppTheme               `json:"theme"`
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
	SummaryModel                        string           `json:"summaryModel"`
	WorldBuildInstruction               string           `json:"worldBuildInstruction"`
	PlotOutlineInstruction              string           `json:"plotOutlineInstruction"`
	ImitationInstruction                string           `json:"imitationInstruction"`
	AutoConversationSummary             bool             `json:"autoConversationSummary"`
	ConversationSummaryThresholdPercent int              `json:"conversationSummaryThresholdPercent"`
	ExcludeAssistantChatHistory         bool             `json:"excludeAssistantChatHistory"`
	ChatShortcuts                       []ChatShortcut   `json:"chatShortcuts,omitempty"`
	ReaderFont                          ReaderFontChoice `json:"readerFont,omitempty"`
	UIFont                              ReaderFontChoice `json:"uiFont,omitempty"`

	// Writing Agent & Skill Profiles (v0.8.227 parity).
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

// UnmarshalJSON supplies the iOS default for settings documents written
// before autoSceneContextPruning existed. An absent field means on, which a
// plain bool would decode as off and silently stop scene pruning.
func (s *AppSettings) UnmarshalJSON(data []byte) error {
	type plain AppSettings
	next := plain{AutoSceneContextPruning: true, ParagraphGap: 12}
	if err := json.Unmarshal(data, &next); err != nil {
		return err
	}
	// ParagraphGap 0 is a valid choice, so an explicit zero must survive the
	// decode while a settings file written before the field existed still
	// starts at the old default.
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

// The body line height follows the iOS reader, which offers 1.2 to 2.0 and
// starts at 1.3. The writer, its bubbles, the editor and the reader share the
// one setting, so a paragraph keeps its rhythm across the three pages.
const (
	// MinReaderLineHeight is the tightest line spacing the reader offers.
	MinReaderLineHeight = 1.2
	// MaxReaderLineHeight is the loosest line spacing the reader offers.
	MaxReaderLineHeight = 2.0
	// DefaultReaderLineHeight is the spacing a new setting starts with.
	DefaultReaderLineHeight = 1.5
)

// The body size offers 12 to 20 points and starts at 14. The slider and the
// stored setting share the range so a value written by an older build cannot
// sit outside what the slider shows.
const (
	// MinBodyFontSize is the smallest body size the reader and the editor offer.
	MinBodyFontSize = 12.0
	// MaxBodyFontSize is the largest body size they offer.
	MaxBodyFontSize = 20.0
)

// MaxTrashRetentionDays caps the automatic trash purge. The range mirrors the
// iOS trash page, which offers one to thirty days.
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
		ReinforceStyleAtTail:     true,
		SleepTimeStateSync:       true,
		AutoSceneContextPruning:  true,
		ReasoningContextPolicy:   ReasoningContextRecentTwo,
		DynamicContextActivation: true,
		Skills:                   []Skill{},
		CorpusLibraries:          []CorpusLibrary{},
		// Default to system light/dark appearance paired with the 暖陶纸感 desk.
		Theme:                               ThemeSystem,
		ThemeName:                           "editorial",
		BodyFontSize:                        15,
		ReaderLineHeight:                    DefaultReaderLineHeight,
		ParagraphGap:                        12,
		InputBudgetTokens:                   131072,
		ReservedOutputTokens:                32768,
		HapticsEnabled:                      true,
		TrashRetentionDays:                  30,
		ConversationSummaryThresholdPercent: 95,
	}
}

// Normalize fills nil collections and fixes empty ids.
func (s *AppSettings) Normalize() {
	if s.Providers == nil {
		s.Providers = []ProviderSetting{}
	}
	for i := range s.Providers {
		if s.Providers[i].ID == "" {
			s.Providers[i].ID = NewID()
		}
		s.Providers[i].normalizePresetURL()
	}
	if s.UniverseEntries == nil {
		s.UniverseEntries = []UniverseEntry{}
	}
	if s.EnabledUniverseEntryIDs == nil {
		s.EnabledUniverseEntryIDs = []string{}
	}
	if s.Skills == nil {
		s.Skills = []Skill{}
	}
	if s.CorpusLibraries == nil {
		s.CorpusLibraries = []CorpusLibrary{}
	}
	for i := range s.CorpusLibraries {
		if s.CorpusLibraries[i].Entries == nil {
			s.CorpusLibraries[i].Entries = []CorpusEntry{}
		}
		for j := range s.CorpusLibraries[i].Entries {
			if s.CorpusLibraries[i].Entries[j].Tags == nil {
				s.CorpusLibraries[i].Entries[j].Tags = []string{}
			}
		}
		if s.CorpusLibraries[i].ProcessedKeys == nil {
			s.CorpusLibraries[i].ProcessedKeys = []string{}
		}
		if s.CorpusLibraries[i].DeletedTextKeys == nil {
			s.CorpusLibraries[i].DeletedTextKeys = []string{}
		}
		if s.CorpusLibraries[i].ClassifiedKeys == nil {
			s.CorpusLibraries[i].ClassifiedKeys = []string{}
		}
	}
	if s.CharacterLibrary == nil {
		s.CharacterLibrary = []CharacterCard{}
	}
	for i := range s.CharacterLibrary {
		if s.CharacterLibrary[i].Aliases == nil {
			s.CharacterLibrary[i].Aliases = []string{}
		}
		if s.CharacterLibrary[i].CustomEntries == nil {
			s.CharacterLibrary[i].CustomEntries = []CharacterCardCustomEntry{}
		}
		if s.CharacterLibrary[i].Memories == nil {
			s.CharacterLibrary[i].Memories = []CharacterMemory{}
		}
		if s.CharacterLibrary[i].SnapshotConflicts == nil {
			s.CharacterLibrary[i].SnapshotConflicts = []string{}
		}
	}
	if s.ChatShortcuts == nil {
		s.ChatShortcuts = []ChatShortcut{}
	}
	if s.Agents == nil {
		s.Agents = DefaultAgentProfiles()
	}
	if s.SkillProfiles == nil {
		s.SkillProfiles = []SkillProfile{}
	}
	if s.ReaderFont == "" {
		s.ReaderFont = ReaderFontSystemDefault
	}
	if s.UIFont == "" {
		s.UIFont = ReaderFontSystemDefault
	}
	if s.MotionFrameRate == "" {
		if s.LimitAnimationFrameRate {
			s.MotionFrameRate = MotionFPS60
		} else {
			s.MotionFrameRate = MotionFPS120
		}
	}
	if s.CoreServerPort <= 0 {
		s.CoreServerPort = DefaultCoreServerPort
	}
	if s.CoreBindMode == "" {
		s.CoreBindMode = CoreBindLAN
	}
	if s.OwnerID == "" {
		s.OwnerID = NewID()
	}
	if s.ActiveProviderID == "" && len(s.Providers) > 0 {
		s.ActiveProviderID = s.Providers[0].ID
	}
	if s.ReasoningContextPolicy == "" {
		s.ReasoningContextPolicy = ReasoningContextRecentTwo
	}
	if s.BodyFontSize <= 0 {
		s.BodyFontSize = 15
	}
	if s.BodyFontSize < MinBodyFontSize {
		s.BodyFontSize = MinBodyFontSize
	}
	if s.BodyFontSize > MaxBodyFontSize {
		s.BodyFontSize = MaxBodyFontSize
	}
	if s.ReaderLineHeight <= 0 {
		s.ReaderLineHeight = DefaultReaderLineHeight
	}
	if s.ReaderLineHeight < MinReaderLineHeight {
		s.ReaderLineHeight = MinReaderLineHeight
	}
	if s.ReaderLineHeight > MaxReaderLineHeight {
		s.ReaderLineHeight = MaxReaderLineHeight
	}
	if s.ParagraphGap < 0 {
		s.ParagraphGap = 0
	}
	if s.TrashRetentionDays < 0 {
		s.TrashRetentionDays = 0
	}
	if s.TrashRetentionDays > MaxTrashRetentionDays {
		s.TrashRetentionDays = MaxTrashRetentionDays
	}
	if s.InputBudgetTokens <= 0 {
		s.InputBudgetTokens = 131072
	}
	if s.ReservedOutputTokens <= 0 {
		s.ReservedOutputTokens = 32768
	}
	if s.ReaderDisplayFontSize > 0 {
		if s.ReaderDisplayFontSize < MinBodyFontSize {
			s.ReaderDisplayFontSize = MinBodyFontSize
		}
		if s.ReaderDisplayFontSize > MaxBodyFontSize {
			s.ReaderDisplayFontSize = MaxBodyFontSize
		}
	}
	if s.ReaderDisplayLineHeight > 0 {
		if s.ReaderDisplayLineHeight < MinReaderLineHeight {
			s.ReaderDisplayLineHeight = MinReaderLineHeight
		}
		if s.ReaderDisplayLineHeight > MaxReaderLineHeight {
			s.ReaderDisplayLineHeight = MaxReaderLineHeight
		}
	}
	if s.ReaderDisplayParagraphGap < 0 {
		s.ReaderDisplayParagraphGap = 0
	}
	if s.ReaderDisplayParagraphGap > 32 {
		s.ReaderDisplayParagraphGap = 32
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
