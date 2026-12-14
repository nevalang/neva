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
		"main/main.neva:15:11: error: list, dict and struct literals can't be used as senders\n"+
			"  note: Only a constant has a declared type, so these literals must be declared as constants first.\n"+
			"  help: declare it: `const name type = <literal>`\n"+
			"  help: send it by name: `$name -> ...`",
	)
}
