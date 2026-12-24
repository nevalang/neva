package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func TestBuildWithPGO(t *testing.T) {
	dir := t.TempDir()

	e2e.Run(t, []string{"new", "."}, e2e.WithDir(dir))

	// Generate a valid Go CPU profile in the working directory so Go's -pgo parser accepts it.
	profilePath := filepath.Join(dir, "cpu.pprof")
	profileFile, err := os.Create(profilePath)
	require.NoError(t, err)
	require.NoError(t, pprof.StartCPUProfile(profileFile))
	sum := 0
	for i := range 200000 {
		sum += i * i
	}
	_ = sum
	pprof.StopCPUProfile()
	require.NoError(t, profileFile.Close())

	binName := "output"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}

	// Build with relative --pgo path (must resolve to abs path before invoking go build in temp dir).
	outDir := filepath.Join(dir, "out_pgo")
	require.NoError(t, os.MkdirAll(outDir, 0o750))
	e2e.Run(t, []string{"build", "--pgo=cpu.pprof", "--output=" + outDir, "src"}, e2e.WithDir(dir))

	// #nosec G204 -- path is constructed within t.TempDir
	runCmd := exec.CommandContext(t.Context(), filepath.Join(outDir, binName))
	runOut, err := runCmd.CombinedOutput()
	require.NoError(t, err, string(runOut))
	require.Equal(t, "Hello, World!\n", string(runOut))

	// Build with --pgo=off succeeds as well.
	offDir := filepath.Join(dir, "out_off")
	require.NoError(t, os.MkdirAll(offDir, 0o750))
	e2e.Run(t, []string{"build", "--pgo=off", "--output=" + offDir, "src"}, e2e.WithDir(dir))

	// #nosec G204 -- path is constructed within t.TempDir
	offCmd := exec.CommandContext(t.Context(), filepath.Join(offDir, binName))
	offOut, err := offCmd.CombinedOutput()
	require.NoError(t, err, string(offOut))
	require.Equal(t, "Hello, World!\n", string(offOut))

	// Missing profile fails cleanly with a helpful error.
	_, stderr := e2e.Run(t, []string{"build", "--pgo=missing.pprof", "src"}, e2e.WithDir(dir), e2e.WithCode(1))
	require.Contains(t, stderr, "missing.pprof")

	// Non-Go targets fail cleanly.
	_, stderr = e2e.Run(t, []string{"build", "--target=ir", "--pgo=cpu.pprof", "src"}, e2e.WithDir(dir), e2e.WithCode(1))
	require.Contains(t, stderr, "native or wasm")

	_, stderr = e2e.Run(t, []string{"build", "--target=go", "--pgo=cpu.pprof", "src"}, e2e.WithDir(dir), e2e.WithCode(1))
	require.Contains(t, stderr, "pass -pgo directly to go build")
}
