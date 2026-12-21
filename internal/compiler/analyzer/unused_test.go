package analyzer

import (
	"testing"

	"github.com/nevalang/neva/internal/compiler/parser"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

// parseTestPackage parses source files into one package for usage checks.
func parseTestPackage(t *testing.T, files map[string]string) src.Package {
	t.Helper()

	raw := make(map[string][]byte, len(files))
	for name, content := range files {
		raw[name] = []byte(content)
	}

	parsed, err := parser.New().ParseFiles(core.ModuleRef{Path: "@"}, "main", raw)
	require.Nil(t, err)

	return parsed
}

// Each kind of unused declaration is reported with its own message at its declaration.
func TestValidateUnusedReportsUnusedDeclarations(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		message  string
		wantLine int
	}{
		{
			name: "import",
			source: `import {
	fmt
}

def Main(start any) (stop any) {
	:start -> :stop
}`,
			message:  "import `fmt` is never used",
			wantLine: 2,
		},
		{
			name: "type",
			source: `type X int

def Main(start any) (stop any) {
	:start -> :stop
}`,
			message:  "private type `X` is never used",
			wantLine: 1,
		},
		{
			name: "const",
			source: `const x int = 42

def Main(start any) (stop any) {
	:start -> :stop
}`,
			message:  "private constant `x` is never used",
			wantLine: 1,
		},
		{
			name: "interface",
			source: `interface IFoo(data any) (res any)

def Main(start any) (stop any) {
	:start -> :stop
}`,
			message:  "private interface `IFoo` is never used",
			wantLine: 1,
		},
		{
			name: "component",
			source: `def Main(start any) (stop any) {
	:start -> :stop
}

def Foo(data any) (res any) {
	:data -> :res
}`,
			message:  "private component `Foo` is never used",
			wantLine: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pkg := parseTestPackage(t, map[string]string{"main.neva": tt.source})

			err := validateUnused(pkg)

			require.NotNil(t, err)
			require.Equal(t, tt.message, err.Message)
			require.NotNil(t, err.Meta)
			require.Equal(t, "main.neva", err.Meta.Location.Filename)
			require.Equal(t, tt.wantLine, err.Meta.Start.Line)
		})
	}
}

// Every kind of reference the language has counts as a use.
func TestValidateUnusedCountsEveryReferenceKind(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "port type",
			source: `type X int

def Main(start X) (stop any) {
	:start -> :stop
}`,
		},
		{
			name: "struct field and union member",
			source: `type A int
type B int
type S struct { a A }
type U union { B B }

def Main(start S) (stop U) {
	:start -> :stop
}`,
		},
		{
			name: "type argument in type expression and type parameter constraint",
			source: `type X int
type Y int
type Box<T Y> struct { v T }

def Main(start Box<X>) (stop any) {
	:start -> :stop
}`,
		},
		{
			name: "const type and const value referring to another const",
			source: `type X int
const a X = 1
const b X = a

def Main(start any) (stop any) {
	:start -> $b -> :stop
}`,
		},
		{
			name: "union literal in network",
			source: `type U union { A }

def Main(start any) (stop any) {
	:start -> U::A -> :stop
}`,
		},
		{
			name: "union literal in const value",
			source: `type U union { A }
const u U = U::A

def Main(start any) (stop any) {
	:start -> $u -> :stop
}`,
		},
		{
			name: "node component, node type argument, and imported entity",
			source: `import {
	fmt
}

type X int

def Main(start any) (stop any) {
	foo Foo<X>
	println fmt.Println<any>
	---
	:start -> foo -> println -> :stop
}

def Foo<T>(data any) (res any) {
	:data -> :res
}`,
		},
		{
			name: "interface node and DI argument",
			source: `def Main(start any) (stop any) {
	flow Flow{
		handler Handler
	}
	---
	:start -> flow -> :stop
}

def Flow(data any) (res any) {
	handler IHandler
	---
	:data -> handler -> :res
}

interface IHandler(data any) (res any)

def Handler(data any) (res any) {
	:data -> :res
}`,
		},
		{
			name: "bind directive",
			source: `const greeting string = 'hi'

def Main(start any) (stop any) {
	#bind(greeting)
	msg New<string>
	---
	:start -> :stop
}`,
		},
		{
			name: "public entities and Main are roots",
			source: `pub type X int
pub const c int = 1
pub interface IFoo(data any) (res any)
pub def Foo(data any) (res any) {
	:data -> :res
}

def Main(start any) (stop any) {
	:start -> :stop
}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pkg := parseTestPackage(t, map[string]string{"main.neva": tt.source})
			require.Nil(t, validateUnused(pkg))
		})
	}
}

// A type parameter with the same name as a private type does not use that type.
func TestValidateUnusedTypeParamShadowsEntity(t *testing.T) {
	pkg := parseTestPackage(t, map[string]string{"main.neva": `type T int

def Main(start any) (stop any) {
	forward Forward<any>
	---
	:start -> forward -> :stop
}

pub def Forward<T>(data T) (res T) {
	:data -> :res
}`})

	err := validateUnused(pkg)

	require.NotNil(t, err)
	require.Equal(
		t,
		"private type `T` is never used",
		err.Message,
	)
}

// Self-references do not make an entity used.
func TestValidateUnusedIgnoresSelfReference(t *testing.T) {
	pkg := parseTestPackage(t, map[string]string{"main.neva": `type List struct { next maybe<List> }

def Main(start any) (stop any) {
	:start -> :stop
}

def Loop(data any) (res any) {
	loop Loop
	---
	:data -> loop -> :res
}`})

	err := validateUnused(pkg)

	require.NotNil(t, err)
	require.Equal(
		t,
		"private type `List` is never used",
		err.Message,
	)
}

// Usage is direct: an entity referenced only by an unused entity is not reported until that one is removed.
func TestValidateUnusedReportsOnlyDirectlyUnused(t *testing.T) {
	pkg := parseTestPackage(t, map[string]string{"main.neva": `def Main(start any) (stop any) {
	:start -> :stop
}

def Inner(data any) (res any) {
	:data -> :res
}

def Outer(data any) (res any) {
	inner Inner
	---
	:data -> inner -> :res
}`})

	err := validateUnused(pkg)

	require.NotNil(t, err)
	require.Equal(
		t,
		"private component `Outer` is never used",
		err.Message,
	)
}

// Entities are package-scoped, while imports are file-scoped.
func TestValidateUnusedScopes(t *testing.T) {
	t.Run("entity used from another file", func(t *testing.T) {
		pkg := parseTestPackage(t, map[string]string{
			"a.neva": `def Main(start any) (stop any) {
	helper Helper
	---
	:start -> helper -> :stop
}`,
			"b.neva": `def Helper(data any) (res any) {
	:data -> :res
}`,
		})
		require.Nil(t, validateUnused(pkg))
	})

	t.Run("import used only in another file", func(t *testing.T) {
		pkg := parseTestPackage(t, map[string]string{
			"a.neva": `import {
	fmt
}

def Main(start any) (stop any) {
	println fmt.Println<any>
	---
	:start -> println -> :stop
}`,
			"b.neva": `import {
	fmt
}

pub def Foo(data any) (res any) {
	:data -> :res
}`,
		})

		err := validateUnused(pkg)

		require.NotNil(t, err)
		require.Equal(t, "import `fmt` is never used", err.Message)
		require.Equal(t, "b.neva", err.Meta.Location.Filename)
	})
}

// The first problem by file name and then source position is reported.
func TestValidateUnusedIsDeterministic(t *testing.T) {
	files := map[string]string{
		"a.neva": `def Main(start any) (stop any) {
	:start -> :stop
}

type Late int

type Later int`,
		"b.neva": `type Early int`,
	}

	for range 20 {
		err := validateUnused(parseTestPackage(t, files))
		require.NotNil(t, err)
		require.Equal(
			t,
			"private type `Late` is never used",
			err.Message,
		)
	}
}

// An unused private entity explains the rule and shows the code that exports it.
func TestValidateUnusedNoteAndHelp(t *testing.T) {
	pkg := parseTestPackage(t, map[string]string{
		"main.neva": `def Main(start any) (stop any) {
	:start -> :stop
}

def Foo(data any) (res any) {
	:data -> :res
}`,
	})

	err := validateUnused(pkg)

	require.NotNil(t, err)
	require.Equal(t, "private component `Foo` is never used", err.Message)
	require.Equal(t, "Every entity without `pub` must be used in its own package.", err.Note)
	require.Equal(t, []string{"export it: `pub def Foo`", "remove it"}, err.Help)
}
