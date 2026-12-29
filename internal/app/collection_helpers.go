package app

import (
	"slices"
)

// removeByID deletes the first element whose id matches target, returning the
// updated slice and whether an element was removed.
func removeByID[T any](items []T, target string, idOf func(T) string) ([]T, bool) {
	i := slices.IndexFunc(items, func(item T) bool { return idOf(item) == target })
	if i < 0 {
		return items, false
	}
	return slices.Delete(items, i, i+1), true
}

func removeString(values []string, target string) []string {
	return slices.DeleteFunc(slices.Clone(values), func(v string) bool { return v == target })
}

type indexedText struct {
	index int
	text  string
}

func indexTexts(values []string) []indexedText {
	out := make([]indexedText, len(values))
	for i, text := range values {
		out[i] = indexedText{index: i, text: text}
	}
	return out
}
