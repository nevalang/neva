// Microbenchmarks comparing uncollapsed vs. collapsed fan_out, fan_in, and del
// runtime topologies. Each Uncollapsed/Collapsed pair measures the per-message
// cost saved by ir.CollapseTrivialNodes for a pattern that appears across
// component boundaries in compiled Neva programs.

package funcs

import (
	"context"
	"testing"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// startFuncGoroutine instantiates a runtime func and runs it in a goroutine
// until ctx is canceled, returning a channel that closes when the func exits.
func startFuncGoroutine(
	b *testing.B,
	ctx context.Context,
	creator runtime.FuncCreator,
	io runtime.IO,
) <-chan struct{} {
	b.Helper()

	fn, err := creator.Create(io, nil)
	if err != nil {
		b.Fatalf("create func: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(ctx)
	}()
	return done
}

// benchPortEnv holds the tracer and no-op interceptor shared by benchmark ports.
type benchPortEnv struct {
	tracer      *runtime.Tracer
	interceptor runtime.Interceptor
}

// newBenchPortEnv constructs a benchPortEnv with default tracing and no-op interception.
func newBenchPortEnv() benchPortEnv {
	tracer := runtime.NewTracer()
	interceptor, _, err := runtime.NewInterceptor("", "")
	if err != nil {
		panic(err)
	}
	return benchPortEnv{tracer: tracer, interceptor: interceptor}
}

// BenchmarkFanOutChain_Uncollapsed measures a 2-level fan_out -> fan_out chain
// (the pattern emitted across component boundaries such as ForEach -> Wait).
func BenchmarkFanOutChain_Uncollapsed(b *testing.B) {
	env := newBenchPortEnv()
	tracer, interceptor := env.tracer, env.interceptor
	ctx, cancel := context.WithCancel(context.Background())

	inCh := make(chan runtime.OrderedMsg)
	midCh := make(chan runtime.OrderedMsg)
	out0 := make(chan runtime.OrderedMsg)
	out1 := make(chan runtime.OrderedMsg)
	out2 := make(chan runtime.OrderedMsg)

	done1 := startFuncGoroutine(b, ctx, fanOut{}, runtime.IO{
		In: runtime.NewInports(map[string]runtime.Inport{
			"data": runtime.NewInport(nil, runtime.NewSingleInport(tracer, inCh, runtime.PortAddr{Path: "fanout1/in", Port: "data"}, interceptor)),
		}),
		Out: runtime.NewOutports(map[string]runtime.Outport{
			"data": runtime.NewOutport(nil, runtime.NewArrayOutport(tracer, runtime.PortAddr{Path: "fanout1/out", Port: "data"}, interceptor, []chan<- runtime.OrderedMsg{out0, midCh})),
		}),
	})
	done2 := startFuncGoroutine(b, ctx, fanOut{}, runtime.IO{
		In: runtime.NewInports(map[string]runtime.Inport{
			"data": runtime.NewInport(nil, runtime.NewSingleInport(tracer, midCh, runtime.PortAddr{Path: "fanout2/in", Port: "data"}, interceptor)),
		}),
		Out: runtime.NewOutports(map[string]runtime.Outport{
			"data": runtime.NewOutport(nil, runtime.NewArrayOutport(tracer, runtime.PortAddr{Path: "fanout2/out", Port: "data"}, interceptor, []chan<- runtime.OrderedMsg{out1, out2})),
		}),
	})

	sender := runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "in", Port: "start"}, interceptor, inCh)
	msg := messages.NewIntMsg(42)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if !sender.Send(ctx, msg) {
			b.Fatal("send canceled")
		}
		<-out0
		<-out1
		<-out2
	}
	b.StopTimer()

	cancel()
	<-done1
	<-done2
}

// BenchmarkFanOutChain_Collapsed measures the same 3-receiver broadcast after
// ir.CollapseTrivialNodes flattens fan_out -> fan_out into a single fan_out.
func BenchmarkFanOutChain_Collapsed(b *testing.B) {
	env := newBenchPortEnv()
	tracer, interceptor := env.tracer, env.interceptor
	ctx, cancel := context.WithCancel(context.Background())

	inCh := make(chan runtime.OrderedMsg)
	out0 := make(chan runtime.OrderedMsg)
	out1 := make(chan runtime.OrderedMsg)
	out2 := make(chan runtime.OrderedMsg)

	done := startFuncGoroutine(b, ctx, fanOut{}, runtime.IO{
		In: runtime.NewInports(map[string]runtime.Inport{
			"data": runtime.NewInport(nil, runtime.NewSingleInport(tracer, inCh, runtime.PortAddr{Path: "fanout1/in", Port: "data"}, interceptor)),
		}),
		Out: runtime.NewOutports(map[string]runtime.Outport{
			"data": runtime.NewOutport(nil, runtime.NewArrayOutport(tracer, runtime.PortAddr{Path: "fanout1/out", Port: "data"}, interceptor, []chan<- runtime.OrderedMsg{out0, out1, out2})),
		}),
	})

	sender := runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "in", Port: "start"}, interceptor, inCh)
	msg := messages.NewIntMsg(42)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if !sender.Send(ctx, msg) {
			b.Fatal("send canceled")
		}
		<-out0
		<-out1
		<-out2
	}
	b.StopTimer()

	cancel()
	<-done
}

// BenchmarkFanInChain_Uncollapsed measures a 2-level fan_in -> fan_in chain.
func BenchmarkFanInChain_Uncollapsed(b *testing.B) {
	env := newBenchPortEnv()
	tracer, interceptor := env.tracer, env.interceptor
	ctx, cancel := context.WithCancel(context.Background())

	in0 := make(chan runtime.OrderedMsg)
	in1 := make(chan runtime.OrderedMsg)
	in2 := make(chan runtime.OrderedMsg)
	midCh := make(chan runtime.OrderedMsg)
	outCh := make(chan runtime.OrderedMsg)

	done1 := startFuncGoroutine(b, ctx, fanIn{}, runtime.IO{
		In: runtime.NewInports(map[string]runtime.Inport{
			"data": runtime.NewInport(runtime.NewArrayInport(tracer, []<-chan runtime.OrderedMsg{in0, in1}, runtime.PortAddr{Path: "fi1/in", Port: "data"}, interceptor), nil),
		}),
		Out: runtime.NewOutports(map[string]runtime.Outport{
			"res": runtime.NewOutport(runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "fi1/out", Port: "res"}, interceptor, midCh), nil),
		}),
	})
	done2 := startFuncGoroutine(b, ctx, fanIn{}, runtime.IO{
		In: runtime.NewInports(map[string]runtime.Inport{
			"data": runtime.NewInport(runtime.NewArrayInport(tracer, []<-chan runtime.OrderedMsg{midCh, in2}, runtime.PortAddr{Path: "fi2/in", Port: "data"}, interceptor), nil),
		}),
		Out: runtime.NewOutports(map[string]runtime.Outport{
			"res": runtime.NewOutport(runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "fi2/out", Port: "res"}, interceptor, outCh), nil),
		}),
	})

	s0 := runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "s0/out", Port: "res"}, interceptor, in0)
	msg := messages.NewIntMsg(42)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if !s0.Send(ctx, msg) {
			b.Fatal("send canceled")
		}
		<-outCh
	}
	b.StopTimer()

	cancel()
	<-done1
	<-done2
}

// BenchmarkFanInChain_Collapsed measures the same 3-sender fan_in after
// ir.CollapseTrivialNodes flattens fan_in -> fan_in into a single fan_in.
func BenchmarkFanInChain_Collapsed(b *testing.B) {
	env := newBenchPortEnv()
	tracer, interceptor := env.tracer, env.interceptor
	ctx, cancel := context.WithCancel(context.Background())

	in0 := make(chan runtime.OrderedMsg)
	in1 := make(chan runtime.OrderedMsg)
	in2 := make(chan runtime.OrderedMsg)
	outCh := make(chan runtime.OrderedMsg)

	done := startFuncGoroutine(b, ctx, fanIn{}, runtime.IO{
		In: runtime.NewInports(map[string]runtime.Inport{
			"data": runtime.NewInport(runtime.NewArrayInport(tracer, []<-chan runtime.OrderedMsg{in0, in1, in2}, runtime.PortAddr{Path: "fi2/in", Port: "data"}, interceptor), nil),
		}),
		Out: runtime.NewOutports(map[string]runtime.Outport{
			"res": runtime.NewOutport(runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "fi2/out", Port: "res"}, interceptor, outCh), nil),
		}),
	})

	s0 := runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "s0/out", Port: "res"}, interceptor, in0)
	msg := messages.NewIntMsg(42)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if !s0.Send(ctx, msg) {
			b.Fatal("send canceled")
		}
		<-outCh
	}
	b.StopTimer()

	cancel()
	<-done
}

// BenchmarkFanOutToDel_Uncollapsed measures fan_out -> [receiver, del]
// (the pattern emitted by Tap when :err is connected to Del).
func BenchmarkFanOutToDel_Uncollapsed(b *testing.B) {
	env := newBenchPortEnv()
	tracer, interceptor := env.tracer, env.interceptor
	ctx, cancel := context.WithCancel(context.Background())

	inCh := make(chan runtime.OrderedMsg)
	outCh := make(chan runtime.OrderedMsg)
	delCh := make(chan runtime.OrderedMsg)

	doneFanOut := startFuncGoroutine(b, ctx, fanOut{}, runtime.IO{
		In: runtime.NewInports(map[string]runtime.Inport{
			"data": runtime.NewInport(nil, runtime.NewSingleInport(tracer, inCh, runtime.PortAddr{Path: "fanout/in", Port: "data"}, interceptor)),
		}),
		Out: runtime.NewOutports(map[string]runtime.Outport{
			"data": runtime.NewOutport(nil, runtime.NewArrayOutport(tracer, runtime.PortAddr{Path: "fanout/out", Port: "data"}, interceptor, []chan<- runtime.OrderedMsg{outCh, delCh})),
		}),
	})
	doneDel := startFuncGoroutine(b, ctx, del{}, runtime.IO{
		In: runtime.NewInports(map[string]runtime.Inport{
			"data": runtime.NewInport(nil, runtime.NewSingleInport(tracer, delCh, runtime.PortAddr{Path: "d/in", Port: "data"}, interceptor)),
		}),
		Out: runtime.NewOutports(map[string]runtime.Outport{}),
	})

	sender := runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "in", Port: "start"}, interceptor, inCh)
	msg := messages.NewIntMsg(42)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if !sender.Send(ctx, msg) {
			b.Fatal("send canceled")
		}
		<-outCh
	}
	b.StopTimer()

	cancel()
	<-doneFanOut
	<-doneDel
}

// BenchmarkFanOutToDel_Collapsed measures the direct sender -> receiver wiring
// after ir.CollapseTrivialNodes prunes the del branch and collapses the 1-slot fan_out.
func BenchmarkFanOutToDel_Collapsed(b *testing.B) {
	env := newBenchPortEnv()
	tracer, interceptor := env.tracer, env.interceptor
	ctx := b.Context()

	ch := make(chan runtime.OrderedMsg, 1)
	sender := runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "in", Port: "start"}, interceptor, ch)
	msg := messages.NewIntMsg(42)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if !sender.Send(ctx, msg) {
			b.Fatal("send canceled")
		}
		<-ch
	}
}
