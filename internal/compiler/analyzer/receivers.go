package analyzer

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

func (a Analyzer) analyzeReceivers(
	receiverSide []src.ConnectionReceiver,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	nodesUsage map[string]netNodeUsage,
	resolvedSenderTypes []*ts.Expr,
	analyzedSenders []src.ConnectionSender,
	net []src.Connection,
	unionTags map[string]unionActiveTagInfo,
) ([]src.ConnectionReceiver, *compiler.Error) {
	analyzedReceivers := make([]src.ConnectionReceiver, 0, len(receiverSide))

	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, receiver := range receiverSide {
		analyzedReceiver, err := a.analyzeReceiver(
			receiver,
			scope,
			iface,
			nodes,
			nodesIfaces,
			nodesUsage,
			resolvedSenderTypes,
			analyzedSenders,
			net,
			unionTags,
		)
		if err != nil {
			return nil, err
		}

		analyzedReceivers = append(analyzedReceivers, *analyzedReceiver)
	}

	return analyzedReceivers, nil
}

func (a Analyzer) analyzeReceiver(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	receiver src.ConnectionReceiver,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	nodesUsage map[string]netNodeUsage,
	resolvedSenderTypes []*ts.Expr,
	analyzedSenders []src.ConnectionSender,
	net []src.Connection,
	unionTags map[string]unionActiveTagInfo,
) (*src.ConnectionReceiver, *compiler.Error) {
	switch {
	case receiver.PortAddr != nil:
		err := a.analyzePortAddrReceiver(
			*receiver.PortAddr,
			scope,
			iface,
			nodes,
			nodesIfaces,
			nodesUsage,
			resolvedSenderTypes,
			analyzedSenders,
			unionTags,
		)
		if err != nil {
			return nil, err
		}
		return &src.ConnectionReceiver{
			PortAddr: receiver.PortAddr, // no need to change anything
			Meta:     receiver.Meta,
		}, nil
	case receiver.ChainedConnection != nil:
		analyzedChainedConn, err := a.analyzeChainedConnectionReceiver(
			*receiver.ChainedConnection,
			scope,
			iface,
			nodes,
			nodesIfaces,
			nodesUsage,
			resolvedSenderTypes,
			analyzedSenders,
			net,
			unionTags,
		)
		if err != nil {
			return nil, err
		}
		return &src.ConnectionReceiver{
			ChainedConnection: &analyzedChainedConn,
		}, nil
	}

	return nil, &compiler.Error{
		Message: "connection has no receiver",
		Meta:    &receiver.Meta,
	}
}

//nolint:cyclop,gocyclo,gocognit,funlen // Receiver validation combines generic, Union:data, and pattern-port checks.
func (a Analyzer) analyzePortAddrReceiver(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	portAddr src.PortAddr,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	nodesUsage map[string]netNodeUsage,
	resolvedSenderTypes []*ts.Expr,
	analyzedSenders []src.ConnectionSender,
	unionTags map[string]unionActiveTagInfo,
) *compiler.Error {
	resolvedPortAddr, typeExpr, isArrPort, err := a.getReceiverPortType(
		portAddr,
		iface,
		nodes,
		nodesIfaces,
		scope,
	)
	if err != nil {
		return compiler.Error{
			Meta: &portAddr.Meta,
		}.Wrap(err)
	}

	if !isArrPort && portAddr.Idx != nil {
		return nonArrayPortIndexError(&portAddr)
	}

	if isArrPort && portAddr.Idx == nil {
		return missingSlotIndexError(&portAddr, false)
	}

	// Validate all outer senders that feed the chain head (fan-in into the chain start).
	// Example: [a, b] -> x -> y  => both a and b must be compatible with x's inport.
	for senderIndex, resolvedSenderType := range resolvedSenderTypes {
		isPattern, err := a.isUnionTagPatternReceiverSender(
			&analyzedSenders[senderIndex],
			&typeExpr,
			&portAddr,
			nodes,
			scope,
		)
		if err != nil {
			return err
		}
		if isPattern {
			continue
		}

		if err := a.resolver.IsSubtypeOf(*resolvedSenderType, typeExpr, scope); err != nil {
			return typeMismatchError(err, &mismatchContext{
				meta:     firstMeta(analyzedSenders[senderIndex].Meta, portAddr.Meta),
				from:     senderText(&analyzedSenders[senderIndex]),
				to:       portAddrText(&resolvedPortAddr),
				fromType: *resolvedSenderType,
				toType:   typeExpr,
			})
		}
	}

	// Union:data is a special receiver: validate payload types against the active tag.
	if isUnionDataReceiver(portAddr, unionTags) {
		if err := a.validateUnionDataReceiverPort(
			portAddr,
			analyzedSenders,
			resolvedSenderTypes,
			unionTags,
			scope,
		); err != nil {
			return err
		}
	}

	// Field:data is a special receiver: validate the bound field path and type against Field<T>.
	if fieldInfo := fieldDataReceiverInfo(&resolvedPortAddr, nodesIfaces); fieldInfo != nil {
		if err := a.validateFieldDataReceiverPort(
			&portAddr,
			analyzedSenders,
			resolvedSenderTypes,
			fieldInfo,
			scope,
		); err != nil {
			return err
		}
	}

	// sometimes port name is omitted and we need to resolve it first
	// but it's important not to return it, so syntax sugar remains untouched
	// otherwise desugarer won't be able to properly desugar such port-addresses
	if err := netNodesUsage(nodesUsage).trackInportUsage(&resolvedPortAddr); err != nil {
		err.Meta = &portAddr.Meta
		return err
	}

	return nil
}

// isUnionTagPatternPort reports whether portAddr receives a union tag rather than a union value.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) isUnionTagPatternPort(portAddr *src.PortAddr, nodes map[string]src.Node, scope src.Scope) bool {
	if isSwitchCasePort(*portAddr, nodes, scope) {
		return true
	}

	node, ok := nodes[portAddr.Node]
	return ok && portAddr.Port == "tag" && a.isUnionNode(node, scope)
}

// isUnionTagPatternReceiverSender validates a tag-only union literal at a pattern port.
func (a Analyzer) isUnionTagPatternReceiverSender(
	sender *src.ConnectionSender,
	receiverType *ts.Expr,
	portAddr *src.PortAddr,
	nodes map[string]src.Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (bool, *compiler.Error) {
	if !a.isUnionTagPatternPort(portAddr, nodes, scope) {
		return false, nil
	}

	return a.validateUnionTagPatternSender(sender, receiverType, scope)
}

//nolint:cyclop,gocyclo,gocognit,funlen // Chain validation mirrors direct receiver validation before recursive analysis.
func (a Analyzer) analyzeChainedConnectionReceiver(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	chainedConn src.Connection,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	nodesUsage map[string]netNodeUsage,
	resolvedSenderTypes []*ts.Expr,
	analyzedSenders []src.ConnectionSender,
	net []src.Connection,
	unionTags map[string]unionActiveTagInfo,
) (src.Connection, *compiler.Error) {
	// Chain head fan-in is intentionally disallowed to keep semantics simple.
	if len(chainedConn.Senders) != 1 {
		meta := chainedConn.Meta
		if len(chainedConn.Senders) > 1 {
			meta = chainedConn.Senders[1].Meta
		}
		return src.Connection{}, &compiler.Error{
			Message: "chained connection starts with several senders",
			Note:    "A chain continues from exactly one sender, so fan-in can't start it.",
			Help:    []string{"write a separate connection for each sender"},
			Meta:    &meta,
		}
	}

	chainHeadSender := chainedConn.Senders[0]

	chainHeadType, err := a.getChainHeadInputType(
		chainHeadSender,
		nodes,
		nodesIfaces,
		scope,
	)
	if err != nil {
		return src.Connection{}, err
	}

	for senderIndex, resolvedSenderType := range resolvedSenderTypes {
		if chainHeadSender.PortAddr != nil {
			isPattern, err := a.isUnionTagPatternReceiverSender(
				&analyzedSenders[senderIndex],
				&chainHeadType,
				chainHeadSender.PortAddr,
				nodes,
				scope,
			)
			if err != nil {
				return src.Connection{}, err
			}
			if isPattern {
				continue
			}
		}

		// A selector head reads a field of the sender: check the field itself first,
		// because the head's input type is only a synthetic struct.
		if chainHeadSender.PortAddr == nil && len(chainHeadSender.StructSelector) > 0 {
			selectorMeta := firstMeta(chainHeadSender.Meta, chainedConn.Meta)
			_, selectorErr := a.getSelectorsSenderType(
				*resolvedSenderType,
				chainHeadSender.StructSelector,
				scope,
				&selectorMeta,
			)
			if selectorErr != nil {
				return src.Connection{}, selectorErr
			}
		}

		if err := a.resolver.IsSubtypeOf(*resolvedSenderType, chainHeadType, scope); err != nil {
			// The head may omit its port name; show the port the sender is sent to.
			headText := senderText(&chainHeadSender)
			if chainHeadSender.PortAddr != nil {
				resolvedHead, _, _, headErr := a.getNodeInportType(*chainHeadSender.PortAddr, nodes, nodesIfaces, scope)
				if headErr == nil {
					headText = portAddrText(&resolvedHead)
				}
			}

			return src.Connection{}, typeMismatchError(err, &mismatchContext{
				meta:     firstMeta(analyzedSenders[senderIndex].Meta, chainedConn.Meta),
				from:     senderText(&analyzedSenders[senderIndex]),
				to:       headText,
				fromType: *resolvedSenderType,
				toType:   chainHeadType,
			})
		}
	}

	// Chain head is a receiver for the outer senders; recursive analysis treats it as sender,
	// so we must validate Union:data and Field:data here to avoid skipping receiver-side checks.
	if chainHeadSender.PortAddr != nil && isUnionDataReceiver(*chainHeadSender.PortAddr, unionTags) {
		if err := a.validateUnionDataReceiverPort(
			*chainHeadSender.PortAddr,
			analyzedSenders,
			resolvedSenderTypes,
			unionTags,
			scope,
		); err != nil {
			return src.Connection{}, err
		}
	}

	if fieldInfo := fieldDataReceiverInfo(chainHeadSender.PortAddr, nodesIfaces); fieldInfo != nil {
		if err := a.validateFieldDataReceiverPort(
			chainHeadSender.PortAddr,
			analyzedSenders,
			resolvedSenderTypes,
			fieldInfo,
			scope,
		); err != nil {
			return src.Connection{}, err
		}
	}

	analyzedChainedConn, err := a.analyzeConnection(
		chainedConn,
		iface,
		nodes,
		nodesIfaces,
		scope,
		nodesUsage,
		analyzedSenders,
		net,
		unionTags,
	)
	if err != nil {
		return src.Connection{}, err
	}

	if chainHeadSender.PortAddr != nil {
		if err := netNodesUsage(nodesUsage).trackInportUsage(chainHeadSender.PortAddr); err != nil {
			err.Meta = &chainHeadSender.PortAddr.Meta
			return src.Connection{}, err
		}
	}

	return analyzedChainedConn, nil
}

// isUnionDataReceiver reports whether a port address targets Union:data with a known active tag.
func isUnionDataReceiver(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	portAddr src.PortAddr,
	unionActiveTags map[string]unionActiveTagInfo,
) bool {
	if portAddr.Port != "data" {
		return false
	}
	_, ok := unionActiveTags[portAddr.Node]
	return ok
}

// getReceiverPortType returns resolved port-addr, type expr and isArray bool.
// Resolved port is equal to the given one unless it was an "" empty string.
func (a Analyzer) getReceiverPortType(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	receiverSide src.PortAddr,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (src.PortAddr, ts.Expr, bool, *compiler.Error) {
	if receiverSide.Node == "in" {
		return src.PortAddr{}, ts.Expr{}, false, &compiler.Error{
			Message: fmt.Sprintf("inport %#q can't be a receiver", portAddrText(&receiverSide)),
			Note:    selfPortDirectionNote + "an inport can only be a sender.",
			Help:    []string{fmt.Sprintf("send from it instead: `%s -> ...`", portAddrText(&receiverSide))},
			Meta:    &receiverSide.Meta,
		}
	}

	if receiverSide.Node == "out" {
		outports := iface.IO.Out

		outport, ok := outports[receiverSide.Port]
		if !ok {
			return src.PortAddr{}, ts.Expr{}, false, unknownPortError(
				&receiverSide, "this component", "outport", outports,
			)
		}

		resolvedOutportType, err := a.resolver.ResolveExprWithFrame(
			outport.TypeExpr,
			iface.TypeParams.ToFrame(),
			scope,
		)
		if err != nil {
			return src.PortAddr{}, ts.Expr{}, false, typeResolutionError(err, &receiverSide.Meta)
		}

		return receiverSide, resolvedOutportType, outport.IsArray, nil
	}

	resolvedReceiver, nodeInportType, isArray, err := a.getNodeInportType(
		receiverSide, nodes, nodesIfaces, scope,
	)
	if err != nil {
		return src.PortAddr{}, ts.Expr{}, false, compiler.Error{
			Meta: &receiverSide.Meta,
		}.Wrap(err)
	}

	return resolvedReceiver, nodeInportType, isArray, nil
}

// getNodeInportType returns resolved port-addr, type expr and isArray bool.
// Resolved port is equal to the given one unless it was an "" empty string.
func (a Analyzer) getNodeInportType(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	portAddr src.PortAddr,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (src.PortAddr, ts.Expr, bool, *compiler.Error) {
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	node, ok := nodes[portAddr.Node]
	if !ok {
		return src.PortAddr{}, ts.Expr{}, false, unknownNodeError(&portAddr, nodes)
	}

	nodeIface, ok := nodesIfaces[portAddr.Node]
	if !ok {
		return src.PortAddr{}, ts.Expr{}, false, unknownNodeError(&portAddr, nodes)
	}

	resolvedPortAddr, resolvedInportType, isArray, err := a.getResolvedPortType(
		nodeIface.iface.IO.In,
		nodeIface.iface.TypeParams.Params,
		portAddr,
		node,
		scope.Relocate(nodeIface.location),
		true,
	)
	if err != nil {
		return src.PortAddr{}, ts.Expr{}, false, compiler.Error{
			Meta: &portAddr.Meta,
		}.Wrap(err)
	}

	return resolvedPortAddr, resolvedInportType, isArray, nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (Analyzer) getStructSelectorInportType(chainHead src.ConnectionSender) ts.Expr {
	// build nested struct type for selectors
	typeExpr := ts.Expr{
		Lit: &ts.LitExpr{
			Struct: make(map[string]ts.Expr),
		},
	}

	currentStruct := typeExpr.Lit.Struct
	for i, selector := range chainHead.StructSelector {
		if i == len(chainHead.StructSelector)-1 {
			// last selector, use any type
			currentStruct[selector] = ts.Expr{
				Inst: &ts.InstExpr{
					Ref: core.EntityRef{Name: "any"},
				},
			}
		} else {
			// create nested struct
			nestedStruct := make(map[string]ts.Expr)
			currentStruct[selector] = ts.Expr{
				Lit: &ts.LitExpr{
					Struct: nestedStruct,
				},
			}
			currentStruct = nestedStruct
		}
	}

	return typeExpr
}
