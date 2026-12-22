package analyzer

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
)

// checkConstReference compares the referenced declaration with the expected type.
// A reference keeps the type its own declaration assigned to it.
func (a Analyzer) checkConstReference(value *src.ConstValue, got, want *ts.Expr, scope *src.Scope) *compiler.Error {
	if err := a.resolver.IsSubtypeOf(*got, *want, *scope); err != nil {
		return typeMismatchError(err, &mismatchContext{
			meta: value.Ref.Meta, from: value.Ref.String(), to: want.String(),
			fromType: *got, toType: *want, fromNoun: "the constant", toNoun: "type", verb: "used as",
		})
	}
	return nil
}

// checkConstValue checks one literal or reference against its expected type.
// Composite literals recurse so a valid outer shape cannot hide an invalid child.
func (a Analyzer) checkConstValue(value *src.ConstValue, want *ts.Expr, scope *src.Scope) *compiler.Error {
	if value.Ref != nil {
		got, err := a.getResolvedConstTypeByRef(*value.Ref, *scope)
		if err != nil {
			return err
		}
		return a.checkConstReference(value, &got, want, scope)
	}

	msg := value.Message
	if msg.Union != nil {
		return a.checkConstUnion(msg.Union, want, scope)
	}
	if scope.IsTopType(*want) && msg.List == nil && msg.DictOrStruct == nil {
		return nil
	}

	want, err := a.resolveConstBackEdge(want, scope)
	if err != nil {
		return err
	}
	kindName, _ := getConstBaseTypeName(want)
	kind, supported := constKinds[kindName]
	if !supported || !kind.present(msg) {
		result := &compiler.Error{
			Message: fmt.Sprintf("%#q can't be a constant value of type %#q", cmp.Or(msg.Meta.Text, value.String()), want.String()),
			Help:    floatLiteralHelp(msg, kindName),
			Meta:    &msg.Meta,
		}
		if supported {
			result.Note = fmt.Sprintf("A constant value of type %#q must be %s.", want.String(), kind.requirement)
		}
		return result
	}

	return a.checkConstLiteralContents(msg, want, scope, kindName)
}

// resolveConstBackEdge expands a recursive reference only when a finite
// literal reaches it. The enclosing resolved type keeps it as a reference.
func (a Analyzer) resolveConstBackEdge(want *ts.Expr, scope *src.Scope) (*ts.Expr, *compiler.Error) {
	kindName, _ := getConstBaseTypeName(want)
	if _, supported := constKinds[kindName]; supported || want.Inst == nil || scope.IsTopType(*want) {
		return want, nil
	}
	resolved, err := a.analyzeTypeExpr(*want, *scope)
	if err != nil {
		return nil, err
	}
	return &resolved, nil
}

// checkConstLiteralContents checks the children of a literal whose outer kind
// already matches. The declared container type supplies each child's expected type.
func (a Analyzer) checkConstLiteralContents(msg *src.MsgLiteral, want *ts.Expr, scope *src.Scope, kindName string) *compiler.Error {
	switch kindName {
	case "list":
		for i := range msg.List {
			if err := a.checkConstValue(&msg.List[i], &want.Inst.Args[0], scope); err != nil {
				return err
			}
		}
	case "dict":
		for _, key := range slices.Sorted(maps.Keys(msg.DictOrStruct)) {
			item := msg.DictOrStruct[key]
			if err := a.checkConstValue(&item, &want.Inst.Args[0], scope); err != nil {
				return err
			}
		}
	case "struct":
		return a.checkConstStruct(msg, want, scope)
	}
	return nil
}

// checkConstStruct validates field names, their values, and required fields.
// It checks names in a stable order so the first diagnostic is repeatable.
func (a Analyzer) checkConstStruct(msg *src.MsgLiteral, want *ts.Expr, scope *src.Scope) *compiler.Error {
	for _, name := range slices.Sorted(maps.Keys(msg.DictOrStruct)) {
		value := msg.DictOrStruct[name]
		field, ok := want.Lit.Struct[name]
		if !ok {
			meta := constValueMeta(&value, &msg.Meta)
			return &compiler.Error{Message: fmt.Sprintf("constant has unknown field %#q", name), Meta: &meta}
		}
		if err := a.checkConstValue(&value, &field, scope); err != nil {
			return err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(want.Lit.Struct)) {
		if _, ok := msg.DictOrStruct[name]; !ok {
			return &compiler.Error{Message: fmt.Sprintf("constant is missing field %#q", name), Meta: &msg.Meta}
		}
	}
	return nil
}

// checkConstUnion validates the selected tag and its payload against its
// constructor, then checks whether that variant fits the expected type.
func (a Analyzer) checkConstUnion(literal *src.UnionLiteral, want *ts.Expr, scope *src.Scope) *compiler.Error {
	unionType, err := a.resolveUnionTypeFromLiteral(literal, nil, *scope)
	if err != nil {
		return err
	}
	payload, ok := unionType.Lit.Union[literal.Tag]
	if !ok {
		return noSuchTagError(literal.EntityRef.String(), &unionType, literal.Tag, &literal.Meta)
	}
	if payload == nil && literal.Data != nil {
		return &compiler.Error{
			Message: fmt.Sprintf("constant has the wrong payload for tag %#q", literal.Tag),
			Note:    "A tag declared without a payload type can't carry a value.",
			Meta:    &literal.Meta,
		}
	}
	if literal.Data == nil {
		// A standalone tag can be stored as a tag-only value. It cannot
		// satisfy a constant type that requires this tag to carry a payload.
		payload = nil
	}

	// Only the selected variant is present in this value.
	unionType.Lit = &ts.LitExpr{Union: map[string]*ts.Expr{literal.Tag: payload}}
	if err := a.resolver.IsSubtypeOf(unionType, *want, *scope); err != nil {
		return typeMismatchError(err, &mismatchContext{
			meta: literal.Meta, from: literal.Meta.Text, to: want.String(),
			fromType: unionType, toType: *want, fromNoun: "the constant", toNoun: "type", verb: "used as",
		})
	}
	if payload != nil {
		return a.checkConstValue(literal.Data, payload, scope)
	}
	return nil
}
