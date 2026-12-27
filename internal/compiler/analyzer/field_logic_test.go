package analyzer

import (
	"testing"

	"github.com/nevalang/neva/internal/compiler"
	"github.com/nevalang/neva/internal/compiler/parser"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

// fieldTestBuild parses mainSrc against a minimal std/builtin stub containing
// Field<T> and primitive types for analyzer unit tests.
func fieldTestBuild(t *testing.T, mainSrc string) src.Build {
	t.Helper()

	modRef := core.ModuleRef{Path: "@"}
	stdModRef := core.ModuleRef{Path: "std", Version: pkg.Version}

	parsedMain, err := parser.New().ParseFiles(modRef, "main", map[string][]byte{
		"main": []byte(mainSrc),
	})
	require.Nil(t, err)

	parsedBuiltin, err := parser.New().ParseFiles(stdModRef, "builtin", map[string][]byte{
		"core": []byte(`
#extern(field)
pub def Field<T>(data struct {}) (res T)
`),
	})
	require.Nil(t, err)

	parsedBuiltin["types"] = src.File{
		Entities: map[string]src.Entity{
			"any":    {IsPublic: true, Kind: src.TypeEntity, Type: ts.Def{}},
			"bool":   {IsPublic: true, Kind: src.TypeEntity, Type: ts.Def{}},
			"int":    {IsPublic: true, Kind: src.TypeEntity, Type: ts.Def{}},
			"string": {IsPublic: true, Kind: src.TypeEntity, Type: ts.Def{}},
			"list": {
				IsPublic: true,
				Kind:     src.TypeEntity,
				Type: ts.Def{
					Params: []ts.Param{{
						Name:   "T",
						Constr: ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "any"}}},
					}},
				},
			},
		},
	}

	return src.Build{
		EntryModRef: modRef,
		Modules: map[core.ModuleRef]src.Module{
			modRef: {
				Manifest: src.ModuleManifest{LanguageVersion: pkg.Version},
				Packages: map[string]src.Package{
					"main": parsedMain,
				},
			},
			stdModRef: {
				Manifest: src.ModuleManifest{LanguageVersion: pkg.Version},
				Packages: map[string]src.Package{
					"builtin": parsedBuiltin,
				},
			},
		},
	}
}

// leafCompilerError unwraps empty wrapper frames to return the root diagnostic.
func leafCompilerError(err *compiler.Error) *compiler.Error {
	for err != nil && err.Message == "" && err.Unwrap() != nil {
		err = err.Unwrap()
	}
	return err
}

func TestFieldTypeMismatchRejected(t *testing.T) {
	source := `
type User struct {
	name string
}

const path list<string> = ['name']

pub def Read(user User) (res int) {
	#bind(path)
	field Field<int>
	---
	:user -> field:data
	field:res -> :res
}
`
	build := fieldTestBuild(t, source)
	_, err := testAnalyzer(t).Analyze(build, "")
	requireError(t, leafCompilerError(err),
		"`name` (`string`) can't be read as `field:res` (`int`)",
		"Node `field` reads field `name`, whose type must be compatible with `Field`'s type argument `int`.",
		"change the node's type argument to `Field<string>`",
		"use dot notation `-> .name ->` instead",
	)
}

func TestFieldValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		message string
		note    string
		help    []string
	}{
		{
			name: "nested field type mismatch",
			source: `
type Pet struct {
	name string
}

type User struct {
	pet Pet
}

const path list<string> = ['pet', 'name']

pub def Read(user User) (res int) {
	#bind(path)
	field Field<int>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "`pet.name` (`string`) can't be read as `field:res` (`int`)",
			note:    "Node `field` reads field `pet.name`, whose type must be compatible with `Field`'s type argument `int`.",
			help: []string{
				"change the node's type argument to `Field<string>`",
				"use dot notation `-> .pet.name ->` instead",
			},
		},
		{
			name: "chained connection with omitted port name",
			source: `
type User struct {
	name string
}

const path list<string> = ['name']

pub def Read(user User) (res int) {
	#bind(path)
	field Field<int>
	---
	:user -> field -> :res
}
`,
			message: "`name` (`string`) can't be read as `field:res` (`int`)",
			note:    "Node `field` reads field `name`, whose type must be compatible with `Field`'s type argument `int`.",
			help: []string{
				"change the node's type argument to `Field<string>`",
				"use dot notation `-> .name ->` instead",
			},
		},
		{
			name: "fan-in with one mismatched sender",
			source: `
type Good struct {
	name string
}

type Bad struct {
	name int
}

const path list<string> = ['name']

pub def Read(a Good, b Bad) (res string) {
	#bind(path)
	field Field<string>
	---
	[:a, :b] -> field:data
	field:res -> :res
}
`,
			message: "`name` (`int`) can't be read as `field:res` (`string`)",
			note:    "Node `field` reads field `name`, whose type must be compatible with `Field`'s type argument `string`.",
			help: []string{
				"change the node's type argument to `Field<int>`",
				"use dot notation `-> .name ->` instead",
			},
		},
		{
			name: "missing field",
			source: `
type User struct {
	name string
}

const path list<string> = ['age']

pub def Read(user User) (res int) {
	#bind(path)
	field Field<int>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "type `struct { name string }` has no field `age`",
			help:    []string{"use one of the fields: `name`"},
		},
		{
			name: "nested missing field",
			source: `
type Pet struct {
	name string
}

type User struct {
	pet Pet
}

const path list<string> = ['pet', 'age']

pub def Read(user User) (res int) {
	#bind(path)
	field Field<int>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "type `struct { name string }` has no field `age`",
			help:    []string{"use one of the fields: `name`"},
		},
		{
			name: "non-struct intermediate field",
			source: `
type User struct {
	name string
}

const path list<string> = ['name', 'sub']

pub def Read(user User) (res string) {
	#bind(path)
	field Field<string>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "can't select field `sub`: type `string` is not a struct",
			note:    "A field selector reads a field of a struct, so the value before it must be a struct.",
		},
		{
			name: "non-struct input",
			source: `
const path list<string> = ['name']

pub def Read(x int) (res string) {
	#bind(path)
	field Field<string>
	---
	:x -> field:data
	field:res -> :res
}
`,
			message: "`:x` (`int`) can't be sent to `field:data` (`struct {}`)",
		},
		{
			name: "missing bind directive",
			source: `
type User struct {
	name string
}

pub def Read(user User) (res string) {
	field Field<string>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "node `field` uses `Field` without a field path",
			note:    "`Field` needs `#bind(path)` with a `list<string>` constant naming the fields to read.",
			help: []string{
				"add `#bind(path)` to the node",
				"use dot notation `-> .field ->` instead",
			},
		},
		{
			name: "missing bind directive on DI argument node",
			source: `
type User struct {
	name string
}

interface IHandler(data User) (res string)

def Wrap(data User) (res string) {
	handler IHandler
	---
	:data -> handler -> :res
}

pub def Read(user User) (res string) {
	wrap Wrap{Field<string>}
	---
	:user -> wrap -> :res
}
`,
			message: "node `handler` uses `Field` without a field path",
			note:    "`Field` needs `#bind(path)` with a `list<string>` constant naming the fields to read.",
			help: []string{
				"add `#bind(path)` to the node",
				"use dot notation `-> .field ->` instead",
			},
		},
		{
			name: "empty bind path",
			source: `
type User struct {
	name string
}

const path list<string> = []

pub def Read(user User) (res string) {
	#bind(path)
	field Field<string>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "bound constant `path` for `Field` is an empty list",
			note:    "`Field` expects `#bind(path)` to reference a non-empty `list<string>` constant.",
			help:    []string{"add at least one field name to the list"},
		},
		{
			name: "non-list bind constant",
			source: `
type User struct {
	name string
}

const path string = 'name'

pub def Read(user User) (res string) {
	#bind(path)
	field Field<string>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "bound constant `path` for `Field` is not a list of strings",
			note:    "`Field` expects `#bind(path)` to reference a non-empty `list<string>` constant.",
		},
		{
			name: "list of non-strings bind constant",
			source: `
type User struct {
	name string
}

const path list<int> = [1]

pub def Read(user User) (res string) {
	#bind(path)
	field Field<string>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "bound constant `path` for `Field` is not a list of strings",
			note:    "`Field` expects `#bind(path)` to reference a non-empty `list<string>` constant.",
		},
		{
			name: "undefined bind constant",
			source: `
type User struct {
	name string
}

pub def Read(user User) (res string) {
	#bind(missing)
	field Field<string>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "constant `missing` is not defined",
		},
		{
			name: "generic constrained struct input mismatch",
			source: `
const path list<string> = ['name']

pub def Read<T struct { name string }>(user T) (res int) {
	#bind(path)
	field Field<int>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "`name` (`string`) can't be read as `field:res` (`int`)",
			note:    "Node `field` reads field `name`, whose type must be compatible with `Field`'s type argument `int`.",
			help: []string{
				"change the node's type argument to `Field<string>`",
				"use dot notation `-> .name ->` instead",
			},
		},
		{
			name: "generic constrained output type mismatch",
			source: `
type User struct {
	name string
}

const path list<string> = ['name']

pub def Read<T int>(user User) (res T) {
	#bind(path)
	field Field<T>
	---
	:user -> field:data
	field:res -> :res
}
`,
			message: "`name` (`string`) can't be read as `field:res` (`int`)",
			note:    "Node `field` reads field `name`, whose type must be compatible with `Field`'s type argument `int`.",
			help: []string{
				"change the node's type argument to `Field<string>`",
				"use dot notation `-> .name ->` instead",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			build := fieldTestBuild(t, tt.source)
			_, err := testAnalyzer(t).Analyze(build, "")
			requireError(t, leafCompilerError(err), tt.message, tt.note, tt.help...)
		})
	}
}

func TestFieldValidationValidCases(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "exact type match",
			source: `
type User struct {
	name string
}

const path list<string> = ['name']

pub def Read(user User) (res string) {
	#bind(path)
	field Field<string>
	---
	:user -> field:data
	field:res -> :res
}
`,
		},
		{
			name: "nested path with supertype any",
			source: `
type Pet struct {
	name string
}

type User struct {
	pet Pet
}

const path list<string> = ['pet', 'name']

pub def Read(user User) (res any) {
	#bind(path)
	field Field<any>
	---
	:user -> field -> :res
}
`,
		},
		{
			name: "chained constant ref and element ref",
			source: `
type Pet struct {
	name string
}

type User struct {
	pet Pet
}

const seg string = 'name'
const basePath list<string> = ['pet', seg]
const path list<string> = basePath

pub def Read(user User) (res string) {
	#bind(path)
	field Field<string>
	---
	:user -> field:data
	field:res -> :res
}
`,
		},
		{
			name: "structural subtyping on field result",
			source: `
type Pet struct {
	name string
	age int
}

type User struct {
	pet Pet
}

const path list<string> = ['pet']

pub def Read(user User) (res struct { name string }) {
	#bind(path)
	field Field<struct { name string }>
	---
	:user -> field:data
	field:res -> :res
}
`,
		},
		{
			name: "generic component with matching struct field",
			source: `
const path list<string> = ['val']

pub def Read<T>(item struct { val T }) (res T) {
	#bind(path)
	field Field<T>
	---
	:item -> field:data
	field:res -> :res
}
`,
		},
		{
			name: "local component named Field is not treated as builtin",
			source: `
def Field<T>(data T) (res T) {
	:data -> :res
}

pub def Read(x int) (res int) {
	field Field<int>
	---
	:x -> field -> :res
}
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			build := fieldTestBuild(t, tt.source)
			_, err := testAnalyzer(t).Analyze(build, "")
			require.Nil(t, err)
		})
	}
}
