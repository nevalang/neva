package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// Dictionary keys stay strings when its values have another type.
	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Equal(t, "42\nKey not found in dictionary\n", out)
}
