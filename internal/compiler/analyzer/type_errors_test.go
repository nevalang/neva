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

// mismatch runs the real type checker on sender -> receiver and words the failure.
func mismatch(t *testing.T, from, to *ts.Expr) (string, string) {
	t.Helper()

	err := testAnalyzer(t).resolver.IsSubtypeOf(*from, *to, testScope(t))
	require.Error(t, err)

	got := typeMismatchError(err, &mismatchContext{
		meta:     at(3, 4),
		from:     "x",
		to:       "y:data",
		fromType: *from,
		toType:   *to,
	})
	require.Equal(t, 3, got.Meta.Start.Line)
	require.Empty(t, got.Help)
	return got.Message, got.Note
}

func TestTypeMismatchErrorWording(t *testing.T) {
	str := typeInst("string")
	bytes := typeInst("bytes")
	payload := typeInst("string")

	tests := []struct {
		name    string
		message string
		note    string
		from    ts.Expr
		to      ts.Expr
	}{
		{
			name:    "different types",
			from:    bytes,
			to:      str,
			message: "`x` (`bytes`) can't be sent to `y:data` (`string`)",
		},
		{
			name: "missing struct field",
			from: structType(map[string]ts.Expr{"name": str}),
			to:   structType(map[string]ts.Expr{"name": str, "age": str}),
			message: "`x` (`struct { name string }`) can't be sent to " +
				"`y:data` (`struct { age string, name string }`)",
			note: "The sender's type has no field `age`, which the receiver requires.",
		},
		{
			name: "nested struct field",
			from: structType(map[string]ts.Expr{"user": structType(map[string]ts.Expr{"age": bytes})}),
			to:   structType(map[string]ts.Expr{"user": structType(map[string]ts.Expr{"age": str})}),
			message: "`x` (`struct { user struct { age bytes } }`) can't be sent to " +
				"`y:data` (`struct { user struct { age string } }`)",
			note: "In field `user.age`, the sender has `bytes`, but the receiver expects `string`.",
		},
		{
			name:    "union tag that the receiver lacks",
			from:    unionType(map[string]*ts.Expr{"A": nil, "B": nil}),
			to:      unionType(map[string]*ts.Expr{"A": nil}),
			message: "`x` (`union { A, B }`) can't be sent to `y:data` (`union { A }`)",
			note:    "Tag `B` of the sender's union doesn't exist in the receiver's union.",
		},
		{
			name:    "tag without value sent where a value is required",
			from:    unionType(map[string]*ts.Expr{"A": nil}),
			to:      unionType(map[string]*ts.Expr{"A": &payload}),
			message: "`x` (`union { A }`) can't be sent to `y:data` (`union { A string }`)",
			note: "Tag `A` carries no value in the sender's union, " +
				"but the receiver requires a value of type `string`.",
		},
		{
			name:    "tag payload of another type",
			from:    unionType(map[string]*ts.Expr{"A": &bytes}),
			to:      unionType(map[string]*ts.Expr{"A": &payload}),
			message: "`x` (`union { A bytes }`) can't be sent to `y:data` (`union { A string }`)",
			note:    "In tag `A`, the sender has `bytes`, but the receiver expects `string`.",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			message, note := mismatch(t, &test.from, &test.to)
			require.Equal(t, test.message, message)
			require.Equal(t, test.note, note)
		})
	}
}

func TestTypeMismatchErrorKeepsContext(t *testing.T) {
	// The caller can add what only it knows, and rename the sides.
	str := typeInst("string")
	bytes := typeInst("bytes")
	err := testAnalyzer(t).resolver.IsSubtypeOf(bytes, str, testScope(t))

	got := typeMismatchError(err, &mismatchContext{
		meta:        at(1, 2),
		from:        "'x'",
		to:          "Some",
		fromType:    bytes,
		toType:      str,
		verb:        "used as the value of tag",
		contextNote: "Context.",
	})

	require.Equal(t, "`'x'` (`bytes`) can't be used as the value of tag `Some` (`string`)", got.Message)
	require.Equal(t, "Context.", got.Note)
}

func TestTypeResolutionErrorWording(t *testing.T) {
	scope := testScope(t)
	resolver := testAnalyzer(t).resolver
	fallback := at(9, 9)

	undefined := typeInst("Foo")
	undefined.Meta = at(2, 5)
	_, err := resolver.ResolveExpr(undefined, scope)
	got := typeResolutionError(err, &fallback)
	require.Equal(t, "type `Foo` is not defined", got.Message)
	require.Empty(t, got.Note)
	require.Equal(t, at(2, 5).Start, got.Meta.Start, "points at the undefined type, not at the fallback")

	// An undefined type nested in a struct field is still reported by its name.
	nested := structType(map[string]ts.Expr{"f": undefined})
	_, err = resolver.ResolveExpr(nested, scope)
	require.Equal(t, "type `Foo` is not defined", typeResolutionError(err, &fallback).Message)

	// With no location from the type system the caller's one is used.
	noMeta := typeInst("Foo")
	_, err = resolver.ResolveExpr(noMeta, scope)
	require.Equal(t, fallback.Start, typeResolutionError(err, &fallback).Meta.Start)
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
			got := typeResolutionError(test.err, &fallback)
			require.Equal(t, test.message, got.Message)
			require.Equal(t, test.note, got.Note)
			require.Equal(t, fallback.Start, got.Meta.Start)
		})
	}
}

func TestTypeResolutionErrorWithoutTypeErrorIsInternal(t *testing.T) {
	boomAt := at(1, 1)
	got := typeResolutionError(errors.New("boom"), &boomAt)
	require.Contains(t, got.Message, "internal compiler error")
}

func TestTypeTextUsesSourceSyntax(t *testing.T) {
	list := ts.Expr{Inst: &ts.InstExpr{
		Ref:  core.EntityRef{Name: "list"},
		Args: []ts.Expr{structType(map[string]ts.Expr{"b": typeInst("int"), "a": typeInst("string")})},
	}}
	require.Equal(t, "list<struct { a string, b int }>", typeText(&list))
	union := unionType(map[string]*ts.Expr{
		"A": nil, "B": new(typeInst("int")),
	})
	require.Equal(t, "union { A, B int }", typeText(&union))
}

func TestDescribePathNamesTypeArguments(t *testing.T) {
	require.Equal(t, "field `a` of the list elements", describePath([]mismatchStep{
		{baseType: "list"},
		{name: "a", isField: true},
	}))
	require.Equal(t, "the dict values of field `items`", describePath([]mismatchStep{
		{name: "items", isField: true},
		{baseType: "dict"},
	}))
	require.Equal(t, "the type argument of `Box`", describePath([]mismatchStep{{baseType: "Box"}}))
}
