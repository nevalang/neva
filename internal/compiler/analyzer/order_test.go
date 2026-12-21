package analyzer

import (
	"testing"

	"github.com/nevalang/neva/internal/compiler/parser"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

// orderTestBuild assembles a library build from raw sources (package name -> file name -> content)
// plus a minimal std module, so that components can use the `any` type.
func orderTestBuild(t *testing.T, pkgs map[string]map[string]string) src.Build {
	t.Helper()

	modRef := core.ModuleRef{Path: "@"}
	stdModRef := core.ModuleRef{Path: "std", Version: pkg.Version}

	parsedPkgs := make(map[string]src.Package, len(pkgs))
	for pkgName, files := range pkgs {
		raw := make(map[string][]byte, len(files))
		for fileName, content := range files {
			raw[fileName] = []byte(content)
		}
		parsed, err := parser.Parser{}.ParseFiles(modRef, pkgName, raw)
		require.Nil(t, err)
		parsedPkgs[pkgName] = parsed
	}

	return src.Build{
		EntryModRef: modRef,
		Modules: map[core.ModuleRef]src.Module{
			modRef: {
				Manifest: src.ModuleManifest{LanguageVersion: pkg.Version},
				Packages: parsedPkgs,
			},
			stdModRef: {
				Manifest: src.ModuleManifest{LanguageVersion: pkg.Version},
				Packages: map[string]src.Package{
					"builtin": {
						"types": {
							Entities: map[string]src.Entity{
								"any": {Kind: src.TypeEntity, Type: ts.Def{}},
							},
						},
					},
				},
			},
		},
	}
}

// TestAnalyzeReportsErrorsInSourceOrder checks that with several independent errors
// analyzer always reports the same one: packages by name, files by name,
// entities by position (not by name), nodes by position.
func TestAnalyzeReportsErrorsInSourceOrder(t *testing.T) {
	// "const x Missing = 1" is a cheap entity-level error whose message contains its own position.
	badConst := func(name string) string { return "const " + name + " Missing = 1\n" }

	tests := []struct {
		name string
		pkgs map[string]map[string]string
		want string
	}{
		{
			name: "packages, files and entities",
			pkgs: map[string]map[string]string{
				"zeta": {"a": badConst("z1")},
				"beta": {"a": badConst("b1")},
				"alpha": {
					"b": badConst("ab1"),
					// zed is declared before aaa, so it must be reported first even though aaa is smaller by name.
					"a": badConst("zed") + badConst("aaa"),
				},
			},
			want: "alpha/a.neva:1:",
		},
		{
			name: "files in package",
			pkgs: map[string]map[string]string{
				"main": {"c": badConst("c1"), "b": badConst("b1"), "d": badConst("d1")},
			},
			want: "main/b.neva:1:",
		},
		{
			name: "entities in file",
			pkgs: map[string]map[string]string{
				"main": {"a": badConst("zzz") + badConst("mmm") + badConst("aaa")},
			},
			want: "main/a.neva:1:",
		},
		{
			name: "unused nodes",
			pkgs: map[string]map[string]string{
				"main": {
					"main": `
def Helper(x any) (y any) {
	:x -> :y
}

def Main(start any) (stop any) {
	zzz Helper
	aaa Helper
	---
	:start -> :stop
}
`,
				},
			},
			want: "node `zzz` is not connected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			build := orderTestBuild(t, tt.pkgs)

			first := ""
			for i := range 50 {
				_, err := testAnalyzer(t).Analyze(build, "")
				require.NotNil(t, err)
				got := err.Error()
				if i == 0 {
					first = got
					require.Contains(t, got, tt.want)
				}
				require.Equal(t, first, got, "run %d reported a different error", i)
			}
		})
	}
}
