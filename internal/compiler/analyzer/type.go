package analyzer

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

type analyzeTypeDefParams struct {
	allowEmptyBody bool
	name           string // Optional: the defined type's name, for diagnostics.
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzeType(def ts.Def, scope src.Scope, params analyzeTypeDefParams) (ts.Def, *compiler.Error) {
	if !params.allowEmptyBody && def.BodyExpr == nil {
		meta := def.Meta
		result := &compiler.Error{
			Message: "type definition has no body",
			Note:    "Only base types of the standard library can be declared without a body.",
			Meta:    &meta,
		}
		if params.name != "" {
			result.Message = fmt.Sprintf("type %#q has no body", params.name)
			result.Help = []string{fmt.Sprintf("write the type after the name: `type %s int`", params.name)}
		}
		return ts.Def{}, result
	}

	// Params are resolved first. Their frame is then used to resolve the body, so that every
	// reference in the definition must exist in scope even if the type is never used.
	// Resolved body is not stored: it is resolved again, with args, wherever the type is referred to.
	resolvedParams, frame, err := a.resolver.ResolveParams(def.Params, scope)
	if err != nil {
		return ts.Def{}, typeResolutionError(err, def.Meta)
	}

	if def.BodyExpr != nil {
		if _, err := a.resolver.ResolveExprWithFrame(*def.BodyExpr, frame, scope); err != nil {
			return ts.Def{}, typeResolutionError(err, def.BodyExpr.Meta)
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
		return ts.Expr{}, typeResolutionError(err, expr.Meta)
	}
	return resolvedExpr, nil
}

func (a Analyzer) analyzeTypeParams(
	params []ts.Param,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // Meta is a small value object throughout the analyzer.
	fallback core.Meta,
) (
	[]ts.Param,
	*compiler.Error,
) {
	resolvedParams, _, err := a.resolver.ResolveParams(params, scope)
	if err != nil {
		return nil, typeResolutionError(err, fallback)
	}
	return resolvedParams, nil
}
