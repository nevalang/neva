package analyzer

import (
	"testing"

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

// TestValidateComponentOverloadingAllowsBuiltin keeps native builtin overloads such as Len valid.
func TestValidateComponentOverloadingAllowsBuiltin(t *testing.T) {
	versions := []src.Component{{}, {}}

	require.Nil(t, validateComponentOverloading("Len", versions, true))
	require.Nil(t, validateComponentOverloading("Single", versions[:1], false))
}
