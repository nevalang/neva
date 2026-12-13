package analyzer

import (
	"testing"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestAnalyzeTypePreservesMeta(t *testing.T) {
	inputMeta := core.Meta{
		Text: "pub type stream<T> struct { data T }",
		Start: core.Position{
			Line:   17,
			Column: 1,
		},
		Stop: core.Position{
			Line:   21,
			Column: 2,
		},
		Location: core.Location{
			ModRef: core.ModuleRef{
				Path:    "std",
				Version: "0.41.0",
			},
			Package:  "builtin",
			Filename: "types",
		},
	}

	def := ts.Def{
		Meta: inputMeta,
	}

	got, err := (Analyzer{}).analyzeType(
		def,
		src.Scope{},
		analyzeTypeDefParams{allowEmptyBody: true},
	)
	require.Nil(t, err)
	require.Equal(t, inputMeta, got.Meta)
}

func typeInst(name string) ts.Expr {
	return ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: name}}}
}

func TestAnalyzeTypeBodyMustResolve(t *testing.T) {
	a := testAnalyzer(t)
	scope := testScope(t)

	// Body refers to a type that is not defined anywhere, definition itself is never used.
	undefined := typeInst("Foo")
	undefined.Meta = core.Meta{Start: core.Position{Line: 1, Column: 8}}
	_, err := a.analyzeType(ts.Def{BodyExpr: &undefined}, scope, analyzeTypeDefParams{})
	require.NotNil(t, err)
	require.Contains(t, err.Message, "Foo")
	require.Equal(t, undefined.Meta.Start, err.Meta.Start)

	// Control: builtin reference resolves.
	body := typeInst("string")
	_, err = a.analyzeType(ts.Def{BodyExpr: &body}, scope, analyzeTypeDefParams{})
	require.Nil(t, err)

	// Control: generic param is visible in body.
	param := typeInst("T")
	_, err = a.analyzeType(ts.Def{
		Params:   []ts.Param{{Name: "T", Constr: typeInst("any")}},
		BodyExpr: &param,
	}, scope, analyzeTypeDefParams{})
	require.Nil(t, err)
}
