package irgen

import (
	"errors"
	"fmt"

	"github.com/nevalang/neva/internal/compiler/ir"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
)

// getIRMsgBySrcRef resolves a constant reference, then recursively lowers its
// literal value into an IR message. typeExpr is the constant's already-resolved
// type; container branches use it to select the type of each child value.
//
// In particular, a union payload must be lowered with the selected tag's
// payload type rather than the enclosing union type. Scalar payloads used to
// hide this distinction because scalar lowering does not inspect typeExpr,
// while composite payloads need their own type to lower their children.
//
//nolint:cyclop,funlen,gocognit,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func getIRMsgBySrcRef(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	constant src.ConstValue,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	typeExpr ts.Expr,
) (*ir.Message, error) {
	if constant.Ref != nil {
		entity, location, err := scope.Entity(*constant.Ref)
		if err != nil {
			return nil, fmt.Errorf("get entity: %w", err)
		}
		return getIRMsgBySrcRef(entity.Const.Value, scope.Relocate(location), entity.Const.TypeExpr)
	}

	// A resolved recursive structure can still contain a named back-edge.
	if typeExpr.Inst != nil && len(typeExpr.Inst.Args) == 0 &&
		(constant.Message.List != nil || constant.Message.DictOrStruct != nil || constant.Message.Union != nil) {
		if def, _, err := scope.GetType(typeExpr.Inst.Ref); err == nil && def.BodyExpr != nil {
			resolved, err := resolveConstantType(&typeExpr, &scope)
			if err != nil {
				return nil, err
			}
			typeExpr = resolved
		}
	}

	switch {
	case constant.Message.Bool != nil:
		return &ir.Message{
			Type: ir.MsgTypeBool,
			Bool: *constant.Message.Bool,
		}, nil
	case constant.Message.Int != nil:
		if typeExpr.Inst != nil && typeExpr.Inst.Ref.Name == "float" {
			return &ir.Message{Type: ir.MsgTypeFloat, Float: float64(*constant.Message.Int)}, nil
		}
		return &ir.Message{
			Type: ir.MsgTypeInt,
			Int:  int64(*constant.Message.Int),
		}, nil
	case constant.Message.Float != nil:
		return &ir.Message{
			Type:  ir.MsgTypeFloat,
			Float: *constant.Message.Float,
		}, nil
	case constant.Message.Str != nil:
		return &ir.Message{
			Type:   ir.MsgTypeString,
			String: *constant.Message.Str,
		}, nil
	case constant.Message.Union != nil:
		msg := &ir.Message{
			Type: ir.MsgTypeUnion,
			Union: ir.UnionMessage{
				Tag:  constant.Message.Union.Tag,
				Data: nil,
			},
		}
		if constant.Message.Union.Data != nil {
			payloadType, err := constantUnionPayloadType(constant.Message.Union, &typeExpr, &scope)
			if err != nil {
				return nil, err
			}
			dataMsg, err := getIRMsgBySrcRef(*constant.Message.Union.Data, scope, *payloadType)
			if err != nil {
				return nil, err
			}
			msg.Union.Data = dataMsg
		}
		return msg, nil
	case constant.Message.List != nil:
		listElType := typeExpr.Inst.Args[0]
		listMsg := make([]ir.Message, len(constant.Message.List))

		//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for i, el := range constant.Message.List {
			result, err := getIRMsgBySrcRef(el, scope, listElType)
			if err != nil {
				return nil, err
			}
			listMsg[i] = *result
		}

		return &ir.Message{
			Type: ir.MsgTypeList,
			List: listMsg,
		}, nil
	case constant.Message.DictOrStruct != nil:
		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		m := make(map[string]ir.Message, len(constant.Message.DictOrStruct))

		isStruct := typeExpr.Lit != nil && typeExpr.Lit.Struct != nil

		//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for name, el := range constant.Message.DictOrStruct {
			var elType ts.Expr
			if isStruct {
				elType = typeExpr.Lit.Struct[name]
			} else {
				elType = typeExpr.Inst.Args[0]
			}

			result, err := getIRMsgBySrcRef(el, scope, elType)
			if err != nil {
				return nil, err
			}

			m[name] = *result
		}

		var irType ir.MsgType
		if isStruct {
			irType = ir.MsgTypeStruct
		} else {
			irType = ir.MsgTypeDict
		}

		return &ir.Message{
			Type:         irType,
			DictOrStruct: m,
		}, nil
	}

	return nil, errors.New("unknown msg type")
}

func resolveConstantType(expr *ts.Expr, scope *src.Scope) (ts.Expr, error) {
	terminator := ts.Terminator{}
	resolver := ts.MustNewResolver(ts.Validator{}, ts.MustNewSubtypeChecker(terminator), terminator)
	resolved, err := resolver.ResolveExpr(*expr, *scope)
	if err != nil {
		return ts.Expr{}, fmt.Errorf("resolve constant value type: %w", err)
	}
	return resolved, nil
}

func constantUnionPayloadType(literal *src.UnionLiteral, expected *ts.Expr, scope *src.Scope) (*ts.Expr, error) {
	// Prefer the constructor's type so a wider struct payload keeps the
	// types of all its fields even when the destination ignores some of them.
	if literal.EntityRef.Name != "" {
		declared, err := resolveConstantType(&ts.Expr{Inst: &ts.InstExpr{
			Ref: literal.EntityRef, Args: literal.TypeArgs,
		}}, scope)
		if err == nil && declared.Lit != nil && declared.Lit.Union[literal.Tag] != nil {
			return declared.Lit.Union[literal.Tag], nil
		}
	}
	// An inline union inside a generic component can already have a
	// concrete destination type even though its source spelling uses T.
	if expected.Lit == nil || expected.Lit.Union == nil {
		return nil, errors.New("union message requires resolved union type")
	}
	if payload := expected.Lit.Union[literal.Tag]; payload != nil {
		return payload, nil
	}
	return nil, fmt.Errorf("union payload type not found for tag %q", literal.Tag)
}
