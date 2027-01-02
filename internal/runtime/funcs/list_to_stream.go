package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type listToStream struct{}

//nolint:gocognit // Stream framing and termination handling belong to one state machine.
func (c listToStream) Create(
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	io runtime.IO,
	_ messages.Msg,
) (func(ctx context.Context), error) {
	dataIn, err := io.In.Single("data")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	resOut, err := io.Out.Single("res")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	return func(ctx context.Context) {
		for {
			data, ok := dataIn.Receive(ctx)
			if !ok {
				return
			}

			list := messages.ListToMessageSlice(data.List())
			if !resOut.Send(ctx, messages.NewStreamOpenWithSizeHintMsg(int64(len(list))), data) {
				return
			}

			for idx := range list {
				if !resOut.Send(ctx, messages.NewStreamDataMsg(list[idx]), data) {
					return
				}
			}

			if !resOut.Send(ctx, messages.NewStreamCloseMsg(), data) {
				return
			}
		}
	}, nil
}
