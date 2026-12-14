package analyzer

import (
	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
)

// validateDuplicateDirectives rejects repeated directive variants.
func validateDuplicateDirectives(directives src.Directives) *compiler.Error {
	seen := make(map[src.DirectiveKind]struct{}, len(directives))
	for i := range directives {
		directive := directives[i]
		kind := directive.Kind()
		if _, ok := seen[kind]; ok {
			return &compiler.Error{
				Message: "directive `#" + string(kind) + "` is used more than once",
				Note:    "Each directive can be used at most once on a component or a node.",
				Help:    []string{"remove the extra `#" + string(kind) + "`"},
				Meta:    &directive.Meta,
			}
		}
		seen[kind] = struct{}{}
	}

	return nil
}
