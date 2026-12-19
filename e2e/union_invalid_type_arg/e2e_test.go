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
		"main/main.neva:2:18: error: type argument `int` of component `Union` is not a union type\n"+
			"  note: `Union<T>` wraps a value in one of the tags of the union type `T`, so `T` must be a union type.",
	)
}
