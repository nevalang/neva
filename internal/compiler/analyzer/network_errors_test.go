package analyzer

import (
	"testing"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func metaAt(line int) core.Meta {
	return core.Meta{Start: core.Position{Line: line, Column: 1}}
}

func requireError(t *testing.T, err *compiler.Error, message, note string, help ...string) {
	t.Helper()
	require.NotNil(t, err)
	require.Equal(t, message, err.Message)
	require.Equal(t, note, err.Note)
	require.Equal(t, help, err.Help)
}

func TestPortUsedTwice(t *testing.T) {
	usage := netNodesUsage{}

	sender := src.PortAddr{Node: "in", Port: "start", Meta: metaAt(1)}
	require.Nil(t, usage.trackOutportUsage(&sender))
	sender.Meta = metaAt(2)
	err := usage.trackOutportUsage(&sender)
	requireError(t, err,
		"inport `:start` is used twice",
		"Every port can be used only once in a network.",
		"send to several receivers in one connection: `:start -> [a, b]`",
	)
	require.Equal(t, 2, err.Meta.Start.Line)

	receiver := src.PortAddr{Node: "println", Port: "data", Meta: metaAt(3)}
	require.Nil(t, usage.trackInportUsage(&receiver))
	err = usage.trackInportUsage(&receiver)
	requireError(t, err,
		"inport `println:data` is used twice",
		"Every port can be used only once in a network.",
		"receive from several senders in one connection: `[a, b] -> println:data`",
	)
}

func TestArraySlotUsedTwiceAndMixedWithBypass(t *testing.T) {
	usage := netNodesUsage{}

	require.Nil(t, usage.trackInportUsage(&src.PortAddr{Node: "fan", Port: "data", Idx: new(uint8(0))}))
	err := usage.trackInportUsage(&src.PortAddr{Node: "fan", Port: "data", Idx: new(uint8(0))})
	require.Equal(t, "inport `fan:data[0]` is used twice", err.Message)

	err = usage.trackInportUsage(&src.PortAddr{Node: "fan", Port: "data", Idx: new(src.ArrayBypassIdx)})
	requireError(t, err,
		"array inport `fan:data` is used both with `[*]` and with a slot index",
		"Array-bypass `[*]` takes all slots of an array port, so the same port can't also be used by slot.",
		"use only `[*]` for this port",
		"use only slot indexes for this port",
	)
}

func TestArraySlotHolePointsAtNextUsedSlot(t *testing.T) {
	usage := netNodesUsage{}
	require.Nil(t, usage.trackInportUsage(&src.PortAddr{Node: "printf", Port: "args", Idx: new(uint8(0)), Meta: metaAt(5)}))
	require.Nil(t, usage.trackInportUsage(&src.PortAddr{Node: "printf", Port: "args", Idx: new(uint8(3)), Meta: metaAt(7)}))

	err := checkArraySlotsUsage(usage, nil)
	requireError(t, err,
		"slot 1 of array inport `printf:args` is not connected",
		"Slots of an array port must be used in order, starting from `[0]` and without gaps.",
		"connect it: `... -> printf:args[1]`",
	)
	require.Equal(t, 7, err.Meta.Start.Line)

	usage = netNodesUsage{}
	require.Nil(t, usage.trackOutportUsage(&src.PortAddr{Node: "fan", Port: "data", Idx: new(uint8(2)), Meta: metaAt(9)}))
	err = checkArraySlotsUsage(usage, nil)
	requireError(t, err,
		"slot 0 of array outport `fan:data` is not connected",
		"Slots of an array port must be used in order, starting from `[0]` and without gaps.",
		"connect it: `fan:data[0] -> ...`",
	)
	require.Equal(t, 9, err.Meta.Start.Line)
}

func TestUnusedSelfPorts(t *testing.T) {
	iface := src.Interface{IO: src.IO{
		In:  map[string]src.Port{"data": {Meta: metaAt(2)}, "extra": {Meta: metaAt(3)}},
		Out: map[string]src.Port{"err": {Meta: metaAt(4)}, "res": {Meta: metaAt(5)}},
	}}
	usage := map[string]netNodeUsage{"in": newNetNodeUsage(), "out": newNetNodeUsage()}
	usage["in"].Out["data"] = nil

	err := checkSelfInportsUsage(&iface, usage)
	requireError(t, err,
		"inport `:extra` is not used",
		"Every inport of a component must be used in its network.",
		"send it somewhere: `:extra -> ...`",
	)
	require.Equal(t, 3, err.Meta.Start.Line)

	usage["out"].In["res"] = nil
	err = checkSelfOutportsUsage(&iface, false, usage)
	requireError(t, err,
		"outport `:err` is not connected",
		"Neva doesn't allow dropping errors: every `:err` outport must be handled.",
		"connect it: `... -> :err`",
		"add `?` to a node to pass its error to this `:err`",
	)
	require.Equal(t, 4, err.Meta.Start.Line)

	require.Nil(t, checkSelfOutportsUsage(&iface, true, usage))

	delete(usage["out"].In, "res")
	err = checkSelfOutportsUsage(&iface, true, usage)
	requireError(t, err,
		"outport `:res` is not connected",
		"Every outport of a component must receive messages from its network.",
		"connect it: `... -> :res`",
	)
	require.Equal(t, 5, err.Meta.Start.Line)
}

func TestNodePortsUsage(t *testing.T) {
	nodeIface := foundInterface{iface: src.Interface{IO: src.IO{
		In:  map[string]src.Port{"data": {}},
		Out: map[string]src.Port{"err": {}, "res": {}},
	}}}
	nodes := map[string]src.Node{"println": {Meta: metaAt(6)}}
	nodesIfaces := map[string]foundInterface{"println": nodeIface}
	withErr := src.Interface{IO: src.IO{Out: map[string]src.Port{"err": {}}}}
	withoutErr := src.Interface{}

	var analyzer Analyzer
	usage := map[string]netNodeUsage{}
	err := analyzer.checkNodesPortsUsage(&withErr, nodesIfaces, usage, nodes, nil)
	requireError(t, err,
		"node `println` is not connected",
		"Every node must be used in the network.",
		"connect its ports: `... -> println`",
		"remove the node",
	)
	require.Equal(t, 6, err.Meta.Start.Line)

	usage["println"] = newNetNodeUsage()
	err = analyzer.checkNodesPortsUsage(&withErr, nodesIfaces, usage, nodes, nil)
	requireError(t, err,
		"inport `println:data` is not connected",
		"Every inport of a node must receive messages from a sender.",
		"connect it: `... -> println:data`",
	)

	usage["println"].In["data"] = nil
	err = analyzer.checkNodesPortsUsage(&withErr, nodesIfaces, usage, nodes, nil)
	requireError(t, err,
		"outport `println:err` is not connected",
		"Neva doesn't allow dropping errors: every `:err` outport must be handled.",
		"connect it: `println:err -> ...`",
		"add `?` to the node to pass the error to the parent's `:err`",
	)

	// The parent has no `:err`, so `?` is not a fix.
	err = analyzer.checkNodesPortsUsage(&withoutErr, nodesIfaces, usage, nodes, nil)
	require.Equal(t, []string{"connect it: `println:err -> ...`"}, err.Help)

	nodes["println"] = src.Node{Meta: metaAt(6), ErrGuard: true}
	err = analyzer.checkNodesPortsUsage(&withErr, nodesIfaces, usage, nodes, nil)
	requireError(t, err,
		"no outport of node `println` is connected",
		"At least one outport of every node must be connected, otherwise its result is dropped.",
		"connect an outport: `println:res -> ...`",
	)
}

func TestIndexErrors(t *testing.T) {
	addr := src.PortAddr{Node: "println", Port: "data", Idx: new(uint8(0)), Meta: metaAt(4)}
	err := nonArrayPortIndexError(&addr)
	requireError(t, err,
		"port `println:data` is not an array port and can't be indexed",
		"Only array ports have slots, so only they can be written with an index like `[0]`.",
		"remove the index: `println:data`",
	)
	require.Equal(t, 4, err.Meta.Start.Line)

	addr.Idx = nil
	requireError(t, missingSlotIndexError(&addr, false),
		"array inport `println:data` is used without a slot",
		"An array port has several slots, so every use of it must name one, like `[0]`.",
		"write the slot: `println:data[0]`",
	)
	requireError(t, missingSlotIndexError(&addr, true),
		"array outport `println:data` is used without a slot",
		"An array port has several slots, so every use of it must name one, like `[0]`.",
		"write the slot: `println:data[0]`",
	)
}

func TestConstWithoutTriggerError(t *testing.T) {
	text := "hi"
	literal := src.ConnectionSender{Const: &src.Const{Value: src.ConstValue{
		Message: &src.MsgLiteral{Str: &text},
	}}}
	requireError(t, constWithoutTriggerError(&literal),
		"constant `'hi'` is not triggered by a sender",
		"A constant sends its message endlessly unless a sender triggers it, so it must be chained after a sender.",
		"trigger it with a signal: `:start -> 'hi' -> ...`",
	)

	ref := src.ConnectionSender{Const: &src.Const{Value: src.ConstValue{
		Ref: &core.EntityRef{Name: "greeting"},
	}}}
	require.Equal(t, "constant `$greeting` is not triggered by a sender", constWithoutTriggerError(&ref).Message)
}

func TestSelfPortDirectionErrors(t *testing.T) {
	a := Analyzer{}

	_, _, _, err := a.getPortSenderType( //nolint:dogsled // only the error is under test
		src.PortAddr{Node: "out", Port: "stop"}, src.Scope{}, src.Interface{}, nil, nil,
	)
	requireError(t, err,
		"outport `:stop` can't be a sender",
		"A component receives messages through its inports and sends them through its outports, "+
			"so inside its network an outport can only be a receiver.",
		"send to it instead: `... -> :stop`",
	)

	_, _, _, err = a.getReceiverPortType( //nolint:dogsled // only the error is under test
		src.PortAddr{Node: "in", Port: "start"}, src.Interface{}, nil, nil, src.Scope{},
	)
	requireError(t, err,
		"inport `:start` can't be a receiver",
		"A component receives messages through its inports and sends them through its outports, "+
			"so inside its network an inport can only be a sender.",
		"send from it instead: `:start -> ...`",
	)
}
