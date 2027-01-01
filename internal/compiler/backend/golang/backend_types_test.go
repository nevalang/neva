package golang

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nevalang/neva/internal/compiler/ir"
	"github.com/stretchr/testify/require"
)

// TestEmitExecutableDebugPortTypesZeroOverheadWhenDisabled verifies that a normal
// Go backend build (NevaDebug.PortTypes == false) omits all port type validation
// calls and descriptor decoding from generated main.go, keeping production builds
// free of NEVADEBUG overhead.
func TestEmitExecutableDebugPortTypesZeroOverheadWhenDisabled(t *testing.T) {
	t.Parallel()

	prog := &ir.Program{
		Connections: map[ir.PortAddr]ir.PortAddr{
			{Path: "in", Port: "start"}:   {Path: "op/in", Port: "data"},
			{Path: "op/out", Port: "res"}: {Path: "out", Port: "stop"},
		},
		Funcs: []ir.FuncCall{
			{
				Ref: "del",
				IO: ir.FuncIO{
					In:  []ir.PortAddr{{Path: "op/in", Port: "data"}},
					Out: []ir.PortAddr{{Path: "op/out", Port: "res"}},
				},
			},
		},
	}

	dst := t.TempDir()
	err := NewBackend("", NevaDebug{}).EmitExecutable(dst, prog, false)
	require.NoError(t, err)

	mainGo, err := os.ReadFile(filepath.Join(dst, "main.go"))
	require.NoError(t, err)
	content := string(mainGo)
	require.NotContains(t, content, "EnablePortTypeValidation")
	require.NotContains(t, content, "MustDecodeReflectType")
}

// TestEmitExecutableDebugPortTypesDeduplicatesPortTypes verifies that when
// NevaDebug.PortTypes is enabled, identical ReflectType descriptors shared by
// multiple outports are emitted once into a single local variable and reused
// in the EnablePortTypeValidation map, preventing generated-code bloat.
func TestEmitExecutableDebugPortTypesDeduplicatesPortTypes(t *testing.T) {
	t.Parallel()

	intTypeMsg := &ir.Message{
		Type: ir.MsgTypeList,
		List: []ir.Message{
			{Type: ir.MsgTypeUnion, Union: ir.UnionMessage{Tag: "Int"}},
		},
	}

	prog := &ir.Program{
		Connections: map[ir.PortAddr]ir.PortAddr{
			{Path: "in", Port: "start"}:    {Path: "op/in", Port: "data"},
			{Path: "op/out", Port: "res"}:  {Path: "out", Port: "stop"},
			{Path: "op/out", Port: "res2"}: {Path: "out", Port: "stop"},
		},
		Funcs: []ir.FuncCall{
			{
				Ref: "test_op",
				IO: ir.FuncIO{
					In: []ir.PortAddr{{Path: "op/in", Port: "data"}},
					Out: []ir.PortAddr{
						{Path: "op/out", Port: "res"},
						{Path: "op/out", Port: "res2"},
					},
				},
			},
		},
		PortTypes: map[ir.PortAddr]*ir.Message{
			{Path: "op/out", Port: "res"}:  intTypeMsg,
			{Path: "op/out", Port: "res2"}: intTypeMsg,
		},
	}

	dst := t.TempDir()
	err := NewBackend("", NevaDebug{PortTypes: true}).EmitExecutable(dst, prog, false)
	require.NoError(t, err)

	mainGo, err := os.ReadFile(filepath.Join(dst, "main.go"))
	require.NoError(t, err)
	content := string(mainGo)
	require.Contains(t, content, "portType0 := runtime.MustDecodeReflectType(")
	require.NotContains(t, content, "portType1 :=")
	require.Contains(t, content, "runtime.EnablePortTypeValidation(rprog, map[runtime.PortAddr]messages.ReflectType{")
	require.Contains(t, content, `{Path: "op/out", Port: "res"}: portType0,`)
	require.Contains(t, content, `{Path: "op/out", Port: "res2"}: portType0,`)
}
