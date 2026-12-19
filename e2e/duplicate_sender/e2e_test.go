package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// Note: previous test used stdin "yo\n" but asserted compiler error?
	// The error "inport `:start` is used twice" is a compiler error.
	// Compiler doesn't read stdin. The stdin was likely ignored or copy-pasted.
	// I will use RunExpectingError.
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(
		t,
		stderr,
		"main/main.neva:12:1: error: inport `:start` is used twice\n"+
			"  note: Every port can be used only once in a network.\n"+
			"  help: send to several receivers in one connection: `:start -> [a, b]`\n",
	)
}
