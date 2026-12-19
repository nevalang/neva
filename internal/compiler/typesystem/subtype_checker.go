package typesystem

import (
	"maps"
	"slices"

	"github.com/nevalang/neva/pkg/core"
)

type SubtypeChecker struct {
	// TODO figure out if it's possible not to use recursion terminator and pass flags from outside
	terminator recursionTerminator
}

type TerminatorParams struct {
	Scope                        Scope
	SubtypeTrace, SupertypeTrace Trace
}

// Check checks whether subtype is a subtype of supertype. Both subtype and supertype must be resolved.
// It also takes traces for those expressions and scope to handle recursive types.
func (s SubtypeChecker) Check(
	//nolint:gocritic // Expr and TerminatorParams are value objects in the checker API.
	expr,
	constr Expr,
	//nolint:gocritic // Expr and TerminatorParams are value objects in the checker API.
	params TerminatorParams,
) error {
	if params.Scope.IsTopType(constr) {
		return nil
	}

	// The analyzer creates symbolic type-parameter references only in
	// expressions it has already checked with each parameter's constraint in
	// place of the parameter, so that check has already been done.
	if expr.Inst != nil && IsTypeParamRef(expr.Inst.Ref) {
		return nil
	}

	isConstraintInstance := constr.Lit.Empty()
	isExprInstance := expr.Lit.Empty()

	// if one is instance and other is literal, return ErrDiffKinds
	// this covers cases like: int vs union{foo, bar} or union{foo, bar} vs int
	if isExprInstance != isConstraintInstance {
		return &Error{Kind: ErrDiffKinds, Got: &expr, Want: &constr}
	}

	if isConstraintInstance { // both expr and constr are insts
		return s.checkInstSubtype(&expr, &constr, &params)
	}

	return s.checkLitSubtype(&expr, &constr, &params)
}

func (s SubtypeChecker) checkInstSubtype(expr, constr *Expr, params *TerminatorParams) error {
	isSubTypeRecursive, err := s.terminator.ShouldTerminate(params.SubtypeTrace, params.Scope)
	if err != nil {
		return &Error{Kind: ErrTerminator, Cause: err}
	}

	isSuperTypeRecursive, err := s.terminator.ShouldTerminate(params.SupertypeTrace, params.Scope)
	if err != nil {
		return &Error{Kind: ErrTerminator, Cause: err}
	}

	if isSubTypeRecursive && isSuperTypeRecursive { // e.g. t1 and t2 (with t1=list<t1> and t2=list<t2>)
		return nil // we sure that 'parent' (e.g. list) is same for previous recursive call
	}

	if expr.Inst.Ref.String() != constr.Inst.Ref.String() {
		return &Error{Kind: ErrDiffRefs, Got: expr, Want: constr}
	}

	if len(expr.Inst.Args) < len(constr.Inst.Args) {
		return &Error{
			Kind:      ErrArgsCount,
			Got:       expr,
			Want:      constr,
			GotCount:  len(expr.Inst.Args),
			WantCount: len(constr.Inst.Args),
		}
	}

	newTParams := s.getNewTerminatorParams(*params, expr.Inst.Ref, constr.Inst.Ref)
	for argIdx := range constr.Inst.Args {
		if err := s.Check(expr.Inst.Args[argIdx], constr.Inst.Args[argIdx], newTParams); err != nil {
			return &Error{
				Kind:  ErrArgNotSubtype,
				Name:  constr.Inst.Ref.String(),
				Got:   &expr.Inst.Args[argIdx],
				Want:  &constr.Inst.Args[argIdx],
				Cause: err,
			}
		}
	}

	return nil
}

func (s SubtypeChecker) checkLitSubtype(expr, constr *Expr, params *TerminatorParams) error {
	exprLitType := expr.Lit.Type()
	constrLitType := constr.Lit.Type()
	if constrLitType != UnionLitType && exprLitType != constrLitType { // if it's not union, expr must be same lit
		return &Error{Kind: ErrDiffLitTypes, Got: expr, Want: constr}
	}

	switch constrLitType {
	case EmptyLitType:
		return &Error{Kind: ErrDiffLitTypes, Got: expr, Want: constr}
	case UnionLitType:
		return s.checkUnionSubtype(expr, constr, params)
	case StructLitType:
		return s.checkStructSubtype(expr, constr, params)
	default:
		return nil
	}
}

func (s SubtypeChecker) checkUnionSubtype(expr, constr *Expr, params *TerminatorParams) error {
	// Both constraint and expression must be unions.
	// In a type-system where unions are tagged it's impossible to do otherwise.
	if expr.Lit == nil || expr.Lit.Union == nil {
		return &Error{Kind: ErrUnionArg, Got: expr, Want: constr}
	}

	// if both are unions, sub-type union must fit into super-type union
	if len(expr.Lit.Union) > len(constr.Lit.Union) {
		return &Error{
			Kind:      ErrUnionsLen,
			Got:       expr,
			Want:      constr,
			GotCount:  len(expr.Lit.Union),
			WantCount: len(constr.Lit.Union),
		}
	}

	// each tag in sub-type must exist in super-type,
	// and, if tags has type expressions,
	// then, the one from the sub-type must be subtype of the one from the super-type
	for _, tag := range slices.Sorted(maps.Keys(expr.Lit.Union)) {
		exprTagType := expr.Lit.Union[tag]
		constrTagType, ok := constr.Lit.Union[tag]
		if !ok {
			return &Error{Kind: ErrUnionTagNotFound, Name: tag, Got: expr, Want: constr}
		}

		// if both are tag-only (nil), no need to check further
		if exprTagType == nil && constrTagType == nil {
			continue
		}

		// A payload cannot be invented: a tag-only source is incompatible with
		// a destination that requires a payload.
		if exprTagType == nil {
			return &Error{Kind: ErrUnionTagPayload, Name: tag, Got: expr, Want: constr}
		}

		// A tag-only destination observes only the tag, so a source payload is
		// safely ignored, just as extra struct fields are safely ignored.
		if constrTagType == nil {
			continue
		}

		// both have types, check compatibility
		if err := s.Check(*exprTagType, *constrTagType, *params); err != nil {
			return &Error{Kind: ErrUnions, Name: tag, Got: exprTagType, Want: constrTagType, Cause: err}
		}
	}

	return nil
}

func (s SubtypeChecker) checkStructSubtype(expr, constr *Expr, params *TerminatorParams) error {
	// super type must fit into sub-type
	if len(expr.Lit.Struct) < len(constr.Lit.Struct) {
		return &Error{
			Kind:      ErrStructLen,
			Got:       expr,
			Want:      constr,
			GotCount:  len(expr.Lit.Struct),
			WantCount: len(constr.Lit.Struct),
		}
	}

	checkParams := *params
	// add virtual ref "struct" to trace to avoid direct recursion
	// e.g. recursive refs like error -> maybe<error>
	// but only if it's not already there
	if params.SubtypeTrace.cur.String() != "struct" && params.SupertypeTrace.String() != "struct" {
		checkParams = TerminatorParams{
			Scope:          params.Scope,
			SubtypeTrace:   NewTrace(&params.SubtypeTrace, core.EntityRef{Name: "struct"}),
			SupertypeTrace: NewTrace(&params.SupertypeTrace, core.EntityRef{Name: "struct"}),
		}
	}

	return s.checkStructFields(expr, constr, &checkParams)
}

func (s SubtypeChecker) checkStructFields(expr, constr *Expr, params *TerminatorParams) error {
	for _, constrFieldName := range slices.Sorted(maps.Keys(constr.Lit.Struct)) {
		constrField := constr.Lit.Struct[constrFieldName]
		exprField, ok := expr.Lit.Struct[constrFieldName]
		if !ok {
			return &Error{Kind: ErrStructNoField, Name: constrFieldName, Got: expr, Want: constr}
		}
		if err := s.Check(exprField, constrField, *params); err != nil {
			return &Error{
				Kind:  ErrStructField,
				Name:  constrFieldName,
				Got:   &exprField,
				Want:  &constrField,
				Cause: err,
			}
		}
	}

	return nil
}

//nolint:gocritic // TerminatorParams and EntityRef are value objects in the checker API.
func (SubtypeChecker) getNewTerminatorParams(
	old TerminatorParams,
	subRef, supRef core.EntityRef,
) TerminatorParams {
	newSubtypeTrace := Trace{
		prev: &old.SubtypeTrace,
		cur:  subRef,
	}
	newSupertypeTrace := Trace{
		prev: &old.SupertypeTrace,
		cur:  supRef,
	}
	newTParams := TerminatorParams{
		SubtypeTrace:   newSubtypeTrace,
		SupertypeTrace: newSupertypeTrace,
		Scope:          old.Scope,
	}
	return newTParams
}

func MustNewSubtypeChecker(terminator recursionTerminator) SubtypeChecker {
	if terminator == nil {
		panic("nil terminator")
	}
	return SubtypeChecker{
		terminator: terminator,
	}
}
