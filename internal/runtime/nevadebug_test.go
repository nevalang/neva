// File nevadebug_test.go tests NEVADEBUG runtime invariant checks
// (msg_immutability and goroutine_leaks) implemented in nevadebug.go.

package runtime

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime/messages"
)

// funcCreatorFn adapts a plain function to the FuncCreator interface for tests.
type funcCreatorFn func(IO, messages.Msg) (func(context.Context), error)

// Create invokes the wrapped creator function.
func (f funcCreatorFn) Create(runtimeIO IO, cfg messages.Msg) (func(context.Context), error) {
	return f(runtimeIO, cfg)
}

// assertPanics fails the test if fn returns normally without panicking.
func assertPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic, but function returned normally")
		}
	}()
	fn()
}

// assertContains fails the test if got does not contain want.
func assertContains(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Fatalf("expected %q to contain %q", got, want)
	}
}

// TestNevaDebugWrapInterceptor_NoopWhenMsgImmutabilityDisabled verifies that
// WrapInterceptor returns the base interceptor unchanged when msg_immutability
// is off, avoiding any wrapper overhead on port operations.
func TestNevaDebugWrapInterceptor_NoopWhenMsgImmutabilityDisabled(t *testing.T) {
	t.Parallel()

	base := NoEffectInterceptor{}
	monitor := NewNevaDebugMonitor(NevaDebugConfig{GoroutineLeaks: true})
	if got := monitor.WrapInterceptor(base); got != base {
		t.Fatalf("expected WrapInterceptor to return base unchanged, got %T", got)
	}
}

// TestNevaDebugMsgImmutability_ValidCompositePasses verifies that unmodified
// composite messages (list, dict, struct, bytes, union) pass without panics or
// diagnostic output.
func TestNevaDebugMsgImmutability_ValidCompositePasses(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewNevaDebugMonitor(NevaDebugConfig{
		MsgImmutability: true,
		Output:          &out,
	})
	interceptor := monitor.WrapInterceptor(NoEffectInterceptor{})
	tracer := NewTracer()

	ch := make(chan OrderedMsg, 4)
	sender := NewSingleOutport(tracer, PortAddr{Path: "main/src/out", Port: "res"}, interceptor, ch)
	receiver := NewSingleInport(tracer, ch, PortAddr{Path: "main/dst/in", Port: "data"}, interceptor)

	ctx := t.Context()
	payloads := []messages.Msg{
		messages.NewListIntMsg([]int64{1, 2, 3}),
		messages.NewDictStringMsg(map[string]string{"a": "1", "b": "2"}),
		messages.NewStructMsg([]messages.StructField{
			messages.NewStructField("bytes", messages.NewBytesMsg([]byte("abc"))),
		}),
		messages.NewUnionMsg("Some", messages.NewListStringMsg([]string{"x", "y"})),
	}

	for _, payload := range payloads {
		if !sender.Send(ctx, payload) {
			t.Fatal("Send failed unexpectedly")
		}
		got, ok := receiver.Receive(ctx)
		if !ok {
			t.Fatal("Receive failed unexpectedly")
		}
		if !messages.Equal(payload, got.Msg) {
			t.Fatalf("received payload %v != sent %v", got.Msg, payload)
		}
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected debug output: %s", out.String())
	}
}

// TestNevaDebugMsgImmutability_DetectsMutationInTransit verifies that mutating
// the Go backing storage of a composite message between Send and Receive
// triggers an immutability violation panic and diagnostic.
func TestNevaDebugMsgImmutability_DetectsMutationInTransit(t *testing.T) {
	t.Parallel()

	cases := []struct {
		build func() (messages.Msg, func())
		name  string
	}{
		{
			name: "list mutated in transit",
			build: func() (messages.Msg, func()) {
				backing := []int64{1, 2, 3}
				return messages.NewListIntMsg(backing), func() { backing[1] = 99 }
			},
		},
		{
			name: "dict mutated in transit",
			build: func() (messages.Msg, func()) {
				backing := map[string]int64{"a": 1, "b": 2}
				return messages.NewDictIntMsg(backing), func() { backing["a"] = 42 }
			},
		},
		{
			name: "bytes mutated in transit",
			build: func() (messages.Msg, func()) {
				backing := []byte("hello")
				return messages.NewBytesMsg(backing), func() { backing[0] = 'X' }
			},
		},
		{
			name: "nested struct/union mutated in transit",
			build: func() (messages.Msg, func()) {
				backing := []int64{7, 8}
				msg := messages.NewStructMsg([]messages.StructField{
					messages.NewStructField("u", messages.NewUnionMsg("Tag", messages.NewListIntMsg(backing))),
				})
				return msg, func() { backing[0] = 77 }
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer
			monitor := NewNevaDebugMonitor(NevaDebugConfig{
				MsgImmutability: true,
				Output:          &out,
			})
			interceptor := monitor.WrapInterceptor(NoEffectInterceptor{})
			tracer := NewTracer()

			// Buffered channel lets Send complete before the mutation runs,
			// keeping the test deterministic and race-free.
			ch := make(chan OrderedMsg, 1)
			sender := NewSingleOutport(tracer, PortAddr{Path: "main/src/out", Port: "res"}, interceptor, ch)
			receiver := NewSingleInport(tracer, ch, PortAddr{Path: "main/dst/in", Port: "data"}, interceptor)

			msg, mutate := tc.build()
			if !sender.Send(t.Context(), msg) {
				t.Fatal("Send failed unexpectedly")
			}
			mutate()

			assertPanics(t, func() {
				receiver.Receive(t.Context())
			})
			assertContains(t, out.String(), "[DEBUG] immutability violation")
			assertContains(t, out.String(), "main/dst/in:data")
		})
	}
}

// TestNevaDebugMsgImmutability_DetectsMutationWhenReceivedBeforeSent verifies
// the reverse rendezvous order on unbuffered channels where Received records
// its hash before Sent runs.
func TestNevaDebugMsgImmutability_DetectsMutationWhenReceivedBeforeSent(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewNevaDebugMonitor(NevaDebugConfig{
		MsgImmutability: true,
		Output:          &out,
	})
	interceptor := monitor.WrapInterceptor(NoEffectInterceptor{})

	backing := []int64{1, 2, 3}
	ordered := OrderedMsg{
		Msg:   messages.NewListIntMsg(backing),
		index: 42,
	}

	recvAddr := PortSlotAddr{Path: "main/dst/in", Port: "data"}
	sendAddr := PortSlotAddr{Path: "main/src/out", Port: "res"}

	interceptor.Received(t.Context(), recvAddr, ordered)
	backing[0] = 999

	assertPanics(t, func() {
		interceptor.Sent(t.Context(), sendAddr, ordered, TraceHop{})
	})
	assertContains(t, out.String(), "[DEBUG] immutability violation")
	assertContains(t, out.String(), "main/dst/in:data")
}

// TestNevaDebugGoroutineLeaks_CleanShutdownPasses verifies that a well-behaved
// ctx-aware node exits cleanly within the grace period with no leak report.
func TestNevaDebugGoroutineLeaks_CleanShutdownPasses(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewNevaDebugMonitor(NevaDebugConfig{
		GoroutineLeaks:  true,
		LeakGracePeriod: 100 * time.Millisecond,
		Output:          &out,
	})
	interceptor := monitor.WrapInterceptor(NoEffectInterceptor{})
	tracer := NewTracer()

	startCh := make(chan OrderedMsg)
	stopCh := make(chan OrderedMsg)

	prog := Program{
		Start: NewSingleOutport(tracer, PortAddr{Path: "in", Port: "start"}, interceptor, startCh),
		Stop:  NewSingleInport(tracer, stopCh, PortAddr{Path: "out", Port: "stop"}, interceptor),
		FuncCalls: []FuncCall{
			{
				Ref: "pass",
				IO: IO{
					In: NewInports(map[string]Inport{
						"data": NewInport(nil, NewSingleInport(tracer, startCh, PortAddr{Path: "main/pass/in", Port: "data"}, interceptor)),
					}),
					Out: NewOutports(map[string]Outport{
						"res": NewOutport(NewSingleOutport(tracer, PortAddr{Path: "main/pass/out", Port: "res"}, interceptor, stopCh), nil),
					}),
				},
			},
		},
	}

	registry := map[string]FuncCreator{
		"pass": passThroughCreator(),
	}

	exitCode, err := RunWithNevaDebug(t.Context(), prog, registry, monitor)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", exitCode)
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected debug output: %s", out.String())
	}
}

// passThroughCreator builds a simple ctx-aware node that forwards data to res.
func passThroughCreator() funcCreatorFn {
	return funcCreatorFn(func(io IO, _ messages.Msg) (func(context.Context), error) {
		inPort, err := io.In.Single("data")
		if err != nil {
			return nil, err
		}
		outPort, err := io.Out.Single("res")
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context) {
			for {
				msg, ok := inPort.Receive(ctx)
				if !ok {
					return
				}
				if !outPort.Send(ctx, msg.Msg, msg) {
					return
				}
			}
		}, nil
	})
}

// TestNevaDebugGoroutineLeaks_DetectsLeakedNodeGoroutine verifies that a node
// ignoring ctx.Done() after program termination is reported as a goroutine leak
// with its node path and function ref.
func TestNevaDebugGoroutineLeaks_DetectsLeakedNodeGoroutine(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewNevaDebugMonitor(NevaDebugConfig{
		GoroutineLeaks:  true,
		LeakGracePeriod: 40 * time.Millisecond,
		Output:          &out,
	})
	interceptor := monitor.WrapInterceptor(NoEffectInterceptor{})
	tracer := NewTracer()

	startCh := make(chan OrderedMsg)
	stopCh := make(chan OrderedMsg)
	unblockLeaky := make(chan struct{})
	t.Cleanup(func() { close(unblockLeaky) })

	prog := Program{
		Start: NewSingleOutport(tracer, PortAddr{Path: "in", Port: "start"}, interceptor, startCh),
		Stop:  NewSingleInport(tracer, stopCh, PortAddr{Path: "out", Port: "stop"}, interceptor),
		FuncCalls: []FuncCall{
			{
				Ref: "leaky_node",
				IO: IO{
					In: NewInports(map[string]Inport{
						"data": NewInport(nil, NewSingleInport(tracer, startCh, PortAddr{Path: "main/stuck/in", Port: "data"}, interceptor)),
					}),
					Out: NewOutports(map[string]Outport{
						"res": NewOutport(NewSingleOutport(tracer, PortAddr{Path: "main/stuck/out", Port: "res"}, interceptor, stopCh), nil),
					}),
				},
			},
		},
	}

	registry := map[string]FuncCreator{
		"leaky_node": funcCreatorFn(func(io IO, _ messages.Msg) (func(context.Context), error) {
			inPort, err := io.In.Single("data")
			if err != nil {
				return nil, err
			}
			outPort, err := io.Out.Single("res")
			if err != nil {
				return nil, err
			}
			return func(ctx context.Context) {
				msg, ok := inPort.Receive(ctx)
				if !ok {
					return
				}
				_ = outPort.Send(ctx, msg.Msg, msg)
				// Intentionally ignore ctx.Done() to simulate a leaked node goroutine.
				<-unblockLeaky
			}, nil
		}),
	}

	_, err := RunWithNevaDebug(t.Context(), prog, registry, monitor)
	if err == nil {
		t.Fatal("expected leak error, got nil")
	}
	assertContains(t, err.Error(), "[DEBUG] goroutine leak detected")
	assertContains(t, err.Error(), "main/stuck (ref: leaky_node)")
	assertContains(t, out.String(), "main/stuck (ref: leaky_node)")
}
