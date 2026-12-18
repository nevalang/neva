package analyzer

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// This file holds diagnostics for names that do not resolve: unknown entities,
// packages, nodes, and ports. Lower layers return typed data (src.LookupError)
// and the analyzer words the error where the name is used.

// entityKindWord is the user-facing noun for an entity kind.
func entityKindWord(kind src.EntityKind) string {
	switch kind {
	case src.ComponentEntity:
		return "component"
	case src.InterfaceEntity:
		return "interface"
	case src.ConstEntity:
		return "constant"
	case src.TypeEntity:
		return "type"
	}
	return "entity"
}

// entityLookupError words a failed scope lookup of the entity reference ref.
// usage is the noun the use site implies, such as "component" or "constant";
// it is used when the entity does not exist.
func entityLookupError(
	err error,
	ref core.EntityRef, //nolint:gocritic // value is read-only here.
	usage string,
) *compiler.Error {
	var lookupErr *src.LookupError
	if !errors.As(err, &lookupErr) {
		return &compiler.Error{Message: err.Error(), Meta: &ref.Meta}
	}

	nameMeta := entityRefNameMeta(ref)
	pkgMeta := entityRefPkgMeta(ref)

	switch lookupErr.Kind {
	case src.LookupUnknownImport:
		return &compiler.Error{
			Message: fmt.Sprintf("package %#q is not imported", lookupErr.Name),
			Note:    "A package must be imported before its entities can be used.",
			Meta:    &pkgMeta,
		}
	case src.LookupUnknownPackage:
		return &compiler.Error{
			Message: fmt.Sprintf("package %#q does not exist", lookupErr.Name),
			Meta:    &pkgMeta,
		}
	case src.LookupNotPublic:
		return &compiler.Error{
			Message: fmt.Sprintf(
				"%s %#q is not public in package %#q",
				entityKindWord(lookupErr.Found), ref.Name, ref.Pkg,
			),
			Note: "Only public entities can be used from other packages.",
			Meta: &nameMeta,
		}
	case src.LookupWrongKind:
		return &compiler.Error{
			Message: fmt.Sprintf(
				"%#q is a %s, not a %s",
				ref.String(), entityKindWord(lookupErr.Found), usage,
			),
			Meta: &nameMeta,
		}
	case src.LookupUnknownEntity:
		message := fmt.Sprintf("%s %#q is not defined", usage, ref.Name)
		if ref.Pkg != "" {
			message += fmt.Sprintf(" in package %#q", ref.Pkg)
		}
		return &compiler.Error{
			Message: message,
			Meta:    &nameMeta,
		}
	}

	return &compiler.Error{Message: err.Error(), Meta: &ref.Meta}
}

// unknownNodeError reports a port address whose node is not declared.
func unknownNodeError(portAddr src.PortAddr) *compiler.Error { //nolint:gocritic // read-only.
	meta := portAddrNodeMeta(portAddr)
	return &compiler.Error{
		Message: fmt.Sprintf("node %#q is not defined", portAddr.Node),
		Meta:    &meta,
	}
}

// unknownPortError reports a port address whose port the node does not have.
// owner is where the port was looked up, such as "node `println`" or "this component".
// kindWord is "inport" or "outport".
func unknownPortError(
	portAddr src.PortAddr, //nolint:gocritic // read-only.
	owner, kindWord string,
) *compiler.Error {
	meta := portAddrPortMeta(portAddr)
	return &compiler.Error{
		Message: fmt.Sprintf("%s has no %s %#q", owner, kindWord, portAddr.Port),
		Meta:    &meta,
	}
}

// subMeta returns the meta of a token inside meta's single-line text, given as
// a rune offset and length. The original meta is returned when the text is unknown.
func subMeta(meta core.Meta, offset, length int) core.Meta { //nolint:gocritic // value copy is intended.
	if meta.Text == "" || meta.Start.Line == 0 {
		return meta
	}
	start := meta.Start
	start.Column += offset
	stop := start
	stop.Column += length
	meta.Start = start
	meta.Stop = stop
	return meta
}

func entityRefPkgMeta(ref core.EntityRef) core.Meta { //nolint:gocritic // read-only.
	if ref.Pkg == "" || !strings.HasPrefix(ref.Meta.Text, ref.Pkg+".") {
		return ref.Meta
	}
	return subMeta(ref.Meta, 0, utf8.RuneCountInString(ref.Pkg))
}

func entityRefNameMeta(ref core.EntityRef) core.Meta { //nolint:gocritic // read-only.
	if ref.Meta.Text != ref.String() {
		return ref.Meta
	}
	offset := 0
	if ref.Pkg != "" {
		offset = utf8.RuneCountInString(ref.Pkg) + 1
	}
	return subMeta(ref.Meta, offset, utf8.RuneCountInString(ref.Name))
}

func portAddrNodeMeta(portAddr src.PortAddr) core.Meta { //nolint:gocritic // read-only.
	if !strings.HasPrefix(portAddr.Meta.Text, portAddr.Node) {
		return portAddr.Meta
	}
	return subMeta(portAddr.Meta, 0, utf8.RuneCountInString(portAddr.Node))
}

func portAddrPortMeta(portAddr src.PortAddr) core.Meta { //nolint:gocritic // read-only.
	text := portAddr.Meta.Text
	colon := strings.Index(text, ":")
	if colon < 0 || !strings.HasPrefix(text[colon+1:], portAddr.Port) {
		return portAddr.Meta
	}
	return subMeta(portAddr.Meta, utf8.RuneCountInString(text[:colon+1]), utf8.RuneCountInString(portAddr.Port))
}
