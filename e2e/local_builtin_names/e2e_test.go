package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// Local components named Union and Switch shadow the builtin ones, so the
	// analyzer must not apply builtin Union or Switch rules to them.
	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Equal(t, "3\n{ \"tag\": \"Off\" }\n", out)
}
