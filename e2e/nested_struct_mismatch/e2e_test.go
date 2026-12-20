package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// A collection inside a struct must still compare its element fields.
	_, stderr := e2e.Run(t, []string{"build", "main"}, e2e.WithCode(1))
	require.Contains(t, stderr, "can't be sent")
	require.Contains(t, stderr, "field")
	require.Contains(t, stderr, "id")
}
