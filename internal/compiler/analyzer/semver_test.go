package analyzer

import (
	"testing"

	"github.com/stretchr/testify/require"

	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

func TestSemverCheck_ExplainsHowToFixWorkspaceVersionMismatch(t *testing.T) {
	err := (Analyzer{}).semverCheck(src.Module{
		Manifest: src.ModuleManifest{LanguageVersion: "99.0.0"},
	}, core.ModuleRef{Path: "@"})

	require.NotNil(t, err)
	require.Contains(t, err.Message, "the workspace module requires Neva 99.0.0, but the compiler is ")
	require.NotEmpty(t, err.Note)
	require.Len(t, err.Help, 2)
	require.Equal(t, "update Neva: `neva upgrade`", err.Help[0])
	require.Contains(t, err.Help[1], "the workspace manifest (neva.yaml or neva.yml)")
}

func TestSemverCheck_RejectsInvalidManifestVersion(t *testing.T) {
	err := (Analyzer{}).semverCheck(src.Module{
		Manifest: src.ModuleManifest{LanguageVersion: "latest"},
	}, core.ModuleRef{Path: "github.com/user/lib", Version: "v1.0.0"})

	require.NotNil(t, err)
	require.Contains(t, err.Message, "`neva: latest` in the manifest of module `")
	require.Contains(t, err.Message, "is not a valid version")
	require.NotEmpty(t, err.Note)
	require.Len(t, err.Help, 1)
}
