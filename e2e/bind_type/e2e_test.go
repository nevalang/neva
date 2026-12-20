package test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Empty(t, out)
}

// The extern is used inside a generic component, so its bound type is known
// only after Wrap<int> instantiates Wrap.
func TestBindTypeThroughGenericComponent(t *testing.T) {
	types := describedTypes(t, "main")
	require.Equal(t, map[string]describedType{"wrap/trace": {Nodes: 1, Type: "int"}}, types)
}

func TestBindTypeShapes(t *testing.T) {
	types := describedTypes(t, "shapes")
	// Nodes counts graph nodes: a named type gets one node however often it is referenced.
	require.Equal(t, map[string]describedType{
		// Recursion becomes a back-edge, so the graph is finite but unfolds forever.
		// Error, maybe<Error> and string.
		"recursive": {
			Nodes: 3,
			Type:  "struct{child:union{None,Some:struct{child:union{None,Some:struct{…}},msg:string}},msg:string}",
		},
		"alias":  {Nodes: 2, Type: "list<int>"},
		"tagged": {Nodes: 2, Type: "union{Circle:float,Empty}"},
		// A, maybe<B>, B and list<A>.
		"mutual": {Nodes: 4, Type: "struct{b:union{None,Some:struct{a:list<struct{b:union{…}}>}}}"},
		// Twice<Error> -> Once<list<Error>> -> DescribeList<list<Error>> -> list<list<Error>>.
		"nested/inner/describe": {
			Nodes: 5,
			Type: "list<list<struct{child:union{None,Some:struct{child:union{None,Some:struct{…}}," +
				"msg:string}},msg:string}>>",
		},
		// T reaches lib.Describe through the body of the generic maybe type.
		"optional/describe": {Nodes: 2, Type: "union{None,Some:int}"},
		// Box<Error> is written in both packages and means a different Error in
		// each, so there are two Box nodes: Boxes, Box<shapes.Error>,
		// shapes.Error, maybe<shapes.Error>, string, lib.Holder, Box<lib.Error>,
		// lib.Error and int.
		"boxes": {
			Nodes: 9,
			Type: "struct{here:struct{item:struct{child:union{None,Some:struct{…}},msg:string}}," +
				"there:struct{box:struct{item:struct{code:int}}}}",
		},
	}, types)
}

// describedType is a #bind_type message: its graph size and its type rendered
// as a tree.
type describedType struct {
	Type  string
	Nodes int
}

// describedTypes builds pkg to IR and returns the #bind_type message of every
// runtime-function call by node path.
func describedTypes(t *testing.T, pkg string) map[string]describedType {
	t.Helper()
	t.Cleanup(func() {
		require.NoError(t, os.RemoveAll("ir.json"))
	})

	e2e.Run(t, []string{"build", "-target=ir", "-target-ir-format=json", pkg})
	irBytes, err := os.ReadFile("ir.json")
	require.NoError(t, err)

	var program struct {
		Funcs []struct {
			Msg *message `json:"msg"`
			Ref string   `json:"ref"`
			IO  struct {
				In []string `json:"in"`
			} `json:"io"`
		} `json:"funcs"`
	}
	require.NoError(t, json.Unmarshal(irBytes, &program))

	types := map[string]describedType{}
	for _, call := range program.Funcs {
		if call.Ref != "int_inc" {
			continue
		}
		require.NotNil(t, call.Msg)
		require.Equal(t, "list", call.Msg.Type)
		path, _, found := strings.Cut(call.IO.In[0], "/in:")
		require.True(t, found, call.IO.In[0])
		types[path] = describedType{Nodes: len(call.Msg.List), Type: unfold(call.Msg.List, 0, 0)}
	}
	return types
}

type message struct {
	Map   map[string]message `json:"map"`
	Union struct {
		Data *message `json:"data"`
		Tag  string   `json:"tag"`
	} `json:"union"`
	Type string    `json:"type"`
	Str  string    `json:"str"`
	List []message `json:"list"`
	Int  int64     `json:"int"`
}

// unfold renders a reflect.Type graph from node index as a tree. Graphs that
// describe the same type unfold to the same text however their recursive
// references are laid out, so the depth limit keeps recursion finite.
func unfold(nodes []message, index int64, depth int) string {
	const maxDepth = 4

	node := nodes[index].Union
	switch node.Tag {
	case "List", "Dict":
		return fmt.Sprintf("%s<%s>", strings.ToLower(node.Tag), unfold(nodes, node.Data.Int, depth))
	case "Struct", "Union":
		if depth == maxDepth {
			return strings.ToLower(node.Tag) + "{…}"
		}
		var parts []string
		for _, entry := range node.Data.List {
			if node.Tag == "Struct" {
				parts = append(parts, entry.Map["name"].Str+":"+unfold(nodes, entry.Map["node"].Int, depth+1))
				continue
			}
			tag := entry.Map["tag"].Str
			if data := entry.Map["data"].Union; data.Tag == "Some" {
				tag += ":" + unfold(nodes, data.Data.Int, depth+1)
			}
			parts = append(parts, tag)
		}
		sort.Strings(parts)
		return strings.ToLower(node.Tag) + "{" + strings.Join(parts, ",") + "}"
	default:
		return strings.ToLower(node.Tag)
	}
}

// A generic library export has no caller that chooses its type arguments, so
// #bind_type inside it is instantiated with the type parameter's constraint.
func TestBindTypeInGenericLibraryExport(t *testing.T) {
	t.Cleanup(func() {
		require.NoError(t, os.RemoveAll("gen"))
	})

	require.NoError(t, os.Mkdir("gen", 0o755))
	//nolint:noctx // The command is short and bounded by the test timeout.
	goModInit := exec.Command("go", "mod", "init", "example.com/bindtype")
	goModInit.Dir = "gen"
	out, err := goModInit.CombinedOutput()
	require.NoError(t, err, string(out))

	outDir := filepath.Join("gen", "export")
	e2e.Run(t, []string{"build", "--target=go", "--target-go-mode=pkg", "--output=" + outDir, "export"})

	exports, err := os.ReadFile(filepath.Join(outDir, "exports.go"))
	require.NoError(t, err)
	require.Contains(
		t,
		string(exports),
		`messages.NewListMsg([]messages.Msg{messages.NewUnionMsg("List", messages.NewIntMsg(1)), `+
			`messages.NewUnionMsg("Int", nil)})`,
	)
}
