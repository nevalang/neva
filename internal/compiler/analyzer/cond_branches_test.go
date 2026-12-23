package analyzer

import (
	"testing"

	"github.com/nevalang/neva/internal/compiler"
	"github.com/nevalang/neva/internal/compiler/parser"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

const testBuiltinCondSource = `
pub type any
pub type bool
pub type int

#extern(cond)
pub def Cond<T>(data T, if bool) (then T, else T)

#extern(del)
pub def Del(data any) ()

#extern(fan_in)
pub def FanIn<T>([data] T) (res T)
`

func analyzeCondTestSource(t *testing.T, mainSource string) *compiler.Error {
	t.Helper()

	mainModRef := core.ModuleRef{Path: "example.com/main"}
	stdModRef := core.ModuleRef{Path: "std", Version: pkg.Version}

	p := parser.New()

	stdPkg, parseErr := p.ParseFiles(stdModRef, "builtin", map[string][]byte{
		"builtin.neva": []byte(testBuiltinCondSource),
	})
	require.Nil(t, parseErr)

	mainPkg, parseErr := p.ParseFiles(mainModRef, "main", map[string][]byte{
		"main.neva": []byte(mainSource),
	})
	require.Nil(t, parseErr)

	build := src.Build{
		EntryModRef: mainModRef,
		Modules: map[core.ModuleRef]src.Module{
			mainModRef: {
				Manifest: src.ModuleManifest{LanguageVersion: pkg.Version},
				Packages: map[string]src.Package{"main": mainPkg},
			},
			stdModRef: {
				Manifest: src.ModuleManifest{LanguageVersion: pkg.Version},
				Packages: map[string]src.Package{"builtin": stdPkg},
			},
		},
	}

	_, err := testAnalyzer(t).Analyze(build, "main")
	if err == nil {
		return nil
	}
	return err.Unwrap()
}

func TestCondBranchesMissingThen(t *testing.T) {
	source := `def Main(start any) (stop any) {
	cond Cond<int>
	---
	:start -> [
		1 -> cond:data,
		false -> cond:if,
	]
	cond:else -> :stop
}`
	err := analyzeCondTestSource(t, source)
	requireError(t, err,
		"outport `cond:then` is not connected",
		"`Cond` routes each message to either `:then` or `:else`, so unlike other outports both branches must be connected.",
		"connect it: `cond:then -> ...`",
		"drop messages on this branch explicitly: `cond:then -> del` with a `del Del` node",
	)
	require.Equal(t, 2, err.Meta.Start.Line)
}

func TestCondBranchesMissingElse(t *testing.T) {
	source := `def Main(start any) (stop any) {
	cond Cond<int>
	---
	:start -> [
		1 -> cond:data,
		true -> cond:if,
	]
	cond:then -> :stop
}`
	err := analyzeCondTestSource(t, source)
	requireError(t, err,
		"outport `cond:else` is not connected",
		"`Cond` routes each message to either `:then` or `:else`, so unlike other outports both branches must be connected.",
		"connect it: `cond:else -> ...`",
		"drop messages on this branch explicitly: `cond:else -> del` with a `del Del` node",
	)
	require.Equal(t, 2, err.Meta.Start.Line)
}

func TestCondBranchesBothConnected(t *testing.T) {
	source := `def Main(start any) (stop any) {
	cond Cond<int>
	---
	:start -> [
		1 -> cond:data,
		true -> cond:if,
	]
	[cond:then, cond:else] -> :stop
}`
	require.Nil(t, analyzeCondTestSource(t, source))
}

func TestCondBranchesConnectedToDel(t *testing.T) {
	source := `def Main(start any) (stop any) {
	cond Cond<int>
	del Del
	---
	:start -> [
		1 -> cond:data,
		true -> cond:if,
	]
	cond:then -> :stop
	cond:else -> del
}`
	require.Nil(t, analyzeCondTestSource(t, source))
}

func TestCondBranchesGeneric(t *testing.T) {
	missingElse := `def Main(start any) (stop any) {
	route Route<int>
	---
	:start -> [
		1 -> route:data,
		true -> route:if,
	]
	route -> :stop
}

def Route<T>(data T, if bool) (res T) {
	cond Cond<T>
	---
	:data -> cond:data
	:if -> cond:if
	cond:then -> :res
}`
	err := analyzeCondTestSource(t, missingElse)
	requireError(t, err,
		"outport `cond:else` is not connected",
		"`Cond` routes each message to either `:then` or `:else`, so unlike other outports both branches must be connected.",
		"connect it: `cond:else -> ...`",
		"drop messages on this branch explicitly: `cond:else -> del` with a `del Del` node",
	)
	require.Equal(t, 12, err.Meta.Start.Line)

	bothConnected := `def Main(start any) (stop any) {
	route Route<int>
	---
	:start -> [
		1 -> route:data,
		true -> route:if,
	]
	route -> :stop
}

def Route<T>(data T, if bool) (res T) {
	cond Cond<T>
	del Del
	---
	:data -> cond:data
	:if -> cond:if
	cond:then -> :res
	cond:else -> del
}`
	require.Nil(t, analyzeCondTestSource(t, bothConnected))
}

func TestCondBranchesNonBuiltinNotAffected(t *testing.T) {
	source := `def Main(start any) (stop any) {
	cond Cond<int>
	---
	:start -> [
		1 -> cond:data,
		true -> cond:if,
	]
	cond:then -> :stop
}

def Cond<T>(data T, if bool) (then T, else T) {
	del Del
	---
	:if -> del
	:data -> [
		:then,
		:else,
	]
}`
	require.Nil(t, analyzeCondTestSource(t, source))
}

func TestCondBranchesSourceOrder(t *testing.T) {
	t.Run("cond missing else before unhandled err", func(t *testing.T) {
		source := `def Main(start any) (stop any) {
	cond Cond<int>
	fallible Fallible
	---
	:start -> [
		1 -> cond:data,
		true -> cond:if,
	]
	cond:then -> fallible
	fallible:res -> :stop
}

def Fallible(data int) (res int, err int) {
	:data -> [:res, :err]
}`
		err := analyzeCondTestSource(t, source)
		requireError(t, err,
			"outport `cond:else` is not connected",
			"`Cond` routes each message to either `:then` or `:else`, so unlike other outports both branches must be connected.",
			"connect it: `cond:else -> ...`",
			"drop messages on this branch explicitly: `cond:else -> del` with a `del Del` node",
		)
		require.Equal(t, 2, err.Meta.Start.Line)
	})

	t.Run("unhandled err before cond missing else", func(t *testing.T) {
		source := `def Main(start any) (stop any) {
	fallible Fallible
	cond Cond<int>
	---
	:start -> [
		1 -> cond:data,
		true -> cond:if,
	]
	cond:then -> fallible
	fallible:res -> :stop
}

def Fallible(data int) (res int, err int) {
	:data -> [:res, :err]
}`
		err := analyzeCondTestSource(t, source)
		requireError(t, err,
			"outport `fallible:err` is not connected",
			"Neva doesn't allow dropping errors: every `:err` outport must be handled.",
			"connect it: `fallible:err -> ...`",
		)
		require.Equal(t, 2, err.Meta.Start.Line)
	})
}
