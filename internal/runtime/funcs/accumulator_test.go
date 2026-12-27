package funcs

import (
	"context"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
	"github.com/stretchr/testify/require"
)

// accumulatorHarness drives an accumulator node through test channels; the
// test goroutine plays both the stream producer and the reducer.
type accumulatorHarness struct {
	t *testing.T
	// timeout closes when the test has waited too long for the node.
	timeout <-chan struct{}
	in      map[string]chan runtime.OrderedMsg
	out     map[string]chan runtime.OrderedMsg
}

// startAccumulator runs an accumulator node until the test ends.
func startAccumulator(t *testing.T) accumulatorHarness {
	t.Helper()

	ports, in, out := newIO([]string{"init", "data", "upd"}, []string{"left", "right", "res"})
	handler, err := (accumulator{}).Create(ports, nil)
	require.NoError(t, err)

	cancel, done := runHandler(handler)
	t.Cleanup(func() {
		cancel()
		<-done
	})

	ctx, cancelTimeout := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancelTimeout)

	return accumulatorHarness{t: t, timeout: ctx.Done(), in: in, out: out}
}

// send delivers one message to a named inport or fails the test.
func (h accumulatorHarness) send(port string, msg messages.Msg) {
	h.t.Helper()

	select {
	case h.in[port] <- runtime.OrderedMsg{Msg: msg}:
	case <-h.timeout:
		h.t.Fatalf("accumulator stopped receiving on %s", port)
	}
}

// receive waits for one message on a named outport or fails the test.
//
//nolint:ireturn // Port payloads are messages.Msg values by contract.
func (h accumulatorHarness) receive(port string) messages.Msg {
	h.t.Helper()

	select {
	case msg := <-h.out[port]:
		return msg.Msg
	case <-h.timeout:
		h.t.Fatalf("accumulator sent nothing on %s", port)
		return nil
	}
}

// reduceSum feeds one stream of values with a summing reducer that sleeps for
// delay before every update, and returns the published result.
func (h accumulatorHarness) reduceSum(init int64, values []int64, delay time.Duration) int64 {
	h.t.Helper()

	h.send("init", messages.NewIntMsg(init))
	h.send("data", messages.NewStreamOpenMsg())
	for _, value := range values {
		h.send("data", messages.NewStreamDataMsg(messages.NewIntMsg(value)))
		left := h.receive("left").Int()
		right := h.receive("right").Int()
		time.Sleep(delay)
		h.send("upd", messages.NewIntMsg(left+right))
	}
	h.send("data", messages.NewStreamCloseMsg())

	return h.receive("res").Int()
}

// TestAccumulatorWaitsForSlowReducer checks that the update of the last element
// is part of the result even when the reducer takes longer than a millisecond.
func TestAccumulatorWaitsForSlowReducer(t *testing.T) {
	t.Parallel()

	h := startAccumulator(t)
	require.Equal(t, int64(6), h.reduceSum(0, []int64{1, 2, 3}, 5*time.Millisecond))
}

// TestAccumulatorSequentialStreams checks that each stream starts from its own
// initial value and that no update leaks into the next stream.
func TestAccumulatorSequentialStreams(t *testing.T) {
	t.Parallel()

	h := startAccumulator(t)
	for i := range int64(50) {
		require.Equal(t, i+1+2+3, h.reduceSum(i, []int64{1, 2, 3}, 0))
	}
}

// TestAccumulatorEmptyStream checks that an empty stream publishes the initial value.
func TestAccumulatorEmptyStream(t *testing.T) {
	t.Parallel()

	h := startAccumulator(t)
	require.Equal(t, int64(42), h.reduceSum(42, nil, 0))
	require.Equal(t, int64(7), h.reduceSum(0, []int64{7}, 0))
}

// TestAccumulatorStreamWithoutOpen checks that a stream may start with Data,
// which the stream type permits.
func TestAccumulatorStreamWithoutOpen(t *testing.T) {
	t.Parallel()

	h := startAccumulator(t)
	h.send("init", messages.NewIntMsg(10))
	h.send("data", messages.NewStreamDataMsg(messages.NewIntMsg(5)))
	left := h.receive("left").Int()
	right := h.receive("right").Int()
	h.send("upd", messages.NewIntMsg(left+right))
	h.send("data", messages.NewStreamCloseMsg())
	require.Equal(t, int64(15), h.receive("res").Int())
}

// TestAccumulatorUpdateBeforeLeftIsRead checks that a reducer may publish its
// update before it reads left, as one that forwards right to its result does.
func TestAccumulatorUpdateBeforeLeftIsRead(t *testing.T) {
	t.Parallel()

	h := startAccumulator(t)
	h.send("init", messages.NewIntMsg(0))
	h.send("data", messages.NewStreamDataMsg(messages.NewIntMsg(9)))
	right := h.receive("right")
	h.send("upd", right)
	require.Equal(t, int64(0), h.receive("left").Int())
	h.send("data", messages.NewStreamCloseMsg())
	require.Equal(t, int64(9), h.receive("res").Int())
}
