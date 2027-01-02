package compiler

import (
	"context"

	"github.com/nevalang/neva/internal/compiler/ir"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

type (
	Builder interface {
		Build(ctx context.Context, workdir string) (RawBuild, string, *Error)
	}

	RawBuild struct {
		Modules     map[core.ModuleRef]RawModule
		EntryModRef core.ModuleRef
	}
)

type (
	Parser interface {
		ParseModules(rawMods map[core.ModuleRef]RawModule) (map[core.ModuleRef]src.Module, *Error)
	}
	RawModule struct {
		Packages map[string]RawPackage
		Manifest src.ModuleManifest
	}
	RawPackage map[string][]byte
)

type Analyzer interface {
	Analyze(mod src.Build, mainPkgName string) (src.Build, *Error)
}

type Desugarer interface {
	Desugar(build src.Build) (src.Build, error)
}

type Irgen interface {
	Generate(build src.Build, mainPkgName string) (*ir.Program, error)
	GenerateForComponent(build src.Build, pkgName, componentName string) (*ir.Program, error)
}

// Backend emits artifacts without modifying the IR supplied by the compiler.
type Backend interface {
	EmitExecutable(dst string, prog *ir.Program, trace bool) error
	EmitLibrary(dst string, exports []LibraryExport, trace bool) error
}

type LibraryExport struct {
	Program   *ir.Program
	Name      string
	Scope     src.Scope // Lexical scope of the exported component's port types.
	Component src.Component
}
