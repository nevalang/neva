package golang

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReleaseBuildArgs(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{
		"build",
		"-trimpath",
		"-buildvcs=false",
		"-ldflags",
		"-s -w",
		"-o",
		"/tmp/out",
		".",
	}, ReleaseBuildArgs("/tmp/out", ".", BuildOptions{}))

	require.Equal(t, []string{
		"build",
		"-trimpath",
		"-buildvcs=false",
		"-ldflags",
		"-s -w",
		"-pgo=/tmp/cpu.pprof",
		"-o",
		"/tmp/out",
		".",
	}, ReleaseBuildArgs("/tmp/out", ".", BuildOptions{PGO: "/tmp/cpu.pprof"}))
}
