package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func TestTap(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "success preserves input after side effect",
			input: "ok\n",
			want:  "side effect complete\nok\n",
		},
		{
			name:  "failure emits only error",
			input: "missing\n",
			want:  "Key not found in dictionary\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			// Both outports are observed, so an error must not also print the input.
			out, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithStdin(test.input))
			require.Equal(t, test.want, out)
			require.Empty(t, stderr)
		})
	}
}
