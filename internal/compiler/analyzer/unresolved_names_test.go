package analyzer

import (
	"testing"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestClosestName(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		want       string
		candidates []string
		wantOK     bool
	}{
		{name: "one letter missing", input: "Printn", candidates: []string{"Print", "Println", "Panic"}, want: "Println", wantOK: true},
		{name: "short name one edit", input: "dat", candidates: []string{"data", "err"}, want: "data", wantOK: true},
		{name: "case only", input: "println", candidates: []string{"Println", "Print"}, want: "Println", wantOK: true},
		{name: "swapped letters in long name", input: "Pritnln", candidates: []string{"Println"}, want: "Println", wantOK: true},
		{name: "short name two edits is too far", input: "abc", candidates: []string{"axy"}},
		{name: "nothing close", input: "zzzzzz", candidates: []string{"Println", "Print"}},
		{name: "no candidates", input: "foo"},
		{name: "same name is not a suggestion", input: "data", candidates: []string{"data"}},
		{name: "ties go to the longer name", input: "ab", candidates: []string{"a", "abc"}, want: "abc", wantOK: true},
		{name: "equal length ties are alphabetical", input: "ab", candidates: []string{"ax", "aa"}, want: "aa", wantOK: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := closestName(tt.input, tt.candidates)
			require.Equal(t, tt.wantOK, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestSimilarNameHelp(t *testing.T) {
	require.Equal(
		t,
		[]string{"an inport with a similar name exists: `data`"},
		similarNameHelp("inport", "dat", []string{"data"}),
	)
	require.Equal(
		t,
		[]string{"a node with a similar name exists: `println`"},
		similarNameHelp("node", "printl", []string{"println"}),
	)
	require.Nil(t, similarNameHelp("node", "zzz", []string{"println"}))
}

func TestSimilarOrListHelp(t *testing.T) {
	tags := []string{"Fri", "Mon", "Tue"}
	require.Equal(
		t,
		[]string{"a tag with a similar name exists: `Mon`"},
		similarOrListHelp("tag", "Mn", tags),
	)
	require.Equal(
		t,
		[]string{"use one of the tags: `Fri`, `Mon`, `Tue`"},
		similarOrListHelp("tag", "Wednesday", tags),
	)
	require.Nil(t, similarOrListHelp("field", "age", nil))
}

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
		wantKinds  []src.EntityKind
		wantHelp   []string
		ref        core.EntityRef
		wantColumn int
	}{
		{
			name:       "unknown entity in package suggests a similar public one",
			ref:        refAt("lib", "Printn"),
			usage:      "component",
			wantKinds:  []src.EntityKind{src.ComponentEntity},
			wantMsg:    "component `Printn` is not defined in package `lib`",
			wantHelp:   []string{"a component with a similar name exists: `Println`"},
			wantColumn: 14, // points at the name, after `lib.`
		},
		{
			name:       "unknown package alias suggests a similar import",
			ref:        refAt("lb", "Println"),
			usage:      "component",
			wantMsg:    "package `lb` is not imported",
			wantNote:   "A package must be imported before its entities can be used.",
			wantHelp:   []string{"a package with a similar name exists: `lib`"},
			wantColumn: 10,
		},
		{
			name:       "unknown local name suggests a builtin",
			ref:        refAt("", "Panik"),
			usage:      "component",
			wantKinds:  []src.EntityKind{src.ComponentEntity},
			wantMsg:    "component `Panik` is not defined",
			wantHelp:   []string{"a component with a similar name exists: `Panic`"},
			wantColumn: 10,
		},
		{
			name:       "no suggestion when nothing is close",
			ref:        refAt("", "Zebra"),
			usage:      "component",
			wantMsg:    "component `Zebra` is not defined",
			wantColumn: 10,
		},
		{
			name:       "suggestions respect the expected kind",
			ref:        refAt("", "greetin"),
			usage:      "component",
			wantKinds:  []src.EntityKind{src.ComponentEntity},
			wantMsg:    "component `greetin` is not defined",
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

			got := entityLookupError(err, &tt.ref, tt.usage, tt.wantKinds...)
			require.Equal(t, tt.wantMsg, got.Message)
			require.Equal(t, tt.wantNote, got.Note)
			require.Equal(t, tt.wantHelp, got.Help)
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
	require.Equal(t, []string{"a constant with a similar name exists: `greeting`"}, err.Help)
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

	nodeErr := unknownNodeError(&addr, map[string]src.Node{"println": {}, "other": {}})
	require.Equal(t, "node `printl` is not defined", nodeErr.Message)
	require.Equal(t, []string{"a node with a similar name exists: `println`"}, nodeErr.Help)
	require.Equal(t, 18, nodeErr.Meta.Start.Column)

	ports := map[string]src.Port{"data": {}, "err": {}}
	portErr := unknownPortError(&addr, "node `println`", "inport", ports)
	require.Equal(t, "node `println` has no inport `dat`", portErr.Message)
	require.Equal(t, []string{"an inport with a similar name exists: `data`"}, portErr.Help)
	require.Equal(t, 25, portErr.Meta.Start.Column) // after `printl:`

	selfAddr := src.PortAddr{
		Node: "in",
		Port: "strt",
		Meta: core.Meta{Text: ":strt", Start: core.Position{Line: 5, Column: 1}},
	}
	selfErr := unknownPortError(&selfAddr, "this component", "inport", map[string]src.Port{"start": {}})
	require.Equal(t, "this component has no inport `strt`", selfErr.Message)
	require.Equal(t, 2, selfErr.Meta.Start.Column)
}
