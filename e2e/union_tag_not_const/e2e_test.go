package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(
		t,
		stderr,
		"error: `:start` can't be sent to a `Union` tag inport\n"+
			"  note: The tag inport of `Union` accepts only union tag constants such as `Type::Tag`.",
	)
}
