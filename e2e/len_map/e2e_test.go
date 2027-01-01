package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func TestMap(t *testing.T) {
	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Equal(t, "2\n", out)
}
