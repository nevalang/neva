package analyzer

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// This file checks that every builtin `If` node connects both `:then` and
// `:else`. An unconnected outport of a node is normally discarded, but for
// `If` that would silently drop every message taking the unwired branch, and
// a graph waiting for it could hang.

// checkIfNodeBranches reports an unconnected `:then` or `:else` outport on a
// builtin `If` node.
func checkIfNodeBranches(
	nodeName string,
	node *src.Node,
	nodeIface *foundInterface,
	nodeUsage netNodeUsage,
) *compiler.Error {
	if !isBuiltinIfNode(node, &nodeIface.location) {
		return nil
	}

	for _, branch := range [...]string{"then", "else"} {
		if _, ok := nodeUsage.Out[branch]; !ok {
			return ifBranchNotConnectedError(nodeName, node, branch)
		}
	}
	return nil
}

// isBuiltinIfNode reports whether node instantiates `If` from std/builtin.
// A local component named `If` is an ordinary component.
func isBuiltinIfNode(node *src.Node, location *core.Location) bool {
	return node.EntityRef.Name == "If" &&
		location.ModRef.Path == "std" &&
		location.Package == "builtin"
}

// ifBranchNotConnectedError reports an unconnected `:then` or `:else` outport
// of a builtin `If` node.
func ifBranchNotConnectedError(nodeName string, node *src.Node, branch string) *compiler.Error {
	portAddr := nodeName + ":" + branch
	return &compiler.Error{
		Message: fmt.Sprintf("outport %#q is not connected", portAddr),
		Note: "`If` routes each message to either `:then` or `:else`, " +
			"so unlike other outports both branches must be connected.",
		Help: []string{
			fmt.Sprintf("connect it: `%s -> ...`", portAddr),
			fmt.Sprintf("drop messages on this branch explicitly: `%s -> del` with a `del Del` node", portAddr),
		},
		Meta: &node.Meta,
	}
}
