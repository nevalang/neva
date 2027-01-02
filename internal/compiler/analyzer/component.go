package analyzer

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
)

func (a Analyzer) analyzeComponent(
	componentName string,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	component src.Component,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (src.Component, *compiler.Error) {
	if err := validateDuplicateDirectives(component.Directives); err != nil {
		return src.Component{}, err
	}

	_, hasExtern := component.Directives.Find(src.DirectiveKindExtern)

	resolvedIface, err := a.analyzeInterface(
		component.Interface,
		scope,
		analyzeInterfaceParams{
			owner:              "component `" + componentName + "`",
			allowEmptyInports:  hasExtern,
			allowEmptyOutports: hasExtern,
		},
	)
	if err != nil {
		return src.Component{}, compiler.Error{
			Meta: &component.Meta,
		}.Wrap(err)
	}

	if err := a.validateComponentDirectives(component, resolvedIface, scope, hasExtern); err != nil {
		return src.Component{}, err
	}

	if hasExtern {
		if err := validateExternBody(componentName, &component); err != nil {
			return src.Component{}, err
		}
		return component, nil
	}

	resolvedNodes, nodesIfaces, hasGuard, err := a.analyzeNodes(
		componentName,
		resolvedIface,
		component.Nodes,
		component.Net,
		scope,
	)
	if err != nil {
		return src.Component{}, compiler.Error{
			Meta: &component.Meta,
		}.Wrap(err)
	}

	if len(component.Net) == 0 {
		return src.Component{}, &compiler.Error{
			Message: fmt.Sprintf("component %#q has no network", componentName),
			Note:    "A component that isn't `#extern` implements its behavior with a network of connections.",
			Help:    []string{"add connections after `---` to connect the ports of the component"},
			Meta:    &component.Meta,
		}
	}

	analyzedNet, err := a.analyzeNetwork(
		component.Net,
		resolvedIface,
		hasGuard,
		resolvedNodes,
		component.Nodes,
		nodesIfaces,
		scope,
	)
	if err != nil {
		return src.Component{}, compiler.Error{
			Meta: &component.Meta,
		}.Wrap(err)
	}

	return src.Component{
		Directives: component.Directives,
		Interface:  resolvedIface,
		Nodes:      writtenNodeTypeArgs(component.Nodes, resolvedNodes, resolvedIface.TypeParams.Params),
		Net:        analyzedNet,
		Meta:       component.Meta,
	}, nil
}

// validateExternBody rejects nodes and connections in an `#extern` component.
func validateExternBody(componentName string, component *src.Component) *compiler.Error {
	if len(component.Nodes) == 0 && len(component.Net) == 0 {
		return nil
	}
	externMeta := &component.Meta
	if directive, ok := component.Directives.Find(src.DirectiveKindExtern); ok {
		externMeta = &directive.Meta
	}
	return &compiler.Error{
		Message: fmt.Sprintf("component %#q has `#extern` and a body", componentName),
		Note:    "An `#extern` component is implemented by the runtime, so it can't have nodes or a network.",
		Help: []string{
			"remove the nodes and the network",
			"remove `#extern` to implement the component in Neva",
		},
		Meta: externMeta,
	}
}

// validateComponentDirectives enforces declaration-level directive contracts
// after interface type parameters are resolved. The #bind_type expression is
// checked with each parameter's constraint and stays unresolved in the AST, so
// IR generation can instantiate it with the type arguments of each call.
//
//nolint:gocritic // Analyzer pipeline values are passed by value consistently.
func (a Analyzer) validateComponentDirectives(
	component src.Component,
	iface src.Interface,
	scope src.Scope,
	hasExtern bool,
) *compiler.Error {
	if component.Directives.Has(src.DirectiveKindBind) {
		return &compiler.Error{
			Message: "#bind directive is only valid on a component node, not on the component itself",
			Meta:    &component.Meta,
		}
	}

	bindType, hasBindType := component.Directives.Find(src.DirectiveKindBindType)
	if !hasBindType {
		return nil
	}
	if !hasExtern {
		return &compiler.Error{
			Message: "#bind_type directive requires #extern, because the bound type is passed to " +
				"the runtime function that implements the component",
			Meta: &bindType.Meta,
		}
	}

	if _, err := a.resolver.ResolveExprWithFrame(
		bindType.BindType.TypeExpr,
		iface.TypeParams.ToFrame(),
		scope,
	); err != nil {
		return &compiler.Error{
			Message: "#bind_type type expression is invalid: " + err.Error(),
			Meta:    &bindType.Meta,
		}
	}

	return nil
}
