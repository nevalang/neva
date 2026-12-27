package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// An integer literal is an `int`, so a float constant needs a decimal point,
// just like a literal sent to a `float` inport.
func Test(t *testing.T) {
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(
		t,
		stderr,
		"main/main.neva:1:16: error: `1000` can't be the value of a constant of type `float`\n"+
			"  note: A constant of type `float` must be a float literal, written with a decimal point.\n"+
			"  help: write `1000.0`",
	)
}
