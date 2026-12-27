package funcs

import (
	"context"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
	"github.com/stretchr/testify/require"
)

// TestStreamToListStartsEachBatchEmpty checks that Data after Close starts a
// new list instead of extending the published one, and that an empty batch stays empty.
func TestStreamToListStartsEachBatchEmpty(t *testing.T) {
	t.Parallel()

	ports, input, output := newUnaryIO()
	handler, err := (streamToList{}).Create(ports, nil)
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
	receive := func() messages.Msg {
		select {
		case msg := <-output:
			return msg.Msg
		case <-ctx.Done():
			t.Fatal("collector stopped producing lists")
			return nil
		}
	}
	data := func(value int64) messages.Msg {
		return messages.NewStreamDataMsg(messages.NewIntMsg(value))
	}

	send(messages.NewStreamOpenMsg())
	send(data(1))
	send(data(2))
	send(messages.NewStreamCloseMsg())
	first := receive()

	// The stream type permits a producer to send Data without a new Open.
	send(data(3))
	send(messages.NewStreamCloseMsg())
	second := receive()

	send(messages.NewStreamOpenMsg())
	send(messages.NewStreamCloseMsg())
	empty := receive()

	require.True(t, messages.Equal(messages.NewListIntMsg([]int64{1, 2}), first), "first list = %s", first)
	require.True(t, messages.Equal(messages.NewListIntMsg([]int64{3}), second), "second list = %s", second)
	require.Zero(t, messages.ListLen(empty.List()), "empty list = %s", empty)
}
