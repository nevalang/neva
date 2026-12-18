package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// An unknown name is reported at the name itself, in the user's terms,
// with a "did you mean" suggestion.
func Test(t *testing.T) {
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(t, stderr, "main.neva:6:13: error: component `Printn` is not defined in package `fmt`")
	require.Contains(t, stderr, "help: a component with a similar name exists: `Println`")
}
