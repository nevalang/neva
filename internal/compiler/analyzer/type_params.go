package analyzer

import (
	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
)

// keepNodeTypeParams returns analyzed nodes whose type arguments still refer
// to the enclosing component's type parameters.
//
// Node and network checks resolve a parameter to its constraint, which erases
// the parameter: inside Wrap<U>, the node Trace<U> is checked as Trace<any>.
// That is sound for checking, but later stages must see Trace<U> so that each
// concrete use of Wrap instantiates its nodes with its own type arguments.
//
//nolint:gocritic // Analyzer pipeline values are passed by value consistently.
func (a Analyzer) keepNodeTypeParams(
	sourceNodes map[string]src.Node,
	analyzedNodes map[string]src.Node,
	params []ts.Param,
	scope src.Scope,
) (map[string]src.Node, *compiler.Error) {
	if len(params) == 0 {
		return analyzedNodes, nil
	}

	result := make(map[string]src.Node, len(analyzedNodes))
	for name, analyzed := range analyzedNodes {
		node, err := a.keepTypeParamsInNode(sourceNodes[name], analyzed, params, scope)
		if err != nil {
			return nil, err
		}
		result[name] = node
	}
	return result, nil
}

//nolint:gocritic // Analyzer pipeline values are passed by value consistently.
func (a Analyzer) keepTypeParamsInNode(
	source src.Node,
	analyzed src.Node,
	params []ts.Param,
	scope src.Scope,
) (src.Node, *compiler.Error) {
	if len(source.TypeArgs) != 0 {
		referred := make([]ts.Expr, len(source.TypeArgs))
		for i := range source.TypeArgs {
			referred[i] = ts.ReferTypeParams(source.TypeArgs[i], params)
		}
		// Arguments were already checked with parameter constraints, so this
		// pass only resolves names and keeps parameter references symbolic.
		resolved, err := a.resolver.ResolveExprsWithFrame(referred, map[string]ts.Def{}, scope)
		if err != nil {
			return src.Node{}, &compiler.Error{
				Message: err.Error(),
				Meta:    &source.Meta,
			}
		}
		analyzed.TypeArgs = resolved
	}

	if len(analyzed.DIArgs) == 0 {
		return analyzed, nil
	}
	deps := make(map[string]src.Node, len(analyzed.DIArgs))
	for name, dep := range analyzed.DIArgs {
		kept, err := a.keepTypeParamsInNode(source.DIArgs[name], dep, params, scope)
		if err != nil {
			return src.Node{}, err
		}
		deps[name] = kept
	}
	analyzed.DIArgs = deps
	return analyzed, nil
}
