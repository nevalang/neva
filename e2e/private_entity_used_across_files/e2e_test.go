package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// A private entity used only by another private entity in a different file
// of the same package is used: entity usage is package-scoped.
func Test(t *testing.T) {
	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Equal(t, "Hello, World!\n", out)
}
