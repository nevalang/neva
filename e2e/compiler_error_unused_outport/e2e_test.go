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
		"main/main.neva:8:1: error: no outport of node `sub2` is connected\n"+
			"  note: At least one outport of every node must be connected, otherwise its result is dropped.\n"+
			"  help: connect an outport: `sub2:stop -> ...`\n",
	)
}
