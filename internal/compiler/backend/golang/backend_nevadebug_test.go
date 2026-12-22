// File backend_nevadebug_test.go verifies that the Go backend emits NEVADEBUG
// runtime instrumentation only when explicitly enabled and produces zero debug
// overhead in default builds.

package golang

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nevalang/neva/internal/compiler/ir"
	"github.com/stretchr/testify/require"
)

// minimalIRProgram builds the smallest valid IR program (direct start -> stop
// connection) for verifying generated main.go wiring without unrelated nodes.
func minimalIRProgram() *ir.Program {
	return &ir.Program{
		Connections: map[ir.PortAddr]ir.PortAddr{
			{Path: "in", Port: "start"}: {Path: "out", Port: "stop"},
		},
	}
}

// TestEmitExecutable_ZeroOverheadWhenNevaDebugDisabled ensures default builds
// (zero NevaDebug) emit plain runtime.Run with no monitor, wrapper, or graph
// validation file.
func TestEmitExecutable_ZeroOverheadWhenNevaDebugDisabled(t *testing.T) {
	t.Parallel()

	dst := t.TempDir()
	backend := NewBackend("", NevaDebug{})
	require.NoError(t, backend.EmitExecutable(dst, minimalIRProgram(), false))

	mainGo, err := os.ReadFile(filepath.Join(dst, "main.go"))
	require.NoError(t, err)
	src := string(mainGo)

	require.Contains(t, src, "runtime.Run(context.Background(), rprog, funcs.NewRegistry())")
	require.NotContains(t, src, "NevaDebugMonitor")
	require.NotContains(t, src, "RunWithNevaDebug")
	require.NotContains(t, src, "DebugValidation")

	_, err = os.Stat(filepath.Join(dst, "runtime", "debug_validation.go"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

// TestEmitExecutable_EmitsRequestedNevaDebugChecks verifies that enabling
// graph_wiring, msg_immutability, and goroutine_leaks emits the corresponding
// monitor setup, interceptor wrapper, validation file, and RunWithNevaDebug call.
func TestEmitExecutable_EmitsRequestedNevaDebugChecks(t *testing.T) {
	t.Parallel()

	dst := t.TempDir()
	backend := NewBackend("", NevaDebug{
		GraphWiring:     true,
		MsgImmutability: true,
		GoroutineLeaks:  true,
	})
	require.NoError(t, backend.EmitExecutable(dst, minimalIRProgram(), false))

	mainGo, err := os.ReadFile(filepath.Join(dst, "main.go"))
	require.NoError(t, err)
	src := string(mainGo)

	require.Contains(t, src, "runtime.NewNevaDebugMonitor(runtime.NevaDebugConfig{")
	require.Contains(t, src, "MsgImmutability: true,")
	require.Contains(t, src, "GoroutineLeaks:  true,")
	require.Contains(t, src, "nevaDebug.WrapInterceptor(interceptor)")
	require.Contains(t, src, "runtime.DebugValidation(rprog)")
	require.Contains(t, src, "runtime.RunWithNevaDebug(context.Background(), rprog, funcs.NewRegistry(), nevaDebug)")

	_, err = os.Stat(filepath.Join(dst, "runtime", "debug_validation.go"))
	require.NoError(t, err)
}
