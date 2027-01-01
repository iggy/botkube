package maputil

import (
	"maps"
	"slices"
)

func SortKeys[T any](in map[string]T) []string {
	keys := slices.Sorted(maps.Keys(in))
	return keys
}
