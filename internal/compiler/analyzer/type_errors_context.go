package analyzer

import (
	"fmt"
	"strings"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// This file holds what the type-error wording needs to know about the program:
// how senders, receivers and constants are written in the source, and the
// context of a node's type arguments.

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

// firstMeta returns the first location that is known.
func firstMeta(metas ...core.Meta) core.Meta {
	for _, meta := range metas {
		if hasMeta(meta) {
			return meta
		}
	}
	return core.Meta{}
}

// nodeTypeArgsError words a failure to apply a node's type arguments to the
// type parameters of the component or interface it instantiates.
func nodeTypeArgsError(err error, entityKind src.EntityKind, node *src.Node, params []ts.Param) *compiler.Error {
	chain := typeErrorChain(err)
	if len(chain) > 0 && chain[0].Kind == ts.ErrInstArgsCount && chain[0].Name == "" {
		return nodeTypeArgsCountError(chain[0], entityKind, node, params)
	}

	// A rejected type argument is located by its type parameter.
	fallback := firstMeta(node.EntityRef.Meta, node.Meta)
	if len(chain) > 0 && chain[0].Kind == ts.ErrIncompatArg {
		for i := range params {
			if params[i].Name == chain[0].Name && i < len(node.TypeArgs) {
				fallback = firstMeta(node.TypeArgs[i].Meta, fallback)
			}
		}
	}

	return typeResolutionError(err, fallback)
}

// nodeTypeArgsCountError words a node that gives too few or too many type arguments.
func nodeTypeArgsCountError(
	cause *ts.Error,
	entityKind src.EntityKind,
	node *src.Node,
	params []ts.Param,
) *compiler.Error {
	word := "component"
	if entityKind == src.InterfaceEntity {
		word = "interface"
	}
	ref := node.EntityRef.String()
	got, want := cause.GotCount, cause.WantCount

	// Too many: point at the first extra argument. Otherwise at the name.
	meta := firstMeta(node.EntityRef.Meta, node.Meta)
	if got > want && want < len(node.TypeArgs) {
		meta = firstMeta(node.TypeArgs[want].Meta, meta)
	}

	names := make([]string, 0, len(params))
	for i := range params {
		names = append(names, params[i].Name)
	}

	return &compiler.Error{
		Message: fmt.Sprintf("%s %#q takes %s, but %d were given", word, ref, plural(want, "type argument"), got),
		Note:    fmt.Sprintf("A generic %s needs one type argument for each of its type parameters.", word),
		Help: []string{
			fmt.Sprintf("write the type arguments in angle brackets: `%s<%s>`", ref, strings.Join(names, ", ")),
		},
		Meta: &meta,
	}
}
