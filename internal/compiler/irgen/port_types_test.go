package irgen

import (
	"testing"

	"github.com/nevalang/neva/internal/compiler/ir"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

// TestGeneratorPortTypesDisabledByDefault verifies that the default IR generator
// leaves ir.Program.PortTypes nil so normal builds pay no metadata generation cost.
func TestGeneratorPortTypesDisabledByDefault(t *testing.T) {
	t.Parallel()

	build := testBuildWithExtern(t)
	prog, err := New().Generate(build, "main")
	require.NoError(t, err)
	require.Nil(t, prog.PortTypes, "normal builds must not emit port type metadata")
}

// TestGeneratorWithPortTypesPopulatesNonAnyOutports verifies that enabling
// Options.PortTypes records concrete resolved ReflectType descriptors (after
// generic instantiation, e.g. T -> string) for non-any outports while omitting
// `any` outports, which accept every non-nil message.
func TestGeneratorWithPortTypesPopulatesNonAnyOutports(t *testing.T) {
	t.Parallel()

	build := testBuildWithExtern(t)
	prog, err := New().WithOptions(Options{PortTypes: true}).Generate(build, "main")
	require.NoError(t, err)
	require.NotNil(t, prog.PortTypes)

	resAddr := ir.PortAddr{Path: "op/out", Port: "res"}
	resType, ok := prog.PortTypes[resAddr]
	require.True(t, ok, "expected concrete string outport to be recorded")
	require.Equal(t, ir.MsgTypeList, resType.Type)
	require.Len(t, resType.List, 1)
	require.Equal(t, "String", resType.List[0].Union.Tag)

	anyAddr := ir.PortAddr{Path: "op/out", Port: "sig"}
	_, hasAny := prog.PortTypes[anyAddr]
	require.False(t, hasAny, "any outports should be omitted from PortTypes")
}

// testBuildWithExtern constructs a minimal synthetic AST build containing Main
// and a generic #extern component Op<T> with one typed outport (`res T`) and one
// `any` outport (`sig any`), so irgen port-type collection can be tested in isolation.
func testBuildWithExtern(t *testing.T) src.Build {
	t.Helper()

	modRef := core.ModuleRef{Path: "test"}
	loc := core.Location{ModRef: modRef, Package: "main", Filename: "main.neva"}

	anyType := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "any"}}}
	strType := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "string"}}}

	mainComp := src.Component{
		IO: src.IO{
			In:  map[string]src.Port{"start": {TypeExpr: anyType}},
			Out: map[string]src.Port{"stop": {TypeExpr: anyType}},
		},
		Nodes: map[string]src.Node{
			"op": {
				EntityRef: core.EntityRef{Name: "Op"},
				TypeArgs:  []ts.Expr{strType},
				Meta:      core.Meta{Location: loc},
			},
		},
		Net: []src.Connection{
			{
				Senders:   []src.ConnectionSender{{PortAddr: &src.PortAddr{Node: "in", Port: "start"}}},
				Receivers: []src.ConnectionReceiver{{PortAddr: &src.PortAddr{Node: "op", Port: "data"}}},
			},
			{
				Senders:   []src.ConnectionSender{{PortAddr: &src.PortAddr{Node: "op", Port: "res"}}},
				Receivers: []src.ConnectionReceiver{{PortAddr: &src.PortAddr{Node: "out", Port: "stop"}}},
			},
			{
				Senders:   []src.ConnectionSender{{PortAddr: &src.PortAddr{Node: "op", Port: "sig"}}},
				Receivers: []src.ConnectionReceiver{{PortAddr: &src.PortAddr{Node: "out", Port: "stop"}}},
			},
		},
	}

	opComp := src.Component{
		Directives: src.Directives{
			{Extern: &src.ExternDirective{Ref: "test_op"}},
		},
		TypeParams: src.TypeParams{
			Params: []ts.Param{{Name: "T", Constr: anyType}},
		},
		IO: src.IO{
			In: map[string]src.Port{"data": {TypeExpr: anyType}},
			Out: map[string]src.Port{
				"res": {TypeExpr: ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "T"}}}},
				"sig": {TypeExpr: anyType},
			},
		},
	}

	return src.Build{
		EntryModRef: modRef,
		Modules: map[core.ModuleRef]src.Module{
			modRef: {
				Packages: map[string]src.Package{
					"main": {
						"main.neva": {
							Entities: map[string]src.Entity{
								"Main": {Kind: src.ComponentEntity, Component: []src.Component{mainComp}},
								"Op":   {Kind: src.ComponentEntity, Component: []src.Component{opComp}},
							},
						},
					},
				},
			},
		},
	}
}
