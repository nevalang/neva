package runtime

import (
	"context"
	"fmt"
	"testing"

	"github.com/nevalang/neva/internal/runtime/messages"
)

// BenchmarkArrayInportSelectTwoSlots measures the two-slot fast-path in Select:
// one blocking receive + opportunistic competitor probe + index-based ordering.
func BenchmarkArrayInportSelectTwoSlots(b *testing.B) {
	ch0 := make(chan OrderedMsg, b.N+1)
	ch1 := make(chan OrderedMsg, b.N+1)
	in := newTestArrayInport(ch0, ch1)
	ctx := context.Background()

	for i := range b.N {
		ch0 <- OrderedMsg{Msg: messages.NewIntMsg(1), index: uint64(i*2 + 2)}
		ch1 <- OrderedMsg{Msg: messages.NewIntMsg(2), index: uint64(i*2 + 1)}

		if _, ok := in.Select(ctx); !ok {
			b.Fatal("unexpected canceled select")
		}
		if _, ok := in.Select(ctx); !ok {
			b.Fatal("unexpected canceled select")
		}
	}
}

// BenchmarkArrayInportWait measures ArrayInport.wait directly across slot counts
// (native select fast paths vs reflect.Select fallback).
func BenchmarkArrayInportWait(b *testing.B) {
	for _, slots := range []int{1, 2, 3, 4, 8, 9} {
		b.Run(fmt.Sprintf("slots=%d", slots), func(b *testing.B) {
			chans := make([]chan OrderedMsg, slots)
			recvChans := make([]<-chan OrderedMsg, slots)
			for i := range chans {
				chans[i] = make(chan OrderedMsg, 1)
				recvChans[i] = chans[i]
			}
			in := newTestArrayInport(recvChans...)
			ctx := context.Background()
			msg := OrderedMsg{Msg: messages.NewIntMsg(1), index: 1}

			b.ResetTimer()
			for i := range b.N {
				chans[i%slots] <- msg
				if _, _, ok := in.wait(ctx); !ok {
					b.Fatal("unexpected canceled wait")
				}
			}
		})
	}
}

// BenchmarkArrayInportSelectBlocking measures Select when channels are unbuffered
// and a concurrent sender drives active sends through the blocking wait path.
func BenchmarkArrayInportSelectBlocking(b *testing.B) {
	for _, slots := range []int{1, 2, 3, 4, 8} {
		b.Run(fmt.Sprintf("slots=%d", slots), func(b *testing.B) {
			chans := make([]chan OrderedMsg, slots)
			recvChans := make([]<-chan OrderedMsg, slots)
			for i := range chans {
				chans[i] = make(chan OrderedMsg)
				recvChans[i] = chans[i]
			}
			in := newTestArrayInport(recvChans...)
			ctx := context.Background()
			msg := messages.NewIntMsg(1)

			done := make(chan struct{})
			go func() {
				defer close(done)
				for i := range b.N {
					chans[i%slots] <- OrderedMsg{Msg: msg, index: uint64(i + 1)}
				}
			}()

			b.ResetTimer()
			for range b.N {
				if _, ok := in.Select(ctx); !ok {
					b.Fatal("unexpected canceled select")
				}
			}
			b.StopTimer()
			<-done
		})
	}
}
