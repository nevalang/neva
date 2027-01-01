package analyzer

import (
	"testing"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

// TestAnalyzeEntityRejectsOverloadingOutsideBuiltin verifies that only std/builtin may overload components.
func TestAnalyzeEntityRejectsOverloadingOutsideBuiltin(t *testing.T) {
	tests := []struct {
		name     string
		location core.Location
	}{
		{
			name:     "user package",
			location: core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
		},
		{
			name:     "std package other than builtin",
			location: core.Location{ModRef: core.ModuleRef{Path: "std"}, Package: "strings"},
		},
		{
			name:     "user package named builtin",
			location: core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "builtin"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			secondMeta := core.Meta{Start: core.Position{Line: 7}}
			entity := src.Entity{
				Kind: src.ComponentEntity,
				Component: []src.Component{
					{},
					{Meta: secondMeta},
				},
			}
			scope := src.NewScope(src.Build{}, tt.location)

			_, err := (Analyzer{}).analyzeEntity("Twice", entity, scope)

			require.NotNil(t, err)
			require.Equal(t, "component `Twice` is declared 2 times", err.Message)
			require.Equal(t, "Only the builtin package allows several components with the same name.", err.Note)
			require.Equal(t, []string{"give each component its own name"}, err.Help)
			require.Equal(t, &secondMeta, err.Meta)
		})
	}
}

// TestOverloadConstraintsCompareTypesStructurally checks that a tag-only union
// member and a payload whose type is spelled like the tag are two candidate
// types, although both print as `union { Int }`, and that the order of struct
// fields does not make two candidates.
func TestOverloadConstraintsCompareTypesStructurally(t *testing.T) {
	intType := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}}}
	intAlias := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "Int"}}}
	tagOnly := ts.Expr{Lit: &ts.LitExpr{Union: map[string]*ts.Expr{"Int": nil}}}
	withPayload := ts.Expr{Lit: &ts.LitExpr{Union: map[string]*ts.Expr{"Int": &intAlias}}}

	_, unambiguous := singleUnambiguousType([]ts.Expr{tagOnly, withPayload})
	require.False(t, unambiguous)

	var candidates []ts.Expr
	appendUniqueType(&candidates, tagOnly)
	appendUniqueType(&candidates, withPayload)
	require.Len(t, candidates, 2)

	stringType := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "string"}}}
	nameAge := ts.Expr{Lit: &ts.LitExpr{Struct: map[string]ts.Expr{"name": stringType, "age": intType}}}
	ageName := ts.Expr{Lit: &ts.LitExpr{Struct: map[string]ts.Expr{"age": intType, "name": stringType}}}
	candidates = nil
	appendUniqueType(&candidates, nameAge)
	appendUniqueType(&candidates, ageName)
	require.Len(t, candidates, 1)
}

// TestValidateComponentOverloadingAllowsBuiltin keeps native builtin overloads such as Len valid.
func TestValidateComponentOverloadingAllowsBuiltin(t *testing.T) {
	versions := []src.Component{{}, {}}

	require.Nil(t, validateComponentOverloading("Len", versions, true))
	require.Nil(t, validateComponentOverloading("Single", versions[:1], false))
}
