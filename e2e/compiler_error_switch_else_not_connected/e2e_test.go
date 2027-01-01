package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// Test verifies that a non-union Switch with an unconnected `:else` outport
// fails compilation with the expected diagnostic, note, and help lines.
func Test(t *testing.T) {
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(
		t,
		stderr,
		"main/main.neva:3:1: error: outport `route:else` is not connected\n"+
			"  note: `Switch` drops messages that match no case, and cases over `int` can't list every value, so unlike other outports its `:else` must be connected.\n"+
			"  help: connect it: `route:else -> ...`\n"+
			"  help: drop unmatched messages explicitly: `route:else -> del` with a `del Del` node\n",
	)
}
