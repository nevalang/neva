package funcs

import (
	"context"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
	"github.com/stretchr/testify/require"
)

// TestStreamToDictKeepsPublishedValues checks that a late Data frame cannot
// change a dictionary already emitted by the collector.
func TestStreamToDictKeepsPublishedValues(t *testing.T) {
	t.Parallel()

	ports, input, output := newUnaryIO()
	handler, err := (streamToDict{}).Create(ports, nil)
	require.NoError(t, err)

	cancel, done := runHandler(handler)
	t.Cleanup(func() {
		cancel()
		<-done
	})
	ctx, cancelTimeout := context.WithTimeout(t.Context(), time.Second)
	defer cancelTimeout()

	send := func(msg messages.Msg) {
		select {
		case input <- runtime.OrderedMsg{Msg: msg}:
		case <-ctx.Done():
			t.Fatal("collector stopped receiving frames")
		}
	}
	receive := func() runtime.OrderedMsg {
		select {
		case msg := <-output:
			return msg
		case <-ctx.Done():
			t.Fatal("collector stopped producing dictionaries")
			return runtime.OrderedMsg{}
		}
	}
	entry := func(value messages.StructMsg) messages.UnionMsg {
		return messages.NewStreamDataMsg(messages.NewStructMsg([]messages.StructField{
			messages.NewStructField("key", messages.NewStringMsg("item")),
			messages.NewStructField("value", value),
		}))
	}

	first := messages.NewStructMsg([]messages.StructField{
		messages.NewStructField("number", messages.NewIntMsg(1)),
	})
	second := messages.NewStructMsg([]messages.StructField{
		messages.NewStructField("number", messages.NewIntMsg(2)),
	})
	send(messages.NewStreamOpenMsg())
	send(entry(first))
	send(messages.NewStreamCloseMsg())
	published := receive()

	// The stream type permits a producer to send Data without a new Open.
	send(entry(second))
	send(messages.NewStreamCloseMsg())
	receive()

	value, found := messages.DictGetValueByKey(published.Dict(), "item")
	require.True(t, found)
	require.True(t, messages.Equal(first, value), "published value changed to %s", value)
}
