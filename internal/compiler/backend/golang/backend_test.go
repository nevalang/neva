package golang

import (
	"encoding/json"
	"testing"

	"github.com/nevalang/neva/internal/compiler/ir"
	"github.com/stretchr/testify/require"
)

func TestEmitExecutablePreservesIR(t *testing.T) {
	t.Parallel()

	start := ir.PortAddr{Path: "in", Port: "start"}
	stop := ir.PortAddr{Path: "out", Port: "stop"}
	fanIn := ir.PortAddr{Path: "fan/in", Port: "data"}
	fanOut := ir.PortAddr{Path: "fan/out", Port: "data", IsArray: true}
	extraOut := ir.PortAddr{Path: "fan/out", Port: "data", IsArray: true, Idx: 1}
	delIn := ir.PortAddr{Path: "del/in", Port: "data"}
	program := &ir.Program{
		Funcs: []ir.FuncCall{
			{Ref: "fan_out", IO: ir.FuncIO{In: []ir.PortAddr{fanIn}, Out: []ir.PortAddr{fanOut, extraOut}}},
			{Ref: "del", IO: ir.FuncIO{In: []ir.PortAddr{delIn}}},
		},
		Connections: map[ir.PortAddr]ir.PortAddr{start: fanIn, fanOut: stop, extraOut: delIn},
	}
	before, err := json.Marshal(program)
	require.NoError(t, err)

	// Go emission collapses the fan-out and sink in its own graph.
	require.NoError(t, NewBackend("", NevaDebug{}).EmitExecutable(t.TempDir(), program, false))

	after, err := json.Marshal(program)
	require.NoError(t, err)
	require.Equal(t, before, after)
}
