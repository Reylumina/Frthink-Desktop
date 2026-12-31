package prompts

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// RequestPurpose identifies one of the eight isolated prompt compilation targets
// defined in Android v0.8.405.
type RequestPurpose string

// The eight isolated request purposes defined by Android v0.8.405.
const (
	PurposeWriting            RequestPurpose = "WRITING"
	PurposeUserMessageSummary RequestPurpose = "USER_MESSAGE_SUMMARY"
	PurposeCorpusCollection   RequestPurpose = "CORPUS_COLLECTION"
	PurposeWorldDistillation  RequestPurpose = "WORLD_DISTILLATION"
	PurposeTranslation        RequestPurpose = "TRANSLATION"
	PurposeBubbleRevision     RequestPurpose = "BUBBLE_REVISION"
	PurposeDirector           RequestPurpose = "DIRECTOR"
	PurposeNPC                RequestPurpose = "NPC"
)

// BlockPreference controls whether a block category is included and its relative order.
type BlockPreference struct {
	Category PromptCategory
	Enabled  bool
	Order    int
}

// CompileOptions configures prompt block filtering and ordering.
type CompileOptions struct {
	Purpose                 RequestPurpose
	BlockPreferences        []BlockPreference
	ExcludeProjectAssistant bool
}

var (
	directorAllowedPrefixes = []string{
		"director:", "facts:", "script:", "scene:", "relations:",
		"history:public:", "candidates:", "topics:", "task:director", "builtin:director",
	}
	npcDeniedPrefixes = []string{
		"director:", "writing:", "draft:", "facts:global", "future:", "npc-private:",
	}
	npcAllowedPrefixes = []string{
		"npc:self:", "perception:", "facts:known:", "phone:self:", "topics:self:", "task:npc",
	}
	dedicatedTextAllowedPrefixes = []string{
		"task:", "builtin:", "translation:", "revision:",
	}
	writingDeniedPrefixes = []string{
		"director:", "npc:", "facts:known:", "phone:self:",
	}
	auxiliaryAllowedPrefixes = []string{
		"task:", "builtin:", "setting:", "summary:", "corpus:", "world:", "character:", "body:",
	}
)

func hasAnyPrefix(key string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// AllowsSource reports whether a block key is permitted for the given request purpose.
func AllowsSource(purpose RequestPurpose, key string) bool {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return false
	}
	switch purpose {
	case PurposeDirector:
		return hasAnyPrefix(trimmed, directorAllowedPrefixes)
	case PurposeNPC:
		if hasAnyPrefix(trimmed, npcDeniedPrefixes) {
			return false
		}
		return trimmed == "npc:self" || hasAnyPrefix(trimmed, npcAllowedPrefixes)
	case PurposeTranslation, PurposeBubbleRevision:
		return hasAnyPrefix(trimmed, dedicatedTextAllowedPrefixes)
	case PurposeWriting:
		return !hasAnyPrefix(trimmed, writingDeniedPrefixes)
	case PurposeUserMessageSummary, PurposeCorpusCollection, PurposeWorldDistillation:
		return hasAnyPrefix(trimmed, auxiliaryAllowedPrefixes)
	default:
		return false
	}
}

// FilterBlocks returns a new slice containing only blocks permitted by opts,
// ordered according to opts.BlockPreferences without mutating the input slice.
func FilterBlocks(blocks []PromptBlock, opts CompileOptions) []PromptBlock {
	prefs := make(map[PromptCategory]BlockPreference, len(opts.BlockPreferences))
	for _, pref := range opts.BlockPreferences {
		prefs[pref.Category] = pref
	}

	out := make([]PromptBlock, 0, len(blocks))
	for _, block := range blocks {
		if opts.ExcludeProjectAssistant && strings.HasPrefix(block.Key, "assistant:project:") {
			continue
		}
		if opts.Purpose != "" && !AllowsSource(opts.Purpose, block.Key) {
			continue
		}
		if pref, ok := prefs[block.Category]; ok && !pref.Enabled {
			continue
		}
		out = append(out, block)
	}

	if len(prefs) > 0 {
		slices.SortStableFunc(out, func(a, b PromptBlock) int {
			return cmp.Compare(
				promptBlockOrder(prefs, a.Category),
				promptBlockOrder(prefs, b.Category),
			)
		})
	}
	return out
}

func promptBlockOrder(prefs map[PromptCategory]BlockPreference, category PromptCategory) int {
	if pref, ok := prefs[category]; ok {
		return pref.Order
	}
	return math.MaxInt
}

// ValidateDedicatedMessages ensures isolated single-purpose requests contain
// only one non-blank system instruction message and one non-blank user material
// message, and rejects non-dedicated purposes.
func ValidateDedicatedMessages(purpose RequestPurpose, messages []models.LLMMessage, expectedSystem string) error {
	switch purpose {
	case PurposeTranslation, PurposeBubbleRevision, PurposeDirector, PurposeNPC:
	default:
		return errors.New("该任务必须通过提示词编译器组装")
	}
	if len(messages) != 2 ||
		messages[0].Role != "system" ||
		messages[1].Role != "user" ||
		strings.TrimSpace(messages[0].Content) == "" ||
		strings.TrimSpace(messages[1].Content) == "" {
		return errors.New("专用请求只允许任务指令和本次资料")
	}
	if expectedSystem != "" && messages[0].Content != expectedSystem {
		return fmt.Errorf("专用请求系统指令与预期不一致: %s", purpose)
	}
	return nil
}
