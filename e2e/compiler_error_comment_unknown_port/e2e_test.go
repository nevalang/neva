package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// A port tag error points at the tag line, not at the start of the comment.
func Test(t *testing.T) {
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(
		t,
		stderr,
		"main/main.neva:8:3: error: `@inport payload` documents an inport that component `Worker` doesn't have",
	)
	require.Contains(t, stderr, "help: document the existing inport: `@inport data`")
}
