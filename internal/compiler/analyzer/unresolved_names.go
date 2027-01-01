package analyzer

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// This file holds diagnostics for names that do not resolve: unknown entities,
// packages, nodes, and ports. Lower layers return typed data (src.LookupError)
// and the analyzer words the error where the name is used.

// closestName returns the candidate most similar to name, if any is close
// enough to be a likely typo.
//
// Similarity is the Levenshtein distance on lowercased names. The allowed
// distance is a third of the name length (rounded down, with a minimum length of
// three), capped at 3, like rustc. Names of up to five characters tolerate one
// edit, which finds `dat` -> `data` and `stp` -> `stop` without matching
// unrelated short names. Names of six to eight characters tolerate two edits,
// which also covers a swapped pair of letters. A case-only difference has
// distance zero and always wins. On equal distance the longer
// candidate wins (a dropped letter is a more common typo than an extra one, so
// `Printn` suggests `Println` rather than `Print`), then the alphabetical order.
func closestName(name string, candidates []string) (string, bool) {
	maxDist := max(utf8.RuneCountInString(name), 3) / 3
	maxDist = min(maxDist, 3)

	lowerName := strings.ToLower(name)

	best := ""
	bestDist := maxDist + 1
	for _, candidate := range candidates {
		if candidate == name {
			continue
		}
		dist := editDistance(lowerName, strings.ToLower(candidate))
		if dist < bestDist || (dist == bestDist && betterTie(candidate, best)) {
			best = candidate
			bestDist = dist
		}
	}

	if bestDist > maxDist {
		return "", false
	}
	return best, true
}

// betterTie reports whether candidate should replace best at equal distance.
func betterTie(candidate, best string) bool {
	if len(candidate) != len(best) {
		return len(candidate) > len(best)
	}
	return candidate < best
}

// editDistance is the Levenshtein distance between two strings, counted in runes.
func editDistance(a, b string) int {
	runesA, runesB := []rune(a), []rune(b)

	prev := make([]int, len(runesB)+1)
	for j := range prev {
		prev[j] = j
	}

	for i := 1; i <= len(runesA); i++ {
		cur := make([]int, len(runesB)+1)
		cur[0] = i
		for j := 1; j <= len(runesB); j++ {
			cost := 1
			if runesA[i-1] == runesB[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}

	return prev[len(runesB)]
}

// similarNameHelp returns a "did you mean" help line, or nil when no name is close.
// kindWord is the noun for the suggestion, such as "node" or "inport".
func similarNameHelp(kindWord, name string, candidates []string) []string {
	closest, ok := closestName(name, candidates)
	if !ok {
		return nil
	}
	return []string{fmt.Sprintf("%s %s with a similar name exists: %#q", article(kindWord), kindWord, closest)}
}

// similarOrListHelp suggests the candidate with a name similar to name or,
// when none is similar, lists all candidates. Use it where the candidates are
// few and all valid, such as the tags of a union or the fields of a struct.
func similarOrListHelp(kindWord, name string, candidates []string) []string {
	if help := similarNameHelp(kindWord, name, candidates); help != nil {
		return help
	}
	if len(candidates) == 0 {
		return nil
	}
	quoted := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		quoted = append(quoted, "`"+candidate+"`")
	}
	return []string{fmt.Sprintf("use one of the %ss: %s", kindWord, strings.Join(quoted, ", "))}
}

// entityKindWord is the user-facing noun for an entity kind.
func entityKindWord(kind src.EntityKind) string {
	switch kind {
	case src.ComponentEntity:
		return "component"
	case src.InterfaceEntity:
		return "interface"
	case src.ConstEntity:
		return "constant"
	case src.TypeEntity:
		return "type"
	}
	return "entity"
}

// entityLookupError words a failed scope lookup of the entity reference ref.
// usage is the noun the use site implies, such as "component" or "constant";
// it is used when the entity does not exist. Suggestions are limited to
// entities of the given kinds, or all kinds when none is given.
func entityLookupError(
	err error,
	ref *core.EntityRef,
	usage string,
	wantKinds ...src.EntityKind,
) *compiler.Error {
	var lookupErr *src.LookupError
	if !errors.As(err, &lookupErr) {
		return &compiler.Error{Message: err.Error(), Meta: &ref.Meta}
	}

	nameMeta := entityRefNameMeta(ref)
	pkgMeta := entityRefPkgMeta(ref)

	switch lookupErr.Kind {
	case src.LookupUnknownImport:
		candidates := lookupErr.Candidates()
		aliases := make([]string, 0, len(candidates))
		for _, candidate := range candidates {
			aliases = append(aliases, candidate.Name)
		}
		return &compiler.Error{
			Message: fmt.Sprintf("package %#q is not imported", lookupErr.Name),
			Note:    "A package must be imported before its entities can be used.",
			Help:    similarNameHelp("package", lookupErr.Name, aliases),
			Meta:    &pkgMeta,
		}
	case src.LookupUnknownPackage:
		return &compiler.Error{
			Message: fmt.Sprintf("package %#q does not exist", lookupErr.Name),
			Meta:    &pkgMeta,
		}
	case src.LookupNotPublic:
		return &compiler.Error{
			Message: fmt.Sprintf(
				"%s %#q is not public in package %#q",
				entityKindWord(lookupErr.Found), ref.Name, ref.Pkg,
			),
			Note: "Only public entities can be used from other packages.",
			Meta: &nameMeta,
		}
	case src.LookupWrongKind:
		return &compiler.Error{
			Message: fmt.Sprintf(
				"%#q is a %s, not a %s",
				ref.String(), entityKindWord(lookupErr.Found), usage,
			),
			Meta: &nameMeta,
		}
	case src.LookupUnknownEntity:
		message := fmt.Sprintf("%s %#q is not defined", usage, ref.Name)
		if ref.Pkg != "" {
			message += fmt.Sprintf(" in package %#q", ref.Pkg)
		}
		return &compiler.Error{
			Message: message,
			Help:    similarEntityHelp(ref.Name, lookupErr.Candidates(), wantKinds),
			Meta:    &nameMeta,
		}
	}

	return &compiler.Error{Message: err.Error(), Meta: &ref.Meta}
}

// similarEntityHelp suggests the closest entity of one of the wanted kinds.
// The noun in the suggestion is the kind of the suggested entity.
func similarEntityHelp(name string, candidates []src.Candidate, wantKinds []src.EntityKind) []string {
	byName := make(map[string]src.EntityKind, len(candidates))
	names := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if len(wantKinds) > 0 && !containsKind(wantKinds, candidate.Kind) {
			continue
		}
		if _, dup := byName[candidate.Name]; dup {
			continue
		}
		byName[candidate.Name] = candidate.Kind
		names = append(names, candidate.Name)
	}

	closest, ok := closestName(name, names)
	if !ok {
		return nil
	}
	kindWord := entityKindWord(byName[closest])
	return []string{fmt.Sprintf(
		"%s %s with a similar name exists: %#q", article(kindWord), kindWord, closest,
	)}
}

func containsKind(kinds []src.EntityKind, kind src.EntityKind) bool {
	return slices.Contains(kinds, kind)
}

// unknownNodeError reports a port address whose node is not declared.
func unknownNodeError(portAddr *src.PortAddr, nodes map[string]src.Node) *compiler.Error {
	meta := portAddrNodeMeta(portAddr)
	return &compiler.Error{
		Message: fmt.Sprintf("node %#q is not defined", portAddr.Node),
		Help:    similarNameHelp("node", portAddr.Node, slices.Sorted(maps.Keys(nodes))),
		Meta:    &meta,
	}
}

// unknownPortError reports a port address whose port the node does not have.
// owner is where the port was looked up, such as "node `println`" or "this component".
// kindWord is "inport" or "outport".
func unknownPortError(
	portAddr *src.PortAddr,
	owner, kindWord string,
	ports map[string]src.Port,
) *compiler.Error {
	meta := portAddrPortMeta(portAddr)
	return &compiler.Error{
		Message: fmt.Sprintf("%s has no %s %#q", owner, kindWord, portAddr.Port),
		Help:    similarNameHelp(kindWord, portAddr.Port, slices.Sorted(maps.Keys(ports))),
		Meta:    &meta,
	}
}

// subMeta returns the meta of a token inside meta's single-line text, given as
// a rune offset and length. The original meta is returned when the text is unknown.
func subMeta(meta *core.Meta, offset, length int) core.Meta {
	if meta.Text == "" || meta.Start.Line == 0 {
		return *meta
	}
	sub := *meta
	start := meta.Start
	start.Column += offset
	stop := start
	stop.Column += length
	sub.Start = start
	sub.Stop = stop
	return sub
}

func entityRefPkgMeta(ref *core.EntityRef) core.Meta {
	if ref.Pkg == "" || !strings.HasPrefix(ref.Meta.Text, ref.Pkg+".") {
		return ref.Meta
	}
	return subMeta(&ref.Meta, 0, utf8.RuneCountInString(ref.Pkg))
}

func entityRefNameMeta(ref *core.EntityRef) core.Meta {
	if ref.Meta.Text != ref.String() {
		return ref.Meta
	}
	offset := 0
	if ref.Pkg != "" {
		offset = utf8.RuneCountInString(ref.Pkg) + 1
	}
	return subMeta(&ref.Meta, offset, utf8.RuneCountInString(ref.Name))
}

func portAddrNodeMeta(portAddr *src.PortAddr) core.Meta {
	if !strings.HasPrefix(portAddr.Meta.Text, portAddr.Node) {
		return portAddr.Meta
	}
	return subMeta(&portAddr.Meta, 0, utf8.RuneCountInString(portAddr.Node))
}

func portAddrPortMeta(portAddr *src.PortAddr) core.Meta {
	text := portAddr.Meta.Text
	colon := strings.Index(text, ":")
	if colon < 0 || !strings.HasPrefix(text[colon+1:], portAddr.Port) {
		return portAddr.Meta
	}
	return subMeta(&portAddr.Meta, utf8.RuneCountInString(text[:colon+1]), utf8.RuneCountInString(portAddr.Port))
}
