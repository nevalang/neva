package analyzer

import (
	"testing"

	"github.com/stretchr/testify/require"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

func builtinShadowingTestBuild() src.Build {
	stdModRef := core.ModuleRef{Path: "std", Version: pkg.Version}
	return src.Build{
		EntryModRef: core.ModuleRef{Path: "@"},
		Modules: map[core.ModuleRef]src.Module{
			stdModRef: {
				Packages: map[string]src.Package{
					"builtin": {
						"builtin.neva": {
							Entities: map[string]src.Entity{
								"Switch":      {IsPublic: true, Kind: src.ComponentEntity},
								"Add":         {IsPublic: true, Kind: src.ComponentEntity},
								"Del":         {IsPublic: true, Kind: src.ComponentEntity},
								"Const":       {IsPublic: true, Kind: src.ComponentEntity},
								"int":         {IsPublic: true, Kind: src.TypeEntity},
								"list":        {IsPublic: true, Kind: src.TypeEntity},
								"error":       {IsPublic: true, Kind: src.TypeEntity},
								"ITapHandler": {IsPublic: true, Kind: src.InterfaceEntity},
								"Zero":        {IsPublic: true, Kind: src.ConstEntity},
								"Type":        {IsPublic: false, Kind: src.TypeEntity},
							},
						},
					},
				},
			},
		},
	}
}

// TestAnalyzeEntityRejectsBuiltinShadowing verifies that no package outside
// std/builtin may declare a top-level entity with the same name as an exported
// entity in std/builtin.
func TestAnalyzeEntityRejectsBuiltinShadowing(t *testing.T) {
	const wantNote = "Names from the builtin package are available in every package and can't be shadowed."
	declMeta := core.Meta{Start: core.Position{Line: 4, Column: 1}}

	componentEntity := src.Entity{Kind: src.ComponentEntity, Component: []src.Component{{Meta: declMeta}}}
	typeEntity := src.Entity{Kind: src.TypeEntity, Type: ts.Def{Meta: declMeta}}
	interfaceEntity := src.Entity{Kind: src.InterfaceEntity, Interface: src.Interface{Meta: declMeta}}
	constEntity := src.Entity{Kind: src.ConstEntity, Const: src.Const{Meta: declMeta}}

	tests := []struct {
		name        string
		location    core.Location
		entityName  string
		entity      src.Entity
		wantMessage string
		wantHelp    []string
	}{
		{
			name:        "component shadows builtin Switch",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
			entityName:  "Switch",
			entity:      componentEntity,
			wantMessage: "component `Switch` shadows a builtin component",
			wantHelp:    []string{"rename component `Switch`"},
		},
		{
			name:        "component shadows builtin Add",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
			entityName:  "Add",
			entity:      componentEntity,
			wantMessage: "component `Add` shadows a builtin component",
			wantHelp:    []string{"rename component `Add`"},
		},
		{
			name:        "component shadows builtin Del",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
			entityName:  "Del",
			entity:      componentEntity,
			wantMessage: "component `Del` shadows a builtin component",
			wantHelp:    []string{"rename component `Del`"},
		},
		{
			name:        "component shadows builtin Const",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
			entityName:  "Const",
			entity:      componentEntity,
			wantMessage: "component `Const` shadows a builtin component",
			wantHelp:    []string{"rename component `Const`"},
		},
		{
			name:        "type shadows builtin int",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
			entityName:  "int",
			entity:      typeEntity,
			wantMessage: "type `int` shadows a builtin type",
			wantHelp:    []string{"rename type `int`"},
		},
		{
			name:        "type shadows builtin list",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
			entityName:  "list",
			entity:      typeEntity,
			wantMessage: "type `list` shadows a builtin type",
			wantHelp:    []string{"rename type `list`"},
		},
		{
			name:        "type shadows builtin error",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
			entityName:  "error",
			entity:      typeEntity,
			wantMessage: "type `error` shadows a builtin type",
			wantHelp:    []string{"rename type `error`"},
		},
		{
			name:        "interface shadows builtin ITapHandler",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
			entityName:  "ITapHandler",
			entity:      interfaceEntity,
			wantMessage: "interface `ITapHandler` shadows a builtin interface",
			wantHelp:    []string{"rename interface `ITapHandler`"},
		},
		{
			name:        "constant shadows builtin constant",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
			entityName:  "Zero",
			entity:      constEntity,
			wantMessage: "constant `Zero` shadows a builtin constant",
			wantHelp:    []string{"rename constant `Zero`"},
		},
		{
			name:        "constant shadows builtin component across kinds",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"},
			entityName:  "Add",
			entity:      constEntity,
			wantMessage: "constant `Add` shadows a builtin component",
			wantHelp:    []string{"rename constant `Add`"},
		},
		{
			name:        "std package other than builtin",
			location:    core.Location{ModRef: core.ModuleRef{Path: "std"}, Package: "strings"},
			entityName:  "Const",
			entity:      componentEntity,
			wantMessage: "component `Const` shadows a builtin component",
			wantHelp:    []string{"rename component `Const`"},
		},
		{
			name:        "user package named builtin",
			location:    core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "builtin"},
			entityName:  "Switch",
			entity:      componentEntity,
			wantMessage: "component `Switch` shadows a builtin component",
			wantHelp:    []string{"rename component `Switch`"},
		},
	}

	build := builtinShadowingTestBuild()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scope := src.NewScope(build, tt.location)

			_, err := (Analyzer{}).analyzeEntity(tt.entityName, tt.entity, scope)

			require.NotNil(t, err)
			require.Equal(t, tt.wantMessage, err.Message)
			require.Equal(t, wantNote, err.Note)
			require.Equal(t, tt.wantHelp, err.Help)
			require.Equal(t, &declMeta, err.Meta)
		})
	}
}

// TestValidateBuiltinShadowingAllowedCases verifies that std/builtin itself,
// non-colliding names (including New), and unexported std/builtin names are allowed.
func TestValidateBuiltinShadowingAllowedCases(t *testing.T) {
	build := builtinShadowingTestBuild()
	userScope := src.NewScope(build, core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main"})
	builtinScope := src.NewScope(build, core.Location{
		ModRef:  core.ModuleRef{Path: "std", Version: pkg.Version},
		Package: "builtin",
	})

	entity := src.Entity{Kind: src.ComponentEntity, Component: []src.Component{{}}}

	require.Nil(t, validateBuiltinShadowing("New", &entity, &userScope, false))
	require.Nil(t, validateBuiltinShadowing("Custom", &entity, &userScope, false))
	require.Nil(t, validateBuiltinShadowing("Type", &entity, &userScope, false))
	require.Nil(t, validateBuiltinShadowing("Switch", &entity, &builtinScope, true))
	require.Nil(t, validateBuiltinShadowing("Const", &entity, &builtinScope, true))
}
