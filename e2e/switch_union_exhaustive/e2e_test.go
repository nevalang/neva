package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// Test verifies that a union Switch covering every tag compiles and runs
// without connecting `:else`.
func Test(t *testing.T) {
	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Equal(t, "final\n", out)
}
