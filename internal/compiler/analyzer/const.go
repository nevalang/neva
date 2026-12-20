package analyzer

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// analyzeConst validates a declaration and keeps its resolved type on the AST.
// References must fit that declaration just like literals do.
func (a Analyzer) analyzeConst(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	constant src.Const,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (src.Const, *compiler.Error) {
	if constant.Value.Message == nil && constant.Value.Ref == nil {
		return src.Const{}, &compiler.Error{
			Message: "constant has no value",
			Note:    "A constant must be a literal or a reference to another constant.",
			Meta:    &constant.Meta,
		}
	}

	if constant.Value.Ref != nil {
		found, err := a.getResolvedConstTypeByRef(*constant.Value.Ref, scope)
		if err != nil {
			return src.Const{}, err
		}
		resolvedType, err := a.analyzeTypeExpr(constant.TypeExpr, scope)
		if err != nil {
			return src.Const{}, err
		}
		if err := a.checkConstReference(&constant.Value, &found, &resolvedType, &scope); err != nil {
			return src.Const{}, err
		}
		constant.TypeExpr = resolvedType
		return constant, nil
	}

	resolvedType, err := a.analyzeTypeExpr(constant.TypeExpr, scope)
	if err != nil {
		return src.Const{}, err
	}

	typeName, known := getConstBaseTypeName(&resolvedType)
	if !known {
		return src.Const{}, compiler.NewInternalError(
			"type %#q of a constant resolved to an empty type expression", typeText(&constant.TypeExpr),
		)
	}
	kind, supported := constKinds[typeName]
	if !supported {
		return src.Const{}, unsupportedConstType(&constant, typeName)
	}

	if !kind.present(constant.Value.Message) {
		return src.Const{}, constValueMismatch(&constant, typeName, kind)
	}

	if err := a.checkConstValue(&constant.Value, &resolvedType, &scope); err != nil {
		return src.Const{}, err
	}
	constant.TypeExpr = resolvedType
	return constant, nil
}

// getConstBaseTypeName names the base type of a resolved constant type: a
// reference such as `int`, or `struct` and `union` for literal types. It
// reports false for an empty expression, which the resolver never returns.
func getConstBaseTypeName(resolved *ts.Expr) (string, bool) {
	if resolved.Inst != nil {
		return resolved.Inst.Ref.String(), true
	}
	switch resolved.Lit.Type() {
	case ts.StructLitType:
		return "struct", true
	case ts.UnionLitType:
		return "union", true
	case ts.EmptyLitType:
		return "", false
	}
	return "", false
}

// constKind describes which literal a constant of some base type must hold.
type constKind struct {
	// present reports whether the required literal is set. The parser sets
	// exactly one literal per value, so no other literal can be set as well.
	present func(*src.MsgLiteral) bool
	// requirement says what the constant must be, for the note.
	requirement string
}

//nolint:gochecknoglobals // Read-only table of constant kinds.
var constKinds = map[string]constKind{
	"bool": {
		requirement: "a boolean literal, `true` or `false`",
		present:     func(m *src.MsgLiteral) bool { return m.Bool != nil },
	},
	"int": {
		requirement: "an integer literal",
		present:     func(m *src.MsgLiteral) bool { return m.Int != nil },
	},
	// An integer literal is an `int`, so a float needs a decimal point, as in connections.
	"float": {
		requirement: "a float literal, written with a decimal point",
		present:     func(m *src.MsgLiteral) bool { return m.Float != nil },
	},
	"string": {
		requirement: "a string literal",
		present:     func(m *src.MsgLiteral) bool { return m.Str != nil },
	},
	"list": {
		requirement: "a list literal",
		present:     func(m *src.MsgLiteral) bool { return m.List != nil },
	},
	"dict": {
		requirement: "a dict literal",
		present:     func(m *src.MsgLiteral) bool { return m.DictOrStruct != nil },
	},
	"struct": {
		requirement: "a struct literal",
		present:     func(m *src.MsgLiteral) bool { return m.DictOrStruct != nil },
	},
	"union": {
		requirement: "a union tag value such as `Type::Tag`",
		present:     func(m *src.MsgLiteral) bool { return m.Union != nil },
	},
}

// constantTypeMeta locates the declared type of a constant, or the constant itself.
func constantTypeMeta(constant *src.Const) *core.Meta {
	meta := constant.Meta
	if hasMeta(&constant.TypeExpr.Meta) {
		meta = constant.TypeExpr.Meta
	}
	return &meta
}

// unsupportedConstType reports a constant whose type has no literal syntax.
func unsupportedConstType(constant *src.Const, typeName string) *compiler.Error {
	result := &compiler.Error{
		Message: fmt.Sprintf("type %#q can't be the type of a constant", typeText(&constant.TypeExpr)),
		Note: "A constant must have one of the types `bool`, `int`, `float`, `string`, " +
			"`list`, `dict`, a struct type, or a union type.",
		Meta: constantTypeMeta(constant),
	}
	if typeName == "bytes" {
		result.Note = "Bytes have no literal syntax, so a constant can't hold them."
		result.Help = []string{"build the bytes in the network with `bytes.FromString`"}
	}
	return result
}

// constValueMismatch reports a literal that doesn't match the constant's declared type.
func constValueMismatch(constant *src.Const, typeName string, kind constKind) *compiler.Error {
	meta := constant.Meta
	valueText := constant.Value.Message.String()
	if hasMeta(&constant.Value.Message.Meta) {
		meta = constant.Value.Message.Meta
		if meta.Text != "" {
			valueText = meta.Text
		}
	}

	return &compiler.Error{
		Message: fmt.Sprintf(
			"%#q can't be the value of a constant of type %#q",
			valueText, typeText(&constant.TypeExpr),
		),
		Note: fmt.Sprintf(
			"A constant of type %#q must be %s.",
			typeText(&constant.TypeExpr), kind.requirement,
		),
		Help: floatLiteralHelp(constant.Value.Message, typeName),
		Meta: &meta,
	}
}

// floatLiteralHelp suggests the float spelling of an integer literal written
// where a float is expected, since that is the only fix for this mismatch.
func floatLiteralHelp(msg *src.MsgLiteral, typeName string) []string {
	if typeName != "float" || msg.Int == nil {
		return nil
	}
	return []string{fmt.Sprintf("write `%d.0`", *msg.Int)}
}

// constValueMeta locates a constant value, as precisely as the AST allows.
func constValueMeta(value *src.ConstValue, fallback *core.Meta) core.Meta {
	switch {
	case hasMeta(&value.Meta):
		return value.Meta
	case value.Message != nil && hasMeta(&value.Message.Meta):
		return value.Message.Meta
	case value.Ref != nil && hasMeta(&value.Ref.Meta):
		return value.Ref.Meta
	}
	return *fallback
}
