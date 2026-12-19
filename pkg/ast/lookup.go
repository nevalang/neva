package ast

import (
	"fmt"
	"sort"
)

// LookupErrorKind says why a name used in the program could not be resolved.
type LookupErrorKind string

const (
	// LookupUnknownImport means the package alias is not imported in the file.
	LookupUnknownImport LookupErrorKind = "unknown_import"
	// LookupUnknownPackage means the imported package does not exist in its module.
	LookupUnknownPackage LookupErrorKind = "unknown_package"
	// LookupUnknownEntity means the package has no entity with that name.
	LookupUnknownEntity LookupErrorKind = "unknown_entity"
	// LookupNotPublic means the entity exists in another package but is not public.
	LookupNotPublic LookupErrorKind = "not_public"
	// LookupWrongKind means the entity exists but is not of the expected kind.
	LookupWrongKind LookupErrorKind = "wrong_kind"
)

// Candidate is a name that was visible at the failed lookup.
// The analyzer uses candidates to suggest similar names.
type Candidate struct {
	Name string
	Kind EntityKind
}

// LookupError is a typed failure of scope lookup. It carries data only: the
// analyzer, which knows the context, writes the user-facing text.
type LookupError struct {
	Kind LookupErrorKind
	// Name is the entity name, or the package alias for LookupUnknownImport.
	Name string
	// Pkg is the package alias as written in the source; empty for a local name.
	Pkg string
	// Found is the kind of the entity that exists, for LookupWrongKind and LookupNotPublic.
	Found EntityKind
	// Expected is the kind the caller asked for, for LookupWrongKind.
	// TODO: drop once the analyzer words wrong-kind errors itself.
	Expected EntityKind
	// Candidates are the names visible at the failed lookup, sorted by name.
	Candidates []Candidate
}

// Error is a plain description for callers that are not analyzer diagnostics.
func (e *LookupError) Error() string {
	switch e.Kind {
	case LookupUnknownImport:
		return fmt.Sprintf("import not found: %v", e.Name)
	case LookupUnknownPackage:
		return fmt.Sprintf("package not found: %v", e.Name)
	case LookupNotPublic:
		return "entity is not public"
	case LookupWrongKind:
		expected := "constant"
		if e.Expected == ComponentEntity {
			expected = "component"
		}
		return fmt.Sprintf("entity is not a %v: %v", expected, e.Found)
	case LookupUnknownEntity:
		return fmt.Sprintf("entity not found: %v", e.Name)
	}
	return fmt.Sprintf("lookup failed: %v", e.Name)
}

// candidates lists entities of the package, optionally only the public ones.
func (pkg Package) candidates(onlyPublic bool) []Candidate {
	var out []Candidate
	for res := range pkg.Entities() {
		if onlyPublic && !res.Entity.IsPublic {
			continue
		}
		out = append(out, Candidate{Name: res.EntityName, Kind: res.Entity.Kind})
	}
	return out
}

func sortCandidates(cands []Candidate) []Candidate {
	sort.Slice(cands, func(i, j int) bool { return cands[i].Name < cands[j].Name })
	return cands
}
