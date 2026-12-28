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

const testBuiltinIfSource = `
pub type any
pub type bool
pub type int

#extern(if_router)
pub def If<T>(data T, cond bool) (then T, else T)

#extern(del)
pub def Del(data any) ()

#extern(fan_in)
pub def FanIn<T>([data] T) (res T)
`

func analyzeIfTestSource(t *testing.T, mainSource string) *compiler.Error {
	t.Helper()

	mainModRef := core.ModuleRef{Path: "example.com/main"}
	stdModRef := core.ModuleRef{Path: "std", Version: pkg.Version}

	p := parser.New()

	stdPkg, parseErr := p.ParseFiles(stdModRef, "builtin", map[string][]byte{
		"builtin.neva": []byte(testBuiltinIfSource),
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

func TestIfBranchesMissingThen(t *testing.T) {
	source := `def Main(start any) (stop any) {
	if If<int>
	---
	:start -> [
		1 -> if:data,
		false -> if:cond,
	]
	if:else -> :stop
}`
	err := analyzeIfTestSource(t, source)
	requireError(t, err,
		"outport `if:then` is not connected",
		"`If` routes each message to either `:then` or `:else`, so unlike other outports both branches must be connected.",
		"connect it: `if:then -> ...`",
		"drop messages on this branch explicitly: `if:then -> del` with a `del Del` node",
	)
	require.Equal(t, 2, err.Meta.Start.Line)
}

func TestIfBranchesMissingElse(t *testing.T) {
	source := `def Main(start any) (stop any) {
	if If<int>
	---
	:start -> [
		1 -> if:data,
		true -> if:cond,
	]
	if:then -> :stop
}`
	err := analyzeIfTestSource(t, source)
	requireError(t, err,
		"outport `if:else` is not connected",
		"`If` routes each message to either `:then` or `:else`, so unlike other outports both branches must be connected.",
		"connect it: `if:else -> ...`",
		"drop messages on this branch explicitly: `if:else -> del` with a `del Del` node",
	)
	require.Equal(t, 2, err.Meta.Start.Line)
}

func TestIfBranchesBothConnected(t *testing.T) {
	source := `def Main(start any) (stop any) {
	if If<int>
	---
	:start -> [
		1 -> if:data,
		true -> if:cond,
	]
	[if:then, if:else] -> :stop
}`
	require.Nil(t, analyzeIfTestSource(t, source))
}

func TestIfBranchesConnectedToDel(t *testing.T) {
	source := `def Main(start any) (stop any) {
	if If<int>
	del Del
	---
	:start -> [
		1 -> if:data,
		true -> if:cond,
	]
	if:then -> :stop
	if:else -> del
}`
	require.Nil(t, analyzeIfTestSource(t, source))
}

func TestIfBranchesGeneric(t *testing.T) {
	missingElse := `def Main(start any) (stop any) {
	route Route<int>
	---
	:start -> [
		1 -> route:data,
		true -> route:cond,
	]
	route -> :stop
}

def Route<T>(data T, cond bool) (res T) {
	if If<T>
	---
	:data -> if:data
	:cond -> if:cond
	if:then -> :res
}`
	err := analyzeIfTestSource(t, missingElse)
	requireError(t, err,
		"outport `if:else` is not connected",
		"`If` routes each message to either `:then` or `:else`, so unlike other outports both branches must be connected.",
		"connect it: `if:else -> ...`",
		"drop messages on this branch explicitly: `if:else -> del` with a `del Del` node",
	)
	require.Equal(t, 12, err.Meta.Start.Line)

	bothConnected := `def Main(start any) (stop any) {
	route Route<int>
	---
	:start -> [
		1 -> route:data,
		true -> route:cond,
	]
	route -> :stop
}

def Route<T>(data T, cond bool) (res T) {
	if If<T>
	del Del
	---
	:data -> if:data
	:cond -> if:cond
	if:then -> :res
	if:else -> del
}`
	require.Nil(t, analyzeIfTestSource(t, bothConnected))
}

func TestIfBranchesNonBuiltinNotAffected(t *testing.T) {
	source := `def Main(start any) (stop any) {
	if If<int>
	---
	:start -> [
		1 -> if:data,
		true -> if:cond,
	]
	if:then -> :stop
}

def If<T>(data T, cond bool) (then T, else T) {
	del Del
	---
	:cond -> del
	:data -> [
		:then,
		:else,
	]
}`
	require.Nil(t, analyzeIfTestSource(t, source))
}

func TestIfBranchesSourceOrder(t *testing.T) {
	t.Run("if missing else before unhandled err", func(t *testing.T) {
		source := `def Main(start any) (stop any) {
	if If<int>
	fallible Fallible
	---
	:start -> [
		1 -> if:data,
		true -> if:cond,
	]
	if:then -> fallible
	fallible:res -> :stop
}

def Fallible(data int) (res int, err int) {
	:data -> [:res, :err]
}`
		err := analyzeIfTestSource(t, source)
		requireError(t, err,
			"outport `if:else` is not connected",
			"`If` routes each message to either `:then` or `:else`, so unlike other outports both branches must be connected.",
			"connect it: `if:else -> ...`",
			"drop messages on this branch explicitly: `if:else -> del` with a `del Del` node",
		)
		require.Equal(t, 2, err.Meta.Start.Line)
	})

	t.Run("unhandled err before if missing else", func(t *testing.T) {
		source := `def Main(start any) (stop any) {
	fallible Fallible
	if If<int>
	---
	:start -> [
		1 -> if:data,
		true -> if:cond,
	]
	if:then -> fallible
	fallible:res -> :stop
}

def Fallible(data int) (res int, err int) {
	:data -> [:res, :err]
}`
		err := analyzeIfTestSource(t, source)
		requireError(t, err,
			"outport `fallible:err` is not connected",
			"Neva doesn't allow dropping errors: every `:err` outport must be handled.",
			"connect it: `fallible:err -> ...`",
		)
		require.Equal(t, 2, err.Meta.Start.Line)
	})
}
