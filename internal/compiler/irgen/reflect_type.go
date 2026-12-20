package irgen

import (
	"errors"
	"fmt"
	"maps"
	"slices"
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
	return &ir.Message{Type: ir.MsgTypeList, List: builder.nodes}, nil
}

// reflectTypeMessageBuilder writes Type's flat node list. A named type gets
// its index before its definition is expanded, so a recursive reference to it
// becomes a back-edge to that index and the graph stays finite.
type reflectTypeMessageBuilder struct {
	named map[string]int64
	nodes []ir.Message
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
	b.nodes = append(b.nodes, ir.Message{})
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
func (b *reflectTypeMessageBuilder) node(expr ts.Expr, scope src.Scope) (ir.Message, error) {
	if expr.Lit != nil {
		return b.literalNode(*expr.Lit, scope)
	}
	if expr.Inst == nil {
		return ir.Message{}, errors.New("empty type expression")
	}

	if node, isBuiltin, err := b.builtinNode(*expr.Inst, scope); isBuiltin || err != nil {
		return node, err
	}

	named, _, err := lookupNamedType(expr, scope)
	if err != nil {
		return ir.Message{}, err
	}
	// An alias or another named body is described by the node of its body.
	return b.node(instantiateDef(named.def, expr.Inst.Args), named.scope)
}

//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func (b *reflectTypeMessageBuilder) builtinNode(
	expr ts.InstExpr,
	scope src.Scope,
) (ir.Message, bool, error) {
	if expr.Ref.Pkg != "" {
		return ir.Message{}, false, nil
	}
	switch expr.Ref.Name {
	case "any", "bool", "int", "float", "string", "bytes":
		if len(expr.Args) != 0 {
			return ir.Message{}, true, fmt.Errorf("scalar type %q has type arguments", expr.Ref.Name)
		}
		return reflectTypeVariant(capitalize(expr.Ref.Name), nil), true, nil
	case "list", "dict":
		if len(expr.Args) != 1 {
			return ir.Message{}, true, fmt.Errorf("%s type requires one item type", expr.Ref.Name)
		}
		item, err := b.add(expr.Args[0], scope)
		if err != nil {
			return ir.Message{}, true, err
		}
		return reflectTypeVariant(capitalize(expr.Ref.Name), &ir.Message{
			Type: ir.MsgTypeInt,
			Int:  item,
		}), true, nil
	default:
		return ir.Message{}, false, nil
	}
}

//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func (b *reflectTypeMessageBuilder) literalNode(expr ts.LitExpr, scope src.Scope) (ir.Message, error) {
	switch expr.Type() {
	case ts.StructLitType:
		return b.structNode(expr.Struct, scope)
	case ts.UnionLitType:
		return b.unionNode(expr.Union, scope)
	case ts.EmptyLitType:
		return ir.Message{}, errors.New("reflect type cannot lower empty literal")
	default:
		return ir.Message{}, fmt.Errorf("reflect type cannot lower literal kind %d", expr.Type())
	}
}

//nolint:gocritic // Scopes are passed by value across IR lowering.
func (b *reflectTypeMessageBuilder) structNode(
	fields map[string]ts.Expr,
	scope src.Scope,
) (ir.Message, error) {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)

	messages := make([]ir.Message, 0, len(names))
	for _, name := range names {
		node, err := b.add(fields[name], scope)
		if err != nil {
			return ir.Message{}, fmt.Errorf("struct field %q: %w", name, err)
		}
		messages = append(messages, ir.Message{
			Type: ir.MsgTypeStruct,
			DictOrStruct: map[string]ir.Message{
				"name": {Type: ir.MsgTypeString, String: name},
				"node": {Type: ir.MsgTypeInt, Int: node},
			},
		})
	}

	return reflectTypeVariant("Struct", &ir.Message{Type: ir.MsgTypeList, List: messages}), nil
}

//nolint:gocritic // Scopes are passed by value across IR lowering.
func (b *reflectTypeMessageBuilder) unionNode(
	cases map[string]*ts.Expr,
	scope src.Scope,
) (ir.Message, error) {
	tags := make([]string, 0, len(cases))
	for tag := range cases {
		tags = append(tags, tag)
	}
	sort.Strings(tags)

	messages := make([]ir.Message, 0, len(tags))
	for _, tag := range tags {
		data := ir.Message{Type: ir.MsgTypeUnion, Union: ir.UnionMessage{Tag: "None"}}
		if cases[tag] != nil {
			node, err := b.add(*cases[tag], scope)
			if err != nil {
				return ir.Message{}, fmt.Errorf("union case %q: %w", tag, err)
			}
			data = ir.Message{
				Type: ir.MsgTypeUnion,
				Union: ir.UnionMessage{
					Tag:  "Some",
					Data: &ir.Message{Type: ir.MsgTypeInt, Int: node},
				},
			}
		}
		messages = append(messages, ir.Message{
			Type: ir.MsgTypeStruct,
			DictOrStruct: map[string]ir.Message{
				"tag":  {Type: ir.MsgTypeString, String: tag},
				"data": data,
			},
		})
	}

	return reflectTypeVariant("Union", &ir.Message{Type: ir.MsgTypeList, List: messages}), nil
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

	scope = relocateScopeToExpr(expr, scope)
	def, location, err := lookupTypeDef(*expr.Inst, scope)
	if err != nil {
		return namedType{}, false, err
	}
	if def.BodyExpr == nil {
		return namedType{}, false, fmt.Errorf("type %s has no structural description", expr.Inst.Ref.String())
	}
	if len(def.Params) != len(expr.Inst.Args) {
		return namedType{}, false, fmt.Errorf(
			"type %s needs %d type arguments, got %d",
			expr.Inst.Ref.String(),
			len(def.Params),
			len(expr.Inst.Args),
		)
	}

	// Build a canonical key for this instantiated named type so
	// reflectTypeMessageBuilder.named can deduplicate repeated and recursive
	// references. Each type name in the expression and its arguments is
	// resolved to its declaration's module and package rather than its local
	// spelling, so identically named types from different packages stay distinct
	// and different import aliases for the same type share one node.
	key, err := typeIdentityKey(expr, scope)
	if err != nil {
		return namedType{}, false, err
	}

	return namedType{
		def:   def,
		scope: scope.Relocate(location),
		key:   key,
	}, true, nil
}

// relocateScopeToExpr returns a scope at expr's source location when expr
// carries one, and falls back to fallbackScope otherwise.
//
// Instantiation can embed type expressions written in different packages into
// one type, so an expression with its own location must be resolved there.
// Resolved expressions built by the typesystem (structs, unions, base types)
// and synthetic expressions in tests legitimately have a zero Location and
// keep fallbackScope.
//
//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func relocateScopeToExpr(expr ts.Expr, fallbackScope src.Scope) src.Scope {
	if expr.Meta.Location != (core.Location{}) {
		return fallbackScope.Relocate(expr.Meta.Location)
	}
	return fallbackScope
}

// lookupTypeDef resolves expr to its type definition and declaration location.
// It uses scope.Entity instead of scope.GetType because GetType returns the
// abstract ts.Scope interface without exposing core.Location and does not
// check that the resolved entity is a type.
//
//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func lookupTypeDef(expr ts.InstExpr, scope src.Scope) (ts.Def, core.Location, error) {
	entity, location, err := scope.Entity(expr.Ref)
	if err != nil {
		return ts.Def{}, core.Location{}, fmt.Errorf("type %s: %w", expr.Ref.String(), err)
	}
	if entity.Kind != src.TypeEntity {
		return ts.Def{}, core.Location{}, fmt.Errorf("%s is not a type", expr.Ref.String())
	}
	return entity.Type, location, nil
}

// typeIdentityKey identifies the type that expr, written in scope, denotes.
// Each reference becomes the module, package and name of the declaration it
// resolves to, so one spelling in two packages gets two keys and two spellings
// of one declaration, such as different import aliases, get one key.
//
//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func typeIdentityKey(expr ts.Expr, scope src.Scope) (string, error) {
	if expr.Lit != nil {
		return literalIdentityKey(*expr.Lit, scope)
	}
	if expr.Inst == nil {
		return "", errors.New("empty type expression")
	}

	ref := expr.Inst.Ref
	scope = relocateScopeToExpr(expr, scope)
	var key string
	switch {
	case ts.IsTypeParamRef(ref):
		return "", fmt.Errorf("type parameter %s is not instantiated", ref.Name)
	case ref.Pkg == "" && isReflectBuiltin(ref.Name):
		key = ref.Name
	default:
		_, location, err := lookupTypeDef(*expr.Inst, scope)
		if err != nil {
			return "", err
		}
		key = fmt.Sprintf("%s/%s.%s", location.ModRef, location.Package, ref.Name)
	}
	if len(expr.Inst.Args) == 0 {
		return key, nil
	}

	args := make([]string, 0, len(expr.Inst.Args))
	for _, arg := range expr.Inst.Args {
		argKey, err := typeIdentityKey(arg, scope)
		if err != nil {
			return "", err
		}
		args = append(args, argKey)
	}
	return key + "<" + strings.Join(args, ",") + ">", nil
}

// literalIdentityKey is typeIdentityKey for struct and union literals. Fields
// and tags are sorted, so the order they are written in does not matter.
//
//nolint:gocritic // Type expressions and scopes are passed by value across IR lowering.
func literalIdentityKey(lit ts.LitExpr, scope src.Scope) (string, error) {
	var (
		kind  string
		parts []string
	)
	switch lit.Type() {
	case ts.StructLitType:
		kind = "struct"
		for _, name := range slices.Sorted(maps.Keys(lit.Struct)) {
			fieldKey, err := typeIdentityKey(lit.Struct[name], scope)
			if err != nil {
				return "", err
			}
			parts = append(parts, name+":"+fieldKey)
		}
	case ts.UnionLitType:
		kind = "union"
		for _, tag := range slices.Sorted(maps.Keys(lit.Union)) {
			if lit.Union[tag] == nil {
				parts = append(parts, tag)
				continue
			}
			payloadKey, err := typeIdentityKey(*lit.Union[tag], scope)
			if err != nil {
				return "", err
			}
			parts = append(parts, tag+":"+payloadKey)
		}
	case ts.EmptyLitType:
		return "", errors.New("empty type literal")
	}
	return kind + "{" + strings.Join(parts, ",") + "}", nil
}

// instantiateDef returns a generic definition's body with its parameters
// replaced by args.
//
//nolint:gocritic // Definitions are passed by value across IR lowering.
func instantiateDef(def ts.Def, args []ts.Expr) ts.Expr {
	body := ts.ReferTypeParams(*def.BodyExpr, def.Params)
	return ts.InstantiateTypeParams(body, typeArgsByParam(def.Params, args))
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
