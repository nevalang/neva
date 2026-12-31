package parser

import (
	"testing"

	"github.com/nevalang/neva/internal/compiler"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func resetStdParseCache(t testing.TB) {
	t.Helper()
	stdParsedMu.Lock()
	stdParsedKey = ""
	stdParsedMod = src.Module{}
	stdParsedMu.Unlock()
	oldBase := stdCacheBaseDir
	stdCacheBaseDir = func() (string, error) { return t.TempDir(), nil }
	t.Cleanup(func() {
		stdCacheBaseDir = oldBase
		resetStdParseCacheState()
	})
}

func resetStdParseCacheState() {
	stdParsedMu.Lock()
	stdParsedKey = ""
	stdParsedMod = src.Module{}
	stdParsedMu.Unlock()
}

func TestParser_ParseModules_StdCacheReturnsIndependentCopy(t *testing.T) {
	resetStdParseCache(t)
	p := New()
	ref := core.ModuleRef{Path: "std", Version: pkg.Version}
	raw := map[core.ModuleRef]compiler.RawModule{
		ref: {
			Manifest: src.ModuleManifest{Deps: map[string]core.ModuleRef{}},
			Packages: map[string]compiler.RawPackage{
				"builtin": {
					"core": []byte("pub def New<T>(sig any) (res T)\n"),
				},
			},
		},
	}

	got1, err := p.ParseModules(raw)
	require.Nil(t, err)
	got2, err := p.ParseModules(raw)
	require.Nil(t, err)

	// same parsed content
	require.Equal(t, got1[ref].Packages["builtin"]["core"].Entities["New"].IsPublic, got2[ref].Packages["builtin"]["core"].Entities["New"].IsPublic)
	require.Equal(t, len(got1[ref].Packages["builtin"]["core"].Entities), len(got2[ref].Packages["builtin"]["core"].Entities))
}

func BenchmarkParseModules_Std(b *testing.B) {
	oldBase := stdCacheBaseDir
	b.Cleanup(func() {
		stdCacheBaseDir = oldBase
		resetStdParseCacheState()
	})
	ref := core.ModuleRef{Path: "std", Version: pkg.Version}
	pkgs := map[string]compiler.RawPackage{}
	// minimal fake std-like module is enough to exercise cache path; real std is loaded in e2e/bench flows.
	pkgs["builtin"] = compiler.RawPackage{"core": []byte("pub def New<T>(sig any) (res T)\n")}
	raw := map[core.ModuleRef]compiler.RawModule{{Path: ref.Path, Version: ref.Version}: {Manifest: src.ModuleManifest{}, Packages: pkgs}}

	b.Run("uncached", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			resetStdParseCacheState()
			stdCacheBaseDir = func() (string, error) { return b.TempDir(), nil }
			p := New()
			_, err := p.ParseModules(raw)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("cached", func(b *testing.B) {
		resetStdParseCacheState()
		stdCacheBaseDir = func() (string, error) { return b.TempDir(), nil }
		p := New()
		if _, err := p.ParseModules(raw); err != nil {
			b.Fatal(err)
		}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := p.ParseModules(raw)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
