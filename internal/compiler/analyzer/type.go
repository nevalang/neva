package analyzer

import (
	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
)

type analyzeTypeDefParams struct {
	allowEmptyBody bool
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzeType(def ts.Def, scope src.Scope, params analyzeTypeDefParams) (ts.Def, *compiler.Error) {
	if !params.allowEmptyBody && def.BodyExpr == nil {
		meta := def.Meta
		return ts.Def{}, &compiler.Error{
			Message: "Type definition must have non-empty body",
			Meta:    &meta,
		}
	}

	// Params are resolved first. Their frame is then used to resolve the body, so that every
	// reference in the definition must exist in scope even if the type is never used.
	// Resolved body is not stored: it is resolved again, with args, wherever the type is referred to.
	resolvedParams, frame, err := a.resolver.ResolveParams(def.Params, scope)
	if err != nil {
		meta := def.Meta
		return ts.Def{}, &compiler.Error{
			Message: err.Error(),
			Meta:    &meta,
		}
	}

	if def.BodyExpr != nil {
		if _, err := a.resolver.ResolveExprWithFrame(*def.BodyExpr, frame, scope); err != nil {
			meta := def.BodyExpr.Meta
			return ts.Def{}, &compiler.Error{
				Message: err.Error(),
				Meta:    &meta,
			}
		}
	}

	return ts.Def{
		Params:   resolvedParams,
		BodyExpr: def.BodyExpr,
		Meta:     def.Meta,
	}, nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzeTypeExpr(expr ts.Expr, scope src.Scope) (ts.Expr, *compiler.Error) {
	resolvedExpr, err := a.resolver.ResolveExpr(expr, scope)
	if err != nil {
		meta := expr.Meta
		return ts.Expr{}, &compiler.Error{
			Message: err.Error(),
			Meta:    &meta,
		}
	}
	return resolvedExpr, nil
}

func (a Analyzer) analyzeTypeParams(
	params []ts.Param,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (
	[]ts.Param,
	*compiler.Error,
) {
	resolvedParams, _, err := a.resolver.ResolveParams(params, scope)
	if err != nil {
		return nil, &compiler.Error{
			Message: err.Error(),
		}
	}
	return resolvedParams, nil
}
