package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// Regression: a struct literal sender must fail with a user-facing diagnostic,
	// not with an internal type-resolver error.
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(
		t,
		stderr,
		"main/main.neva:15:11: error: List, dict and struct literals cannot be used as network senders; "+
			"declare a constant and send it with $<name>",
	)
}
