package ir

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCollapseTrivialNodes_FanOutChain(t *testing.T) {
	t.Parallel()

	// in:start -> fo1[0: x, 1: fo2]
	// fo2 -> [0: y, 1: z]
	prog := &Program{
		Funcs: []FuncCall{
			{
				Ref: "fan_out",
				IO: FuncIO{
					In: []PortAddr{{Path: "fo1/in", Port: "data"}},
					Out: []PortAddr{
						{Path: "fo1/out", Port: "data", Idx: 0, IsArray: true},
						{Path: "fo1/out", Port: "data", Idx: 1, IsArray: true},
					},
				},
			},
			{
				Ref: "fan_out",
				IO: FuncIO{
					In: []PortAddr{{Path: "fo2/in", Port: "data"}},
					Out: []PortAddr{
						{Path: "fo2/out", Port: "data", Idx: 0, IsArray: true},
						{Path: "fo2/out", Port: "data", Idx: 1, IsArray: true},
					},
				},
			},
		},
		Connections: map[PortAddr]PortAddr{
			{Path: "in", Port: "start"}:                           {Path: "fo1/in", Port: "data"},
			{Path: "fo1/out", Port: "data", Idx: 0, IsArray: true}: {Path: "x/in", Port: "data"},
			{Path: "fo1/out", Port: "data", Idx: 1, IsArray: true}: {Path: "fo2/in", Port: "data"},
			{Path: "fo2/out", Port: "data", Idx: 0, IsArray: true}: {Path: "y/in", Port: "data"},
			{Path: "fo2/out", Port: "data", Idx: 1, IsArray: true}: {Path: "z/in", Port: "data"},
		},
	}

	CollapseTrivialNodes(prog)

	require.Len(t, prog.Funcs, 1)
	require.Equal(t, "fan_out", prog.Funcs[0].Ref)
	require.Equal(t, []PortAddr{
		{Path: "fo1/out", Port: "data", Idx: 0, IsArray: true},
		{Path: "fo1/out", Port: "data", Idx: 1, IsArray: true},
		{Path: "fo1/out", Port: "data", Idx: 2, IsArray: true},
	}, prog.Funcs[0].IO.Out)

	require.Equal(t, map[PortAddr]PortAddr{
		{Path: "in", Port: "start"}:                           {Path: "fo1/in", Port: "data"},
		{Path: "fo1/out", Port: "data", Idx: 0, IsArray: true}: {Path: "x/in", Port: "data"},
		{Path: "fo1/out", Port: "data", Idx: 1, IsArray: true}: {Path: "y/in", Port: "data"},
		{Path: "fo1/out", Port: "data", Idx: 2, IsArray: true}: {Path: "z/in", Port: "data"},
	}, prog.Connections)
}

func TestCollapseTrivialNodes_FanInChain(t *testing.T) {
	t.Parallel()

	// [a, b] -> fi1 -> fi2[0], c -> fi2[1] -> out:stop
	prog := &Program{
		Funcs: []FuncCall{
			{
				Ref: "fan_in",
				IO: FuncIO{
					In: []PortAddr{
						{Path: "fi1/in", Port: "data", Idx: 0, IsArray: true},
						{Path: "fi1/in", Port: "data", Idx: 1, IsArray: true},
					},
					Out: []PortAddr{{Path: "fi1/out", Port: "res"}},
				},
			},
			{
				Ref: "fan_in",
				IO: FuncIO{
					In: []PortAddr{
						{Path: "fi2/in", Port: "data", Idx: 0, IsArray: true},
						{Path: "fi2/in", Port: "data", Idx: 1, IsArray: true},
					},
					Out: []PortAddr{{Path: "fi2/out", Port: "res"}},
				},
			},
		},
		Connections: map[PortAddr]PortAddr{
			{Path: "a/out", Port: "res"}:   {Path: "fi1/in", Port: "data", Idx: 0, IsArray: true},
			{Path: "b/out", Port: "res"}:   {Path: "fi1/in", Port: "data", Idx: 1, IsArray: true},
			{Path: "fi1/out", Port: "res"}: {Path: "fi2/in", Port: "data", Idx: 0, IsArray: true},
			{Path: "c/out", Port: "res"}:   {Path: "fi2/in", Port: "data", Idx: 1, IsArray: true},
			{Path: "fi2/out", Port: "res"}: {Path: "out", Port: "stop"},
		},
	}

	CollapseTrivialNodes(prog)

	require.Len(t, prog.Funcs, 1)
	require.Equal(t, "fan_in", prog.Funcs[0].Ref)
	require.Equal(t, []PortAddr{
		{Path: "fi2/in", Port: "data", Idx: 0, IsArray: true},
		{Path: "fi2/in", Port: "data", Idx: 1, IsArray: true},
		{Path: "fi2/in", Port: "data", Idx: 2, IsArray: true},
	}, prog.Funcs[0].IO.In)

	require.Equal(t, map[PortAddr]PortAddr{
		{Path: "a/out", Port: "res"}:   {Path: "fi2/in", Port: "data", Idx: 0, IsArray: true},
		{Path: "b/out", Port: "res"}:   {Path: "fi2/in", Port: "data", Idx: 1, IsArray: true},
		{Path: "c/out", Port: "res"}:   {Path: "fi2/in", Port: "data", Idx: 2, IsArray: true},
		{Path: "fi2/out", Port: "res"}: {Path: "out", Port: "stop"},
	}, prog.Connections)
}

func TestCollapseTrivialNodes_FanOutToDelCollapsesCompletely(t *testing.T) {
	t.Parallel()

	// in:start -> fo -> [0: out:stop, 1: del]
	// Pruning del leaves 1 output, which then collapses fo completely into in:start -> out:stop.
	prog := &Program{
		Funcs: []FuncCall{
			{
				Ref: "fan_out",
				IO: FuncIO{
					In: []PortAddr{{Path: "fo/in", Port: "data"}},
					Out: []PortAddr{
						{Path: "fo/out", Port: "data", Idx: 0, IsArray: true},
						{Path: "fo/out", Port: "data", Idx: 1, IsArray: true},
					},
				},
			},
			{
				Ref: "del",
				IO: FuncIO{
					In: []PortAddr{{Path: "d/in", Port: "data"}},
				},
			},
		},
		Connections: map[PortAddr]PortAddr{
			{Path: "in", Port: "start"}:                          {Path: "fo/in", Port: "data"},
			{Path: "fo/out", Port: "data", Idx: 0, IsArray: true}: {Path: "out", Port: "stop"},
			{Path: "fo/out", Port: "data", Idx: 1, IsArray: true}: {Path: "d/in", Port: "data"},
		},
	}

	CollapseTrivialNodes(prog)

	require.Empty(t, prog.Funcs)
	require.Equal(t, map[PortAddr]PortAddr{
		{Path: "in", Port: "start"}: {Path: "out", Port: "stop"},
	}, prog.Connections)
}

func TestCollapseTrivialNodes_FanOutAllDelBecomesSingleDel(t *testing.T) {
	t.Parallel()

	prog := &Program{
		Funcs: []FuncCall{
			{
				Ref: "fan_out",
				IO: FuncIO{
					In: []PortAddr{{Path: "fo/in", Port: "data"}},
					Out: []PortAddr{
						{Path: "fo/out", Port: "data", Idx: 0, IsArray: true},
						{Path: "fo/out", Port: "data", Idx: 1, IsArray: true},
					},
				},
			},
			{
				Ref: "del",
				IO:  FuncIO{In: []PortAddr{{Path: "d1/in", Port: "data"}}},
			},
			{
				Ref: "del",
				IO:  FuncIO{In: []PortAddr{{Path: "d2/in", Port: "data"}}},
			},
		},
		Connections: map[PortAddr]PortAddr{
			{Path: "in", Port: "start"}:                          {Path: "fo/in", Port: "data"},
			{Path: "fo/out", Port: "data", Idx: 0, IsArray: true}: {Path: "d1/in", Port: "data"},
			{Path: "fo/out", Port: "data", Idx: 1, IsArray: true}: {Path: "d2/in", Port: "data"},
		},
	}

	CollapseTrivialNodes(prog)

	require.Len(t, prog.Funcs, 1)
	require.Equal(t, "del", prog.Funcs[0].Ref)
	require.Equal(t, []PortAddr{{Path: "fo/in", Port: "data"}}, prog.Funcs[0].IO.In)
	require.Empty(t, prog.Funcs[0].IO.Out)
	require.Equal(t, map[PortAddr]PortAddr{
		{Path: "in", Port: "start"}: {Path: "fo/in", Port: "data"},
	}, prog.Connections)
}

func TestCollapseTrivialNodes_SharedDelKept(t *testing.T) {
	t.Parallel()

	// Both fo[1] and other/out:res target the same del node.
	// Pruning fo[1] must keep the del node alive for other/out:res.
	prog := &Program{
		Funcs: []FuncCall{
			{
				Ref: "fan_out",
				IO: FuncIO{
					In: []PortAddr{{Path: "fo/in", Port: "data"}},
					Out: []PortAddr{
						{Path: "fo/out", Port: "data", Idx: 0, IsArray: true},
						{Path: "fo/out", Port: "data", Idx: 1, IsArray: true},
					},
				},
			},
			{
				Ref: "del",
				IO:  FuncIO{In: []PortAddr{{Path: "__del__/in", Port: "data"}}},
			},
		},
		Connections: map[PortAddr]PortAddr{
			{Path: "in", Port: "start"}:                          {Path: "fo/in", Port: "data"},
			{Path: "fo/out", Port: "data", Idx: 0, IsArray: true}: {Path: "out", Port: "stop"},
			{Path: "fo/out", Port: "data", Idx: 1, IsArray: true}: {Path: "__del__/in", Port: "data"},
			{Path: "other/out", Port: "res"}:                     {Path: "__del__/in", Port: "data"},
		},
	}

	CollapseTrivialNodes(prog)

	require.Len(t, prog.Funcs, 1)
	require.Equal(t, "del", prog.Funcs[0].Ref)
	require.Equal(t, map[PortAddr]PortAddr{
		{Path: "in", Port: "start"}:      {Path: "out", Port: "stop"},
		{Path: "other/out", Port: "res"}: {Path: "__del__/in", Port: "data"},
	}, prog.Connections)
}

func TestCollapseTrivialNodes_SingleSlotFanIn(t *testing.T) {
	t.Parallel()

	prog := &Program{
		Funcs: []FuncCall{
			{
				Ref: "fan_in",
				IO: FuncIO{
					In:  []PortAddr{{Path: "fi/in", Port: "data", Idx: 0, IsArray: true}},
					Out: []PortAddr{{Path: "fi/out", Port: "res"}},
				},
			},
		},
		Connections: map[PortAddr]PortAddr{
			{Path: "in", Port: "start"}:   {Path: "fi/in", Port: "data", Idx: 0, IsArray: true},
			{Path: "fi/out", Port: "res"}: {Path: "out", Port: "stop"},
		},
	}

	CollapseTrivialNodes(prog)

	require.Empty(t, prog.Funcs)
	require.Equal(t, map[PortAddr]PortAddr{
		{Path: "in", Port: "start"}: {Path: "out", Port: "stop"},
	}, prog.Connections)
}

func TestCollapseTrivialNodes_RespectsMaxArrayPortSlots(t *testing.T) {
	t.Parallel()

	// fo1 has 200 slots (slot 0 -> fo2), fo2 has 100 slots -> 299 > 256: must not flatten.
	fo1Outs := make([]PortAddr, 200)
	conns := map[PortAddr]PortAddr{
		{Path: "in", Port: "start"}: {Path: "fo1/in", Port: "data"},
	}
	for i := range fo1Outs {
		addr := PortAddr{Path: "fo1/out", Port: "data", Idx: uint8(i), IsArray: true}
		fo1Outs[i] = addr
		if i == 0 {
			conns[addr] = PortAddr{Path: "fo2/in", Port: "data"}
		} else {
			conns[addr] = PortAddr{Path: "sink", Port: "in", Idx: uint8(i), IsArray: true}
		}
	}

	fo2Outs := make([]PortAddr, 100)
	for i := range fo2Outs {
		addr := PortAddr{Path: "fo2/out", Port: "data", Idx: uint8(i), IsArray: true}
		fo2Outs[i] = addr
		conns[addr] = PortAddr{Path: "sink2", Port: "in", Idx: uint8(i), IsArray: true}
	}

	prog := &Program{
		Funcs: []FuncCall{
			{Ref: "fan_out", IO: FuncIO{In: []PortAddr{{Path: "fo1/in", Port: "data"}}, Out: fo1Outs}},
			{Ref: "fan_out", IO: FuncIO{In: []PortAddr{{Path: "fo2/in", Port: "data"}}, Out: fo2Outs}},
		},
		Connections: conns,
	}

	CollapseTrivialNodes(prog)

	require.Len(t, prog.Funcs, 2)
}
