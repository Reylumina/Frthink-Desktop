package app

// minCompletionTokens keeps room for a structured extraction or distillation
// reply even when a provider's default completion budget is lower.
const minCompletionTokens = 2048

// defaultSourceRangeRunes is the range offered when a source is first linked,
// measured in runes. Local and shared documents use the same value.
const defaultSourceRangeRunes = 5000
