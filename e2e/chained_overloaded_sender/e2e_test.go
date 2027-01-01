package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// Chain receivers after the chain head must not constrain an overloaded first sender.
func Test(t *testing.T) {
	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Equal(t, "3\n", out)
}
