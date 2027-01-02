package funcs

import (
	"context"
	"strconv"
	"testing"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// streamCollectBenchCases cover hinted and unhinted batch collection:
// repeated equal batches, widely varying batches, and a cold collector.
var streamCollectBenchCases = []struct {
	name string
	// sizes lists the batch sizes one iteration sends, in order.
	sizes []int
	// fresh starts a new collector for every iteration, so no batch size is known.
	fresh bool
	// unhinted sends Open(None) instead of Open(Some(size)), matching Filter.
	unhinted bool
}{
	{name: "equal_1024", sizes: []int{1024}},
	{name: "alternating_1024_16", sizes: []int{1024, 16}},
	{name: "single_1024", sizes: []int{1024}, fresh: true},
	{name: "unhinted_equal_1024", sizes: []int{1024}, unhinted: true},
	{name: "unhinted_alternating_1024_16", sizes: []int{1024, 16}, unhinted: true},
}

// BenchmarkStreamToList measures lists.FromStream batch materialization through ports.
func BenchmarkStreamToList(b *testing.B) {
	frames := make([]messages.Msg, 1024)
	for i := range frames {
		frames[i] = messages.NewStreamDataMsg(messages.NewIntMsg(int64(i)))
	}
	benchStreamCollector(b, streamToList{}, frames)
}

// BenchmarkStreamToDict measures dicts.FromStream batch materialization through ports.
func BenchmarkStreamToDict(b *testing.B) {
	frames := make([]messages.Msg, 1024)
	for i := range frames {
		frames[i] = messages.NewStreamDataMsg(messages.NewStructMsg([]messages.StructField{
			messages.NewStructField("key", messages.NewStringMsg("key"+strconv.Itoa(i))),
			messages.NewStructField("value", messages.NewIntMsg(int64(i))),
		}))
	}
	benchStreamCollector(b, streamToDict{}, frames)
}

// benchStreamCollector runs every case against one collector; frames holds
// prebuilt Data frames with distinct elements or keys, so only collection is timed.
func benchStreamCollector(b *testing.B, creator runtime.FuncCreator, frames []messages.Msg) {
	b.Helper()

	for _, benchCase := range streamCollectBenchCases {
		b.Run(benchCase.name, func(b *testing.B) {
			if benchCase.fresh {
				b.ReportAllocs()
				for range b.N {
					input, output, stop := startStreamCollector(b, creator)
					sendStreamBatches(input, output, frames, benchCase.sizes, !benchCase.unhinted)
					stop()
				}
				return
			}

			input, output, stop := startStreamCollector(b, creator)
			defer stop()
			// Warm up so the timed loop starts in the steady state of the case.
			sendStreamBatches(input, output, frames, benchCase.sizes, !benchCase.unhinted)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				sendStreamBatches(input, output, frames, benchCase.sizes, !benchCase.unhinted)
			}
		})
	}
}

// startStreamCollector runs a collector on unary test ports and returns a stop
// function that waits for the collector to exit.
func startStreamCollector(
	b *testing.B,
	creator runtime.FuncCreator,
) (chan runtime.OrderedMsg, chan runtime.OrderedMsg, func()) {
	b.Helper()

	ports, input, output := newUnaryIO()
	handler, err := creator.Create(ports, nil)
	if err != nil {
		b.Fatalf("Create returned error: %v", err)
	}
	cancel, done := startHandler(context.Background(), handler)
	return input, output, func() {
		cancel()
		<-done
	}
}

// sendStreamBatches sends one Open/Data.../Close batch per size and waits for
// each collected result.
func sendStreamBatches(input, output chan runtime.OrderedMsg, frames []messages.Msg, sizes []int, hinted bool) {
	for _, size := range sizes {
		openMsg := messages.NewStreamOpenMsg()
		if hinted {
			openMsg = messages.NewStreamOpenWithSizeHintMsg(int64(size))
		}
		input <- runtime.OrderedMsg{Msg: openMsg}
		for _, frame := range frames[:size] {
			input <- runtime.OrderedMsg{Msg: frame}
		}
		input <- runtime.OrderedMsg{Msg: messages.NewStreamCloseMsg()}
		<-output
	}
}
