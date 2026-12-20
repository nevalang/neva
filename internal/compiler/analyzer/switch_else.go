package analyzer

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// This file checks that every builtin `Switch` node handles every message.
// An unconnected outport of a node is normally discarded, but for `Switch` that
// would silently drop each message that matches no case, and the graph could
// hang waiting for it. So `:else` may stay unconnected only when the cases cover
// every tag of a union.

// switchElseContext holds what checkSwitchElse needs from the analyzed network.
type switchElseContext struct {
	nodes        map[string]src.Node // nodes with resolved type arguments
	writtenNodes map[string]src.Node // nodes as written, to name types in errors
	nodesIfaces  map[string]foundInterface
	nodesUsage   map[string]netNodeUsage
	scope        *src.Scope
	net          []src.Connection
}

// checkSwitchElse reports the first builtin `Switch` node whose `:else` is not
// connected while some message could match no case.
func (a Analyzer) checkSwitchElse(ctx *switchElseContext) *compiler.Error {
	for _, nodeName := range keysBySourceOrder(ctx.nodes, metaOfNode) {
		node := ctx.nodes[nodeName]
		nodeIface := ctx.nodesIfaces[nodeName]
		if !isBuiltinSwitchNode(&node, &nodeIface.location) {
			continue
		}
		if _, ok := ctx.nodesUsage[nodeName].Out["else"]; ok {
			continue
		}

		writtenArg := node.TypeArgs[0]
		if written := ctx.writtenNodes[nodeName]; len(written.TypeArgs) > 0 {
			writtenArg = written.TypeArgs[0]
		}
		union := node.TypeArgs[0].Lit
		if union == nil || union.Union == nil {
			return switchElseNotConnectedError(nodeName, &node, &writtenArg, nil, 0)
		}

		if missing := a.uncoveredSwitchTags(ctx, nodeName, union.Union); len(missing) > 0 {
			nextCase := len(ctx.nodesUsage[nodeName].In["case"])
			return switchElseNotConnectedError(nodeName, &node, &writtenArg, missing, nextCase)
		}
	}
	return nil
}

// isBuiltinSwitchNode reports whether node instantiates `Switch` from
// std/builtin. A local component named `Switch` is an ordinary component.
func isBuiltinSwitchNode(node *src.Node, location *core.Location) bool {
	return node.EntityRef.Name == "Switch" &&
		location.ModRef.Path == "std" &&
		location.Package == "builtin"
}

// uncoveredSwitchTags returns, sorted, the tags of union that no case slot of
// the Switch node covers.
func (a Analyzer) uncoveredSwitchTags(ctx *switchElseContext, nodeName string, union map[string]*ts.Expr) []string {
	covered := a.switchCoveredTags(ctx.net, nodeName, ctx.scope)
	var missing []string
	for _, tag := range slices.Sorted(maps.Keys(union)) {
		if !covered[tag] {
			missing = append(missing, tag)
		}
	}
	return missing
}

// switchCoveredTags returns the union tags that the case slots of a Switch node
// match regardless of the payload. Only a slot with a single tag-only union
// constant covers a tag: a case with a payload matches one value, and a case
// with several senders or a non-constant sender can't be checked statically.
func (a Analyzer) switchCoveredTags(net []src.Connection, nodeName string, scope *src.Scope) map[string]bool {
	slots := map[uint8][]src.ConnectionSender{}
	for i := range net {
		collectSwitchCaseSenders(net[i].Senders, net[i].Receivers, nodeName, slots)
	}

	covered := map[string]bool{}
	for _, senders := range slots {
		if len(senders) != 1 {
			continue
		}
		literal, err := a.resolveUnionConstSender(senders[0], *scope)
		if err != nil || literal.Data != nil {
			continue
		}
		covered[literal.Tag] = true
	}
	return covered
}

// collectSwitchCaseSenders adds to slots the senders of every indexed
// `nodeName:case[i]` inport, including receivers nested in chained connections.
func collectSwitchCaseSenders(
	senders []src.ConnectionSender,
	receivers []src.ConnectionReceiver,
	nodeName string,
	slots map[uint8][]src.ConnectionSender,
) {
	for i := range receivers {
		receiver := &receivers[i]
		if isSwitchCaseSlot(receiver.PortAddr, nodeName) {
			slots[*receiver.PortAddr.Idx] = append(slots[*receiver.PortAddr.Idx], senders...)
		}
		chain := receiver.ChainedConnection
		if chain == nil {
			continue
		}
		for j := range chain.Senders {
			if isSwitchCaseSlot(chain.Senders[j].PortAddr, nodeName) {
				slots[*chain.Senders[j].PortAddr.Idx] = append(slots[*chain.Senders[j].PortAddr.Idx], senders...)
			}
		}
		collectSwitchCaseSenders(chain.Senders, chain.Receivers, nodeName, slots)
	}
}

// isSwitchCaseSlot reports whether addr is one indexed slot of `nodeName:case`.
// Array bypass `[*]` forwards slots from elsewhere, so it is not a slot here.
func isSwitchCaseSlot(addr *src.PortAddr, nodeName string) bool {
	return addr != nil &&
		addr.Node == nodeName &&
		addr.Port == "case" &&
		addr.Idx != nil &&
		!src.IsArrayBypassIdx(addr.Idx)
}

// switchElseNotConnectedError reports an unconnected `:else` of a Switch node.
// missing lists the uncovered union tags; it is nil when the type isn't a union.
func switchElseNotConnectedError(
	nodeName string,
	node *src.Node,
	writtenArg *ts.Expr,
	missing []string,
	nextCase int,
) *compiler.Error {
	elsePort := nodeName + ":else"
	connectHelp := fmt.Sprintf("connect it: `%s -> ...`", elsePort)
	dropHelp := fmt.Sprintf("drop unmatched messages explicitly: `%s -> del` with a `del Del` node", elsePort)

	if missing == nil {
		return &compiler.Error{
			Message: fmt.Sprintf("outport %#q is not connected", elsePort),
			Note: fmt.Sprintf(
				"`Switch` drops messages that match no case, and cases over %#q can't list every value, "+
					"so unlike other outports its `:else` must be connected.",
				typeText(writtenArg),
			),
			Help: []string{connectHelp, dropHelp},
			Meta: &node.Meta,
		}
	}

	tags := make([]string, 0, len(missing))
	for _, tag := range missing {
		tags = append(tags, "`"+unionTagText(writtenArg, tag)+"`")
	}
	caseCode := fmt.Sprintf("`%s -> %s:case[%d]`", unionTagText(writtenArg, missing[0]), nodeName, nextCase)
	addHelp := "add a case: " + caseCode
	if len(missing) > 1 {
		addHelp = "add a case for every missing tag, starting with " + caseCode
	}

	return &compiler.Error{
		Message: fmt.Sprintf("outport %#q is not connected, and no case covers %s", elsePort, joinOr(tags)),
		Note: "`Switch` drops messages that match no case, so unlike other outports its `:else` " +
			"must be connected unless the cases cover every tag of the union.",
		Help: []string{addHelp, connectHelp, dropHelp},
		Meta: &node.Meta,
	}
}

// unionTagText writes a tag the way source code selects it: `Type::Tag` when
// the union is named, or just the tag for an inline union type.
func unionTagText(unionType *ts.Expr, tag string) string {
	if unionType.Inst == nil {
		return tag
	}
	return instTypeText(unionType.Inst) + "::" + tag
}

// joinOr joins quoted items as an English alternative: "a", "a or b", "a, b or c".
func joinOr(items []string) string {
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}
