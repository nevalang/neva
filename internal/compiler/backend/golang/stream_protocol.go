// This file translates flattened stream boundaries into generated runtime slots.
// Array ports use dense runtime indexes even if their IR slots have holes.

package golang

import (
	"fmt"
	"slices"

	"github.com/nevalang/neva/internal/compiler/ir"
)

// buildStreamSlots lists the receive slots that carry a declared stream.
// The root stop port has a fixed runtime address, including in library exports.
func buildStreamSlots(prog *ir.Program, stop ir.PortAddr) []string {
	if len(prog.StreamPorts) == 0 {
		return nil
	}

	slots := make([]string, 0, len(prog.StreamPorts))
	for _, call := range prog.Funcs {
		counts := make(map[string]int)
		for _, port := range call.IO.In {
			index := counts[port.Port]
			counts[port.Port]++
			if _, marked := prog.StreamPorts[port]; marked {
				slots = append(slots, streamSlotExpression(port, index))
			}
		}
	}
	if _, marked := prog.StreamPorts[stop]; marked {
		slots = append(slots, streamSlotExpression(ir.PortAddr{Path: "out", Port: "stop"}, 0))
	}
	slices.Sort(slots)
	return slices.Compact(slots)
}

// streamSlotExpression renders a runtime.PortSlotAddr literal.
func streamSlotExpression(port ir.PortAddr, denseIndex int) string {
	addr := fmt.Sprintf("PortAddr: runtime.PortAddr{Path: %q, Port: %q}", port.Path, port.Port)
	if port.IsArray {
		return fmt.Sprintf("{%s, Index: new(uint8(%d))}", addr, denseIndex)
	}
	return "{" + addr + "}"
}
