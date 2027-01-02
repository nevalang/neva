// These tests exercise the CLI defaults and explicit sanitizer selection on
// user-defined stream boundaries, including those flattened out by the backend.

package test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

// TestStreamProtocolSanitizer checks a malformed stream at a composite output
// and verifies that run can explicitly disable the check.
func TestStreamProtocolSanitizer(t *testing.T) {
	t.Parallel()

	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(t, stderr, "[stream_protocol] out:stop: Data without a preceding Open")

	e2e.Run(t, []string{"run", "--sanitize=none", "main"})
	_, stderr = e2e.Run(t, []string{"run", "--sanitize=stream_protocol", "main"}, e2e.WithCode(1))
	require.Contains(t, stderr, "[stream_protocol]")
}

// TestBuildSanitizerIsExplicit verifies that build emits the checker only when
// requested and rejects flags that do not name a sanitizer.
func TestBuildSanitizerIsExplicit(t *testing.T) {
	t.Parallel()

	plainDir := t.TempDir()
	e2e.Run(t, []string{"build", "--target=go", "--output=" + plainDir, "main"})
	plain, err := os.ReadFile(filepath.Join(plainDir, "main.go"))
	require.NoError(t, err)
	require.NotContains(t, string(plain), "runtime.NewStreamProtocol")

	checkedDir := t.TempDir()
	e2e.Run(t, []string{"build", "--target=go", "--sanitize=stream_protocol", "--output=" + checkedDir, "main"})
	checked, err := os.ReadFile(filepath.Join(checkedDir, "main.go"))
	require.NoError(t, err)
	require.Contains(t, string(checked), "runtime.NewStreamProtocol")

	_, stderr := e2e.Run(t, []string{"run", "--sanitize=all", "main"}, e2e.WithCode(1))
	require.Contains(t, stderr, "unknown sanitizer")
	_, stderr = e2e.Run(t, []string{"run", "--sanitize"}, e2e.WithCode(1))
	require.NotContains(t, stderr, "[stream_protocol]")
}
