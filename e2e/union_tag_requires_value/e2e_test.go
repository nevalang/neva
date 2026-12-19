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
		"main/main.neva:9:2: error: tag `Friday` has no type, so `Union` can't carry a value in it\n"+
			"  note: `Union` wraps a value in a tag, so the tag must be declared with a type.\n"+
			"  help: declare the tag with a type: `Friday int`",
	)
}
