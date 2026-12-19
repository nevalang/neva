package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// A payload-bearing destination cannot receive a tag-only source.
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(
		t,
		stderr,
		"error: `TagOnly::Value` (`union { Value }`) can't be sent to `pass:data` (`union { Value int }`)\n"+
			"  note: Tag `Value` carries no value in the sender's union, "+
			"but the receiver requires a value of type `int`.",
	)
}
