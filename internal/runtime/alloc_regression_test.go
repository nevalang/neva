//go:build !race

package runtime

import (
	"context"
	"fmt"
	"testing"

	"github.com/nevalang/neva/internal/runtime/messages"
)

func assertArrayInportWaitZeroAllocs(t *testing.T, slots int) {
	t.Helper()

	const runs = 100

	chans := make([]chan OrderedMsg, slots)
	recvChans := make([]<-chan OrderedMsg, slots)
	for i := range chans {
		chans[i] = make(chan OrderedMsg, 1)
		recvChans[i] = chans[i]
	}

	in := newTestArrayInport(recvChans...)
	ctx := context.Background()
	msg := OrderedMsg{Msg: messages.NewIntMsg(1), index: 1}

	// Warm up outside measurement.
	chans[0] <- msg
	if _, _, ok := in.wait(ctx); !ok {
		t.Fatal("unexpected canceled wait")
	}

	slot := 0
	allocs := testing.AllocsPerRun(runs, func() {
		chans[slot] <- msg
		if _, _, ok := in.wait(ctx); !ok {
			t.Fatal("unexpected canceled wait")
		}
		slot = (slot + 1) % slots
	})

	if allocs != 0 {
		t.Fatalf("ArrayInport.wait(%d slots): got %.2f allocs/run, want 0", slots, allocs)
	}
}

func TestArrayInportWaitAllocsRegression(t *testing.T) {
	// Do not call t.Parallel(): testing.AllocsPerRun measures process-wide allocations.
	for _, slots := range []int{1, 2, 4, 8} {
		t.Run(fmt.Sprintf("slots=%d", slots), func(t *testing.T) {
			assertArrayInportWaitZeroAllocs(t, slots)
		})
	}
}
