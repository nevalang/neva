package analyzer

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// This file checks that every builtin `Cond` node connects both `:then` and
// `:else`. An unconnected outport of a node is normally discarded, but for
// `Cond` that would silently drop every message taking the unwired branch, and
// a graph waiting for it could hang.

// checkCondNodeBranches reports an unconnected `:then` or `:else` outport on a
// builtin `Cond` node.
func checkCondNodeBranches(
	nodeName string,
	node *src.Node,
	nodeIface *foundInterface,
	nodeUsage netNodeUsage,
) *compiler.Error {
	if !isBuiltinCondNode(node, &nodeIface.location) {
		return nil
	}

	for _, branch := range [...]string{"then", "else"} {
		if _, ok := nodeUsage.Out[branch]; !ok {
			return condBranchNotConnectedError(nodeName, node, branch)
		}
	}
	return nil
}

// isBuiltinCondNode reports whether node instantiates `Cond` from std/builtin.
// A local component named `Cond` is an ordinary component.
func isBuiltinCondNode(node *src.Node, location *core.Location) bool {
	return node.EntityRef.Name == "Cond" &&
		location.ModRef.Path == "std" &&
		location.Package == "builtin"
}

// condBranchNotConnectedError reports an unconnected `:then` or `:else` outport
// of a builtin `Cond` node.
func condBranchNotConnectedError(nodeName string, node *src.Node, branch string) *compiler.Error {
	portAddr := nodeName + ":" + branch
	return &compiler.Error{
		Message: fmt.Sprintf("outport %#q is not connected", portAddr),
		Note: "`Cond` routes each message to either `:then` or `:else`, " +
			"so unlike other outports both branches must be connected.",
		Help: []string{
			fmt.Sprintf("connect it: `%s -> ...`", portAddr),
			fmt.Sprintf("drop messages on this branch explicitly: `%s -> del` with a `del Del` node", portAddr),
		},
		Meta: &node.Meta,
	}
}
