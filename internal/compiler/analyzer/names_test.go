package analyzer

import (
	"testing"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

// namesTestScope builds a main package that imports package `lib` from the same module.
func namesTestScope(t *testing.T) src.Scope {
	t.Helper()

	mainModRef := core.ModuleRef{Path: "example.com/main"}
	stdModRef := core.ModuleRef{Path: "std", Version: pkg.Version}

	strConst := func() src.Entity {
		return src.Entity{Kind: src.ConstEntity, IsPublic: true, Const: src.Const{
			TypeExpr: ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "string"}}},
		}}
	}

	return src.NewScope(src.Build{
		EntryModRef: mainModRef,
		Modules: map[core.ModuleRef]src.Module{
			mainModRef: {
				Packages: map[string]src.Package{
					"main": {
						"main.neva": {
							Imports: map[string]src.Import{"lib": {Module: "@", Package: "lib"}},
							Entities: map[string]src.Entity{
								"greeting": strConst(),
								"Main":     {Kind: src.ComponentEntity, Component: []src.Component{{}}},
							},
						},
					},
					"lib": {
						"lib.neva": {
							Entities: map[string]src.Entity{
								"Println": {Kind: src.ComponentEntity, IsPublic: true, Component: []src.Component{{}}},
								"secret":  {Kind: src.ConstEntity},
							},
						},
					},
				},
			},
			stdModRef: {
				Packages: map[string]src.Package{
					"builtin": {
						"builtin.neva": {
							Entities: map[string]src.Entity{
								"Panic": {Kind: src.ComponentEntity, IsPublic: true, Component: []src.Component{{}}},
							},
						},
					},
				},
			},
		},
	}, core.Location{ModRef: mainModRef, Package: "main", Filename: "main.neva"})
}

// refAt builds a reference whose meta covers text starting at column 10 of line 3.
func refAt(pkgName, name string) core.EntityRef {
	ref := core.EntityRef{Pkg: pkgName, Name: name}
	ref.Meta = core.Meta{
		Text:  ref.String(),
		Start: core.Position{Line: 3, Column: 10},
		Stop:  core.Position{Line: 3, Column: 10},
	}
	return ref
}

func TestEntityLookupError(t *testing.T) {
	scope := namesTestScope(t)

	tests := []struct {
		name       string
		usage      string
		wantMsg    string
		wantNote   string
		ref        core.EntityRef
		wantColumn int
	}{
		{
			name:       "unknown entity in a package",
			ref:        refAt("lib", "Printn"),
			usage:      "component",
			wantMsg:    "component `Printn` is not defined in package `lib`",
			wantColumn: 14, // points at the name, after `lib.`
		},
		{
			name:       "unknown package alias",
			ref:        refAt("lb", "Println"),
			usage:      "component",
			wantMsg:    "package `lb` is not imported",
			wantNote:   "A package must be imported before its entities can be used.",
			wantColumn: 10,
		},
		{
			name:       "unknown local name",
			ref:        refAt("", "Panik"),
			usage:      "component",
			wantMsg:    "component `Panik` is not defined",
			wantColumn: 10,
		},
		{
			name:       "not public",
			ref:        refAt("lib", "secret"),
			usage:      "constant",
			wantMsg:    "constant `secret` is not public in package `lib`",
			wantNote:   "Only public entities can be used from other packages.",
			wantColumn: 14,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := scope.Entity(tt.ref)
			require.Error(t, err)

			got := entityLookupError(err, tt.ref, tt.usage)
			require.Equal(t, tt.wantMsg, got.Message)
			require.Equal(t, tt.wantNote, got.Note)
			require.Empty(t, got.Help)
			require.Equal(t, 3, got.Meta.Start.Line)
			require.Equal(t, tt.wantColumn, got.Meta.Start.Column)
		})
	}
}

func TestAnalyzeConstUnknownRef(t *testing.T) {
	scope := namesTestScope(t)

	_, err := testAnalyzer(t).analyzeConst(src.Const{
		Value: src.ConstValue{Ref: &core.EntityRef{
			Name: "greetng",
			Meta: core.Meta{Text: "greetng", Start: core.Position{Line: 1, Column: 14}},
		}},
	}, scope)

	require.NotNil(t, err)
	require.Equal(t, "constant `greetng` is not defined", err.Message)
	require.Equal(t, 14, err.Meta.Start.Column)
}

func TestAnalyzeConstRefToComponent(t *testing.T) {
	scope := namesTestScope(t)

	_, err := testAnalyzer(t).analyzeConst(src.Const{
		Value: src.ConstValue{Ref: &core.EntityRef{Name: "Main"}},
	}, scope)

	require.NotNil(t, err)
	require.Equal(t, "`Main` is a component, not a constant", err.Message)
}

func TestUnknownNodeAndPortErrors(t *testing.T) {
	addr := src.PortAddr{
		Node: "printl",
		Port: "dat",
		Meta: core.Meta{Text: "printl:dat", Start: core.Position{Line: 5, Column: 18}},
	}

	nodeErr := unknownNodeError(addr)
	require.Equal(t, "node `printl` is not defined", nodeErr.Message)
	require.Equal(t, 18, nodeErr.Meta.Start.Column)

	portErr := unknownPortError(addr, "node `println`", "inport")
	require.Equal(t, "node `println` has no inport `dat`", portErr.Message)
	require.Equal(t, 25, portErr.Meta.Start.Column) // after `printl:`

	selfAddr := src.PortAddr{
		Node: "in",
		Port: "strt",
		Meta: core.Meta{Text: ":strt", Start: core.Position{Line: 5, Column: 1}},
	}
	selfErr := unknownPortError(selfAddr, "this component", "inport")
	require.Equal(t, "this component has no inport `strt`", selfErr.Message)
	require.Equal(t, 2, selfErr.Meta.Start.Column)
}
