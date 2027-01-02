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

func TestParser_ParseModules_StdMemoryCacheHit(t *testing.T) {
	cacheDir := t.TempDir()
	p := Parser{stdCache: &stdParseCache{dir: cacheDir}}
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

	// Remove the disk cache. A memory hit must leave it absent.
	require.NoError(t, os.RemoveAll(cacheDir))

	got2, err := p.ParseModules(raw)
	require.Nil(t, err)
	require.NoDirExists(t, cacheDir)
	require.Equal(t, got1[ref].Packages["builtin"]["core"].Entities["New"].IsPublic, got2[ref].Packages["builtin"]["core"].Entities["New"].IsPublic)
}

func TestParser_ParseModules_StdCacheHit(t *testing.T) {
	cacheDir := t.TempDir()
	p := Parser{stdCache: &stdParseCache{dir: cacheDir}}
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
	p.stdCache.storeDisk(key, marker)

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
	ref := core.ModuleRef{Path: "std", Version: pkg.Version}
	pkgs := map[string]compiler.RawPackage{}
	// minimal fake std-like module is enough to exercise cache path; real std is loaded in e2e/bench flows.
	pkgs["builtin"] = compiler.RawPackage{"core": []byte("pub def New<T>(sig any) (res T)\n")}
	raw := map[core.ModuleRef]compiler.RawModule{{Path: ref.Path, Version: ref.Version}: {Manifest: src.ModuleManifest{}, Packages: pkgs}}

	b.Run("uncached", func(b *testing.B) {
		for b.Loop() {
			p := Parser{stdCache: &stdParseCache{dir: b.TempDir()}}
			_, err := p.ParseModules(raw)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("cached", func(b *testing.B) {
		p := Parser{stdCache: &stdParseCache{dir: b.TempDir()}}
		if _, err := p.ParseModules(raw); err != nil {
			b.Fatal(err)
		}
		for b.Loop() {
			_, err := p.ParseModules(raw)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
