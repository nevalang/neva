package analyzer

import (
	"fmt"
	"strings"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// fieldNodeInfo stores the static field path from `#bind` and the resolved
// result type argument `T` for a validated builtin `Field<T>` node.
type fieldNodeInfo struct {
	path    []string
	resType ts.Expr
}

// constRefKey uniquely identifies a constant definition across modules and
// packages so `#bind` path resolution can detect reference cycles.
type constRefKey struct {
	loc  core.Location
	name string
}

// isBuiltinFieldNode reports whether node refers to std/builtin.Field.
func isBuiltinFieldNode(node *src.Node, loc core.Location) bool {
	return node.EntityRef.Name == "Field" &&
		loc.ModRef.Path == "std" &&
		loc.Package == "builtin"
}

// analyzeFieldNode validates a builtin `Field<T>` node's `#bind(path)`
// directive and returns its resolved field path and result type `T`.
func (a Analyzer) analyzeFieldNode(
	nodeName string,
	node *src.Node,
	resolvedNodeArgs []ts.Expr,
	//nolint:gocritic // Analyzer passes scopes by value consistently.
	scope src.Scope,
) (*fieldNodeInfo, *compiler.Error) {
	bind, hasBind := node.Directives.Find(src.DirectiveKindBind)
	if !hasBind {
		return nil, &compiler.Error{
			Message: fmt.Sprintf("node %#q uses `Field` without a field path", nodeName),
			Note:    "`Field` needs `#bind(path)` with a `list<string>` constant naming the fields to read.",
			Help: []string{
				"add `#bind(path)` to the node",
				"use dot notation `-> .field ->` instead",
			},
			Meta: &node.Meta,
		}
	}

	path, err := a.resolveFieldPathConst(
		bind.Bind.ConstRef,
		bind.Bind.ConstRef,
		scope,
		&bind.Meta,
		map[constRefKey]struct{}{},
	)
	if err != nil {
		return nil, err
	}

	if len(resolvedNodeArgs) != 1 {
		return nil, compiler.NewInternalError(
			"builtin Field node %q has %d type arguments", nodeName, len(resolvedNodeArgs),
		)
	}

	return &fieldNodeInfo{
		path:    path,
		resType: resolvedNodeArgs[0],
	}, nil
}

// resolveFieldPathConst resolves a `#bind(path)` constant reference to a
// non-empty list of field names.
func (a Analyzer) resolveFieldPathConst(
	//nolint:gocritic // EntityRef is a small AST value passed by value across analyzer helpers.
	ref core.EntityRef,
	//nolint:gocritic // Original reference is kept for user-facing error messages.
	origRef core.EntityRef,
	//nolint:gocritic // Analyzer passes scopes by value consistently.
	scope src.Scope,
	directiveMeta *core.Meta,
	visited map[constRefKey]struct{},
) ([]string, *compiler.Error) {
	constant, loc, err := scope.GetConst(ref)
	if err != nil {
		return nil, entityLookupError(err, &ref, "constant", src.ConstEntity)
	}

	key := constRefKey{loc: loc, name: ref.Name}
	if _, seen := visited[key]; seen {
		return nil, &compiler.Error{
			Message: fmt.Sprintf("bound constant %#q refers to itself", origRef.String()),
			Note:    "A constant referenced by `#bind` must resolve to a concrete value, not a cycle.",
			Meta:    directiveMeta,
		}
	}
	visited[key] = struct{}{}

	constScope := scope.Relocate(loc)
	if constant.Value.Ref != nil {
		return a.resolveFieldPathConst(*constant.Value.Ref, origRef, constScope, directiveMeta, visited)
	}

	if constant.Value.Message == nil || constant.Value.Message.List == nil {
		return nil, invalidFieldPathConstError(&origRef, directiveMeta)
	}

	if len(constant.Value.Message.List) == 0 {
		return nil, &compiler.Error{
			Message: fmt.Sprintf("bound constant %#q for `Field` is an empty list", origRef.String()),
			Note:    "`Field` expects `#bind(path)` to reference a non-empty `list<string>` constant.",
			Help:    []string{"add at least one field name to the list"},
			Meta:    directiveMeta,
		}
	}

	path := make([]string, 0, len(constant.Value.Message.List))
	for i := range constant.Value.Message.List {
		segment, err := a.resolveFieldPathSegment(
			&constant.Value.Message.List[i],
			&origRef,
			constScope,
			directiveMeta,
			map[constRefKey]struct{}{},
		)
		if err != nil {
			return nil, err
		}
		path = append(path, segment)
	}

	return path, nil
}

// resolveFieldPathSegment resolves one element of a `#bind` field-path list to a string.
func (a Analyzer) resolveFieldPathSegment(
	value *src.ConstValue,
	origRef *core.EntityRef,
	//nolint:gocritic // Analyzer passes scopes by value consistently.
	scope src.Scope,
	directiveMeta *core.Meta,
	visited map[constRefKey]struct{},
) (string, *compiler.Error) {
	if value.Ref != nil {
		constant, loc, err := scope.GetConst(*value.Ref)
		if err != nil {
			return "", entityLookupError(err, value.Ref, "constant", src.ConstEntity)
		}

		key := constRefKey{loc: loc, name: value.Ref.Name}
		if _, seen := visited[key]; seen {
			return "", &compiler.Error{
				Message: fmt.Sprintf("bound constant %#q refers to itself", origRef.String()),
				Note:    "A constant referenced by `#bind` must resolve to a concrete value, not a cycle.",
				Meta:    directiveMeta,
			}
		}
		visited[key] = struct{}{}

		return a.resolveFieldPathSegment(
			&constant.Value,
			origRef,
			scope.Relocate(loc),
			directiveMeta,
			visited,
		)
	}

	if value.Message == nil || value.Message.Str == nil {
		return "", invalidFieldPathConstError(origRef, directiveMeta)
	}

	return *value.Message.Str, nil
}

// invalidFieldPathConstError builds the error reported when a `#bind` constant
// for `Field` does not resolve to a list of string field names.
func invalidFieldPathConstError(origRef *core.EntityRef, meta *core.Meta) *compiler.Error {
	return &compiler.Error{
		Message: fmt.Sprintf("bound constant %#q for `Field` is not a list of strings", origRef.String()),
		Note:    "`Field` expects `#bind(path)` to reference a non-empty `list<string>` constant.",
		Meta:    meta,
	}
}

// fieldDataReceiverInfo returns the validated `Field<T>` metadata if portAddr
// targets a builtin `Field` node's `:data` inport, or nil otherwise.
func fieldDataReceiverInfo(
	portAddr *src.PortAddr,
	nodesIfaces map[string]foundInterface,
) *fieldNodeInfo {
	if portAddr == nil {
		return nil
	}
	nodeIface, ok := nodesIfaces[portAddr.Node]
	if !ok || nodeIface.fieldNode == nil {
		return nil
	}
	if portAddr.Port != "" && portAddr.Port != "data" {
		return nil
	}
	return nodeIface.fieldNode
}

// validateFieldDataReceiverPort checks that every sender into `Field:data` has
// the fields named by `#bind(path)` and that the selected field's type is
// compatible with `Field`'s type argument `T`.
func (a Analyzer) validateFieldDataReceiverPort(
	portAddr *src.PortAddr,
	analyzedSenders []src.ConnectionSender,
	resolvedSenderTypes []*ts.Expr,
	info *fieldNodeInfo,
	//nolint:gocritic // Analyzer passes scopes by value consistently.
	scope src.Scope,
) *compiler.Error {
	fieldPath := strings.Join(info.path, ".")

	for senderIndex, resolvedSenderType := range resolvedSenderTypes {
		meta := firstMeta(analyzedSenders[senderIndex].Meta, portAddr.Meta)

		fieldType, err := a.getSelectorsSenderType(
			*resolvedSenderType,
			info.path,
			scope,
			&meta,
		)
		if err != nil {
			return err
		}

		if subErr := a.resolver.IsSubtypeOf(fieldType, info.resType, scope); subErr != nil {
			mismatch := typeMismatchError(subErr, &mismatchContext{
				meta:     meta,
				from:     fieldPath,
				to:       portAddr.Node + ":res",
				fromType: fieldType,
				toType:   info.resType,
				fromNoun: "the field",
				toNoun:   "`Field`",
				verb:     "read as",
				contextNote: fmt.Sprintf(
					"Node %#q reads field %#q, whose type must be compatible with `Field`'s type argument %#q.",
					portAddr.Node, fieldPath, typeText(&info.resType),
				),
			})
			mismatch.Help = []string{
				fmt.Sprintf("change the node's type argument to `Field<%s>`", typeText(&fieldType)),
				fmt.Sprintf("use dot notation `-> .%s ->` instead", fieldPath),
			}
			return mismatch
		}
	}

	return nil
}
