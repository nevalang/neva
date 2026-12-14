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
		"main/main.neva:11:2: error: slot 1 of array outport `fanOut:data` is not connected\n"+
			"  note: Slots of an array port must be used in order, starting from `[0]` and without gaps.\n"+
			"  help: connect it: `fanOut:data[1] -> ...`\n",
	)
}
