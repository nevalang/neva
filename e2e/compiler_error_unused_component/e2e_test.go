package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// A private component that nothing in its package refers to is a compile error.
func Test(t *testing.T) {
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(
		t,
		stderr,
		"main/main.neva:5:4: private component 'Unused' is never used; use it in this package, export it with 'pub', or remove it",
	)
}
