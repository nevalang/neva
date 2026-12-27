package ast

import (
	"cmp"
	"fmt"
	"slices"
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
	// Name is the candidate's identifier or import alias.
	Name string
	// Kind is the candidate's entity kind; empty for import alias candidates.
	Kind EntityKind
}

// LookupError is a typed failure of scope lookup. It carries data only: the
// analyzer, which knows the context, writes the user-facing text.
type LookupError struct {
	// imports holds the file's imports, used to collect alias candidates for LookupUnknownImport.
	imports map[string]Import
	// pkg is the target package (or std/builtin for local lookups) searched for entity candidates.
	pkg Package
	// curPkg is the caller's package, included alongside std/builtin for local lookup candidates.
	curPkg Package

	// Kind classifies why the scope lookup failed.
	Kind LookupErrorKind
	// Name is the entity name, or the package alias for LookupUnknownImport.
	Name string
	// Pkg is the package alias as written in the source; empty for a local name.
	Pkg string
	// Found is the kind of the entity that exists, for LookupWrongKind and LookupNotPublic.
	Found EntityKind

	// candidates caches the sorted candidate list populated lazily by Candidates.
	candidates []Candidate
	// pkgOnlyPublic restricts candidates collected from pkg to exported entities.
	pkgOnlyPublic bool
	// candidatesDone records whether lazy candidate collection has already run.
	candidatesDone bool
}

// Candidates returns the names visible at the failed lookup, sorted by name.
// Collection is deferred until this method is called so lookup probes that
// discard misses (for example type-parameter checks) do no iteration or sorting.
func (e *LookupError) Candidates() []Candidate {
	if e.candidatesDone {
		return e.candidates
	}
	e.candidatesDone = true

	if len(e.imports) > 0 {
		aliases := make([]Candidate, 0, len(e.imports))
		for alias := range e.imports {
			aliases = append(aliases, Candidate{Name: alias})
		}
		e.candidates = sortCandidates(aliases)
		return e.candidates
	}

	if len(e.curPkg) == 0 && len(e.pkg) == 0 {
		return nil
	}

	var cands []Candidate
	if len(e.curPkg) > 0 {
		cands = e.curPkg.appendCandidates(cands, false)
	}
	if len(e.pkg) > 0 {
		cands = e.pkg.appendCandidates(cands, e.pkgOnlyPublic)
	}
	e.candidates = sortCandidates(cands)
	return e.candidates
}

// Error is a plain description for callers that are not analyzer diagnostics.
func (e *LookupError) Error() string {
	switch e.Kind {
	case LookupUnknownImport:
		return fmt.Sprintf("import not found: %v", e.Name)
	case LookupUnknownPackage:
		return fmt.Sprintf("package not found: %v", e.Name)
	case LookupNotPublic:
		return fmt.Sprintf("entity is not public: %v", e.Name)
	case LookupWrongKind:
		return fmt.Sprintf("entity %v is %v", e.Name, e.Found)
	case LookupUnknownEntity:
		return fmt.Sprintf("entity not found: %v", e.Name)
	}
	return fmt.Sprintf("lookup failed: %v", e.Name)
}

// appendCandidates appends entities of the package, optionally only the public ones.
func (pkg Package) appendCandidates(out []Candidate, onlyPublic bool) []Candidate {
	for _, file := range pkg {
		for name := range file.Entities {
			if onlyPublic && !file.Entities[name].IsPublic {
				continue
			}
			out = append(out, Candidate{Name: name, Kind: file.Entities[name].Kind})
		}
	}
	return out
}

func sortCandidates(cands []Candidate) []Candidate {
	slices.SortStableFunc(cands, func(a, b Candidate) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return cands
}
