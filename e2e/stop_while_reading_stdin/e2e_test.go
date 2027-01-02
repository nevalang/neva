package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// Each program reaches :stop while a node still waits on a stdin that stays
// open without input. The program must exit instead of waiting for input.
func TestScanln(t *testing.T) {
	out, _ := e2e.Run(t, []string{"run", "scanln"}, e2e.WithOpenStdin())
	require.Equal(t, "done\n", out)
}

func TestReadAllFile(t *testing.T) {
	out, _ := e2e.Run(t, []string{"run", "read_all"}, e2e.WithOpenStdin())
	require.Equal(t, "done\n", out)
}
