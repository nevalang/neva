package desugarer

import (
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// handleConst handles case when constant has integer value and type is float.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (d *Desugarer) handleConst(constant src.Const) src.Const {
	if constant.Value.Message == nil {
		return constant
	}
	floatType := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "float"}}}
	if !constant.TypeExpr.Equal(floatType) {
		return constant
	}
	if constant.Value.Message.Float != nil {
		return constant
	}
	return src.Const{
		TypeExpr: constant.TypeExpr,
		Value: src.ConstValue{
			Message: &src.MsgLiteral{
				Float: new(float64(*constant.Value.Message.Int)),
				Meta:  constant.Meta,
			},
		},
	}
}
