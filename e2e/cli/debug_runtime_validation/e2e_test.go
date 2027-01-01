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

func TestDebugRuntimeValidation(t *testing.T) {
	_ = os.RemoveAll("gen")
	_ = os.RemoveAll("src")
	_ = os.Remove("neva.yml")
	_ = os.Remove("neva.yaml")

	t.Cleanup(func() {
		_ = os.RemoveAll("gen")
		_ = os.RemoveAll("src")
		_ = os.Remove("neva.yml")
		_ = os.Remove("neva.yaml")
	})

	e2e.Run(t, []string{"new", "."})

	// An unknown setting in NEVADEBUG must fail the build instead of silently skipping validation.
	t.Setenv("NEVADEBUG", "unknown=1")
	_, stderr := e2e.Run(t, []string{"run", "src"}, e2e.WithCode(1))
	require.Contains(t, stderr, `NEVADEBUG: unknown setting "unknown"`)

	// The CLI no longer accepts the old flag; the environment variable replaces it.
	e2e.Run(t, []string{"run", "--debug-runtime-validation", "src"}, e2e.WithCode(1))

	t.Setenv("NEVADEBUG", "graph_wiring=1")

	// Ensure debug validation doesn't interfere with running the program.
	out, _ := e2e.Run(t, []string{"run", "src"})
	require.Equal(t, "Hello, World!\n", out)

	// Build Go output with debug validation enabled so runtime sources are emitted.
	e2e.Run(t, []string{"build", "--target=go", "--output=gen", "src"})

	// Verify the generated runtime includes the debug validation helper.
	debugPath := filepath.Join("gen", "runtime", "debug_validation.go")
	debugBytes, err := os.ReadFile(debugPath)
	require.NoError(t, err)
	require.Contains(t, string(debugBytes), "func DebugValidation")

	// Keep the generated module on the same Go language version as the repository.
	generatedMod, err := os.ReadFile(filepath.Join("gen", "go.mod"))
	require.NoError(t, err)
	require.Contains(t, string(generatedMod), "\ngo 1.27")

	// Build the generated Go module to ensure the code compiles.
	//nolint:noctx // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	buildCmd := exec.Command("go", "build", "-o", "app", ".")
	buildCmd.Dir = "gen"
	buildOut, err := buildCmd.CombinedOutput()
	require.NoError(t, err, string(buildOut))

	// Execute the built binary and assert the hello world output.
	binaryPath := filepath.Join("gen", "app")
	if runtime.GOOS == "windows" {
		binaryPath += ".exe"
	}

	//nolint:noctx // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	runCmd := exec.Command(binaryPath)
	runOut, err := runCmd.CombinedOutput()
	require.NoError(t, err, string(runOut))
	require.Equal(t, "Hello, World!\n", string(runOut))
}
