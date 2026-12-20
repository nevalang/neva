package test

import (
	"strings"
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// Failed integer arithmetic, shifts, and float-to-int conversions terminate the
// program like runtime.Panic: a "panic:" line naming the operation, the
// operands' dataflow traces, exit code 1.
func Test(t *testing.T) {
	t.Parallel()

	tests := []struct {
		pkg       string
		wantPanic string
		wantSinks []string
	}{
		{
			pkg:       "overflow",
			wantPanic: "panic: integer overflow: 9223372036854775807 + 1\n",
			wantSinks: []string{"sink: add:left", "sink: add:right"},
		},
		{
			pkg:       "division_by_zero",
			wantPanic: "panic: integer division by zero: 10 / 0\n",
			wantSinks: []string{"sink: div:left", "sink: div:right"},
		},
		{
			pkg:       "negative_shift",
			wantPanic: "panic: negative shift amount: 1 << -1\n",
			wantSinks: []string{"sink: lsh:left", "sink: lsh:right"},
		},
		{
			pkg:       "float_to_int",
			wantPanic: "panic: float out of int range: NaN\n",
			wantSinks: []string{"sink: int:data"},
		},
	}

	for _, test := range tests {
		t.Run(test.pkg, func(t *testing.T) {
			t.Parallel()

			stdout, stderr := e2e.Run(t, []string{"run", test.pkg}, e2e.WithCode(1))
			require.Empty(t, stdout)
			require.True(t, strings.HasPrefix(stderr, test.wantPanic),
				"stderr must start with %q, got:\n%s", test.wantPanic, stderr)
			require.Contains(t, stderr, "panic cause dataflow trace")
			for _, sink := range test.wantSinks {
				require.Contains(t, stderr, sink)
			}
			require.NotContains(t, stderr, "goroutine")
			require.Contains(t, stderr, "failed to run generated executable: exit status 1")
		})
	}
}
