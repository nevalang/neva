// This file checks the Open, Data, Close protocol on stream connections.
// Generated programs register only the receive slots that carry whole streams.

package runtime

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/nevalang/neva/internal/runtime/messages"
)

// StreamProtocol checks each registered receive slot independently. Its state
// belongs to one program invocation.
type StreamProtocol struct {
	base  Interceptor
	slots map[streamSlot]*atomic.Bool
}

// streamSlot uses the slot value so equal addresses need not share an index pointer.
type streamSlot struct {
	PortAddr
	index uint16
}

// NewStreamProtocol wraps an interceptor and registers the receive slots to check.
// The owners of raw frame connections can continue to construct and route frames.
func NewStreamProtocol(base Interceptor, ports []PortSlotAddr) *StreamProtocol {
	slots := make(map[streamSlot]*atomic.Bool, len(ports))
	for _, port := range ports {
		slots[streamSlotKey(port)] = new(atomic.Bool)
	}
	return &StreamProtocol{base: base, slots: slots}
}

// streamSlotKey uses zero for a scalar port and one through 256 for array slots.
func streamSlotKey(addr PortSlotAddr) streamSlot {
	key := streamSlot{PortAddr: addr.PortAddr}
	if addr.Index != nil {
		key.index = uint16(*addr.Index) + 1
	}
	return key
}

// Sent forwards the event to the underlying interceptor. Checking the receiving
// side lets us validate the frame before the consumer processes it.
func (checker *StreamProtocol) Sent(ctx context.Context, addr PortSlotAddr, msg OrderedMsg) {
	checker.base.Sent(ctx, addr, msg)
}

// Received checks a frame before handing it to the consumer or trace interceptor.
func (checker *StreamProtocol) Received(ctx context.Context, addr PortSlotAddr, msg OrderedMsg) OrderedMsg {
	if violation := checker.check(addr, msg.Msg); violation != "" {
		panic(fmt.Sprintf("[stream_protocol] %s: %s", formatPortSlotAddr(addr), violation))
	}
	return checker.base.Received(ctx, addr, msg)
}

// check advances the sequence only on registered slots and returns any violation.
func (checker *StreamProtocol) check(addr PortSlotAddr, msg messages.Msg) string {
	state := checker.slots[streamSlotKey(addr)]
	if state == nil {
		return ""
	}

	open := state.Load()
	nextOpen, violation := checkStreamFrame(msg, open)
	if violation == "" && nextOpen != open {
		state.Store(nextOpen)
	}
	return violation
}

// checkStreamFrame validates the frame shape and the Open/Data/Close sequence.
// The advisory size hint is permitted to differ from the number of Data frames.
func checkStreamFrame(msg messages.Msg, open bool) (bool, string) {
	frame, ok := messages.AsUnion(msg)
	if !ok {
		return open, fmt.Sprintf("expected a stream frame, got %T", msg)
	}

	switch frame.Tag() {
	case "Open":
		if open {
			return open, "duplicate Open while the stream is already open"
		}
		if isStreamHint(frame.Data()) {
			return true, ""
		}
		return false, "Open must carry maybe<int>"
	case "Data":
		if !open {
			return open, "Data without a preceding Open"
		}
		if frame.Data() == nil {
			return open, "Data must carry a payload"
		}
		return true, ""
	case "Close":
		if !open {
			return open, "Close without a preceding Open"
		}
		if frame.Data() != nil {
			return open, "Close cannot carry a payload"
		}
		return false, ""
	default:
		return open, fmt.Sprintf("unexpected stream frame %q", frame.Tag())
	}
}

// isStreamHint accepts both wire representations of an advisory size hint.
func isStreamHint(msg messages.Msg) bool {
	hint, ok := messages.AsUnion(msg)
	if !ok {
		return false
	}
	switch hint.Tag() {
	case "None":
		return hint.Data() == nil
	case "Some":
		_, ok := hint.Data().(messages.IntMsg)
		return ok
	default:
		return false
	}
}
