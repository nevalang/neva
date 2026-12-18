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
		"main/main.neva:8:9: error: component `fmt.Println` takes 1 type argument, but 0 were given\n"+
			"  note: A generic component needs one type argument for each of its type parameters.\n"+
			"  help: write the type arguments in angle brackets: `fmt.Println<T>`",
	)
}
