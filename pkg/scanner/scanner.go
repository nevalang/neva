package scanner

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/tliron/commonlog"

	"github.com/nevalang/neva/internal/builder"
	"github.com/nevalang/neva/internal/compiler"
	"github.com/nevalang/neva/internal/compiler/analyzer"
	"github.com/nevalang/neva/internal/compiler/parser"
	src "github.com/nevalang/neva/pkg/ast"
)

// WorkspaceScanner runs the compiler frontend and analyzer for a workspace and
// returns an analyzed source build snapshot.
type WorkspaceScanner struct {
	fe       compiler.Frontend
	analyzer analyzer.Analyzer
	logger   commonlog.Logger
}

// FullScan processes and analyzes a Neva workspace.
//
//nolint:gocritic,nonamedreturns // gocritic: TODO(strict-lint phase 1). Named results let the deferred recover report a panic.
func (s WorkspaceScanner) FullScan(
	ctx context.Context,
	workspacePath string,
) (build src.Build, found bool, scanErr *Error) {
	// A compiler panic must not take down the language server.
	defer func() {
		if recovered := recover(); recovered != nil {
			internalErr := compiler.NewInternalErrorFromPanic(recovered)
			build, found, scanErr = src.Build{}, true, wrapCompilerError(internalErr)
		}
	}()

	feResult, err := s.fe.Process(ctx, workspacePath)
	if err != nil {
		return src.Build{}, false, wrapCompilerError(err)
	}

	if isParentPath(workspacePath, feResult.Path) {
		s.logger.Debug(
			"nevalang module found but not part of workspace",
			"path", feResult.Path, "workspacePath", workspacePath,
		)
		return src.Build{}, false, nil
	}

	s.logger.Debug("nevalang module found in workspace", "path", feResult.Path)

	// Frontend derives feResult.MainPkg from the input path (often "." for module
	// root scans). For workspace indexing we intentionally analyze as library
	// (empty main package) so LSP build snapshots are not coupled to executable
	// Main-package validation.
	aBuild, err := s.analyzer.Analyze(feResult.ParsedBuild, "")
	if err != nil {
		return src.Build{}, true, wrapCompilerError(err)
	}

	return aBuild, true, nil
}

func isParentPath(parent, child string) bool {
	parent = filepath.Clean(parent)
	child = filepath.Clean(child)

	rel, err := filepath.Rel(parent, child)
	if err != nil {
		panic(err)
	}
	if rel == "." {
		return false
	}

	return !strings.HasPrefix(rel, "..")
}

// New constructs WorkspaceScanner from compiler frontend dependencies.
func New(
	builder builder.Builder,
	parser parser.Parser,
	analyzer analyzer.Analyzer,
	logger commonlog.Logger,
) WorkspaceScanner {
	return WorkspaceScanner{
		fe:       compiler.NewFrontend(builder, parser),
		analyzer: analyzer,
		logger:   logger,
	}
}
