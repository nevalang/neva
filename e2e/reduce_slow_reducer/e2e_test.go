package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// Test checks that Reduce includes the last element even when the reducer
// takes longer than a millisecond to produce its update.
func Test(t *testing.T) {
	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Equal(t, "6\n", out)
}
