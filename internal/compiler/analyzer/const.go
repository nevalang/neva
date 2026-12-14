package analyzer

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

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

	if constant.Value.Message == nil { // is ref
		found, _, err := scope.GetConst(*constant.Value.Ref)
		if err != nil {
			return src.Const{}, &compiler.Error{
				Message: err.Error(),
				Meta:    &constant.Meta,
			}
		}
		return a.analyzeConst(found, scope)
	}

	resolvedType, err := a.analyzeTypeExpr(constant.TypeExpr, scope)
	if err != nil {
		return src.Const{}, err
	}

	typeName := constTypeName(&resolvedType)
	kind, ok := constKinds[typeName]
	if !ok {
		return src.Const{}, unsupportedConstType(constant)
	}

	if typeName == "bytes" {
		return src.Const{}, &compiler.Error{
			Message: "constants of type `bytes` are not supported",
			Note:    "Bytes have no literal syntax, so a constant can't hold them.",
			Help:    []string{"build the bytes in the network with `bytes.FromString`"},
			Meta:    constantTypeMeta(constant),
		}
	}

	msg := constant.Value.Message
	if !kind.present(msg) {
		return src.Const{}, constValueMismatch(constant, kind)
	}
	if kind.hasOthers(msg) {
		// The parser produces one literal at a time, so this is not a user mistake.
		return src.Const{}, compiler.NewInternalError(
			"constant of type %#q holds several values at once", typeName,
		)
	}

	return src.Const{
		TypeExpr: resolvedType,
		Value:    constant.Value,
		Meta:     constant.Meta,
	}, nil
}

// constTypeName names the base type of a resolved constant type: a reference
// such as `int`, `union`, or `struct`.
func constTypeName(resolved *ts.Expr) string {
	switch {
	case resolved.Inst != nil:
		return resolved.Inst.Ref.String()
	case resolved.Lit != nil && resolved.Lit.Union != nil:
		return "union"
	case resolved.Lit != nil && resolved.Lit.Struct != nil:
		return "struct"
	}
	return ""
}

// constKind describes which literal a constant of some base type must hold.
type constKind struct {
	// present reports whether the required literal is set.
	present func(*src.MsgLiteral) bool
	// hasOthers reports whether a literal of another kind is set as well.
	hasOthers func(*src.MsgLiteral) bool
	// requirement says what the constant must be, for the note.
	requirement string
}

func anySet(values ...bool) bool {
	for _, set := range values {
		if set {
			return true
		}
	}
	return false
}

//nolint:gochecknoglobals // Read-only table of constant kinds.
var constKinds = map[string]constKind{
	"bool": {
		requirement: "a boolean literal, `true` or `false`",
		present:     func(m *src.MsgLiteral) bool { return m.Bool != nil },
		hasOthers: func(m *src.MsgLiteral) bool {
			return anySet(m.Int != nil, m.Float != nil, m.Str != nil, m.List != nil, m.DictOrStruct != nil, m.Union != nil)
		},
	},
	"int": {
		requirement: "an integer literal",
		present:     func(m *src.MsgLiteral) bool { return m.Int != nil },
		hasOthers: func(m *src.MsgLiteral) bool {
			return anySet(m.Bool != nil, m.Float != nil, m.Str != nil, m.List != nil, m.DictOrStruct != nil, m.Union != nil)
		},
	},
	// A float constant may hold an integer literal: the desugarer turns it into a float.
	"float": {
		requirement: "a float or an integer literal",
		present:     func(m *src.MsgLiteral) bool { return m.Float != nil || m.Int != nil },
		hasOthers: func(m *src.MsgLiteral) bool {
			return anySet(
				m.Float != nil && m.Int != nil,
				m.Bool != nil, m.Str != nil, m.List != nil, m.DictOrStruct != nil, m.Union != nil,
			)
		},
	},
	"string": {
		requirement: "a string literal",
		present:     func(m *src.MsgLiteral) bool { return m.Str != nil },
		hasOthers: func(m *src.MsgLiteral) bool {
			return anySet(m.Bool != nil, m.Int != nil, m.Float != nil, m.List != nil, m.DictOrStruct != nil, m.Union != nil)
		},
	},
	"bytes": {
		requirement: "a bytes literal",
		present:     func(*src.MsgLiteral) bool { return true },
		hasOthers:   func(*src.MsgLiteral) bool { return false },
	},
	"list": {
		requirement: "a list literal",
		present:     func(m *src.MsgLiteral) bool { return m.List != nil },
		hasOthers: func(m *src.MsgLiteral) bool {
			return anySet(m.Bool != nil, m.Int != nil, m.Float != nil, m.DictOrStruct != nil, m.Union != nil)
		},
	},
	"dict": {
		requirement: "a dict literal",
		present:     func(m *src.MsgLiteral) bool { return m.DictOrStruct != nil },
		hasOthers: func(m *src.MsgLiteral) bool {
			return anySet(m.Bool != nil, m.Int != nil, m.Float != nil, m.List != nil, m.Union != nil)
		},
	},
	"struct": {
		requirement: "a struct literal",
		present:     func(m *src.MsgLiteral) bool { return m.DictOrStruct != nil },
		hasOthers: func(m *src.MsgLiteral) bool {
			return anySet(m.Bool != nil, m.Int != nil, m.Float != nil, m.List != nil, m.Union != nil)
		},
	},
	"union": {
		requirement: "a union tag value such as `Type::Tag`",
		present:     func(m *src.MsgLiteral) bool { return m.Union != nil },
		hasOthers: func(m *src.MsgLiteral) bool {
			return anySet(m.Bool != nil, m.Int != nil, m.Float != nil, m.List != nil, m.DictOrStruct != nil)
		},
	},
}

// constantTypeMeta locates the declared type of a constant, or the constant itself.
//
//nolint:gocritic // Meta, AST nodes and type expressions are value objects throughout the analyzer.
func constantTypeMeta(constant src.Const) *core.Meta {
	meta := constant.Meta
	if hasMeta(constant.TypeExpr.Meta) {
		meta = constant.TypeExpr.Meta
	}
	return &meta
}

//nolint:gocritic // Meta, AST nodes and type expressions are value objects throughout the analyzer.
func unsupportedConstType(constant src.Const) *compiler.Error {
	return &compiler.Error{
		Message: fmt.Sprintf("type %#q can't be the type of a constant", typeText(constant.TypeExpr)),
		Note: "A constant must have one of the types `bool`, `int`, `float`, `string`, " +
			"`list`, `dict`, a struct type, or a union type.",
		Meta: constantTypeMeta(constant),
	}
}

// constValueMismatch reports a literal that doesn't match the constant's declared type.
//
//nolint:gocritic // Meta, AST nodes and type expressions are value objects throughout the analyzer.
func constValueMismatch(constant src.Const, kind constKind) *compiler.Error {
	meta := constant.Meta
	valueText := constant.Value.Message.String()
	if hasMeta(constant.Value.Message.Meta) {
		meta = constant.Value.Message.Meta
		if meta.Text != "" {
			valueText = meta.Text
		}
	}

	return &compiler.Error{
		Message: fmt.Sprintf(
			"%#q can't be the value of a constant of type %#q",
			valueText, typeText(constant.TypeExpr),
		),
		Note: fmt.Sprintf(
			"A constant of type %#q must be %s.",
			typeText(constant.TypeExpr), kind.requirement,
		),
		Meta: &meta,
	}
}
