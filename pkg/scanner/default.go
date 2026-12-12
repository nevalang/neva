package scanner

import (
	"github.com/tliron/commonlog"

	"github.com/nevalang/neva/internal/builder"
	"github.com/nevalang/neva/internal/compiler/analyzer"
	"github.com/nevalang/neva/internal/compiler/parser"
	"github.com/nevalang/neva/internal/compiler/typesystem"
)

// NewWithDefaults creates a WorkspaceScanner with default compiler frontend dependencies.
func NewWithDefaults(logger commonlog.Logger) (WorkspaceScanner, error) {
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	p := parser.New()

	terminator := typesystem.Terminator{}
	checker := typesystem.MustNewSubtypeChecker(terminator)
	resolver := typesystem.MustNewResolver(typesystem.Validator{}, checker, terminator)

	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	b, err := builder.New(p)
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return WorkspaceScanner{}, err
	}

	return New(b, p, analyzer.MustNew(resolver), logger), nil
}

// MustNewWithDefaults creates a WorkspaceScanner with default dependencies and panics on error.
func MustNewWithDefaults(logger commonlog.Logger) WorkspaceScanner {
	scnr, err := NewWithDefaults(logger)
	if err != nil {
		panic(err)
	}
	return scnr
}
