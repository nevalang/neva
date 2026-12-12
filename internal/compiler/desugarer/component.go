package desugarer

import (
	"maps"
	"slices"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
)

type handleComponentResult struct {
	virtualEntities map[string]src.Entity
	desugaredFlow   src.Component
}

func (d *Desugarer) desugarComponent(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	component src.Component,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (handleComponentResult, error) {
	if len(component.Net) == 0 && len(component.Nodes) == 0 {
		return handleComponentResult{desugaredFlow: component}, nil
	}

	virtualEntities := map[string]src.Entity{}

	desugaredNodes, virtualConnections, err := d.desugarNodes(
		component,
		scope,
		virtualEntities,
	)
	if err != nil {
		return handleComponentResult{}, err
	}
	connectionsToDesugar := make([]src.Connection, 0, len(virtualConnections)+len(component.Net))
	connectionsToDesugar = append(connectionsToDesugar, virtualConnections...)
	connectionsToDesugar = append(connectionsToDesugar, component.Net...)

	desugarNetResult, err := d.desugarNetwork(
		component.Interface,
		connectionsToDesugar,
		desugaredNodes,
		scope,
	)
	if err != nil {
		return handleComponentResult{}, err
	}

	desugaredNetwork := slices.Clone(desugarNetResult.desugaredConnections)

	// add virtual constants created by network handler to virtual entities
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for name, constant := range desugarNetResult.constsToInsert {
		virtualEntities[name] = src.Entity{
			Kind:  src.ConstEntity,
			Const: constant,
		}
	}

	// merge real nodes with virtual ones created by network handler
	maps.Copy(desugaredNodes, desugarNetResult.nodesToInsert)

	// create and connect Del nodes to handle unused outports
	unusedOutports := d.findUnusedOutports(
		component,
		scope,
		desugarNetResult.nodesPortsUsed,
	)
	if unusedOutports.len() != 0 {
		unusedOutportsResult := d.handleUnusedOutports(unusedOutports, component.Meta)
		desugaredNetwork = append(desugaredNetwork, unusedOutportsResult.virtualConnections...)
		desugaredNodes[unusedOutportsResult.voidNodeName] = unusedOutportsResult.delNode
	}

	return handleComponentResult{
		desugaredFlow: src.Component{
			Directives: component.Directives,
			Interface:  component.Interface,
			Nodes:      desugaredNodes,
			Net:        desugaredNetwork,
			Meta:       component.Meta,
		},
		virtualEntities: virtualEntities,
	}, nil
}

func (d *Desugarer) desugarNodes(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	component src.Component,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	virtualEntities map[string]src.Entity,
) (map[string]src.Node, []src.Connection, error) {
	desugaredNodes := make(map[string]src.Node, len(component.Nodes))
	virtualConns := []src.Connection{}
	typeParamBounds := make(map[string]ts.Expr, len(component.TypeParams.Params))
	for i := range component.TypeParams.Params {
		param := &component.TypeParams.Params[i]
		typeParamBounds[param.Name] = param.Constr
	}

	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for nodeName, node := range component.Nodes {
		extraConns, err := d.handleNode(
			scope,
			node,
			desugaredNodes,
			nodeName,
			virtualEntities,
			typeParamBounds,
		)
		if err != nil {
			return nil, nil, err
		}

		virtualConns = append(virtualConns, extraConns...)
	}

	return desugaredNodes, virtualConns, nil
}
