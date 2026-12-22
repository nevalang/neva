package runtime

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime/messages"
)

type funcCreatorFn func(IO, messages.Msg) (func(context.Context), error)

func (f funcCreatorFn) Create(runtimeIO IO, cfg messages.Msg) (func(context.Context), error) {
	return f(runtimeIO, cfg)
}

func assertPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic, but function returned normally")
		}
	}()
	fn()
}

func assertContains(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Fatalf("expected %q to contain %q", got, want)
	}
}

func TestDebugImmutability_ValidCompositePasses(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewDebugMonitor(DebugConfig{
		Immutability: true,
		Output:       &out,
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

func TestDebugImmutability_DetectsMutationInTransit(t *testing.T) {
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
			monitor := NewDebugMonitor(DebugConfig{
				Immutability: true,
				Output:       &out,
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

func TestDebugProtocol_ValidStreamsPass(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewDebugMonitor(DebugConfig{
		Protocol: true,
		Output:   &out,
	})
	interceptor := monitor.WrapInterceptor(NoEffectInterceptor{})
	tracer := NewTracer()

	outAddr := PortAddr{Path: "main/gen/out", Port: "res"}
	inAddr := PortAddr{Path: "main/collect/in", Port: "data"}
	monitor.AddStreamOutport(outAddr)
	monitor.AddStreamInport(inAddr)

	ch := make(chan OrderedMsg, 8)
	sender := NewSingleOutport(tracer, outAddr, interceptor, ch)
	receiver := NewSingleInport(tracer, ch, inAddr, interceptor)

	// Two full batches including an empty batch.
	frames := []messages.Msg{
		messages.NewStreamOpenMsg(),
		messages.NewStreamDataMsg(messages.NewIntMsg(1)),
		messages.NewStreamDataMsg(messages.NewIntMsg(2)),
		messages.NewStreamCloseMsg(),
		messages.NewStreamOpenMsg(),
		messages.NewStreamCloseMsg(),
	}

	ctx := t.Context()
	for _, frame := range frames {
		if !sender.Send(ctx, frame) {
			t.Fatal("Send failed unexpectedly")
		}
		if _, ok := receiver.Receive(ctx); !ok {
			t.Fatal("Receive failed unexpectedly")
		}
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected debug output: %s", out.String())
	}
}

func TestDebugProtocol_UnmonitoredPortAllowsRepeatedStreamTags(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewDebugMonitor(DebugConfig{
		Protocol: true,
		Output:   &out,
	})
	interceptor := monitor.WrapInterceptor(NoEffectInterceptor{})
	tracer := NewTracer()

	// Switch case ports receive repeated Open constants; they are not stream ports.
	ch := make(chan OrderedMsg, 2)
	sender := NewSingleOutport(tracer, PortAddr{Path: "main/const/out", Port: "res"}, interceptor, ch)
	receiver := NewSingleInport(tracer, ch, PortAddr{Path: "main/switch/in", Port: "case"}, interceptor)

	ctx := t.Context()
	if !sender.Send(ctx, messages.NewStreamOpenMsg()) {
		t.Fatal("first Send failed unexpectedly")
	}
	if !sender.Send(ctx, messages.NewStreamOpenMsg()) {
		t.Fatal("second Send failed unexpectedly")
	}
	if _, ok := receiver.Receive(ctx); !ok {
		t.Fatal("first Receive failed unexpectedly")
	}
	if _, ok := receiver.Receive(ctx); !ok {
		t.Fatal("second Receive failed unexpectedly")
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected debug output: %s", out.String())
	}
}

func TestDebugProtocol_DetectsViolations(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		wantMsg string
		frames  []messages.Msg
	}{
		{
			name:    "data before open",
			frames:  []messages.Msg{messages.NewStreamDataMsg(messages.NewIntMsg(1))},
			wantMsg: "stream Data frame received before Open",
		},
		{
			name:    "close without open",
			frames:  []messages.Msg{messages.NewStreamCloseMsg()},
			wantMsg: "stream Close frame without matching Open",
		},
		{
			name: "duplicate open",
			frames: []messages.Msg{
				messages.NewStreamOpenMsg(),
				messages.NewStreamOpenMsg(),
			},
			wantMsg: "duplicate stream Open frame",
		},
		{
			name: "data after close",
			frames: []messages.Msg{
				messages.NewStreamOpenMsg(),
				messages.NewStreamCloseMsg(),
				messages.NewStreamDataMsg(messages.NewIntMsg(1)),
			},
			wantMsg: "stream Data frame received before Open",
		},
		{
			name: "data missing payload",
			frames: []messages.Msg{
				messages.NewStreamOpenMsg(),
				messages.NewUnionMsg("Data", nil),
			},
			wantMsg: "stream Data frame is missing its payload",
		},
		{
			name: "open with payload",
			frames: []messages.Msg{
				messages.NewUnionMsg("Open", messages.NewIntMsg(1)),
			},
			wantMsg: "stream Open frame must not carry a payload",
		},
		{
			name:    "non-stream message",
			frames:  []messages.Msg{messages.NewIntMsg(42)},
			wantMsg: "expected stream<T> union frame",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer
			monitor := NewDebugMonitor(DebugConfig{
				Protocol: true,
				Output:   &out,
			})
			interceptor := monitor.WrapInterceptor(NoEffectInterceptor{})
			tracer := NewTracer()

			inAddr := PortAddr{Path: "main/collect/in", Port: "data"}
			monitor.AddStreamInport(inAddr)

			ch := make(chan OrderedMsg, len(tc.frames))
			sender := NewSingleOutport(tracer, PortAddr{Path: "main/custom/out", Port: "res"}, interceptor, ch)
			receiver := NewSingleInport(tracer, ch, inAddr, interceptor)

			ctx := t.Context()
			for _, frame := range tc.frames {
				if !sender.Send(ctx, frame) {
					t.Fatal("Send failed unexpectedly")
				}
			}

			assertPanics(t, func() {
				for range tc.frames {
					receiver.Receive(ctx)
				}
			})
			assertContains(t, out.String(), "[DEBUG] stream protocol violation")
			assertContains(t, out.String(), tc.wantMsg)
		})
	}
}

func TestDebugLeaks_CleanShutdownPasses(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewDebugMonitor(DebugConfig{
		Leaks:           true,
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

	exitCode, err := RunWithDebug(t.Context(), prog, registry, monitor)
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

func TestDebugLeaks_DetectsLeakedNodeGoroutine(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewDebugMonitor(DebugConfig{
		Leaks:           true,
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

	_, err := RunWithDebug(t.Context(), prog, registry, monitor)
	if err == nil {
		t.Fatal("expected leak error, got nil")
	}
	assertContains(t, err.Error(), "[DEBUG] goroutine leak detected")
	assertContains(t, err.Error(), "main/stuck (ref: leaky_node)")
	assertContains(t, out.String(), "main/stuck (ref: leaky_node)")
}

func TestDebugDeadlock_ValidSlowNodeDoesNotFalsePositive(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewDebugMonitor(DebugConfig{
		Deadlock:               true,
		DeadlockCheckInterval:  10 * time.Millisecond,
		DeadlockStallThreshold: 30 * time.Millisecond,
		Output:                 &out,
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
				Ref: "delay",
				IO: IO{
					In: NewInports(map[string]Inport{
						"data": NewInport(nil, NewSingleInport(tracer, startCh, PortAddr{Path: "main/delay/in", Port: "data"}, interceptor)),
					}),
					Out: NewOutports(map[string]Outport{
						"res": NewOutport(NewSingleOutport(tracer, PortAddr{Path: "main/delay/out", Port: "res"}, interceptor, stopCh), nil),
					}),
				},
			},
		},
	}

	registry := map[string]FuncCreator{
		"delay": funcCreatorFn(func(io IO, _ messages.Msg) (func(context.Context), error) {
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
				// Sleep longer than DeadlockStallThreshold: the node is busy (not
				// blocked on a port), so deadlock detection must not fire.
				select {
				case <-ctx.Done():
					return
				case <-time.After(80 * time.Millisecond):
				}
				_ = outPort.Send(ctx, msg.Msg, msg)
			}, nil
		}),
	}

	exitCode, err := RunWithDebug(t.Context(), prog, registry, monitor)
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

func TestDebugDeadlock_DetectsReceiveStall(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewDebugMonitor(DebugConfig{
		Deadlock:               true,
		DeadlockCheckInterval:  10 * time.Millisecond,
		DeadlockStallThreshold: 30 * time.Millisecond,
		Output:                 &out,
	})
	interceptor := monitor.WrapInterceptor(NoEffectInterceptor{})
	tracer := NewTracer()

	startCh := make(chan OrderedMsg)
	missingCh := make(chan OrderedMsg)
	stopCh := make(chan OrderedMsg)

	prog := Program{
		Start: NewSingleOutport(tracer, PortAddr{Path: "in", Port: "start"}, interceptor, startCh),
		Stop:  NewSingleInport(tracer, stopCh, PortAddr{Path: "out", Port: "stop"}, interceptor),
		FuncCalls: []FuncCall{
			{
				Ref: "wait_two",
				IO: IO{
					In: NewInports(map[string]Inport{
						"a": NewInport(nil, NewSingleInport(tracer, startCh, PortAddr{Path: "main/add/in", Port: "a"}, interceptor)),
						"b": NewInport(nil, NewSingleInport(tracer, missingCh, PortAddr{Path: "main/add/in", Port: "b"}, interceptor)),
					}),
					Out: NewOutports(map[string]Outport{
						"res": NewOutport(NewSingleOutport(tracer, PortAddr{Path: "main/add/out", Port: "res"}, interceptor, stopCh), nil),
					}),
				},
			},
		},
	}

	registry := map[string]FuncCreator{
		"wait_two": funcCreatorFn(func(io IO, _ messages.Msg) (func(context.Context), error) {
			aIn, err := io.In.Single("a")
			if err != nil {
				return nil, err
			}
			bIn, err := io.In.Single("b")
			if err != nil {
				return nil, err
			}
			resOut, err := io.Out.Single("res")
			if err != nil {
				return nil, err
			}
			return func(ctx context.Context) {
				msgA, ok := aIn.Receive(ctx)
				if !ok {
					return
				}
				// Nobody ever sends on bIn -> guaranteed deadlock.
				msgB, ok := bIn.Receive(ctx)
				if !ok {
					return
				}
				_ = resOut.Send(ctx, msgA.Msg, msgA, msgB)
			}, nil
		}),
	}

	_, err := RunWithDebug(t.Context(), prog, registry, monitor)
	if err == nil {
		t.Fatal("expected deadlock error, got nil")
	}
	assertContains(t, err.Error(), "[DEBUG] deadlock detected")
	assertContains(t, err.Error(), "Receive")
	assertContains(t, err.Error(), "main/add/in:b")
	assertContains(t, err.Error(), "out:stop")
}

func TestDebugDeadlock_DetectsSendAndSelectStall(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	monitor := NewDebugMonitor(DebugConfig{
		Deadlock:               true,
		DeadlockCheckInterval:  10 * time.Millisecond,
		DeadlockStallThreshold: 30 * time.Millisecond,
		Output:                 &out,
	})
	interceptor := monitor.WrapInterceptor(NoEffectInterceptor{})
	tracer := NewTracer()

	startCh := make(chan OrderedMsg)
	deadSendCh := make(chan OrderedMsg)
	selCh0 := make(chan OrderedMsg)
	selCh1 := make(chan OrderedMsg)
	stopCh := make(chan OrderedMsg)

	prog := Program{
		Start: NewSingleOutport(tracer, PortAddr{Path: "in", Port: "start"}, interceptor, startCh),
		Stop:  NewSingleInport(tracer, stopCh, PortAddr{Path: "out", Port: "stop"}, interceptor),
		FuncCalls: []FuncCall{
			{
				Ref: "blocked_sender",
				IO: IO{
					In: NewInports(map[string]Inport{
						"in": NewInport(nil, NewSingleInport(tracer, startCh, PortAddr{Path: "main/sender/in", Port: "in"}, interceptor)),
					}),
					Out: NewOutports(map[string]Outport{
						"out": NewOutport(NewSingleOutport(tracer, PortAddr{Path: "main/sender/out", Port: "out"}, interceptor, deadSendCh), nil),
					}),
				},
			},
			{
				Ref: "blocked_select",
				IO: IO{
					In: NewInports(map[string]Inport{
						"data": NewInport(NewArrayInport(tracer, []<-chan OrderedMsg{selCh0, selCh1}, PortAddr{Path: "main/fanin/in", Port: "data"}, interceptor), nil),
					}),
					Out: NewOutports(map[string]Outport{
						"res": NewOutport(NewSingleOutport(tracer, PortAddr{Path: "main/fanin/out", Port: "res"}, interceptor, stopCh), nil),
					}),
				},
			},
		},
	}

	registry := map[string]FuncCreator{
		"blocked_sender": funcCreatorFn(func(io IO, _ messages.Msg) (func(context.Context), error) {
			inPort, err := io.In.Single("in")
			if err != nil {
				return nil, err
			}
			outPort, err := io.Out.Single("out")
			if err != nil {
				return nil, err
			}
			return func(ctx context.Context) {
				msg, ok := inPort.Receive(ctx)
				if !ok {
					return
				}
				_ = outPort.Send(ctx, msg.Msg, msg)
			}, nil
		}),
		"blocked_select": funcCreatorFn(func(io IO, _ messages.Msg) (func(context.Context), error) {
			inPort, err := io.In.Array("data")
			if err != nil {
				return nil, err
			}
			outPort, err := io.Out.Single("res")
			if err != nil {
				return nil, err
			}
			return func(ctx context.Context) {
				sel, ok := inPort.Select(ctx)
				if !ok {
					return
				}
				_ = outPort.Send(ctx, sel.OrderedMsg.Msg, sel.OrderedMsg)
			}, nil
		}),
	}

	_, err := RunWithDebug(t.Context(), prog, registry, monitor)
	if err == nil {
		t.Fatal("expected deadlock error, got nil")
	}
	dump := err.Error()
	assertContains(t, dump, "[DEBUG] deadlock detected")
	assertContains(t, dump, "Send")
	assertContains(t, dump, "main/sender/out:out")
	assertContains(t, dump, "Select")
	assertContains(t, dump, "main/fanin/in:data")
	assertContains(t, dump, "out:stop")
}
