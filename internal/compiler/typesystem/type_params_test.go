package typesystem

import (
	"testing"

	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestTypeParamsAreReferredAndInstantiated(t *testing.T) {
	ref := func(name string, args ...Expr) Expr {
		return Expr{Inst: &InstExpr{Ref: core.EntityRef{Name: name}, Args: args}}
	}
	expr := Expr{Lit: &LitExpr{Struct: map[string]Expr{
		"items": ref("list", ref("T")),
		"other": ref("U"),
	}}}

	referred := ReferTypeParams(expr, []Param{{Name: "T"}})
	require.True(t, HasTypeParamRefs(referred))
	require.Equal(t, "U", referred.Lit.Struct["other"].String(), "only parameters are referred")

	instantiated := InstantiateTypeParams(referred, map[string]Expr{"T": ref("int")})
	require.False(t, HasTypeParamRefs(instantiated))
	require.Equal(t, "list<int>", instantiated.Lit.Struct["items"].String())
}
