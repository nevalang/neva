package analyzer

import (
	"errors"
	"fmt"
	"testing"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func structType(fields map[string]ts.Expr) ts.Expr {
	return ts.Expr{Lit: &ts.LitExpr{Struct: fields}}
}

func unionType(tags map[string]*ts.Expr) ts.Expr {
	return ts.Expr{Lit: &ts.LitExpr{Union: tags}}
}

func at(line, column int) core.Meta {
	return core.Meta{Start: core.Position{Line: line, Column: column}}
}

func TestTypeResolutionErrorWording(t *testing.T) {
	scope := testScope(t)
	resolver := testAnalyzer(t).resolver
	fallback := at(9, 9)

	undefined := typeInst("Foo")
	undefined.Meta = at(2, 5)
	_, err := resolver.ResolveExpr(undefined, scope)
	got := typeResolutionError(err, fallback)
	require.Equal(t, "type `Foo` is not defined", got.Message)
	require.Empty(t, got.Note)
	require.Equal(t, at(2, 5).Start, got.Meta.Start, "points at the undefined type, not at the fallback")

	// An undefined type nested in a struct field is still reported by its name.
	nested := structType(map[string]ts.Expr{"f": undefined})
	_, err = resolver.ResolveExpr(nested, scope)
	require.Equal(t, "type `Foo` is not defined", typeResolutionError(err, fallback).Message)

	// With no location from the type system the caller's one is used.
	noMeta := typeInst("Foo")
	_, err = resolver.ResolveExpr(noMeta, scope)
	require.Equal(t, fallback.Start, typeResolutionError(err, fallback).Meta.Start)
}

func TestTypeResolutionErrorKinds(t *testing.T) {
	str := typeInst("string")
	fallback := at(9, 9)

	tests := []struct {
		name    string
		err     error
		message string
		note    string
	}{
		{
			name:    "too many type arguments",
			err:     &ts.Error{Kind: ts.ErrInstArgsCount, Name: "list", GotCount: 2, WantCount: 1},
			message: "type `list` takes 1 type argument, but 2 were given",
			note:    "A generic type needs one type argument for each of its type parameters.",
		},
		{
			name: "type argument rejected by parameter",
			err: &ts.Error{
				Kind: ts.ErrIncompatArg, Name: "T", Got: &str, Want: &ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}}},
				Cause: &ts.Error{Kind: ts.ErrDiffRefs},
			},
			message: "type argument `string` doesn't fit type parameter `T`",
			note:    "Type parameter `T` accepts only `int`.",
		},
		{
			name:    "direct recursion",
			err:     &ts.Error{Kind: ts.ErrTerminator, Cause: &ts.Error{Kind: ts.ErrDirectRecursion, Name: "T"}},
			message: "type `T` refers to itself directly",
			note:    recursionNote,
		},
		{
			name:    "indirect recursion",
			err:     &ts.Error{Kind: ts.ErrTerminator, Cause: &ts.Error{Kind: ts.ErrIndirectRecursion, Name: "T"}},
			message: "type `T` refers to itself through other types",
			note:    recursionNote,
		},
		{
			name: "duplicate type parameter",
			err: &ts.Error{
				Kind: ts.ErrInvalidDef, Name: "Pair",
				Cause: &ts.Error{Kind: ts.ErrParams, Cause: &ts.Error{Kind: ts.ErrParamDuplicate, Name: "T"}},
			},
			message: "type `Pair` declares type parameter `T` more than once",
			note:    "Type parameter names must be unique within one type.",
		},
		{
			name: "wrapped by the caller",
			err: fmt.Errorf("resolve arg expr: %w", &ts.Error{
				Kind: ts.ErrInstArgsCount, Name: "list", GotCount: 0, WantCount: 1,
			}),
			message: "type `list` takes 1 type argument, but 0 were given",
			note:    "A generic type needs one type argument for each of its type parameters.",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := typeResolutionError(test.err, fallback)
			require.Equal(t, test.message, got.Message)
			require.Equal(t, test.note, got.Note)
			require.Equal(t, fallback.Start, got.Meta.Start)
		})
	}
}

func TestTypeResolutionErrorWithoutTypeErrorIsInternal(t *testing.T) {
	got := typeResolutionError(errors.New("boom"), at(1, 1))
	require.Contains(t, got.Message, "internal compiler error")
}

func TestTypeTextUsesSourceSyntax(t *testing.T) {
	list := ts.Expr{Inst: &ts.InstExpr{
		Ref:  core.EntityRef{Name: "list"},
		Args: []ts.Expr{structType(map[string]ts.Expr{"b": typeInst("int"), "a": typeInst("string")})},
	}}
	require.Equal(t, "list<struct { a string, b int }>", typeText(list))
	require.Equal(t, "union { A, B int }", typeText(unionType(map[string]*ts.Expr{
		"A": nil, "B": new(typeInst("int")),
	})))
}
