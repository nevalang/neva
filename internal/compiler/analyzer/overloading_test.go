package analyzer

import (
	"testing"

	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

// TestAnalyzeEntityRejectsUserOverloading verifies that only std may overload components.
func TestAnalyzeEntityRejectsUserOverloading(t *testing.T) {
	secondMeta := core.Meta{Start: core.Position{Line: 7}}
	entity := src.Entity{
		Kind: src.ComponentEntity,
		Component: []src.Component{
			{},
			{Meta: secondMeta},
		},
	}
	scope := src.NewScope(src.Build{}, core.Location{
		ModRef:  core.ModuleRef{Path: "@"},
		Package: "main",
	})

	_, err := (Analyzer{}).analyzeEntity("Twice", entity, scope)

	require.NotNil(t, err)
	require.Equal(
		t,
		`Component "Twice" is declared 2 times: overloading is available only in the standard library`,
		err.Message,
	)
	require.Equal(t, &secondMeta, err.Meta)
}

// TestValidateComponentOverloadingAllowsStd keeps native std overloads such as builtin Len valid.
func TestValidateComponentOverloadingAllowsStd(t *testing.T) {
	versions := []src.Component{{}, {}}

	require.Nil(t, validateComponentOverloading("Len", versions, true))
	require.Nil(t, validateComponentOverloading("Single", versions[:1], false))
}
