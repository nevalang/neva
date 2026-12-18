package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(
		t,
		stderr,
		"main/main.neva:9:9: error: component `Printer` contains a node of itself\n"+
			"  note: A component can't be its own node, and a local component shadows a builtin one with the same name.\n"+
			"  help: use another component for this node\n"+
			"  help: rename `Printer` if you meant the builtin component\n",
	)
}
