package typesystem

import "github.com/nevalang/neva/pkg/core"

// typeParamPkg is the package of a symbolic type-parameter reference. Source
// code cannot spell it, so such a reference never collides with a declared type
// in whatever scope a resolver looks it up.
const typeParamPkg = "$typeparam"

// TypeParamRef returns a symbolic reference to the type parameter name of the
// enclosing generic declaration. The resolver keeps it as is, so a resolved
// expression can still be instantiated later with InstantiateTypeParams.
func TypeParamRef(name string) Expr {
	return Expr{Inst: &InstExpr{Ref: core.EntityRef{Pkg: typeParamPkg, Name: name}}}
}

// IsTypeParamRef reports whether ref is a symbolic type-parameter reference.
//
//nolint:gocritic // EntityRef is a value object throughout the type system.
func IsTypeParamRef(ref core.EntityRef) bool {
	return ref.Pkg == typeParamPkg
}

// ReferTypeParams rewrites source-level references to params in expr into
// symbolic type-parameter references. Inside a generic declaration a parameter
// shadows any declared type with the same name, so every unqualified
// argument-free reference to a parameter name is a parameter reference.
//
//nolint:gocritic // Expr is a value object throughout the type system.
func ReferTypeParams(expr Expr, params []Param) Expr {
	if len(params) == 0 {
		return expr
	}
	names := make(map[string]struct{}, len(params))
	for i := range params {
		names[params[i].Name] = struct{}{}
	}
	return substitute(expr, func(ref core.EntityRef) (Expr, bool) {
		if ref.Pkg != "" {
			return Expr{}, false
		}
		if _, ok := names[ref.Name]; !ok {
			return Expr{}, false
		}
		return TypeParamRef(ref.Name), true
	})
}

// InstantiateTypeParams replaces symbolic type-parameter references in expr
// with args. Inserted arguments are not traversed again, so the references
// inside them keep the meaning they had where they were resolved.
//
//nolint:gocritic // Expr is a value object throughout the type system.
func InstantiateTypeParams(expr Expr, args map[string]Expr) Expr {
	if len(args) == 0 {
		return expr
	}
	return substitute(expr, func(ref core.EntityRef) (Expr, bool) {
		if !IsTypeParamRef(ref) {
			return Expr{}, false
		}
		arg, ok := args[ref.Name]
		return arg, ok
	})
}

// HasTypeParamRefs reports whether expr still refers to a type parameter.
//
//nolint:gocritic // Expr is a value object throughout the type system.
func HasTypeParamRefs(expr Expr) bool {
	found := false
	substitute(expr, func(ref core.EntityRef) (Expr, bool) {
		if IsTypeParamRef(ref) {
			found = true
		}
		return Expr{}, false
	})
	return found
}

// substitute replaces every argument-free reference for which replace returns
// true, and keeps the rest of expr, including source metadata, unchanged.
//
//nolint:gocritic // Expr is a value object throughout the type system.
func substitute(expr Expr, replace func(core.EntityRef) (Expr, bool)) Expr {
	if expr.Inst != nil {
		return substituteInst(expr, replace)
	}

	switch expr.Lit.Type() {
	case StructLitType:
		fields := make(map[string]Expr, len(expr.Lit.Struct))
		for name, field := range expr.Lit.Struct {
			fields[name] = substitute(field, replace)
		}
		return Expr{Lit: &LitExpr{Struct: fields}, Meta: expr.Meta}
	case UnionLitType:
		tags := make(map[string]*Expr, len(expr.Lit.Union))
		for tag, data := range expr.Lit.Union {
			if data != nil {
				substituted := substitute(*data, replace)
				data = &substituted
			}
			tags[tag] = data
		}
		return Expr{Lit: &LitExpr{Union: tags}, Meta: expr.Meta}
	case EmptyLitType:
		return expr
	default:
		return expr
	}
}

//nolint:gocritic // Expr is a value object throughout the type system.
func substituteInst(expr Expr, replace func(core.EntityRef) (Expr, bool)) Expr {
	if len(expr.Inst.Args) == 0 {
		if replacement, ok := replace(expr.Inst.Ref); ok {
			return replacement
		}
		return expr
	}
	args := make([]Expr, len(expr.Inst.Args))
	for i := range expr.Inst.Args {
		args[i] = substitute(expr.Inst.Args[i], replace)
	}
	return Expr{Inst: &InstExpr{Ref: expr.Inst.Ref, Args: args}, Meta: expr.Meta}
}
