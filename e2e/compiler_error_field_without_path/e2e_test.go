package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// Test checks that a Field node without a `#bind` path is a compile error.
func Test(t *testing.T) {
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(t, stderr, "main/main.neva:14:1: error: node `field` uses `Field` without a field path")
	require.Contains(t, stderr, "help: bind a path above the node")
}
