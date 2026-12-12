package irgen

import (
	"errors"
	"maps"

	"github.com/nevalang/neva/internal/compiler/ir"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
)

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (Generator) getFuncRef(versions []src.Component, node src.Node) (string, src.Component) {
	var version src.Component
	if len(versions) == 1 {
		version = versions[0]
	} else {
		version = versions[*node.OverloadIndex]
	}

	extern, hasExtern := version.Directives.Find(src.DirectiveKindExtern)
	if !hasExtern {
		return "", version
	}

	return extern.Extern.Ref, version
}

// getConfigMsg lowers the one static configuration producer of an extern call.
// A node-level #bind supplies an ordinary constant. A component-level
// #bind_type supplies the TypeExpr instantiated with this node's type
// arguments as a std/reflect.Type-shaped message.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (Generator) getConfigMsg(
	node src.Node,
	component src.Component,
	callerScope src.Scope,
	componentScope src.Scope,
) (*ir.Message, error) {
	bind, hasBind := node.Directives.Find(src.DirectiveKindBind)
	bindType, hasBindType := component.Directives.Find(src.DirectiveKindBindType)

	switch {
	case hasBind && hasBindType:
		return nil, errors.New("analyzer invariant violated: extern node has both #bind and #bind_type")
	case hasBind:
		entity, location, err := callerScope.Entity(bind.Bind.ConstRef)
		if err != nil {
			//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			return nil, err
		}

		return getIRMsgBySrcRef(
			entity.Const.Value,
			callerScope.Relocate(location),
			entity.Const.TypeExpr,
		)
	case hasBindType:
		params := component.TypeParams.Params
		boundType := ts.InstantiateTypeParams(
			ts.ReferTypeParams(bindType.BindType.TypeExpr, params),
			typeArgsByParam(params, node.TypeArgs),
		)
		return reflectTypeMessage(boundType, componentScope)
	default:
		//nolint:nilnil // nil config is expected when no directive produces it
		return nil, nil
	}
}

// typeArgsByParam maps a generic declaration's parameters to the type
// arguments of one concrete use.
func typeArgsByParam(params []ts.Param, args []ts.Expr) map[string]ts.Expr {
	byParam := make(map[string]ts.Expr, len(params))
	for i := range params {
		if i < len(args) {
			byParam[params[i].Name] = args[i]
		}
	}
	return byParam
}

// instantiateNode replaces the parent's type-parameter references in node's
// type arguments, including dependency-injected nodes, with typeArgs.
//
//nolint:gocritic // Nodes are AST values and are copied on purpose.
func instantiateNode(node src.Node, typeArgs map[string]ts.Expr) src.Node {
	if len(typeArgs) == 0 {
		return node
	}

	if len(node.TypeArgs) != 0 {
		args := make([]ts.Expr, len(node.TypeArgs))
		for i := range node.TypeArgs {
			args[i] = ts.InstantiateTypeParams(node.TypeArgs[i], typeArgs)
		}
		node.TypeArgs = args
	}

	if node.DIArgs != nil {
		deps := maps.Clone(node.DIArgs)
		for name, dep := range deps {
			deps[name] = instantiateNode(dep, typeArgs)
		}
		node.DIArgs = deps
	}

	return node
}
