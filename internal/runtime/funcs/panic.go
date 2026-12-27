package funcs

import (
	"context"
	"fmt"
	"os"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type panicker struct{}

func (p panicker) Create(
	runtimeIO runtime.IO,
	_ messages.Msg,
) (func(ctx context.Context), error) {
	msgIn, err := runtimeIO.In.Single("data")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	return func(ctx context.Context) {
		panicMsg, ok := msgIn.Receive(ctx)
		if !ok {
			return
		}

		if _, err := fmt.Fprintln(os.Stderr, "panic:", panicMsg); err != nil {
			panic(err)
		}

		trace := runtime.FormatTerminationTrace("panic cause dataflow trace", panicMsg)
		if _, err := fmt.Fprintln(os.Stderr, trace); err != nil {
			panic(err)
		}

		runtime.Terminate(ctx, 1)
	}, nil
}
