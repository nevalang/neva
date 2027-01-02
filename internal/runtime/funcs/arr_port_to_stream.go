package funcs

import (
	"context"
	"errors"
	"fmt"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type arrayPortToStream struct{}

//nolint:gocognit // Stream framing and per-port forwarding belong to one state machine.
func (arrayPortToStream) Create(
	runtimeIO runtime.IO,
	_ messages.Msg,
) (func(context.Context), error) {
	portIn, err := runtimeIO.In.Array("port")
	if err != nil {
		return nil, errors.New("missing array inport 'port'")
	}

	resOut, err := runtimeIO.Out.Single("res")
	if err != nil {
		return nil, fmt.Errorf("get res outport: %w", err)
	}

	return func(ctx context.Context) {
		portLen := portIn.Len()
		items := make([]runtime.OrderedMsg, portLen)

		for {
			if !portIn.ReceiveAll(ctx, func(idx int, msg runtime.OrderedMsg) bool {
				items[idx] = msg
				return true
			}) {
				return
			}

			if !resOut.Send(ctx, messages.NewStreamOpenWithSizeHintMsg(int64(portLen)), items...) {
				return
			}

			for idx := range portLen {
				if !resOut.Send(ctx, messages.NewStreamDataMsg(items[idx].Msg), items[idx]) {
					return
				}
			}

			if !resOut.Send(ctx, messages.NewStreamCloseMsg(), items...) {
				return
			}
		}
	}, nil
}
