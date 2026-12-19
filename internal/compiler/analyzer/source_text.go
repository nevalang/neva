package analyzer

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
)

// This file renders parts of the program the way users write them in source,
// for use in compiler errors: types, port addresses, senders, and constants.

// portAddrText renders a port address the way users write it:
// `:start` for ports of the component itself and `node:port[0]` for others.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func portAddrText(addr src.PortAddr) string {
	text := addr.String()
	if addr.Node == "in" || addr.Node == "out" {
		return strings.TrimPrefix(text, addr.Node)
	}
	return text
}

// describePort names the kind of the port and quotes its address,
// e.g. "outport `println:err`". Inside a network the inports of the component
// itself are senders and its outports are receivers, but users know them
// as inports and outports of the component.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func describePort(addr src.PortAddr, asSender bool) string {
	kind := "inport"
	if addr.Node == "out" || (addr.Node != "in" && asSender) {
		kind = "outport"
	}
	return fmt.Sprintf("%s %#q", kind, portAddrText(addr))
}

// exprString renders a type, where nil stands for "no type", i.e. any.
func exprString(expr *ts.Expr) string {
	if expr == nil {
		return "any"
	}
	return typeText(*expr)
}

// typeText renders a resolved type the way it is written in the source, so
// that a struct is `struct { age int }` and not just its braces.
//
//nolint:gocritic // Expr is a value object throughout the type system.
func typeText(expr ts.Expr) string {
	switch {
	case expr.Inst != nil:
		return instTypeText(expr.Inst)
	case expr.Lit != nil && expr.Lit.Struct != nil:
		return structTypeText(expr.Lit.Struct)
	case expr.Lit != nil && expr.Lit.Union != nil:
		return unionTypeText(expr.Lit.Union)
	}
	return expr.String()
}

func instTypeText(inst *ts.InstExpr) string {
	if len(inst.Args) == 0 {
		return inst.Ref.String()
	}
	args := make([]string, 0, len(inst.Args))
	for i := range inst.Args {
		args = append(args, typeText(inst.Args[i]))
	}
	return fmt.Sprintf("%s<%s>", inst.Ref.String(), strings.Join(args, ", "))
}

func structTypeText(fields map[string]ts.Expr) string {
	if len(fields) == 0 {
		return "struct {}"
	}
	parts := make([]string, 0, len(fields))
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		parts = append(parts, name+" "+typeText(fields[name]))
	}
	return "struct { " + strings.Join(parts, ", ") + " }"
}

func unionTypeText(tags map[string]*ts.Expr) string {
	if len(tags) == 0 {
		return "union {}"
	}
	parts := make([]string, 0, len(tags))
	for _, name := range slices.Sorted(maps.Keys(tags)) {
		if payload := tags[name]; payload != nil {
			parts = append(parts, name+" "+typeText(*payload))
		} else {
			parts = append(parts, name)
		}
	}
	return "union { " + strings.Join(parts, ", ") + " }"
}

// senderText renders a sender as written in the source.
//
//nolint:gocritic // Meta, AST nodes and type expressions are value objects throughout the analyzer.
func senderText(sender src.ConnectionSender) string {
	switch {
	case sender.Const != nil && sender.Const.Value.Message != nil && sender.Const.Value.Message.Meta.Text != "":
		return sender.Const.Value.Message.Meta.Text
	case sender.Const != nil && sender.Const.Value.Ref != nil:
		return sender.Const.Value.Ref.String()
	case sender.PortAddr != nil:
		return portAddrText(*sender.PortAddr) + selectorsText(sender.StructSelector)
	}
	return sender.String()
}

// selectorsText renders struct selectors as `.a.b`.
func selectorsText(selectors []string) string {
	var text strings.Builder
	for _, selector := range selectors {
		text.WriteString("." + selector)
	}
	return text.String()
}

// constValueText renders a constant value as written in the source.
func constValueText(value *src.ConstValue) string {
	if value.Message != nil && value.Message.Meta.Text != "" {
		return value.Message.Meta.Text
	}
	return value.String()
}
