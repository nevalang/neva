// This file contains the logic for analyzing network connections.
// Some methods here might look like they are related to senders or receivers specifically,
// but they are actually related to both, so they are placed here.
//
//nolint:godoclint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
package analyzer

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// analyzeNetwork must be called after analyzeNodes so we sure nodes are resolved.
func (a Analyzer) analyzeNetwork(
	net []src.Connection, // network to analyze
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface, // resolved interface of the component that contains the network
	hasGuard bool, // whether `?` is used by at least one node in the network
	nodes map[string]src.Node, // nodes of the component that contains the network
	nodesIfaces map[string]foundInterface, // resolved interfaces of the nodes
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) ([]src.Connection, *compiler.Error) {
	nodesUsage := make(map[string]netNodeUsage, len(nodes))

	// Read `Union:tag` wiring to bind each `Union<T>` node to a concrete tag.
	// Example: `Union<MyU>`; `MyU::Int -> union:tag`; `42 -> union:data`
	// We bind `tag=Int` so `union:data` must be compatible with int later.
	unionActiveTags, err := a.buildUnionActiveTagBindings(
		net,
		nodes,
		iface.TypeParams.ToFrame(),
		scope,
	)
	if err != nil {
		return nil, err
	}

	analyzedConnections, err := a.analyzeConnections(
		net,
		iface,
		nodes,
		nodesIfaces,
		nodesUsage,
		scope,
		unionActiveTags,
	)
	if err != nil {
		return nil, err
	}

	if err := a.analyzeNetPortsUsage(
		iface,
		nodesIfaces,
		hasGuard,
		nodesUsage,
		nodes,
	); err != nil {
		return nil, err
	}

	return analyzedConnections, nil
}

// analyzeConnections does two things:
func (a Analyzer) analyzeConnections(
	net []src.Connection,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	nodesUsage map[string]netNodeUsage,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	unionActiveTags map[string]unionActiveTagInfo,
) ([]src.Connection, *compiler.Error) {
	analyzedConnections := make([]src.Connection, 0, len(net))

	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, conn := range net {
		resolvedConn, err := a.analyzeConnection(
			conn,
			iface,
			nodes,
			nodesIfaces,
			scope,
			nodesUsage,
			nil,
			net,
			unionActiveTags,
		)
		if err != nil {
			return nil, err
		}
		analyzedConnections = append(analyzedConnections, resolvedConn)
	}

	return analyzedConnections, nil
}

// 1. Analyzes every connection and terminates with non-nil error if any of them is invalid.
// 2. Updates nodesUsage (we mutate it in-place instead of returning to avoid merging across recursive calls).
func (a Analyzer) analyzeConnection(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	conn src.Connection,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	nodesUsage map[string]netNodeUsage,
	prevChainLink []src.ConnectionSender,
	net []src.Connection,
	unionActiveTags map[string]unionActiveTagInfo,
) (src.Connection, *compiler.Error) {
	if sender, receiver, ok := arrayBypassPorts(conn); ok {
		if err := a.analyzeArrayBypassConnection(
			*sender,
			*receiver,
			conn.Meta,
			scope,
			iface,
			nodes,
			nodesIfaces,
			nodesUsage,
		); err != nil {
			return src.Connection{}, err
		}
		return conn, nil
	}

	// At this point any remaining [*] means only one side used array-bypass or it appears in a non-1:1 connection.
	if bypassAddr := arrayBypassPortAddr(conn); bypassAddr != nil {
		return src.Connection{}, &compiler.Error{
			Message: "Array-bypass requires [*] on both sides of a single connection",
			Meta:    &bypassAddr.Meta,
		}
	}

	analyzedConn, err := a.analyzeNormalConnection(
		conn,
		iface,
		nodes,
		nodesIfaces,
		scope,
		nodesUsage,
		prevChainLink,
		net,
		unionActiveTags,
	)
	if err != nil {
		return src.Connection{}, err
	}

	return analyzedConn, nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func arrayBypassPortAddr(conn src.Connection) *src.PortAddr {
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, sender := range conn.Senders {
		if src.IsArrayBypassPortAddr(sender.PortAddr) {
			return sender.PortAddr
		}
	}
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, receiver := range conn.Receivers {
		if receiver.PortAddr != nil && src.IsArrayBypassPortAddr(receiver.PortAddr) {
			return receiver.PortAddr
		}
	}
	return nil
}

func (a Analyzer) analyzeNormalConnection(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	conn src.Connection,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	nodesUsage map[string]netNodeUsage,
	prevChainLink []src.ConnectionSender,
	net []src.Connection,
	unionActiveTags map[string]unionActiveTagInfo,
) (src.Connection, *compiler.Error) {
	analyzedSenders, resolvedSenderTypes, err := a.analyzeSenders(
		conn.Senders,
		scope,
		iface,
		nodes,
		nodesIfaces,
		nodesUsage,
		prevChainLink,
	)
	if err != nil {
		return src.Connection{}, err
	}

	// Switch needs special typing: for union pattern matching, each case output may
	// have a different payload type, which the type system can't express directly.
	// We infer it from the wired case tag and must do this after senders are resolved.
	analyzedSenders, resolvedSenderTypes, err = a.patchSwitchSenders(
		analyzedSenders,
		resolvedSenderTypes,
		nodes,
		scope,
		net,
	)
	if err != nil {
		return src.Connection{}, err
	}

	analyzedReceivers, err := a.analyzeReceivers(
		conn.Receivers,
		scope,
		iface,
		nodes,
		nodesIfaces,
		nodesUsage,
		resolvedSenderTypes,
		analyzedSenders,
		net,
		unionActiveTags,
	)
	if err != nil {
		return src.Connection{}, err
	}

	return src.Connection{
		Senders:   analyzedSenders,
		Receivers: analyzedReceivers,
		Meta:      conn.Meta,
	}, nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func arrayBypassPorts(conn src.Connection) (*src.PortAddr, *src.PortAddr, bool) {
	if len(conn.Senders) != 1 || len(conn.Receivers) != 1 {
		return nil, nil, false
	}

	sender := conn.Senders[0]
	if sender.PortAddr == nil || sender.Const != nil || len(sender.StructSelector) != 0 {
		return nil, nil, false
	}

	receiver := conn.Receivers[0]
	if receiver.PortAddr == nil || receiver.ChainedConnection != nil {
		return nil, nil, false
	}

	if !src.IsArrayBypassIdx(sender.PortAddr.Idx) || !src.IsArrayBypassIdx(receiver.PortAddr.Idx) {
		return nil, nil, false
	}

	return sender.PortAddr, receiver.PortAddr, true
}

// patchSwitchSenders patches sender types for Switch:case[i] outports.
// Switch is special: with union pattern matching, each case output may have a
// different payload type, which the type system can't express directly, so we
// infer it from the wired case tag.
func (a Analyzer) patchSwitchSenders(
	analyzedSenders []src.ConnectionSender,
	resolvedSenderTypes []*ts.Expr,
	nodes map[string]src.Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	net []src.Connection,
) ([]src.ConnectionSender, []*ts.Expr, *compiler.Error) {
	// Must run after sender normalization so switch:case[i] senders are resolved.
	//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for i, sender := range analyzedSenders {
		if sender.PortAddr == nil {
			continue
		}
		if !isSwitchCasePort(*sender.PortAddr, nodes) {
			continue
		}
		// We found a Switch:case[i] output usage; infer its concrete type.
		resolvedType, err := a.getSwitchCaseOutportType(
			*sender.PortAddr,
			nodes,
			scope,
			net,
		)
		if err != nil {
			return nil, nil, err
		}
		resolvedSenderTypes[i] = resolvedType
	}

	return analyzedSenders, resolvedSenderTypes, nil
}

func (a Analyzer) analyzeArrayBypassConnection(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	senderPort src.PortAddr,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	receiverPort src.PortAddr,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	connMeta core.Meta,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	nodesUsage map[string]netNodeUsage,
) *compiler.Error {
	_, senderType, isArray, err := a.getPortSenderType(
		senderPort,
		scope,
		iface,
		nodes,
		nodesIfaces,
	)
	if err != nil {
		return compiler.Error{
			Meta: &connMeta,
		}.Wrap(err)
	}
	if !isArray {
		return &compiler.Error{
			Message: "Non-array outport in array-bypass connection",
			Meta:    &senderPort.Meta,
		}
	}

	_, receiverType, isArray, err := a.getReceiverPortType(
		receiverPort,
		iface,
		nodes,
		nodesIfaces,
		scope,
	)
	if err != nil {
		return compiler.Error{
			Meta: &connMeta,
		}.Wrap(err)
	}
	if !isArray {
		return &compiler.Error{
			Message: "Non-array outport in array-bypass connection",
			Meta:    &senderPort.Meta,
		}
	}

	if err := a.resolver.IsSubtypeOf(
		senderType,
		receiverType,
		scope,
	); err != nil {
		return typeMismatchError(err, &mismatchContext{
			meta:     firstMeta(senderPort.Meta, connMeta),
			from:     portAddrText(senderPort),
			to:       portAddrText(receiverPort),
			fromType: senderType,
			toType:   receiverType,
		})
	}

	if err := netNodesUsage(nodesUsage).trackOutportUsage(senderPort); err != nil {
		return &compiler.Error{
			Message: err.Error(),
			Meta:    &connMeta,
		}
	}

	if err := netNodesUsage(nodesUsage).trackInportUsage(receiverPort); err != nil {
		return &compiler.Error{
			Message: err.Error(),
			Meta:    &connMeta,
		}
	}

	return nil
}

//nolint:gocyclo // Network port usage covers multiple connection kinds.
//nolint:cyclop,funlen,gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzeNetPortsUsage( //nolint:cyclop,funlen,gocognit,lll // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface, // resolved interface of the component that contains the network
	nodesIfaces map[string]foundInterface, // resolved interfaces of the nodes in the network
	hasGuard bool, // whether `?` is used by at least one node in the network
	nodesUsage map[string]netNodeUsage,
	nodes map[string]src.Node,
) *compiler.Error {
	// 1. every self inport must be used
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	inportsUsage, ok := nodesUsage["in"]
	if !ok {
		allInports := make([]string, 0, len(iface.IO.In))
		for inportName := range iface.IO.In {
			allInports = append(allInports, inportName)
		}

		return &compiler.Error{
			Message: unusedPortsMessage("inport", allInports),
			Meta:    &iface.Meta,
		}
	}

	unusedInports := make([]string, 0, len(iface.IO.In))
	for inportName := range iface.IO.In {
		if _, ok := inportsUsage.Out[inportName]; !ok { // note that self inports are outports for the network
			unusedInports = append(unusedInports, inportName)
		}
	}
	if len(unusedInports) > 0 {
		return &compiler.Error{
			Message: unusedPortsMessage("inport", unusedInports),
			Meta:    &iface.Meta,
		}
	}

	// 2. every self-outport must be used
	outportsUsage, ok := nodesUsage["out"]
	if !ok {
		return &compiler.Error{
			Message: "Component must use its outports",
			Meta:    &iface.Meta,
		}
	}

	for _, outportName := range keysBySourceOrder(iface.IO.Out, metaOfPort) {
		if _, ok := outportsUsage.In[outportName]; ok { // self outports are inports in network
			continue
		}

		// err outport is allowed to be unused if parent uses guard
		if outportName == "err" && hasGuard {
			continue
		}

		return &compiler.Error{
			Message: fmt.Sprintf("Unused outport: %v", outportName),
		}
	}

	// 3. check sub-nodes usage in network
	for _, nodeName := range sortKeysBySourceOrder(slices.Collect(maps.Keys(nodesIfaces)), func(k string) core.Meta { return nodes[k].Meta }) {
		nodeIface := nodesIfaces[nodeName]
		nodeMeta := nodes[nodeName].Meta

		// every sub-node must be used
		nodeUsage, ok := nodesUsage[nodeName]
		if !ok {
			return &compiler.Error{
				Message: fmt.Sprintf("Unused node found: %v", nodeName),
				Meta:    &nodeMeta,
			}
		}

		// every sub-node's inport must be used
		for _, inportName := range keysBySourceOrder(nodeIface.iface.IO.In, metaOfPort) {
			if _, ok := nodeUsage.In[inportName]; ok {
				continue
			}

			_, portless := nodeUsage.In[""]
			if portless && len(nodeIface.iface.IO.In) == 1 {
				continue
			}

			return &compiler.Error{
				Message: fmt.Sprintf(
					"Unused node inport: %v:%v",
					nodeName,
					inportName,
				),
				Meta: &nodeMeta,
			}
		}

		if len(nodeIface.iface.IO.Out) == 0 { // e.g. Del
			continue
		}

		// :err outport must always be used + at least one outport must be used in general
		atLeastOneOutportIsUsed := false
		for _, outportName := range keysBySourceOrder(nodeIface.iface.IO.Out, metaOfPort) {
			if _, ok := nodeUsage.Out[outportName]; ok {
				atLeastOneOutportIsUsed = true
				continue
			}

			if outportName == "err" && !nodes[nodeName].ErrGuard {
				return &compiler.Error{
					Message: fmt.Sprintf("unhandled error: %v:err", nodeName),
					Meta:    &nodeMeta,
				}
			}
		}

		if !atLeastOneOutportIsUsed {
			if _, ok := nodeUsage.Out[""]; ok && len(nodeIface.iface.IO.Out) == 1 {
				continue
			}
			return &compiler.Error{
				Message: fmt.Sprintf("All node's outports are unused: %v", nodeName),
				Meta:    &nodeMeta,
			}
		}
	}

	// 4. check that array ports are used correctly (from 0 and without holes)
	for _, nodeName := range sortKeysBySourceOrder(slices.Collect(maps.Keys(nodesUsage)), func(k string) core.Meta { return nodes[k].Meta }) {
		nodeUsage := nodesUsage[nodeName]
		nodeMeta := nodes[nodeName].Meta

		for _, portName := range slices.Sorted(maps.Keys(nodeUsage.In)) {
			usedSlots := nodeUsage.In[portName]
			if usedSlots == nil {
				continue // skip non-array ports
			}

			maxSlot := uint8(0)
			for slot := range usedSlots {
				if slot > maxSlot {
					maxSlot = slot
				}
			}

			//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for i := uint8(0); i <= maxSlot; i++ {
				if _, ok := usedSlots[i]; !ok {
					return &compiler.Error{
						Message: fmt.Sprintf(
							"array inport '%s:%s' is used incorrectly: slot %d is missing",
							nodeName,
							portName,
							i,
						),
						Meta: &nodeMeta,
					}
				}
			}
		}

		for _, portName := range slices.Sorted(maps.Keys(nodeUsage.Out)) {
			usedSlots := nodeUsage.Out[portName]
			if usedSlots == nil {
				continue // skip non-array ports
			}

			maxSlot := uint8(0)
			for slot := range usedSlots {
				if slot > maxSlot {
					maxSlot = slot
				}
			}

			//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for i := uint8(0); i <= maxSlot; i++ {
				if _, ok := usedSlots[i]; !ok {
					return &compiler.Error{
						Message: fmt.Sprintf(
							"array outport '%s:%s' is used incorrectly: slot %d is missing",
							nodeName,
							portName,
							i,
						),
						Meta: &nodeMeta,
					}
				}
			}
		}
	}

	return nil
}

func unusedPortsMessage(portType string, ports []string) string {
	sort.Strings(ports)
	if len(ports) == 1 {
		return fmt.Sprintf("Unused %s: %s", portType, ports[0])
	}
	return fmt.Sprintf("Unused %ss: %s", portType, strings.Join(ports, ", "))
}

// getResolvedPortType returns resolved port-addr, type expr and isArray bool.
// Resolved port is equal to the given one unless it was an "" empty string.
func (a Analyzer) getResolvedPortType(
	ports map[string]src.Port,
	nodeIfaceParams []ts.Param,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	portAddr src.PortAddr,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	node src.Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	isInput bool,
) (src.PortAddr, ts.Expr, bool, *compiler.Error) {
	if portAddr.Port == "" {
		resolvedPortAddr, err := a.resolveUnnamedPort(ports, portAddr, node, isInput)
		if err != nil {
			return src.PortAddr{}, ts.Expr{}, false, err
		}
		portAddr = resolvedPortAddr
	}

	port, ok := ports[portAddr.Port]
	if !ok {
		return src.PortAddr{}, ts.Expr{}, false, &compiler.Error{
			Message: fmt.Sprintf(
				"Port not found '%v'",
				portAddr,
			),
			Meta: &portAddr.Meta,
		}
	}

	resolvedPortType, err := a.resolvePortTypeWithFrame(
		port,
		nodeIfaceParams,
		node.TypeArgs,
		scope,
	)
	if err != nil {
		return src.PortAddr{}, ts.Expr{}, false, err
	}

	return portAddr, resolvedPortType, port.IsArray, nil
}

func (a Analyzer) resolveUnnamedPort(
	ports map[string]src.Port,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	portAddr src.PortAddr,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	node src.Node,
	isInput bool,
) (src.PortAddr, *compiler.Error) {
	allowUnnamed := len(ports) == 1 || (!isInput && len(ports) == 2 && node.ErrGuard)
	if !allowUnnamed {
		kind := "outports"
		if isInput {
			kind = "inports"
		}
		return src.PortAddr{}, &compiler.Error{
			Message: fmt.Sprintf(
				"node '%v' has multiple %s - port name must be specified",
				portAddr.Node,
				kind,
			),
			Meta: &portAddr.Meta,
		}
	}

	// for output ports with error guard, skip the 'err' port and select the first non-error port
	if !isInput && node.ErrGuard {
		for _, name := range slices.Sorted(maps.Keys(ports)) {
			if name != "err" {
				portAddr.Port = name
				break
			}
		}
	} else {
		for name := range ports {
			portAddr.Port = name
			break
		}
	}
	return portAddr, nil
}

func (a Analyzer) resolvePortTypeWithFrame(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	port src.Port,
	nodeIfaceParams []ts.Param,
	resolvedNodeArgs []ts.Expr,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (ts.Expr, *compiler.Error) {
	// we don't resolve node's args assuming they resolved already
	frame := make(map[string]ts.Def, len(nodeIfaceParams))
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for i, param := range nodeIfaceParams {
		arg := resolvedNodeArgs[i]
		frame[param.Name] = ts.Def{
			BodyExpr: &arg,
			Meta:     arg.Meta,
		}
	}

	resolvedPortType, err := a.resolver.ResolveExprWithFrame(
		port.TypeExpr,
		frame,
		scope,
	)
	if err != nil {
		return ts.Expr{}, typeResolutionError(err, port.Meta)
	}

	return resolvedPortType, nil
}

func (a Analyzer) getResolvedSenderType(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	sender src.ConnectionSender,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	prevChainLink []src.ConnectionSender,
) (src.ConnectionSender, ts.Expr, bool, *compiler.Error) {
	if sender.Const != nil {
		resolvedConst, resolvedExpr, err := a.getConstSenderType(
			*sender.Const,
			iface.TypeParams.ToFrame(),
			scope,
		)
		if err != nil {
			return src.ConnectionSender{}, ts.Expr{}, false, err
		}

		return src.ConnectionSender{
			Const: &resolvedConst,
			Meta:  sender.Meta,
		}, resolvedExpr, false, nil
	}

	if len(sender.StructSelector) > 0 {
		if len(prevChainLink) == 0 {
			panic("internal invariant violated: struct selector sender has no previous chain link")
		}

		_, chainLinkType, _, err := a.getResolvedSenderType(
			prevChainLink[0],
			iface,
			nodes,
			nodesIfaces,
			scope,
			prevChainLink,
		)
		if err != nil {
			return src.ConnectionSender{}, ts.Expr{}, false, err
		}

		lastFieldType, err := a.getSelectorsSenderType(
			chainLinkType,
			sender.StructSelector,
			scope,
			sender.Meta,
		)
		if err != nil {
			return src.ConnectionSender{}, ts.Expr{}, false, compiler.Error{
				Meta: &sender.Meta,
			}.Wrap(err)
		}

		return sender, lastFieldType, false, nil
	}

	// handle port-address sender
	resolvedPort, resolvedExpr, isArr, err := a.getPortSenderType(
		*sender.PortAddr,
		scope,
		iface,
		nodes,
		nodesIfaces,
	)
	if err != nil {
		return src.ConnectionSender{}, ts.Expr{}, false, err
	}

	return src.ConnectionSender{
		PortAddr: &resolvedPort,
		Meta:     sender.Meta,
	}, resolvedExpr, isArr, nil
}

// getPortSenderType returns resolved port-addr, type expr and isArray bool.
// Resolved port is equal to the given one unless it was an "" empty string.
func (a Analyzer) getPortSenderType(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	senderSidePortAddr src.PortAddr,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
) (src.PortAddr, ts.Expr, bool, *compiler.Error) {
	if senderSidePortAddr.Node == "out" {
		return src.PortAddr{}, ts.Expr{}, false, &compiler.Error{
			Message: "Component cannot read from self outport",
			Meta:    &senderSidePortAddr.Meta,
		}
	}

	if senderSidePortAddr.Node == "in" {
		inports := iface.IO.In

		inport, ok := inports[senderSidePortAddr.Port]
		if !ok {
			return src.PortAddr{}, ts.Expr{}, false, &compiler.Error{
				Message: fmt.Sprintf("Referenced inport not found in component's interface: %v", senderSidePortAddr.Port),
				Meta:    &senderSidePortAddr.Meta,
			}
		}

		resolvedInportType, err := a.resolver.ResolveExprWithFrame(
			inport.TypeExpr,
			iface.TypeParams.ToFrame(),
			scope,
		)
		if err != nil {
			return src.PortAddr{}, ts.Expr{}, false, typeResolutionError(err, senderSidePortAddr.Meta)
		}

		return senderSidePortAddr, resolvedInportType, inport.IsArray, nil
	}

	return a.getNodeOutportType(
		senderSidePortAddr, nodes, nodesIfaces, scope,
	)
}

func (a Analyzer) getConstSenderType(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	constSender src.Const,
	typeFrame map[string]ts.Def,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (src.Const, ts.Expr, *compiler.Error) {
	if constSender.Value.Ref != nil {
		expr, err := a.getResolvedConstTypeByRef(*constSender.Value.Ref, scope)
		if err != nil {
			return src.Const{}, ts.Expr{}, compiler.Error{
				Meta: &constSender.Value.Ref.Meta,
			}.Wrap(err)
		}
		return constSender, expr, nil
	}

	if constSender.Value.Message == nil {
		return src.Const{}, ts.Expr{}, &compiler.Error{
			Message: "Literal sender type is empty",
			Meta:    &constSender.Meta,
		}
	}

	resolvedExpr, err := a.resolver.ResolveExprWithFrame(
		constSender.TypeExpr,
		typeFrame,
		scope,
	)
	if err != nil {
		return src.Const{}, ts.Expr{}, typeResolutionError(
			err, firstMeta(constSender.TypeExpr.Meta, constSender.Value.Message.Meta, constSender.Meta),
		)
	}

	if constSender.Value.Message.Union != nil {
		unionSenderType, err := a.inferUnionLiteralSenderType(
			constSender.Value.Message.Union,
			typeFrame,
			scope,
		)
		if err != nil {
			return src.Const{}, ts.Expr{}, err
		}
		resolvedExpr = unionSenderType
	}

	return src.Const{
		TypeExpr: resolvedExpr,
		Value: src.ConstValue{
			Message: &src.MsgLiteral{
				Bool:         constSender.Value.Message.Bool,
				Int:          constSender.Value.Message.Int,
				Float:        constSender.Value.Message.Float,
				Str:          constSender.Value.Message.Str,
				List:         constSender.Value.Message.List,
				DictOrStruct: constSender.Value.Message.DictOrStruct,
				Union:        constSender.Value.Message.Union,
				Meta:         constSender.Value.Message.Meta,
			},
		},
		Meta: constSender.Meta,
	}, resolvedExpr, nil
}

// getNodeOutportType returns resolved port-addr, type expr and isArray bool.
// Resolved port is equal to the given one unless it was an "" empty string.
func (a Analyzer) getNodeOutportType(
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
		return src.PortAddr{}, ts.Expr{}, false, &compiler.Error{
			Message: fmt.Sprintf("Referenced node not found: %v", portAddr.Node),
			Meta:    &portAddr.Meta,
		}
	}

	nodeIface, ok := nodesIfaces[portAddr.Node]
	if !ok {
		return src.PortAddr{}, ts.Expr{}, false, &compiler.Error{
			Message: fmt.Sprintf("Referenced node not found: %v", portAddr.Node),
			Meta:    &portAddr.Meta,
		}
	}

	resolvedPort, resolvedType, isArray, err := a.getResolvedPortType(
		nodeIface.iface.IO.Out,
		nodeIface.iface.TypeParams.Params,
		portAddr,
		node,
		scope.Relocate(nodeIface.location),
		false,
	)
	if err != nil {
		return src.PortAddr{}, ts.Expr{}, false, err
	}

	return resolvedPort, resolvedType, isArray, nil
}

func (a Analyzer) getResolvedConstTypeByRef(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	ref core.EntityRef,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (ts.Expr, *compiler.Error) {
	constant, loc, err := scope.GetConst(ref)
	if err != nil {
		return ts.Expr{}, &compiler.Error{
			Message: err.Error(),
			Meta:    &ref.Meta,
		}
	}

	if constant.Value.Ref != nil {
		expr, err := a.getResolvedConstTypeByRef(*constant.Value.Ref, scope)
		if err != nil {
			return ts.Expr{}, compiler.Error{
				Meta: &constant.Meta,
			}.Wrap(err)
		}
		return expr, nil
	}

	scope = scope.Relocate(loc)

	resolvedExpr, err := a.resolver.ResolveExpr(constant.TypeExpr, scope)
	if err != nil {
		return ts.Expr{}, typeResolutionError(err, firstMeta(constant.TypeExpr.Meta, constant.Meta))
	}

	return resolvedExpr, nil
}

func (a Analyzer) getSelectorsSenderType(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	senderType ts.Expr,
	selectors []string,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // Meta is a small value object throughout the analyzer.
	selectorMeta core.Meta, // Where the selectors are written; the AST keeps no location per selector.
) (ts.Expr, *compiler.Error) {
	if len(selectors) == 0 {
		return senderType, nil
	}

	// if it's an instance type, resolve it to get the actual struct definition
	if senderType.Inst != nil {
		resolvedType, err := a.resolver.ResolveExpr(senderType, scope)
		if err != nil {
			return ts.Expr{}, typeResolutionError(err, selectorMeta)
		}
		senderType = resolvedType
	}

	curField := selectors[0]
	if senderType.Lit == nil || senderType.Lit.Struct == nil {
		return ts.Expr{}, &compiler.Error{
			Message: fmt.Sprintf("can't select field %#q: type %#q is not a struct", curField, typeText(senderType)),
			Note:    "A field selector reads a field of a struct, so the value before it must be a struct.",
			Meta:    &selectorMeta,
		}
	}

	fieldType, ok := senderType.Lit.Struct[curField]
	if !ok {
		result := &compiler.Error{
			Message: fmt.Sprintf("type %#q has no field %#q", typeText(senderType), curField),
			Meta:    &selectorMeta,
		}
		fields := make([]string, 0, len(senderType.Lit.Struct))
		for name := range senderType.Lit.Struct {
			fields = append(fields, name)
		}
		sort.Strings(fields)
		for _, name := range fields {
			result.Help = append(result.Help, fmt.Sprintf("select field %#q instead", name))
		}
		return ts.Expr{}, result
	}

	return a.getSelectorsSenderType(fieldType, selectors[1:], scope, selectorMeta)
}
