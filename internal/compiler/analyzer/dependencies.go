package analyzer

import (
	"fmt"
	"maps"
	"slices"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
)

// dependencyContract holds the resolved interfaces one binding must satisfy.
// A forwarded dependency can serve several children with different requirements.
type dependencyContract struct {
	name  string
	ports []src.IO
}

// dependencyOwner describes the component requesting a binding. Its selected
// overload and type arguments determine the required interface in its own scope.
type dependencyOwner struct {
	node     *src.Node
	entity   *src.Entity
	overload *int
	scope    src.Scope
	args     []ts.Expr
}

// nodeAnalysisContext carries the caller’s graph and scope. Injected components
// are written by the caller and must be resolved in that environment.
type nodeAnalysisContext struct {
	parentName string
	scope      *src.Scope
	iface      *src.Interface
	nodes      map[string]src.Node
	net        []src.Connection
}

// analyzeDependencyArgs binds the supplied components to the selected owner’s
// dependencies, then analyzes each binding against its instantiated contract.
func (a Analyzer) analyzeDependencyArgs(
	owner *dependencyOwner, context *nodeAnalysisContext,
) (map[string]src.Node, *compiler.Error) {
	index := 0
	if owner.overload != nil {
		index = *owner.overload
	}
	component := &owner.entity.Component[index]
	declarations := dependencyDeclarations(component, &owner.scope)
	if len(declarations) == 0 && len(owner.node.DIArgs) == 0 {
		return nil, nil
	}

	bindings, err := bindDependencyArgs(owner.node, declarations)
	if err != nil {
		return nil, err
	}
	for _, name := range keysBySourceOrder(bindings, metaOfNode) {
		definition := bindings[name]
		declaration := declarations[name]
		required, err := a.resolveDependency(name, declaration, &component.Interface, owner)
		if err != nil {
			return nil, err
		}
		resolved, _, err := a.analyzeNode(name, definition, context.parentName, *context.scope,
			*context.iface, context.nodes, context.net, required)
		if err != nil {
			return nil, err
		}
		bindings[name] = resolved
	}
	return bindings, nil
}

// bindDependencyArgs pairs supplied components with declared dependency names.
// It accepts an unnamed argument only when there is exactly one dependency.
func bindDependencyArgs(node *src.Node, declarations map[string][]src.Node) (map[string]src.Node, *compiler.Error) {
	bindings := make(map[string]src.Node, len(node.DIArgs))
	for _, key := range keysBySourceOrder(node.DIArgs, metaOfNode) {
		definition := node.DIArgs[key]
		name := key
		if key == "" {
			if len(declarations) != 1 {
				return nil, &compiler.Error{
					Message: fmt.Sprintf("component %#q needs exactly one dependency for unnamed injection", node.EntityRef.String()),
					Meta:    &definition.Meta,
				}
			}
			name = slices.Collect(maps.Keys(declarations))[0]
		}
		if _, ok := declarations[name]; !ok {
			return nil, &compiler.Error{
				Message: fmt.Sprintf("component %#q has no dependency %#q", node.EntityRef.String(), name),
				Meta:    &definition.Meta,
			}
		}
		bindings[name] = definition
	}
	for _, name := range slices.Sorted(maps.Keys(declarations)) {
		if _, ok := bindings[name]; !ok {
			return nil, &compiler.Error{
				Message: fmt.Sprintf("component %#q needs dependency %#q", node.EntityRef.String(), name),
				Meta:    &node.Meta,
			}
		}
	}
	return bindings, nil
}

// dependencyDeclarations collects local interface nodes and interfaces forwarded
// to child components. One name can gather requirements from several children.
func dependencyDeclarations(component *src.Component, scope *src.Scope) map[string][]src.Node {
	declarations := make(map[string][]src.Node)
	for _, name := range keysBySourceOrder(component.Nodes, metaOfNode) {
		node := component.Nodes[name]
		if kind, err := scope.GetEntityKind(node.EntityRef); err == nil && kind == src.InterfaceEntity {
			declarations[name] = append(declarations[name], node)
		}
		// A named interface injected into a child is forwarded from this component.
		for _, key := range keysBySourceOrder(node.DIArgs, metaOfNode) {
			dependency := node.DIArgs[key]
			if kind, err := scope.GetEntityKind(dependency.EntityRef); key != "" && err == nil && kind == src.InterfaceEntity {
				declarations[key] = append(declarations[key], dependency)
			}
		}
	}
	return declarations
}

// resolveDependency applies the owner’s type arguments to every declaration
// using the binding. The candidate must satisfy the resulting contract as a whole.
func (a Analyzer) resolveDependency(
	name string, declarations []src.Node, component *src.Interface, owner *dependencyOwner,
) (*dependencyContract, *compiler.Error) {
	contract := &dependencyContract{name: name, ports: make([]src.IO, 0, len(declarations))}
	frame := typeArgsFrame(component.TypeParams.Params, owner.args)
	for i := range declarations {
		ports, err := a.resolveDependencyIO(&declarations[i], frame, &owner.scope)
		if err != nil {
			return nil, err
		}
		contract.ports = append(contract.ports, ports)
	}
	return contract, nil
}

// resolveDependencyIO resolves interface arguments in the owner’s scope, then
// resolves the interface ports where the interface was declared.
func (a Analyzer) resolveDependencyIO(
	declaration *src.Node, frame map[string]ts.Def, ownerScope *src.Scope,
) (src.IO, *compiler.Error) {
	entity, location, err := ownerScope.Entity(declaration.EntityRef)
	if err != nil {
		return src.IO{}, entityLookupError(err, &declaration.EntityRef, "dependency interface", src.InterfaceEntity)
	}
	args, err := a.resolver.ResolveExprsWithFrame(declaration.TypeArgs, frame, *ownerScope)
	if err != nil {
		return src.IO{}, typeResolutionError(err, &declaration.Meta)
	}

	scope := ownerScope.Relocate(location)
	params := entity.Interface.TypeParams.Params
	if err := a.resolver.CheckArgsCompatibility(args, params, scope); err != nil {
		return src.IO{}, nodeTypeArgsError(err, src.InterfaceEntity, declaration, params)
	}
	inports, portErr := a.resolveDependencyPorts(entity.Interface.IO.In, params, args, &scope)
	if portErr != nil {
		return src.IO{}, portErr
	}
	outports, portErr := a.resolveDependencyPorts(entity.Interface.IO.Out, params, args, &scope)
	if portErr != nil {
		return src.IO{}, portErr
	}
	return src.IO{In: inports, Out: outports}, nil
}

// typeArgsFrame maps each parameter to its concrete argument for type resolution.
// The caller ensures the parameter and argument counts agree.
func typeArgsFrame(params []ts.Param, args []ts.Expr) map[string]ts.Def {
	frame := make(map[string]ts.Def, len(params))
	for i := range params {
		frame[params[i].Name] = ts.Def{BodyExpr: &args[i]}
	}
	return frame
}

// resolveDependencyPorts substitutes concrete arguments into each port’s type.
// Port names and array shapes are kept for the compatibility check.
func (a Analyzer) resolveDependencyPorts(
	ports map[string]src.Port, params []ts.Param, args []ts.Expr, scope *src.Scope,
) (map[string]src.Port, *compiler.Error) {
	resolved := make(map[string]src.Port, len(ports))
	for _, name := range slices.Sorted(maps.Keys(ports)) {
		port := ports[name]
		value, err := a.resolvePortTypeWithFrame(port, params, args, *scope)
		if err != nil {
			return nil, err
		}
		port.TypeExpr = value
		resolved[name] = port
	}
	return resolved, nil
}

// checkDependencyInterface checks a concrete candidate against every use of the
// binding. Ordinary components and overload candidates use the same check.
func (a Analyzer) checkDependencyInterface(
	required *dependencyContract, candidate *src.Interface, args []ts.Expr, scope *src.Scope,
) error {
	if len(args) != len(candidate.TypeParams.Params) {
		return fmt.Errorf("the component needs %d type arguments, got %d", len(candidate.TypeParams.Params), len(args))
	}
	frame := typeArgsFrame(candidate.TypeParams.Params, args)
	for i := range required.ports {
		ports := &required.ports[i]
		if err := a.checkDependencyPorts(ports.In, candidate.IO.In, frame, scope, true); err != nil {
			return err
		}
		if err := a.checkDependencyPorts(ports.Out, candidate.IO.Out, frame, scope, false); err != nil {
			return err
		}
	}
	return nil
}

// checkDependencyPorts compares names and array shapes, then checks type flow.
// Inputs must accept every promised value, and outputs must fit the promised types.
func (a Analyzer) checkDependencyPorts(
	required, candidate map[string]src.Port, frame map[string]ts.Def, scope *src.Scope, input bool,
) error {
	direction := "outport"
	if input {
		direction = "inport"
	}
	_, unnamed := required[""]
	if len(candidate) < len(required) || (input || unnamed) && len(candidate) != len(required) {
		return fmt.Errorf("the dependency declares %d %ss, but the component has %d", len(required), direction, len(candidate))
	}
	for _, name := range slices.Sorted(maps.Keys(required)) {
		want := required[name]
		actual, found := matchDependencyPort(candidate, name)
		if !found || want.IsArray != actual.IsArray {
			return fmt.Errorf("the component needs a matching %s named %#q", direction, name)
		}
		got, err := a.resolver.ResolveExprWithFrame(actual.TypeExpr, frame, *scope)
		if err != nil {
			return fmt.Errorf("resolve component %s type: %w", direction, err)
		}
		// Inputs accept the values the caller can send. Outputs may be more specific.
		from, to := got, want.TypeExpr
		if input {
			from, to = to, from
		}
		if a.resolver.IsSubtypeOf(from, to, *scope) != nil {
			return fmt.Errorf("the dependency's %s type is %#q and the component's is %#q", direction, want.TypeExpr.String(), got.String())
		}
	}
	return nil
}

// matchDependencyPort matches by name, or by position for the sole unnamed port.
// This lets an interface omit a name while the implementation still names it.
func matchDependencyPort(candidate map[string]src.Port, name string) (src.Port, bool) {
	if name == "" && len(candidate) == 1 {
		for port := range maps.Values(candidate) {
			return port, true
		}
	}
	port, ok := candidate[name]
	return port, ok
}
