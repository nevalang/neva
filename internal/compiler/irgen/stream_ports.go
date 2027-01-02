// This file collects stream contracts from component declarations before
// flattening erases their boundaries. Generic frame-routing ports stay unmarked.

package irgen

import (
	"github.com/nevalang/neva/internal/compiler/ir"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// collectStreamPorts marks each used slot declared as stream or a named alias.
// A generic port T instantiated with stream<T> can still route one frame at a
// time, so instantiation does not introduce a stream contract.
//
//nolint:gocritic // Scope and type expressions are AST values.
func collectStreamPorts(ports map[string]ast.Port, scope ast.Scope, addrs []ir.PortAddr, result map[ir.PortAddr]struct{}) {
	for _, addr := range addrs {
		if declaresStream(ports[addr.Port].TypeExpr, scope) {
			result[addr] = struct{}{}
		}
	}
}

// declaresStream follows outer type aliases to builtin stream without resolving
// its structural union body or walking inside a field or a type argument.
//
//nolint:gocritic // Scope and type expressions are AST values.
func declaresStream(expr ts.Expr, scope ast.Scope) bool {
	seen := make(map[core.Location]map[string]bool)
	for expr.Inst != nil {
		ref := expr.Inst.Ref
		entity, loc, err := scope.Entity(ref)
		if err != nil || entity.Type.BodyExpr == nil {
			return false
		}
		if ref.Name == "stream" && loc.Package == "builtin" && loc.ModRef.Path == "std" {
			return true
		}
		if seen[loc] == nil {
			seen[loc] = make(map[string]bool)
		}
		if seen[loc][ref.Name] {
			return false
		}
		seen[loc][ref.Name] = true
		expr = *entity.Type.BodyExpr
		scope = scope.Relocate(loc)
	}
	return false
}
