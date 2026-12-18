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
			Message: describeBypassPort(bypassAddr, conn) + " uses `[*]` outside of an array-bypass connection",
			Note: "Array-bypass connects all slots of an array port to all slots of another one, " +
				"so it needs `[*]` on both sides of a connection with one sender and one receiver.",
			Help: []string{"put `[*]` on both ports of a single connection: `a[*] -> b[*]`"},
			Meta: &bypassAddr.Meta,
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
		return notArrayBypassPortError(senderPort, true)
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
		return notArrayBypassPortError(receiverPort, false)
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
		return err
	}

	if err := netNodesUsage(nodesUsage).trackInportUsage(receiverPort); err != nil {
		return err
	}

	return nil
}

// analyzeNetPortsUsage checks that every port that must be connected is connected:
// ports of the component itself, ports of its nodes, and slots of array ports.
func (a Analyzer) analyzeNetPortsUsage(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface, // resolved interface of the component that contains the network
	nodesIfaces map[string]foundInterface, // resolved interfaces of the nodes in the network
	hasGuard bool, // whether `?` is used by at least one node in the network
	nodesUsage map[string]netNodeUsage,
	nodes map[string]src.Node,
) *compiler.Error {
	if err := checkSelfInportsUsage(iface, nodesUsage); err != nil {
		return err
	}
	if err := checkSelfOutportsUsage(iface, hasGuard, nodesUsage); err != nil {
		return err
	}
	if err := checkNodesPortsUsage(iface, nodesIfaces, nodesUsage, nodes); err != nil {
		return err
	}
	return checkArraySlotsUsage(nodesUsage, nodes)
}

// checkSelfInportsUsage checks that every inport of the component is used.
// Note that inports of the component are outports for its network.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func checkSelfInportsUsage(iface src.Interface, nodesUsage map[string]netNodeUsage) *compiler.Error {
	used := nodesUsage["in"].Out
	for _, name := range keysBySourceOrder(iface.IO.In, metaOfPort) {
		if _, ok := used[name]; ok {
			continue
		}
		port := iface.IO.In[name]
		return &compiler.Error{
			Message: fmt.Sprintf("inport %#q is not used", ":"+name),
			Note:    "Every inport of a component must be used in its network.",
			Help:    []string{fmt.Sprintf("send it somewhere: `:%s -> ...`", name)},
			Meta:    &port.Meta,
		}
	}
	return nil
}

// checkSelfOutportsUsage checks that every outport of the component is connected.
// Note that outports of the component are inports for its network.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func checkSelfOutportsUsage(iface src.Interface, hasGuard bool, nodesUsage map[string]netNodeUsage) *compiler.Error {
	used := nodesUsage["out"].In
	for _, name := range keysBySourceOrder(iface.IO.Out, metaOfPort) {
		if _, ok := used[name]; ok {
			continue
		}

		// err outport is allowed to be unused if some node uses guard
		if name == "err" && hasGuard {
			continue
		}

		port := iface.IO.Out[name]
		err := &compiler.Error{
			Message: fmt.Sprintf("outport %#q is not connected", ":"+name),
			Note:    "Every outport of a component must receive messages from its network.",
			Help:    []string{fmt.Sprintf("connect it: `... -> :%s`", name)},
			Meta:    &port.Meta,
		}
		if name == "err" {
			err.Note = "Neva doesn't allow dropping errors: every `:err` outport must be handled."
			err.Help = append(err.Help, "add `?` to a node to pass its error to this `:err`")
		}
		return err
	}
	return nil
}

// checkNodesPortsUsage checks that every node is used, that every inport of a node
// receives messages, that errors are handled and that some outport of a node is used.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func checkNodesPortsUsage(
	iface src.Interface,
	nodesIfaces map[string]foundInterface,
	nodesUsage map[string]netNodeUsage,
	nodes map[string]src.Node,
) *compiler.Error {
	for _, nodeName := range sortKeysBySourceOrder(slices.Collect(maps.Keys(nodesIfaces)), func(k string) core.Meta { return nodes[k].Meta }) {
		nodeUsage, ok := nodesUsage[nodeName]
		if !ok {
			nodeMeta := nodes[nodeName].Meta
			return &compiler.Error{
				Message: fmt.Sprintf("node %#q is not connected", nodeName),
				Note:    "Every node must be used in the network.",
				Help: []string{
					fmt.Sprintf("connect its ports: `... -> %s`", nodeName),
					"remove the node",
				},
				Meta: &nodeMeta,
			}
		}

		if err := checkNodePortsUsage(iface, nodeName, nodes[nodeName], nodesIfaces[nodeName], nodeUsage); err != nil {
			return err
		}
	}

	return nil
}

// checkNodePortsUsage checks ports of a single node that is used in the network.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func checkNodePortsUsage(
	iface src.Interface,
	nodeName string,
	node src.Node,
	nodeIface foundInterface,
	nodeUsage netNodeUsage,
) *compiler.Error {
	nodeMeta := node.Meta

	// every sub-node's inport must be used
	if err := checkNodeInportsUsage(nodeName, nodeMeta, nodeIface, nodeUsage); err != nil {
		return err
	}

	if len(nodeIface.iface.IO.Out) == 0 { // e.g. Del
		return nil
	}

	// :err outport must always be used + at least one outport must be used in general
	atLeastOneOutportIsUsed := false
	for _, outportName := range keysBySourceOrder(nodeIface.iface.IO.Out, metaOfPort) {
		if _, ok := nodeUsage.Out[outportName]; ok {
			atLeastOneOutportIsUsed = true
			continue
		}

		if outportName == "err" && !node.ErrGuard {
			return unhandledErrorOutportError(iface, nodeName, nodeMeta)
		}
	}

	if atLeastOneOutportIsUsed {
		return nil
	}
	if _, ok := nodeUsage.Out[""]; ok && len(nodeIface.iface.IO.Out) == 1 {
		return nil
	}
	return &compiler.Error{
		Message: fmt.Sprintf("no outport of node %#q is connected", nodeName),
		Note:    "At least one outport of every node must be connected, otherwise its result is dropped.",
		Help:    []string{fmt.Sprintf("connect an outport: `%s -> ...`", firstResultOutport(nodeName, nodeIface))},
		Meta:    &nodeMeta,
	}
}

// checkNodeInportsUsage checks that every inport of the node receives messages.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func checkNodeInportsUsage(
	nodeName string,
	nodeMeta core.Meta,
	nodeIface foundInterface,
	nodeUsage netNodeUsage,
) *compiler.Error {
	for _, inportName := range keysBySourceOrder(nodeIface.iface.IO.In, metaOfPort) {
		if _, ok := nodeUsage.In[inportName]; ok {
			continue
		}

		_, portless := nodeUsage.In[""]
		if portless && len(nodeIface.iface.IO.In) == 1 {
			continue
		}

		return &compiler.Error{
			Message: fmt.Sprintf("inport %#q is not connected", nodeName+":"+inportName),
			Note:    "Every inport of a node must receive messages from a sender.",
			Help:    []string{fmt.Sprintf("connect it: `... -> %s:%s`", nodeName, inportName)},
			Meta:    &nodeMeta,
		}
	}
	return nil
}

// unhandledErrorOutportError reports `:err` outport of a node that is neither connected nor guarded with `?`.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func unhandledErrorOutportError(iface src.Interface, nodeName string, nodeMeta core.Meta) *compiler.Error {
	err := &compiler.Error{
		Message: fmt.Sprintf("outport %#q is not connected", nodeName+":err"),
		Note:    "Neva doesn't allow dropping errors: every `:err` outport must be handled.",
		Help:    []string{fmt.Sprintf("connect it: `%s:err -> ...`", nodeName)},
		Meta:    &nodeMeta,
	}
	if _, ok := iface.IO.Out["err"]; ok {
		err.Help = append(err.Help, "add `?` to the node to pass the error to the parent's `:err`")
	}
	return err
}

// firstResultOutport returns the address of the first outport of the node
// that is not `err`, or the node name if it has no such outport.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func firstResultOutport(nodeName string, nodeIface foundInterface) string {
	for _, outportName := range keysBySourceOrder(nodeIface.iface.IO.Out, metaOfPort) {
		if outportName != "err" {
			return nodeName + ":" + outportName
		}
	}
	return nodeName
}

// checkArraySlotsUsage checks that array ports are used from slot 0 and without holes.
func checkArraySlotsUsage(nodesUsage map[string]netNodeUsage, nodes map[string]src.Node) *compiler.Error {
	nodeNames := sortKeysBySourceOrder(
		slices.Collect(maps.Keys(nodesUsage)),
		func(k string) core.Meta { return nodes[k].Meta },
	)
	for _, nodeName := range nodeNames {
		usage := nodesUsage[nodeName]
		if err := checkSlotHoles(nodeName, usage.In, usage.inSlots, false); err != nil {
			return err
		}
		if err := checkSlotHoles(nodeName, usage.Out, usage.outSlots, true); err != nil {
			return err
		}
	}
	return nil
}

// checkSlotHoles reports the first unused slot below the highest used one.
// The error points at the next used slot, the connection that leaves the hole behind it.
func checkSlotHoles(
	nodeName string,
	usage portsUsage,
	slotsMeta map[string]map[uint8]core.Meta,
	asSender bool,
) *compiler.Error {
	for _, portName := range slices.Sorted(maps.Keys(usage)) {
		hole, next, found := firstSlotHole(usage[portName])
		if !found {
			continue
		}

		port := src.PortAddr{Node: nodeName, Port: portName}
		holeAddr := port
		holeAddr.Idx = &hole
		help := fmt.Sprintf("connect it: `... -> %s`", portAddrText(holeAddr))
		if asSender {
			help = fmt.Sprintf("connect it: `%s -> ...`", portAddrText(holeAddr))
		}
		nextMeta := slotsMeta[portName][next]
		return &compiler.Error{
			Message: fmt.Sprintf("slot %d of array %s is not connected", hole, describePort(port, asSender)),
			Note:    "Slots of an array port must be used in order, starting from `[0]` and without gaps.",
			Help:    []string{help},
			Meta:    &nextMeta,
		}
	}
	return nil
}

// firstSlotHole returns the first unused slot below the highest used one
// and the next used slot after it. Single (non-array) ports have nil slots.
func firstSlotHole(usedSlots map[uint8]struct{}) (uint8, uint8, bool) {
	if usedSlots == nil {
		return 0, 0, false
	}

	maxSlot := slices.Max(slices.Collect(maps.Keys(usedSlots)))
	for hole := range maxSlot {
		if _, ok := usedSlots[hole]; ok {
			continue
		}
		next := hole + 1
		for {
			if _, ok := usedSlots[next]; ok {
				return hole, next, true
			}
			next++
		}
	}
	return 0, 0, false
}

// selfPortDirectionNote is the start of the rule about direction of the component's own ports.
const selfPortDirectionNote = "A component receives messages through its inports and sends them through its outports, " +
	"so inside its network "

// describeBypassPort names the array-bypass port of the connection by its side.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func describeBypassPort(addr *src.PortAddr, conn src.Connection) string {
	for _, sender := range conn.Senders {
		if sender.PortAddr == addr {
			return describePort(*addr, true)
		}
	}
	return describePort(*addr, false)
}

// notArrayBypassPortError reports `[*]` used with a port that has no slots.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func notArrayBypassPortError(addr src.PortAddr, asSender bool) *compiler.Error {
	withoutIdx := addr
	withoutIdx.Idx = nil
	return &compiler.Error{
		Message: describePort(withoutIdx, asSender) + " is not an array port and can't be used with `[*]`",
		Note:    "Array-bypass `[*]` connects slots, so both of its ports must be array ports.",
		Help:    []string{fmt.Sprintf("remove `[*]`: `%s`", portAddrText(withoutIdx))},
		Meta:    &addr.Meta,
	}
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
		kindWord := "outport"
		if isInput {
			kindWord = "inport"
		}
		return src.PortAddr{}, ts.Expr{}, false, unknownPortError(
			portAddr, fmt.Sprintf("node %#q", portAddr.Node), kindWord, ports,
		)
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
			Message: fmt.Sprintf("node %#q has several %s, so the port name is required", portAddr.Node, kind),
			Note:    "The port name can be omitted only when the node has a single port on that side.",
			Help:    []string{fmt.Sprintf("write the port name: `%s:<port>`", portAddr.Node)},
			Meta:    &portAddr.Meta,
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
			Message: fmt.Sprintf("outport %#q can't be a sender", portAddrText(senderSidePortAddr)),
			Note:    selfPortDirectionNote + "an outport can only be a receiver.",
			Help:    []string{fmt.Sprintf("send to it instead: `... -> %s`", portAddrText(senderSidePortAddr))},
			Meta:    &senderSidePortAddr.Meta,
		}
	}

	if senderSidePortAddr.Node == "in" {
		inports := iface.IO.In

		inport, ok := inports[senderSidePortAddr.Port]
		if !ok {
			return src.PortAddr{}, ts.Expr{}, false, unknownPortError(
				senderSidePortAddr, "this component", "inport", inports,
			)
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
		return src.PortAddr{}, ts.Expr{}, false, unknownNodeError(portAddr, nodes)
	}

	nodeIface, ok := nodesIfaces[portAddr.Node]
	if !ok {
		return src.PortAddr{}, ts.Expr{}, false, unknownNodeError(portAddr, nodes)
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
		return ts.Expr{}, entityLookupError(err, ref, "constant", src.ConstEntity)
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
		for _, name := range slices.Sorted(maps.Keys(senderType.Lit.Struct)) {
			result.Help = append(result.Help, fmt.Sprintf("select field %#q instead", name))
		}
		return ts.Expr{}, result
	}

	return a.getSelectorsSenderType(fieldType, selectors[1:], scope, selectorMeta)
}
