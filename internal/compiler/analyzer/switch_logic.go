package analyzer

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// getSwitchCaseOutportType resolves the specialized type for a Switch case output.
// It inspects the Switch generic type T. If T is a Union, it looks up the input connection
// to determine which Union tag matches this case, and returns that tag's type.
// If T is not a Union, it returns nil (meaning standard T applies).
func (a Analyzer) getSwitchCaseOutportType(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	switchPort src.PortAddr,
	nodes map[string]src.Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	net []src.Connection,
) (*ts.Expr, *compiler.Error) {
	// 1. Get Switch Node to check if T is Union
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	node, ok := nodes[switchPort.Node]
	if !ok {
		panic("switch node not found")
	}

	// Switch<T> has 1 type parameter.
	typeArg := node.TypeArgs[0]

	// Resolve T to check if it's a Union
	resolvedT, err := a.resolver.ResolveExpr(typeArg, scope)
	if err != nil {
		fallback := firstMeta(typeArg.Meta, switchPort.Meta)
		return nil, typeResolutionError(err, &fallback)
	}

	if resolvedT.Lit == nil || resolvedT.Lit.Union == nil {
		// T is not a Union (e.g. Switch<int>), so output type is just T.
		return &resolvedT, nil
	}

	// 2. Scan net to find the input connection to this Switch case
	// We are looking for a connection where Receiver is switchPort (case[idx])
	inputSender, ferr := a.findSenderForSwitchCaseInput(
		net,
		switchPort.Node,
		switchPort.Idx,
		switchPort,
	)
	if ferr != nil {
		return nil, ferr
	}

	// 3. Extract the Tag from the Input Sender
	tag, tagErr := a.getUnionTagFromSender(*inputSender, scope)
	if tagErr != nil {
		return nil, &compiler.Error{
			Message: fmt.Sprintf(
				"%#q can't be a case of `Switch` over the union type %#q",
				senderText(inputSender), typeText(&resolvedT),
			),
			Note: "When the type argument of `Switch` is a union, every case must be a union tag such as `Type::Tag`.",
			Meta: &inputSender.Meta,
		}
	}

	// 4. Lookup Tag in T (Union)
	memberType, ok := resolvedT.Lit.Union[tag]
	if !ok {
		return nil, noSuchTagError(typeText(&typeArg), &resolvedT, tag, &inputSender.Meta)
	}

	if memberType == nil {
		// Tag-only member.
		// We return the Union Type itself
		return &resolvedT, nil
	}

	// Return the payload type.
	return memberType, nil
}

func (a Analyzer) getUnionTagFromSender(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	sender src.ConnectionSender,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (string, *compiler.Error) {
	if sender.Const == nil {
		return "", notUnionConstError(senderText(&sender), &sender.Meta)
	}

	if sender.Const.Value.Message != nil && sender.Const.Value.Message.Union != nil {
		return sender.Const.Value.Message.Union.Tag, nil
	}

	if sender.Const.Value.Ref != nil {
		unionLiteral, err := a.resolveUnionConstRef(*sender.Const.Value.Ref, scope)
		if err != nil {
			return "", err
		}
		return unionLiteral.Tag, nil
	}

	return "", notUnionConstError(senderText(&sender), &sender.Meta)
}

func (a Analyzer) resolveUnionConstRef(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	ref core.EntityRef,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (*src.UnionLiteral, *compiler.Error) {
	constant, loc, err := scope.GetConst(ref)
	if err != nil {
		return nil, entityLookupError(err, &ref, "constant", src.ConstEntity)
	}

	if constant.Value.Ref != nil {
		return a.resolveUnionConstRef(*constant.Value.Ref, scope.Relocate(loc))
	}

	if constant.Value.Message == nil || constant.Value.Message.Union == nil {
		return nil, notUnionConstError(ref.String(), &ref.Meta)
	}

	return constant.Value.Message.Union, nil
}

func (a Analyzer) findSenderForSwitchCaseInput(
	net []src.Connection,
	nodeName string,
	idx *uint8,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	switchPort src.PortAddr,
) (*src.ConnectionSender, *compiler.Error) {
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, conn := range net {
		sender, err := a.findSenderForSwitchCaseInputInConn(&conn, nodeName, idx)
		if err != nil {
			return nil, err
		}
		if sender != nil {
			return sender, nil
		}
	}

	return nil, &compiler.Error{
		Message: fmt.Sprintf(
			"outport %#q is used, but inport %#q has no sender",
			portAddrText(&switchPort), portAddrText(&switchPort),
		),
		Note: "A `Switch` over a union takes the type of every `case` outport from the tag sent to the same `case` inport.",
		Help: []string{fmt.Sprintf("send a union tag to it: `Type::Tag -> %s`", portAddrText(&switchPort))},
		Meta: &switchPort.Meta,
	}
}

func (a Analyzer) findSenderForSwitchCaseInputInConn(
	conn *src.Connection,
	nodeName string,
	idx *uint8,
) (*src.ConnectionSender, *compiler.Error) {
	return a.findSenderForSwitchCaseInportInConn(*conn, nodeName, idx)
}

//nolint:gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) findSenderForSwitchCaseInportInConn(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	conn src.Connection,
	nodeName string,
	idx *uint8,
) (*src.ConnectionSender, *compiler.Error) {
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, receiver := range conn.Receivers {
		// Receiver is `... -> switch:case[i]`
		if a.isSwitchCaseReceiver(receiver, nodeName, idx) {
			if len(conn.Senders) != 1 {
				return nil, switchCaseFanInError(&conn, nodeName, idx)
			}
			return &conn.Senders[0], nil
		}

		// Check chained connection
		// ... -> switch:case[i] -> ...
		//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		if receiver.ChainedConnection != nil {
			if len(receiver.ChainedConnection.Senders) > 0 {
				chainHead := receiver.ChainedConnection.Senders[0]
				if a.isSwitchCaseSender(chainHead, nodeName, idx) {
					if len(conn.Senders) != 1 {
						return nil, switchCaseFanInError(&conn, nodeName, idx)
					}
					// Found the connection! (Switch case is head of chain)
					return &conn.Senders[0], nil
				}
			}

			sender, err := a.findSenderForSwitchCaseInportInConn(
				*receiver.ChainedConnection,
				nodeName,
				idx,
			)
			if err != nil {
				return nil, err
			}
			if sender != nil {
				return sender, nil
			}
		}
	}

	return nil, nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (Analyzer) isSwitchCaseSender(sender src.ConnectionSender, nodeName string, idx *uint8) bool {
	return sender.PortAddr != nil &&
		sender.PortAddr.Node == nodeName &&
		sender.PortAddr.Port == "case" &&
		sender.PortAddr.Idx != nil &&
		*sender.PortAddr.Idx == *idx
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (Analyzer) isSwitchCaseReceiver(receiver src.ConnectionReceiver, nodeName string, idx *uint8) bool {
	return receiver.PortAddr != nil &&
		receiver.PortAddr.Node == nodeName &&
		receiver.PortAddr.Port == "case" &&
		receiver.PortAddr.Idx != nil &&
		*receiver.PortAddr.Idx == *idx
}

// isSwitchCasePort checks if a port address refers to the case port of a
// builtin Switch node. The analyzer infers case output types only for builtin
// Switch, so a local component named Switch must not match.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func isSwitchCasePort(portAddr src.PortAddr, nodes map[string]src.Node, scope src.Scope) bool {
	node, ok := nodes[portAddr.Node]
	if !ok {
		return false
	}
	return portAddr.Port == "case" && isBuiltinComponentNode(node, "Switch", scope)
}

// isBuiltinComponentNode reports whether node instantiates the builtin
// component with the given name. A component in the current package shadows a
// builtin one with the same name, so the reference is resolved through scope
// instead of being compared by name.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func isBuiltinComponentNode(node src.Node, name string, scope src.Scope) bool {
	if node.EntityRef.Name != name {
		return false
	}
	_, location, err := scope.Entity(node.EntityRef)
	return err == nil && location.ModRef.Path == "std" && location.Package == "builtin"
}

// switchCaseFanInError reports several senders in a connection to the case of a switch over a union.
func switchCaseFanInError(conn *src.Connection, nodeName string, idx *uint8) *compiler.Error {
	meta := conn.Meta
	if len(conn.Senders) > 1 {
		meta = conn.Senders[1].Meta
	}
	return &compiler.Error{
		Message: fmt.Sprintf("switch case %#q has several senders", portAddrText(&src.PortAddr{Node: nodeName, Port: "case", Idx: idx})),
		Note:    "When a switch matches a union value, every case is a single union tag, so it can't have fan-in.",
		Help:    []string{"send one union tag to each case"},
		Meta:    &meta,
	}
}

// notUnionConstError reports a value that was expected to be a union tag constant.
func notUnionConstError(text string, meta *core.Meta) *compiler.Error {
	return &compiler.Error{
		Message: fmt.Sprintf("%#q is not a union tag constant", text),
		Note:    "Only a constant of a union type, such as `Type::Tag`, can select a tag.",
		Meta:    meta,
	}
}
