package typesystem

import (
	"maps"
	"slices"
)

type Validator struct{}

// ValidateDef makes sure that type supports recursion only if it's base type and that parameters are valid
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (v Validator) ValidateDef(def Def) error {
	if err := v.CheckParamUnique(def.Params); err != nil {
		return &Error{Kind: ErrParams, Cause: err}
	}
	return nil
}

// CheckParamUnique doesn't validate constraints, only ensures uniqueness
func (v Validator) CheckParamUnique(params []Param) error {
	seen := make(map[string]struct{}, len(params))
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, param := range params {
		if _, ok := seen[param.Name]; ok {
			return &Error{Kind: ErrParamDuplicate, Name: param.Name}
		}
		seen[param.Name] = struct{}{}
	}
	return nil
}

// Validate makes shallow validation of expr.
// It checks that it's inst or literal, not both and not neither; All insts are valid by default;
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (v Validator) Validate(expr Expr) error {
	if expr.Lit.Empty() == (expr.Inst == nil) {
		return &Error{Kind: ErrExprMustBeInstOrLit, Got: &expr}
	}

	if expr.Inst != nil || expr.Lit.Type() == StructLitType {
		return nil
	}

	if expr.Lit.Type() == UnionLitType {
		for _, tag := range slices.Sorted(maps.Keys(expr.Lit.Union)) {
			tagExpr := expr.Lit.Union[tag]
			if tagExpr == nil {
				continue
			}
			if err := v.Validate(*tagExpr); err != nil {
				return &Error{Kind: ErrUnionTagType, Name: tag, Got: tagExpr, Cause: err}
			}
		}
	}

	return nil
}
