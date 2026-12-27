package runtime

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime/messages"
)

func newTestArrayInport(chans ...<-chan OrderedMsg) *ArrayInport {
	return NewArrayInport(
		NewTracer(),
		chans,
		PortAddr{Path: "test/in", Port: "data"},
		NoEffectInterceptor{},
	)
}

func TestArrayInportSelectSingleSlot(t *testing.T) {
	t.Parallel()

	ch := make(chan OrderedMsg, 1)
	ch <- OrderedMsg{Msg: messages.NewIntMsg(7), index: 10}
	in := newTestArrayInport(ch)

	selected, ok := in.Select(context.Background())
	if !ok {
		t.Fatal("expected message")
	}
	if selected.SlotIdx != 0 {
		t.Fatalf("unexpected slot index: %d", selected.SlotIdx)
	}
	if selected.OrderedMsg.Int() != 7 {
		t.Fatalf("unexpected payload: %d", selected.OrderedMsg.Int())
	}
}

func TestArrayInportSelectTwoSlotsOrdersByIndex(t *testing.T) {
	t.Parallel()

	ch0 := make(chan OrderedMsg, 2)
	ch1 := make(chan OrderedMsg, 2)
	ch0 <- OrderedMsg{Msg: messages.NewStringMsg("new"), index: 200}
	ch1 <- OrderedMsg{Msg: messages.NewStringMsg("old"), index: 100}
	in := newTestArrayInport(ch0, ch1)

	first, ok := in.Select(context.Background())
	if !ok {
		t.Fatal("expected first message")
	}
	if first.OrderedMsg.Str() != "old" {
		t.Fatalf("unexpected first payload: %q", first.OrderedMsg.Str())
	}

	second, ok := in.Select(context.Background())
	if !ok {
		t.Fatal("expected second message")
	}
	if second.OrderedMsg.Str() != "new" {
		t.Fatalf("unexpected second payload: %q", second.OrderedMsg.Str())
	}
}

func TestArrayInportSelectContextCancel(t *testing.T) {
	t.Parallel()

	ch0 := make(chan OrderedMsg)
	ch1 := make(chan OrderedMsg)
	in := newTestArrayInport(ch0, ch1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, ok := in.Select(ctx)
	if ok {
		t.Fatal("expected select to stop on canceled context")
	}
}

// TestArrayInportSelectBlocksUntilLateMessage covers the parked wait path for the
// native select fast paths (1..8 slots) and the reflect-based select used for more slots.
func TestArrayInportSelectBlocksUntilLateMessage(t *testing.T) {
	t.Parallel()

	for _, slots := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9} {
		t.Run(fmt.Sprintf("slots=%d", slots), func(t *testing.T) {
			t.Parallel()

			chans := make([]chan OrderedMsg, slots)
			recvChans := make([]<-chan OrderedMsg, slots)
			for i := range chans {
				chans[i] = make(chan OrderedMsg)
				recvChans[i] = chans[i]
			}
			in := newTestArrayInport(recvChans...)
			last := slots - 1

			go func() {
				time.Sleep(20 * time.Millisecond)
				chans[last] <- OrderedMsg{Msg: messages.NewIntMsg(42), index: 1}
			}()

			selected, ok := in.Select(context.Background())
			if !ok {
				t.Fatal("expected message")
			}
			if int(selected.SlotIdx) != last {
				t.Fatalf("unexpected slot index: %d", selected.SlotIdx)
			}
			if selected.OrderedMsg.Int() != 42 {
				t.Fatalf("unexpected payload: %d", selected.OrderedMsg.Int())
			}
		})
	}
}

// TestArrayInportSelectCancelWhileWaiting verifies that a parked Select returns
// when its context is cancelled, for both wait implementations.
func TestArrayInportSelectCancelWhileWaiting(t *testing.T) {
	t.Parallel()

	for _, slots := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9} {
		t.Run(fmt.Sprintf("slots=%d", slots), func(t *testing.T) {
			t.Parallel()

			recvChans := make([]<-chan OrderedMsg, slots)
			for i := range recvChans {
				recvChans[i] = make(chan OrderedMsg)
			}
			in := newTestArrayInport(recvChans...)
			ctx, cancel := context.WithCancel(context.Background())

			go func() {
				time.Sleep(20 * time.Millisecond)
				cancel()
			}()

			if _, ok := in.Select(ctx); ok {
				t.Fatal("expected select to stop on cancelled context")
			}
		})
	}
}

// TestArrayInportSelectOrdersBatchAcrossThreeSlots keeps index ordering for a
// batch drained from more than two slots.
func TestArrayInportSelectOrdersBatchAcrossThreeSlots(t *testing.T) {
	t.Parallel()

	ch0 := make(chan OrderedMsg, 1)
	ch1 := make(chan OrderedMsg, 1)
	ch2 := make(chan OrderedMsg, 1)
	ch0 <- OrderedMsg{Msg: messages.NewIntMsg(3), index: 30}
	ch1 <- OrderedMsg{Msg: messages.NewIntMsg(1), index: 10}
	ch2 <- OrderedMsg{Msg: messages.NewIntMsg(2), index: 20}
	in := newTestArrayInport(ch0, ch1, ch2)

	for want := int64(1); want <= 3; want++ {
		selected, ok := in.Select(context.Background())
		if !ok {
			t.Fatalf("expected message %d", want)
		}
		if selected.OrderedMsg.Int() != want {
			t.Fatalf("unexpected payload: got %d, want %d", selected.OrderedMsg.Int(), want)
		}
	}
}

// TestArrayInportWaitEverySlot verifies that wait returns the exact slot index
// and message for every slot across all native select fast paths (1..8) and
// the reflect.Select fallback (9).
func TestArrayInportWaitEverySlot(t *testing.T) {
	t.Parallel()

	for _, slots := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9} {
		t.Run(fmt.Sprintf("slots=%d", slots), func(t *testing.T) {
			t.Parallel()
			assertWaitEverySlot(t, slots)
		})
	}
}

func assertWaitEverySlot(t *testing.T, slots int) {
	t.Helper()

	chans := make([]chan OrderedMsg, slots)
	recvChans := make([]<-chan OrderedMsg, slots)
	for i := range chans {
		chans[i] = make(chan OrderedMsg, 1)
		recvChans[i] = chans[i]
	}
	in := newTestArrayInport(recvChans...)
	ctx := context.Background()

	for wantIdx := range slots {
		wantVal := int64(slots*100 + wantIdx)
		chans[wantIdx] <- OrderedMsg{Msg: messages.NewIntMsg(wantVal), index: uint64(wantIdx + 1)}

		gotIdx, gotMsg, ok := in.wait(ctx)
		if !ok {
			t.Fatalf("slot %d: unexpected canceled wait", wantIdx)
		}
		if gotIdx != wantIdx {
			t.Fatalf("slot %d: got index %d", wantIdx, gotIdx)
		}
		if gotMsg.Int() != wantVal {
			t.Fatalf("slot %d: got payload %d, want %d", wantIdx, gotMsg.Int(), wantVal)
		}
	}
}

// TestArrayInportSelectReusesAndClearsBuf verifies that repeated batches reuse
// the scratch buffer backing array without retaining consumed OrderedMsg values.
func TestArrayInportSelectReusesAndClearsBuf(t *testing.T) {
	t.Parallel()

	ch0 := make(chan OrderedMsg, 2)
	ch1 := make(chan OrderedMsg, 2)
	in := newTestArrayInport(ch0, ch1)
	ctx := context.Background()

	for round := range 5 {
		base := uint64(round * 2)
		ch0 <- OrderedMsg{Msg: messages.NewStringMsg(fmt.Sprintf("b%d", round)), index: base + 2}
		ch1 <- OrderedMsg{Msg: messages.NewStringMsg(fmt.Sprintf("a%d", round)), index: base + 1}

		assertSelectedStr(t, in, ctx, fmt.Sprintf("a%d", round))
		if in.buf[0].OrderedMsg.Msg != nil {
			t.Fatalf("round %d: consumed buf[0] retained reference", round)
		}

		assertSelectedStr(t, in, ctx, fmt.Sprintf("b%d", round))
		assertBufDrainedAndCleared(t, in, round)
	}
}

func assertSelectedStr(t *testing.T, in *ArrayInport, ctx context.Context, want string) {
	t.Helper()
	got, ok := in.Select(ctx)
	if !ok || got.OrderedMsg.Str() != want {
		t.Fatalf("Select: got (%v, %v), want %q", got, ok, want)
	}
}

func assertBufDrainedAndCleared(t *testing.T, in *ArrayInport, round int) {
	t.Helper()
	if len(in.buf) != 0 || in.bufIdx != 0 {
		t.Fatalf("round %d: expected empty buf after drain, got len=%d idx=%d", round, len(in.buf), in.bufIdx)
	}
	if cap(in.buf) < 2 {
		t.Fatalf("round %d: expected buf capacity >= 2, got %d", round, cap(in.buf))
	}
	for idx, item := range in.buf[:cap(in.buf)] {
		if item.OrderedMsg.Msg != nil {
			t.Fatalf("round %d: backing[%d] retained reference after drain", round, idx)
		}
	}
}
