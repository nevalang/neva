package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// Test verifies that a union Switch missing one or more tag cases and an
// `:else` connection fails compilation with the uncovered tags listed.
func Test(t *testing.T) {
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(
		t,
		stderr,
		"main/main.neva:15:1: error: outport `route:else` is not connected, and no case covers `Event::Deleted` or `Event::Renamed`\n"+
			"  note: `Switch` drops messages that match no case, so unlike other outports its `:else` must be connected unless the cases cover every tag of the union.\n"+
			"  help: add a case for every missing tag, starting with `Event::Deleted -> route:case[2]`\n"+
			"  help: connect it: `route:else -> ...`\n"+
			"  help: drop unmatched messages explicitly: `route:else -> del` with a `del Del` node\n",
	)
}
