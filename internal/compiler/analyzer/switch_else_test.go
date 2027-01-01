// Unit tests for builtin `Switch` exhaustiveness checking in switch_else.go.
// Covers which case-slot wirings count as statically covering a union tag and
// the exact diagnostic wording when `:else` is missing.

package analyzer

import (
	"testing"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

// tagSender builds a union constant sender `Event::tag`, with a string payload when data is set.
func tagSender(tag string, data *string) src.ConnectionSender {
	literal := &src.UnionLiteral{EntityRef: core.EntityRef{Name: "Event"}, Tag: tag}
	if data != nil {
		literal.Data = &src.ConstValue{Message: &src.MsgLiteral{Str: data}}
	}
	return src.ConnectionSender{Const: &src.Const{Value: src.ConstValue{Message: &src.MsgLiteral{Union: literal}}}}
}

// caseReceiver builds a receiver `route:case[idx]`.
func caseReceiver(idx uint8) src.ConnectionReceiver {
	return src.ConnectionReceiver{PortAddr: &src.PortAddr{Node: "route", Port: "case", Idx: &idx}}
}

// TestSwitchCoveredTags checks that only a case slot wired from a single
// tag-only union constant counts as covering that tag, while payloads and
// fan-in senders do not.
func TestSwitchCoveredTags(t *testing.T) {
	start := src.ConnectionSender{PortAddr: &src.PortAddr{Node: "in", Port: "start"}}
	payload := "draft"
	net := []src.Connection{
		// Tag-only case in a chain: `:start -> Event::Created -> route:case[0]`.
		{Senders: []src.ConnectionSender{start}, Receivers: []src.ConnectionReceiver{{
			ChainedConnection: &src.Connection{
				Senders:   []src.ConnectionSender{tagSender("Created", nil)},
				Receivers: []src.ConnectionReceiver{caseReceiver(0)},
			},
		}}},
		// A payload matches one value, so it doesn't cover the tag.
		{Senders: []src.ConnectionSender{tagSender("Renamed", &payload)}, Receivers: []src.ConnectionReceiver{caseReceiver(1)}},
		// Fan-in selects one of the tags per message, so it covers neither.
		{
			Senders:   []src.ConnectionSender{tagSender("Deleted", nil), tagSender("Archived", nil)},
			Receivers: []src.ConnectionReceiver{caseReceiver(2)},
		},
	}

	covered := (Analyzer{}).switchCoveredTags(net, "route", &src.Scope{})
	require.Equal(t, map[string]bool{"Created": true}, covered)
}

// TestSwitchElseNotConnectedErrorWording checks the diagnostic message, note,
// and help lines for unconnected `:else` on both union and non-union switches.
func TestSwitchElseNotConnectedErrorWording(t *testing.T) {
	node := src.Node{Meta: metaAt(4)}
	status := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "Status"}}}

	err := switchElseNotConnectedError("route", &node, &status, []string{"Deleted"}, 1)
	requireError(t, err,
		"outport `route:else` is not connected, and no case covers `Status::Deleted`",
		"`Switch` drops messages that match no case, so unlike other outports its `:else` "+
			"must be connected unless the cases cover every tag of the union.",
		"add a case: `Status::Deleted -> route:case[1]`",
		"connect it: `route:else -> ...`",
		"drop unmatched messages explicitly: `route:else -> del` with a `del Del` node",
	)
	require.Equal(t, 4, err.Meta.Start.Line)

	intType := ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}}}
	err = switchElseNotConnectedError("route", &node, &intType, nil, 0)
	requireError(t, err,
		"outport `route:else` is not connected",
		"`Switch` drops messages that match no case, and cases over `int` can't list every value, "+
			"so unlike other outports its `:else` must be connected.",
		"connect it: `route:else -> ...`",
		"drop unmatched messages explicitly: `route:else -> del` with a `del Del` node",
	)
}
