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
		"main/main.neva:12:1: error: constant `$myConst` is not triggered by a sender\n"+
			"  note: A constant sends its message endlessly unless a sender triggers it, so it must be chained after a sender.\n"+
			"  help: trigger it with a signal: `:start -> $myConst -> ...`\n",
	)
}
