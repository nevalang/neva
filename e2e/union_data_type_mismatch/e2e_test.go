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
		"main/main.neva:10:2: error: `'nope'` (`string`) can't be sent to `union_node:data` (`int`)\n"+
			"  note: Tag `Int` is selected through `union_node:tag`, so `union_node:data` accepts only `int`.",
	)
}
