package irgen

import (
	"errors"
	"fmt"
	"maps"

	"github.com/nevalang/neva/internal/compiler/ir"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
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

// emitFuncCall lowers one native #extern call and, when port-type emission is
// enabled, records the resolved types of its non-any outports.
//
//nolint:gocritic // Nodes, components, and scopes are passed by value across IR lowering.
func (g Generator) emitFuncCall(
	runtimeFuncRef string,
	node src.Node,
	version src.Component,
	inportAddrs []ir.PortAddr,
	outportAddrs []ir.PortAddr,
	callerScope src.Scope,
	componentScope src.Scope,
	result *ir.Program,
) {
	cfgMsg, err := g.getConfigMsg(node, version, callerScope, componentScope)
	if err != nil {
		panic(err)
	}
	if g.options.PortTypes {
		if err := g.collectOutportTypes(node, version, outportAddrs, componentScope, result); err != nil {
			panic(err)
		}
	}
	result.Funcs = append(result.Funcs, ir.FuncCall{
		Ref: runtimeFuncRef,
		IO: ir.FuncIO{
			In:  inportAddrs,
			Out: outportAddrs,
		},
		Msg: cfgMsg,
	})
}

// typeArgsWithConstraints maps a generic declaration's parameters to the type
// arguments of one concrete use, falling back to each parameter's constraint
// (or any) when a caller omitted explicit type arguments.
func typeArgsWithConstraints(params []ts.Param, args []ts.Expr) map[string]ts.Expr {
	byParam := make(map[string]ts.Expr, len(params))
	for index := range params {
		if index < len(args) {
			byParam[params[index].Name] = args[index]
			continue
		}
		constr := params[index].Constr
		if constr.Inst == nil && constr.Lit == nil {
			constr = ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "any"}}}
		}
		byParam[params[index].Name] = constr
	}
	return byParam
}

// collectOutportTypes lowers the declared Neva type of every non-any outport
// on a native #extern call into result.PortTypes.
//
//nolint:gocritic // Nodes, components, and scopes are passed by value across IR lowering.
func (Generator) collectOutportTypes(
	node src.Node,
	component src.Component,
	outportAddrs []ir.PortAddr,
	componentScope src.Scope,
	result *ir.Program,
) error {
	params := component.TypeParams.Params
	byParam := typeArgsWithConstraints(params, node.TypeArgs)

	for _, addr := range outportAddrs {
		portKey := ir.PortAddr{Path: addr.Path, Port: addr.Port}
		if _, exists := result.PortTypes[portKey]; exists {
			continue
		}

		port, ok := component.IO.Out[addr.Port]
		if !ok {
			return fmt.Errorf("outport %q not found on component %s", addr.Port, node.EntityRef.String())
		}

		instantiated := ts.InstantiateTypeParams(
			ts.ReferTypeParams(port.TypeExpr, params),
			byParam,
		)
		msg, err := reflectTypeMessage(instantiated, componentScope)
		if err != nil {
			return fmt.Errorf("lower outport %s type: %w", portKey.String(), err)
		}
		if isAnyReflectTypeMessage(msg) {
			continue
		}
		result.PortTypes[portKey] = msg
	}
	return nil
}

// collectRootInportTypes lowers the root component's start port type when it is
// a single non-any inport (for example, a single-input library export).
//
//nolint:gocritic // Components and scopes are passed by value across IR lowering.
func (Generator) collectRootInportTypes(
	component src.Component,
	rootTypeArgs []ts.Expr,
	componentScope src.Scope,
	result *ir.Program,
) error {
	if len(component.IO.In) != 1 {
		return nil
	}

	params := component.TypeParams.Params
	byParam := typeArgsWithConstraints(params, rootTypeArgs)

	for portName, port := range component.IO.In {
		instantiated := ts.InstantiateTypeParams(
			ts.ReferTypeParams(port.TypeExpr, params),
			byParam,
		)
		msg, err := reflectTypeMessage(instantiated, componentScope)
		if err != nil {
			return fmt.Errorf("lower root inport %q type: %w", portName, err)
		}
		if isAnyReflectTypeMessage(msg) {
			return nil
		}
		result.PortTypes[ir.PortAddr{Path: "in", Port: "start"}] = msg
	}
	return nil
}

func isAnyReflectTypeMessage(msg *ir.Message) bool {
	return msg != nil &&
		msg.Type == ir.MsgTypeList &&
		len(msg.List) == 1 &&
		msg.List[0].Type == ir.MsgTypeUnion &&
		msg.List[0].Union.Tag == "Any"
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
