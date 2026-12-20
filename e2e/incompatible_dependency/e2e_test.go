package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// An ordinary component with one implementation must satisfy its contract.
	_, stderr := e2e.Run(t, []string{"build", "main"}, e2e.WithCode(1))
	require.Contains(t, stderr, "doesn't satisfy dependency")
	require.Contains(t, stderr, "Wrong")
}
