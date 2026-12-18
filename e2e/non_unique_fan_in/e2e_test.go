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
		"main/main.neva:4:2: error: outport `:stop` is used twice\n"+
			"  note: Every port can be used only once in a network.\n"+
			"  help: receive from several senders in one connection: `[a, b] -> :stop`\n",
	)
}
