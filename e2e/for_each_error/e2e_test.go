package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// ForEach must emit only err (not res) for failed items, while forwarding Open, successful Data items, and Close.
	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Equal(t, "boom\n[1,3]\n", out)
}
