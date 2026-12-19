package runtime

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/nevalang/neva/internal/runtime/messages"
)

type stopReceiveGate struct {
	NoEffectInterceptor
	release <-chan struct{}
}

func (gate stopReceiveGate) Received(_ context.Context, _ PortSlotAddr, msg OrderedMsg) OrderedMsg {
	<-gate.release
	return msg
}

// TestCallWaitsForStopResult covers a graph whose start port feeds stop directly.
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

		// Keep the stop result pending even though there are no handlers to wait for.
		synctest.Wait()
		select {
		case <-finished:
			t.Error("Call returned while the stop result was pending")
		default:
		}

		close(release)
		<-finished
		if err != nil || exitCode != 0 || result != input {
			t.Errorf("Call returned (%v, %d, %v), want (%v, 0, nil)", result, exitCode, err, input)
		}
	})
}
