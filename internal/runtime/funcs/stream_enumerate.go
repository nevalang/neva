package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type streamEnumerate struct{}

func (streamEnumerate) Create(runtimeIO runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	dataIn, err := singleInport(runtimeIO, "data")
	if err != nil {
		return nil, err
	}

	resOut, err := singleOutport(runtimeIO, "res")
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		var idx int64
		for {
			msg, received := dataIn.Receive(ctx)
			if !received {
				return
			}

			if !forwardEnumeratedMessage(ctx, resOut, msg, &idx) {
				return
			}
		}
	}, nil
}

// forwardEnumeratedMessage sends the enumerated counterpart of one input
// frame, which is the cause of the frame it sends.
func forwardEnumeratedMessage(
	ctx context.Context,
	resOut runtime.SingleOutport,
	frame runtime.OrderedMsg,
	idx *int64,
) bool {
	msg := frame.Msg
	switch {
	case messages.IsStreamOpen(msg):
		*idx = 0
		if hint, ok := messages.StreamOpenSizeHint(msg); ok {
			return resOut.Send(ctx, messages.NewStreamOpenWithSizeHintMsg(hint), frame)
		}
		return resOut.Send(ctx, messages.NewStreamOpenMsg(), frame)
	case messages.IsStreamData(msg):
		// Enumerated<T> is the Data union payload, so encode it as a struct message first.
		item := messages.NewStructMsg([]messages.StructField{
			messages.NewStructField("idx", messages.NewIntMsg(*idx)),
			messages.NewStructField("item", messages.StreamDataValue(msg)),
		})
		if !resOut.Send(ctx, messages.NewStreamDataMsg(item), frame) {
			return false
		}

		*idx++
		return true
	case messages.IsStreamClose(msg):
		return resOut.Send(ctx, messages.NewStreamCloseMsg(), frame)
	default:
		panic("stream_enumerate: unexpected stream tag")
	}
}
