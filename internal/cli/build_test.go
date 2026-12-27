package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v2"

	"github.com/nevalang/neva/internal/builder"
	"github.com/nevalang/neva/internal/compiler/analyzer"
	"github.com/nevalang/neva/internal/compiler/desugarer"
	"github.com/nevalang/neva/internal/compiler/irgen"
	"github.com/nevalang/neva/internal/compiler/parser"
)

func TestResolvePGOFlag(t *testing.T) {
	t.Parallel()

	workdir := t.TempDir()
	profilePath := filepath.Join(workdir, "cpu.pprof")
	require.NoError(t, os.WriteFile(profilePath, []byte("profile"), 0o600))

	subDir := filepath.Join(workdir, "dir")
	require.NoError(t, os.Mkdir(subDir, 0o750))

	t.Run("native relative path resolves to absolute", func(t *testing.T) {
		t.Parallel()
		got, err := resolvePGOFlag("cpu.pprof", "native", workdir)
		require.NoError(t, err)
		require.Equal(t, profilePath, got)
	})

	t.Run("native absolute path", func(t *testing.T) {
		t.Parallel()
		got, err := resolvePGOFlag(profilePath, "native", workdir)
		require.NoError(t, err)
		require.Equal(t, profilePath, got)
	})

	t.Run("wasm accepts profile path", func(t *testing.T) {
		t.Parallel()
		got, err := resolvePGOFlag("cpu.pprof", "wasm", workdir)
		require.NoError(t, err)
		require.Equal(t, profilePath, got)
	})

	t.Run("auto and off pass through", func(t *testing.T) {
		t.Parallel()
		for _, mode := range []string{"auto", "off"} {
			got, err := resolvePGOFlag(mode, "native", workdir)
			require.NoError(t, err)
			require.Equal(t, mode, got)
		}
	})

	t.Run("missing file returns error", func(t *testing.T) {
		t.Parallel()
		_, err := resolvePGOFlag("missing.pprof", "native", workdir)
		require.Error(t, err)
		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("directory returns error", func(t *testing.T) {
		t.Parallel()
		_, err := resolvePGOFlag("dir", "native", workdir)
		require.Error(t, err)
		require.Contains(t, err.Error(), "is a directory")
	})

	t.Run("empty value returns error", func(t *testing.T) {
		t.Parallel()
		_, err := resolvePGOFlag("", "native", workdir)
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot be empty")
	})

	t.Run("ir target rejected", func(t *testing.T) {
		t.Parallel()
		_, err := resolvePGOFlag("cpu.pprof", "ir", workdir)
		require.Error(t, err)
		require.Contains(t, err.Error(), "native or wasm")
	})

	t.Run("go target rejected with hint", func(t *testing.T) {
		t.Parallel()
		_, err := resolvePGOFlag("cpu.pprof", "go", workdir)
		require.Error(t, err)
		require.Contains(t, err.Error(), "pass -pgo directly to go build")
	})
}

//nolint:paralleltest // urfave/cli/v2 mutates global HelpFlag during App.Run.
func TestBuildCmdPGOValidation(t *testing.T) {
	workdir := t.TempDir()
	profilePath := filepath.Join(workdir, "cpu.pprof")
	require.NoError(t, os.WriteFile(profilePath, []byte("profile"), 0o600))

	newApp := func() *cli.App {
		return &cli.App{
			Commands: []*cli.Command{
				newBuildCmd(
					workdir,
					builder.Builder{},
					parser.Parser{},
					&desugarer.Desugarer{},
					analyzer.Analyzer{},
					irgen.Generator{},
				),
			},
		}
	}

	t.Run("rejects pgo with ir target", func(t *testing.T) {
		err := newApp().Run([]string{"neva", "build", "--target=ir", "--pgo=cpu.pprof", "src"})
		require.Error(t, err)
		require.Contains(t, err.Error(), "native or wasm")
	})

	t.Run("rejects pgo with go target", func(t *testing.T) {
		err := newApp().Run([]string{"neva", "build", "--target=go", "--pgo=cpu.pprof", "src"})
		require.Error(t, err)
		require.Contains(t, err.Error(), "pass -pgo directly to go build")
	})

	t.Run("rejects missing pgo file", func(t *testing.T) {
		err := newApp().Run([]string{"neva", "build", "--pgo=does_not_exist.pprof", "src"})
		require.Error(t, err)
		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("rejects empty pgo value", func(t *testing.T) {
		err := newApp().Run([]string{"neva", "build", "--pgo=", "src"})
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot be empty")
	})
}
