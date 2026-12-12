// Package scanner provides WorkspaceScanner, which runs the compiler frontend
// and analyzer for a Neva workspace and returns an analyzed ast.Build snapshot.
//
// The snapshot is not specific to any consumer. Tools such as the language
// server or the visual editor project it for their own needs (see pkg/view);
// this package must not depend on those projections.
package scanner
