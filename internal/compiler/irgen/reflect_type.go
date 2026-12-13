package irgen

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/nevalang/neva/internal/compiler/ir"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// reflectTypeMessage lowers one instantiated type expression into the ordinary
// std/reflect.Type wire value. It deliberately emits only ir.Message values:
// IR and generated Go do not import or depend on the public reflect package.
//
// scope is where expr was written. A reference that carries its own source
// location is looked up there instead, because instantiation puts expressions
// written in different packages into one type.
//
//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func reflectTypeMessage(expr ts.Expr, scope src.Scope) (*ir.Message, error) {
	builder := reflectTypeMessageBuilder{named: map[string]int64{}}
	if _, err := builder.add(expr, scope); err != nil {
		return nil, fmt.Errorf("lower #bind_type %s: %w", expr.String(), err)
	}

	nodes := minimizeTypeGraph(builder.nodes)
	messages := make([]ir.Message, len(nodes))
	for i := range nodes {
		messages[i] = nodes[i].message()
	}
	return &ir.Message{Type: ir.MsgTypeList, List: messages}, nil
}

// reflectTypeMessageBuilder writes Type's flat node list. A named type gets
// its index before its definition is expanded, so a recursive reference to it
// becomes a back-edge to that index and the graph stays finite.
type reflectTypeMessageBuilder struct {
	named map[string]int64
	nodes []typeNode
}

// typeNode is one std/reflect.TypeNode before it is encoded as a message.
type typeNode struct {
	// kind is the TypeNode tag: Int, List, Struct, and so on.
	kind string
	// labels are the sorted field names of a Struct or case tags of a Union.
	labels []string
	// edges are the indexes of the item type of a List or Dict, or of the type
	// of every label. A Union case without data has edge -1.
	edges []int64
}

// namedType is a reference to a declared, non-builtin type together with the
// scope of its declaration.
type namedType struct {
	key   string
	scope src.Scope
	def   ts.Def
}

//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func (b *reflectTypeMessageBuilder) add(expr ts.Expr, scope src.Scope) (int64, error) {
	named, isNamed, err := lookupNamedType(expr, scope)
	if err != nil {
		return 0, err
	}
	if isNamed {
		if index, found := b.named[named.key]; found {
			return index, nil
		}
	}

	index := int64(len(b.nodes))
	b.nodes = append(b.nodes, typeNode{})
	if isNamed {
		b.named[named.key] = index
	}

	node, err := b.node(expr, scope)
	if err != nil {
		return 0, err
	}
	b.nodes[index] = node
	return index, nil
}

//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func (b *reflectTypeMessageBuilder) node(expr ts.Expr, scope src.Scope) (typeNode, error) {
	if expr.Lit != nil {
		return b.literalNode(*expr.Lit, scope)
	}
	if expr.Inst == nil {
		return typeNode{}, errors.New("empty type expression")
	}

	if node, isBuiltin, err := b.builtinNode(*expr.Inst, scope); isBuiltin || err != nil {
		return node, err
	}

	named, _, err := lookupNamedType(expr, scope)
	if err != nil {
		return typeNode{}, err
	}
	// An alias or another named body is described by the node of its body.
	return b.node(instantiateDef(named.def, expr.Inst.Args), named.scope)
}

//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func (b *reflectTypeMessageBuilder) builtinNode(
	expr ts.InstExpr,
	scope src.Scope,
) (typeNode, bool, error) {
	if expr.Ref.Pkg != "" {
		return typeNode{}, false, nil
	}
	switch expr.Ref.Name {
	case "any", "bool", "int", "float", "string", "bytes":
		if len(expr.Args) != 0 {
			return typeNode{}, true, fmt.Errorf("scalar type %q has type arguments", expr.Ref.Name)
		}
		return typeNode{kind: capitalize(expr.Ref.Name)}, true, nil
	case "list", "dict":
		if len(expr.Args) != 1 {
			return typeNode{}, true, fmt.Errorf("%s type requires one item type", expr.Ref.Name)
		}
		item, err := b.add(expr.Args[0], scope)
		if err != nil {
			return typeNode{}, true, err
		}
		return typeNode{kind: capitalize(expr.Ref.Name), edges: []int64{item}}, true, nil
	default:
		return typeNode{}, false, nil
	}
}

//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func (b *reflectTypeMessageBuilder) literalNode(expr ts.LitExpr, scope src.Scope) (typeNode, error) {
	switch expr.Type() {
	case ts.StructLitType:
		return b.structNode(expr.Struct, scope)
	case ts.UnionLitType:
		return b.unionNode(expr.Union, scope)
	case ts.EmptyLitType:
		return typeNode{}, errors.New("reflect type cannot lower empty literal")
	default:
		return typeNode{}, fmt.Errorf("reflect type cannot lower literal kind %d", expr.Type())
	}
}

//nolint:gocritic // Scopes are passed by value across IR lowering.
func (b *reflectTypeMessageBuilder) structNode(
	fields map[string]ts.Expr,
	scope src.Scope,
) (typeNode, error) {
	node := typeNode{kind: "Struct", labels: sortedKeys(fields)}
	for _, name := range node.labels {
		field, err := b.add(fields[name], scope)
		if err != nil {
			return typeNode{}, fmt.Errorf("struct field %q: %w", name, err)
		}
		node.edges = append(node.edges, field)
	}
	return node, nil
}

//nolint:gocritic // Scopes are passed by value across IR lowering.
func (b *reflectTypeMessageBuilder) unionNode(
	cases map[string]*ts.Expr,
	scope src.Scope,
) (typeNode, error) {
	node := typeNode{kind: "Union", labels: sortedKeys(cases)}
	for _, tag := range node.labels {
		data := int64(-1)
		if cases[tag] != nil {
			var err error
			if data, err = b.add(*cases[tag], scope); err != nil {
				return typeNode{}, fmt.Errorf("union case %q: %w", tag, err)
			}
		}
		node.edges = append(node.edges, data)
	}
	return node, nil
}

// minimizeTypeGraph merges nodes that describe the same type and returns the
// smallest graph with the root at index 0.
//
// The builder shares a node only between references to the same named type.
// Equal types can still get several nodes: an alias and the type it names, or
// a recursive type whose body the analyzer already expanded once. Nodes are
// equal when their kinds, labels and the types behind their edges are equal,
// which partition refinement (DFA minimization) finds even through cycles.
func minimizeTypeGraph(nodes []typeNode) []typeNode {
	classes := make([]int, len(nodes))
	for count := 1; ; {
		ids := map[string]int{}
		next := make([]int, len(nodes))
		for node := range nodes {
			signature := nodes[node].signature(classes[node], classes)
			id, found := ids[signature]
			if !found {
				id = len(ids)
				ids[signature] = id
			}
			next[node] = id
		}
		classes = next
		// Each signature includes the node's previous class, so a round can
		// only split classes. When it splits none, no later round will.
		if len(ids) == count {
			break
		}
		count = len(ids)
	}

	minimized := make([]typeNode, 0, len(nodes))
	indexes := map[int]int64{}
	var visit func(int64) int64
	visit = func(old int64) int64 {
		if index, found := indexes[classes[old]]; found {
			return index
		}
		index := int64(len(minimized))
		indexes[classes[old]] = index
		minimized = append(minimized, typeNode{})

		node := typeNode{kind: nodes[old].kind, labels: nodes[old].labels}
		for _, edge := range nodes[old].edges {
			if edge >= 0 {
				edge = visit(edge)
			}
			node.edges = append(node.edges, edge)
		}
		minimized[index] = node
		return index
	}
	visit(0)

	return minimized
}

// signature describes a node by its class and the classes behind its edges.
func (n typeNode) signature(class int, classes []int) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "%d %s %q", class, n.kind, n.labels)
	for _, edge := range n.edges {
		target := -1
		if edge >= 0 {
			target = classes[edge]
		}
		fmt.Fprintf(&builder, " %d", target)
	}
	return builder.String()
}

// message encodes the node as a std/reflect.TypeNode union message.
func (n typeNode) message() ir.Message {
	switch n.kind {
	case "List", "Dict":
		return reflectTypeVariant(n.kind, &ir.Message{Type: ir.MsgTypeInt, Int: n.edges[0]})
	case "Struct":
		fields := make([]ir.Message, len(n.labels))
		for i, name := range n.labels {
			fields[i] = ir.Message{
				Type: ir.MsgTypeStruct,
				DictOrStruct: map[string]ir.Message{
					"name": {Type: ir.MsgTypeString, String: name},
					"node": {Type: ir.MsgTypeInt, Int: n.edges[i]},
				},
			}
		}
		return reflectTypeVariant("Struct", &ir.Message{Type: ir.MsgTypeList, List: fields})
	case "Union":
		cases := make([]ir.Message, len(n.labels))
		for index, tag := range n.labels {
			data := ir.Message{Type: ir.MsgTypeUnion, Union: ir.UnionMessage{Tag: "None"}}
			if n.edges[index] >= 0 {
				data.Union = ir.UnionMessage{
					Tag:  "Some",
					Data: &ir.Message{Type: ir.MsgTypeInt, Int: n.edges[index]},
				}
			}
			cases[index] = ir.Message{
				Type: ir.MsgTypeStruct,
				DictOrStruct: map[string]ir.Message{
					"tag":  {Type: ir.MsgTypeString, String: tag},
					"data": data,
				},
			}
		}
		return reflectTypeVariant("Union", &ir.Message{Type: ir.MsgTypeList, List: cases})
	default:
		return reflectTypeVariant(n.kind, nil)
	}
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// lookupNamedType finds the declaration of a non-builtin type reference. It
// reports false for literals and builtin types, which have no declaration to
// share between several references.
//
//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func lookupNamedType(expr ts.Expr, scope src.Scope) (namedType, bool, error) {
	if expr.Inst == nil || (expr.Inst.Ref.Pkg == "" && isReflectBuiltin(expr.Inst.Ref.Name)) {
		return namedType{}, false, nil
	}
	if ts.IsTypeParamRef(expr.Inst.Ref) {
		return namedType{}, false, fmt.Errorf("type parameter %s is not instantiated", expr.Inst.Ref.Name)
	}

	if expr.Meta.Location != (core.Location{}) {
		scope = scope.Relocate(expr.Meta.Location)
	}
	entity, location, err := scope.Entity(expr.Inst.Ref)
	if err != nil {
		return namedType{}, false, fmt.Errorf("type %s: %w", expr.Inst.Ref.String(), err)
	}
	if entity.Kind != src.TypeEntity {
		return namedType{}, false, fmt.Errorf("%s is not a type", expr.Inst.Ref.String())
	}
	if entity.Type.BodyExpr == nil {
		return namedType{}, false, fmt.Errorf("type %s has no structural description", expr.Inst.Ref.String())
	}
	if len(entity.Type.Params) != len(expr.Inst.Args) {
		return namedType{}, false, fmt.Errorf(
			"type %s needs %d type arguments, got %d",
			expr.Inst.Ref.String(),
			len(entity.Type.Params),
			len(expr.Inst.Args),
		)
	}

	return namedType{
		def:   entity.Type,
		scope: scope.Relocate(location),
		key:   fmt.Sprintf("%v.%s%s", location, expr.Inst.Ref.Name, typeArgsString(expr.Inst.Args)),
	}, true, nil
}

// instantiateDef returns a generic definition's body with its parameters
// replaced by args.
//
//nolint:gocritic // Definitions are passed by value across IR lowering.
func instantiateDef(def ts.Def, args []ts.Expr) ts.Expr {
	body := ts.ReferTypeParams(*def.BodyExpr, def.Params)
	return ts.InstantiateTypeParams(body, typeArgsByParam(def.Params, args))
}

func typeArgsString(args []ts.Expr) string {
	if len(args) == 0 {
		return ""
	}
	return ts.Expr{Inst: &ts.InstExpr{Args: args}}.String()
}

func reflectTypeVariant(tag string, data *ir.Message) ir.Message {
	return ir.Message{
		Type: ir.MsgTypeUnion,
		Union: ir.UnionMessage{
			Tag:  tag,
			Data: data,
		},
	}
}

func isReflectBuiltin(name string) bool {
	switch name {
	case "any", "bool", "int", "float", "string", "bytes", "list", "dict":
		return true
	default:
		return false
	}
}

func capitalize(value string) string {
	return string(value[0]-'a'+'A') + value[1:]
}
