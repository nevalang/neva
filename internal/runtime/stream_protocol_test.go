// These tests exercise stream state isolation and validate the wire format.
// Connections carrying individual union values can bypass protocol validation.

package runtime

import (
	"strings"
	"testing"

	"github.com/nevalang/neva/internal/runtime/messages"
)

// TestStreamProtocolSlots verifies independent stream batches and diagnostics on
// an invalid slot while unrelated receives pass through.
func TestStreamProtocolSlots(t *testing.T) {
	t.Parallel()

	first, second, unchecked := uint8(0), uint8(1), uint8(2)
	addr := PortAddr{Path: "zip/in", Port: "data"}
	firstSlot := PortSlotAddr{Index: &first, PortAddr: addr}
	secondSlot := PortSlotAddr{Index: &second, PortAddr: addr}
	checker := NewStreamProtocol(NoEffectInterceptor{}, []PortSlotAddr{firstSlot, secondSlot})
	ctx := t.Context()
	data := OrderedMsg{Msg: messages.NewStreamDataMsg(messages.NewIntMsg(1))}
	checker.Received(ctx, PortSlotAddr{Index: &unchecked, PortAddr: addr}, data)
	checker.Received(ctx, firstSlot, OrderedMsg{Msg: messages.NewStreamOpenMsg()})

	func() {
		defer func() {
			if recovered := recover(); recovered != "[stream_protocol] zip/in:data[1]: Data without a preceding Open" {
				t.Errorf("unexpected panic: %v", recovered)
			}
		}()
		checker.Received(ctx, secondSlot, data)
	}()
	if received := checker.Received(ctx, firstSlot, data); received != data {
		t.Fatalf("received %v, want %v", received, data)
	}

	for range 2 {
		checker.Received(ctx, secondSlot, OrderedMsg{Msg: messages.NewStreamOpenWithSizeHintMsg(5)})
		checker.Received(ctx, secondSlot, OrderedMsg{Msg: messages.NewStreamCloseMsg()})
	}
	checker.Received(ctx, firstSlot, OrderedMsg{Msg: messages.NewStreamCloseMsg()})
}

// TestCheckStreamFrame rejects malformed messages and out-of-order frames.
func TestCheckStreamFrame(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		msg  messages.Msg
		want string
		open bool
	}{
		{messages.NewIntMsg(1), "expected a stream frame", false},
		{messages.NewUnionMsg("Other", nil), "unexpected stream frame", false},
		{messages.NewUnionMsg("Open", nil), "Open must carry maybe<int>", false},
		{messages.NewUnionMsg("Open", messages.NewUnionMsg("Some", messages.NewStringMsg("wrong"))), "Open must carry maybe<int>", false},
		{messages.NewStreamOpenMsg(), "duplicate Open", true},
		{messages.NewUnionMsg("Data", nil), "Data must carry a payload", true},
		{messages.NewStreamCloseMsg(), "Close without a preceding Open", false},
		{messages.NewUnionMsg("Close", messages.NewIntMsg(1)), "Close cannot carry a payload", true},
	} {
		next, violation := checkStreamFrame(test.msg, test.open)
		if !strings.Contains(violation, test.want) || next != test.open {
			t.Errorf("frame %v returned (%t, %q), want state %t and diagnostic containing %q",
				test.msg, next, violation, test.open, test.want)
		}
	}
}
