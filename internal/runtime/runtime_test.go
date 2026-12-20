package runtime

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/nevalang/neva/internal/runtime/messages"
)

// stopReceiveGate implements Interceptor. It pauses the stop-port receiver
// after the wire hands it a message and before it returns that message to Call.
type stopReceiveGate struct {
	NoEffectInterceptor
	release <-chan struct{}
}

func (gate stopReceiveGate) Received(_ context.Context, _ PortSlotAddr, msg OrderedMsg) OrderedMsg {
	<-gate.release
	return msg
}

// TestCallWaitsForStopResult reproduces the race in a graph that wires start
// directly to stop. This graph has no node handlers, so waiting for handlers
// alone lets Call return before the stop receiver has produced its result.
func TestCallWaitsForStopResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wire := make(chan OrderedMsg)
		release := make(chan struct{})
		tracer := NewTracer()
		program := Program{
			Start: NewSingleOutport(tracer, PortAddr{Path: "main", Port: "start"}, NoEffectInterceptor{}, wire),
			Stop:  NewSingleInport(tracer, wire, PortAddr{Path: "main", Port: "stop"}, stopReceiveGate{release: release}),
		}
		input := messages.NewIntMsg(42)

		var result messages.Msg
		var exitCode int
		var err error
		finished := make(chan struct{})
		go func() {
			result, exitCode, err = Call(t.Context(), program, nil, input)
			close(finished)
		}()

		// Let Call run until it and the other goroutines finish or block.
		// The stop receiver is still waiting on release at this point.
		synctest.Wait()
		select {
		case <-finished:
			t.Error("Call returned while the stop result was pending")
		default:
		}

		close(release)
		<-finished
		// The input sent over the direct wire must be the result of Call.
		if err != nil || exitCode != 0 || result != input {
			t.Errorf("Call returned (%v, %d, %v), want (%v, 0, nil)", result, exitCode, err, input)
		}
	})
}
