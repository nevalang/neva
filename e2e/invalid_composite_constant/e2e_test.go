package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// Checking the list itself is insufficient if an item has the wrong type.
	_, stderr := e2e.Run(t, []string{"build", "main"}, e2e.WithCode(1))
	require.Contains(t, stderr, "'two'")
	require.Contains(t, stderr, "int")
}
