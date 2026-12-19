package analyzer

import (
	"fmt"
	"strings"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

func (a Analyzer) analyzeSenders(
	senders []src.ConnectionSender,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	nodesUsage map[string]netNodeUsage,
	prevChainLink []src.ConnectionSender,
) ([]src.ConnectionSender, []*ts.Expr, *compiler.Error) {
	analyzedSenders := make([]src.ConnectionSender, 0, len(senders))
	resolvedSenderTypes := make([]*ts.Expr, 0, len(senders))

	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, sender := range senders {
		analyzedSender, expr, err := a.analyzeSender(
			sender,
			scope,
			iface,
			nodes,
			nodesIfaces,
			nodesUsage,
			prevChainLink,
		)
		if err != nil {
			return nil, nil, compiler.Error{
				Meta: &sender.Meta,
			}.Wrap(err)
		}

		analyzedSenders = append(analyzedSenders, *analyzedSender)
		resolvedSenderTypes = append(resolvedSenderTypes, expr)

		if sender.PortAddr == nil {
			continue
		}
	}

	return analyzedSenders, resolvedSenderTypes, nil
}

// analyzeSender validates sender, marks it as used if it's port-address and returns its type.
//
//nolint:cyclop,funlen,gocognit,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzeSender(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	sender src.ConnectionSender,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	nodesUsage map[string]netNodeUsage,
	prevChainLink []src.ConnectionSender,
) (*src.ConnectionSender, *ts.Expr, *compiler.Error) {
	// Some top level validation

	if sender.PortAddr == nil &&
		sender.Const == nil &&
		len(sender.StructSelector) == 0 {
		return nil, nil, &compiler.Error{
			Message: "sender is empty",
			Meta:    &sender.Meta,
		}
	}

	if sender.Const != nil && len(prevChainLink) == 0 {
		return nil, nil, constWithoutTriggerError(sender)
	}

	if len(sender.StructSelector) > 0 && len(prevChainLink) == 0 {
		selector := "." + strings.Join(sender.StructSelector, ".")
		return nil, nil, &compiler.Error{
			Message: fmt.Sprintf("struct selector %#q has no sender before it", selector),
			Note:    "A struct selector reads fields of the message sent before it, so it must be chained after a sender.",
			Help:    []string{fmt.Sprintf("chain it after a sender: `sender -> %s -> ...`", selector)},
			Meta:    &sender.Meta,
		}
	}

	resolvedSenderAddr, resolvedSenderType, isSenderArr, err := a.getResolvedSenderType(
		sender,
		iface,
		nodes,
		nodesIfaces,
		scope,
		prevChainLink,
	)
	if err != nil {
		return nil, nil, compiler.Error{
			Meta: &sender.Meta,
		}.Wrap(err)
	}

	//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	if sender.PortAddr != nil {
		if !isSenderArr && sender.PortAddr.Idx != nil {
			return nil, nil, nonArrayPortIndexError(*sender.PortAddr)
		}

		if isSenderArr && sender.PortAddr.Idx == nil {
			return nil, nil, missingSlotIndexError(*sender.PortAddr, true)
		}

		if sender.PortAddr.Port == "err" && nodes[sender.PortAddr.Node].ErrGuard {
			return nil, nil, &compiler.Error{
				Message: fmt.Sprintf(
					"outport %#q is connected, but its node uses `?`",
					portAddrText(*sender.PortAddr),
				),
				Note: "The `?` operator already passes the error of the node to the parent's `:err`.",
				Help: []string{
					"remove this connection to let `?` handle the error",
					fmt.Sprintf("remove `?` from node `%v` to handle the error yourself", sender.PortAddr.Node),
				},
				Meta: &sender.PortAddr.Meta,
			}
		}

		// it's important to track resolved port address here
		// because sometimes port name is omitted and we need to resolve it first
		// but it's important not to return it, so syntax sugar remains untouched
		// otherwise desugarer won't be able to properly desugar such port-addresses
		if err := netNodesUsage(nodesUsage).trackOutportUsage(*resolvedSenderAddr.PortAddr); err != nil {
			err.Meta = &sender.PortAddr.Meta
			return nil, nil, err
		}

		return &src.ConnectionSender{
			PortAddr: sender.PortAddr,
			Meta:     sender.Meta,
		}, &resolvedSenderType, nil
	}

	return &resolvedSenderAddr, &resolvedSenderType, nil
}

func (a Analyzer) getChainHeadInputType(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	chainHead src.ConnectionSender,
	nodes map[string]src.Node,
	nodesIfaces map[string]foundInterface,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (ts.Expr, *compiler.Error) {
	if chainHead.PortAddr != nil {
		_, resolvedType, _, err := a.getNodeInportType(
			*chainHead.PortAddr,
			nodes,
			nodesIfaces,
			scope,
		)
		if err != nil {
			return ts.Expr{}, err
		}
		return resolvedType, nil
	}

	if chainHead.Const != nil {
		return ts.Expr{
			Inst: &ts.InstExpr{
				Ref: core.EntityRef{Name: "any"}, // :sig
			},
		}, nil
	}

	if len(chainHead.StructSelector) > 0 {
		return a.getStructSelectorInportType(chainHead), nil
	}

	return ts.Expr{}, &compiler.Error{
		Message: "Chained connection must start with port address or range expression",
		Meta:    &chainHead.Meta,
	}
}

// constWithoutTriggerError reports a constant or literal that is not chained after a sender.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func constWithoutTriggerError(sender src.ConnectionSender) *compiler.Error {
	text := constSenderText(sender)
	return &compiler.Error{
		Message: fmt.Sprintf("constant %#q is not triggered by a sender", text),
		Note:    "A constant sends its message endlessly unless a sender triggers it, so it must be chained after a sender.",
		Help:    []string{fmt.Sprintf("trigger it with a signal: `:start -> %s -> ...`", text)},
		Meta:    &sender.Meta,
	}
}

// nonArrayPortIndexError reports a slot index on a port that is not an array port.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func nonArrayPortIndexError(addr src.PortAddr) *compiler.Error {
	withoutIdx := addr
	withoutIdx.Idx = nil
	return &compiler.Error{
		Message: fmt.Sprintf("port %#q is not an array port and can't be indexed", portAddrText(withoutIdx)),
		Note:    "Only array ports have slots, so only they can be written with an index like `[0]`.",
		Help:    []string{fmt.Sprintf("remove the index: `%s`", portAddrText(withoutIdx))},
		Meta:    &addr.Meta,
	}
}

// missingSlotIndexError reports an array port that is used without a slot index.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func missingSlotIndexError(addr src.PortAddr, asSender bool) *compiler.Error {
	slot := uint8(0)
	withSlot := addr
	withSlot.Idx = &slot
	return &compiler.Error{
		Message: "array " + describePort(addr, asSender) + " is used without a slot",
		Note:    "An array port has several slots, so every use of it must name one, like `[0]`.",
		Help:    []string{fmt.Sprintf("write the slot: `%s`", portAddrText(withSlot))},
		Meta:    &addr.Meta,
	}
}

// constSenderText renders a constant sender the way it is written in the network:
// `$name` for a constant reference and the literal itself otherwise.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func constSenderText(sender src.ConnectionSender) string {
	value := sender.Const.Value
	switch {
	case value.Ref != nil:
		return "$" + value.Ref.String()
	case value.Message != nil && value.Message.Str != nil:
		return "'" + *value.Message.Str + "'"
	case value.Message != nil && value.Message.Union != nil:
		union := value.Message.Union
		text := union.EntityRef.String() + "::" + union.Tag
		if union.EntityRef.Name == "" {
			text = union.Tag
		}
		if union.Data != nil {
			text += "(" + union.Data.String() + ")"
		}
		return text
	}
	return sender.String()
}
