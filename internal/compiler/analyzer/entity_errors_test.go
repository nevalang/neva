package analyzer

import (
	"testing"

	"github.com/stretchr/testify/require"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

func anyPort(meta *core.Meta) src.Port {
	return src.Port{TypeExpr: ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "any"}}}, Meta: *meta}
}

func mainComponent(io *src.IO) src.Component {
	return src.Component{
		Interface: src.Interface{IO: *io, Meta: core.Meta{Start: core.Position{Line: 3, Column: 4}}},
		Meta:      core.Meta{Start: core.Position{Line: 3, Column: 4}},
	}
}

func TestMainSpecificPkgValidation(t *testing.T) {
	loc := core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "app"}
	scope := src.NewScope(src.Build{}, loc)

	validIO := src.IO{
		In:  map[string]src.Port{"start": anyPort(&core.Meta{})},
		Out: map[string]src.Port{"stop": anyPort(&core.Meta{})},
	}
	componentMeta := core.Meta{Start: core.Position{Line: 5, Column: 4}}
	typeMeta := core.Meta{Start: core.Position{Line: 6, Column: 5}}

	tests := []struct {
		entities    map[string]src.Entity
		wantMeta    *core.Meta
		name        string
		wantMessage string
		wantNote    string
		wantHelp    []string
	}{
		{
			name:        "missing Main",
			entities:    map[string]src.Entity{},
			wantMessage: "component `Main` is not defined in package `app`",
			wantNote: "The package passed to `neva run` or `neva build` is the entry point of the program. " +
				"It must define a component `Main`.",
			wantHelp: []string{"add `def Main(start any) (stop any)` with a network to the package"},
		},
		{
			name: "Main is a type",
			entities: map[string]src.Entity{
				"Main": {Kind: src.TypeEntity, Type: ts.Def{Meta: typeMeta}},
			},
			wantMessage: "`Main` is a type, not a component",
			wantNote: "The package passed to `neva run` or `neva build` is the entry point of the program. " +
				"Its `Main` must be a component.",
			wantMeta: &typeMeta,
		},
		{
			name: "exported Main",
			entities: map[string]src.Entity{
				"Main": {
					Kind:      src.ComponentEntity,
					IsPublic:  true,
					Component: []src.Component{{Meta: componentMeta, Interface: src.Interface{IO: validIO}}},
				},
			},
			wantMessage: "component `Main` is exported with `pub`",
			wantNote:    "The entry point of the program can't be exported.",
			wantHelp:    []string{"remove `pub` from the declaration of `Main`"},
			wantMeta:    &componentMeta,
		},
		{
			name: "exported entity next to Main",
			entities: map[string]src.Entity{
				"Main": {
					Kind:      src.ComponentEntity,
					Component: []src.Component{{Meta: componentMeta, Interface: src.Interface{IO: validIO}}},
				},
				"Limit": {Kind: src.ConstEntity, IsPublic: true, Const: src.Const{Meta: typeMeta}},
			},
			wantMessage: "constant `Limit` is exported with `pub`",
			wantNote: "The package passed to `neva run` or `neva build` is the entry point of the program. " +
				"It can't export entities.",
			wantHelp: []string{"remove `pub` from the declaration of `Limit`"},
			wantMeta: &typeMeta,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mod := src.Module{Packages: map[string]src.Package{
				"app": {"main.neva": src.File{Entities: tt.entities}},
			}}

			err := (Analyzer{}).mainSpecificPkgValidation("app", mod, scope)

			require.NotNil(t, err)
			got := err.Unwrap()
			require.Equal(t, tt.wantMessage, got.Message)
			require.Equal(t, tt.wantNote, got.Note)
			require.Equal(t, tt.wantHelp, got.Help)
			if tt.wantMeta != nil {
				require.Equal(t, tt.wantMeta, got.Meta)
			}
		})
	}
}

func TestAnalyzeMainComponentSignature(t *testing.T) {
	const note = "`Main` is the entry point of the program: it has one inport `start` " +
		"and one outport `stop`, both of type `any`."
	declare := []string{"declare it as `def Main(start any) (stop any)`"}

	portMeta := core.Meta{Start: core.Position{Line: 4, Column: 9}}
	intPort := src.Port{TypeExpr: ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}}}, Meta: portMeta}
	arrayPort := anyPort(&portMeta)
	arrayPort.IsArray = true

	tests := []struct {
		wantMeta    *core.Meta
		name        string
		wantMessage string
		io          src.IO
	}{
		{
			name: "two inports",
			io: src.IO{
				In:  map[string]src.Port{"start": anyPort(&core.Meta{}), "extra": anyPort(&core.Meta{})},
				Out: map[string]src.Port{"stop": anyPort(&core.Meta{})},
			},
			wantMessage: "component `Main` has 2 inports",
		},
		{
			name: "no outports",
			io: src.IO{
				In: map[string]src.Port{"start": anyPort(&core.Meta{})},
			},
			wantMessage: "component `Main` has 0 outports",
		},
		{
			name: "inport has another name",
			io: src.IO{
				In:  map[string]src.Port{"begin": anyPort(&core.Meta{})},
				Out: map[string]src.Port{"stop": anyPort(&core.Meta{})},
			},
			wantMessage: "component `Main` has no inport `start`",
		},
		{
			name: "outport has another name",
			io: src.IO{
				In:  map[string]src.Port{"start": anyPort(&core.Meta{})},
				Out: map[string]src.Port{"end": anyPort(&core.Meta{})},
			},
			wantMessage: "component `Main` has no outport `stop`",
		},
		{
			name: "array inport",
			io: src.IO{
				In:  map[string]src.Port{"start": arrayPort},
				Out: map[string]src.Port{"stop": anyPort(&core.Meta{})},
			},
			wantMessage: "inport `start` of component `Main` is an array port",
			wantMeta:    &portMeta,
		},
		{
			name: "outport of another type",
			io: src.IO{
				In:  map[string]src.Port{"start": anyPort(&core.Meta{})},
				Out: map[string]src.Port{"stop": intPort},
			},
			wantMessage: "outport `stop` of component `Main` has type `int`",
			wantMeta:    &portMeta,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := (Analyzer{}).analyzeMainComponent(mainComponent(&tt.io), src.Scope{})

			require.NotNil(t, err)
			got := err.Unwrap()
			require.Equal(t, tt.wantMessage, got.Message)
			require.Equal(t, note, got.Note)
			require.Equal(t, declare, got.Help)
			if tt.wantMeta != nil {
				require.Equal(t, tt.wantMeta, got.Meta)
			}
		})
	}
}

func TestAnalyzeMainComponentRejectsTypeParams(t *testing.T) {
	typeParamsMeta := core.Meta{Start: core.Position{Line: 3, Column: 8}}
	cmp := mainComponent(&src.IO{})
	cmp.TypeParams = src.TypeParams{
		Params: []ts.Param{{Name: "T"}},
		Meta:   typeParamsMeta,
	}

	err := (Analyzer{}).analyzeMainComponent(cmp, src.Scope{})

	require.NotNil(t, err)
	require.Equal(t, "component `Main` has type parameters", err.Message)
	require.Equal(t, []string{"remove the type parameters: `def Main(start any) (stop any)`"}, err.Help)
	require.Equal(t, &typeParamsMeta, err.Meta)
}

func TestAnalyzeComponentExternWithBody(t *testing.T) {
	externMeta := core.Meta{Start: core.Position{Line: 2, Column: 0}}
	component := src.Component{
		Directives: src.Directives{{Extern: &src.ExternDirective{Ref: "x"}, Meta: externMeta}},
		Interface: src.Interface{IO: src.IO{
			In:  map[string]src.Port{"data": anyPort(&core.Meta{})},
			Out: map[string]src.Port{"res": anyPort(&core.Meta{})},
		}},
		Nodes: map[string]src.Node{"n": {}},
	}

	_, err := testAnalyzer(t).analyzeComponent("Foo", component, testScope(t))

	require.NotNil(t, err)
	require.Equal(t, "component `Foo` has `#extern` and a body", err.Message)
	require.Equal(
		t,
		"An `#extern` component is implemented by the runtime, so it can't have nodes or a network.",
		err.Note,
	)
	require.Len(t, err.Help, 2)
	require.Equal(t, &externMeta, err.Meta)
}

func TestAnalyzeComponentRequiresInportsAndNetwork(t *testing.T) {
	scope := testScope(t)
	meta := core.Meta{Start: core.Position{Line: 9, Column: 4}}

	t.Run("no inports", func(t *testing.T) {
		component := src.Component{
			Interface: src.Interface{IO: src.IO{
				Out:  map[string]src.Port{"res": anyPort(&core.Meta{})},
				Meta: meta,
			}},
		}

		_, err := testAnalyzer(t).analyzeComponent("Foo", component, scope)

		require.NotNil(t, err)
		got := err.Unwrap()
		require.Equal(t, "component `Foo` has no inports", got.Message)
		require.Equal(t, "A component or an interface must have at least one inport and one outport.", got.Note)
		require.Equal(t, []string{"declare an inport, for example `(data any)`"}, got.Help)
	})

	t.Run("no network", func(t *testing.T) {
		component := src.Component{
			Interface: src.Interface{IO: src.IO{
				In:  map[string]src.Port{"data": anyPort(&core.Meta{})},
				Out: map[string]src.Port{"res": anyPort(&core.Meta{})},
			}},
			Meta: meta,
		}

		_, err := testAnalyzer(t).analyzeComponent("Foo", component, scope)

		require.NotNil(t, err)
		require.Equal(t, "component `Foo` has no network", err.Message)
		require.NotEmpty(t, err.Note)
		require.Len(t, err.Help, 1)
		require.Equal(t, &meta, err.Meta)
	})
}

func TestAnalyzeNodesRequiresName(t *testing.T) {
	nodeMeta := core.Meta{Start: core.Position{Line: 6, Column: 1}}
	nodes := map[string]src.Node{
		src.MissingNodeName(1): {
			EntityRef: core.EntityRef{Pkg: "fmt", Name: "Println"},
			TypeArgs:  []ts.Expr{{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "any"}}}},
			Meta:      nodeMeta,
		},
	}

	resolved, ifaces, hasGuard, err := (Analyzer{}).analyzeNodes("Main", src.Interface{}, nodes, nil, src.Scope{})

	require.Nil(t, resolved)
	require.Nil(t, ifaces)
	require.False(t, hasGuard)
	require.NotNil(t, err)
	require.Equal(t, "node `fmt.Println<any>` has no name", err.Message)
	require.Equal(t, "Every node needs a name to be used in the network.", err.Note)
	require.Equal(t, []string{"name the node: `println fmt.Println<any>`"}, err.Help)
	require.Equal(t, &nodeMeta, err.Meta)
}

func TestAnalyzeNodeRejectsRecursiveReference(t *testing.T) {
	refMeta := core.Meta{Start: core.Position{Line: 9, Column: 9}}
	node := src.Node{
		EntityRef: core.EntityRef{Name: "Printer", Meta: refMeta},
		Meta:      core.Meta{Start: core.Position{Line: 9, Column: 1}},
	}

	_, _, err := (Analyzer{}).analyzeNode("printer", node, "Printer", src.Scope{}, src.Interface{}, nil, nil)

	require.NotNil(t, err)
	require.Equal(t, "component `Printer` contains a node of itself", err.Message)
	require.Equal(
		t,
		"A component can't be its own node, and a local component shadows a builtin one with the same name.",
		err.Note,
	)
	require.Len(t, err.Help, 2)
	require.Equal(t, &refMeta, err.Meta)
}
