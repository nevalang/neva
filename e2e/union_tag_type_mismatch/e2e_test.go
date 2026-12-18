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
		"main/main.neva:13:2: error: union type `union { Int int }` has no tag `Str`\n"+
			"  note: A union value must use one of the tags that its union type declares.\n"+
			"  help: use tag `Int` instead",
	)
}
