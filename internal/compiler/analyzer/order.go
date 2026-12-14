package analyzer

import (
	"cmp"
	"slices"

	"github.com/nevalang/neva/pkg/core"
)

// keysBySourceOrder returns keys of m ordered by source position of the value
// (line, then column), falling back to the key itself for equal or missing
// positions. Analyzer uses it wherever iteration order decides which error is
// reported first, so that the same program always yields the same error.
func keysBySourceOrder[V any](m map[string]V, metaOf func(V) core.Meta) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return sortKeysBySourceOrder(keys, func(k string) core.Meta { return metaOf(m[k]) })
}

// sortKeysBySourceOrder sorts keys in place by source position, then by key.
func sortKeysBySourceOrder(keys []string, metaOf func(string) core.Meta) []string {
	slices.SortFunc(keys, func(a, b string) int {
		ma, mb := metaOf(a), metaOf(b)
		return cmp.Or(
			cmp.Compare(ma.Start.Line, mb.Start.Line),
			cmp.Compare(ma.Start.Column, mb.Start.Column),
			cmp.Compare(a, b),
		)
	})
	return keys
}
