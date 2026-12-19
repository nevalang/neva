package analyzer

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nevalang/neva/internal/compiler"
	"github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

type foundInterface struct {
	location core.Location
	iface    src.Interface
}

func (a Analyzer) analyzeNodes(
	parentComponentName string,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface, // resolved interface of the component that contains the nodes
	nodes map[string]src.Node, // nodes to analyze
	net []src.Connection, // network of the component that contains the nodes
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope, // scope of the component
) (
	map[string]src.Node, // resolved nodes
	map[string]foundInterface, // resolved nodes interfaces with locations
	bool, // one of the nodes has error guard
	*compiler.Error, // err
) {
	analyzedNodes := make(map[string]src.Node, len(nodes))
	nodesInterfaces := make(map[string]foundInterface, len(nodes))
	hasErrGuard := false

	for _, nodeName := range keysBySourceOrder(nodes, metaOfNode) {
		node := nodes[nodeName]
		if isMissingNodeName(nodeName) {
			return nil, nil, false, &compiler.Error{
				Message: fmt.Sprintf("node %#q has no name", node.String()),
				Note:    "Every node needs a name to be used in the network.",
				Help:    []string{fmt.Sprintf("name the node: `%s %s`", suggestNodeName(&node), node.String())},
				Meta:    &node.Meta,
			}
		}

		if node.ErrGuard {
			hasErrGuard = true
		}

		analyzedNode, nodeInterface, err := a.analyzeNode(
			nodeName,
			node,
			parentComponentName,
			scope,
			iface,
			nodes,
			net,
		)
		if err != nil {
			return nil, nil, false, compiler.Error{
				Meta: &node.Meta,
			}.Wrap(err)
		}

		nodesInterfaces[nodeName] = nodeInterface
		analyzedNodes[nodeName] = analyzedNode
	}

	return analyzedNodes, nodesInterfaces, hasErrGuard, nil
}

// Parser may store unnamed top-level nodes as placeholder names.
// Analyzer treats them as semantic validation errors for users.
func isMissingNodeName(nodeName string) bool {
	return strings.HasPrefix(nodeName, src.MissingNodeNamePrefix)
}

//nolint:gocyclo // Analyzer node handling is a high-branch routine.
//nolint:cyclop,funlen,gocognit,maintidx // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzeNode( //nolint:cyclop,funlen,gocognit,lll,maintidx // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	name string, // name of the node
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	node src.Node, // node to analyze
	parentComponentName string,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope, // scope of the component that contains the node
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface, // interface of the component that contains the node
	nodes map[string]src.Node, // nodes of the component that contains the node
	net []src.Connection, // network of the component that contains the node
) (src.Node, foundInterface, *compiler.Error) {
	parentTypeParams := iface.TypeParams
	if err := validateDuplicateDirectives(node.Directives); err != nil {
		return src.Node{}, foundInterface{}, err
	}
	if bindType, ok := node.Directives.Find(src.DirectiveKindBindType); ok {
		return src.Node{}, foundInterface{}, &compiler.Error{
			Message: "#bind_type directive is only valid on a component declaration",
			Meta:    &bindType.Meta,
		}
	}

	if node.EntityRef.Pkg == "" && node.EntityRef.Name == parentComponentName {
		return src.Node{}, foundInterface{}, &compiler.Error{
			Message: fmt.Sprintf(
				"component %#q contains a node of itself",
				parentComponentName,
			),
			Note: "A component can't be its own node, and a local component shadows a builtin one with the same name.",
			Help: []string{
				"use another component for this node",
				fmt.Sprintf("rename %#q if you meant the builtin component", parentComponentName),
			},
			Meta: &node.EntityRef.Meta,
		}
	}

	nodeEntity, location, err := scope.Entity(node.EntityRef)
	if err != nil {
		return src.Node{}, foundInterface{}, entityLookupError(
			err, &node.EntityRef, "component", src.ComponentEntity, src.InterfaceEntity,
		)
	}

	if nodeEntity.Kind != src.ComponentEntity &&
		nodeEntity.Kind != src.InterfaceEntity {
		return src.Node{}, foundInterface{}, &compiler.Error{
			Message: fmt.Sprintf("Node can only refer to flows or interfaces: %v", nodeEntity.Kind),
			Meta:    nodeEntity.Meta(),
		}
	}

	_, hasBind := node.Directives.Find(src.DirectiveKindBind)

	if hasBind && nodeEntity.Kind == src.InterfaceEntity {
		return src.Node{}, foundInterface{}, &compiler.Error{
			Message: fmt.Sprintf("node of interface %#q uses `#bind`", node.EntityRef.String()),
			Note:    "`#bind` works only with a component that uses `#extern`, not with an interface.",
			Help:    []string{"remove `#bind` from the node"},
			Meta:    getBindDirectiveMeta(&node),
		}
	}

	if nodeEntity.Kind == src.InterfaceEntity && node.DIArgs != nil {
		return src.Node{}, foundInterface{}, &compiler.Error{
			Message: "Only component node can have dependency injection",
			Meta:    nodeEntity.Meta(),
		}
	}

	// We need to get resolved frame from parent type parameters
	// in order to be able to resolve node's args
	// since they can refer to type parameter of the parent (interface)
	_, resolvedParentParamsFrame, err := a.resolver.ResolveParams(
		parentTypeParams.Params,
		scope,
	)
	if err != nil {
		return src.Node{}, foundInterface{}, &compiler.Error{
			Message: err.Error(),
			Meta:    &node.Meta,
		}
	}

	// Now when we have frame made of parent type parameters constraints
	// we can resolve cases like `subnode SubFlow<T>`
	// where `T` refers to type parameter of the component/interface we're in.
	resolvedNodeArgs, err := a.resolver.ResolveExprsWithFrame(
		node.TypeArgs,
		resolvedParentParamsFrame,
		scope,
	)
	if err != nil {
		return src.Node{}, foundInterface{}, &compiler.Error{
			Message: err.Error(),
			Meta:    &node.Meta,
		}
	}

	var (
		nodeIface     src.Interface
		overloadIndex *int // only for component nodes
	)
	if nodeEntity.Kind == src.InterfaceEntity {
		nodeIface = nodeEntity.Interface
	} else {
		var err *compiler.Error
		nodeIface, overloadIndex, err = a.getInterfaceAndOverloadingIndexForNode(
			name,
			nodeEntity,
			hasBind,
			node,
			scope,
			resolvedNodeArgs,
			iface,
			nodes,
			net,
		)
		if err != nil {
			return src.Node{}, foundInterface{}, err
		}
	}

	if node.ErrGuard {
		if _, ok := iface.IO.Out["err"]; !ok {
			return src.Node{}, foundInterface{}, &compiler.Error{
				Message: fmt.Sprintf("node %#q uses `?`, but its component has no `:err` outport", name),
				Note:    "The `?` operator passes the error of a node to the `:err` outport of the component that contains it.",
				Help: []string{
					"add an `err error` outport to the component",
					fmt.Sprintf("remove `?` and handle `%s:err` yourself", name),
				},
				Meta: &node.Meta,
			}
		}
		if _, ok := nodeIface.IO.Out["err"]; !ok {
			return src.Node{}, foundInterface{}, &compiler.Error{
				Message: fmt.Sprintf("node %#q uses `?`, but it has no `:err` outport", name),
				Note:    "The `?` operator passes the `:err` outport of a node to the parent's `:err`, so the node must have one.",
				Help:    []string{fmt.Sprintf("remove `?` from node %#q", name)},
				Meta:    &node.Meta,
			}
		}
	}

	// Finally check that every argument is compatible
	// with corresponding parameter of the node's interface.
	if err = a.resolver.CheckArgsCompatibility(
		resolvedNodeArgs,
		nodeIface.TypeParams.Params,
		scope,
	); err != nil {
		return src.Node{}, foundInterface{}, &compiler.Error{
			Message: fmt.Sprintf("%s: %s", node.EntityRef.Name, err.Error()),
			Meta:    &node.Meta,
		}
	}

	if a.isUnionNode(node) {
		firstResolvedNodeArg := resolvedNodeArgs[0]
		if firstResolvedNodeArg.Lit == nil || firstResolvedNodeArg.Lit.Union == nil {
			return src.Node{}, foundInterface{}, &compiler.Error{
				Message: "Union<T> expects union type argument",
				Meta:    &node.Meta,
			}
		}
	}

	if node.DIArgs == nil {
		return src.Node{
				Directives:    node.Directives,
				EntityRef:     node.EntityRef,
				TypeArgs:      resolvedNodeArgs,
				Meta:          node.Meta,
				OverloadIndex: overloadIndex,
				ErrGuard:      node.ErrGuard,
			}, foundInterface{
				iface:    nodeIface,
				location: location,
			}, nil
	}

	resolvedFlowDI := make(map[string]src.Node, len(node.DIArgs))
	for _, depName := range keysBySourceOrder(node.DIArgs, metaOfNode) {
		depNode := node.DIArgs[depName]
		// di arguments are not regular nodes in the network, so we generate a unique name
		// that won't be found in the network. This will cause the overloading logic to skip
		// network-based checks.
		uniqueName := "__di_" + name + "_" + depName
		resolvedDep, _, err := a.analyzeNode(
			uniqueName, // use a unique name that won't be found in the network
			depNode,
			parentComponentName,
			scope,
			iface,
			nodes,
			net, // pass the network so that type constraints can be collected
		)
		if err != nil {
			return src.Node{}, foundInterface{}, compiler.Error{
				Meta: &depNode.Meta,
			}.Wrap(err)
		}
		resolvedFlowDI[depName] = resolvedDep
	}

	return src.Node{
			Directives:    node.Directives,
			EntityRef:     node.EntityRef,
			TypeArgs:      resolvedNodeArgs,
			DIArgs:        resolvedFlowDI,
			ErrGuard:      node.ErrGuard,
			OverloadIndex: overloadIndex,
			Meta:          node.Meta,
		}, foundInterface{
			iface:    nodeIface,
			location: location,
		}, nil
}

// getInterfaceAndOverloadingIndexForNode returns interface and overload index for the given node.
// Overloading at the level of sourcecode is implemented here.
//
//nolint:cyclop,funlen,gocognit,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) getInterfaceAndOverloadingIndexForNode(
	nodeName string,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	entity src.Entity,
	hasBind bool,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	node src.Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	resolvedNodeArgs []typesystem.Expr,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	resolvedParentIface src.Interface, // resolved interface of the component that contains the node
	allParentNodes map[string]src.Node, // nodes of the component that contains the node
	net []src.Connection, // network of the component that contains the node
) (src.Interface, *int, *compiler.Error) {
	var (
		overloadIndex *int
		version       src.Component
	)
	if len(entity.Component) == 1 {
		version = entity.Component[0]
	} else {
		var err *compiler.Error
		version, overloadIndex, err = a.getNodeOverloadVersionAndIndex(
			nodeName,
			resolvedParentIface,
			scope,
			resolvedNodeArgs,
			allParentNodes,
			net,
			entity,
		)
		if err != nil {
			return src.Interface{}, nil, &compiler.Error{
				Message: err.Error(),
				Meta:    &node.Meta,
			}
		}
	}

	hasExtern := version.Directives.Has(src.DirectiveKindExtern)
	if hasBind && !hasExtern {
		return src.Interface{}, nil, &compiler.Error{
			Message: fmt.Sprintf("node of component %#q uses `#bind`", node.EntityRef.String()),
			Note:    "`#bind` works only with a component that uses `#extern`.",
			Help:    []string{"remove `#bind` from the node"},
			Meta:    getBindDirectiveMeta(&node),
		}
	}
	if hasBind && version.Directives.Has(src.DirectiveKindBindType) {
		return src.Interface{}, nil, &compiler.Error{
			Message: "#bind cannot be used with a component that declares #bind_type, because both " +
				"would provide the single configuration message of its runtime function",
			Meta: &node.Meta,
		}
	}

	versionIface := version.Interface

	hasAutoPortsDirective := version.Directives.Has(src.DirectiveKindAutoports)
	if !hasAutoPortsDirective {
		return versionIface, overloadIndex, nil
	}

	// if we here then we have #autoports (only for structs)

	if len(versionIface.IO.In) != 0 {
		return src.Interface{}, nil, &compiler.Error{
			Message: fmt.Sprintf("component %#q has inports and `#autoports`", node.EntityRef.String()),
			Note:    "`#autoports` creates the inports from the fields of a struct, so the component can't declare its own.",
			Help:    []string{"remove the inports from the component, or remove `#autoports`"},
			Meta:    entity.Meta(),
		}
	}

	if len(versionIface.TypeParams.Params) != 1 {
		return src.Interface{}, nil, &compiler.Error{
			Message: fmt.Sprintf(
				"component %#q with `#autoports` has %d type parameters",
				node.EntityRef.String(), len(versionIface.TypeParams.Params),
			),
			Note: "`#autoports` needs exactly one type parameter: the struct that provides the inports.",
			Help: []string{"declare one type parameter: `def " + node.EntityRef.Name + "<T struct {}>`"},
			Meta: entity.Meta(),
		}
	}

	resolvedTypeParamConstr, err := a.resolver.ResolveExpr(versionIface.TypeParams.Params[0].Constr, scope)
	if err != nil {
		return src.Interface{}, nil, &compiler.Error{
			Message: err.Error(),
			Meta:    entity.Meta(),
		}
	}

	if resolvedTypeParamConstr.Lit == nil || resolvedTypeParamConstr.Lit.Struct == nil {
		return src.Interface{}, nil, &compiler.Error{
			Message: "Struct type expected",
			Meta:    entity.Meta(),
		}
	}

	if len(resolvedNodeArgs) != 1 {
		return src.Interface{}, nil, &compiler.Error{
			Message: "Exactly one type argument expected",
			Meta:    entity.Meta(),
		}
	}

	resolvedNodeArg, err := a.resolver.ResolveExpr(resolvedNodeArgs[0], scope)
	if err != nil {
		return src.Interface{}, nil, &compiler.Error{
			Message: err.Error(),
			Meta:    entity.Meta(),
		}
	}

	if resolvedNodeArg.Lit == nil || resolvedNodeArg.Lit.Struct == nil {
		return src.Interface{}, nil, &compiler.Error{
			Message: "Struct argument expected",
			Meta:    entity.Meta(),
		}
	}

	structFields := resolvedNodeArg.Lit.Struct
	inports := make(map[string]src.Port, len(structFields))
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for fieldName, fieldTypeExpr := range structFields {
		inports[fieldName] = src.Port{
			TypeExpr: fieldTypeExpr,
		}
	}

	return src.Interface{
		TypeParams: versionIface.TypeParams,
		IO: src.IO{
			In: inports,
			Out: map[string]src.Port{
				// struct builder has exactly one outport - created structure
				"res": {
					TypeExpr: resolvedNodeArg,
					IsArray:  false,
					Meta:     versionIface.IO.Out["res"].Meta,
				},
			},
		},
		Meta: versionIface.Meta,
	}, overloadIndex, nil
}

// getNodeOverloadVersionAndIndex determines which overload of a component to use for a node.
// This is called when we know the node references an overloaded component with multiple implementations.
// It analyzes how the node is used in connections to determine the appropriate implementation.
//
//nolint:funlen,gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) getNodeOverloadVersionAndIndex(
	nodeName string,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	resolvedParentIface src.Interface,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	resolvedNodeArgs []typesystem.Expr,
	allParentNodes map[string]src.Node,
	net []src.Connection,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	entity src.Entity,
) (src.Component, *int, *compiler.Error) {
	nodeRefs := findNodeRefsInNet(nodeName, net)

	// for di arguments (which have no node references in the network),
	// we skip network-based overloading and rely only on interface compatibility.
	// di arguments have unique names that won't be found in the network.
	isDIArg := len(nodeRefs) == 0

	var nodeConstraints nodeUsageConstraints
	if isDIArg {
		// for di arguments, we need to get type constraints from the parent component's dependency declaration
		nodeConstraints = a.collectDITypeConstraintsFromParent(
			nodeName,
			scope,
			allParentNodes,
		)
	} else {
		// For overloaded components we need to lookup network in separate run to find how the node is used.
		nodeConstraints = a.deriveNodeConstraintsFromNetwork(
			nodeName,
			resolvedParentIface,
			scope,
			allParentNodes,
			net,
		)
	}

	remainingIdx := make([]int, 0, len(entity.Component))
	remainingComps := make([]src.Component, 0, len(entity.Component))
	//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for i, component := range entity.Component {
		// skip network-based compatibility check for di arguments
		if !isDIArg {
			if !isCandidateCompatibleWithAllNodeRefs(component, nodeRefs) {
				continue
			}
		}

		// for native components with multiple extern implementations, use type argument-based disambiguation
		// this handles cases like Dec(int) vs Dec(float) or Len(list) vs Len(string)
		//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		if a.isNativeComponentWithMultipleExterns(component, entity) {
			// if we have type arguments, use them for disambiguation
			if len(resolvedNodeArgs) > 0 {
				if !a.doesNativeComponentMatchTypeArgs(component, resolvedNodeArgs, scope) {
					continue
				}
			} else {
				// if no type arguments, use network-based type constraints
				// this handles cases like Len without explicit type args but with network usage
				if !a.doesCandidateSatisfyTypeConstraints(
					component.Interface,
					resolvedNodeArgs,
					nodeConstraints,
					scope,
				) {
					continue
				}
			}
		} else {
			// for regular components, use the existing type constraint logic
			if !a.doesCandidateSatisfyTypeConstraints(
				component.Interface,
				resolvedNodeArgs,
				nodeConstraints,
				scope,
			) {
				continue
			}
		}

		remainingIdx = append(remainingIdx, i)
		remainingComps = append(remainingComps, component)
	}

	if len(remainingComps) == 0 {
		return src.Component{}, nil, &compiler.Error{
			Message: fmt.Sprintf(
				"no compatible overload found for node %s (total components: %d, remaining: %d)",
				nodeName,
				len(entity.Component),
				len(remainingComps),
			),
			Meta: entity.Meta(),
		}
	}

	if l := len(remainingComps); l > 1 {
		return src.Component{}, nil, &compiler.Error{
			Message: fmt.Sprintf(
				"ambiguous overload for node %s: multiple candidates satisfy usage: %d",
				nodeName, l,
			),
			Meta: entity.Meta(),
		}
	}

	return remainingComps[0], &remainingIdx[0], nil
}

// collectDITypeConstraintsFromParent collects type constraints for a DI argument
// from the parent component's dependency declaration.
//
//nolint:gocyclo // DI constraint derivation has multiple cases to check.
//nolint:cyclop,funlen,gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) collectDITypeConstraintsFromParent( //nolint:cyclop,funlen,gocognit,lll // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	nodeName string, // the unique name of the DI argument (e.g., "__di_reduce_reducer")
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	allParentNodes map[string]src.Node,
) nodeUsageConstraints {
	// extract the dependency name from the unique node name
	// format: "__di_<parentNodeName>_<depName>"
	// we need to find the last underscore to get the depName
	lastUnderscore := -1
	for i := len(nodeName) - 1; i >= 0; i-- {
		if nodeName[i] == '_' {
			lastUnderscore = i
			break
		}
	}
	if lastUnderscore == -1 {
		return emptyConstraints()
	}

	depName := nodeName[lastUnderscore+1:]

	// find the parent node that contains this dependency
	// we need to look through all parent nodes to find the one that has this dependency
	var parentNodeName string
	var parentNode src.Node
	for _, nodeName := range keysBySourceOrder(allParentNodes, metaOfNode) {
		node := allParentNodes[nodeName]
		if node.DIArgs != nil {
			if _, hasDep := node.DIArgs[depName]; hasDep {
				parentNodeName = nodeName
				parentNode = node
				break
			}
		}
	}

	if parentNodeName == "" {
		return emptyConstraints()
	}

	// get the parent component to find the dependency declaration
	parentEntity, _, err := scope.Entity(parentNode.EntityRef)
	if err != nil {
		return emptyConstraints()
	}

	// find the component version that matches the parent node
	var parentComponent src.Component
	switch {
	case len(parentEntity.Component) == 1:
		parentComponent = parentEntity.Component[0]
	case parentNode.OverloadIndex != nil:
		parentComponent = parentEntity.Component[*parentNode.OverloadIndex]
	default:
		return emptyConstraints()
	}

	// we need to look up dependencies in the parent component's scope
	// because the nodes in parentComponent refer to entities in that scope
	parentScope := scope.Relocate(parentComponent.Interface.Meta.Location)

	// find the dependency declaration in the parent component's nodes
	var depNode src.Node
	var hasDep bool

	if depName == "" {
		// for anonymous dependencies, find the first interface node
		//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for _, node := range parentComponent.Nodes {
			entity, _, err := parentScope.Entity(node.EntityRef)
			if err == nil && entity.Kind == src.InterfaceEntity {
				depNode = node
				hasDep = true
				break
			}
		}
	} else {
		depNode, hasDep = parentComponent.Nodes[depName]
	}

	if !hasDep {
		return emptyConstraints()
	}

	// get the dependency interface
	depEntity, _, err := parentScope.Entity(depNode.EntityRef)
	if err != nil {
		return emptyConstraints()
	}

	if depEntity.Kind != src.InterfaceEntity {
		return emptyConstraints()
	}

	// resolve the dependency interface with the parent's type arguments
	// we need to create a frame from the parent's type arguments
	// the parent component's original interface has the type parameters
	parentTypeFrame := make(map[string]typesystem.Def)
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for i, param := range parentComponent.TypeParams.Params {
		if i < len(parentNode.TypeArgs) {
			parentTypeFrame[param.Name] = typesystem.Def{
				BodyExpr: &parentNode.TypeArgs[i],
				Meta:     param.Constr.Meta,
			}
		}
	}

	// convert the dependency interface to type constraints by resolving each port type
	constraints := nodeUsageConstraints{
		incoming: make(map[string][]typesystem.Expr),
		outgoing: make(map[string][]typesystem.Expr),
	}

	// add incoming constraints (input ports) - resolve each port type with the parent's type frame
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for portName, port := range depEntity.Interface.IO.In {
		resolvedType, err := a.resolver.ResolveExprWithFrame(port.TypeExpr, parentTypeFrame, scope)
		if err != nil {
			return emptyConstraints()
		}
		constraints.incoming[portName] = []typesystem.Expr{resolvedType}
	}

	// add outgoing constraints (output ports) - resolve each port type with the parent's type frame
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for portName, port := range depEntity.Interface.IO.Out {
		resolvedType, err := a.resolver.ResolveExprWithFrame(port.TypeExpr, parentTypeFrame, scope)
		if err != nil {
			return emptyConstraints()
		}
		constraints.outgoing[portName] = []typesystem.Expr{resolvedType}
	}

	// extract the dependency name from the unique node name
	// this handles cases where the interface has unnamed ports but the component has named ports
	if len(constraints.incoming) == 1 {
		for portName, types := range constraints.incoming {
			if portName == "" {
				// find the actual port name from the first candidate component
				// we need to look at the entity to find the actual port name
				// for now, let's use a common port name like "data"
				delete(constraints.incoming, "")
				constraints.incoming["data"] = types
				break
			}
		}
	}

	if len(constraints.outgoing) == 1 {
		for portName, types := range constraints.outgoing {
			if portName == "" {
				// find the actual port name from the first candidate component
				// we need to look at the entity to find the actual port name
				// for now, let's use a common port name like "res"
				delete(constraints.outgoing, "")
				constraints.outgoing["res"] = types
				break
			}
		}
	}

	return constraints
}

// isCandidateCompatibleWithAllNodeRefs checks if the given component is compatible
// with all the node references by checking that all the node references
// are compatible with the component's interface.
// Compatibility is checked by comparing the port types and array usage.
// The type of the port ignored for now, to be checked later.
//
//nolint:gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func isCandidateCompatibleWithAllNodeRefs(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	component src.Component,
	nodeRefs []nodeRefInNet,
) bool {
	for _, nodeRef := range nodeRefs {
		var ports map[string]src.Port
		if !nodeRef.isOutgoing {
			ports = component.IO.In
		} else {
			ports = component.IO.Out
		}

		// handle empty port names by resolving to the actual port name
		portName := nodeRef.port
		if portName == "" {
			// if there's only one port, use that
			if len(ports) == 1 {
				for name := range ports {
					portName = name
					break
				}
			} else {
				// multiple ports but no port name specified - this is an error
				return false
			}
		}

		port, portExists := ports[portName]
		if !portExists {
			return false
		}

		isArrExpected := nodeRef.arrayIdx != nil
		if port.IsArray != isArrExpected {
			return false
		}
	}

	return true
}

// findNodeRefsInNet identifies all places where the specified node is referenced in a connection.
func findNodeRefsInNet(nodeName string, connections []src.Connection) []nodeRefInNet {
	var refs []nodeRefInNet

	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, conn := range connections {
		//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for _, sender := range conn.Senders {
			if sender.PortAddr != nil && sender.PortAddr.Node == nodeName {
				refs = append(refs, nodeRefInNet{
					isOutgoing: true,
					port:       sender.PortAddr.Port,
					arrayIdx:   sender.PortAddr.Idx,
				})
			}
		}
		refs = append(refs, findNodeUsagesInReceivers(nodeName, conn.Receivers)...)
	}

	return refs
}

// findNodeUsagesInReceivers recursively checks receivers for node usages
func findNodeUsagesInReceivers(nodeName string, receivers []src.ConnectionReceiver) []nodeRefInNet {
	var nodeRefs []nodeRefInNet

	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, receiver := range receivers {
		// Check direct port address
		if receiver.PortAddr != nil && receiver.PortAddr.Node == nodeName {
			nodeRefs = append(nodeRefs, nodeRefInNet{
				isOutgoing: false,
				port:       receiver.PortAddr.Port,
				arrayIdx:   receiver.PortAddr.Idx,
			})
		}

		// Check chained connection
		if receiver.ChainedConnection != nil {
			// Check senders in the chain
			//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for _, sender := range receiver.ChainedConnection.Senders {
				if sender.PortAddr != nil && sender.PortAddr.Node == nodeName {
					nodeRefs = append(nodeRefs, nodeRefInNet{
						isOutgoing: true,
						port:       sender.PortAddr.Port,
						arrayIdx:   sender.PortAddr.Idx,
					})
				}
			}

			// Recursively check receivers in the chain
			nodeRefs = append(nodeRefs, findNodeUsagesInReceivers(nodeName, receiver.ChainedConnection.Receivers)...)
		}
	}

	return nodeRefs
}

type nodeRefInNet struct {
	arrayIdx   *uint8
	port       string
	isOutgoing bool
}

// nodeUsageConstraints captures incoming produced types and outgoing expected types per port.
type nodeUsageConstraints struct {
	incoming map[string][]typesystem.Expr // for inports: types produced by connected senders
	outgoing map[string][]typesystem.Expr // for outports: types expected by connected receivers
}

// emptyConstraints returns an empty nodeUsageConstraints with initialized maps
func emptyConstraints() nodeUsageConstraints {
	return nodeUsageConstraints{
		incoming: make(map[string][]typesystem.Expr),
		outgoing: make(map[string][]typesystem.Expr),
	}
}

// appendUniqueType appends t to dst only if an equivalent type is absent.
// We use string form here because analyzer already treats typesystem.Expr.String()
// as canonical identity (see typesMatchExactly).
//
//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func appendUniqueType(dst *[]typesystem.Expr, t typesystem.Expr) {
	s := t.String()
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, existing := range *dst {
		if existing.String() == s {
			return
		}
	}
	*dst = append(*dst, t)
}

// singleUnambiguousType returns (type, true) only when all candidates agree.
// Empty/mixed candidate sets mean this edge cannot provide a stable overload
// constraint yet (for example unresolved neighbor args or overloaded neighbors).
func singleUnambiguousType(candidates []typesystem.Expr) (typesystem.Expr, bool) {
	if len(candidates) == 0 {
		return typesystem.Expr{}, false
	}
	first := candidates[0]
	for i := 1; i < len(candidates); i++ {
		if !aTypesMatchExactly(first, candidates[i]) {
			return typesystem.Expr{}, false
		}
	}
	return first, true
}

// aTypesMatchExactly keeps type equivalence logic centralized for helpers that
// are outside Analyzer methods.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func aTypesMatchExactly(type1, type2 typesystem.Expr) bool {
	return type1.String() == type2.String()
}

// deriveNodeConstraintsFromNetwork inspects the network and extracts type constraints for the given node.
// It only uses available information (parent iface, literals, neighbor node interfaces). it does not depend on nodesIfaces.
// It is needed only to select correct version of the overloaded component.
//
//nolint:gocyclo // Node constraint derivation handles many network patterns.
//nolint:cyclop,funlen,gocognit,maintidx // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) deriveNodeConstraintsFromNetwork( //nolint:cyclop,funlen,gocognit,lll,maintidx // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	nodeName string,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	resolvedParentIface src.Interface,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	nodes map[string]src.Node,
	net []src.Connection,
) nodeUsageConstraints {
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	c := nodeUsageConstraints{
		incoming: map[string][]typesystem.Expr{},
		outgoing: map[string][]typesystem.Expr{},
	}

	// Keep only constraints that are unambiguous across overloads.
	// Example:
	//   x Foo          // Foo has overloads Foo(int) and Foo(float)
	//   x:out -> y:in  // y should not force both int and float as constraints
	// If a neighbor contributes multiple distinct candidate types, we drop it
	// from overload constraints and let other edges disambiguate.
	// resolve parent param frame once
	_, parentFrame, err := a.resolver.ResolveParams(
		resolvedParentIface.TypeParams.Params, scope,
	)
	if err != nil {
		return c
	}

	// walk all connections
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, conn := range net {
		// check if our node is a sender in this connection (including chained connections)
		//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for _, sender := range conn.Senders {
			if sender.PortAddr == nil || sender.PortAddr.Node != nodeName {
				continue
			}
			port := a.resolvePortName(nodeName, nodes, scope, false, sender.PortAddr.Port)
			// derive expected types from all receivers
			recvPortAddrs := a.flattenReceiversPortAddrs(conn.Receivers)
			//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for _, rpa := range recvPortAddrs {
				// parent out
				if rpa.Node == "out" {
					if p, ok := resolvedParentIface.IO.Out[rpa.Port]; ok {
						if resolved, err := a.resolver.ResolveExprWithFrame(p.TypeExpr, parentFrame, scope); err == nil {
							list := c.outgoing[port]
							appendUniqueType(&list, resolved)
							c.outgoing[port] = list
						}
					}
					continue
				}
				// other node inport
				recvNode, ok := nodes[rpa.Node]
				if !ok {
					continue
				}
				// Keep only unambiguous neighbor inport type across overloads.
				if t, ok := singleUnambiguousType(
					a.getPossibleNodePortTypes(scope, parentFrame, recvNode, true, rpa.Port),
				); ok {
					list := c.outgoing[port]
					appendUniqueType(&list, t)
					c.outgoing[port] = list
				}
			}

			// also check chained connections for outgoing constraints
			//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for _, receiver := range conn.Receivers {
				//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
				if receiver.ChainedConnection != nil {
					// this is a chained connection, look at the receivers within the chain
					chainedRecvPortAddrs := a.flattenReceiversPortAddrs(receiver.ChainedConnection.Receivers)
					//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
					for _, rpa := range chainedRecvPortAddrs {
						// parent out
						if rpa.Node == "out" {
							if p, ok := resolvedParentIface.IO.Out[rpa.Port]; ok {
								if resolved, err := a.resolver.ResolveExprWithFrame(p.TypeExpr, parentFrame, scope); err == nil {
									list := c.outgoing[port]
									appendUniqueType(&list, resolved)
									c.outgoing[port] = list
								}
							}
							continue
						}
						// other node inport
						recvNode, ok := nodes[rpa.Node]
						if !ok {
							continue
						}
						if t, ok := singleUnambiguousType(
							a.getPossibleNodePortTypes(scope, parentFrame, recvNode, true, rpa.Port),
						); ok {
							list := c.outgoing[port]
							appendUniqueType(&list, t)
							c.outgoing[port] = list
						}
					}
				}
			}
		}

		// also check if our node is a sender within chained connections
		// in a connection like "a -> b -> c", b is a sender in a chained connection
		// and should receive incoming constraints from a
		// this needs to be recursive to handle nested chains like "a -> b -> c -> d"
		var checkChainedConnections func(outerSenders []src.ConnectionSender, receivers []src.ConnectionReceiver)
		checkChainedConnections = func(outerSenders []src.ConnectionSender, receivers []src.ConnectionReceiver) {
			//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for _, receiver := range receivers {
				//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
				if receiver.ChainedConnection != nil {
					//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
					for _, sender := range receiver.ChainedConnection.Senders {
						if sender.PortAddr == nil || sender.PortAddr.Node != nodeName {
							continue
						}

						// this node is a sender in a chained connection
						// collect incoming constraints from the outer senders
						inPort := a.resolvePortName(nodeName, nodes, scope, true, "")

						// collect types from the outer senders
						//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
						for _, outerSender := range outerSenders {
							types := a.getPossibleSenderTypes(
								scope,
								parentFrame,
								resolvedParentIface,
								nodes,
								outerSender,
								// Outer senders are chain heads here, so there is no previous link context.
								nil,
								net,
							)
							//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
							for _, t := range types {
								list := c.incoming[inPort]
								appendUniqueType(&list, t)
								c.incoming[inPort] = list
							}
						}

						// collect outgoing constraints from the chained connection's receivers
						port := a.resolvePortName(nodeName, nodes, scope, false, sender.PortAddr.Port)
						chainedRecvPortAddrs := a.flattenReceiversPortAddrs(receiver.ChainedConnection.Receivers)
						//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
						for _, rpa := range chainedRecvPortAddrs {
							if rpa.Node == "out" {
								if p, ok := resolvedParentIface.IO.Out[rpa.Port]; ok {
									if resolved, err := a.resolver.ResolveExprWithFrame(p.TypeExpr, parentFrame, scope); err == nil {
										list := c.outgoing[port]
										appendUniqueType(&list, resolved)
										c.outgoing[port] = list
									}
								}
								continue
							}
							recvNode, ok := nodes[rpa.Node]
							if !ok {
								continue
							}
							if t, ok := singleUnambiguousType(
								a.getPossibleNodePortTypes(scope, parentFrame, recvNode, true, rpa.Port),
							); ok {
								list := c.outgoing[port]
								appendUniqueType(&list, t)
								c.outgoing[port] = list
							}
						}
					}

					// recursively check nested chained connections
					// in a chain like "a -> b -> c -> d", we need to check if c contains our node
					checkChainedConnections(receiver.ChainedConnection.Senders, receiver.ChainedConnection.Receivers)
				}
			}
		}
		checkChainedConnections(conn.Senders, conn.Receivers)

		// Check if our node is a receiver in this connection.
		recvPairs := a.collectReceiverSenderPairs(conn.Receivers, conn.Senders)
		//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for _, pair := range recvPairs {
			if pair.portAddr.Node != nodeName {
				continue
			}
			port := a.resolvePortName(nodeName, nodes, scope, true, pair.portAddr.Port)
			//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for _, sender := range pair.senders {
				types := a.getPossibleSenderTypes(
					scope,
					parentFrame,
					resolvedParentIface,
					nodes,
					sender,
					pair.prevChainLink,
					net,
				)
				//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
				for _, t := range types {
					list := c.incoming[port]
					appendUniqueType(&list, t)
					c.incoming[port] = list
				}
			}
		}
	}

	return c
}

// flattenReceiversPortAddrs extracts all receiver port addresses from nested receiver trees,
// ignoring which sender feeds each receiver. It is useful for coarse "who can receive" scans.
//
// Examples:
//
//	:a -> b -> :c
//	  => returns [:c] (not paired with b)
//
//	:x -> [y, z]
//	  => returns [y, z]
//
// Note: use collectReceiverSenderPairs when sender/receiver pairing matters.
func (a Analyzer) flattenReceiversPortAddrs(receivers []src.ConnectionReceiver) []src.PortAddr {
	var res []src.PortAddr
	var visit func(recs []src.ConnectionReceiver)
	visit = func(recs []src.ConnectionReceiver) {
		//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for _, r := range recs {
			if r.PortAddr != nil {
				res = append(res, *r.PortAddr)
			}
			if r.ChainedConnection != nil {
				// only the head receiver is relevant as a consumer of our sender
				visit(r.ChainedConnection.Receivers)
			}
		}
	}
	visit(receivers)
	return res
}

type receiverSenderPair struct {
	senders       []src.ConnectionSender
	prevChainLink []src.ConnectionSender
	portAddr      src.PortAddr
}

// collectReceiverSenderPairsRec recursively appends receiver/sender pairs.
func collectReceiverSenderPairsRec(
	pairs *[]receiverSenderPair,
	recs []src.ConnectionReceiver,
	snd []src.ConnectionSender,
	prevChainLink []src.ConnectionSender,
) {
	//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, r := range recs {
		if r.PortAddr != nil {
			*pairs = append(*pairs, receiverSenderPair{
				portAddr:      *r.PortAddr,
				senders:       snd,
				prevChainLink: prevChainLink,
			})
		}
		if r.ChainedConnection != nil {
			collectReceiverSenderPairsRec(
				pairs,
				r.ChainedConnection.Receivers,
				r.ChainedConnection.Senders,
				snd,
			)
		}
	}
}

// collectReceiverSenderPairs maps each receiver port to the senders that feed it.
// It preserves sender/receiver pairing across chained connections.
//
// Examples:
//
//	:a -> b -> :c
//	  => pairs: (:c <- b), and b's inport gets (:a <- in) via recursion
//
//	:start -> U::A -> switch:case[0]
//	  => pairs: (switch:case[0] <- U::A)
func (a Analyzer) collectReceiverSenderPairs(
	receivers []src.ConnectionReceiver,
	senders []src.ConnectionSender,
) []receiverSenderPair {
	var pairs []receiverSenderPair
	collectReceiverSenderPairsRec(&pairs, receivers, senders, nil)
	return pairs
}

// getPossibleSenderTypes is used only by overload-constraint collection.
// It is deliberately non-failing: when sender type cannot be derived at this
// stage we return no constraint and keep evaluating overload candidates.
// Later regular sender/receiver validation emits concrete diagnostics.
//
//nolint:gocyclo // This centralizes sender forms (const/selector/port) for consistent constraint derivation.
//nolint:cyclop,funlen,gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) getPossibleSenderTypes( //nolint:cyclop,funlen,gocognit,lll // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	parentFrame map[string]typesystem.Def,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	parentIface src.Interface,
	nodes map[string]src.Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	sender src.ConnectionSender,
	prevChainLink []src.ConnectionSender,
	net []src.Connection,
) []typesystem.Expr {
	// const sender
	//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	if sender.Const != nil {
		// for type constraint collection, we need to get the resolved type without validation
		// since we're just collecting constraints, not validating the sender
		if sender.Const.Value.Ref != nil {
			if t, err := a.getResolvedConstTypeByRef(*sender.Const.Value.Ref, scope); err == nil {
				return []typesystem.Expr{t}
			}
		} else if sender.Const.TypeExpr.Inst != nil || sender.Const.TypeExpr.Lit != nil {
			// for literal constants, resolve the type expression directly
			if t, err := a.resolver.ResolveExpr(sender.Const.TypeExpr, scope); err == nil {
				return []typesystem.Expr{t}
			}
		}
	}

	// struct selector sender in a chain (e.g. :state -> .rate -> mul:left)
	if len(sender.StructSelector) > 0 {
		// Standalone selector senders are invalid in Neva semantics.
		// For overload filtering, treat it as "no constraint" and let regular
		// sender validation report the concrete diagnostic.
		if len(prevChainLink) == 0 {
			return nil
		}

		var selectorTypes []typesystem.Expr
		//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for _, chainHead := range prevChainLink {
			headTypes := a.getPossibleSenderTypes(
				scope,
				parentFrame,
				parentIface,
				nodes,
				chainHead,
				nil,
				net,
			)
			//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for _, headType := range headTypes {
				resolvedSelectorType, err := a.getSelectorsSenderType(headType, sender.StructSelector, scope, sender.Meta)
				if err != nil {
					continue
				}
				appendUniqueType(&selectorTypes, resolvedSelectorType)
			}
		}

		if t, ok := singleUnambiguousType(selectorTypes); ok {
			return []typesystem.Expr{t}
		}
		return nil
	}

	// port-addr
	//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	if sender.PortAddr != nil {
		// Switch:case[i] array outport slot is a special case because of possible pattern matching.
		// When T in Switch<T> is (resolves to) union, and corresponding union member has type expression body,
		// It means there is an unboxing process happening, so the output type of the Switch must be type of that member,
		// And not the type of the union itself (not T). This is kind of "ad-hoc type inference" that we must handle
		// In several different places here in analyzer, and this is one of them.
		// Please note that even though the Switch itself is NOT overloaded, it's required to cover Switch:case[i] here
		// Because it might be connected to a node that needs overloading resolution.
		// Example: `switch:case[0] -> add:left`. Without type inference (this compiler magic) output type could be union and not int,
		// Which means compiler won't be able to resolve overloading for `Add` and will throw an error that no overloading is found.
		if isSwitchCasePort(*sender.PortAddr, nodes) {
			typeExpr, err := a.getSwitchCaseOutportType(*sender.PortAddr, nodes, scope, net)
			if err != nil {
				// We do not return an error from this helper because this path is
				// used while filtering overload candidates; failing hard here would
				// stop candidate exploration prematurely.
				return nil
			}
			return []typesystem.Expr{*typeExpr}
		}

		// If sender is input port of the current component, possible sender type can be resolved from component interface (plus frame).
		portAddr := *sender.PortAddr
		if portAddr.Node == "in" {
			if p, ok := parentIface.IO.In[portAddr.Port]; ok {
				if resolved, err := a.resolver.ResolveExprWithFrame(p.TypeExpr, parentFrame, scope); err == nil {
					return []typesystem.Expr{resolved}
				}
			}
			return nil
		}

		// Sender is an outport of another (sub) node
		other, ok := nodes[portAddr.Node]
		if !ok {
			return nil
		}

		types := a.getPossibleNodePortTypes(scope, parentFrame, other, false, portAddr.Port)
		if len(types) == 0 {
			// "No possible type" here means "not derivable in this phase", not
			// "port is semantically impossible".
			return nil
		}
		// Same rule as in deriveNodeConstraintsFromNetwork: ambiguous neighbor output
		// should not be treated as a hard constraint.
		// Example:
		//   maybe_num SomeNode // SomeNode:out can be int OR float due to overloads
		//   maybe_num -> add:left
		// Language-level overloading still requires a concrete compatible type.
		// This helper only contributes a constraint when neighbors already agree.
		if t, ok := singleUnambiguousType(types); ok {
			return []typesystem.Expr{t}
		}
		return nil
	}

	return nil
}

// getPossibleNodePortTypes collects possible port types across all overloads of a node's component.
// isInput determines whether we look at inports (true) or outports (false).
// It can return an empty set when the entity/port cannot be resolved in this
// phase or when no overload yields a resolvable type for the requested port.
//
//nolint:cyclop,gocognit,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) getPossibleNodePortTypes(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	parentFrame map[string]typesystem.Def,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	node src.Node,
	isInput bool,
	portName string,
) []typesystem.Expr {
	var out []typesystem.Expr
	// resolve node's entity
	entity, _, err := scope.Entity(node.EntityRef)
	if err != nil || entity.Kind != src.ComponentEntity {
		return out
	}
	// resolve node type args against parent frame
	resolvedArgs, err2 := a.resolver.ResolveExprsWithFrame(node.TypeArgs, parentFrame, scope)
	if err2 != nil {
		return out
	}
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, comp := range entity.Component {
		iface := comp.Interface
		// choose port
		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		var p src.Port
		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		var ok bool
		//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		if isInput {
			if portName == "" {
				if len(iface.IO.In) == 1 {
					//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
					for _, v := range iface.IO.In {
						p = v
						ok = true
						break
					}
				}
			} else {
				p, ok = iface.IO.In[portName]
			}
		} else {
			if portName == "" {
				// if multiple, prefer first non-err
				if len(iface.IO.Out) == 1 {
					//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
					for _, v := range iface.IO.Out {
						p = v
						ok = true
						break
					}
				} else {
					//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
					for _, name := range slices.Sorted(maps.Keys(iface.IO.Out)) {
						v := iface.IO.Out[name]
						if name != "err" {
							p = v
							ok = true
							break
						}
					}
				}
			} else {
				p, ok = iface.IO.Out[portName]
			}
		}
		if !ok {
			continue
		}
		// substitute node args into port type
		frame := make(map[string]typesystem.Def, len(iface.TypeParams.Params))
		//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for i, param := range iface.TypeParams.Params {
			if i < len(resolvedArgs) {
				frame[param.Name] = typesystem.Def{BodyExpr: &resolvedArgs[i]}
			}
		}
		if resolved, err := a.resolver.ResolveExprWithFrame(p.TypeExpr, frame, scope); err == nil {
			out = append(out, resolved)
		}
	}
	return out
}

// doesCandidateSatisfyTypeConstraints checks that a candidate interface matches all collected constraints.
//
//nolint:cyclop,gocognit,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) doesCandidateSatisfyTypeConstraints(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	candidate src.Interface,
	resolvedNodeArgs []typesystem.Expr,
	nodeUsageConstr nodeUsageConstraints,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) bool {
	// build frame for candidate from node's resolved args
	frame := make(map[string]typesystem.Def, len(candidate.TypeParams.Params))
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for i, param := range candidate.TypeParams.Params {
		if i < len(resolvedNodeArgs) {
			frame[param.Name] = typesystem.Def{BodyExpr: &resolvedNodeArgs[i]}
		}
	}

	// check incoming constraints
	for port, types := range nodeUsageConstr.incoming {
		p, ok := candidate.IO.In[port]
		if !ok {
			return false
		}
		candType, err := a.resolver.ResolveExprWithFrame(p.TypeExpr, frame, scope)
		if err != nil {
			return false
		}
		//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for _, t := range types {
			if a.resolver.IsSubtypeOf(t, candType, scope) != nil {
				return false
			}
		}
	}

	// check outgoing constraints
	for port, types := range nodeUsageConstr.outgoing {
		p, ok := candidate.IO.Out[port]
		if !ok {
			return false
		}
		candType, err := a.resolver.ResolveExprWithFrame(p.TypeExpr, frame, scope)
		if err != nil {
			return false
		}
		//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for _, exp := range types {
			if err := a.resolver.IsSubtypeOf(candType, exp, scope); err != nil {
				return false
			}
		}
	}

	return true
}

// isNativeComponentWithMultipleExterns checks if this is a native component with multiple extern implementations
// (like Dec with int_dec and float_dec, or Len with list_len, map_len, and string_len)
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) isNativeComponentWithMultipleExterns(component src.Component, entity src.Entity) bool {
	// check if this component has extern directive
	hasExtern := component.Directives.Has(src.DirectiveKindExtern)
	if !hasExtern {
		return false
	}

	// check if the entity has multiple components (overloaded)
	return len(entity.Component) > 1
}

// doesNativeComponentMatchTypeArgs checks if a native component's interface matches the type arguments
// this is used for disambiguating between overloaded native components like Dec(int) vs Dec(float)
//
//nolint:gocognit,gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) doesNativeComponentMatchTypeArgs(component src.Component, resolvedNodeArgs []typesystem.Expr, scope src.Scope) bool {
	// for native components, we need to check if the type arguments match the component's interface
	// for example, if we have Dec<int>, we need to find the component with Dec(data int) (res int)

	// if no type arguments provided, we can't disambiguate
	if len(resolvedNodeArgs) == 0 {
		return true // let other logic handle this
	}

	// resolve the first type argument to get the concrete type
	//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	if len(resolvedNodeArgs) > 0 {
		resolvedType, err := a.resolver.ResolveExpr(resolvedNodeArgs[0], scope)
		if err != nil {
			return true // fallback to other logic
		}

		// check if this component's interface matches the resolved type
		// for native components, we need to check the input port type
		if len(component.IO.In) == 1 {
			//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for _, port := range component.IO.In {
				// resolve the port type
				portType, err := a.resolver.ResolveExpr(port.TypeExpr, scope)
				if err != nil {
					continue
				}

				// check if the resolved type matches the port type
				// for native components, we need exact type matching
				if a.typesMatchExactly(resolvedType, portType) {
					return true
				}
			}
		}
	}

	return false
}

// typesMatchExactly checks if two types match exactly (for native component disambiguation)
// uses string comparison as a simple and reliable equality check
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) typesMatchExactly(type1, type2 typesystem.Expr) bool {
	return type1.String() == type2.String()
}

// resolvePortName resolves an empty port name to the actual port name by checking
// if the node has only one port of the given direction. returns the port name if found,
// otherwise returns the original portName (which may be empty).
func (a Analyzer) resolvePortName(
	nodeName string,
	nodes map[string]src.Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	isInput bool,
	portName string,
) string {
	// TODO figure out if this func should return error or panic, not just empty string

	if portName != "" {
		return portName
	}

	node, ok := nodes[nodeName]
	if !ok {
		return portName
	}

	entity, _, err := scope.Entity(node.EntityRef)
	if err != nil || entity.Kind != src.ComponentEntity || len(entity.Component) == 0 {
		return portName
	}

	// use first component to determine port name (works for single-port components)
	iface := entity.Component[0].Interface
	ports := iface.IO.Out
	if isInput {
		ports = iface.IO.In
	}

	// only resolve if there's exactly one port
	if len(ports) == 1 {
		for name := range ports {
			return name
		}
	}

	return portName
}

//nolint:gocritic // value receiver mirrors map value type used by keysBySourceOrder.
func metaOfNode(n src.Node) core.Meta { return n.Meta }

// getBindDirectiveMeta points at the `#bind` directive of the node, or at the node itself.
func getBindDirectiveMeta(node *src.Node) *core.Meta {
	if directive, ok := node.Directives.Find(src.DirectiveKindBind); ok {
		return &directive.Meta
	}
	return &node.Meta
}

// suggestNodeName derives a lowercase node name from the component name.
func suggestNodeName(node *src.Node) string {
	name := node.EntityRef.Name
	if name == "" {
		return "node"
	}
	return strings.ToLower(name[:1]) + name[1:]
}
