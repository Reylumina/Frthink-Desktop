package models

import (
	"encoding/json"
)

// AppTheme is the window appearance.
type AppTheme string

const (
	ThemeSystem AppTheme = "system"
	ThemeLight  AppTheme = "light"
	ThemeDark   AppTheme = "dark"
)

// ReaderFontChoice selects the typography family used in the reader and editor,
// mirroring Android v0.8.227's ReaderFontChoice.
type ReaderFontChoice string

const (
	ReaderFontSystemDefault ReaderFontChoice = "systemDefault"
	ReaderFontWenkai        ReaderFontChoice = "wenkai"
	ReaderFontSerif         ReaderFontChoice = "serif"
	ReaderFontSans          ReaderFontChoice = "sans"
)

// AllReaderFontChoices lists all supported reader font choices in UI order.
func AllReaderFontChoices() []ReaderFontChoice {
	return []ReaderFontChoice{
		ReaderFontSystemDefault,
		ReaderFontWenkai,
		ReaderFontSerif,
		ReaderFontSans,
	}
}

// Title returns the Simplified Chinese display name for settings.
func (f ReaderFontChoice) Title() string {
	switch f {
	case ReaderFontWenkai:
		return "霞鹜文楷（WENKAI）"
	case ReaderFontSerif:
		return "衬线体（宋体）"
	case ReaderFontSans:
		return "无衬线体（黑体）"
	default:
		return "系统默认"
	}
}

// MotionFrameRate mirrors Android v0.8.227's MotionFrameRate enum.
type MotionFrameRate string

const (
	MotionFPS60  MotionFrameRate = "FPS_60"
	MotionFPS120 MotionFrameRate = "FPS_120"
)

// Title returns the Simplified Chinese display name for settings.
func (m MotionFrameRate) Title() string {
	switch m {
	case MotionFPS120:
		return "120 FPS（高刷）"
	default:
		return "60 FPS（省电）"
	}
}

// Skill is a reusable prompt fragment (P04).
type Skill struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Enabled bool   `json:"enabled"`
}

// UniverseEntryKind is the kind of a shared universe entry.
type UniverseEntryKind string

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
	ThemeName               string          `json:"themeName,omitempty"`
	BodyFontSize            float64         `json:"bodyFontSize"`
	ReaderLineHeight        float64         `json:"readerLineHeight"`
	ParagraphGap            float64         `json:"paragraphGap"`
	ReaderDarkPage          bool            `json:"readerDarkPage"`
	ContextWindowTokens     int             `json:"contextWindowTokens"`
	InputBudgetTokens       int             `json:"inputBudgetTokens"`
	ReservedOutputTokens    int             `json:"reservedOutputTokens"`
	LimitAnimationFrameRate bool            `json:"limitAnimationFrameRate"`
	MotionFrameRate         MotionFrameRate `json:"motionFrameRate,omitempty"`
	HapticsEnabled          bool            `json:"hapticsEnabled"`
	// TrashRetentionDays is how long a trashed book stays restorable. Zero
	// means the trash is never purged automatically, which is what archives
	// written before this setting existed keep doing.
	TrashRetentionDays                  int              `json:"trashRetentionDays"`
	TokenUsageTotal                     int              `json:"tokenUsageTotal"`
	GlobalPromptCacheHitTokens          int64            `json:"globalPromptCacheHitTokens,omitempty"`
	GlobalPromptCacheMissTokens         int64            `json:"globalPromptCacheMissTokens,omitempty"`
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

	// Writing Agent & Skill Profiles (v0.8.227 parity).
	Agents               []AgentProfile `json:"agents,omitempty"`
	SkillProfiles        []SkillProfile `json:"skillProfiles,omitempty"`
	RequireAgentApproval bool           `json:"requireAgentApproval,omitempty"`
	RequireWorldApproval bool           `json:"requireWorldApproval,omitempty"`

	// PC Core local HTTP server settings for Android/LAN/Tailscale pairing.
	CoreServerEnabled bool   `json:"coreServerEnabled,omitempty"`
	CoreServerPort    int    `json:"coreServerPort,omitempty"`
	CoreDeviceToken   string `json:"coreDeviceToken,omitempty"`
	CoreBindMode      string `json:"coreBindMode,omitempty"`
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
	DefaultReaderLineHeight = 1.3
)

// The body size follows the iOS appearance page, which offers 13 to 28 points
// and starts at 14. The slider and the stored setting share the range so a
// value written by an older build cannot sit outside what the slider shows.
const (
	// MinBodyFontSize is the smallest body size the reader and the editor offer.
	MinBodyFontSize = 13.0
	// MaxBodyFontSize is the largest body size they offer.
	MaxBodyFontSize = 28.0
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
		// A fresh install opens in the light rendering of the product's own
		// palette. The appearance used to follow the system, which left a new
		// author on the OS default instead of the desk the app is drawn for.
		Theme:                               ThemeLight,
		BodyFontSize:                        14,
		ReaderLineHeight:                    DefaultReaderLineHeight,
		ParagraphGap:                        6,
		InputBudgetTokens:                   32768,
		ReservedOutputTokens:                30000,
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
	if s.MotionFrameRate == "" {
		if s.LimitAnimationFrameRate {
			s.MotionFrameRate = MotionFPS60
		} else {
			s.MotionFrameRate = MotionFPS120
		}
	}
	if s.CoreServerPort <= 0 {
		s.CoreServerPort = 8765
	}
	if s.CoreBindMode == "" {
		s.CoreBindMode = "lan"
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
		s.BodyFontSize = 14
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
		s.InputBudgetTokens = 32768
	}
	if s.ReservedOutputTokens <= 0 {
		s.ReservedOutputTokens = 30000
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
