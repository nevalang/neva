package analyzer

import (
	"testing"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestAnalyzeConstBytesLiteralRejected(t *testing.T) {
	// bytes literals are intentionally forbidden; conversion should stay explicit in networks.
	a := testAnalyzer(t)
	scope := testScope(t)
	value := "hello"

	_, err := a.analyzeConst(src.Const{
		TypeExpr: ts.Expr{
			Inst: &ts.InstExpr{
				Ref: core.EntityRef{Name: "bytes"},
			},
		},
		Value: src.ConstValue{
			Message: &src.MsgLiteral{
				Str: &value,
			},
		},
	}, scope)

	require.NotNil(t, err)
	require.Equal(t, "type `bytes` can't be the type of a constant", err.Message)
	require.Equal(t, "Bytes have no literal syntax, so a constant can't hold them.", err.Note)
}

func TestAnalyzeConstStringLiteralAllowed(t *testing.T) {
	// control test: regular string constants are still valid.
	a := testAnalyzer(t)
	scope := testScope(t)
	value := "hello"

	_, err := a.analyzeConst(src.Const{
		TypeExpr: ts.Expr{
			Inst: &ts.InstExpr{
				Ref: core.EntityRef{Name: "string"},
			},
		},
		Value: src.ConstValue{
			Message: &src.MsgLiteral{
				Str: &value,
			},
		},
	}, scope)

	require.Nil(t, err)
}

// TestAnalyzeConstRejectsIntLiteralAsFloat checks that constants follow the
// connection rule: an integer literal is an `int`, even inside a composite.
func TestAnalyzeConstRejectsIntLiteralAsFloat(t *testing.T) {
	const note = "A constant value of type `float` must be a float literal, written with a decimal point."

	tests := []struct {
		name    string
		source  string
		message string
		note    string
		help    string
	}{
		{
			name:    "scalar",
			source:  "const x float = 1\n",
			message: "`1` can't be the value of a constant of type `float`",
			note:    "A constant of type `float` must be a float literal, written with a decimal point.",
			help:    "write `1.0`",
		},
		{
			name:    "list element",
			source:  "const xs list<float> = [1.5, -2]\n",
			message: "`-2` can't be a constant value of type `float`",
			note:    note,
			help:    "write `-2.0`",
		},
		{
			name:    "struct field",
			source:  "type S struct {\n\tc float\n}\n\nconst s S = { c: 42 }\n",
			message: "`42` can't be a constant value of type `float`",
			note:    note,
			help:    "write `42.0`",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			build := orderTestBuild(t, map[string]map[string]string{"main": {"main": tt.source}})
			builtins := build.Modules[core.ModuleRef{Path: "std", Version: pkg.Version}].
				Packages["builtin"]["types"].Entities
			builtins["float"] = src.Entity{Kind: src.TypeEntity, Type: ts.Def{}}
			builtins["list"] = src.Entity{Kind: src.TypeEntity, Type: ts.Def{Params: []ts.Param{{
				Name: "T", Constr: ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "any"}}},
			}}}}

			_, wrapped := testAnalyzer(t).Analyze(build, "")
			require.NotNil(t, wrapped)
			err := wrapped.Unwrap()
			require.Equal(t, tt.message, err.Message)
			require.Equal(t, tt.note, err.Note)
			require.Equal(t, []string{tt.help}, err.Help)
		})
	}
}

func testAnalyzer(t *testing.T) Analyzer {
	t.Helper()

	// Match production analyzer wiring.
	terminator := ts.Terminator{}
	checker := ts.MustNewSubtypeChecker(terminator)
	resolver := ts.MustNewResolver(ts.Validator{}, checker, terminator)

	return MustNew(resolver)
}

func testScope(t *testing.T) src.Scope {
	t.Helper()

	// Minimal scope that still resolves builtin primitive refs.
	mainModRef := core.ModuleRef{Path: "example.com/main"}
	stdModRef := core.ModuleRef{Path: "std", Version: pkg.Version}

	builtinTypes := map[string]src.Entity{
		"any": {
			IsPublic: true,
			Kind:     src.TypeEntity,
			Type:     ts.Def{},
		},
		"bytes": {
			IsPublic: true,
			Kind:     src.TypeEntity,
			Type:     ts.Def{},
		},
		"string": {
			IsPublic: true,
			Kind:     src.TypeEntity,
			Type:     ts.Def{},
		},
	}

	return src.NewScope(src.Build{
		EntryModRef: mainModRef,
		Modules: map[core.ModuleRef]src.Module{
			mainModRef: {
				Packages: map[string]src.Package{
					"main": {
						"main.neva": {
							Imports:  map[string]src.Import{},
							Entities: map[string]src.Entity{},
						},
					},
				},
			},
			stdModRef: {
				Packages: map[string]src.Package{
					"builtin": {
						"types.neva": {
							Imports:  map[string]src.Import{},
							Entities: builtinTypes,
						},
					},
				},
			},
		},
	}, core.Location{
		ModRef:   mainModRef,
		Package:  "main",
		Filename: "main.neva",
	})
}
