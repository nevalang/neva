package analyzer

import (
	"fmt"
	"strings"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

type netNodesUsage map[string]netNodeUsage

func newNetNodeUsage() netNodeUsage {
	return netNodeUsage{
		In:       portsUsage{},
		Out:      portsUsage{},
		inSlots:  map[string]map[uint8]core.Meta{},
		outSlots: map[string]map[uint8]core.Meta{},
	}
}

// trackInportUsage marks the port as used by a receiver side of the network.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (n netNodesUsage) trackInportUsage(addr src.PortAddr) *compiler.Error {
	if _, ok := n[addr.Node]; !ok {
		n[addr.Node] = newNetNodeUsage()
	}
	return n[addr.Node].trackInportUsage(addr)
}

// trackOutportUsage marks the port as used by a sender side of the network.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (n netNodesUsage) trackOutportUsage(addr src.PortAddr) *compiler.Error {
	if _, ok := n[addr.Node]; !ok {
		n[addr.Node] = newNetNodeUsage()
	}
	return n[addr.Node].trackOutportUsage(addr)
}

// netNodeUsage records which ports of a node are used in a network.
// inSlots and outSlots remember where each array-port slot is used,
// so that errors about the port can point at the connection that uses it.
type netNodeUsage struct {
	In, Out           portsUsage
	inSlots, outSlots map[string]map[uint8]core.Meta
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (n netNodeUsage) trackOutportUsage(addr src.PortAddr) *compiler.Error {
	if err := n.Out.trackSlotUsage(addr, true); err != nil {
		return err
	}
	rememberSlot(n.outSlots, addr)
	return nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (n netNodeUsage) trackInportUsage(addr src.PortAddr) *compiler.Error {
	if err := n.In.trackSlotUsage(addr, false); err != nil {
		return err
	}
	rememberSlot(n.inSlots, addr)
	return nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func rememberSlot(slots map[string]map[uint8]core.Meta, addr src.PortAddr) {
	if addr.Idx == nil || src.IsArrayBypassIdx(addr.Idx) {
		return
	}
	if slots[addr.Port] == nil {
		slots[addr.Port] = map[uint8]core.Meta{}
	}
	slots[addr.Port][*addr.Idx] = addr.Meta
}

// portsUsage maps port name to slots used, slots map is nil for single ports
type portsUsage map[string]map[uint8]struct{}

// trackSlotUsage marks the port slot as used. asSender tells whether the address
// is on the sender side of a connection, which only affects error wording.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (p portsUsage) trackSlotUsage(addr src.PortAddr, asSender bool) *compiler.Error {
	isArrayBypass := src.IsArrayBypassIdx(addr.Idx)
	if _, ok := p[addr.Port]; !ok {
		if addr.Idx != nil && !isArrayBypass {
			p[addr.Port] = map[uint8]struct{}{
				*addr.Idx: {},
			}
		} else {
			p[addr.Port] = nil
		}
		return nil
	}

	if isArrayBypass {
		if p[addr.Port] != nil {
			return mixedBypassError(addr, asSender)
		}
		// Array-bypass consumes the whole port, so any additional usage is a duplicate.
		return portUsedTwiceError(addr, asSender)
	}

	if addr.Idx == nil {
		return portUsedTwiceError(addr, asSender)
	}

	if p[addr.Port] == nil {
		return mixedBypassError(addr, asSender)
	}

	if _, ok := p[addr.Port][*addr.Idx]; ok {
		return portUsedTwiceError(addr, asSender)
	}

	p[addr.Port][*addr.Idx] = struct{}{}

	return nil
}

// portAddrText renders a port address the way users write it:
// `:start` for ports of the component itself and `node:port[0]` for others.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func portAddrText(addr src.PortAddr) string {
	text := addr.String()
	if addr.Node == "in" || addr.Node == "out" {
		return strings.TrimPrefix(text, addr.Node)
	}
	return text
}

// describePort names the kind of the port and quotes its address,
// e.g. "outport `println:err`". Inside a network the inports of the component
// itself are senders and its outports are receivers, but users know them
// as inports and outports of the component.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func describePort(addr src.PortAddr, asSender bool) string {
	kind := "inport"
	if addr.Node == "out" || (addr.Node != "in" && asSender) {
		kind = "outport"
	}
	return fmt.Sprintf("%s %#q", kind, portAddrText(addr))
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func portUsedTwiceError(addr src.PortAddr, asSender bool) *compiler.Error {
	text := portAddrText(addr)
	help := fmt.Sprintf("receive from several senders in one connection: `[a, b] -> %s`", text)
	if asSender {
		help = fmt.Sprintf("send to several receivers in one connection: `%s -> [a, b]`", text)
	}
	return &compiler.Error{
		Meta:    &addr.Meta,
		Message: describePort(addr, asSender) + " is used twice",
		Note:    "Every port can be used only once in a network.",
		Help:    []string{help},
	}
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func mixedBypassError(addr src.PortAddr, asSender bool) *compiler.Error {
	withoutIdx := addr
	withoutIdx.Idx = nil
	return &compiler.Error{
		Meta:    &addr.Meta,
		Message: "array " + describePort(withoutIdx, asSender) + " is used both with `[*]` and with a slot index",
		Note:    "Array-bypass `[*]` takes all slots of an array port, so the same port can't also be used by slot.",
		Help: []string{
			"use only `[*]` for this port",
			"use only slot indexes for this port",
		},
	}
}
