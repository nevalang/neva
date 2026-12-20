package runtime

import (
	"context"
	"testing"

	"github.com/nevalang/neva/internal/runtime/messages"
)

// TestSendAllCancelsEverySlot exercises several fan-out workers observing the
// same cancellation. No receivers are present, so every worker takes that path.
func TestSendAllCancelsEverySlot(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	out := NewArrayOutport(NewTracer(), PortAddr{Path: "fan_out", Port: "data"},
		NoEffectInterceptor{}, []chan<- OrderedMsg{make(chan OrderedMsg), make(chan OrderedMsg)})
	if out.SendAll(ctx, messages.NewIntMsg(1)) {
		t.Error("broadcast succeeded despite cancellation and no receivers")
	}
}
