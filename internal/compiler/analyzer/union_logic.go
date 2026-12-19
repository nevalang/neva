package analyzer

import (
	"fmt"
	"sort"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

type unionActiveTagInfo struct {
	tag         string
	tagTypeExpr ts.Expr
}

// inferUnionLiteralSenderType validates a union literal payload and derives its concrete tag type.
func (a Analyzer) inferUnionLiteralSenderType(
	unionLiteral *src.UnionLiteral,
	typeFrame map[string]ts.Def,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (ts.Expr, *compiler.Error) {
	unionTypeExpr, err := a.resolveUnionTypeFromLiteral(unionLiteral, typeFrame, scope)
	if err != nil {
		return ts.Expr{}, err
	}

	tagTypeExpr, ok := unionTypeExpr.Lit.Union[unionLiteral.Tag]
	if !ok {
		return ts.Expr{}, noSuchTagError(unionTypeExpr, unionLiteral.Tag, unionLiteral.Meta)
	}

	var literalTagType *ts.Expr
	if unionLiteral.Data != nil {
		if tagTypeExpr == nil {
			meta := constValueMeta(unionLiteral.Data, unionLiteral.Meta)
			return ts.Expr{}, &compiler.Error{
				Message: fmt.Sprintf(
					"tag %#q of union type %#q carries no value, but %#q was given",
					unionLiteral.Tag, unionLiteral.EntityRef.String(), constValueText(unionLiteral.Data),
				),
				Note: "A tag declared without a type can't be given a value.",
				Help: []string{fmt.Sprintf("remove the value: `%s::%s`", unionLiteral.EntityRef.String(), unionLiteral.Tag)},
				Meta: &meta,
			}
		}

		payloadType, err := a.messageLiteralType(unionLiteral.Data, typeFrame, scope)
		if err != nil {
			return ts.Expr{}, err
		}

		if err := a.resolver.IsSubtypeOf(payloadType, *tagTypeExpr, scope); err != nil {
			return ts.Expr{}, typeMismatchError(err, &mismatchContext{
				meta:     constValueMeta(unionLiteral.Data, unionLiteral.Meta),
				from:     constValueText(unionLiteral.Data),
				to:       unionLiteral.Tag,
				fromType: payloadType,
				toType:   *tagTypeExpr,
				fromNoun: "the value",
				toNoun:   "the tag",
				verb:     "used as the value of tag",
			})
		}

		literalTagType = &payloadType
	}

	return ts.Expr{
		Lit: &ts.LitExpr{
			Union: map[string]*ts.Expr{
				unionLiteral.Tag: literalTagType,
			},
		},
		Meta: unionLiteral.Meta,
	}, nil
}

// validateUnionTagPatternSender recognizes a tag-only union literal at a pattern port.
// Such a literal selects a member; it is not a complete value for a payload-carrying member.
func (a Analyzer) validateUnionTagPatternSender(
	sender *src.ConnectionSender,
	receiverType *ts.Expr,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (bool, *compiler.Error) {
	unionLiteral, err := a.tryResolveUnionConstSender(sender, scope)
	if err != nil {
		return false, err
	}
	if unionLiteral == nil || unionLiteral.Data != nil {
		return false, nil
	}

	if receiverType.Lit == nil || receiverType.Lit.Union == nil {
		return false, &compiler.Error{
			Message: fmt.Sprintf(
				"union tag `%s::%s` can't be matched against type %#q",
				unionLiteral.EntityRef.String(), unionLiteral.Tag, typeText(*receiverType),
			),
			Note: "A tag without a value selects a tag of a union, so its receiver must have a union type.",
			Meta: &sender.Meta,
		}
	}
	if _, ok := receiverType.Lit.Union[unionLiteral.Tag]; !ok {
		return false, noSuchTagError(*receiverType, unionLiteral.Tag, sender.Meta)
	}

	return true, nil
}

// tryResolveUnionConstSender resolves a union literal constant when sender holds one.
// A non-union constant is not an error because ordinary receiver validation handles it.
func (a Analyzer) tryResolveUnionConstSender(
	sender *src.ConnectionSender,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (*src.UnionLiteral, *compiler.Error) {
	if sender.Const == nil {
		return nil, nil
	}

	if sender.Const.Value.Message != nil && sender.Const.Value.Message.Union != nil {
		return sender.Const.Value.Message.Union, nil
	}
	if sender.Const.Value.Ref == nil {
		return nil, nil
	}

	constType, err := a.getResolvedConstTypeByRef(*sender.Const.Value.Ref, scope)
	if err != nil {
		return nil, err
	}
	if constType.Lit == nil || constType.Lit.Union == nil {
		return nil, nil
	}

	return a.resolveUnionConstRef(*sender.Const.Value.Ref, scope)
}

// messageLiteralType derives the type of a literal allowed as a union payload.
func (a Analyzer) messageLiteralType(
	value *src.ConstValue,
	typeFrame map[string]ts.Def,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (ts.Expr, *compiler.Error) {
	if value == nil {
		return ts.Expr{}, compiler.NewInternalError("union literal has an empty value")
	}

	if value.Ref != nil {
		resolvedType, err := a.getResolvedConstTypeByRef(*value.Ref, scope)
		if err != nil {
			return ts.Expr{}, compiler.Error{
				Meta: &value.Ref.Meta,
			}.Wrap(err)
		}

		return resolvedType, nil
	}

	if value.Message == nil {
		return ts.Expr{}, internalTypeError(value.Meta, "union literal has an empty value")
	}

	switch {
	case value.Message.Bool != nil:
		return ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "bool"}}, Meta: value.Message.Meta}, nil
	case value.Message.Int != nil:
		return ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}}, Meta: value.Message.Meta}, nil
	case value.Message.Float != nil:
		return ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "float"}}, Meta: value.Message.Meta}, nil
	case value.Message.Str != nil:
		return ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "string"}}, Meta: value.Message.Meta}, nil
	case value.Message.Union != nil:
		return a.inferUnionLiteralSenderType(value.Message.Union, typeFrame, scope)
	default:
		return ts.Expr{}, &compiler.Error{
			Message: fmt.Sprintf("%#q can't be the value of a union tag", constValueText(value)),
			Note:    "A union tag value must be a boolean, integer, float, string, or another union value.",
			Meta:    &value.Message.Meta,
		}
	}
}

// buildUnionActiveTagBindings inspects the network wiring to determine which concrete tag
// is active for each Union<T> node (via its :tag port). It returns a map from Union node name
// to the active tag and its payload type, so Union:data connections can be validated.
//
//nolint:gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) buildUnionActiveTagBindings(
	net []src.Connection,
	nodes map[string]src.Node,
	typeFrame map[string]ts.Def,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (map[string]unionActiveTagInfo, *compiler.Error) {
	infos := map[string]unionActiveTagInfo{}

	for _, nodeName := range keysBySourceOrder(nodes, metaOfNode) {
		node := nodes[nodeName]
		// Only Union<T> nodes participate in tag/data validation.
		if !a.isUnionNode(node) {
			continue
		}

		// Type args are already resolved in analyzeNode; we only need to confirm it's a union.
		resolvedUnionTypeArg := node.TypeArgs[0]
		if resolvedUnionTypeArg.Lit == nil || resolvedUnionTypeArg.Lit.Union == nil {
			return nil, unionTypeArgError(node, resolvedUnionTypeArg)
		}

		// Gather all senders connected to Union:tag (including chained connections).
		tagSenders := a.collectPortSenders(net, nodeName, "tag")
		if len(tagSenders) == 0 {
			return nil, &compiler.Error{
				Message: fmt.Sprintf("inport `%s:tag` has no sender", nodeName),
				Note:    "`Union` needs a union tag constant to know which tag it wraps the value in.",
				Help:    []string{fmt.Sprintf("send a union tag constant: `Type::Tag -> %s:tag`", nodeName)},
				Meta:    &node.Meta,
			}
		}

		// Artificial restriction: disallow fan-in on Union:tag to keep semantics simple.
		// In practice, Union:tag is a single constant sender (often a literal).
		// This covers the vast majority of valid cases while avoiding ambiguous wiring.
		if len(tagSenders) != 1 {
			return nil, &compiler.Error{
				Message: fmt.Sprintf("inport `%s:tag` has %d senders", nodeName, len(tagSenders)),
				Note:    "The tag inport of `Union` takes exactly one sender: a union tag constant.",
				Meta:    &tagSenders[1].Meta,
			}
		}

		// Validate the single tag tagSender for this node and record its tag + payload type.
		// Tag tagSender must be a union literal (direct or const ref).
		tagSender := tagSenders[0]
		unionLiteral, err := a.resolveUnionConstSender(tagSender, scope)
		if err != nil {
			return nil, compiler.Error{Meta: &tagSender.Meta}.Wrap(err)
		}

		// Ensure literal's union type matches Union<T>.
		_, err = a.resolveUnionTypeFromLiteral(unionLiteral, typeFrame, scope)
		if err != nil {
			return nil, compiler.Error{Meta: &tagSender.Meta}.Wrap(err)
		}

		// Validate tag exists on the union and has a payload type.
		memberTypeExpr, ok := resolvedUnionTypeArg.Lit.Union[unionLiteral.Tag]
		if !ok {
			return nil, noSuchTagError(resolvedUnionTypeArg, unionLiteral.Tag, tagSender.Meta)
		}
		if memberTypeExpr == nil {
			return nil, &compiler.Error{
				Message: fmt.Sprintf("tag %#q has no type, so `Union` can't carry a value in it", unionLiteral.Tag),
				Note:    "`Union` wraps a value in a tag, so the tag must be declared with a type.",
				Help:    []string{fmt.Sprintf("declare the tag with a type: `%s int`", unionLiteral.Tag)},
				Meta:    &tagSender.Meta,
			}
		}

		infos[nodeName] = unionActiveTagInfo{
			tag:         unionLiteral.Tag,
			tagTypeExpr: *memberTypeExpr,
		}
	}

	return infos, nil
}

// validateUnionDataReceiverPort checks a single port address and applies the Union:data constraint
// if the receiver is a Union node with a resolved active tag type.
func (a Analyzer) validateUnionDataReceiverPort(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	portAddr src.PortAddr,
	senders []src.ConnectionSender,
	resolvedSenderTypes []*ts.Expr,
	unionActiveTags map[string]unionActiveTagInfo,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) *compiler.Error {
	tagInfo, ok := unionActiveTags[portAddr.Node]
	if !ok {
		// Not a Union<T> node or no tag info recorded.
		return nil
	}

	// All senders must be subtype-compatible with the selected tag payload type.
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for i, senderType := range resolvedSenderTypes {
		if err := a.resolver.IsSubtypeOf(*senderType, tagInfo.tagTypeExpr, scope); err != nil {
			dataPort := portAddrText(portAddr)
			return typeMismatchError(err, &mismatchContext{
				meta:     firstMeta(senders[i].Meta, portAddr.Meta),
				from:     senderText(senders[i]),
				to:       dataPort,
				fromType: *senderType,
				toType:   tagInfo.tagTypeExpr,
				contextNote: fmt.Sprintf(
					"Tag %#q is selected through `%s:tag`, so %#q accepts only %#q.",
					tagInfo.tag, portAddr.Node, dataPort, typeText(tagInfo.tagTypeExpr),
				),
			})
		}
	}

	return nil
}

// collectPortSenders finds all senders that target nodeName:port in the network.
// This includes direct receivers and nested receivers inside chained connections.
func (a Analyzer) collectPortSenders(
	net []src.Connection,
	nodeName string,
	port string,
) []src.ConnectionSender {
	var out []src.ConnectionSender

	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, conn := range net {
		a.collectPortSendersInReceivers(
			conn.Senders,
			conn.Receivers,
			nodeName,
			port,
			&out,
		)
	}

	return out
}

// collectPortSendersInReceivers is the recursive worker that walks receiver trees
// and appends matching senders into out.
//
//nolint:gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) collectPortSendersInReceivers(
	senders []src.ConnectionSender,
	receivers []src.ConnectionReceiver,
	nodeName string,
	port string,
	out *[]src.ConnectionSender,
) {
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, receiver := range receivers {
		// Direct receiver: outer senders feed nodeName:port.
		if receiver.PortAddr != nil {
			if receiver.PortAddr.Node == nodeName && receiver.PortAddr.Port == port {
				*out = append(*out, senders...)
			}
		}

		// Chained receiver: chain head is the receiver for outer senders.
		if receiver.ChainedConnection != nil {
			//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for _, chainHead := range receiver.ChainedConnection.Senders {
				if chainHead.PortAddr != nil &&
					chainHead.PortAddr.Node == nodeName &&
					chainHead.PortAddr.Port == port {
					*out = append(*out, senders...)
				}
			}

			// Recurse into the chain to catch deeper receivers.
			a.collectPortSendersInReceivers(
				receiver.ChainedConnection.Senders,
				receiver.ChainedConnection.Receivers,
				nodeName,
				port,
				out,
			)
		}
	}
}

// isUnionNode identifies the builtin Union<T> node used for wrapping tags/payloads.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) isUnionNode(node src.Node) bool {
	return node.EntityRef.Name == "Union" && (node.EntityRef.Pkg == "" || node.EntityRef.Pkg == "builtin")
}

// resolveUnionConstSender extracts a union literal from a sender.
// Valid senders are union literal constants or references to constants that resolve to union literals.
func (a Analyzer) resolveUnionConstSender(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	sender src.ConnectionSender,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (*src.UnionLiteral, *compiler.Error) {
	if sender.Const == nil {
		return nil, notUnionTagSenderError(sender)
	}

	if sender.Const.Value.Message != nil && sender.Const.Value.Message.Union != nil {
		return sender.Const.Value.Message.Union, nil
	}

	if sender.Const.Value.Ref != nil {
		return a.resolveUnionConstRef(*sender.Const.Value.Ref, scope)
	}

	return nil, notUnionTagSenderError(sender)
}

// notUnionTagSenderError reports a sender of `Union:tag` that is not a union tag constant.
//
//nolint:gocritic // Meta, AST nodes and type expressions are value objects throughout the analyzer.
func notUnionTagSenderError(sender src.ConnectionSender) *compiler.Error {
	return &compiler.Error{
		Message: fmt.Sprintf("%#q can't be sent to a `Union` tag inport", senderText(sender)),
		Note:    "The tag inport of `Union` accepts only union tag constants such as `Type::Tag`.",
		Meta:    &sender.Meta,
	}
}

// unionTypeArgError reports a `Union` node whose type argument is not a union.
//
//nolint:gocritic // Meta, AST nodes and type expressions are value objects throughout the analyzer.
func unionTypeArgError(node src.Node, resolvedArg ts.Expr) *compiler.Error {
	meta := node.Meta
	if len(node.TypeArgs) > 0 {
		meta = firstMeta(node.TypeArgs[0].Meta, node.Meta)
	}
	return &compiler.Error{
		Message: fmt.Sprintf("type argument %#q of `Union` is not a union type", typeText(resolvedArg)),
		Note:    "`Union<T>` wraps a value in one of the tags of the union type `T`.",
		Meta:    &meta,
	}
}

// resolveUnionTypeFromLiteral resolves the union type definition referenced by a union literal.
// It returns the fully analyzed union type expression or an error if the reference isn't a union.
func (a Analyzer) resolveUnionTypeFromLiteral(
	unionLiteral *src.UnionLiteral,
	typeFrame map[string]ts.Def,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (ts.Expr, *compiler.Error) {
	unionTypeExpr, err := a.resolver.ResolveExprWithFrame(ts.Expr{
		Inst: &ts.InstExpr{
			Ref:  unionLiteral.EntityRef,
			Args: unionLiteral.TypeArgs,
		},
		Meta: unionLiteral.Meta,
	}, typeFrame, scope)
	if err != nil {
		return ts.Expr{}, typeResolutionError(err, unionLiteral.Meta)
	}

	if unionTypeExpr.Lit == nil || unionTypeExpr.Lit.Union == nil {
		return ts.Expr{}, &compiler.Error{
			Message: fmt.Sprintf("type %#q is not a union", unionLiteral.EntityRef.String()),
			Note:    "A union tag value `Type::Tag` needs `Type` to be a union type.",
			Meta:    &unionLiteral.Meta,
		}
	}

	return unionTypeExpr, nil
}

// constValueMeta locates a constant value, as precisely as the AST allows.
//
//nolint:gocritic // Meta, AST nodes and type expressions are value objects throughout the analyzer.
func constValueMeta(value *src.ConstValue, fallback core.Meta) core.Meta {
	switch {
	case hasMeta(value.Meta):
		return value.Meta
	case value.Message != nil && hasMeta(value.Message.Meta):
		return value.Message.Meta
	case value.Ref != nil && hasMeta(value.Ref.Meta):
		return value.Ref.Meta
	}
	return fallback
}

// noSuchTagError reports a union tag that the union type doesn't declare.
//
//nolint:gocritic // Meta, AST nodes and type expressions are value objects throughout the analyzer.
func noSuchTagError(union ts.Expr, tag string, meta core.Meta) *compiler.Error {
	result := &compiler.Error{
		Message: fmt.Sprintf("union type %#q has no tag %#q", typeText(union), tag),
		Note:    "A union value must use one of the tags that its union type declares.",
		Meta:    &meta,
	}

	if union.Lit != nil {
		tags := make([]string, 0, len(union.Lit.Union))
		for name := range union.Lit.Union {
			tags = append(tags, name)
		}
		sort.Strings(tags)
		for _, name := range tags {
			result.Help = append(result.Help, fmt.Sprintf("use tag %#q instead", name))
		}
	}

	return result
}
