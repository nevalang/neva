package runtime

import (
	"fmt"

	"github.com/nevalang/neva/internal/runtime/messages"
)

// OrderedMsg is a transport envelope with payload and runtime ordering metadata.
type OrderedMsg struct {
	messages.Msg
	// hop is the trace record of the send that produced this envelope;
	// nil for envelopes that were not sent through a port.
	hop   *TraceHop
	index uint64
}

// TraceHop returns the trace record of the send that produced this message,
// or nil when the message was not sent through a port.
func (o OrderedMsg) TraceHop() *TraceHop { return o.hop }

// String formats the payload without exposing transport metadata.
func (o OrderedMsg) String() string { return fmt.Sprint(o.Msg) }
