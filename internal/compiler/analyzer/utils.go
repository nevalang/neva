package analyzer

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nevalang/neva/pkg/core"
)

// This file holds small helpers for wording compiler errors and picking
// their locations; they know nothing about a particular check.

// hasMeta reports whether meta points at a place in the source.
//
//nolint:gocritic // Meta is a small value object throughout the analyzer.
func hasMeta(meta core.Meta) bool {
	return meta.Start.Line != 0
}

// plural renders a count with its noun, e.g. "1 type argument" or "2 type arguments".
func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

// upperFirst capitalizes the first letter of text, to start a sentence with it.
func upperFirst(text string) string {
	r, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(r)) + text[size:]
}

// firstMeta returns the first location that is known.
func firstMeta(metas ...core.Meta) core.Meta {
	for _, meta := range metas {
		if hasMeta(meta) {
			return meta
		}
	}
	return core.Meta{}
}

// article returns "an" before a vowel and "a" otherwise.
func article(word string) string {
	if strings.ContainsRune("aeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}
