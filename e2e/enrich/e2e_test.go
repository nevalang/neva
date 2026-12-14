package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// Enrich sends the original message together with the handler result,
	// and only after the handler has finished.
	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Equal(t, "hello\n{\"data\": \"hello\", \"res\": \"hello\"}\n", out)
}
