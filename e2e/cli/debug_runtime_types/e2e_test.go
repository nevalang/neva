package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// TestDebugRuntimeTypes verifies end-to-end CLI behavior for NEVADEBUG=port_types=1.
// It checks three invariants on a fresh `neva new` project:
//  1. Normal builds (NEVADEBUG unset) emit neither EnablePortTypeValidation nor
//     port type descriptors, ensuring zero overhead when disabled.
//  2. `neva run` works with both `graph_wiring=1` and `port_types=1` enabled together.
//  3. `neva build --target=go` with `port_types=1` emits the runtime type-check
//     wiring, and the resulting Go module compiles and runs cleanly.
func TestDebugRuntimeTypes(t *testing.T) {
	_ = os.RemoveAll("gen")
	_ = os.RemoveAll("gen_normal")
	_ = os.RemoveAll("src")
	_ = os.Remove("neva.yml")
	_ = os.Remove("neva.yaml")

	t.Cleanup(func() {
		_ = os.RemoveAll("gen")
		_ = os.RemoveAll("gen_normal")
		_ = os.RemoveAll("src")
		_ = os.Remove("neva.yml")
		_ = os.Remove("neva.yaml")
	})

	e2e.Run(t, []string{"new", "."})

	// Normal build without NEVADEBUG=port_types=1 must not emit port type validation.
	t.Setenv("NEVADEBUG", "")
	e2e.Run(t, []string{"build", "--target=go", "--output=gen_normal", "src"})
	normalMain, err := os.ReadFile(filepath.Join("gen_normal", "main.go"))
	require.NoError(t, err)
	require.NotContains(t, string(normalMain), "EnablePortTypeValidation")
	require.NotContains(t, string(normalMain), "MustDecodeReflectType")

	// Running with both graph_wiring=1 and port_types=1 must succeed cleanly.
	t.Setenv("NEVADEBUG", "graph_wiring=1,port_types=1")
	out, _ := e2e.Run(t, []string{"run", "src"})
	require.Equal(t, "Hello, World!\n", out)

	// Build Go output with port_types=1 and verify the generated module compiles and runs.
	t.Setenv("NEVADEBUG", "port_types=1")
	e2e.Run(t, []string{"build", "--target=go", "--output=gen", "src"})

	debugMain, err := os.ReadFile(filepath.Join("gen", "main.go"))
	require.NoError(t, err)
	require.Contains(t, string(debugMain), "runtime.EnablePortTypeValidation(")
	require.Contains(t, string(debugMain), "runtime.MustDecodeReflectType(")

	//nolint:noctx // e2e test invokes go build on generated module.
	buildCmd := exec.Command("go", "build", "-o", "app", ".")
	buildCmd.Dir = "gen"
	buildOut, err := buildCmd.CombinedOutput()
	require.NoError(t, err, string(buildOut))

	binaryPath := filepath.Join("gen", "app")
	if runtime.GOOS == "windows" {
		binaryPath += ".exe"
	}

	//nolint:noctx // e2e test executes compiled binary.
	runCmd := exec.Command(binaryPath)
	runOut, err := runCmd.CombinedOutput()
	require.NoError(t, err, string(runOut))
	require.Equal(t, "Hello, World!\n", string(runOut))
}
