package golang

import (
	"context"
	"go/format"
	"os"
	"path/filepath"
	"testing"

	"github.com/nevalang/neva/internal/compiler"
	"github.com/nevalang/neva/internal/compiler/analyzer"
	"github.com/nevalang/neva/internal/compiler/desugarer"
	"github.com/nevalang/neva/internal/compiler/irgen"
	"github.com/nevalang/neva/internal/compiler/parser"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg"
	"github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

// Exercise the real library pipeline so file scope and both port directions are covered.
func TestEmitLibraryTypeResolution(t *testing.T) {
	tests := []struct {
		name, declarations, typeName, goType, input, output string
	}{
		{"named_struct", "type EntityRef struct { name string }", "EntityRef", "messages.StructMsg", "in.Data", "res.Struct()"},
		{"alias_chain", "type EntityRef struct { name string }\ntype Alias EntityRef", "Alias", "messages.StructMsg", "in.Data", "res.Struct()"},
		{"imported_struct", "import { @:model }", "model.EntityRef", "messages.StructMsg", "in.Data", "res.Struct()"},
		{"generic_struct", "type Box<T> struct { value T }", "Box<int>", "messages.StructMsg", "in.Data", "res.Struct()"},
		{"recursive_struct", "type Tree struct { children list<Tree> }", "Tree", "messages.StructMsg", "in.Data", "res.Struct()"},
		{"shadowed_builtin", "type int struct { name string }", "int", "messages.StructMsg", "in.Data", "res.Struct()"},
		{"named_int", "type Count int", "Count", "int", "messages.NewIntMsg(int64(in.Data))", "int(res.Int())"},
		{"named_union", "type Result union {\nOk int\nEmpty\n}", "Result", "messages.UnionMsg", "in.Data", "res.Union()"},
		{"int", "", "int", "int", "messages.NewIntMsg(int64(in.Data))", "int(res.Int())"},
		{"string", "", "string", "string", "messages.NewStringMsg(in.Data)", "res.Str()"},
		{"bytes", "", "bytes", "[]byte", "messages.NewBytesMsg(in.Data)", "res.Bytes()"},
		{"bool", "", "bool", "bool", "messages.NewBoolMsg(in.Data)", "res.Bool()"},
		{"float", "", "float", "float64", "messages.NewFloatMsg(in.Data)", "res.Float()"},
		{"struct_literal", "", "struct { name string }", "messages.StructMsg", "in.Data", "res.Struct()"},
		{"any", "", "any", "messages.Msg", "in.Data.(messages.Msg)", "res"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := tt.declarations + "\npub def Echo(data " + tt.typeName + ") (res " + tt.typeName + ") {\n:data -> :res\n}"
			terminator := ts.Terminator{}
			resolver := ts.MustNewResolver(ts.Validator{}, ts.MustNewSubtypeChecker(terminator), terminator)
			desug := desugarer.New(resolver)
			runtimePath, err := filepath.Abs("../../../runtime")
			require.NoError(t, err)
			comp := compiler.New(libraryTypeTestBuilder{source}, parser.New(), &desug,
				analyzer.MustNew(resolver), irgen.New(), NewBackend(runtimePath, NevaDebug{}))
			root := t.TempDir()
			dst := filepath.Join(root, "library")
			require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/library\n\ngo 1.27\n"), 0o600))
			_, err = comp.Compile(t.Context(), compiler.CompilerInput{
				MainPkgPath: ".", OutputPath: dst, Mode: compiler.ModeLibrary,
			})
			require.NoError(t, err)
			generated, err := os.ReadFile(filepath.Join(dst, "exports.go"))
			require.NoError(t, err)
			_, err = format.Source(generated)
			require.NoError(t, err)
			code := string(generated)
			require.Contains(t, code, "Data "+tt.goType)
			require.Contains(t, code, "Res "+tt.goType)
			require.Contains(t, code, "startMsg := "+tt.input+"\n")
			require.Contains(t, code, "out.Res = "+tt.output+"\n")
		})
	}
}

// Unresolvable names must report their port rather than silently using messages.Msg.
func TestMapFieldsRejectsUnresolvedType(t *testing.T) {
	_, err := (Backend{}).mapFields(map[string]ast.Port{
		"data": {TypeExpr: ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "Missing"}}}},
	}, ast.Scope{}, nil)
	require.ErrorContains(t, err, "resolve type of port data")
}

type libraryTypeTestBuilder struct{ source string }

func (b libraryTypeTestBuilder) Build(context.Context, string) (compiler.RawBuild, string, *compiler.Error) {
	entry := core.ModuleRef{Path: "example.com/library"}
	return compiler.RawBuild{
		EntryModRef: entry,
		Modules: map[core.ModuleRef]compiler.RawModule{
			entry: {Manifest: ast.ModuleManifest{LanguageVersion: pkg.Version}, Packages: map[string]compiler.RawPackage{
				".":     {"echo.neva": []byte(b.source)},
				"model": {"types.neva": []byte("pub type EntityRef struct { name string }")},
			}},
			{Path: "std", Version: pkg.Version}: {
				Packages: map[string]compiler.RawPackage{"builtin": {
					"types.neva": []byte("pub type any\npub type int\npub type string\npub type bytes\npub type bool\npub type float\npub type list<T>\npub type dict<T>"),
				}},
				Manifest: ast.ModuleManifest{LanguageVersion: pkg.Version},
			},
		},
	}, ".", nil
}
