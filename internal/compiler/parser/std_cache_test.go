package parser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nevalang/neva/internal/compiler"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func resetStdParseCache(t testing.TB) {
	t.Helper()
	oldBase := stdCacheBaseDir
	stdCacheBaseDir = func() (string, error) { return t.TempDir(), nil }
	resetStdParseCacheState()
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

func TestParser_ParseModules_StdMemoryCacheHit(t *testing.T) {
	resetStdParseCache(t)
	cacheDir := t.TempDir()
	stdCacheBaseDir = func() (string, error) { return cacheDir, nil }

	p := New()
	ref := core.ModuleRef{Path: "std", Version: pkg.Version}
	rawMod := compiler.RawModule{
		Manifest: src.ModuleManifest{Deps: map[string]core.ModuleRef{}},
		Packages: map[string]compiler.RawPackage{
			"builtin": {"core": []byte("pub def New<T>(sig any) (res T)\n")},
		},
	}
	raw := map[core.ModuleRef]compiler.RawModule{ref: rawMod}

	got1, err := p.ParseModules(raw)
	require.Nil(t, err)

	// break disk source; memory cache must still serve
	stdCacheBaseDir = func() (string, error) { return filepath.Join(cacheDir, "missing"), nil }
	require.NoError(t, os.RemoveAll(cacheDir))

	got2, err := p.ParseModules(raw)
	require.Nil(t, err)
	require.Equal(t, got1[ref].Packages["builtin"]["core"].Entities["New"].IsPublic, got2[ref].Packages["builtin"]["core"].Entities["New"].IsPublic)
}

func TestParser_ParseModules_StdCacheHit(t *testing.T) {
	resetStdParseCache(t)
	cacheDir := t.TempDir()
	stdCacheBaseDir = func() (string, error) { return cacheDir, nil }

	p := New()
	ref := core.ModuleRef{Path: "std", Version: pkg.Version}
	rawMod := compiler.RawModule{
		Manifest: src.ModuleManifest{Deps: map[string]core.ModuleRef{}},
		Packages: map[string]compiler.RawPackage{
			"builtin": {
				"core": []byte("pub def New<T>(sig any) (res T)\n"),
			},
		},
	}
	raw := map[core.ModuleRef]compiler.RawModule{ref: rawMod}

	key := stdRawKey(ref, rawMod)
	marker := src.Module{
		Manifest: src.ModuleManifest{},
		Packages: map[string]src.Package{
			"builtin": {
				"core": {Entities: map[string]src.Entity{"Marker": {Kind: src.ComponentEntity}}},
			},
		},
	}
	storeStdParsedCache(key, marker)

	entries, err := os.ReadDir(cacheDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, ".gob", filepath.Ext(entries[0].Name()))

	got, parseErr := p.ParseModules(raw)
	require.Nil(t, parseErr)
	_, ok := got[ref].Packages["builtin"]["core"].Entities["Marker"]
	require.True(t, ok, "disk cache should be used")
	require.Equal(t, rawMod.Manifest, got[ref].Manifest)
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
