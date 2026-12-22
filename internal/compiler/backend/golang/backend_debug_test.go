package golang

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nevalang/neva/internal/compiler/ir"
	"github.com/stretchr/testify/require"
)

func minimalIRProgram() *ir.Program {
	return &ir.Program{
		Connections: map[ir.PortAddr]ir.PortAddr{
			{Path: "in", Port: "start"}: {Path: "out", Port: "stop"},
		},
	}
}

func TestEmitExecutable_ZeroOverheadWhenDebugDisabled(t *testing.T) {
	t.Parallel()

	dst := t.TempDir()
	backend := NewBackend("", DebugOptions{})
	require.NoError(t, backend.EmitExecutable(dst, minimalIRProgram(), false))

	mainGo, err := os.ReadFile(filepath.Join(dst, "main.go"))
	require.NoError(t, err)
	src := string(mainGo)

	require.Contains(t, src, "runtime.Run(context.Background(), rprog, funcs.NewRegistry())")
	require.NotContains(t, src, "DebugMonitor")
	require.NotContains(t, src, "RunWithDebug")
	require.NotContains(t, src, "DebugValidation")

	_, err = os.Stat(filepath.Join(dst, "runtime", "debug_validation.go"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestEmitExecutable_EmitsRequestedDebugChecks(t *testing.T) {
	t.Parallel()

	dst := t.TempDir()
	backend := NewBackend("", DebugOptions{
		Validation:   true,
		Immutability: true,
		Protocol:     true,
		Leaks:        true,
		Deadlock:     true,
	})
	require.NoError(t, backend.EmitExecutable(dst, minimalIRProgram(), false))

	mainGo, err := os.ReadFile(filepath.Join(dst, "main.go"))
	require.NoError(t, err)
	src := string(mainGo)

	require.Contains(t, src, "runtime.NewDebugMonitor(runtime.DebugConfig{")
	require.Contains(t, src, "Immutability: true,")
	require.Contains(t, src, "Protocol:     true,")
	require.Contains(t, src, "Leaks:        true,")
	require.Contains(t, src, "Deadlock:     true,")
	require.Contains(t, src, "debugMonitor.WrapInterceptor(interceptor)")
	require.Contains(t, src, "runtime.DebugValidation(rprog)")
	require.Contains(t, src, "runtime.RunWithDebug(context.Background(), rprog, funcs.NewRegistry(), debugMonitor)")

	_, err = os.Stat(filepath.Join(dst, "runtime", "debug_validation.go"))
	require.NoError(t, err)
}
