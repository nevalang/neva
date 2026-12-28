package funcs

import (
	"context"
	"fmt"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type ifRouter struct{}

func (ifRouter) Create(rio runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	dataIn, err := rio.In.Single("data")
	if err != nil {
		return nil, fmt.Errorf("inport data: %w", err)
	}

	condIn, err := rio.In.Single("cond")
	if err != nil {
		return nil, fmt.Errorf("inport cond: %w", err)
	}

	thenOut, err := rio.Out.Single("then")
	if err != nil {
		return nil, fmt.Errorf("outport then: %w", err)
	}

	elseOut, err := rio.Out.Single("else")
	if err != nil {
		return nil, fmt.Errorf("outport else: %w", err)
	}

	return func(ctx context.Context) {
		for {
			dataMsg, condMsg, ok := receive2(ctx, dataIn, condIn)
			if !ok {
				return
			}

			out := elseOut
			if condMsg.Bool() {
				out = thenOut
			}

			if !out.Send(ctx, dataMsg.Msg, dataMsg, condMsg) {
				return
			}
		}
	}, nil
}
