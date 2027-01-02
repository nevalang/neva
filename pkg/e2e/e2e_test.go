package e2e

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestWithDefaultNevaDebug verifies that e2e.Run injects all four NEVADEBUG
// tooling checks by default and respects any explicit NEVADEBUG override.
func TestWithDefaultNevaDebug(t *testing.T) {
	t.Parallel()

	t.Run("injects all four checks when unset", func(t *testing.T) {
		t.Parallel()

		got := withDefaultNevaDebug([]string{"FOO=bar"})
		require.Equal(t, []string{
			"FOO=bar",
			"NEVADEBUG=graph_wiring=1,msg_immutability=1,goroutine_leaks=1,port_types=1",
		}, got)
	})

	t.Run("preserves explicit empty override", func(t *testing.T) {
		t.Parallel()

		env := []string{"FOO=bar", "NEVADEBUG="}
		got := withDefaultNevaDebug(env)
		require.Equal(t, env, got)
	})

	t.Run("preserves explicit custom override", func(t *testing.T) {
		t.Parallel()

		env := []string{"NEVADEBUG=graph_wiring=1", "FOO=bar"}
		got := withDefaultNevaDebug(env)
		require.Equal(t, env, got)
	})
}
