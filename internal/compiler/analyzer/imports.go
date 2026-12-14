package analyzer

import (
	"sort"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
)

const (
	builtinImportMessage = "package `builtin` is imported explicitly"
	builtinImportNote    = "Builtin entities are available in every file without an import."
)

// validateFileImports rejects explicit imports of std:builtin.
// The compiler injects that import itself, so user code must not repeat it.
func validateFileImports(imports map[string]src.Import) *compiler.Error {
	aliases := make([]string, 0, len(imports))
	for alias := range imports {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases) // deterministic diagnostics

	for _, alias := range aliases {
		imp := imports[alias]
		if imp.Module == "std" && imp.Package == "builtin" {
			return &compiler.Error{
				Message: builtinImportMessage,
				Note:    builtinImportNote,
				Help:    []string{"remove `builtin` from the imports"},
				Meta:    &imp.Meta,
			}
		}
	}

	return nil
}
