package runtime

import (
	"context"
	"testing"

	"github.com/nevalang/neva/internal/runtime/messages"
)

// BenchmarkSendReceiveCausalChain measures one send and receive where each
// message is caused by the previous one, as in an accumulator loop.
func BenchmarkSendReceiveCausalChain(b *testing.B) {
	out, in := newBenchPortPair()
	ctx := context.Background()
	b.ReportAllocs()

	var prev OrderedMsg
	for i := range b.N {
		if !out.Send(ctx, messages.NewIntMsg(int64(i)), prev) {
			b.Fatal("unexpected canceled send")
		}
		received, ok := in.Receive(ctx)
		if !ok {
			b.Fatal("unexpected canceled receive")
		}
		prev = received
	}
}

// BenchmarkSendReceiveParallel measures independent port pairs sending at once;
// shared trace state would serialize them.
func BenchmarkSendReceiveParallel(b *testing.B) {
	ctx := context.Background()
	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		out, in := newBenchPortPair()
		var prev OrderedMsg
		for pb.Next() {
			if !out.Send(ctx, messages.NewIntMsg(1), prev) {
				b.Fatal("unexpected canceled send")
			}
			received, ok := in.Receive(ctx)
			if !ok {
				b.Fatal("unexpected canceled receive")
			}
			prev = received
		}
	})
}

// newBenchPortPair connects one outport to one inport through a buffered channel
// so a single goroutine can send and then receive.
func newBenchPortPair() (*SingleOutport, *SingleInport) {
	ch := make(chan OrderedMsg, 1)
	out := NewSingleOutport(PortAddr{Path: "src/out", Port: "res"}, NoEffectInterceptor{}, ch)
	in := NewSingleInport(ch, PortAddr{Path: "dst/in", Port: "data"}, NoEffectInterceptor{})
	return out, in
}
