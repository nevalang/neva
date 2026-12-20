package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// Test checks that analysis rejects a string inside a declared list of integers.
// A matching outer list type must still trigger validation of the elements.
func Test(t *testing.T) {
	_, stderr := e2e.Run(t, []string{"build", "main"}, e2e.WithCode(1))
	require.Contains(t, stderr, "'two'")
	require.Contains(t, stderr, "int")
}
