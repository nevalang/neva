package ast

import (
	"errors"
	"fmt"
	"testing"

	"github.com/nevalang/neva/pkg"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestLookupErrorCandidatesLazy(t *testing.T) {
	mainModRef := core.ModuleRef{Path: "example.com/main"}
	stdModRef := core.ModuleRef{Path: "std", Version: pkg.Version}

	scope := NewScope(Build{
		EntryModRef: mainModRef,
		Modules: map[core.ModuleRef]Module{
			mainModRef: {
				Packages: map[string]Package{
					"main": {
						"a.neva": {
							Imports: map[string]Import{
								"zpkg": {Module: "@", Package: "lib"},
								"apkg": {Module: "@", Package: "lib"},
							},
							Entities: map[string]Entity{
								"localPriv": {Kind: ConstEntity},
								"LocalPub":  {Kind: ComponentEntity, IsPublic: true},
							},
						},
					},
					"lib": {
						"lib.neva": {
							Entities: map[string]Entity{
								"PubB": {Kind: ComponentEntity, IsPublic: true},
								"PubA": {Kind: TypeEntity, IsPublic: true},
								"priv": {Kind: ConstEntity},
							},
						},
					},
				},
			},
			stdModRef: {
				Packages: map[string]Package{
					"builtin": {
						"builtin.neva": {
							Entities: map[string]Entity{
								"Int":        {Kind: TypeEntity, IsPublic: true},
								"Panic":      {Kind: ComponentEntity, IsPublic: true},
								"hiddenCore": {Kind: ComponentEntity},
							},
						},
					},
				},
			},
		},
	}, core.Location{ModRef: mainModRef, Package: "main", Filename: "a.neva"})

	t.Run("unknown import collects sorted aliases lazily", func(t *testing.T) {
		_, _, err := scope.Entity(core.EntityRef{Pkg: "missing", Name: "Foo"})
		lookupErr, ok := errors.AsType[*LookupError](err)
		require.True(t, ok)
		require.Equal(t, LookupUnknownImport, lookupErr.Kind)
		require.False(t, lookupErr.candidatesDone)

		want := []Candidate{{Name: "apkg"}, {Name: "zpkg"}}
		require.Equal(t, want, lookupErr.Candidates())
		require.True(t, lookupErr.candidatesDone)
		require.Equal(t, want, lookupErr.Candidates())
	})

	t.Run("unknown entity in imported package collects public entities only", func(t *testing.T) {
		_, _, err := scope.Entity(core.EntityRef{Pkg: "apkg", Name: "Missing"})
		lookupErr, ok := errors.AsType[*LookupError](err)
		require.True(t, ok)
		require.Equal(t, LookupUnknownEntity, lookupErr.Kind)
		require.False(t, lookupErr.candidatesDone)

		want := []Candidate{
			{Name: "PubA", Kind: TypeEntity},
			{Name: "PubB", Kind: ComponentEntity},
		}
		require.Equal(t, want, lookupErr.Candidates())
		require.True(t, lookupErr.candidatesDone)
	})

	t.Run("unknown local entity collects curPkg all and builtin public", func(t *testing.T) {
		_, _, err := scope.Entity(core.EntityRef{Name: "T"})
		lookupErr, ok := errors.AsType[*LookupError](err)
		require.True(t, ok)
		require.Equal(t, LookupUnknownEntity, lookupErr.Kind)
		require.False(t, lookupErr.candidatesDone)

		want := []Candidate{
			{Name: "Int", Kind: TypeEntity},
			{Name: "LocalPub", Kind: ComponentEntity},
			{Name: "Panic", Kind: ComponentEntity},
			{Name: "localPriv", Kind: ConstEntity},
		}
		require.Equal(t, want, lookupErr.Candidates())
		require.True(t, lookupErr.candidatesDone)
	})
}

func BenchmarkScopeGetTypeMiss(b *testing.B) {
	mainModRef := core.ModuleRef{Path: "example.com/main"}
	stdModRef := core.ModuleRef{Path: "std", Version: pkg.Version}

	builtinEntities := make(map[string]Entity, 120)
	for i := range 120 {
		builtinEntities[fmt.Sprintf("Builtin%03d", i)] = Entity{
			Kind:     ComponentEntity,
			IsPublic: true,
		}
	}
	mainEntities := make(map[string]Entity, 40)
	for i := range 40 {
		mainEntities[fmt.Sprintf("Local%02d", i)] = Entity{
			Kind:     ComponentEntity,
			IsPublic: true,
		}
	}

	scope := NewScope(Build{
		EntryModRef: mainModRef,
		Modules: map[core.ModuleRef]Module{
			mainModRef: {
				Packages: map[string]Package{
					"main": {
						"main.neva": {Entities: mainEntities},
					},
				},
			},
			stdModRef: {
				Packages: map[string]Package{
					"builtin": {
						"builtin.neva": {Entities: builtinEntities},
					},
				},
			},
		},
	}, core.Location{ModRef: mainModRef, Package: "main", Filename: "main.neva"})

	ref := core.EntityRef{Name: "T"}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_, _, err := scope.GetType(ref)
		if err == nil {
			b.Fatal("expected lookup miss")
		}
	}
}
