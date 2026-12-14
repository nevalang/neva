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
		"main/main.neva:13:1: error: outport `println:res` is used twice\n"+
			"  note: Every port can be used only once in a network.\n"+
			"  help: send to several receivers in one connection: `println:res -> [a, b]`\n",
	)
}
