package runtime

import (
	"cmp"
	"slices"
	"sync/atomic"
)

// TraceDepth is how many levels of a message's causes a printed trace shows.
// Every live message keeps at least this many levels and at most twice as many,
// so a loop such as a reduce accumulator does not retain its whole history.
const TraceDepth = 64

// TraceHop records one send: which port sent the message, which port received
// it, and which earlier hops caused it. A message carries its hop, so the trace
// lives exactly as long as some live message references it.
//
// A hop is immutable after Send except for the receiver, which is set once
// when the message is received.
type TraceHop struct {
	sender   *PortSlotAddr
	receiver atomic.Pointer[PortSlotAddr]
	// causeBuf backs causes for the common single-cause send without
	// a second allocation.
	causeBuf [1]*TraceHop
	causes   []*TraceHop
	index    uint64
	// depth is the number of levels in the longest retained cause chain,
	// counting this hop.
	depth uint32
	// truncated marks a copy whose causes were dropped by the depth cap.
	truncated bool
}

// newTraceHop records a send of message index from sender with the given causes.
// Causes without a hop are ignored, duplicates are dropped, and the rest are
// ordered oldest first.
func newTraceHop(index uint64, sender *PortSlotAddr, causes []OrderedMsg) *TraceHop {
	hop := &TraceHop{index: index, sender: sender, depth: 1}
	hop.causes = hop.causeBuf[:0]
	for _, cause := range causes {
		if cause.hop == nil || slices.Contains(hop.causes, cause.hop) {
			continue
		}
		hop.causes = append(hop.causes, cause.hop)
		hop.depth = max(hop.depth, cause.hop.depth+1)
	}
	if len(hop.causes) == 0 {
		hop.causes = nil
	}
	if len(hop.causes) > 1 {
		slices.SortFunc(hop.causes, func(a, b *TraceHop) int { return cmp.Compare(a.index, b.index) })
	}
	// Allow the chain to grow to 2*TraceDepth before trimming back to TraceDepth.
	// This makes loop sends amortized O(1) instead of copying TraceDepth hops on every send.
	if hop.depth > 2*TraceDepth {
		hop.capDepth()
	}
	return hop
}

// capDepth replaces the causes of a fresh hop with copies cut to TraceDepth
// levels. Waiting until the chain doubles makes the copying cost amortized
// constant per send in a loop.
func (h *TraceHop) capDepth() {
	memo := map[cappedHopKey]*TraceHop{}
	h.depth = 1
	for i, cause := range h.causes {
		h.causes[i] = cappedHop(cause, TraceDepth-1, memo)
		h.depth = max(h.depth, h.causes[i].depth+1)
	}
}

// cappedHopKey identifies a copy of a hop cut to a given number of levels.
type cappedHopKey struct {
	hop    *TraceHop
	levels uint32
}

// cappedHop returns hop itself when its retained causes fit in levels;
// otherwise a copy with causes cut to fit. Copies are shared through memo,
// so a diamond in the cause graph is copied once.
func cappedHop(hop *TraceHop, levels uint32, memo map[cappedHopKey]*TraceHop) *TraceHop {
	if hop.depth <= levels {
		return hop
	}
	key := cappedHopKey{hop: hop, levels: levels}
	if capped, ok := memo[key]; ok {
		return capped
	}

	capped := &TraceHop{index: hop.index, sender: hop.sender, depth: 1}
	capped.receiver.Store(hop.receiver.Load())
	if levels == 1 {
		capped.truncated = true
	} else {
		capped.causes = make([]*TraceHop, len(hop.causes))
		for i, cause := range hop.causes {
			capped.causes[i] = cappedHop(cause, levels-1, memo)
			capped.depth = max(capped.depth, capped.causes[i].depth+1)
		}
	}
	memo[key] = capped
	return capped
}

// received records the port that received the message of this hop.
func (h *TraceHop) received(receiver *PortSlotAddr) {
	h.receiver.Store(receiver)
}

// Index returns the runtime ordering index of the message sent at this hop.
func (h *TraceHop) Index() uint64 { return h.index }

// Sender returns the port slot that sent the message.
func (h *TraceHop) Sender() PortSlotAddr { return *h.sender }

// Receiver returns the port slot that received the message,
// or false while the message is still in flight.
func (h *TraceHop) Receiver() (PortSlotAddr, bool) {
	receiver := h.receiver.Load()
	if receiver == nil {
		return PortSlotAddr{}, false
	}
	return *receiver, true
}

// Causes returns the hops of the messages that caused this one, oldest first.
// The caller must not modify the returned slice.
func (h *TraceHop) Causes() []*TraceHop { return h.causes }

// Truncated reports whether the depth cap dropped the causes of this hop.
func (h *TraceHop) Truncated() bool { return h.truncated }

// causeIndexes returns the ordering indexes of the direct causes.
func (h *TraceHop) causeIndexes() []uint64 {
	if len(h.causes) == 0 {
		return nil
	}
	indexes := make([]uint64, len(h.causes))
	for i, cause := range h.causes {
		indexes[i] = cause.index
	}
	return indexes
}
