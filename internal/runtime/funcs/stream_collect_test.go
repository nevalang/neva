package funcs

import (
	"context"
	"math"
	"testing"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
	"github.com/stretchr/testify/require"
)

// TestStreamCollectorsTraceCloseFrame checks that a published list or dict
// names the Close frame of its batch as its only cause, so a dataflow trace
// leads from the collection back to the producer of the stream.
func TestStreamCollectorsTraceCloseFrame(t *testing.T) {
	t.Parallel()

	entry := messages.NewStructMsg([]messages.StructField{
		messages.NewStructField("key", messages.NewStringMsg("answer")),
		messages.NewStructField("value", messages.NewIntMsg(42)),
	})

	for name, collector := range map[string]struct {
		creator runtime.FuncCreator
		item    messages.Msg
	}{
		"list": {creator: streamToList{}, item: messages.NewIntMsg(42)},
		"dict": {creator: streamToDict{}, item: entry},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ports, input, output := newUnaryIO()
			handler, err := collector.creator.Create(ports, nil)
			require.NoError(t, err)

			cancel, done := runHandler(handler)
			t.Cleanup(func() {
				cancel()
				<-done
			})

			ctx := context.Background()
			src := runtime.PortAddr{Path: "src/out", Port: "res"}
			sendTracked(t, ctx, src, messages.NewStreamOpenMsg(), input)
			sendTracked(t, ctx, src, messages.NewStreamDataMsg(collector.item), input)
			closeFrame := sendTracked(t, ctx, src, messages.NewStreamCloseMsg(), input)

			res := receiveTraced(t, output)
			assertHopCauseIndexes(t, res, []runtime.OrderedMsg{closeFrame})
		})
	}
}

func TestClampStreamHint(t *testing.T) {
	t.Parallel()

	require.Equal(t, 0, clampStreamHint(-10))
	require.Equal(t, 0, clampStreamHint(math.MinInt64))
	require.Equal(t, 0, clampStreamHint(0))
	require.Equal(t, 42, clampStreamHint(42))
	require.Equal(t, maxStreamPreallocHint, clampStreamHint(maxStreamPreallocHint))
	require.Equal(t, maxStreamPreallocHint, clampStreamHint(maxStreamPreallocHint+1))
	require.Equal(t, maxStreamPreallocHint, clampStreamHint(math.MaxInt64))
}

func TestStreamOpenHintHelpers(t *testing.T) {
	t.Parallel()

	hint, ok := messages.StreamOpenSizeHint(rangeOpenMsg(0, 10))
	require.True(t, ok)
	require.Equal(t, int64(10), hint)

	hint, ok = messages.StreamOpenSizeHint(rangeOpenMsg(10, 0))
	require.True(t, ok)
	require.Equal(t, int64(10), hint)

	hint, ok = messages.StreamOpenSizeHint(rangeOpenMsg(5, 5))
	require.True(t, ok)
	require.Equal(t, int64(0), hint)

	_, ok = messages.StreamOpenSizeHint(rangeOpenMsg(math.MinInt64, math.MaxInt64))
	require.False(t, ok)

	hint, ok = messages.StreamOpenSizeHint(zipOpenMsg(
		messages.NewStreamOpenWithSizeHintMsg(10),
		messages.NewStreamOpenWithSizeHintMsg(4),
	))
	require.True(t, ok)
	require.Equal(t, int64(4), hint)

	hint, ok = messages.StreamOpenSizeHint(zipOpenMsg(
		messages.NewStreamOpenWithSizeHintMsg(0),
		messages.NewStreamOpenMsg(),
	))
	require.True(t, ok)
	require.Equal(t, int64(0), hint)

	_, ok = messages.StreamOpenSizeHint(zipOpenMsg(
		messages.NewStreamOpenWithSizeHintMsg(10),
		messages.NewStreamOpenMsg(),
	))
	require.False(t, ok)

	hint, ok = messages.StreamOpenSizeHint(productOpenMsg(3, 7))
	require.True(t, ok)
	require.Equal(t, int64(21), hint)

	hint, ok = messages.StreamOpenSizeHint(productOpenMsg(0, 7))
	require.True(t, ok)
	require.Equal(t, int64(0), hint)

	_, ok = messages.StreamOpenSizeHint(productOpenMsg(math.MaxInt, 2))
	require.False(t, ok)
}

// recordingBatch records the capacity passed to start for each collected batch.
type recordingBatch struct {
	capacities []int
	values     []messages.Msg
}

func (b *recordingBatch) start(capacity int) {
	b.capacities = append(b.capacities, capacity)
	b.values = make([]messages.Msg, 0, capacity)
}

func (b *recordingBatch) add(data messages.Msg) {
	b.values = append(b.values, data)
}

//nolint:ireturn // Matches streamBatch contract.
func (b *recordingBatch) publish() (messages.Msg, int) {
	values := b.values
	b.values = nil
	return messages.NewListMsg(values), len(values)
}

func TestCollectStreamUsesClampedHintAndFallsBackToAdaptiveCapacity(t *testing.T) {
	t.Parallel()

	ports, input, output := newUnaryIO()
	dataIn, err := ports.In.Single("data")
	require.NoError(t, err)
	resOut, err := ports.Out.Single("res")
	require.NoError(t, err)

	batch := &recordingBatch{}
	cancel, done := runHandler(func(ctx context.Context) {
		collectStream(ctx, dataIn, resOut, batch)
	})
	t.Cleanup(func() {
		cancel()
		<-done
	})

	sendBatch := func(openMsg messages.Msg, count int) messages.Msg {
		input <- runtime.OrderedMsg{Msg: openMsg}
		for idx := range count {
			input <- runtime.OrderedMsg{Msg: messages.NewStreamDataMsg(messages.NewIntMsg(int64(idx)))}
		}
		input <- runtime.OrderedMsg{Msg: messages.NewStreamCloseMsg()}
		return (<-output).Msg
	}

	// 1. Exact hint on cold collector.
	got := sendBatch(messages.NewStreamOpenWithSizeHintMsg(5), 5)
	require.Equal(t, 5, messages.ListLen(got.List()))

	// 2. Underestimated hint still collects all items.
	got = sendBatch(messages.NewStreamOpenWithSizeHintMsg(1), 5)
	require.Equal(t, 5, messages.ListLen(got.List()))

	// 3. Unhinted batch falls back to adaptive capacity min(lastSize=5, size=5) = 5.
	got = sendBatch(messages.NewStreamOpenMsg(), 2)
	require.Equal(t, 2, messages.ListLen(got.List()))

	// 4. Negative hint clamps to 0.
	got = sendBatch(messages.NewStreamOpenWithSizeHintMsg(-42), 2)
	require.Equal(t, 2, messages.ListLen(got.List()))

	// 5. Known empty Some(0) allocates 0 capacity.
	got = sendBatch(messages.NewStreamOpenWithSizeHintMsg(0), 0)
	require.Equal(t, 0, messages.ListLen(got.List()))

	// 6. Oversized hint clamps to maxStreamPreallocHint.
	got = sendBatch(messages.NewStreamOpenWithSizeHintMsg(math.MaxInt64), 1)
	require.Equal(t, 1, messages.ListLen(got.List()))

	cancel()
	<-done

	require.Equal(t, []int{5, 1, 5, 0, 0, maxStreamPreallocHint}, batch.capacities)
}
