package irgen

import (
	"testing"

	"github.com/nevalang/neva/internal/compiler/ir"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestReflectTypeMessageBuildsStableFlatGraph(t *testing.T) {
	intType := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}}}
	stringType := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "string"}}}
	listOfInt := ts.Expr{Inst: &ts.InstExpr{
		Ref:  core.EntityRef{Name: "list"},
		Args: []ts.Expr{intType},
	}}
	typeExpr := ts.Expr{Lit: &ts.LitExpr{Struct: map[string]ts.Expr{
		"items": listOfInt,
		"name":  stringType,
	}}}

	message, err := reflectTypeMessage(typeExpr, src.Scope{})

	require.NoError(t, err)
	require.Equal(t, ir.MsgTypeList, message.Type)
	require.Len(t, message.List, 4)
	require.Equal(t, "Struct", message.List[0].Union.Tag)
	require.Equal(t, "List", message.List[1].Union.Tag)
	require.Equal(t, int64(2), message.List[1].Union.Data.Int)
	require.Equal(t, "Int", message.List[2].Union.Tag)
	require.Equal(t, "String", message.List[3].Union.Tag)

	fields := message.List[0].Union.Data.List
	require.Equal(t, "items", fields[0].DictOrStruct["name"].String)
	require.Equal(t, int64(1), fields[0].DictOrStruct["node"].Int)
	require.Equal(t, "name", fields[1].DictOrStruct["name"].String)
	require.Equal(t, int64(3), fields[1].DictOrStruct["node"].Int)
}

func TestReflectTypeMessageRejectsUninstantiatedTypeParam(t *testing.T) {
	_, err := reflectTypeMessage(ts.TypeParamRef("T"), src.Scope{})

	require.ErrorContains(t, err, "type parameter T is not instantiated")
}

func TestInstantiateNodeSubstitutesTypeArgsAndDependencies(t *testing.T) {
	intType := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}}}
	listOfT := ts.Expr{Inst: &ts.InstExpr{
		Ref:  core.EntityRef{Name: "list"},
		Args: []ts.Expr{ts.TypeParamRef("T")},
	}}
	dependency := src.Node{TypeArgs: []ts.Expr{ts.TypeParamRef("T")}}
	node := src.Node{
		TypeArgs: []ts.Expr{listOfT},
		DIArgs:   map[string]src.Node{"handler": dependency},
	}

	instantiated := instantiateNode(node, map[string]ts.Expr{"T": intType})

	require.Equal(t, "list<int>", instantiated.TypeArgs[0].String())
	require.Equal(t, "int", instantiated.DIArgs["handler"].TypeArgs[0].String())
	require.True(t, ts.HasTypeParamRefs(node.DIArgs["handler"].TypeArgs[0]), "source node must not change")
}

func TestMinimizeTypeGraphMergesEqualTypesThroughCycles(t *testing.T) {
	// Error = struct{child maybe<Error>, msg string}, with its body expanded
	// once before the back-edge, as the analyzer leaves a recursive type.
	nodes := []typeNode{
		{kind: "Struct", labels: []string{"child", "msg"}, edges: []int64{1, 4}},
		{kind: "Union", labels: []string{"None", "Some"}, edges: []int64{-1, 2}},
		{kind: "Struct", labels: []string{"child", "msg"}, edges: []int64{3, 5}},
		{kind: "Union", labels: []string{"None", "Some"}, edges: []int64{-1, 0}},
		{kind: "String"},
		{kind: "String"},
	}

	require.Equal(t, []typeNode{
		{kind: "Struct", labels: []string{"child", "msg"}, edges: []int64{1, 2}},
		{kind: "Union", labels: []string{"None", "Some"}, edges: []int64{-1, 0}},
		{kind: "String"},
	}, minimizeTypeGraph(nodes))
}

func TestMinimizeTypeGraphKeepsDifferentTypes(t *testing.T) {
	// struct{a list<int>, b list<string>}: the lists differ only by item type.
	nodes := []typeNode{
		{kind: "Struct", labels: []string{"a", "b"}, edges: []int64{1, 3}},
		{kind: "List", edges: []int64{2}},
		{kind: "Int"},
		{kind: "List", edges: []int64{4}},
		{kind: "String"},
	}

	require.Equal(t, nodes, minimizeTypeGraph(nodes))
}
