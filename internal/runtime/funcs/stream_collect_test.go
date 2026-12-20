package funcs

import (
	"context"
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
			tracer := runtime.TracerFromIO(ports)
			src := runtime.PortAddr{Path: "src/out", Port: "res"}
			sendTracked(t, ctx, tracer, src, messages.NewStreamOpenMsg(), input)
			sendTracked(t, ctx, tracer, src, messages.NewStreamDataMsg(collector.item), input)
			closeFrame := sendTracked(t, ctx, tracer, src, messages.NewStreamCloseMsg(), input)

			res := receiveTraced(t, tracer, output)
			assertHopCauseIndexes(t, tracer, res, []runtime.OrderedMsg{closeFrame})
		})
	}
}
