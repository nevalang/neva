package analyzer

import (
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
)

// writtenNodeTypeArgs returns analyzed nodes with their type arguments as
// written in source.
//
// Node and network checks resolve type arguments: named types are expanded
// into their bodies, and the component's type parameters are replaced by
// their constraints. That view is right for checking, but it loses what later
// stages need: a type's name, which keeps a recursive type finite, and the
// type parameters, which each concrete use of the component instantiates with
// its own type arguments. A later stage that needs a type's structure resolves
// it through the type system.
func writtenNodeTypeArgs(
	sourceNodes map[string]src.Node,
	analyzedNodes map[string]src.Node,
	params []ts.Param,
) map[string]src.Node {
	result := make(map[string]src.Node, len(analyzedNodes))
	for name := range analyzedNodes {
		result[name] = writtenTypeArgsInNode(sourceNodes[name], analyzedNodes[name], params)
	}
	return result
}

//nolint:gocritic // Analyzer pipeline values are passed by value consistently.
func writtenTypeArgsInNode(source src.Node, analyzed src.Node, params []ts.Param) src.Node {
	if len(source.TypeArgs) != 0 {
		written := make([]ts.Expr, len(source.TypeArgs))
		for i := range source.TypeArgs {
			// Source code cannot refer to a type parameter symbolically, so
			// names of the component's parameters become such references.
			written[i] = ts.ReferTypeParams(source.TypeArgs[i], params)
		}
		analyzed.TypeArgs = written
	}

	if len(analyzed.DIArgs) == 0 {
		return analyzed
	}
	deps := make(map[string]src.Node, len(analyzed.DIArgs))
	for name, dep := range analyzed.DIArgs {
		deps[name] = writtenTypeArgsInNode(source.DIArgs[name], dep, params)
	}
	analyzed.DIArgs = deps
	return analyzed
}
